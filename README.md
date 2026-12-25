# xkl-workshop

Acoustic voice analysis and annotation, as one deployable: a Go orchestrator
that serves a Svelte SPA and coordinates DSP microservices.

**Private while incubating.** Licensed MIT (see `LICENSE`), like `xkl` and `xkl-ws`; see `docs/decisions.md`
W20 and W49. The cloud services (`tiny-auth-ws` and similar) are AGPL-3.0 and are
separate repositories.

## Start here

**[`docs/decisions.md`](docs/decisions.md)** is the master record: what is
settled, why, and what is still open. Read it before changing anything
structural — several entries are decisions that cannot be retrofitted, W8 above
all.

[`docs/design-review.md`](docs/design-review.md) is the reasoning behind those
decisions and a snapshot of where the project stood when it started.

To work on a feature in private before proposing it, see
[docs/incubating-features.md](docs/incubating-features.md).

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
cd ~/xkl-ws           && ./build/xkl-ws                      # DSP,          127.0.0.1:3000 (loopback only)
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

The login card is [`tiny-auth-ui`](https://github.com/speech-coder/tiny-auth-ui), which `bun install`
fetches at the commit named in `ui/package.json`; change the commit there to take a newer one.

Needs, once: Garage and Mailpit running from `~/garage` and `~/mailpit` (`docker compose up -d`, and
`~/garage/setup.sh` the first time), `caddy` on the PATH, and `tiny-auth-ws` built in
`~/tiny-auth-ws` (`go build -o tiny-auth-ws ./cmd/tiny-auth-ws`). The folders can be moved with
`TINY_AUTH_DIR`, `PROXY_DIR` and `GARAGE_DIR`; `dev.sh` says what is missing before it starts anything.

```sh
AUTH=1 ./dev.sh                  # then open http://localhost:8088, NOT vite's port
scripts/auth-smoke.sh            # a real sign-in through the proxy, and what follows
scripts/e2e.sh                   # the same, in a real browser (Playwright; starts and stops its own stack)
```

The address `dev.sh` allows to sign in is `dev@example.org` (`DEV_EMAIL` changes it); its code arrives in
the Mailpit inbox at http://127.0.0.1:8025. The sign-in database is started over whenever `DEV_EMAIL` is not
the address it was made for, so an old address cannot go on signing in (one added by hand with
`allow add` stays until then). The SPA shows the login card (`tiny-auth-ui`) when the session is missing or ends, and the app once
signed in, with a small "Sign out" at the top right. `scripts/auth-smoke.sh` exercises the sign-in
without a browser, and `scripts/e2e.sh` with one (below). Keys, the sign-in database and the generated orchestrator config are in `.dev-auth/`
(git-ignored); delete it to start from nothing.

`auth-smoke.sh` checks, in order: health is public; a data route without a session, and with a forged
identity header, is 401; a code is requested and read from Mailpit; a wrong code is refused and the
right one signs in; an object is written to Garage, read back and deleted; sign-out ends the session.
It was run against deliberately broken stacks (a wrong S3 region, a wrong token issuer, a missing keys
file, the sign-in service killed) and failed each time. **One sign-in address may ask for 5 codes an
hour**, so after five runs a sixth fails with a message saying so: stop `dev.sh`, delete
`.dev-auth/auth.db`, start again.

### In a real browser: `scripts/e2e.sh`

Runs `ui/e2e` (Playwright, Chromium's headless shell: install it as `ui/README.md` says). It starts its
own `AUTH=1 ./dev.sh` with two fresh addresses (`alice-<random>@example.org`, `bob-<random>@example.org`,
passed as `DEV_EMAIL` and `DEV_EMAIL_EXTRA`), waits for the page through Caddy, runs, and stops the stack.
Fresh addresses keep the 5-codes-an-hour limit out of the way; the sign-in database is started over for
them, so it **refuses to run if something already listens on the proxy port** (stop your `dev.sh` first).
`scripts/e2e.sh -g "two people"` passes arguments on to Playwright; a failure keeps the stack's log and
Playwright's trace and screenshot (`ui/e2e/.results/`).

It checks, through the real card: signed out, the page is the card with the email field focused and
nothing asks the API for data; a wrong code is refused with an alert, and the right one entered as
`123 456` signs in; the session survives a reload; sign-out ends it (the API is 401 and a reload shows
the card); and two people, in two browser contexts, each see only their own objects (the other cannot
read, list or delete them). Each was run against a deliberately broken product and failed: every user
sharing one storage root, the card keeping non-digits, the app built while signed out, and sign-out that
never calls the service. The first one only counted after rebuilding `api/xkl-workshop`, which `dev.sh`
runs prebuilt: **rebuild it (and the tiny-auth-ws binary) after changing them, or the run tests the old one.**

Not covered: the consent step, the "auth bypass"
banner (the header that carries it does not reach the page through the proxy yet),
and Caddy's own rules (those are tested in `tiny-proxy-ws`).

## What it talks to

`xkl-ws` (C++/Drogon) does the DSP and stays a separate repository and process
— W2. Additional analyzers register as further web services behind the same
REST contract rather than linking in.

## Licences

mxklab is under the MIT License (`LICENSE`). What the app carries from others is listed in
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md), written by `python3 scripts/third-party-notices.py`;
run it again after changing a Go or web dependency.
