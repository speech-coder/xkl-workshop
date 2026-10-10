# Design 02 — Architecture, routes and trust

## Two deployments, one codebase

The **orchestrator** is the same Go program in both. What differs is its store and whether anything sits in front of it.

| | Desktop (local-first, single user) | Cloud |
|---|---|---|
| Who is the user | The person running the app | Authenticated by `tiny-auth-ws` |
| Store | Local folder `mxklab` in the platform's per-user data location (W53; first written as `~/.mxklab`) | Garage S3, under `users/<id>/` |
| Auth service | None. Not hosted on the desktop | `tiny-auth-ws` |
| Search service | None. Not hosted on the desktop | `tiny-finder-ws` |
| Analysis | Local `xkl-ws` sidecar | Shared `xkl-ws` |
| Optional | Log in to switch on cloud features: sync, cloud corpora, cloud search | — |
| UI says | "Local only" banner, always visible while not logged in | — |

## Cloud topology

```
 Browser · Marimo widget · desktop webview (cloud mode)
        │  HTTPS
 ┌──────▼────────────────────────────── Caddy ───────────────────────────────────────┐
 │  public     /  /assets/*  (SPA shell)    /auth/*    /api/health                    │
 │  protected  /api/*    /search/*          ── forward_auth ──► tiny-auth-ws /validate │
 └───┬────────────────────┬──────────────────────┬────────────────────────────────────┘
     │                    │                      │
 tiny-auth-ws        orchestrator             tiny-finder-ws
 Go + bbolt          storage gateway          Go + bbolt trigram index
 (one instance)      analysis forward         owner-scoped search
                     sync endpoints                 ▲
                         │  │                      │ index on save (service credential)
                         │  └──────────────────────┘
                         │ sole holder of the Garage write key
                         ▼
                      Garage S3  ◄── operator tools only (corpus_uploader), never browsers
                         
                     orchestrator ──► xkl-ws (DSP, internal network only)
```

The browser talks only to Caddy, configured in `tiny-proxy-ws` (W50). Garage, `xkl-ws` and the service ports are on an internal network. Garage's public hostname remains for operators and the existing `corpus_uploader`, with its own keys; the application never gives those keys to a browser.

## The identity header

The first design trusted "a header set by the proxy because the service listens on loopback". Between containers that is weaker: any container on the shared network can forge the header. The design therefore uses a **signed** identity:

1. Caddy calls `tiny-auth-ws` `/validate` with the request's credential (cookie, or `Authorization: Bearer` for desktop and embedded widgets).
2. On success `tiny-auth-ws` returns a compact signed token carrying the user id, device id, issue time and a short expiry (about a minute), signed with a private key only it holds.
3. Caddy copies it into one request header for the upstream. Before the check, Caddy **removes any client-supplied copy** of that header (the property to verify with a test, not assume: send a forged header with and without a valid session and confirm it never reaches an upstream).
4. The orchestrator and `tiny-finder-ws` verify the signature with `tiny-auth-ws`'s **public** key, check expiry with a small clock tolerance, and take the user id from the verified claims. A bare `X-User-Id` header is never read.
5. Keys carry an id so they can be rotated without downtime. Revocation takes effect within the token lifetime.

`xkl-ws` stays a pure function (C8) and receives **no identity at all**; it is reachable only from the orchestrator.

**Service-to-service calls** (orchestrator → finder on save, orchestrator → `xkl-ws`) use a separate service credential per pair, never the user's identity, with the owner passed as data. The finder accepts index writes only from the orchestrator's credential, replacing the sketch's "bearer token plus mesh IP" with a rule that survives the proxy.

## Route table (logical)

| Path | Goes to | Auth |
|---|---|---|
| `/`, `/assets/*` | SPA static files | public (the login card must be able to load) |
| `/auth/*` | `tiny-auth-ws` | public (it is the login) |
| `/api/health` | orchestrator | public |
| `/api/store/*`, `/api/analyze`, `/api/spectral-slice`, `/api/sync/*`, `/api/schemas/*` | orchestrator | session required |
| `/search/*` | `tiny-finder-ws` | session required; results scoped to the caller |
| index write routes on `tiny-finder-ws` | not routed by Caddy | internal only, service credential |

"Every route is protected" means every route that returns **data** is. The SPA shell must be public; a client-side guard sends anonymous visitors to the login card, and every API answers 401 JSON rather than redirecting.

## Key layout (one tree, two stores)

Everything a user owns lives under one root, identical on the desktop disk and in Garage:

```
 <root>/                               ~/.mxklab/   or   users/<user_id>/  in the bucket
   settings/user.json                  settings and preferences          xkl.settings/1
   workspaces/<id>.json                structure: panels, layout         xkl.workspace/1
   workspaces/<id>.state.json          volatile view state               xkl.workspace-state/1
   corpora/<corpus_id>/
     corpus.json                       name, owner, alphabet encoding    xkl.corpus/1
     annotation-schema.json            alphabets and rules               xkl.annotation-schema/1
     <name>.wav                        waveform (blob)
     <name>.annot.json                 native annotation                 xkl.annotation/1
     <name>.meta.json                  speaker, licence, consent         xkl.recording-meta/1
     .xkl/history/…                    previous revisions (server-written)
     .xkl/blobs/<hash>.arrow           derived analysis cache, disposable
```

Same-basename files (W10) are kept. **Keys are portable.** The desktop and cloud trees are one tree (W39), so a key must be a legal file name on every system it is synced to, not only a legal S3 key: at most 1024 bytes, no segment over 255, none of the characters `<>:"|?*`, none ending in a dot or a space, none that is a Windows device name (`CON`, `NUL.txt`, `COM1`, ...), no backslash or control character. No key may be a prefix of another (an S3 bucket would allow `a` and `a/b`; a folder cannot), so `Put` reports a conflict instead. Keys that differ only by letter case are different keys, as in S3; keeping them apart on a case-insensitive disk is sync's concern (05). These rules live in `api/store` and apply to every store implementation.

A client names paths **relative to its own root**; the orchestrator prepends the verified user id, so a user cannot even express another user's prefix. Corpora are single-owner for now (Q8). Sharing later means explicit grants, not path tricks.

Shared, operator-published objects: `schemas/…` (public read).

**Keys outside `users/` belong to the operator** (Q52). The existing `lamit/SPEAKER_*/…` objects are of this kind: they are owned by the operator's account and searchable by the operator. Giving a user a corpus means **copying** the objects to a key under that user's root; the user then owns the copy, and erasing the user removes it (11).

## Desktop security

*Under the Wails shell (W51) the orchestrator's handler is mounted in-process and has no listening socket, so the threats below do not apply to it; the guard remains for the headless server, for development, and for any mode that does listen. What the in-process route needs instead (IPC surface, which origins the webview presents) is part of the spike.*

A server on loopback is not private: any web page the user visits can send requests to `localhost`, a page on another site can reach it by pointing its own name at 127.0.0.1 (DNS rebinding), and any program on the machine can talk to it. The desktop orchestrator therefore refuses every request that does not pass all three of these (Q66), implemented in `api/server/guard.go`:

1. **Host.** The `Host` header must name this server (`127.0.0.1`, `localhost` or `[::1]`, with its port). A rebound name is refused, and so is the health check from one.
2. **Origin.** If the browser sent an `Origin`, there must be exactly one and it must be ours (this server's own address, plus `desktop.allowed_origins` and `XKL_ALLOWED_ORIGINS`: the webview's origin, a development server's). A request the browser marks `Sec-Fetch-Site: cross-site` **or `same-site`** is served only if it also carries such an `Origin`. `same-site` matters because a page on another *port* of `localhost` is the same site, so the `SameSite=Strict` cookie goes with its requests, and a no-cors `<img>` or `<audio>` load from it carries no `Origin`; the header, which a page cannot forge, gives it away. There are never CORS headers, so a preflight from another site gets nothing.
3. **Token.** A random secret made for this run (256 bits), given only to the application window. It travels as `Authorization: Bearer` or as a cookie, which is the only way an `<audio>` element can send one. Only `GET /api/health` is exempt, so a launcher can learn the server is up.

**Handing the token to the window.** The launcher supplies the token in `XKL_LAUNCH_TOKEN` when it starts the server (it is then written nowhere and logged nowhere) and opens the window on `/?token=<token>` once. The server sets the cookie, `HttpOnly` and `SameSite=Strict` so no script and no other site can read or send it, and redirects to the same address without the token, with `Referrer-Policy: no-referrer`, so it stays out of the address bar and history. A token in the address is only ever exchanged for the cookie, on a GET; it authenticates nothing itself. The redirect stays on this server (a path starting `//` or `/\` would be read by a browser as another host's) and keeps the rest of the query as it was. The token must be made of characters a header or cookie carries unchanged (a trailing newline from the launcher's environment is trimmed), and the server must listen on a fixed port, because the guard has to know its own name. If the guard is required (`desktop.guard: on`) and the launcher supplied none, the server makes one and writes it to `desktop.token_file`, readable by this user alone; it is never logged. "Alone" is the file mode `0600`, which on Windows is not an ACL (it only sets the read-only attribute), so there the default file is `launch-token` in the user's own profile (`%AppData%\mxklab`), which Windows closes to other accounts, and not beside the configuration, which may be in a shared folder. A `token_file` the operator names is theirs to place, and an explicit DACL is not applied: nothing here could test it. Allowed origins are `scheme://host[:port]` and nothing more; a path, query, fragment or user name is refused at startup, because a browser's `Origin` never has one and the entry could only fail silently later. The shipped `api/config.yaml` listens on `127.0.0.1:8080`, not on every interface, so that `GUARD=1 ./dev.sh` starts: a wildcard address is refused by the guard, which cannot know the names it answers to.

**When it is on.** `desktop.guard` is `auto` by default: on when the launcher supplies a token, off otherwise. `on` requires it. `off` disables it even if a token was supplied, for development, and says so in the log. With the object routes served and no guard, the server warns at every start that any page or program on the machine can read and write the user's files. The guard needs a loopback listen address, or the operator naming the hosts (`desktop.allowed_hosts`): in the cloud the server sits behind a proxy and the signed identity of this document replaces all of this. `./dev.sh` with `GUARD=1` runs the whole development stack with the guard on, the Vite proxy adding the token, so the checks are exercised before the desktop application exists.

What this does not defend against:

- A program running as the same user that can read the launcher's environment or the token file. That program can read the user's files directly anyway.
- **A web server on another port of this machine that the user visits in the same browser profile as the window.** Cookies belong to a host, not a port (RFC 6265), so the browser sends our cookie to it as well, and it can replay the value. A cookie cannot be bound to a port, and the `__Host-` prefix does not help (it is host-scoped too). It can also *plant* a cookie of the same name; the guard accepts any of ours that is right, so that cannot lock the window out. Closing the replay means the webview supplying the token as a header (it can, with a native `fetch`/`<audio>` replacement that goes through a blob) instead of a cookie; until then, run the window in its own browser profile (the desktop application does) and treat a hostile server on this machine as out of scope. The default token file `.launch-token` is in `.gitignore`.

## Cloud mode from the desktop

The desktop UI talks only to its **local** orchestrator, never to cloud services directly. When the user logs in, the local orchestrator relays the login to `tiny-auth-ws`, holds the resulting 30-day device token in the operating-system keychain, and uses it as a bearer credential for sync and search. This agrees with Q10's relay option and avoids CORS and storing a cloud secret in web storage (Q58).

## Development and test bypass

Authentication can optionally be bypassed for interactive coding and tests, inside `tiny-auth-ws` only, so every other service still verifies a real signed identity. Modes, safeguards and test use are in 03.

## Failure behaviour

- Cloud unreachable: desktop keeps working locally; sync queues itself (it is a catalog diff, see 05).
- `tiny-finder-ws` down: saves still succeed; the index catches up from a repair crawl (06).
- `tiny-auth-ws` down: no new logins, and because the proxy asks it to validate every protected request, **every protected request fails closed** (401/503). That makes it a single point of failure for the cloud app, which is acceptable for one small container with a bbolt file (Q55 asks whether to cache validations briefly).
- `xkl-ws` down: analysis lanes empty, as today (W22).

## Open points

All five questions of this document are decided (Q55 signed header, no validation caching at first; Q56 one origin with `/auth/*`, `login.officinavoce.it` kept for bearer-token widgets; Q57 presigned URL; Q58 desktop relays through the local orchestrator; Q66 loopback token and Host/Origin checks). One engineering dependency follows from Q57: `xkl-ws` needs an http(s) reader, because it accepts only `file://` today.
