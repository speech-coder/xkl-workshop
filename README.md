# xkl-workshop

Acoustic voice analysis and annotation, as one deployable: a Go orchestrator
that serves a Svelte SPA and coordinates DSP microservices.

**Private while incubating.** Released as MIT alongside `xkl` and `xkl-ws` when
the upstream relicense lands — see `docs/decisions.md` W20.

## Start here

**[`docs/decisions.md`](docs/decisions.md)** is the master record: what is
settled, why, and what is still open. Read it before changing anything
structural — several entries are decisions that cannot be retrofitted, W8 above
all.

[`docs/design-review.md`](docs/design-review.md) is the reasoning behind those
decisions and a snapshot of where the project stood when it started.

## Layout

```
api/    Go orchestrator. Identity, corpora, annotation tiers, search, and the
        registry of DSP services. Embeds the built SPA.
ui/     Svelte SPA. Components here take everything through props and import
        nothing that assumes a router (W17), so they can also be embedded in a
        Marimo notebook via anywidget.
docs/   Decisions and design.
```

## Running it

Three processes, one terminal each so you can see their logs. Start them in
this order — the orchestrator asks each DSP service for its capabilities at
startup, so `xkl-ws` being up first means analyzers appear immediately rather
than after the next refresh.

```sh
cd ~/xkl-ws           && ./build/xkl-ws                      # DSP,          :3000
cd ~/xkl-workshop/api && ./xkl-workshop -config config.yaml  # orchestrator, :8080
cd ~/xkl-workshop/ui  && bun run dev                         # SPA (Vite),   :5173
```

Then open **http://localhost:5173**. From Windows this works as-is: WSL2
forwards localhost. Pick a file, click the waveform, and you get a spectral
slice at that instant — f0, RMS, and the peak list with `*` marking hidden
formants. Clicking `xkl-caldo-ghiaccio` near 837 ms shows the reading
transcribed from the Motif application.

To check the chain without a browser:

```sh
curl -s localhost:5173/api/corpus
```

Four items back means all three services are talking.

The corpus lives in `corpus/` and is **not tracked** — corpora are data, not
source. A relative `corpus:` in `api/config.yaml` resolves against that file's
directory, so the binary can be started from anywhere.

## The cloud shape on this machine

`./dev.sh` above is the desktop shape: one fixed user, no sign-in. `AUTH=1 ./dev.sh` runs what the
cloud will run, with nothing at any provider: sign-in by e-mail (`tiny-auth-ws`, mail caught by
Mailpit), Caddy in front (`tiny-proxy-ws`), and the orchestrator checking the signed identity over a
bucket in a local Garage.

Needs, once: Garage and Mailpit running from `~/garage` and `~/mailpit` (`docker compose up -d`, and
`~/garage/setup.sh` the first time), `caddy` on the PATH, and `tiny-auth-ws` built in
`~/tiny-auth-ws` (`go build -o tiny-auth-ws ./cmd/tiny-auth-ws`). The folders can be moved with
`TINY_AUTH_DIR`, `PROXY_DIR` and `GARAGE_DIR`; `dev.sh` says what is missing before it starts anything.

```sh
AUTH=1 ./dev.sh                  # then open http://localhost:8088, NOT vite's port
scripts/auth-smoke.sh            # a real sign-in through the proxy, and what follows
```

The address `dev.sh` allows to sign in is `dev@example.org` (`DEV_EMAIL` changes it); its code arrives in
the Mailpit inbox at http://127.0.0.1:8025. The sign-in database is started over whenever `DEV_EMAIL` is not
the address it was made for, so an old address cannot go on signing in (one added by hand with
`allow add` stays until then). The SPA has **no login screen yet**, so a browser at :8088
gets 401 from the data routes; the smoke script is how the sign-in is exercised until the login card
exists. Keys, the sign-in database and the generated orchestrator config are in `.dev-auth/`
(git-ignored); delete it to start from nothing.

`auth-smoke.sh` checks, in order: health is public; a data route without a session, and with a forged
identity header, is 401; a code is requested and read from Mailpit; a wrong code is refused and the
right one signs in; an object is written to Garage, read back and deleted; sign-out ends the session.
It was run against deliberately broken stacks (a wrong S3 region, a wrong token issuer, a missing keys
file, the sign-in service killed) and failed each time. **One sign-in address may ask for 5 codes an
hour**, so after five runs a sixth fails with a message saying so: stop `dev.sh`, delete
`.dev-auth/auth.db`, start again.

Not covered: two users at once (isolation), the consent step, the login page, anything in a browser,
and Caddy's own rules (those are tested in `tiny-proxy-ws`).

## What it talks to

`xkl-ws` (C++/Drogon) does the DSP and stays a separate repository and process
— W2. Additional analyzers register as further web services behind the same
REST contract rather than linking in.
