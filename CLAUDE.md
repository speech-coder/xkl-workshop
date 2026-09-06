# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Start here

**[`docs/decisions.md`](docs/decisions.md)** is the master record — W1–W22, plus
the open questions. Read it before changing anything structural. Several
entries are decisions that **cannot be retrofitted**; W8 above all, because
annotations created without stable ids are permanently unmergeable.

[`docs/design-review.md`](docs/design-review.md) is the reasoning behind those
decisions and a snapshot of where the project stood when it started. It also
lists the defects in
[`docs/xkl-workshop-proposed-implementation.md`](docs/xkl-workshop-proposed-implementation.md),
which is the **original sketch, not a specification** — parts of its code do not
run against current versions. Treat it as intent.

## Commands

```sh
# Go orchestrator
cd api && go build -o xkl-workshop . && ./xkl-workshop -config config.yaml
cd api && go test ./... && go vet ./... && gofmt -l .

# SPA (bun, not npm — see Environment below)
cd ui && bun run dev      # Vite on :5173, /api proxied to the Go binary
cd ui && bun run test     # vitest
cd ui && bun run lint     # eslint, including the W17 rule
cd ui && bun run build    # static output in build/
```

The whole stack needs three processes: `xkl-ws` on `:3000`, this orchestrator
on `:8080`, and Vite on `:5173` in development. In production the Go binary
serves the built SPA and there is no Vite.

`./dev.sh` starts all three in one terminal, prefixing and colouring each
service's output and writing a clean copy to `logs/<service>.log`. Ctrl-C stops
all three. `--no-ui` runs just the two back ends.

Three things in it are load-bearing rather than decoration:

- **Order.** The orchestrator discovers analyzers by calling `/capabilities` at
  startup, so it waits for `xkl-ws` to answer `/health` first. Started the other
  way round, every request is `no DSP service is reachable` until the next
  refresh.
- **`stdbuf -oL`.** Drogon logs through stdio, which is *block* buffered when
  stdout is a pipe rather than a terminal — so without it `xkl-ws` looks silent
  for pages at a time and loses whatever is still buffered when killed. This is
  why it once appeared to log nothing at all.
- **Killing the tree.** `bun run dev` spawns Vite as a child; killing bun alone
  leaves the dev server holding `:5173`.

## Architecture

```
ui/   SvelteKit SPA, static, compiled into the Go binary
api/  Go orchestrator: identity, corpora, tiers, search, service registry
       |
       | HTTP, one process per service
       v
xkl-ws (separate repository) and any further DSP services
```

**`api/` contains no DSP and must not gain any.** `xkl-ws` stays a separate
repository and process (W2), and further analyzers register as further web
services rather than linking in. Three reasons, of which licensing is only the
second — see W2 and W20 before proposing to merge them.

### Rules that are easy to violate innocently

**Everything geometric goes through `Timeline` (W6).** `ui/src/lib/timeline/`
is the single source of truth for time-to-pixel mapping. No lane computes its
own `(value / duration) * 100`, and wavesurfer.js is a *consumer* of the
timeline, not the owner. The **route** owns the `TimelineState`; lanes receive
it as a prop and report interactions back through callbacks, never mutating it.

Four lanes each deriving geometry independently do not stay aligned — not under
zoom, not under scroll, not at fractional device pixels — and the drift appears
as annotation boundaries that no longer sit where the analyst put them.

**Times are integer samples (W7).** Milliseconds appear only at the `xkl-ws`
boundary, because a client cannot know the canonical rate before it asks;
seconds are a display format. `float32` milliseconds cannot address this
corpus: past 17.5 minutes two adjacent 16 kHz samples collapse onto the same
value, and `timeline.test.ts` demonstrates it.

**Components in `ui/src/lib/components/` import nothing that assumes
SvelteKit (W17).** `$app/*`, `$env/*`, `$lib/stores/*` are eslint **errors**
there. Everything arrives through `$props()`. That is what lets them be shipped
as an anywidget bundle for Marimo. Routes may import anything.

**API URLs are relative, always.** Vite proxies `/api` in development; the Go
binary serves both in production. An absolute base bypasses the proxy and
produces CORS failures that look like server errors.

**The service registry declares endpoints, never schemas (W22).** What a
service can do is discovered from its `/capabilities`. A registry holding
schemas describes the service it was written against rather than the one
running, and the two drift in silence because nothing fails when they disagree.

**Analysis routes take a corpus item name, not a path.** `api/` resolves it to
a `file://` URI. That keeps the corpus layout private to the orchestrator and
keeps `xkl-ws` a pure function of `(uri, analyses, params, range)` — C8 in the
`xkl-ws` docs.

**Path confinement is checked on the resolved path, not the id.** Rejecting
`..` catches the obvious attempt and misses symlinks, encodings and absolute
paths. `corpus.Resolve` follows symlinks and then compares against the root;
there are tests for all three.

## Storage

**A corpus is a folder of files** (W10), following the convention every
linguistic corpus already uses — same basename, different extension:

```
corpus/italian-vowels/
  utt001.wav          audio                       authored
  utt001.tiers.json   annotation tiers (W8)       authored
  utt001.meta.yaml    speaker, licence, consent   authored
  .xkl/blobs/<hash>.arrow                         derived, disposable
```

SQLite holds metadata and a **rebuildable** index — never blobs, never the tier
content of record. The sidecar is the source of truth; the index is a derived
view that must be droppable and rebuildable from the folder (W11).

**Annotation identity is not optional (W8).** Every interval carries a stable
UUIDv7, provenance, and the reserved `rev`/`base_rev` columns. Without ids,
merge is undecidable — nothing can distinguish a nudged boundary from a
different annotation nearby. This is the one thing in the whole design that
cannot be added later.

## Environment

- **bun, not npm**, for `ui/`. `~/.bun/bin` is on the interactive PATH but not
  in non-interactive shells, so scripted calls need the full path.
- **Git runs as Windows git, not WSL git** — mixing them on one repo caused
  problems. From a WSL shell, go through interop:
  `cd /mnt/c && powershell.exe -NoProfile -Command "Set-Location '\\wsl.localhost\Ubuntu\home\giovanni\xkl-workshop'; git ..."`.
  Pass long commit messages with `git commit -F <file>` so two layers of shell
  quoting cannot mangle them.
- **This repository is private** while incubating, and is released as MIT
  alongside `xkl` and `xkl-ws` when the upstream relicense lands (W20).
- Node and bun are WSL-native; `npm` was installed separately because Ubuntu's
  `nodejs` package ships without it.

## Testing

Go tests live beside the code and run with `go test ./...`. The SPA uses vitest.
Neither needs a running service: the Go tests drive a stub DSP server, and the
timeline tests are pure functions.

Two habits worth keeping, both learned the hard way in `xkl-ws`:

- **A new test is not done until something known-bad fails it.** Two tests there
  passed against deliberately broken code before their assertions were
  tightened — a tolerance wide enough to absorb a rounding tie was wide enough
  to absorb a 0.77 dB systematic error.
- **A green result proves nothing unless you checked the thing you care about.**
  A golden test once reported `ok` against a stale binary after a failed build.

## Open

Neither is urgent; both are recorded so they are not rediscovered.

- **The waveform refetches `POST /audio` on every view change.** Watched live,
  four fetches in ten seconds of ordinary use, ~70 ms each. The decode effect in
  `WaveformLane` depends on `audioUrl` and `timeline.sampleRate`, so it re-runs
  whenever the timeline object is replaced — which is on every zoom, scroll and
  cursor move. It should fetch once per file. Wasted work at six seconds;
  noticeable on a long recording, and it costs the DSP service a decode and a
  resample each time.

- **Two unanswered questions about the Klatt container**, recorded in full at
  `xkl-ws/docs/klatt-wav-format.md` §10. No version-1 file exists anywhere in
  the corpus, so that layout is transcribed from `wavio.c` and never tested
  against a real file; and `heavens.wav`'s version field reads **65536**, which
  is neither 0, 1 nor 2. It falls through to the version-0 layout and reads
  correctly there — its samples match `heavens_standard.wav` byte for byte — so
  the value is a curiosity rather than a defect, but its origin is unexplained
  and no other file shows it. Both matter only if a file turns up that the
  current reader gets wrong.
