# Design 02 — Architecture, routes and trust

## Two deployments, one codebase

The **orchestrator** is the same Go program in both. What differs is its store and whether anything sits in front of it.

| | Desktop (local-first, single user) | Cloud |
|---|---|---|
| Who is the user | The person running the app | Authenticated by `tiny-auth-ws` |
| Store | Local folder `~/.mxklab` (Windows `%USERPROFILE%\.mxklab`) | Garage S3, under `users/<id>/` |
| Auth service | None. Not hosted on the desktop | `tiny-auth-ws` |
| Search service | None. Not hosted on the desktop | `tiny-finder-ws` |
| Analysis | Local `xkl-ws` sidecar | Shared `xkl-ws` |
| Optional | Log in to switch on cloud features: sync, cloud corpora, cloud search | — |
| UI says | "Local only" banner, always visible while not logged in | — |

## Cloud topology

```
 Browser · Marimo widget · Tauri webview (cloud mode)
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

The browser talks only to Caddy. Garage, `xkl-ws` and the service ports are on an internal network. Garage's public hostname remains for operators and the existing `corpus_uploader`, with its own keys; the application never gives those keys to a browser.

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

A server on loopback is not private: any web page the user visits can send requests to `localhost`. The desktop orchestrator therefore requires a per-launch random token (given to the application window at start) and checks the `Host` and `Origin` headers, so a hostile page or another local process cannot read or write the user's files (Q66).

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
