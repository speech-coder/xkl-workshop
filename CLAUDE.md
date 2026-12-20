# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Start here

Two services and a SPA, in one repository. `xkl-ws` (separate repo) does the
DSP; `api/` orchestrates and owns the corpus and annotations; `ui/` is the
SvelteKit SPA. Design decisions are **W1–W33** in `docs/decisions.md`; the DSP
service's are **C1–C17** in `xkl-ws/docs/xkl-ws-implementation.md`. Read those
before changing anything they cover — several were reversed once and the
reasoning is recorded.

### What works today

- **Corpus** — a folder of files. Waveforms at 10, 16 and 44.1 kHz, in RIFF
  and the native Klatt container (specified in
  `xkl-ws/docs/klatt-wav-format.md`, documented nowhere else public).
- **Lanes**, all on one timeline (W6), all answering the cursor: waveform,
  spectrogram, time axis, energy and F0 contours, annotation tiers — spans and
  landmark points alike (W33) — and — in
  the right-hand column — the formant readings, the spectrum at the cursor, and
  a detail waveform with the analysis window drawn over it.
- **Keyboard navigation** taken from the Motif application's own menu tables:
  `b`/`f`/`B`/`F`, the arrows, `t`, `w`/`e`/`W`/`E`/`^`/`1`/`2`/`J`, `p`/`P`/`0`,
  `d`/`s`/`l`/`L`, `n`/`N`, `<`/`>`, `u`, `[`/`]`, `,`/`.`, `g`, `{`/`}`, `G`, `y`/`Y` (the lane to look at). `?` lists
  them, and a test asserts the list and the dispatcher cannot disagree in
  either direction. (The editing tools' keys, `z`, and the run's keys are in the *Tools for editing* item below, and in the same list.)
- **Tracks you can choose** (W96, design 15): a Show menu in the header shows or hides the spectrogram, F0, energy,
  annotations, formants, spectral slice and detail tracks (the waveform is always there); a hidden track asks the
  service for nothing; `ui.tracks` in the settings file is the default. The F0 lane sits under the spectrogram, twice the energy lane's height, with an axis fitted to the whole recording (W119, design 19; `ui.annotation.f0` in the settings file). A lane can be **chosen** (its name, a click on one of its items, the **Lines** menu under the toolbar, or `y`/`Y`; W138, W139); in View it is also the lane the step keys go along, and choosing another lets go of the selection in the old one: its boundaries are drawn as thin lines over the signal tracks (W120, `ui.annotation.boundary_lines`). The hover label gives the interval's length (W121), and over the signal a tip near the pointer gives the time, the waveform's amplitude, the F0, the energy, or the spectrogram's frequency and level under it, and the chosen lane's item with its span shaded (W137). The page's buttons and menus share
  `ui/src/lib/theme/controls.css`.
- **Several views on one page** (W104, design 15 WS1): *Add view* opens another card on the recording (up to 8, in a grid of Auto or 1 to 4 columns, in memory only); the keyboard acts on the active card; an annotation is edited in one card at a time; Ctrl+S saves the active card, the close question counts all. `AppContext` holds what the cards share; the top bar (`AppBar`, W105) has Add view, the keys list, Print, Export (a CSV of what the views show, W107), Columns and the theme; up to 12 views.
- **Source** (W122, design 20 S1): a card's recording is chosen in a dialog (`Source.svelte`) with a pattern on the name shown: contains, starts with or ends with; each view looks in a folder of its own (a source, W123: `@name/…` references, `sources.json` in the data folder); a click on a row chooses, Open opens (W124); Add folder… uses the system's folder dialog through `/__shell/folder` (W125); Record… in the dialog records a take with `getUserMedia` and an AudioWorklet and saves it as a WAV through the shell's Save dialog (W126–W128).
- **The Edit/View toolbar** (W97, design 16): a command bar over a status strip, `EditToolbar.svelte`; tools that cannot act
  are dimmed with their reason; one Checks button (outside their parent lane, nesting, setup notices) opens a panel with a section for each.
- **Tools for editing** (W118, design 18): the Edit toolbar has one tool at a time, **Select** (default), **Insert** and **Delete** (Alt+S, Alt+I, Alt+D),
  and the tool says what a click in the lane being edited does. A double or right click on an item opens Properties, the one editor;
  Insert's drag makes an interval; in Select a **run of labels** (Shift+click, a drag, Shift+arrows) can be played (`p`), merged
  (Ctrl+J) or nudged (Ctrl+arrows, all or none), each one undo step; `z` zooms to the selection. Linux needs GStreamer's plugins
  (`docs/troubleshooting-linux.md`).
- **The spectral slice** draws the smoothed spectrum, the LPC envelope, or both
  at once, with the LPC order settable from 2 to 20 (W32).
- **Energy and F0 contours**, each a line on the shared timeline with the value
  at the cursor in the gutter (W30). F0 comes from `xkl.f0.v1`, the same
  computation as the slice's reading and pinned to it frame for frame (W31).
- **Three themes**, with the data palette per theme and the invariants tested
  (W28).
- **Levelled request logging** in both back ends (W29): the level filters
  requests, never startup, and a request's severity comes from the request.
- **Annotation editing** (W55–W83), in Edit mode, one lane at a time (W60; Replace all can reach more, W95), every step undoable and saved
  as a new revision of the annotation's JSON document (W87; the TextGrid is imported once and never written),
  with autosave optional (W65): edit a label (W57); move a boundary, with the others at the same instant (W59) or alone (W64); add and delete landmarks (W63, W74)
  and intervals (W73); intervals with no label (W75); **Insert** (which cuts an interval or adds a landmark, W74, W77–W78, W81, W86) and **Merge**;
  **Copy, Paste and Cut** inside the app (W82–W83: Ctrl+C / Ctrl+V / Ctrl+X); find, replace (in a lane, an
  annotation or a whole recording, W95) and delete in the labels (W70–W73, Ctrl+F). Rules come from the annotation schema in YAML (W55): containment (W62)
  is enforced; nesting between lanes is listed, not enforced (W80); a boundary stops at a landmark it
  would strand (W79). Closing the desktop window with unsaved edits asks first (W61). `?` lists the keys.
- **The desktop app** (Wails v3, `desktop/`; W51, W53): the real SPA in a native window with the `xkl-ws`
  sidecar, bundled fonts (W52), a settings file with zoom and font size (W65, W69). Linux only so far;
  `desktop/check.sh` drives the real window (see its README).
- **`./dev.sh`** starts all three services in one terminal.

### What is a placeholder

- **Annotation identity, and the move to JSON (W84, W87, design 14).** An annotation is a JSON document,
  `<recording>.<variant>.annot.json` beside the audio, saved through the object service over the corpus folder
  (a revision with a base check, history in `.xkl/history/`, UUIDv7 ids minted by the server). A recording's
  Praat TextGrids are imported once, the first time it is opened (`api/praat`), and never written again; what an
  import changed or could not read is said. The page saves the tiers that changed, whole, on top of the revision
  it read; a save on an old revision is a conflict the reader is asked about. Done: J1 (`api/document`), J2
  (`api/praat`), J3 (the API and the page), J4 (the TextGrid patcher is gone: `api/tiers` only reads now).
- **Not done:** the system clipboard (the app's own is used), macOS and Windows desktop builds, packaging
  and signing, cloud sign-in in the desktop, an xkl-ws result cache, CI.

### Habits this project has paid for

- **A test is not done until something known-bad fails it.** Several here were
  written, injected with the defect they exist to catch, and kept only after
  watching them fail.
- **A green suite proves nothing unless you know what ran.** A block of tests
  was once deleted along with the code it covered; the suite stayed green.
- **Measure at the boundary rather than deriving.** Lane width, colours and
  sample rates all come from what the DOM or the manifest reports. Computing
  them from something else has been wrong every time it was tried.

## Commands

```sh
bash test.sh                 # quick checks, 1 to 2 min: ui tests, lint, types; api and desktop Go tests and checks
bash test.sh full            # quick, then the real window (desktop/check.sh, about 5 min)
./build.sh                # all three; ws | api | ui to pick
./build.sh ws --test      # build one and run its own test gate
./dev.sh                  # start all three, logs in logs/
```

`build.sh` produces exactly the three artifacts `dev.sh` checks for before it
starts anything — `~/xkl-ws/build/xkl-ws`, `api/xkl-workshop`, `ui/build/` —
and prints their paths so "it built" and "dev.sh will find it" are the same
claim. `--test` adds each target's own gate (`run-all.sh`, `go test`/`vet`/
`gofmt`, `vitest`/`eslint`); `-n` prints the commands without running them.
The `ui` target is not needed to run the stack in development: Vite compiles
the SPA on demand.

**Which checks when:** `bash test.sh` while a change is being made, and before handing a build over to try by hand. `bash test.sh full`
once, after the review's fixes and before pushing a change to `ui/`, `api/` or `desktop/`; not again unless the code changes. A change
to documents alone needs neither. Neither mode runs the Playwright sign-in test (`ui/e2e`, `bun run e2e`).

The underlying commands, if you want one of them on its own:

```sh
# Go orchestrator
cd api && go build -o xkl-workshop . && ./xkl-workshop -config config.yaml
cd api && go test ./... && go vet ./... && gofmt -l . && go fix -diff ./...   # the last prints nothing when the code is up to date; `go fix ./...` applies it (run it again until it prints nothing)
cd desktop && go fix -diff -tags desktop,purego ./...   # the desktop shell builds on Linux only for now, so only this tag set can be fixed
cd api && go test ./e2e           # end to end: builds the binary, runs it as a process, talks HTTP (-short skips the slow one)

# SPA (bun, not npm — see Environment below)
cd ui && bun run dev      # Vite on :5173, /api proxied to the Go binary
cd ui && bun run test     # vitest
cd ui && bun run lint     # eslint, including the W17 rule
cd ui && bun run build    # static output in build/

# Schemas live in a separate repository, ~/xkl-schemas (W88): the document types, their JSON Schemas, the fixtures and
# the annotation schemas that ship. Change them there (its README says how), then copy them here:
scripts/sync-schemas.sh   # xkl-schemas -> api/schemas/data, api/schemas/fixtures, api/annotation/shipped (committed copies)
cd api && go test ./schemas -run Copies -v   # fails if the copies differ from ../xkl-schemas; says SKIPPED if it is not there

# DSP service (separate repository)
cd ~/xkl-ws && cmake -S . -B build && cmake --build build -j
cd ~/xkl-ws && ./tests/run-all.sh
```

The whole stack needs three processes: `xkl-ws` on `127.0.0.1:3000` (loopback only), this orchestrator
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

Log levels are per service and filter **requests only** — startup is logged at
every level (W29). `xkl-ws` defaults to `warn` here because it is the one being
polled: the orchestrator asks it for `/capabilities` every five seconds.

```sh
WS_LOG_LEVEL=info ./dev.sh     # turn xkl-ws back up for one run
LOG_LEVEL=warn ./dev.sh        # quieten all three
```

| | |
|---|---|
| `info` | every request |
| `warn` | only failures, over 500 ms, or over 1 MiB in or out |
| `error` | only failures |

Both back ends read `XKL_LOG_LEVEL`, which overrides their config files; the UI
gets Vite's own `--logLevel`. Every log is truncated at the start of a session,
so a file never holds two runs.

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
timeline, not the owner. The **view controller** (`ui/src/lib/view/`) owns the `TimelineState`; lanes receive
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

**Go reads and writes JSON with `encoding/json/v2` (W76), and `jsontext` for tokens.**
Never `encoding/json`. Where v2 differs from what v1 did, the code says what it wants,
and a test holds it:

- A field set to nothing but not absent (a pointer to `""`, a `0` time, `false`) needs
  `omitzero`, not `omitempty`: v2's `omitempty` drops a pointer to an empty string, which
  is a label cleared. `omitempty` is for strings only.
- Names match exactly (a struct field with no `json:"…"` tag is `"Name"`, not `"name"`).
- A repeated member, invalid UTF-8 and a lone surrogate are errors. Code that must read
  such a document in order to *judge* it (`api/schemas`) opts back in with
  `jsontext.AllowDuplicateNames(true)` / `AllowInvalidUTF8(true)`, explicitly.
- A nil slice is `[]` and a nil map `{}`; replies sort map keys (`json.Deterministic`).
- `RawMessage` is `jsontext.Value` (`Clone` it to keep it past the next read); `UseNumber`
  is the number token's text; `NewDecoder(…).Decode` is `UnmarshalRead`, which also
  refuses anything after the value; `DisallowUnknownFields` is `RejectUnknownMembers(true)`;
  `MarshalIndent` is `jsontext.WithIndent`.

## Storage

> **Partly superseded.** Decisions **W34–W47** (2026-11-01, designs in
> `docs/design/`) change this section: native JSON annotations are the file of
> record, TextGrid is import/export only (W34), and no SQL database is used,
> each service keeping its own bbolt file (W35). The text below describes the
> state before them and is updated as each step lands.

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

## Workflow

Every implementation step goes through a branch and a pull request, and is
reviewed before it reaches `main`. **Never commit or push implementation work
directly to `main`.** (GitHub cannot enforce this: the repository is private on
a free plan, so branch protection and rulesets are unavailable. It is a rule of
practice.)

1. **Branch** from an up-to-date `main`, one branch per step, named for it
   (`a1-branding`, `a2-annotation-schema-package`; `docs/…` for documentation
   only). The steps and their order are in `docs/design/00-plan.md`.
2. **Build and test locally** before pushing: `go test ./... && go vet ./... &&
   gofmt -l . && go fix -diff ./...` in `api/` (and `go fix -diff -tags
   desktop,purego ./...` in `desktop/`; both print nothing when clean), `bun run test && bun run lint` in `ui/`. There is no
   CI yet, so the PR body carries the results.
3. **Open a PR** into `main` from the pushed branch. The body gives the
   summary, the design documents and W numbers it implements, the test output,
   and anything deliberately left out.
4. **Request a GitHub Copilot review** on the PR, read its comments, fix what is
   right with new commits, re-run the tests, and say in the PR what was
   accepted and what was declined and why. How (checked on PR #1):
   `POST repos/<owner>/<repo>/pulls/<n>/requested_reviewers` with the reviewer
   `copilot-pull-request-reviewer[bot]`. `gh pr edit --add-reviewer @copilot`
   exited quietly in `gh` 2.83.1 and added nothing. The reviewer then shows as
   "Copilot" in the PR's `review_requested` event, not in `requested_reviewers`,
   and the review arrives within a few minutes as a `COMMENTED` review by
   `copilot-pull-request-reviewer[bot]` (`pulls/<n>/reviews`, with any line
   comments in `pulls/<n>/comments`).
5. **A person approves and merges.** Merge with a **merge commit** so the
   individual commits are kept. Merged branches are deleted automatically.

**Every commit is authored as the account `gh` is logged in as**
(`gh api user --jq .login`). The Windows global git identity is a different,
work identity, so a repository without its own `user.name` and `user.email`
silently commits as that. Never rely on the global setting and never change it:
the identity is set per repository. Before the first commit in any repository
(a fresh clone included), check that `git config user.name` is the `gh` login
and that `user.email` comes from the repository's own `.git/config`
(`git config --show-origin user.email`), not the global file. After pushing,
check that GitHub attributes the commit to the account:
`gh api repos/<owner>/<repo>/commits/<sha> --jq .author.login` must print the
login; an empty answer means the commit email is not linked to the account.

Commit messages end with the co-author line; pass long ones with `git commit -F
<file>` (see Environment). `gh` exists only on the Windows side
(`C:\Program Files\GitHub CLI\gh.exe`), so call it the same way as git.
PowerShell splits a native-command argument that contains spaces or double
quotes (a `--jq` expression, say) into several, and `gh` then fails with
"accepts 1 arg(s), received N". Put the commands in a `.ps1` file and run it
with `powershell.exe -NoProfile -ExecutionPolicy Bypass -File <path>`, keep
`--jq` expressions free of spaces and quotes, and pass JSON bodies with
`--input <file>`. Use `--silent` on `gh api` calls whose response you do not
need: an unfiltered pull request response is several screens long.

## Environment

- **bun, not npm**, for `ui/`. `~/.bun/bin` is on the interactive PATH but not
  in non-interactive shells, so scripted calls need the full path.
- **Git runs as Windows git, not WSL git** — mixing them on one repo caused
  problems. From a WSL shell, go through interop:
  `cd /mnt/c && powershell.exe -NoProfile -Command "Set-Location '\\wsl.localhost\Ubuntu\home\giovanni\xkl-workshop'; git ..."`.
  Pass long commit messages with `git commit -F <file>` so two layers of shell
  quoting cannot mangle them.
- **`tiny-auth-lib` is a private module** (`github.com/speech-coder/tiny-auth-lib`, a sibling
  repository, see `docs/design/00-plan.md`). Go can fetch it only with
  `GOPRIVATE=github.com/speech-coder/*` and git credentials for GitHub; neither WSL git nor
  Go has them by default. Once fetched it is in the module cache and builds are offline, so
  this matters on a fresh machine or in CI. One way that changes no git configuration: run
  the first `go build` or `go mod download` with a one-command credential helper that asks
  the Windows `gh` for its token (`GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=credential.helper
  GIT_CONFIG_VALUE_0=<script that prints username= and password=>`).
- **This repository is private** while incubating, but licensed **MIT** (`LICENSE`), like `xkl` and `xkl-ws`, since the
  upstream relicense landed (W20). Cloud services are AGPL-3.0 (W49).
- Node and bun are WSL-native; `npm` was installed separately because Ubuntu's
  `nodejs` package ships without it.
- **The product is called mxklab (W47); the analysis engine is still xkl.** The
  name is display-only and comes from `ui/src/lib/brand.ts`. "xklab" survives
  only in history (`decisions.md`, the design documents) and in file and
  element names that must not change: the favicon is still
  `static/xklab-icon.svg`, and `brand.test.ts` fails if the old name reappears
  in anything a person reads. Repository, binary and package names and the
  `xkl.theme` storage key are unchanged.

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

None is urgent; all are recorded so they are not rediscovered.

- **Importing a TextGrid is settled (O1, W84, W87), with one limit.** `tiers.Parse` still only reads; `api/praat`
  turns what it read into an annotation document, ids are minted when the document is first saved (so they are the
  ones kept), and what was changed to make a valid document is said on the page. The limit: the sample rate comes
  from a RIFF or RF64 header (`api/wavinfo`), so a TextGrid beside a **native Klatt** recording is listed as not
  imported, with the reason, until the rate is taken from the DSP service's manifest. No such recording has a
  TextGrid in the corpora here.

- **Two unanswered questions about the Klatt container**, recorded in full at
  `xkl-ws/docs/klatt-wav-format.md` §10. No version-1 file exists anywhere in
  the corpus, so that layout is transcribed from `wavio.c` and never tested
  against a real file; and `heavens.wav`'s version field reads **65536**, which
  is neither 0, 1 nor 2. It falls through to the version-0 layout and reads
  correctly there — its samples match `heavens_standard.wav` byte for byte — so
  the value is a curiosity rather than a defect, but its origin is unexplained
  and no other file shows it. Both matter only if a file turns up that the
  current reader gets wrong.
