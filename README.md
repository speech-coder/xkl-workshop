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

## What it talks to

`xkl-ws` (C++/Drogon) does the DSP and stays a separate repository and process
— W2. Additional analyzers register as further web services behind the same
REST contract rather than linking in.
