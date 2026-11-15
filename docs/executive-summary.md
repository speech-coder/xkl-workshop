# xkl-workshop — executive summary

*Status as of 2026-10-04. Compares `docs/` (proposal, design review, decisions W1–W33) with the code in `api/`, `ui/` and `~/xkl-ws`, plus `~/s3-go-client`.*

**In one line:** the Motif `xkl` desktop analysis now runs as a web service. A Go orchestrator and a Svelte client sit on top of it, and together they reproduce the Motif readings in a browser. The cloud-storage and binary-payload ambitions are real but only partly joined up. The last section says exactly where.

## Implemented architecture

```
 BROWSER ── ui/  SvelteKit 2 / Svelte 5 SPA, Canvas 2D lanes          (3 915 lines Svelte, 2 255 TS, 340 tests)
 ┌───────────────────────────────────────────────────────────────────────────────────────────────────┐
 │ route owns ONE TimelineState (integer samples, W6/W7) ── every lane is a pure-props component (W17)│
 │  waveform │ spectrogram │ time axis │ energy │ F0 │ annotation tiers (span + point)  ←→ cursor     │
 │  right column: formant readings │ spectral slice (smoothed + LPC, order 2–20) │ detail waveform   │
 │  Motif keyboard map (b f B F t w e p d s l L n < > …) · 3 themes · JSON client, relative URLs      │
 └──────────────────────────────────────────┬────────────────────────────────────────────────────────┘
                                            │ HTTP/JSON  (Vite proxy :5173 → :8080)
 ORCHESTRATOR ── api/  Go, one binary :8080 │ no DSP, ever (W2)                    (2 517 lines, 8 pkgs)
 ┌──────────────────────────────────────────▼────────────────────────────────────────────────────────┐
 │ GET  /api/health  /api/services  /api/corpus  /api/audio/{id}  /api/tiers/{id}                      │
 │ POST /api/analyze  /api/spectral-slice   ── item name → file:// URI, response passed through         │
 │ registry (YAML endpoints; analyzers discovered from /capabilities every 5 s, W22)                    │
 │ corpus (local folder, symlink-safe path confinement)  ·  tiers (read-only Praat TextGrid reader)     │
 └─────────────────────┬──────────────────────────────────────────────────┬──────────────────────────┘
                       │ HTTP, JSON request                                │ file system
                       │ JSON or Arrow IPC response (Accept)               ▼
 DSP SERVICE ── xkl-ws │ C++/Drogon :3000, separate repo (W2)     corpus/<item>.wav (+ .TextGrid sidecars)
 ┌─────────────────────▼─────────────────────┐                      RIFF + native Klatt containers,
 │ POST /analyze (DAG planner) /spectral-slice│                      10 / 16 / 44.1 kHz
 │ POST /audio · GET /results/{hash} /health  │
 │ GET  /capabilities                         │      NOT YET CONNECTED TO THE ORCHESTRATOR
 │ analyzers: energy f0 zcr spectrogram       │      ┌───────────────────────────────────────────┐
 │            + spectral slice (Motif port)   │      │ ~/s3-go-client  Garage/S3 put·get·list    │
 │ Arrow IPC sink · sharded LRU cache · work  │      │ corpus_uploader CLI, 1 200 files uploaded │
 │ pool with 503 back-pressure · 20 py tests  │      │ xkl-ws S3Client (SigV4), off by default   │
 └────────────────────────────────────────────┘      └───────────────────────────────────────────┘
```

## Major accomplishments

**1. The Motif `xkl` functions now live in `xkl-ws`.** The legacy spectral code was ported out of the X11 application into a re-entrant library behind a REST contract. The spectral slice reproduces **all five reference readings of the Motif application** (f0, RMS, every peak frequency, amplitude and hidden-formant flag). Those readings are pinned in `golden-motif-xkl.json` and checked over HTTP. The service also adds contour analyzers the desktop program never had (`energy`, `f0`, `zcr`, `spectrogram`), each tested against an independent reference. The F0 contour is pinned frame for frame to the slice's F0, at two sample rates. The service is a pure function of `(uri, analyses, params, range)`, with no notion of user or project (C8). A request for one analyzer or several shares a single decode and resample.

**2. The `xkl-ui` client is built around one rule: a single timeline.** Alignment is the product thesis, so the design is organised around it.
- **One `Timeline` (W6, W7).** It holds integer samples, never float milliseconds, and every lane derives its geometry from it. A test shows float32 ms cannot address a 17-minute recording. Even the detail panel builds its own `TimelineState`.
- **Pure-props components (W17).** `$app/*`, `$env/*` and stores are lint errors under `components/`, which keeps them embeddable in a Marimo notebook via anywidget.
- **Fidelity to the original (W25).** Display parameters come from the Motif source: Hann window, 9-level grey quantisation, the 9997.56 amplitude scale. The shortcut table is taken from the original's menus, and a test fails if the help list and the dispatcher disagree.
- **Bounded cost (W26, W27).** Request size follows lane width, not recording length, and contrast is anchored per file.
- **Beyond the original.** It draws the smoothed and LPC envelopes together (W32) and draws Klatt landmark point tiers as ticks (W33). Zero F0 is an unvoiced reading, so the contour line breaks there rather than gliding (W30).

**3. A DSP-agnostic orchestrator.** `api/` registers services as YAML endpoints and learns their abilities from `/capabilities`. A service that is down simply offers no analyzers, and a new one needs no recompile (W22). Analysis routes take a corpus *item name*, not a path, and path confinement is checked on the resolved path. Request logs are levelled the same way in both back ends (W29).

**4. Arrow IPC as the binary vector payload.** `xkl-ws` encodes every layer as an Arrow v2 stream (one row per frame, `int64` canonical-sample time, no hop or t1 columns). It serves it with `Accept: application/vnd.apache.arrow.stream`, content-addressed by `ETag` and `GET /results/{hash}`. The orchestrator forwards the `Accept` header and passes the body through byte for byte. Files are readable by `pyarrow` and DuckDB with no project code.

**5. Open corpus storage.** A corpus is a plain folder: same basename, different extension, so Praat, scripts and `git` work on it unchanged (W10). Separately, `s3-go-client` stores and retrieves corpora in a Garage S3 bucket, with idempotent upload, paginated listing and an offline fake-S3 test.

## Where the implementation is behind the design — read before quoting

| Claim | Reality today |
|---|---|
| **Corpus in local FS *or* S3 via the backend API** | Only the **local folder** is served by `api/corpus`. S3 exists as a standalone CLI library and as an off-by-default C++ client in `xkl-ws`. There is no storage interface in the orchestrator, no presigned upload (W16), and `xkl-ws` accepts only `file://` URIs. W10's "same layout is the S3 key layout" is a design property, not yet running code. |
| **Arrow IPC payload to the client** | Arrow works **service ↔ orchestrator**, but the shipped SPA requests and parses **JSON** (`layers[].values`). `apache-arrow` is not a UI dependency. W13's orchestrator transcoding (JSON for scalars, binary for 2-D layers) is unbuilt. One Arrow response carries one layer, so a multi-layer request returns `406`. |
| Remaining proposal scope | No SQLite or search index, no identity, no tier editing or ids (O1/W8 still open, so tiers are display-only), no SPA embedding in the Go binary, no desktop packaging (Wails, W51) or Caddy packaging. The relicense GPLv2 → MIT has landed (W20); the provenance of `pcode()`/`srsolv()` is still open. |

## Suggested next steps

1. Introduce a `Store` interface in `api/corpus`, with filesystem and S3 implementations built from `s3-go-client`. Let `xkl-ws` read `s3://` or presigned URLs.
2. Add `apache-arrow` decoding for the spectrogram layer, so a 2-D result stays binary end to end (W13).
3. Settle O1 and mint W8 annotation ids before any tier editing ships.

*Verified today: `go test ./...` passes in all 7 packages with tests; `vitest` 340/340 passes. The `xkl-ws` suite was not re-run.*
