# xkl-workshop — design review, 2026-08-22

> **Historical.** This is a dated snapshot. Where it names Tauri as the desktop shell, W51 in [`decisions.md`](decisions.md) replaced that with Wails v3 on 2026-11-11.

A snapshot of where the project stands at the moment `xkl-workshop` becomes a
repository rather than a proposal. Written against
[`xkl-workshop-proposed-implementation.md`](xkl-workshop-proposed-implementation.md)
and the working state of `~/xkl-ws` and `~/s3-client`.

Its job is to record what is *true today*, what the proposal got right, what it
contradicted, and what it did not cover. The contradictions and gaps are
resolved in **[`decisions.md`](decisions.md)**; this document is the reasoning
behind those decisions, kept so nobody has to rediscover it.

---

## 1. Verdict

**Doable — yes.** The product is real, the domain expertise is real, and the
expensive part (the DSP archaeology) is either done or precisely specified.

**Architecture — sound in shape.** Static SPA embedded in a Go binary; DSP as a
separate process behind a stateless, content-addressed API; object storage or
corpus folders for blobs; SQLite for metadata. That layering is correct and is
not being changed.

**The one real problem with the proposal**: it was written without
`~/xkl-ws/docs` open, and silently contradicts a dozen decisions that were
expensive to reach and are recorded as settled. Cheap to fix now, very
expensive after code exists. Fixed in `decisions.md`.

**The scope problem**: as written, the proposal is four products across two
distribution channels, while the component everything depends on — `xkl-ws` — is
at M1 of M6 with its central port not yet started. Built in the order the
document implies, this stalls. The sequencing in §7 exists to prevent that.

---

## 2. What exists today

| Piece | Reality on 2026-08-22 |
|---|---|
| `libxkl-core` | Builds and runs from the legacy analysis sources. 45 tests green, guarded by a SHA-256 numeric baseline plus property tests. |
| Analysis → Arrow | **Proven, to files.** `examples/analyze_to_arrow.cpp` → `examples/read_layers.py`, Arrow schema v2, every number computed rather than transcribed. |
| The port | **Built from the wrong tree.** `lspecto/` cannot produce the smoothed `CRIT_BAND` spectrum at all — measured 0 non-zero values across 116,352 rows. Golden fixtures are unachievable until `xklspec.c` is ported. ~1,050 lines, nine functions, zero X11, fully specified in `port-xklspec.md`, **not started**. |
| `xkl-ws` HTTP | `GET /health` plus a `GET`/`PUT /v1/waveforms/{id}/state` walking skeleton that its own design supersedes. **`POST /analyze` does not exist. No HTTP is in the analysis loop at all.** |
| S3 | A hand-rolled SigV4 C++ `S3Client` (which C14 says is off by default), plus a 12-line boto3 connectivity spike in `~/s3-client`. The proposal refers to `~/s3-go-client`; **there is no Go S3 client.** |
| Frontend | Nothing. |
| Go orchestrator | Nothing. |
| Annotations | Design docs with five open, unretrofittable decisions (`nb-ws-collaboration.md` §2.1–§2.5). |

So *"put together the existing work in `~/xkl-ws` and `~/s3-client`"* is, in
practice, **"build the orchestrator and the SPA from scratch, while `xkl-ws`
continues along its own M1→M6 track."** That is a fine plan. It is a different
plan from the one the proposal implies, and pricing it honestly is what keeps it
from stalling.

---

## 3. What the proposal got right

- **The two-tier split had already been reached independently.** The proposal's
  "Go orchestrator + concierge" *is* `xkl-concierge` from
  `xkl-ws-implementation.md` §4.1. Two documents, written separately, converged
  on the same boundary: the orchestrator owns identity, projects, versions and
  users; `xkl-ws` is a pure function of `(source, analyses, params, range)` with
  no concept of any of them. That convergence is strong evidence the boundary is
  real and not an artifact of one person's taste.

- **Keeping `xkl-ws` a separate process is right, for a reason neither document
  states**: `legacy/` was GPLv2 (MIT since W20 landed). Arm's-length separation over HTTP keeps the Go
  and Svelte licensing story clean. Recorded as W2 in `decisions.md` so the
  decision survives a future round of "why don't we just link it in?".

- **Runtime service registration** is the right instinct for a research tool.
  Phoneticians will want a pitch tracker nobody here wrote.

- **The UI philosophy section is the strongest part of the proposal.** "The
  windows are time-aligned and scrollable; the waveform, tiers, spectrogram and
  slice are the heroes" is a product thesis, not decoration. Everything in §5.1
  below follows from taking it seriously.

- **`CONTINUING.md` in `xkl-ws` is exemplary.** Its "facts that cost effort to
  establish" list is the artifact that makes this project survivable across
  sessions with no shared memory. `xkl-workshop` should carry the same file from
  its first commit.

---

## 4. Contradictions found, and how they were resolved

All resolved in favour of `xkl-ws` per **W1**, which is also the user's
instruction: where the two disagree on analysis output, `xkl-ws` wins.

| Proposal said | `xkl-ws` says | Resolution |
|---|---|---|
| `POST /api/formants` → JSON `{time, f1, f2, f3, pitch}` | `POST /analyze` with an `analyses[]` envelope → Arrow IPC, one stream per layer; `formants` has `n=5` | **xkl-ws.** The flat JSON shape also discards two facts that cost real effort: a *negative* formant frequency marks a **hidden** formant (~1.4% of frames), and `f0 = 0` is a real **unvoiced** reading, not a null. It also fuses F0 and formants into one row despite independent hop rates. |
| Separate `/api/formants`, `/api/spectrogram`, `/api/spectral-slice` calls | One `/analyze` call, so decode + resample happen **once** and `wave.pcm` is shared across the DAG | **xkl-ws.** The UI shows four time-aligned panels over the same audio — that is precisely the case the planner exists for. Per-panel calls recompute the shared prefix every time. |
| `float` seconds throughout `types.ts` | `int64` canonical samples; milliseconds only at the API boundary; never derive frame indices from the ms you sent | **xkl-ws.** `Interval {start, end}` in float seconds is the one-frame-drift bug pre-installed. See W7. |
| SQLite holds "formant analysis results" | Analysis results are Arrow blobs; the database holds pointers | **xkl-ws**, and generalised by W10: blobs live in the corpus folder as files, SQLite holds metadata and an index. |
| `xkl-text-tiers` as a separate Go microservice | `nb-ws` owns annotations | Folded into the orchestrator as a package — **W9**. Same component, three names; the name is now settled. |
| SQLite for everything | nb-ws v1: BadgerDB for analysis batches, SQLite for annotations, Postgres on the server profile | **SQLite only** — W10, W11. A deliberate simplification of the nb-ws v1 plan, recorded as such. |
| SuperTokens for auth | *(not addressed)* | **Removed entirely** — W12. |
| Service on `localhost:8001` | `config/config.yaml` listens on `:3000`; README reserves `:8080` for the web client | Port map fixed in W5. |

One further item is not a contradiction but a live hazard:
`nb-ws-collaboration.md` §2.1 flags per-annotation stable ids as **the single
decision that cannot be retrofitted** — annotations created without them are
permanently unmergeable. The proposal's `Interval` type has no id. Shipping a v1
that lets users annotate without ids would burn the sharing feature that §3 of
that document calls the value proposition for labs. Adopted now, at zero cost,
as **W8**.

---

## 5. What neither document covered

### 5.1 The time-alignment kernel — the most important gap

The entire product thesis is that the panels are time-aligned and scroll
together. Yet in the proposed scaffold, `AnnotationTiers.svelte` computes
`left = (interval.start / duration) * 100` on its own, while `WaveformViewer`
holds its own `zoomLevel` and wavesurfer owns the scroll position. Those will not
agree — not under zoom, not under scroll, not at fractional device pixels. Four
lanes each deriving geometry independently is the classic way this category of
application dies, and the failure is gradual and hard to diagnose.

Resolved as **W6**: one `Timeline` object is the single source of truth, every
lane renders through it, and wavesurfer is demoted to a consumer. Build it
first, with unit tests, before any lane exists.

### 5.2 The spectrogram rendering path

Vega-Lite was listed as the chart layer for spectrograms. It is a poor fit: a
wideband 10 s spectrogram is ~2.6 MB quantized, and Vega-Lite re-specs and
re-renders on every pan. Split by role — canvas/WebGL for the raster and the
time-aligned lanes, Vega-Lite for detached analytic views (spectral slice at the
cursor, F1/F2 vowel scatter, corpus-level plots). Both are useful; they are not
the same tool. **W14.**

### 5.3 The Arrow-in-the-browser boundary

Nothing said how the SPA consumes Arrow. `apache-arrow` JS is large and awkward
from Svelte. Settled by **W13**: JSON inline for scalar tracks, raw Arrow or a
packed binary for spectrograms — which is what C13 in `xkl-ws` already
anticipated with its `limits.inline_bytes` rule.

### 5.4 Long-running work and cancellation

The proposal asserts "no SSE needed — discrete computation tasks", then lists
`/api/status/{job_id}` as optional. A spectrogram over a twenty-minute recording
is not discrete. More pressingly, a user dragging a zoom slider fires and
abandons dozens of requests. **W15** defines the threshold and requires
client-side `AbortController` plus coalescing by content hash.

### 5.5 The upload path

The proposal streams every WAV through the Go process. C14 already establishes
that the concierge mints presigned URLs — so in the hosted profile the browser
should `PUT` directly to Garage and hand the orchestrator the resulting key.
Cheaper, simpler, and consistent with a decision already made. **W16.**

### 5.6 Authentication was heavier than the architecture admitted

SuperTokens is not a library; its core is a separate service with its own
datastore, which contradicts "single Go binary" and "SQLite" in the same table.
In Tauri desktop mode, authentication is meaningless. Removed — **W12** replaces
it with a small email-keyed identity module and reserves the columns that let
verification be added later without a migration.

### 5.7 Desktop packaging is the largest under-costed item

Tauri plus a C++ Drogon/Arrow sidecar across three operating systems means
vcpkg on Windows, a Mac plus signing and notarization on macOS, and per-platform
microphone permission flows. That is weeks, and almost none of it is shared with
the rest of the project. **W3**: Ubuntu Linux first, everywhere; Windows and
macOS are a separate milestone with their own budget.

### 5.8 Repository topology

The proposed tree nests `services/xkl-ws/` inside `xkl-workshop`. But `xkl-ws`
is its own repository with its own history, CI, milestones and `CONTINUING.md`.
Copying it in guarantees divergence. **W2**: it stays independent; the workshop
consumes it as a running service against an agreed contract.

### 5.9 The anywidget goal has an unwritten constraint

Embedding the hero components in a Marimo notebook via anywidget requires an ESM
module exporting `render({ model, el })`. That is achievable **only if** the
components carry no SvelteKit coupling: no `$app/*`, no `$env/*`, no ambient
stores. Enforced from day one as a lint rule — **W17** — because it costs
nothing today and is a rewrite in month six.

### 5.10 Smaller omissions

No CI, no observability, no schema-migration story for SQLite, and no
reconciliation strategy for a corpus folder edited outside the application. The
last one is real: W10 puts annotations and analysis blobs in files, which means
the SQLite index can go stale. **W11** requires the index to be rebuildable and
to carry mtime plus content hash so staleness is detectable rather than silent.

---

## 6. Defects in the proposed scaffold code

The code in the proposal reads as plausible-but-unverified. It should be treated
as a statement of intent, not as a starting point. Concretely:

- **The SPA fallback handler cannot work.** `dist.Open(path)` with a leading `/`
  always fails — `io/fs` rejects rooted paths as invalid — so *every* request is
  rewritten to `/` and every JS and CSS asset returns `index.html`. The
  application never boots. Strip the leading slash, or use `http.FileServerFS`
  with an explicit `os.ErrNotExist` check.
- **`import { env } from '$app/env'`** — that module does not exist in
  SvelteKit 2. Use `$env/static/public` with a `PUBLIC_` prefix, or
  `import.meta.env.VITE_API_BASE`.
- **`.env` and the Vite proxy fight each other.** `VITE_API_BASE=http://localhost:8080`
  makes the client issue absolute URLs, which bypass the `/api` dev proxy and
  produce CORS failures. Leave the base empty in development and let the proxy
  do its job.
- **The CSS is Tailwind v3 era.** `bunx sv add tailwindcss` installs v4 today,
  where `@tailwind base/components/utilities` no longer exists (it is
  `@import "tailwindcss"`), and current shadcn-svelte ships OKLCH tokens via
  `@theme inline`.
- **wavesurfer v7 API mismatches.** `dragSelection` is not a
  `RegionsPlugin.create()` option — it is `regions.enableDragSelection({...})` —
  and `region-*` events fire on the **plugin instance**, not on the WaveSurfer
  instance, so `ws.on('region-updated', ...)` never fires.
- **`cp -r frontend/build backend/build`** produces `backend/build/build` on the
  second run.
- **`//go:embed all:build`** fails to compile when `backend/build/` is absent;
  commit a placeholder.
- `./Officina` in the build pipeline should be `./xkl-workshop`.

---

## 7. Sequencing

Three tracks. The important structural point is that **the frontend is not
blocked on the service**: `analyze_to_arrow` already produces real Arrow files
from real waveforms, so the SPA can be developed against checked-in fixtures
containing real numbers.

**Track A — decisions.** [`decisions.md`](decisions.md). Done when W1–W18 are
agreed and the interval type carries its identity and provenance fields.

**Track B — `xkl-ws`, the critical path.** Unchanged from its own
`CONTINUING.md`, which already has the order right:

1. Port `xklspec.c` — locate `makefbank` first. This is what converts "reuses
   the legacy numerics" from a claim into a tested fact.
2. M2: Arrow sink inside the service, `POST /analyze` with `wave.pcm`, both
   `Accept` modes. **First HTTP in the analysis loop.**
3. M3, with the **range-equivalence test written alongside it, not after** —
   `analyze(range)` must equal `analyze(whole)[range]` byte for byte, or chunk
   stitching produces seam discontinuities that are near-impossible to diagnose
   from the UI.

**Track C — `xkl-workshop`, starts immediately, unblocked.**

1. `frontend/` scaffold, then the **`Timeline` kernel and its unit tests, and
   nothing else**. Prove a waveform lane and a tier lane stay aligned to the
   sample through zoom and scroll.
2. Feed it **checked-in Arrow fixtures** from `analyze_to_arrow` on
   `xkl-caldo-ghiaccio.wav`. Real numbers, no service.
3. `backend/` at roughly 150 lines: embedded SPA, reverse proxy to `xkl-ws`,
   corpus file serving. No auth, no annotations, no index yet.
4. When Track B lands `/analyze`, replace the fixture loader with the real call.
   If the Timeline kernel is right, that is a one-file change.

**Deferred explicitly:** Tauri and desktop packaging, accounts beyond W12,
Praat/TIMIT import-export, the service registry beyond a single hardcoded entry,
and the spectrogram until the Timeline kernel is proven.
