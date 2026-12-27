# xkl-workshop — decisions

The master record of what is settled for `xkl-workshop`, and why. Reasoning and
the state of the world that produced these are in
[`design-review.md`](design-review.md).

Decisions are numbered **W1…** to avoid collision with `xkl-ws`'s **C1–C15**,
which remain authoritative in their own repository. Where this document cites a
`C` number, it is deferring to a decision already made there, not restating it.

**Status:** W1–W33 decided; W34–W47 decided 2026-11-01 from the designs in `design/`; W48 added with the first gateway slice; W49–W51 decided 2026-11-11 (licences for new cloud services, the proxy repository, the shared application module and the Wails desktop); W52 (bundled fonts), W53 (the name mxklab, and where the desktop keeps files) and W54 (open on the last annotation level) decided 2026-11-14; W55 (annotation rules in YAML), W56 (saving patches the file's own bytes) W57 (editing a label) and W58 (moving a boundary in one lane) decided 2026-11-15; W59 (boundaries that are one instant move together) and W60 (View and Edit modes, one lane at a time) decided 2026-11-17; W61 (closing the desktop window with unsaved edits) and W62 (containment rules in the annotation schema) and W63 (editing landmarks) and W64 (moving one boundary alone) and W65 (autosave, and the settings file begins) decided 2026-11-18; W66 (the app's icon in the task bar) and W67 (the cursor goes with what is moved), W68 (slices are remembered by the page), W69 (zoom and font size in the settings file), W70 (finding text in the labels), W71 (replace in the labels), W72 (taking an interval or a landmark out: the save and the model), W73 (deleting from the page), W74 (adding a landmark), W75 (intervals with no label), W76 (the Go code uses `encoding/json/v2`), W77 (cutting an interval in two: the save and the model), W78 (cutting an interval in two, from the page), W79 (a boundary stops at a landmark it would strand) W80 (where nested lanes disagree: listed, not enforced), W81 (Split and Merge), W82 (copy and paste) W83 (Cut) decided 2026-11-19 to 2026-11-26, and W84 to W86 (annotating from scratch: the JSON annotation is the editor's format, schemas carry lanes, the toolbar) W87 (how the editor moves onto it) W88 (the schemas live in their own repository, xkl-schemas) W89 (making an annotation from a schema) and W90 (the form that asks) W91 (lane commands) and W92 (a lane's nesting, written to its schema's file) and W93 (the schema file in an editor, and read again when it changes) and W94 (a lane of one's own, and a rename, followed into the schema's file) decided 2026-11-27, and W95 (Replace all beyond one lane; always ask before a lane is deleted or renamed) decided 2026-11-28, and W110 (New annotation in the editing bar; the keys list's height) 2026-12-01, and W111 (New annotation as a modal dialog) and W112 (one frame for every dialog) and W113 (the buttons of every dialog at its bottom right) and W114 (the annotation toolbar over a recording with no annotation) 2026-12-02, and W115 (New annotation waits for a save) and W116 (the workspace is kept and put back) 2026-12-02; W117 (a dragged span becomes an annotation, design 17) 2026-12-03; W118 (editing is done with a tool: Select, Insert or Delete, design 18) 2026-12-05, built 2026-12-06 to 2026-12-10; W49's open points were settled on 2026-11-12 (`tiny-auth-ui` and `tiny-auth-lib` MIT, `tiny-auth-ws` AGPL-3.0-only). Open items are in §3. Do not relitigate §2 without
recording a superseding W number.

---

## 1. The one-line version

`xkl-ws` stays an independent service and wins every argument about analysis
data. `xkl-workshop` is a single Go binary with an embedded SPA that owns
identity, corpora, annotations and search. Corpora are folders of files, the way
linguists already keep them. SQLite is metadata and a rebuildable index, never a
blob store. Everything targets Ubuntu Linux first. The `Timeline` object is
built before anything that draws.

---

## 2. Decisions

### Boundaries and process

#### W1 — `xkl-ws` is authoritative on analysis data formats

Where `xkl-workshop-proposed-implementation.md` and `~/xkl-ws/docs` disagree
about the shape, encoding, units or semantics of analysis output, **`xkl-ws`
wins without further discussion.** That covers Arrow schema v2, the tall
layer table, one IPC stream per layer, `int64` canonical samples, the absence of
`hop` and `t1`, waveform-by-URL, and the `/analyze` request envelope.

The proposal's flat `{time, f1, f2, f3, pitch}` JSON is **withdrawn**. It
discarded two facts that cost real effort to establish — a negative formant
frequency marks a *hidden* formant rather than an error, and `f0 = 0` is a real
unvoiced reading rather than a null — and it fused two layers with independent
hop rates into one row.

#### W2 — `xkl-ws` remains an independent repository and process

Not a submodule, not vendored, not linked. `xkl-workshop` consumes it over HTTP
against the contract in `xkl-ws-implementation.md` §4.7, and `xkl-ws` continues
along its own M1→M6 milestones and its own `CONTINUING.md` unchanged.

Three reasons, in order of durability:

1. It already has its own history, tests, baselines and continuation guide.
   Copying it in guarantees divergence.
2. `xkl-ws/legacy/` was **GPLv2** when this was written (now MIT, W20), so arm's-length
   separation over HTTP keeps the Go and Svelte licensing story clean. **This
   reason expires when W20 lands** — the other two do not, and W2 stands on
   them alone.
3. C8 already establishes that `xkl-ws` has no concept of a project, version or
   user. Nesting it in the application that owns all three invites that boundary
   to erode.

The agreed surface, restated for reference only — `xkl-ws-implementation.md`
§4.7 is the source of truth:

| Route | Purpose |
|---|---|
| `GET /health` | version, uptime, queue depth |
| `GET /capabilities` | analyzer registry, JSON Schema per analyzer |
| `POST /analyze` | the generic DAG engine |
| `POST /waveform` | preset: `analyses: [wave.pcm]` |
| `POST /spectral-slice` | preset: single frame centred at `t0` |
| `GET /results/{content_hash}` | immutable fetch of a prior result |

#### W3 — Ubuntu Linux first, everywhere

> **Extended by W39.** The desktop is local-first and single-user; the hosted profile is built from separate services. The Ubuntu-first rule stands.

> **Amended by W51:** the desktop shell is **Wails v3** (Go), not Tauri.

Every milestone's exit criterion is met on Ubuntu Linux before Windows or macOS
is attempted, in both `xkl-ws` and `xkl-workshop`. Desktop packaging — a Wails
shell (W51) plus a Drogon/Arrow sidecar, vcpkg on Windows, signing and notarization on
macOS, per-platform microphone permissions — is a **separate milestone with its
own budget**, not a build-target flag. The hosted web deployment ships first.

Consequence: nothing in the design may assume a local filesystem *or* assume its
absence. See W10.

#### W4 — Names are settled

| Name | Is |
|---|---|
| `xkl-ws` | the C++/Drogon DSP service. Independent (W2). |
| `xkl-workshop` | the Go binary + embedded SvelteKit SPA. |
| **concierge** | a *package inside* `xkl-workshop` — identity, sessions, preferences, corpus namespace. Not a service. |
| **tiers** | a *package inside* `xkl-workshop` — annotation tiers, import/export, search. Not a service (W9). |

`nb-ws` and `xkl-text-tiers` are **retired as names**. Where
`nb-ws-collaboration.md` says "nb-ws owns annotations", read "the `tiers`
package owns annotations".

#### W5 — Port map

| Port | Process |
|---|---|
| `5173` | Vite dev server (frontend only) |
| `8080` | `xkl-workshop` Go binary — SPA + `/api/*` |
| `3000` | `xkl-ws` (its existing `config/config.yaml` default; since 2026-11-14 listening on `127.0.0.1` only, not `0.0.0.0`) |
| `9000` | `s2-server` in local dev, Garage in production |

The proposal's `localhost:8001` for `xkl-ws` is withdrawn — `xkl-ws` already
listens on `:3000` and there is no reason to churn it.

---

### The frontend spine

#### W6 — One `Timeline` object is the single source of truth, and it is built first

Every lane — waveform, tiers, spectrogram, F0, energy, spectral slice — derives
its geometry from one object. No component computes its own
`(value / duration) * 100`. **wavesurfer.js is a consumer of the timeline, not
the owner of it**: it is driven by, and reports into, the shared state.

```ts
// src/lib/timeline/Timeline.ts — no framework imports, pure and unit-tested
export interface TimelineState {
  sampleRate: number        // canonical rate of the loaded source
  totalSamples: number      // int, exact
  viewStartSample: number   // int, left edge of the viewport
  samplesPerPixel: number   // zoom; > 0
}

sampleToX(t: TimelineState, sample: number): number
xToSample(t: TimelineState, x: number): number   // returns an integer sample
visibleRange(t: TimelineState, widthPx: number): { from: number; to: number }
```

**This is built before any lane exists**, with unit tests proving that
`xToSample(sampleToX(s)) === s` across the zoom range, and that a waveform lane
and a tier lane agree to the sample under zoom and scroll. It is the spine of the
entire product thesis; if it is wrong, four panels drift independently and the
failure is gradual and near-impossible to diagnose.

#### W7 — Units: integer samples in state, milliseconds on the wire

- **Application state and all rendering geometry use integer sample indices.**
- **Milliseconds appear only at the `xkl-ws` boundary**, because a client cannot
  know the canonical rate before it asks. This is C9/§4.3 verbatim.
- **A client never derives a frame index from milliseconds it sent.** The server
  echoes the resolved sample range in `_manifest`; that is what the client uses.
- Seconds are a **display format only** — produced by a formatter, never stored.

The proposal's `Interval { start: number; end: number }` in float seconds is
withdrawn. Replaced by the type in W8.

#### W17 — Components in `src/lib/components/` are pure, enforced by lint

Every component under `src/lib/components/` takes everything through `$props()`
and imports nothing that assumes a router, a page, an environment or an ambient
store. Concretely, these imports are **errors**, not warnings:

- `$app/*` — `$app/stores`, `$app/navigation`, `$app/environment`, `$app/paths`
- `$env/*`
- `$lib/stores/*`

Composition, routing and data loading live in `src/routes/`, which may import
anything. Components receive data and callbacks; they do not fetch.

The rule is added **on day one** as an ESLint `no-restricted-imports` override
scoped to `src/lib/components/**`, because it costs nothing now and is a rewrite
later. It buys two things: components testable in isolation under Vitest with no
SvelteKit harness, and the ability to ship the hero components as an ESM bundle
exporting `render({ model, el })` for anywidget/Marimo embedding.

#### W13 — Wire format: JSON inline for scalar tracks, binary for spectrograms

| Layer kind | Transport to the browser |
|---|---|
| F0, energy, ZCR, formant tracks, any scalar-per-frame layer | **JSON, inline** in the `/api/analyze` response |
| Spectrogram, LP spectrum surfaces, any 2-D layer | **Raw Arrow IPC or a packed binary**, fetched as a separate `ArrayBuffer` |

This is C13's `limits.inline_bytes` rule applied at the orchestrator: a 10 s
F0 + energy + ZCR set is around 12 KB and should never round-trip through object
storage, while a wideband 10 s spectrogram is around 2.6 MB quantized and must
never be JSON. The orchestrator performs the split, so the SPA does not need
`apache-arrow` on the critical path for the common case.

The Go orchestrator requests Arrow from `xkl-ws` in all cases (W1) and
transcodes scalar layers to JSON on the way out. Transcoding happens in exactly
one place, `backend/analysis/`, so the rule cannot drift per endpoint.

#### W14 — Rendering: canvas for aligned lanes, Vega-Lite for detached views

| Use | Renderer |
|---|---|
| Waveform, tiers, spectrogram, F0/energy overlays — anything on the shared time axis | **Canvas 2D** (WebGL only if measurement demands it), driven by W6 |
| Spectral slice at the cursor, F1/F2 vowel scatter, corpus-level plots | **Vega-Lite** |

Vega-Lite re-specs and re-renders on every pan, which is fatal for a lane that
must track a scroll at 60 fps. It is excellent for the detached analytic views,
which is where it stays.

---

#### W23 — The lanes are one picture: one timeline, one cursor, one gesture handler

Every lane on the shared time axis renders through W6's `TimelineState` and
shows the same instant. Three rules follow, and each was learned by breaking
it:

- **A lane is anything that can say where it starts and how many samples a
  pixel covers.** The detail panel builds its *own* `TimelineState`, centred on
  the cursor at a fixed span, and every drawing helper works unchanged. Nothing
  in it duplicates the waveform lane's geometry.
- **Gestures bind once, on the stack.** The wheel and the click were each bound
  in whichever lane was written first, so only the waveform answered them. Bound
  in two places they would fire twice for one notch. A structural test asserts
  `onwheel` appears exactly once in the tree and that no lane seeks on its own
  click.
- **A lane whose x axis is time carries `data-timeline` and draws the cursor.**
  The click handler finds the track through that attribute rather than by
  subtracting gutters from the page, and a test asserts every marked lane both
  accepts a cursor and draws one — accepting the prop and ignoring it is the
  state the tier lanes were in for weeks. The formant and spectrum panels are
  deliberately unmarked: their x axis is not time.

#### W24 — Two columns: time on the left, frequency on the right, not equal

The Motif application floats its windows; this docks them. The split is **3fr /
2fr**, not 50/50, because the halves want opposite things: the left column's
lanes are time axes whose resolution *is* their width — the spectrogram asks for
one frame per pixel — while the spectrum plot is frequency against dB and wants
height. Equal columns would cost the lanes a third of their time resolution to
give the spectrum width it has no use for.

Below 1100px the grid collapses to one column. `minmax(0, 3fr)` rather than
`3fr`: without it a canvas refuses to shrink past its intrinsic width and the
grid overflows the page instead of dividing it.

**A panel goes in the column whose axis it describes, not the one that produced
it.** The F0/formant readings are a text lane with no time axis, so they first
sat at the foot of the time lanes — where they had come from. They belong above
the spectrum plot: they name the very peaks it marks, the same array in the same
F1..Fn order, and matching a label to its arrow across the width of the page is
a cost paid on every cursor move. Moving them also removed two duplicated
messages — a failed slice and the "click a lane" prompt were each being rendered
in both columns.

#### W25 — Display parameters are read off the original, not invented

Where the port reproduces xkl, the *rendering* follows it too, and the values
come from its source rather than from taste:

| | From | Value |
|---|---|---|
| Waveform amplitude scale | `help.h:37` | `sample / 32767 × 9997.56` — why the axis reads 6000, not 19660 |
| Analysis window overlay | `xklspec.c:1826` | `1 − cos(2πi/sizwin)` — a **Hann** window, though the code calls it Hamming |
| Cursor label | `xspec_util.c:2363` | `"%.2f ms (%d)"` where the number is the **amplitude**, not the sample index |
| Spectrogram window | `set_defaults()` | 6.4 ms — *wideband*; 25.6 ms narrowband is offered on `u` |
| Spectrogram contrast | `xspec_util.c:428,1443` | linear stretch over `maxmag − minmag`, then **quantised to `numcol = 9` grey levels** |
| Lighten / darken | `xkl.c:2647` | slides *both* ends by 2 dB — it is not a widening |
| Key bindings | `xkl.c` `entries[]` | the Time, Spectrum and Audio menus verbatim |

The quantisation is most of what makes the original's spectrogram look
"stylised"; it is a posterise, not a gamma curve. Two things would have been
wrong if taken from the names instead of the code: the window is Hann, and the
parenthesised number in the cursor label is an amplitude.

#### W26 — Contrast is anchored per file, not per view

The spectrogram's shading window is anchored on the loudest value seen **for the
file**, held across zooms, not on the maximum of the data in view. Anchoring per
view loses the white background as you zoom in, because a narrow view spans less
than the shading range is wide and nothing in it reaches the floor — measured at
57% of cells near-white over a whole file and 0% over 40 ms of a vowel.

The original does not have this because `minmag`/`maxmag` are absolute. A held
anchor gives the same stability without asking anyone to choose dB values, and
it is what makes two views of one file comparable at all. It resets when the
*analysis* changes — window or DFT size produce different dB values — and never
when the view changes.

#### W27 — A request costs the width of the lane, not the length of the recording

The spectrogram asks for the **visible range** at a hop matched to the zoom, and
widens that hop until `frames × channels` fits a budget. So a request is the
same size for six seconds or twenty minutes, and C13's inline limit is never
approached. Channels grow with the sample rate (32 at 10 kHz, 256 at 44.1 kHz),
so the budget binds only on wide views of high-rate material, which is the one
case that cannot fit.

The window stays at the original's 6.4 ms at every zoom; it is the **hop** that
grows. That required relaxing `hop ≤ window` in the analyzer — a rule copied
from energy without thinking, where it is right because a hop past the window
would skip signal. For a picture, a hop longer than the window is decimation,
which is exactly what the original does when drawing a long file into a finite
display.

#### W28 — Themes: three grounds, one data palette each, checked by test

Sand, Light and Dark, chosen explicitly; `prefers-color-scheme` decides only the
first view, before anyone has chosen. Every colour is a token defined in all
four palette blocks, and tests enforce what cannot be seen by reading:

- every `var(--x)` used anywhere is defined in **every** palette;
- no component hardcodes a hex colour;
- the spectrogram ramp is **monotonic in luminance** — if it dips, louder draws
  lighter and the picture stops meaning "more ink is more energy", silently and
  only in the theme someone edited;
- the ramp's quiet end equals `--surface`, so an empty spectrogram is the colour
  of the lane it sits in;
- every ramp stop is authored as hex, because `getComputedStyle` returns a
  *custom* property as authored — reading `--surface` gives `#f9f2e4`, and a
  number regex finds `[9, 2, 4]` in it. That painted the whole lane black while
  every test passed, because the tests only fed it `rgb()` strings.

The paper themes draw in black with greyscale spectrograms, as the Motif
application does. Colour is left to mean one thing: the cursor.

**The dark spectrogram is a heat map in the wordmark's own hues** — five stops,
`--gram-1` … `--gram-5`, from the lane's near-black surface through indigo and
violet to a warm rose and a pale gold peak. It is `inferno`'s shape (dark, inky
low end; a long violet-to-magenta middle; heat only at the top) drawn in
Pontormo's register rather than in a colormap's saturated primaries, so the
lane and the logotype belong to one palette.

Two consequences worth stating, because both look like omissions:

- **Teal and olive are deliberately absent**, though the icon has them. They are
  the two *brightest* hues in the wordmark (L ≈ 0.52 against rose's 0.41), so
  placing either mid-ramp would force everything above it brighter still and
  push the top toward white. The peak has to be the one unmistakably brightest,
  warmest thing on the lane; a rainbow that is also a heat map can only spend
  its cool hues where the energy is low.
- **Five stops, not four.** `rampColor` spreads stops evenly over the intensity
  range, and four cannot hold surface → indigo → violet → warm → gold without
  one leg turning to mud. The paper themes gained a fifth grey to match; they
  stay greyscale.

The stops were chosen against the invariants rather than by eye — luminance
strictly rising, span ratio 13.5 where the test demands more than 6 — and the
scan that checks every token is defined in every palette now also reads
`getPropertyValue('--x')`, which is how the spectrogram asks for its ramp. It
had only matched `var()` and `read()`, so the gram stops had never been covered
by it at all.

**The favicon is the one exception, and it cannot be otherwise.**
`static/xklab-icon.svg` carries the five wordmark hues as literal hex, because a
favicon is rendered by the browser chrome, outside the document: no custom
property reaches it, and a `var()` there draws nothing at all. It carries two
sets — the light palette and the dark — switched by a `prefers-color-scheme`
query inside the file, because the tab strip is the browser's ground and not the
app's. `icon.test.ts` holds every stop to `theme.css`, since nothing about a
stale favicon looks wrong: it renders, at 16 pixels, in a palette that used to
be current.

It is declared in `app.html` and served from `static/`, not imported. Both
halves of that were found by building it the other way: a `<svelte:head>` link
exists only after hydration, so `index.html` went out with no `rel="icon"` and
the browser fell back to a 404 on `/favicon.ico`; and an import of an asset this
small is inlined by Vite as a base64 `data:` URI, which is a poor host for a
media query the browser is meant to evaluate.

#### W30 — A contour is a lane; a reading is a number. Both, never one standing in for the other

Energy shipped as text boxes on a tier lane — every twenty-fifth frame, labelled
in dB. That is a readout wearing a lane's clothes: it shows no shape at all, and
the number on a box is right for one instant in twenty-five. The layer was
always fetched whole; only the drawing threw it away.

So every per-frame scalar now draws as a **line over the shared timeline**, with
the value at the cursor in the gutter. The line answers "what is the shape of
this"; the gutter answers "what is it here", for the frame the cursor is
actually on. `TraceLane` is generic because energy and F0 differ in unit,
colour, and one thing below — nothing structural — and two lanes that are nearly
the same drift.

**The one thing below: zero can be a reading.** F0 of 0 means *unvoiced*, not
"no pitch was found". Drawn as a pitch it sits on the floor of the lane; drawn
through, it joins the pitch before a silence to the pitch after and invents a
glide nobody spoke. The line has to **break** — `gapBelow`, tested in both
directions, because the mirror mistake (a `gapBelow` copied onto energy, whose
dB values are all negative) erases the entire lane.

Two properties follow the rest of the stack: the range is taken over the **whole
layer**, not the visible part, for W26's reason — a range that re-fits as you
scroll makes a quiet passage look like a shout; and the cost is bounded by the
**width of the lane** (W27), since a second point in the same pixel column
cannot be drawn.

**A contour needs a scale, or it is a shape with no units.** Each lane labels
its gridlines and prints the span it is drawn against in the gutter, under the
cursor reading — `-54 … -14 dB`, `82 … 302 Hz`. Three details are deliberate:

- The tick labels are drawn **on the canvas at the left edge**, the way the
  waveform lane labels its amplitude axis. An axis column beside the gutter
  would be the tidier layout and would widen the gutter — and the gutter width
  is exactly what makes `sampleToX` land on the same pixel in every lane, so
  that track would slide out of line with all the others.
- The lanes are **38px against the waveform's 160 and the spectrogram's 180**,
  and the ratio is asserted rather than the number. Those two are what the page
  is *for*; a contour tall enough to compete with them states a hierarchy by
  accident. The gridline count follows the height for the same reason, so a
  short lane is not crowded with labels it has no room for.
- The legend takes the **range**, not the values, so it cannot report anything
  but what the axis shows. Computed from the layer a second time it would drift
  from the gridlines — and `traceRange` pads a flat layer, so the two would
  differ precisely where a reader most needs the number.
- An **ellipsis**, not a dash. These ranges are routinely negative, and
  `-54 - -14 dB` is three minus signs in six characters.

#### W31 — F0 was only ever an instant; the contour is the same computation on a grid

Asked where F0 came from, the honest answer was: from the **spectral slice
only**. `xkl_getf0` runs as a by-product of `/spectral-slice`, so the UI could
show a reading under the cursor and nothing else. No analyzer ever ran it over
a grid, so there was no contour to plot.

`xkl.f0.v1` is that same computation on the absolute grid (C9) — `quickspec`
with `type_spec = DFT_MAG`, then `getf0` — and it shares `XklSizfftFor` with the
slice rather than choosing its own DFT size. That sharing is load-bearing:
`getf0` reads harmonic spacing off a magnitude spectrum, so a different bin
width gives a different answer from identical samples, and the UI shows **both
numbers at once** — the contour lane and the cursor's F0 readout. A drift would
be visible to the user and invisible to every other test.

`test_f0_matches_slice.py` pins it, frame for frame, and it runs at **two sample
rates on purpose**. 25.6 ms is 256 samples at 10 kHz and 410 at 16 kHz, which
take *different* DFT sizes — 256 and 512. A single-rate test at 16 kHz passes
against a contour that hardcodes 512, which is exactly the bug it exists to
catch; that was found by injecting it and watching the test stay green.

The default window is the **slice's 25.6 ms, not the spectrogram's 6.4**.
Copying the neighbouring analyzer's defaults is the obvious mistake and has its
own test: a wideband window cannot resolve a harmonic series, so `getf0` on one
is not a coarser answer to the same question but an answer to a different one.

The UI fetches F0 in a **separate request** from energy. One combined request
would be the usual advice — decode once, share the PCM — but it would also make
the energy lane depend on an analyzer that older services do not have. W22 says
capabilities are discovered; the graceful outcome is a page missing one lane,
and the PCM cache makes the extra round trip nearly free.

#### W32 — Both spectral envelopes at once, and the LPC order is the analyst's to set

The Motif spectrum window holds **one** representation at a time — `s` smoothed,
`l` LPC — so comparing them means flipping between them and remembering. The
smoothed spectrum follows the signal; the LPC envelope follows a *pole model* of
it. Where they disagree is exactly where the model is deciding something, and
that is the thing you cannot see by flipping. So `L` draws both, in two colours,
which the original cannot do and which is the reason to have them.

**The order is a real parameter, and its bounds are the original's.** `params[NC]`
is the predictor order handed to `pcode()`, so it sets how many resonances the
envelope can have — roughly one per pair of coefficients. Lowering it is how an
analyst asks the model to commit to fewer formants, and measured on
`heavens.wav` at 170 ms it does exactly that: 4 coefficients finds 2 peaks, 6
finds 3, 14 finds 4. The range **2–20, default 14** is not a guess — it is
`xkl.c:224`'s own table entry, `{INT, "n", 2, 20, 14, "# of coefficients in
analysis for LPC"}`, which is also where the `n` key comes from (W25).

Three rules keep the two curves honest:

- **The peaks belong to one curve.** They are its maxima, so marking both would
  put two arrows on one formant and leave the formant lane unable to say which
  set it listed. With both up, **LPC owns them** — the pole model's maxima *are*
  its formant estimates, which is what you turned it on to read.
- **The legend is in the curves' own colours.** Two envelopes with a plain-text
  key make the reader match a word to a line from memory.
- **The order is rejected out of range, never clamped.** A substituted order
  returns an envelope answering a question nobody asked, with nothing in the
  response recording the substitution.

**A panel that resizes under the reader is a panel they lose their place in.**
The readings lane wraps a variable number of chips, and the peak count changes
between adjacent frames — `golden-motif-xkl.json` records a 2219 Hz peak
vanishing over a 2 ms cursor move — so every step shoved the spectrum plot up or
down the page while someone was looking at it. It now has a constant height with
room for three rows, and it is rendered **always**: hiding it when there is no
slice was the largest jump of all, since within half a window of either end
there never is one. It scrolls rather than clips, because losing a formant
silently is worse than a scrollbar.

**The legend is the control.** The keys are the original's and they stay, but
nothing on screen named them — a reader had no way to discover that `s`, `l` and
`L` exist at all. A checkbox beside each curve's own name, in that curve's
colour, needs no documentation: what you can see is what you can switch. The
boxes follow what was **requested**, not what has arrived, or every cursor move
would blink them off and on again while the next slice was in flight.

Two details the control brought with it. The page ignores shortcuts while focus
is in an input — correct, or typing in a dialog would drive the cursor — so a
clicked checkbox would silently disable `s`/`l`/`L`/`n` with no way to know why;
it blurs itself after a *pointer* click (`detail > 0`) and keeps focus after a
keyboard one, so tabbing still works. And the mode has **one** encoding: the
four-valued enum and the two booleans convert through one tested pair of
functions, because a second conversion written inline is how they start to
disagree.

`--spectrum-lpc` is the wordmark's teal in every palette — a hue already defined
and already tested, so the second curve does not introduce a colour the theme
tests have never seen. This is the one lane where colour distinguishes *data
from data* rather than marking the cursor (W28): the spectrum plot is the only
place two curves of the same kind are drawn together, and telling them apart is
the whole point of drawing them.

#### W33 — A landmark is a tick, not a zero-length span, and it is most of the annotation

Praat point tiers (`TextTier`) were parsed, **counted**, and discarded — the UI
reported "8 point tiers not shown". A count of what a reader cannot see is not a
feature. In this corpus it meant showing **two of ten tiers**, and the eight
missing ones are the Klatt/Stevens landmarks (`G`, `V`, `Nc`, `Nr`) — the layer
this application exists to look at.

| level | interval | point |
|---|---|---|
| `…_LEXI` | 2 | 0 |
| `…_LEXI_LM` | 2 | 1 |
| `…_LEXI_LMm` | 2 | 2 |
| `…_LEXI_LMm_VG_C_N_G` | 2 | 7 |
| `…_LEXI_LMm_VGm_C_N_G` | 2 | **8** |

**A point is not an interval with `t0 == t1`.** It marks an *event*, so it draws
as a tick rather than a box with two edges; a box invites reading a duration
into it that nobody annotated. Praat agrees — a point's fields are `number` and
`mark`, not `xmin`/`xmax`/`text`, which is exactly why a reader written for
intervals sees nothing at all in a point tier.

**Every tick is drawn; only labels are thinned.** `VG Place` in `MGDB_003` holds
195 marks across 4.1 seconds — four of them inside three milliseconds — with
labels like `<m_back>`. The density *is* information, so dropping crowded marks
would show a sparser corpus than the one on disk. Thinning is greedy and
left-to-right, so the label you can read belongs to the tick you are looking at,
and an unnamed mark never consumes a label's space — otherwise a tier of
unnamed marks would silently suppress the labels of the named ones beside it.

The **canvas measures its own labels**: the module doing the thinning cannot
know the font, and a guessed width is how labels either overlap or vanish for
no visible reason. The cursor readout names a landmark only within a few
**pixels** — a readout that always shows something is a readout nobody trusts —
and clicking a tick seeks to where the annotator put it rather than to the pixel
that was hit.

**Stepping treats both kinds as one problem.** An interval tier and a point
tier look different — spans against instants — and are not: each offers a
sorted list of samples the cursor can land on, its starts or its marks. One
function (`tiers/step.ts`) serves both, which is what keeps the two lanes
behaving identically under the same key. Two rules in it are load-bearing:

- **Strictly greater, never nearest.** Landing on a boundary and pressing
  forward again must move. A step that can return where it started looks like a
  key that does nothing, and the reader presses harder.
- **Null at the ends, not wrapping and not clamping.** Wrapping sends a reader
  back to the beginning of a tier without saying so; clamping makes the key look
  broken at the exact moment it is telling the truth. The buttons disable
  instead, so a tier's extent is visible rather than discovered by pressing.

`<` and `>` step the **active** tier, marked in the stack — with ten lanes on
screen, which one a key moves cannot be guessed. Clicking a lane or its buttons
makes it active, and the active tier is remembered **by name**, so switching
annotation level does not silently point the keys at a different tier. The
label comes free: a step lands exactly on the annotation, and each lane's gutter
already names what the cursor is on.

**The active lane is outlined, not recoloured.** Stacked lanes drop their top
border so two neighbours do not draw a double rule between them — and a border
that is not there cannot be recoloured, which left the active lane missing its
top edge. An `outline` with a negative offset is drawn on all four sides
regardless, sits inside the element, and takes up no space, so marking a lane
active never nudges the stack by a pixel.

**Stepping captions the spectrum.** A step re-analyses the slice, and the
question that follows is always "of what?" — so the active tier's name and the
annotation's text sit in the spectrum legend, in the annotation ink
(`--wave-progress`, the colour its own ticks are drawn in) so the caption and
the lane it came from read as one thing. Only the *active* tier: ten lanes can
be on screen, and naming all of them beside the plot would be a second copy of
the stack rather than a caption for it.

`spanAt` is half-open, `[start, end)`, and that is what makes stepping and
reading agree: a step lands on a start, so the label it reports should be the
one it moved to rather than the one it just left.

**The annotation stack is the part that gives way.** A corpus decides how many
tiers a file has — ten here, and nothing caps it — while the window decides how
much room there is. Only one of those is knowable in the layout, so the tier
stack scrolls inside a height sized against the **viewport**
(`clamp(6.5rem, 32vh, 24rem)`) rather than against a tier count. The floor keeps
three rows usable on a short window; the ceiling stops a tall one handing the
annotation more space than the spectrogram. The waveform, the spectrogram and
the spectrum are what the page is *for*, and they stay put.

This is **W23's one exception**: a scrollable region that ignored the wheel would
be broken by every expectation a reader brings to a page. While it has a
scrollbar it owns the wheel **completely**.

The first rule here was narrower — absorb only *while there is still room to
scroll*, so the wheel was never dead over a lane — and it was wrong. Reaching
the bottom of the tier list and carrying on handed the same gesture to the
cursor, and the time line jumped mid-scroll. A surprise **inside** a gesture is
worse than a wheel that does nothing at the end of a list, which is what every
other scrollable region on the web does anyway.

What still falls through is a stack with nothing to scroll: no scrollbar, no
ownership, and the lanes behave exactly as they did before any of this existed.
That boundary is a static property of the view rather than something a gesture
can cross, so it surprises nobody. The rule is kept honest by keeping scroll
position out of the module entirely — a test asserts the source never mentions
`scrollTop`, because a function cannot be asked about what it was not given.

Scrolling created a hole and closing it is part of the feature: with ten tiers
and six visible, pressing `<` on a tier scrolled out of view moved the cursor
and showed nothing. The stepped tier is scrolled into view, `block: 'nearest'`
so a lane already on screen does not jump to the middle on every press.

Still display-only: no identifier is minted here either. O1 stands.

#### W29 — A log level filters requests, not startup; severity comes from the request

Every service takes a level — `info`, `warn`, `error` — and it decides which
**request** lines are written. It never gates startup. What a process is, which
port and corpus it has, how many work threads, and *what level it resolved to*
are logged at every level, because an empty log and a quiet log are
indistinguishable from the outside, and a log missing its first lines cannot be
interpreted at all.

A request's severity is a property of the request, not of the configured level:

| | |
|---|---|
| `error` | the request failed — status ≥ 400 |
| `warn` | slower than 500 ms, or over 1 MiB in or out |
| `info` | routine |

and the level is the **floor**. So `warn` means exactly what the word suggests
— the requests something could be wrong with — rather than an arbitrary subset,
and `info` is all of them. One rule, readable in both directions: from a line to
why it is there, and from a level to what it will show.

Both thresholds are **strictly greater**, and that is a tested property rather
than an implementation accident: "takes more than half a second" and "above a
limit" both read that way, and the other reading is just as plausible.

Three specifics worth keeping:

- **1 MiB is C13's inline limit, on purpose.** `xkl-ws` already reasons about
  that number as "too big to inline". A second, different size meaning "big"
  would be two answers to one question.
- **`XKL_LOG_LEVEL` beats the config file**, which is how `dev.sh` runs one
  service quieter than another without editing a file that is checked in — and
  why the startup line says *where* the level came from. A level exported in a
  shell three terminals ago is exactly the thing that makes a log look broken.
- **Each line says why it is there** (`why=resp-bytes`). Without it a lone
  `warn` is a puzzle: every number is on the line, but which one crossed a
  threshold is left to the reader to work out against limits they would have to
  go and look up.

The rule is **implemented twice** — `xkl-ws/src/service/log_policy.h` and
`api/logging` — because the services are different languages in different
repositories. Both have tests stating the same properties, including the case
that motivated the whole thing: the orchestrator's five-second `/capabilities`
poll is present at `info` and absent at `warn`. That duplication is the cost of
the two-process split (W2); two services logging by different rules cannot be
read side by side, and `dev.sh` interleaves them into one terminal constantly.

Vite is the exception and is left alone: it has its own `--logLevel` with the
same three words, but at `warn` it also drops its startup banner. `dev.sh`
prints the URL itself so the invariant survives at the script level.

**Logs are truncated per session.** `dev.sh` clears the whole `logs/` directory
at start, not just the files it is about to write — otherwise a `--no-ui` run
leaves the previous run's `ui.log` looking current, which is worse than no log.

### Storage

#### W10 — Corpora are folders of files; the database is never a blob store

> **Amended by W34 and W39.** The same-basename layout stands; the annotation file is native JSON, several variants per recording are allowed, and the identical tree is the S3 layout under `users/<id>/` and the desktop `~/.mxklab`.

Waveforms, annotations and analysis output live as **files**, following the
convention every linguistic corpus already uses: **same basename, different
extension.** SQLite holds metadata and an index, and nothing that is not a
scalar.

The distinction that drives the layout is **authored versus derived**:

```
corpus/italian-vowels/
  utt001.wav              audio                          authored
  utt001.tiers.json       annotation tiers (W8)          authored
  utt001.meta.yaml        speaker, licence, consent      authored
  utt002.wav
  utt002.tiers.json
  ...
  .xkl/
    blobs/<content_hash>.arrow    analysis output        derived, disposable
```

- **Authored files sit beside the waveform with the same basename.** They are
  what a user would expect to find, copy, diff, and hand to Praat. They are the
  corpus.
- **Derived files are content-addressed under `.xkl/blobs/`**, keyed by the same
  hash `xkl-ws` computes (`sha256(source ‖ type ‖ params ‖ deps)`, §4.6). They
  are a cache: deletable at any time, regenerable from the authored files, and
  safe to `.gitignore`. Content addressing is what lets two parameter settings
  coexist without a naming scheme.
- **The same path layout is the S3 key layout.** In the hosted profile the
  corpus root is an object-store prefix and the paths above become keys
  verbatim. One addressing scheme, two backends — this is what makes W3's
  "assume neither a filesystem nor its absence" achievable.

Nothing about this is negotiable per-deployment: the desktop and hosted profiles
differ in *where the root resolves*, never in *what the layout is*.

#### W11 — SQLite is metadata plus a rebuildable index

> **Superseded by W35 and W40.** No SQL remains. Search is a derived, rebuildable index owned by `tiny-finder-ws`, and the principle that an index must be droppable and rebuildable from the store is kept.

One SQLite database holds:

- application configuration
- user identity, preferences, sessions (W12)
- corpus and waveform metadata: duration, sample rate, channels, format,
  speaker, licence, consent, retention
- **a full-text index over annotation tiers, for search across files**

It holds **no waveform samples, no analysis output, and no tier content of
record.** The `.tiers.json` sidecar is the source of truth; the index is a
derived view of it.

Because the sidecars can be edited outside the application — by Praat, by a
script, by hand — the index must be able to detect that it is stale and repair
itself:

- Every indexed file carries `(path, size, mtime_ns, sha256)`.
- The corpus is reconciled on open, and on demand.
- A mismatch re-parses that file. A missing file drops its rows.
- **The entire index is droppable and rebuildable from the corpus folder**, and
  there is a command that does exactly that. If rebuilding is ever not possible,
  something has been stored in the wrong place.

The nb-ws v1 plan of BadgerDB for analysis batches plus SQLite for annotations,
and its Postgres server profile, are **superseded**: SQLite only, in both
profiles. Recorded as a deliberate simplification, not an oversight.

#### W8 — Annotation identity and provenance exist from the first annotation ever saved

> **Amended by W34.** The file of record is the native JSON annotation (`<name>.annot.json`, schema `xkl.annotation/1`), not `.tiers.json`. Ids, provenance and the reserved `rev`/`base_rev` stand; provenance is now set by the server per revision (W38). Recording metadata becomes JSON, not YAML.

`nb-ws-collaboration.md` §2.1 identifies this as the one decision that cannot be
retrofitted: annotations created without stable ids are **permanently
unmergeable**, because there is no way to distinguish "one annotation whose
boundary moved" from "two annotations that happen to be near each other". A
human can guess; software cannot.

Adopted in full, now, at zero cost. `.tiers.json` interval shape:

```jsonc
{
  "schema": "xkl.tiers/1",
  "source": { "basename": "utt001", "sample_rate": 16000, "total_samples": 204800 },
  "tiers": [
    {
      "id": "01J...",                  // UUIDv7 or ULID — never v4 (§2.0)
      "name": "Phone",
      "type": "segmental",
      "intervals": [
        {
          "id": "01J...",              // §2.1 — stable across every edit and export
          "start_sample": 3200,        // int64, canonical rate (W7)
          "end_sample": 14400,
          "label": "a",

          "created_by": "gio@…",       // §2.2 — provenance
          "created_at": "2026-08-22T14:00:00Z",
          "modified_by": "gio@…",
          "modified_at": "2026-08-22T14:00:00Z",
          "tool": "xkl-workshop/0.1",

          "rev": 1,                    // §2.3 — reserved, unused in v1
          "base_rev": null
        }
      ]
    }
  ]
}
```

And per waveform, in `utt001.meta.yaml`, per §2.5:

```yaml
licence:   CC-BY-4.0          # SPDX identifier or free text
consent:   research use, derived-data only
retention: null               # any expiry the consent carries
```

v1 only **stores and displays** these; nothing enforces them. But a corpus
recorded without them cannot later be shared with confidence, because nobody
will know what was agreed. The engineering point is narrow and the cost is a
handful of fields.

§2.4 — retention is `max(N most recent, the last synced base)` — is inherited
but inert in v1, since v1 does not sync.

#### W9 — Annotation tiers are a package inside `xkl-workshop`, not a service

> **Superseded by W41.** Annotation logic runs in client-side TypeScript packages; the orchestrator stores and structurally validates the objects and contains no tier package.

The `tiers` package is compiled into the Go binary. It shares `storage`, `db`
and `config` with the rest of the orchestrator, and annotation edits are
transactional with the index in W11 — a network hop between them buys nothing
and costs consistency.

It sits behind a Go interface so it *could* be extracted later, and it is
exercised through that interface in tests.

One distinction the proposal blurred and this decision preserves: **tier CRUD,
import/export and search are orchestrator work; forced alignment and automatic
annotation are DSP** and belong behind the service registry alongside `xkl-ws`.
They are not the same component and must not be merged because they both have
"annotation" in the sentence.

#### W19 — Tier layers may be embedded in Arrow/Parquet exports, one-way, as rows

A corpus export **may** carry its annotation tiers inside the Arrow or Parquet
file alongside the acoustic layers, so the file is self-contained and DuckDB can
join labels against acoustics in one query — *"F1 and F2 at the midpoint of
every /a/ in the corpus"*. That query is a large part of why the format exists,
and it is impossible when the labels live in a JSON file the engine cannot see.

**The copy is a snapshot, and the flow is one-way.**

```
.tiers.json  ──export──▶  .arrow / .parquet
     ▲                          │
     └──── never read back ─────┘
```

W10 stands unchanged: `.tiers.json` is the source of truth. The embedded copy is
never authoritative, never edited, never merged back. The export stamps
`xkl.tiers.source_sha256` in the schema metadata so a consumer can tell whether
the snapshot still matches the sidecar — and when it does not, the answer is to
**re-export, never to reconcile**.

**Embedded as rows, not as a text blob.** This is `xkl-arrow-schema.md` §8's
"annotations stay as rows", applied to the export:

| Column | Type | Note |
|---|---|---|
| `tier` | `dictionary<int32, utf8>` | denormalised onto every row |
| `tier_type` | `dictionary<int32, utf8>` | segmental / lexical / prosodic / custom |
| `id` | `utf8` | the W8 UUIDv7 — **required**, see below |
| `start_sample` | `int64` | canonical rate, the same absolute grid as every other layer (C9) |
| `end_sample` | `int64` | |
| `label` | `utf8` | variable length |
| `created_by` | `dictionary<int32, utf8>` | |
| `modified_at` | `timestamp[us, UTC]` | |

Three consequences worth stating, because each one is a mistake that looks
reasonable:

- **Not a text buffer.** Embedding the tiers as one opaque blob buys file-count
  reduction and nothing else — `zip` already does that. Columns are what make
  the join work, make a time-range query a range scan, and let an engine filter
  `WHERE label = 'a'` without parsing anything.
- **No fixed-width padding.** `simplified-arrow-schema.md` mentions "256 bytes
  for text annotations"; that is not needed. Arrow `utf8` is variable-length by
  construction (values buffer + offsets buffer), so a one-character phone label
  costs one byte. Dictionary-encoding `tier`, `tier_type` and `created_by` makes
  the repeated columns near-free, which removes any argument for stripping
  provenance out of the export.
- **`id` is not optional.** Without it the export is a dead end: a row cannot be
  traced back to the annotation it came from, and can never be merged on. It is
  the one column that cannot be reconstructed after the fact — the same
  reasoning as W8 itself.

**The export flattens, so two things need a home.** `.tiers.json` is nested
(tiers contain intervals); the export is flat, one row per interval. Tier-level
attributes are therefore denormalised onto every row (`tier`, `tier_type`), and
**a tier with zero intervals vanishes entirely** unless it is also recorded in
schema metadata. Record the full tier list in `xkl.tiers.names` so an empty tier
survives the round trip as a fact about the corpus.

**This does not replace the SQLite index (W11).** The two answer different
questions and are complementary, not redundant:

| | Engine | Question |
|---|---|---|
| W11 | SQLite over the sidecars | *"where does the word `casa` appear in my corpus?"* — interactive, incremental, always current |
| W19 | DuckDB over the export | *"what are the formants of every /a/ across 400 files?"* — analytical, joins against acoustics, a point-in-time snapshot |

---

#### W21 — One repository, two trees: `api/` and `ui/`

> **Extended by W36.** The repository also holds the TypeScript annotation packages; `tiny-auth-ws`, `tiny-finder-ws` and their companions are separate repositories.

`xkl-workshop` holds both halves of the application:

```
api/   Go orchestrator. Identity, corpora, annotation tiers, search, the
       registry of DSP services, and the embedded SPA.
ui/    Svelte SPA.
```

One repository rather than two, because the SPA is **compiled into the Go
binary** — they ship as one artifact and their versions cannot usefully
diverge. That is the opposite of W2's reasoning for `xkl-ws`, and deliberately
so: `xkl-ws` is a separate process with its own release cadence, whereas the
SPA has no existence apart from the binary that serves it.

The SPA build output is copied to `api/web/` for embedding and is **generated,
not tracked** — a build artifact in git would be a second source of truth for
the same bytes.

Naming: the SPA is `xkl-workshop/ui`, not a separately named component. The
`xkl-ws` documents refer to an `xkl-svelte-ui` and an `xkl-concierge`; those
predate W4 and are the same two things under older names.

#### W22 — The service registry is YAML for endpoints, `/capabilities` for schemas

**Resolves O2.**

```yaml
services:
  - name: xkl-ws
    base_url: http://localhost:3000
    health: /health
```

The orchestrator reads that list, then calls each service's
`GET /capabilities` at startup and on a timer to learn what analyzers it
offers, with what parameters and what JSON Schema.

**The YAML never carries schemas.** A registry that hardcodes them describes
the service it was written against, not the service that is running — and the
two drift silently, because nothing fails when they disagree. `/capabilities`
already exists in `xkl-ws` and is specified as the contract a client validates
against (§4.7), so duplicating it in configuration would create a second
authority for the same facts.

Consequences worth stating:

- **A service that is down is a service with no analyzers**, not a crash. The
  orchestrator serves what it can and reports the rest as unavailable.
- **Capabilities are refreshed, not cached forever.** A service that gains an
  analyzer becomes usable without restarting the orchestrator.
- Adding a DSP service is a YAML entry plus a restart of nothing but itself,
  which is what "register and deploy microservices at runtime" in the original
  proposal was asking for.

---

### Identity

#### W12 — Email-keyed identity, no passwords, no SuperTokens

> **Superseded by W44.** Verification is now required: passwordless email code and magic link, per-device 30-day grants, in the separate `tiny-auth-ws` service.

SuperTokens is removed entirely. It is not a library — its core is a separate
service with its own datastore, which contradicts "single Go binary" and
"SQLite" in the same breath, and in desktop mode authentication is meaningless.

Replaced by a small Go package, `backend/concierge/`, roughly:

- The user supplies an **email address**, which is the identity key. Nothing
  else. No password, no hashing, no reset flow, no session tokens beyond an
  opaque cookie.
- A `users` row is created on first sight of an address.
- Sessions and preferences hang off `user_id` in the same SQLite database.
- Everything is behind an `Identity` interface so the trust model can change
  without touching call sites.

**Stated plainly: in v1 the email is a claim, not a proof.** That is correct for
the desktop profile and for a single-user or trusted-group deployment, which is
what v1 targets — and it matches nb-ws v1's "no accounts, no sharing, no merge".
It is *not* sufficient for a public multi-user deployment on
`officinavoce.it`, where anyone could type anyone's address.

So, applying the same reserve-the-column logic as §2.3, the schema carries from
day one:

```sql
email_verified_at  TEXT     -- RFC3339, NULL in v1
auth_method        TEXT     -- 'claimed' in v1; 'magic-link' later
```

Adding magic-link verification later then means adding a handler and a mail
sender, not a migration that has to guess at history. A magic-link
implementation over this schema is on the order of 200 lines — still less
infrastructure than SuperTokens, and it keeps the single-binary property.

Whether the hosted deployment stays private or opens up is the trigger for that
work; it is not needed to ship v1.

#### W20 — The legacy `xkl` sources are relicensing GPLv2 → MIT, on a coordinated release

> **Authoritative status record:** `~/Notes/Xkl-License-Status-August-2026.md`
> (private). This entry records the *engineering* consequences; that note
> records where the agreement actually stands.

The legacy project's authors have agreed to relicense `speech-coder/xkl` from
GPLv2 to **MIT**. It lands coordinated with the simultaneous release of `xkl`,
`xkl-ws` and `xkl-workshop`, under the current core maintainer.

**Landed (2026-12-05):** upstream `lucadn/xkl` now carries an MIT `LICENSE`;
`xkl`, `xkl-ws` and `xkl-workshop` each got an MIT `LICENSE` file. The text below
records the reasoning from before the flip. The f2c `pcode()`/`srsolv()`
provenance item is still open.

**What it changes.** The real benefit is W3: an MIT `libxkl-core` can be shipped
inside a desktop bundle (Wails, W51) with no copyleft obligations on the surrounding
application and no written-offer-for-source requirement. That removes a genuine
complication from desktop packaging.

**What it does not change.** W2 — `xkl-ws` stays an independent repository and
process — was justified by three reasons, of which licensing was only the
second. The other two are untouched:

1. It has its own history, tests, baselines and continuation guide; copying it
   in guarantees divergence.
3. C8 makes it a pure function with no project, version or user concept.
   Nesting it inside the application that owns all three invites that boundary
   to erode.

So **MIT does not reopen "should we just link `libxkl-core` into the Go
binary."** Flagged explicitly because it is the obvious inference to draw, and
it is the wrong one.

**What must be true before the flip.** Recorded here because a relicense is
hard to undo and the evidence is cheapest to collect now:

- **Chain of title — settled at the institutional level.** The agreement was
  reached with **MIT RLE**, the **University of Rome**, and the **MIT Technology
  Licensing Office**. That covers the 1987–88 `Copyright by Dennis H. Klatt`
  notices in `legacy/lspecto/lspscrip.c`, `legacy/syn/synscrip.c` and
  `legacy/syn/synparwav.c`: the work originated in RLE, so MIT holds it as
  work-for-hire and the TLO is the body empowered to grant it. No estate
  approach is needed.
- **Archive the TLO's written grant.** The institutions' normal output is a
  written licence or release letter, not a minute. Whatever document the TLO
  issues is the durable artifact — it belongs in the repository, cited from
  `legacy/xkl/PROVENANCE.md`, because in five years it is the only thing that
  answers "on what authority?".
- **Provenance for the f2c-translated routine — still open, and independent of
  the institutional agreement.** `common/spectrum.c`'s `pcode()`/`srsolv()` is a
  mechanically translated Fortran routine (`xkl-ws-implementation.md` §3).
  Neither MIT nor Rome can grant rights in code they did not author, so
  institutional consent does not reach this: if the upstream Fortran came from a
  third-party numerical library, its own licence governs regardless. A
  public-domain source (LINPACK and similar) is fine; a restrictively-licensed
  one is not. `srsolv` reads like a symmetric linear solver, which makes LINPACK
  the likely origin — but it needs identifying rather than assuming, because
  this file **is** in the `libxkl-core` build today.

**Note on `syn/`.** `syn/synparwav.c` is KLSYN93 — `Copyright 1988 by Dennis H.
Klatt`, the synthesizer of J. Acoust. Soc. Am. Mar. 1980. It originated at MIT
RLE, so it is squarely inside what the TLO grants; **`POST /synthesize` carries
no licensing question of its own.** The only thing worth checking, once the
written grant exists, is that its scope is the repository rather than an
enumerated file list — The post-Klatt contributors named in the file's edit
history — `NM` (Feb-93), `DH` (May-94) and `krishna` (1998 RCS) — were all MIT
people, so they are inside the same grant; **confirmed, no further action.**

By contrast the f2c provenance question above is genuinely open, because it
concerns code **no party to the agreement authored**, and it applies to a file
compiled today.

---

### Requests, uploads, secrets

#### W15 — Synchronous below the inline limit; cancellable always

- Analyses whose result is under C13's `limits.inline_bytes` are served
  **synchronously** from `POST /api/analyze`.
- Anything above it returns a **job id** with a `GET /api/jobs/{id}` poll route.
  No SSE, no WebSocket in v1.
- **Every request the SPA issues carries an `AbortController`**, and in-flight
  requests are **coalesced by content hash**. This is not an optimisation: a
  user dragging the zoom slider fires and abandons dozens of requests, and
  without coalescing they all reach `xkl-ws`.

The proposal's "no SSE needed — discrete computation tasks" is accepted; its
implication that nothing is long-running is not.

#### W16 — The browser uploads directly to object storage in the hosted profile

> **Superseded by W38.** The orchestrator mediates all file I/O; browsers never reach the object store.

The orchestrator mints a presigned `PUT` (it holds the credentials — C14) and
the browser uploads **directly to Garage**. The orchestrator receives the
resulting key and writes metadata. Audio is never streamed through the Go
process.

In the desktop profile the same call resolves to a local corpus path and the
"upload" is a file copy. The SPA sees one interface either way.

`xkl-ws` holds **no S3 credentials** in either profile, per C14. Its existing
SigV4 `S3Client` stays off by default and exists for standalone CLI use.

#### W18 — No secret in a tracked file

Production Garage credentials come from the environment, or from an untracked
local override, never from a file in git. Dev credentials for `s2-server`
(`devkey` / `devsecret123`) may stay in `config/` because they are not secrets.

The immediate action this decision was written for: the live key found in
`~/s3-client/test_s3.py` is **rotated**, and that file is rewritten to read from
the environment.

### The cloud services, storage and the annotation model

*Decided 2026-11-01 from `docs/design/` (documents 00–12) and the answers recorded in `design/open-questions-answers*.md`. Each entry states the decision and points at the design that holds the reasoning.*

#### W34 — Native JSON is the annotation file of record; TextGrid on demand only

The annotation of a recording is `<name>.annot.json`, schema `xkl.annotation/1`: tiers (interval and point), items with UUIDv7 ids, integer-sample times at the recording's native rate, a reference to the annotation schema it was validated against. Praat TextGrid, TIMIT and others are import/export formats, run on demand, never read back automatically. A recording may have several annotation documents (variants such as `manual-A`, `aligner-X`), one marked primary. Imported ids are minted at import and persisted at once. LaMIT is imported as one annotation: the richest adjusted file is the head, the earlier unadjusted generation is an earlier revision, `predLM` maps to `LM`. Resolves **O1**. See design 07.

#### W35 — No SQL database anywhere; each service keeps its own bbolt file

SQLite and Postgres are **not needed and not used**, in either deployment. Any service that needs persistent state of its own gets it from **its own embedded bbolt instance**, in a file that only that service opens:

| Service | Its bbolt file holds | Authoritative? |
|---|---|---|
| `tiny-auth-ws` | users, allow-list, challenges, device grants, audit events, consent records | **Yes**, and so it is backed up (snapshot shipped to Garage) |
| `tiny-finder-ws` | the trigram index and stored field text | No: derived from the store, droppable and rebuildable by a crawl |
| Orchestrator (one per deployment, cloud and desktop) | the catalog: path, revision, hash, change sequence | No: derived from the store, rebuildable by a scan |
| `xkl-ws` | nothing; its cache is in process memory | No |

Rules that follow:
1. **No shared database.** A service never opens, reads or queries another service's file. Services talk only through their HTTP interfaces. bbolt also takes an exclusive file lock, so this holds mechanically as well as by convention.
2. **Everything a user authors is a JSON object in the store** (Garage, or `~/.mxklab`), never a row: settings, workspaces, annotations, schemas, recording metadata (W38).
3. **One instance per service** that owns a bbolt file, because bbolt is single-process and single-writer. This is accepted for `tiny-auth-ws`, `tiny-finder-ws` and the orchestrator at the intended scale.
4. **Derived files must stay droppable.** The index and the catalog can be deleted and rebuilt from the store (the W11 principle, kept); only the `tiny-auth-ws` file is irreplaceable.
5. **Revisiting this needs a new W number.** The triggers would be a need for more than one instance of a service, for queries that join across entities, or for a sync of authoritative accounts between regions. Until then, adding a SQL engine is out of scope.

Supersedes the SQLite and Postgres parts of W11 and the storage part of W12. Resolves **O3**. See designs 03, 04, 06.

#### W36 — The cloud is separate services behind one reverse proxy

`tiny-auth-ws` (login), the orchestrator (storage gateway, analysis forwarding, sync), `tiny-finder-ws` (search), Garage (storage), `xkl-ws` (DSP, internal only), behind Caddy. Repositories follow the suffix rule: `-ws`, `-cli`, `-ui`, `-lib`, `-test`. `tiny-auth-lib` is the Go library that verifies the identity token. W2 stands. Cloud analysis requires an http(s) audio reader in `xkl-ws`, because it reads audio through a short-lived internal presigned URL. See designs 00, 02.

#### W37 — Identity is a signed token; no service trusts a bare user-id header

After `tiny-auth-ws` validates a session, the proxy passes a short-lived Ed25519-signed token (user id, device id, expiry about a minute, key id); the proxy strips any client-supplied copy; every service verifies the signature. Service-to-service calls use separate service credentials. `xkl-ws` receives no identity (C8). The development and test bypass lives inside `tiny-auth-ws`, enabled only by explicit setting, loopback-only, refused in release images. See designs 02, 03.

#### W38 — The orchestrator mediates all file I/O, and a JSON object must name its schema

JSON objects carry a top-level `schema` id and are rejected with 422 if it is missing or unknown; the gateway validates structure with `santhosh-tekuri/jsonschema` v6 (chosen over `google/jsonschema-go` because it reports every problem with its instance pointer), rewrites to canonical form, and sets provenance from the verified identity. Every save is a revision with a base-revision check; history is kept by the server; volatile view state is not versioned. A rebuildable bbolt catalog lists objects and provides the change feed. Blobs are streamed. Limits are operator YAML. See design 04.

#### W39 — The desktop is local-first and single-user; the cloud adds sync

`~/.mxklab` holds the user's tree, identical to `users/<id>/` in the bucket. No auth or search service runs on the desktop; the UI says "local only". Logging in is optional and goes through the local orchestrator, which holds the device token in the OS keychain. Sync is a three-way comparison by revision; annotations are never overwritten (a conflicted copy is kept); waveforms sync per corpus, off by default. The loopback server requires a per-launch token and checks Host and Origin. See designs 02, 05.

#### W40 — Search is a derived index with tenancy, owned by `tiny-finder-ws`

Owner comes from the key; keys outside `users/` belong to the operator; every query is filtered to the verified caller. Ingest: the gateway pushes on save; the finder's crawl and `tiny-finder-cli` repair and index legacy objects. Phase 1 flattens stored files (JSON, YAML, Markdown, text, TextGrid); phase 2 accepts a client "search text" (`text`, `path`, opaque `locator`). Grammar v1.1: terms under three characters match whole tokens, `=` makes a term case-sensitive; text is normalised to NFC. See design 06.

#### W41 — Annotation logic is client-side TypeScript; the server checks structure only

Three packages (`annotation-schema`, `annotation-core`, `annotation-formats`): Zod definitions emitting JSON Schema, plain data and pure functions, no framework imports (W17). Anything a schema says must be expressible in both Zod and JSON Schema, enforced by a shared-fixture test. Semantic rules (containment, alphabets, tiling) run in the client and are advisory at the server; each save records the schema revision it was checked against. Containment is exact and half-open; boundaries coincident across tiers move together; a point does not move with a boundary unless selected with it. See designs 07, 08.

#### W42 — A workspace is a grid of up to eight cards; each card is the present page

Routes `/workspaces` and `/workspace/:id`, deep-linkable cards. The column count follows the card count and the user may set it; each card reflows by its own width, and one column is exactly today's page. Each card has its own recording, view state and user-chosen tracks, with optional time linking between cards. Structure (versioned, indexed) and volatile view state (not versioned) are separate objects. A search hit with no workspace opens in a scratch workspace named "Search Results". See design 09.

#### W43 — Settings resolve from defaults, user, then workspace override

A workspace override stores only the keys it changes; copying copies overrides. The analysis section of the schema is derived live from `xkl-ws` `/capabilities` (W22); invalid values are flagged, never clamped (W32). Controls inside a card change the view only; "make this the workspace default" is explicit. The theme boot cache stays in `localStorage` under `xkl.theme`. See design 10.

#### W44 — Authentication: allow-list, passwordless, per-device, fixed 30 days

Email one-time code and magic link in one message, the link bound to the requesting browser; a server-issued device token (not the user-agent) in a cookie or as a bearer token; fixed 30-day grant; allow-list sign-up, which answers **O4**; abuse limits as designed; sensitive values encrypted in bbolt with a logged admin path. See design 03.

#### W45 — Consent, retention and erasure

Two kinds of consent: the account holder's (recorded at login, texts and versions in operator YAML, a new version asks again, declining creates no account) and the recorded person's (in recording metadata). Withdrawal flags the account and offers erasure, which the operator performs across Garage, history, the search index and backups; backups expire after an operator-set age (default 30 days) and an erasure ledger is replayed on every restore. See design 11.

#### W46 — Annotation comparison is a mode of the annotation tracks

Two tiers, two revisions or two variants of the same waveform are drawn on the card's timeline with differences marked by shape as well as colour. Matching is geometric and by label, never by id alone. The default boundary tolerance is 10 ms, user-settable from 1 to 100 ms; the summary shows the share within 10, 20 and 50 ms. See design 12.

#### W47 — The product's display name is mxklab

Display branding only. The analysis engine is still "xkl"; repository, binary, package and storage-key names, including `xkl.theme`, are unchanged. The new letter has a hue of its own, an orchid (`--title-0`, about 295 degrees, between the periwinkle and the rose), defined in every palette; a first version in the neutral text ink read as near-black beside the brown "k" on the sand ground and was replaced. The favicon keeps its five letters. See design 01.

#### W48 — Keys are portable across operating systems

The desktop and cloud trees are one tree (W39), so a key must be a legal file name on every system the tree is synced to, not only a legal S3 key. Every store implementation, the local folder and the S3 bucket alike, enforces the same rules, in `api/store`:

- at most **1024 bytes** in a key and **255 bytes** in a segment;
- none of the characters `<>:"|?*`, no backslash, no control character, valid UTF-8;
- no segment ending in a **dot or a space** (Windows silently drops them, so two keys would become one file);
- no segment that is a **Windows device name** (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`9`, `LPT1`–`9`), with or without an extension (`NUL.txt`);
- no segment that is `.` or `..`, none empty, none starting `.tmp-` (reserved for temporary files);
- **no key is a prefix of another.** An S3 bucket would allow `a` and `a/b`; a folder cannot, so `Put` reports `ErrConflict` in every store.

Keys that differ only by letter case are different keys, as in S3; keeping them apart on a case-insensitive disk (macOS, Windows) is sync's concern (05). The rules are stricter than S3 needs. The cost is that a few names are refused up front, with a clear error, instead of one object failing to sync later; they are cheap to apply before any object exists and costly to add after. See designs 02 and 04.

#### W49 — Licences: MIT for the xkl user-facing repositories, AGPL-3.0 for general-purpose cloud services

`xkl`, `xkl-ws`, `xkl-workshop` and every other **xkl user-facing** repository stay **MIT** (W20; landed 2026-12-05). New **cloud web services with a use beyond xkl** are **AGPL-3.0**: `tiny-auth-ws`, `tiny-finder-ws`, and later services of that kind. Anyone who runs a modified copy as a service must offer its source, so improvements flow back. This needs no new agreement, because it touches no repository the stakeholders already agreed on.

Consequences that were checked or are still to do:
- MIT code may be used inside an AGPL work, not the reverse. The xkl repositories therefore must **not import AGPL code**. Today they import only `tiny-auth-lib` (identity verification); **`tiny-auth-ui`, the embeddable login card, is MIT** (decided 2026-11-12), so any embedding host (the SPA, Marimo, the desktop) can stay MIT. `tiny-auth-lib` is **MIT** too (decided 2026-11-12, its PR #2), for the same reason and one more: an AGPL library imported by the MIT cloud server would make that server's build AGPL, which W49 rules out. The AGPL text is in `tiny-auth-ws` (its PR #24); it is **AGPL-3.0-only** (decided 2026-11-12).
- The services must not import GPLv2-only code. `legacy/` was GPLv2 until W20 landed (now MIT), and no service uses it.
- Before the first outside contribution to an AGPL repository, **DCO or CLA** is decided; without one the repository can never be relicensed or dual-licensed.
- The AGPL repositories get a `LICENSE` file when the stakeholders have confirmed the scope above, and not before: until then they are private and all rights are reserved. Third-party dependency licences are checked at that point (`go-licenses` or similar).
- Distribution: AGPL on the services does not affect the desktop application, which contains no AGPL code. (The Mac App Store is hostile to GPL-family licences; it is not a target.)

#### W50 — `tiny-proxy-ws`: the reverse-proxy configuration is its own repository

The Caddy configuration that fronts the cloud deployment (routes, `forward_auth` to `tiny-auth-ws`, removal of client-supplied identity headers, headers, TLS) lives in a repository **`tiny-proxy-ws`**, a sibling of `xkl-workshop`. It holds the production `Caddyfile` for `officinavoce.it` **and the local one**, and the tests that run real Caddy against real services. Local and production differ only in values (host names, certificates), never in structure, so the local run tests what production will do, including the property that a forged identity header never reaches an upstream. The repository holds no secret.

#### W51 — One application module, shared by the cloud service and the desktop; the desktop shell is Wails

- **`api/app`.** The orchestrator's wiring (configuration, identity, stores, catalog, routes) is an importable package: `app.New(ctx, cfg, opts)` returns an `*App` with an `http.Handler` and a `Close`; it opens no port. The cloud server is a thin `main` over it (config flag, listen, drain on signal); the desktop shell is another. Done 2026-11-13; behaviour is unchanged, which the existing tests and a run of the built binary show. `New` closes what it opened if it fails.
- **Desktop shell: Wails v3** (the stable release, per the operator, who read v3.wails.io; multiple windows are a bonus), as a nested Go module `desktop/`, so that Wails and cgo never enter the server's dependency graph. It serves the SPA and mounts the orchestrator's handler **in-process** as the application's asset handler: no TCP port, so the loopback threats of design 02 (other programs, other pages, DNS rebinding) do not exist there. That holds for the orchestrator and the SPA. **The `xkl-ws` sidecar still listens on a port**, on `127.0.0.1` and, in the shell, a free one the shell chooses (2026-11-14: it was `0.0.0.0:3000`, reachable from the network, and has no authentication and reads the `file://` URI it is given): so the loopback threats of design 02 still apply to it, and its port is the one thing on the desktop that is not in-process. The shell starts it with `--listen 127.0.0.1:N`, a free loopback port it chose (xkl-ws takes `--listen HOST:PORT` and `--config` on the command line; so a service already on 3000 cannot collide with it, and nothing is written to disk), and **refuses to run** if the sidecar answers on any of the machine's other addresses. A server passes `--listen 127.0.0.1:<port>` from its unit (`docs/deployment-vps.md`). Not closed: other programs on the same machine, and in principle pages in the user's browser, can still reach it; that needs a Unix socket or stdio, or a launch token like the orchestrator's guard. The guard of 02 stays for headless and development use.
- **The spike (`desktop/`, 2026-11-13, Linux only) settled** (details and what it did not settle: `desktop/README.md`): **pin Wails `v3.1.0`** (`v3.0.0` and `v3.1.0` are stable tags); the in-process handler and IPC work with no port; on Linux the build needs **neither cgo nor GTK headers** with `-tags purego` (libraries loaded at run time); the `xkl-ws` sidecar starts and stops with the window. **`<audio>` does not play through the asset handler** (WebKitGTK refuses media on a custom scheme, error 4, even for a plain 200 with the whole body; the orchestrator's Range support does not change it). Two workarounds played and seeked: **fetch the bytes through the handler into a `blob:` URL** (preferred: no port; costs the file in memory), or a token-guarded loopback server for audio only. A hard kill of the shell used to leave `xkl-ws` running; on Linux it now ends with it (`Pdeathsig`, from a thread the shell holds; tested). **The shell now shows the real SPA** (`desktop/check.sh`, 2026-11-13): the audio adapter (`ui/src/lib/audio`) plays through a blob URL wherever the page is not http(s); verified playing in the window, not heard. **Open:** the same for macOS and Windows; macOS, Windows and WebKitGTK on Ubuntu 24.04 not tried; the SPA's `<audio>` elements need a desktop-only source adapter.
- **The desktop carries no cloud identity.** Verifying the cloud's signed token (`tiny-auth-lib`) is in its own package, `api/cloudauth`, the only importer of that library. A build with `-tags desktop` leaves it out and refuses a bucket configuration with a message saying why; tests keep both true (done 2026-11-12, before `api/app` lands, where the same split carries over). The desktop's optional cloud sign-in is HTTP calls to `/auth/*`, not that library, so the desktop does not depend on `tiny-auth-lib` or its licence.
- `xkl-ws` stays a separate C++ process (W2). Keychain: the cloud device token is held with a cross-platform keyring library, with a documented fallback where no Secret Service runs.
- **One build per operating system** (a CI matrix; macOS needs cgo, Linux does not with `purego`, Windows was not tried); signing is a release task: Windows through a cloud signing service or certificate, macOS through the Apple Developer Program and notarisation. Both are needed before any public release and are budgeted then (W3).

#### W52 — Bundled fonts: IBM Plex Sans for the interface, Charis SIL for annotations and IPA, Lilex for code

- **Decided 2026-11-14** (the operator chose IBM Plex Sans and Lilex; measurement of IPA coverage then led to Charis SIL for annotations, which answers the font half of Q39). Three roles, as CSS tokens in `ui/src/lib/theme/fonts.css`: `--font-ui` (IBM Plex Sans, 400/500/600), `--font-annotation` (Charis SIL), `--font-code` (Lilex, used for key names). Canvas lanes read the same tokens (`theme/fonts.ts`) and redraw when a face finishes loading.
- **Why not Plex Sans and Lilex alone:** they contain 1 of the 96 IPA Extensions characters and few diacritics; an IPA symbol in them falls to whatever the system has, or to an empty box. **Charis SIL** has the whole block, the modifier letters, the phonetic extensions and the diacritics, keeps `a` and `ɑ` distinct, and is the fallback in all three stacks, so no phonetic symbol is left to the system. Rejected: **Andika** (SIL's sans-serif) draws `a` and `ɑ` identically; **Noto Sans** from the usual web subsets has 8 of 112 combining diacritics (the full font is far larger).
- **Licence and form.** All three are SIL OFL 1.1, bundled in the MIT app with their licence texts. Two declare Reserved Font Names, so the files are the **unmodified upstream web builds**, not subset; `ui/static/fonts/NOTICE.md` records source, version and SHA-256, and a test fails if a file differs. About 575 KB in all.
- **Encoding of symbols:** the corpus alphabet is **X-SAMPA first** (plain ASCII, correct in any font); choosing **IPA** or X-SAMPA becomes a user setting when settings exist (Q39; a corpus still uses one or the other). Nothing to build for that yet: the fonts are ready for IPA when it is turned on.
- **Verified** in the real desktop window (`desktop/check.sh`): the UI text is in Plex Sans, the tier labels in Charis SIL, both faces loaded, and IPA text in the UI stack measures exactly as Charis alone (Plex has none of those symbols), not as the system font. **Not done:** Charis bold and italic (nothing uses them; the browser would synthesize); Windows and macOS rendering; Light and Dark themes looked at; subsetting for download size, which would need new family names.

#### W53 — The user's name for the app is mxklab, from one place; the desktop keeps its files where the platform expects them

- **Decided 2026-11-14.** The product's name as a person sees or finds it is **mxklab** (W47 chose the display name; this applies it to the window title and to the folders). It is set once in the Go code, `api/brand.AppName`, and once in the SPA, `BRAND_NAME` in `ui/src/lib/brand.ts`; `api/brand`'s test fails if the two differ. Repository, module and binary names stay `xkl-...` (W47).
- **Where the desktop keeps files: the platform's per-user data location, not a dot-folder in the home directory.** Linux `$XDG_DATA_HOME/mxklab`, else `~/.local/share/mxklab`; macOS `~/Library/Application Support/mxklab`; Windows `%AppData%\mxklab`. This **supersedes `~/.mxklab`** in designs 02 and 05 and in W34 and W39: what those say about the tree being identical to `users/<id>/` in the bucket is unchanged, only its location. The default corpus is `corpus/` inside that folder.
- **Settings** (corpus location, theme, later IPA or X-SAMPA) will be a YAML file in the platform's config location under the same name (`os.UserConfigDir()`, so `~/.config/mxklab/config.yaml` on Linux). Not written yet.
- **Not migrated:** earlier builds used `.../xkl-workshop`; none was released, and the folder from test runs held no recordings. Nothing reads it any more.

#### W54 — A recording opens on its last annotation level

- **Decided 2026-11-14.** A recording can have several annotation files, one per level of work (the LaMIT corpus: `LEXI`, `LEXI_LM`, `LEXI_LMm`, `LEXI_LMm_VG_C_N_G`, `LEXI_LMm_VGm_C_N_G`). The SPA opens on the **last** one in name order (`ui/src/lib/tiers/default.ts`); the reader can pick any other. It used to open on the first. The operator said one of the files is the corrected annotation and asked to assume it is the last.
- **What the suffixes mean (the LaMIT paper, Data in Brief 42 (2022) 108275, Table 1 and p. 3-4).** They tag tiers: `LEXI` phonemes, `LM` predicted landmarks, `LMm` their modifications from the waveform, `VG`/`VGm` vowel properties and their modifications, `C`/`Cm` consonants, `N`/`Nm` nasals, `G`/`Gm` glottals. A modification tier is never in a file without its prediction, so a longer tag list is a file with more tiers.
- **Not measured:** the point tiers' timing, and the word boundaries against the audio. `VGm` exists for 80 of 200 recordings; for the rest the last level is `VG_C_N_G`, which has the same phoneme and word boundaries as `LMm`.
- **An empty point tier** (`LMmods`, `comments` in 041 v1) was sent as `null`, and the page threw on `.length` and drew nothing. Nobody had seen it because the level was never on screen. The server now sends `[]` and the page tolerates `null`.

#### W55 — Annotation rules are YAML files read into structs

The rules an editor follows (which lanes nest in which, what counts as the same instant, which lanes never move; defaults in `docs/annotation-schema-defaults.md`) live in `schema.yaml` files, not in code. **Decided 2026-11-15.**

- **A schema file is a Go struct whose `yaml` attributes are the format** (`api/annotation`). Parsing is strict: an unknown key is an error with its line, a file must say `schema: 1`, values are bounded (tolerance 0 to 50 ms, an interval of at least one sample), and a bad file is an error naming it, never skipped.
- **A file says only what it changes.** Scalars are pointers, so zero and false are values and absence is not; a list that is present, even empty, replaces the one below it.
- **Layers, least to most specific:** the built-in defaults (`defaults.yaml`, embedded, parsed by the same code as any other file), the user's file (`~/.config/mxklab/schema.yaml`), then a `schema.yaml` in the corpus folder and in each folder down to the recording's. The one nearest the recording wins.
- **Preferences are not schemas.** The default save choice and similar settings about the person stay in `config.yaml`.
- **Not done yet:** applying the rules to an edit (boundary linking), inferring nesting from the lanes, reading the files through the API, and any UI to see or write them. Errors carry the line for YAML-level faults and nulls; a value out of range names its key. A null (`nests:` with nothing after it) is an error, not "not set"; a recording is confined to the corpus after symbolic links are resolved.

#### W56 — Saving an edit patches the TextGrid's own bytes

> **Superseded by W87 (J3, 2026-11-27).** A save now writes the annotation document and never the TextGrid; the save-mode questions (copy, replace, overwrite an earlier copy) and the `.bak` and `_edited` files are gone. What follows is how it was decided and is kept for the record; the patcher itself was removed in J4 (2026-11-27).

Editing existing annotations writes them back to the TextGrid they came from. **Decided 2026-11-15.**

- **No rewrite from a model.** `tiers.Patch` finds the value of each field to change in the file and replaces just that. Encoding and byte-order mark (UTF-8, UTF-8 BOM, UTF-16 either way), line endings, Praat's layout and number formats, trailing spaces, tiers the reader does not model and the 1e-16 differences in LaMIT's times all stay as they were. With no edits the result is the input; over all 882 TextGrids of the local corpus, rewriting every label as itself gives the identical file. A rewrite from a model would change what nobody asked to change.
- **Edits name things as the file counts them:** `item` (1-based among all the file's tiers, interval and point alike; `Tier.Item` carries it), `index`, and the fields that change. Moving a boundary is two edits to the same time, the end of one interval and the start of the next; one side alone is refused, as is an interval that ends at or before its start, a tier's own start or end, and a point out of order or outside the file. A label is one line.
- **A file that does not survive decode and encode unchanged is refused,** not patched (Latin-1, an unpaired UTF-16 surrogate): patching it would alter bytes nobody meant to touch.
- **Where it goes:** `replace` writes over the file after keeping the original as `<file>.bak`, and never overwrites an existing `.bak` (it is the first original); `copy` writes `<name>_edited.<ext>` beside it, and a file already named `_edited` is saved in place. Both write a temporary file in the same folder, flush it and rename it over the target, with the original's permissions.
- **Route:** `POST /api/tiers/{id}` with `source` (one of the item's own listed files; any other path is refused), `mode` and `edits`. Refused in the hosted deployment (one corpus for everyone signed in) until who may edit what is decided.
- **Not done:** a check that the file did not change on disk since it was loaded; adding lanes or boundaries; linking boundaries across lanes by the rules of `docs/annotation-schema-defaults.md`.

#### W57 — Editing a label

The first thing the editor changes is an interval's text. **Decided 2026-11-15.**

- **Enter or F2** on a focused label, or F2 with a label selected, opens a field over the interval's lane (in the lane's own bounds, like the hover label, so a narrow interval can still be typed in). Enter keeps the text, Esc drops it, leaving the field keeps a valid one. A label cannot be empty (an empty interval is a gap and is not drawn: clearing one would make it vanish and leave nothing to click) or more than one line, and is trimmed.
- **Edits are held in memory** (`tiers/edits.ts`), named as the file counts them (annotation file, tier item, interval number), per file, with undo and redo (Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y). A label typed back to the file's is no edit. An edited label has a bar under it, in a colour (`--edited`) nothing else on the page uses.
- **Ctrl+S** saves. The first time for a recording a dialog of the page's own asks: save a copy (`_edited`, the safe answer, with the focus) or replace the file (the original kept as `.bak`); the answer is remembered per recording in the page's local storage. A file that is itself an `_edited` copy is saved in place without asking, whatever was remembered. After a save the levels are read again and the saved file is shown.
- **Choosing another recording with unsaved edits asks first** (keep editing, or discard); closing the page shows the browser's own warning, which cannot be worded. **Not covered:** closing the desktop window with unsaved edits.
- **Two files with edits** (edits are kept across annotation levels) are saved one after the other. A copy that would write over an earlier `_edited` file asks first, because the lanes may be showing the original and the earlier copy's edits would be lost. While a save runs, editing and undo are held, so what is saved is what was asked for; saving the first file does not take the other files' edits or their undo history with it.
- **Not done:** editing an empty interval (it is not drawn, so it cannot be selected), editing a landmark's label (drawn on a canvas), boundaries.

#### W58 — Moving a boundary in one lane

A boundary of an interval tier can be moved, in the lane it is in. **Decided 2026-11-15.**

- **A handle on every boundary in view,** the ones beside empty intervals included (the silence after a word has no drawn edge of its own, and that boundary is the one moved most). Drag it: the time shows beside it and nothing changes until it is let go; Esc drops the drag. It snaps onto the time cursor within 6 pixels (so a boundary is put exactly where the reader has listened), and cannot go past its neighbours: each interval keeps at least a sample. A handle that has been clicked moves with the arrow keys, 1 ms, 10 ms with Shift; those keys are not passed on to the page's own cursor and zoom.
- **A boundary is edited as one thing** (`tiers/edits.ts`), named by the interval it ends, and counted once. Saving writes the two places the file holds it, the end of one interval and the start of the next, to the same time. Back on the file's own sample is no edit and takes the file's own time, not a rounding of it. One move is one undo step; a boundary next to an edited label, or to another moved boundary, merges into the same interval's edit.
- **One lane** — until W59, which links the lanes.
- **Not done:** moving a tier's first or last boundary (they are the file's); landmarks; reaching a handle with the keyboard alone (a handle is focused by clicking it; there is no tab stop on each of hundreds of boundaries, and a way to select the boundary of the selected interval is not built); touch.

#### W59 — Boundaries that are one instant move together

A word's end and the end of its last phone are one instant written in two lanes; moving one and not the other leaves the file saying two things. **Decided 2026-11-17**, from the user's design (Praat's parent/child convention; the tolerance is the schema's, not the code's).

- **What moves with a boundary:** in every other interval lane of the same file, the boundary nearest to it and within `same_instant_ms` of the annotation schema (W55: 2 ms by default, `schema.yaml` and the user's file may change it). All of them go to the one time the reader chose, so a boundary 1 ms off ends up exactly with the others. Two equally near in one lane: that lane is left alone (the numbers do not say which belongs). An overflow lane of the dragged lane's own base (`words 2` of `words`) is left alone. Landmark points never move.
- **Where the rules come from:** `GET /api/tiers/{id}` carries `rules` (`same_instant_ms`, and each lane's base lane), loaded with `annotation.Load` for the recording: defaults, then `~/.config/mxklab/schema.yaml`, then each `schema.yaml` from the corpus root down. A schema that does not load gives `rules: null` and `rules_error`, and the page says so and moves boundaries one lane at a time; it does not guess rules.
- **On screen:** while a boundary is dragged, those that go with it are drawn at the dragged place, in the accent colour. The drag is held inside the room of all of them together. Arrow keys move the group the same way. One move, however many lanes, is one undo step (`moveBoundaries`).
- **The count of unsaved edits is boundaries changed,** so a word end with its phone end reads "2 unsaved edits": two places in the file change.
- **Not done:** the schema's declared `nests`/`siblings` and nesting inference are read but not used here, only the tolerance (a lane that merely has a boundary at that instant is linked, whether or not the schema says it nests); a way to move one lane's boundary alone while the lanes are linked (a modifier key); linking across files of one recording (the `_LEXI` files are alternatives, not parts of one annotation).

#### W60 — View and Edit modes, one lane at a time

Annotations open for viewing; changing them is a mode the reader enters. **Decided 2026-11-17**, at the user's request.

- **Viewing is the default,** and again for each recording opened. In it no boundary has a handle and F2 or Enter on a label changes nothing but says to switch to Edit mode. Undo, Redo, Save and their keys work in both modes (they act on what is unsaved).
- **A toolbar above the lanes:** Viewing/Editing (a toggle button, `aria-pressed`), Undo, Redo, Save, and a status: the lane being edited, and the unsaved count or "No changes", then the last save's note.
- **One lane is edited at a time,** marked by a heavier outline and its name in the edit colour (`--edited`, the colour of what has changed; the accent stays the lane stepping goes along) and "(being edited)" for a screen reader. Entering Edit mode picks the selected label's lane. Clicking another lane's name (a button in Edit mode) or a label in it, or F2/Enter on one, makes that lane the one. Only the edited lane has handles and label editing.
- **Other lanes still show what changed:** a moved boundary is drawn (not handleable, hidden from assistive technology), and boundaries that go along with a drag (W59) follow it, in any lane.
- **Keyboard:** in Edit mode the two boundaries of the selected label are tab stops (all of a lane's would make Tab useless), and the arrow keys move them as before. There is no key for the mode itself (`e` is taken); the button is it.
- **Saving is explicit** (the Save button, Ctrl+S). Autosave is a later, opt-in setting (O6): it would save a short while after the last change, and only where the destination is already settled (an `_edited` copy, or replace chosen earlier), never opening a question the reader cannot see.

---

#### W61 — Closing the desktop window with unsaved edits

The window's X (or Alt+F4) used to drop unsaved edits without a word: the page's `beforeunload` warning is not run by the shell's window. **Decided 2026-11-18.**

- **The shell does not close on the first request.** It refuses it and tells the page (`desktop/closeguard.go`); the page is the one that knows whether edits would be lost. Nothing unsaved: the page says to close at once. Otherwise a dialog asks: *Cancel* (the safe, focused answer, also Escape; there is no second button for it: a dialog has one Cancel), *Save first* (the save flow, then close again) or *Close without saving*.
- **A page that does not answer does not trap the window:** a request the page has not taken up within 3 s is closed anyway. Once it has taken it up (the dialog is open) there is no limit.
- **How the page is told:** it keeps a request open to `GET /__shell/wait` and the shell answers it. Not by running script in the page: Wails' `ExecJS` queues until a runtime the page may never load, and in the real window it never ran. In a browser there is no such route and the page stops asking.
- **Checked in the real window** (`desktop/check.sh`): the close is asked about, *Cancel* leaves the window and the edit as they are past the 3 s limit, and *Close without saving* closes it. **Not checked there:** closing with nothing unsaved (it would end the run); only the page's two lines for it.

---

#### W62 — Containment rules in the annotation schema

What must be inside what is its own schema option, separate from the tolerance that says when two boundaries are one instant. **Decided 2026-11-18**, from the user's design.

- **`contain:`** a list of `{child, parent, slack_ms, child_label, parent_label}` (`api/annotation/contain.go`). `child` and `parent` are lane patterns as in `nests`. A child item is satisfied when some parent lane has a **labelled** interval that holds it (a point on its edge is inside; `slack_ms`, default 0, widens it). An unlabelled stretch holds nothing: it is "not a phone". An interval child must lie wholly inside, not overlap. A lane is never its own parent; an overflow lane counts as its base. Empty by default: one corpus's lanes are not another's.
- **Label patterns:** `child_label` is a regular expression run on the child's label (an item it does not match is not covered); `parent_label` is the label the parent must have, with `$1`..`$9` for what the groups captured. `{child_label: '^(.+)_onset$', parent_label: '$1'}` says a `p_onset` lies in a `p` interval: "a {x} onset must be contained in the {x} label above it". Go and the page run the same pattern, so a `child_label` is accepted only if written in the small part both engines read alike (`jsSafe`: literals, `\d \w \b`, groups, counts, sets, escaped syntax characters; **not** `\p`, `\s`, `\x{..}`, flags, named groups, lookaround, a lone `]` `{` `}`) and not by listing what is known to differ. Both run the same cases (`api/annotation/testdata/`: `contain-cases.json`, `label-patterns.json`, `glob-cases.json`), and a rule the page still cannot run is named in the toolbar, not skipped.
- **Checked, not enforced:** the page says "N outside their parent lane" in the toolbar (details on hover), edits included. A person mid-edit passes through states that are wrong. Making a rule block an edit, or move landmarks with their phone, is for the landmark editing step.
- **The data:** in `MGDB_001_v1`, every one of the 271 landmark points (`LM`, `pred_*`, `LMmods`) lies inside a labelled phone and word at tolerance 0, so "all landmarks contained in phones and words" holds there as a rule. That is one recording; no label pattern is needed, since LaMIT's landmark labels are acoustic classes (`V`, `Sc`, `<m_low>`), not phone names. The label rule is for corpora that name them.
- **Not done:** the default `contain` for known corpora; nesting inference from containment; blocking or carrying edits.

#### W63 — Editing landmarks

Point tiers (landmarks) are edited in Edit mode like the interval lanes (W60): **move** a landmark, **retype** its label. **Decided 2026-11-18.**

- **Selecting:** click its tick; in Edit mode that also makes its lane the one edited (a landmark lane is a lane like any other: outlined, its name a button when it is not the one). The selected landmark in the edited lane has a handle over its tick: drag it (snaps to the time cursor within 6 px, shows its time, moves on release), or the arrow keys on it, 1 ms, 10 ms with Shift. F2 types over its label (same field rules as an interval's: not empty, one line).
- **How far it may go** (`tiers/landmarks.ts`): not past its neighbours in its lane (a TextGrid's points must increase, a sample apart), not outside the file, and **by the containment rules (W62), not out of the parent that holds it**: with `{child: LM, parent: phones}` a landmark dragged past the end of its phone stops at the end. With a label rule, only a parent interval with the expected label counts, so a `p_onset` cannot leave its `p`. A landmark on the edge of two parents may go anywhere in either. A landmark that already breaks its rule is not held (it must be free to be moved in), and if the rules and its neighbours leave it no room at all it stays on its sample. Moving a **boundary** does not move landmarks (the user's decision) and does not stop at them: the toolbar's "N outside their parent lane" (W62) says so.
- **Edits:** a landmark's place and label are entries beside the intervals' (`tiers/edits.ts`): counted once each, undone in one step, saved as `t_s` and `text` to the point (the server's patch already took them, and keeps the file's bytes). Back on the file's own time is no edit. An edited landmark is drawn in the edit colour.
- **Not done:** inserting or deleting a landmark; editing empty intervals (an empty interval is "no label", W62 notes; they are not drawn and not editable yet); moving several landmarks together; carrying landmarks with a boundary; blocking a boundary move that would strand a landmark.


#### W64 — Moving one boundary alone

By default a boundary moves with the other lanes' boundaries at the same instant (W59). **Holding Ctrl (Cmd on a Mac) moves just that one.** **Decided 2026-11-18.**

- **Why Ctrl, not Alt:** Alt+drag moves the window in many Linux window managers, and the shell is a desktop app. Shift already means 10 ms with the arrows.
- **Where it applies:** a pointer drag (the key as it is when the button is let go decides; the preview follows it as it is pressed and let go mid-drag) and the arrow keys. Alone, the boundary has its own room (its neighbours in its lane), not the group's; the others stay where they are and nothing more is marked.
- **One step to undo,** as any move. A lone move can pull a boundary off the instant it shared: it is then no longer linked to that lane's boundary (links are found from where the boundaries are now).
- **Not done:** a way to say so without a key (a toggle), and nothing is shown on screen before the drag that Ctrl is the way (it is in the help list).


#### W65 — Autosave, and the user settings file begins

The user's preferences live in one YAML file, `~/.config/mxklab/config.yaml` (`api/settings`), read like the annotation schema (W55): strict keys (a typo is an error naming the file, shown in the toolbar as "settings file not used", the defaults then apply), every key optional with a default, no file is the defaults. **Decided 2026-11-18.**

- **First key:** `autosave: {enabled: false, seconds: 5}`. Off unless the file turns it on; `seconds` 1–3600.
- **Served** by `GET /api/settings`, read on each request; the page reads it at the start and whenever the window is focused, so a change needs no restart.
- **When it saves** (`tiers/autosave.ts`, the page): `seconds` after the last change (each change restarts the wait), and only where the destination is already settled: an `_edited` working copy (written in place), or the replace/copy choice the reader made earlier for the recording. If nothing was chosen yet, the first save is the reader's. A copy that would overwrite an earlier `_edited` file is a question, so not autosaved.
- **When it does not:** while a label is being typed, a boundary is dragged, a dialog is open, or a save is under way. A save that failed is not tried again until something changes (else it would fail every few seconds); the failure shows in the toolbar as for a manual save.
- **Not in this step:** UI zoom and font size, the default save choice and the tolerance as preferences (O6 stays open for them); a settings screen (the file is edited by hand); an "autosave on/off" button.


#### W66 — The app's icon in the task bar

A window is matched to its icon by its **app id**: the GTK application id, which GTK also uses as the Wayland app id, naming a `.desktop` file. Without one the task bar (on WSLg, the Windows task bar) shows the generic Linux penguin. **Decided 2026-11-19.**

- The app id is pinned in `desktop/appid.go` (`org.wails.mxklab`, the id Wails would derive from the name) and passed as `Linux.ApplicationID`, so it cannot change with the library.
- `desktop/packaging/org.wails.mxklab.desktop` (named for the id, with `StartupWMClass`) and the icon (`ui/static/xklab-icon.png` and `.svg`, copied to `packaging/`); `desktop/install-desktop.sh` installs them for the current user under `~/.local/share` with the binary's path (`--remove` undoes it). A test holds the file to the id.
- **Not done:** a window icon inside the title bar (GTK4 takes it from the same files); other platforms (macOS and Windows icons are bundle and resource matters for packaging, not this); a release package that installs the files itself.


#### W67 — The cursor goes with what is being moved

The purple cursor is what the spectral slice and the formants are read at. While a boundary or a landmark is being moved it goes with it, so the readouts are those at exactly the time being decided. **Decided 2026-11-19.**

- **A boundary** (dragged or nudged): the cursor is on the boundary held, **start or end**. The white mark is the selected interval's **other** edge, so its extent stays in view (`EndMark.edge`, `tiers/endmark.ts`). A boundary that is not one of the selected interval's edges takes the cursor but no mark. The zoom and the view do not change.
- **A landmark** (dragged or nudged): the cursor is on it.
- **Letting go** leaves the cursor there. A drag that is dropped (Escape, or no change) puts the cursor and the mark back where they were.
- **The drag snaps** to where the cursor was when the handle was taken, not to the cursor that then follows the handle (that would hold the handle to its last place).
- **The readouts follow at most every 100 ms** while held, and always end on the last place (a leading and trailing throttle); a plain cursor move still waits 120 ms for the cursor to rest.
- **Not done:** a client cache of slices (its own step); the cursor going to a landmark when it is only selected; the audio.

#### W68 — Slices are remembered by the page

A spectral slice, and the formants, which are its peaks, are a pure function of the recording, the time, the window, the representation and the LPC order. The page (`api/client.ts` `spectralSlice`) keeps the answers in a bounded least-recently-used memory (`api/memo.ts`) and does not ask the service again for one it has had. **Decided 2026-11-19.**

- **Key:** all of item, time, window, representation, LPC order, in a fixed order; a different window or order is a different slice. Holds the promise, so two asks at once share one request; a failed ask (including "the window runs off the signal") is forgotten.
- **Size:** 300 answers (about a hundred positions at three curves each).
- **Emptied** whenever the session changes (sign-in, sign-out, expiry), so the next person in a cloud page never sees the last one's slices.
- **No invalidation:** the audio of a recording is not changed by anything the page does (only annotations are). A file replaced on disk under an open page is seen again on reload.
- **Where it was not:** the Go orchestrator forwards the request unchanged; `xkl-ws` caches the decoded audio and layer results, not slices, and hashes the file on each slice request (not changed here).
- **Measured** (the desktop check, a 4 s file, through the shell, orchestrator and `xkl-ws`): 3 to 9 ms a slice. So the gain on a short file is small; it grows with the file (the hash and the analysis) and with the number of curves asked for at once. The 100 ms refresh limit of W67 stands.

#### W69 — The interface's zoom and font size are in the settings file

Two keys under `ui:` in `~/.config/mxklab/config.yaml`, both left out meaning "not chosen":

```yaml
ui:
  zoom: 1.5        # 0.5 to 4; the desktop shell's page zoom. Left out: automatic, from the screen (windowsize.go)
  font_size: 18    # pixels, 8 to 32; the page's root font size. Left out: the page's own (16)
```

- **Order for the zoom:** the `-zoom` flag (even `-zoom auto`), then the file, then automatic. The file is read once when the app starts, so a change to `zoom` needs a restart. A file that is wrong does not stop the app: the zoom is automatic and the page says "settings file not used".
- **Font size** is applied by the page, read at the start and whenever focus returns to the window (as autosave is), so it needs no restart. The page's text is all in `rem`, so the root size scales it; the waveform and spectrum canvases, and the GTK title bar, do not follow it (the title bar follows the zoom).
- **Out of range is an error**, like any bad key (W65): the whole file is then not used, the defaults apply and the status says so.
- **Not done:** changing the zoom while the window is open (Ctrl + and -), and a settings page.

#### W70 — Finding text in the labels

Ctrl+F (or the **Find** button above the lanes) opens a bar over the lanes; the lanes stay in view while it is used.

- **What is searched:** the labels as they now read (unsaved edits included) of the interval lanes and the landmark lanes of the level on screen. Intervals with no label are not in the lanes, so are never matches. **Scope:** all text tiers, or one named lane.
- **Matching:** plain text, any case by default; toggles for case, whole label (spaces at its ends ignored) and regular expression (JavaScript's, `u` flag). Text is compared after Unicode normalisation (NFC), so a symbol typed as base letter plus mark finds the same symbol typed precomposed. A regular expression that does not parse is said so in the bar, in place of the count.
- **Stepping:** Enter / Shift+Enter (or the arrows) go to the next / previous match in time order, from the selected match if it is one, otherwise from the cursor; past the end it comes round and says so. A match is selected as a click on it would select it: it becomes the stepping tier, the cursor goes to its start (so the slice and formants are read there), and in Edit mode its lane becomes the one edited. The view only moves as far as needed to show it; the **Zoom to match** option zooms to an interval (a landmark: half a second either side). Stepping is refused while a label is being typed over.
- **Nothing is edited by searching.** Replace and delete are the next step and will be available only in Edit mode.
- **Not done:** marking every match in the lanes, a search history, searching across recordings.


#### W71 — Replace in the labels

The find bar (W70) has a **Replace with** field, **Replace** and **Replace all**. They are available only while **Editing**; while Viewing they are shown unavailable, with the reason.

- **Scope of a replace:** every occurrence of the query inside a matching label is replaced (with *whole label*, the label is). Plain text is replaced by exactly what was typed; with *regular expression* the replacement may use `$1`, `$&`, `$<name>`. A label is read in NFC, so the result is NFC.
- **Only the lane being edited** (W60). Matches in other lanes are counted and left, and the reader is told so, with how to choose that lane. A replacement that would leave a label empty or on more than one line (`labelProblem`) is not made; it is counted and the reason given.
- **Replace** changes the current match and goes on to the next; with no match selected it only goes to the next. It is one ordinary label edit (undoable).
- **Replace all always asks first**, with a short explanation (what becomes what, in how many labels, what is left alone) and **Cancel** as the answer with the focus. Confirmed, it is **one step to undo**.
- **Delete** (removing an interval's boundary, or a landmark) is the next step and follows the same rule: always ask, with an explanation and Cancel. Decided with it: an interval deleted merges into the **previous** interval, the first into the **next**; boundaries it shares with other lanes are not removed without asking (*delete linked ones too / this lane only / cancel*); landmarks inside a deleted interval are named in the question.

#### W72 — Taking an interval or a landmark out (the model and the save; no interface yet)

W56 saves by patching the file's own bytes, and until now only changed values. Deleting changes the file's structure, so it has its own step; the action and its questions (W71's decisions) come in the next one.

- **The save:** `tiers.Edit` has `delete: true`. The interval's or landmark's block of lines goes whole (so line endings and encoding stay), the ones after it are numbered down in their `intervals [k]:` / `points [k]:` lines, and `intervals: size` / `points: size` are written again. Every item and index of an edit is as the file counts them *before* any edit.
- **Closing the gap is the caller's, and is checked:** a deleted interval leaves a hole, so the edits also say where its neighbours now meet (the previous interval's end, or the first one's successor's start). The patch is refused if the intervals either side of a deletion do not then meet exactly, if the tier's own start or end would move, if a deleted thing is also edited, if one is deleted twice, or if a tier would be left with no interval. A point tier may end up empty. A file with no size line is refused rather than guessed at.
- **The model:** `deleteInterval` / `deletePoint` are ordinary edits, one step to undo, and numbers are never moved down in the page (a ref means the same before and after; only the save numbers the rest). A deleted interval is **absorbed by the one before it**, which then runs to where the deleted one ended; the first (or a leading run) by the next one that is left, which then starts at the tier's start. So a boundary survives exactly when the interval after it and some interval before it do. The label of the deleted interval, and moves of boundaries that go with it, are dropped with it (and come back with Undo). `liveIntervals` / `liveBoundaries` say what is left; `editsFor` takes the file's tiers to write each interval that is left with the start and end it has now.
- **Point tiers are checked less than before, on purpose:** the corpus has point tiers that are not in order in the file itself (a point a millisecond before the one before it), and the save refused every edit to such a tier. Now only a point that is moved is checked, for order and for being inside the file; a deletion cannot make an order worse. Such files can now be edited and saved.
- **Checked against the real corpus** (882 TextGrid files): every interval tier takes a deletion and every point tier loses its first point, reading back with one fewer and every other tier as it was.

#### W73 — Deleting from the page

Built on W72. Always asked first, in Edit mode, and only in the lane being edited.

- **Ways in:** the **Delete** key on the selected label or landmark; **Delete** (the current match, then on to the next) and **Delete all** (every match in the lane being edited) in the find bar. Matches in other lanes are counted and left, and the question says so.
- **What goes:** an interval is taken out and the one before it is made longer to where it ended (the first, or a leading run: the next one, from the tier's start); its label is lost. A landmark is taken out. Deleting a boundary is deleting the interval after it. One step to undo, however many were deleted.
- **The question** is a dialog of the page's own with a short explanation (what is lost, who is made longer, how many) and **Cancel**, which has the focus. It names **landmarks inside** a deleted interval: they stay where they are and now fall under the interval that took its place.
- **Other lanes' boundaries at the same instant** (the schema's same-instant rule) are the reader's to decide, as was agreed: *delete here and the N linked intervals* (the interval after each such boundary) / *this lane only* / Cancel. Nothing is removed from another lane without that answer.
- **The page** keeps the file's numbers: a deleted interval or landmark is hidden and the others keep their numbers, so a ref means the same before and after; only the save numbers them down. Boundaries are found by `startBound` / `endBound` of the interval and not by arithmetic on its number, which no longer holds once something is deleted.
- **Not done:** removing a child lane's intervals that lie inside a deleted interval of another lane (they fall under the one that took its place, and are not named); deleting with the keyboard on a boundary's handle; deleting empty intervals (they are not drawn).

#### W74 — Adding a landmark

**Insert** (or the **Add** button, which is for landmark lanes only, as Split is for interval lanes; it was called *Add landmark* until 2026-11-26) in Edit mode, with a landmark lane being edited, adds a landmark at the **cursor** and opens its name at once (Escape drops the landmark again). Naming it is part of the same step, so one Undo takes back the landmark and its name.

- **Refused, with the reason:** outside the recording; where the lane already has a landmark (to the sample: points must increase); and where a schema `contain` rule says a landmark of this lane lies inside an interval of another lane and none holds the cursor. A rule that goes by the landmark's label (`child_label`) is not asked, since the label is not known yet; the toolbar says afterwards if it is then outside.
- **The save:** `tiers.Edit` has `insert: true` with `t_s` and `text` and no index (it has no number in the file yet). Its block of lines is made from one of the tier's own, so layout and line endings are the file's (for a tier with no points: Praat's own form, indented like the size line); it is placed after the last point that will be before it once the other edits are made, the ones after are numbered up and the size is written again. Refused: where a point is or will be, two at one time, in an interval tier, outside the file, a label of two lines.
- **The model:** an added landmark is an `insert` edit with a number of its own below zero. Moving it or naming it changes that entry; deleting one that was never saved just takes the addition back.
- **A landmark tier with no landmarks in the file is not drawn** (as before), so nothing can be added to one; and a tier whose landmarks have all been deleted is still there and takes one.
- **A landmark is not tied to a boundary.** In the file a landmark and an interval boundary are unrelated; that an onset landmark and a phone's start are the same event is the schema's `same_instant_ms`, a convention. The page keeps that: no landmark moves with a boundary, and none is added by splitting an interval. Adding an interval (splitting one at the cursor) is the next step and needs empty intervals to be handled first (a new interval has no label yet, and empty ones are not drawn).

#### W75 — Intervals with no label

An interval with no label is how a TextGrid says "nothing here": a silence, a pause, a stretch nobody labelled. Until now they were hidden, so they could not be named, deleted or looked at.

- **Shown while editing:** in Edit mode, in the lane being edited, they are drawn as dashed boxes with the word for what they are in brackets — `(unlabeled)` by default. Everywhere else (View mode, other lanes) they are still not drawn. They can be selected, named (F2), deleted (Delete), and their boundaries moved. Stepping, search, replace and the containment rules do not see them: they are not annotations, and an unlabelled stretch holds nothing (W62).
- **Making a stretch unlabeled:** typing nothing in a label and pressing **Enter** now clears it (an interval's label may be empty; a landmark's may not). Clicking away from a field that has been emptied clears nothing. One Undo brings the label back.
- **The schema's `empty_means`:** `empty_means: [{lane: "words*", means: silence}, {lane: phones, means: pause}]`. The first rule whose lane pattern matches the lane (or its base, for an overflow lane) gives the word; a lane none matches says `unlabeled`. The word is one line of at most 24 characters. A list that is present replaces the one below it, as the others do. It is only a name, shown in the boxes and in the question when one is deleted (`Delete "(silence)"?`); it changes no rule.
- **Not done:** adding an interval (splitting one at the cursor) is the next step, and now has somewhere for the new, empty interval to be seen; a label cleared by "Replace" is still refused (replacing with nothing is not a clear).

#### W76 — The Go code uses `encoding/json/v2`

The project is unreleased and has no stored data to keep compatible, so all of `api/` and `desktop/` read and write JSON with `encoding/json/v2` (and `jsontext` for tokens) rather than v1, following the Go migration guide (https://go.dev/doc/jsonv2-migration). It was done in one step with v2's own behaviour, not by passing the v1 options (`DefaultOptionsV1`) everywhere, and each difference that mattered was looked at on its own. What was found:

- **`omitempty` is not the same.** v2 drops anything that *encodes as* empty: a pointer to `""` too. `tiers.Edit.Text` is a `*string`, and `""` is a cleared label (W75), so that field and the other pointers, numbers and bools are `omitzero`. Left as it was, an edit that clears a label would have lost its text in silence. `omitempty` stays on strings.
- **Names match exactly.** v1 matched `"schema"` to a field named `Schema`. A test that decoded into an untagged struct was relying on it and read an empty schema; it is tagged now. Everything the page sends is in the case the structs name.
- **A repeated member is an error**, and so is **invalid UTF-8 or a lone surrogate escape.** For the two requests that take a body from outside (the save, and what is forwarded to `xkl-ws`), that is a gain: a body that says `"item"` twice is refused instead of being read one way here and another way elsewhere. `api/schemas` is different on purpose: its scanners exist to *judge* a document and report what is wrong with it, with a code and a place (`duplicate_key`, `invalid_string`, 422). They opt back in (`AllowDuplicateNames`, `AllowInvalidUTF8`), so a lone surrogate is still refused by the canonical form as `invalid_string` and not early as "not JSON".
- **Nil slices are `[]` and nil maps `{}`**, so the page never meets `null` where it expects a list. Replies sort their map keys (`json.Deterministic`), so a reply is the same bytes for the same value, and they end in a newline as before.
- **The token API is `jsontext`.** `Decoder.Token` and `Delim` are `ReadToken` and `Kind`; `UseNumber` is not needed (a number token's text is the literal as written); `RawMessage` is `jsontext.Value`, which must be `Clone`d to be kept past the next read; `UnmarshalRead` reads to the end and refuses what follows the value, which replaced the "one value and nothing after it" check on the save request; `DisallowUnknownFields` is `RejectUnknownMembers(true)`; `MarshalIndent` is `jsontext.WithIndent`.
- **Nothing else needed changing:** no `MarshalJSON` methods, no `,string` tags, no `time.Duration` or fixed-size byte arrays in JSON.
- **Stricter, not weaker:** unknown members, repeats, and trailing data in the save request are refused by the decoder itself; tests for each are in `server` and `tiers`.

#### W77 — Cutting an interval in two (the save and the model; no interface yet)

Adding an interval is cutting one: a boundary is put inside an interval, and the two parts are two intervals. As with delete (W72), the save and the model come first.

- **Which part is new:** the **first** part keeps the interval's label; the **second** is new and has none (an unlabeled stretch, W75), to be named. Cutting an interval that has no label gives two with none.
- **The save:** `tiers.Edit` with `insert: true` in an *interval* tier takes `index` (the interval of the file it goes after, 0 for before the first), `t0_s`, `t1_s` and `text` (which may be empty: it is a text). Its block is made from one of the tier's own, put after that interval, the ones after it are numbered up and `intervals: size` is written again. The caller also says where the interval it was cut from now ends (and the one after it, where it starts): the patch is refused if the intervals do not then meet exactly, if one would end before it starts, or if the ends of the tier would move. A boundary with the noise real files have (an end of 0.5000000000000001 against a start of 0.5) must be written on both sides, and the model does that.
- **The model:** a cut is an `insert` edit with a number below zero and a `parent` (the file's interval it was cut from); its `t` is where it starts, and it runs to where the next interval starts. Moving the boundary, naming it, and deleting it are changes to that entry (a piece that was cut and not saved, deleted, is simply not cut). One step to undo. `liveIntervals`, `liveBoundaries`, `deleteInterval` and `editsFor` work on the intervals of the file and the ones cut from them together; a boundary that was cut is numbered by the number of the interval it starts (`intervalAfter`).
- **Where a cut may be made** (`splitProblem`): strictly inside an interval that is there, labelled or not, and not within a minimum from either end. The interval that holds the time is the one cut, even when it runs over ones that have been deleted.
- **A cut makes no boundary in another lane.** A boundary in another lane at the same instant is the page's to ask about, as for delete; nothing here moves two lanes.
- **Checked against the real corpus** (882 files): the middle interval of every interval tier is cut at its midpoint; the tier reads back with one more, the parts meet, and every other tier is as it was.

#### W78 — Cutting an interval in two, from the page

Built on W77. **Insert** (or the **Split** button, called *Cut interval* until W81) in Edit mode, with an interval lane being edited, cuts the interval under the cursor in two there. In a landmark lane the same key adds a landmark (W74): one key, whichever the lane being edited takes.

- **The parts:** the first keeps the label; the second is new and unlabeled (W75), drawn as a dashed stretch, with its name field open at once. Typing a name and Enter names it as part of the same step (one Undo takes back the cut and the name); **Escape cuts nothing** (but only on the name of what was *just* cut or added: F2 then Escape on one that was cut or added earlier, named or not, only closes the field, for intervals and for landmarks alike); Enter on the name as it opened, or clicking away from it, leaves the stretch unlabeled, to be named later (F2); if the new interval is out of view the cut stays and the reader is told.
- **Refused, with the reason:** on a boundary ("There is a boundary here already."), too near one (a part must be at least one sample long), outside the recording, or with no cursor. The cursor is where the boundary goes; there is no pointer gesture for it yet.
- **One lane:** a cut makes a boundary in the lane being edited only. A boundary of another lane at the same instant is not made, and nothing is asked: unlike delete, nothing is removed from another lane. The new boundary can then be dragged (with Ctrl for this lane alone, as any), and a landmark, a delete, a replace or a search treats the new interval as any other.
- **The page:** a boundary made by a cut is numbered below zero (by the interval it starts), so a boundary is now found by `startBound` / `endBound` of its interval (which the model gives: `LiveInterval.startBound`) and not by arithmetic on a number. `TierLane` tells **Escape** (drop) from **nothing to change** (keep) from **could not be shown**, as `PointLane` does for a landmark.
- **What is gone is not edited:** an interval cut, or a landmark added, and then undone has no entry; a move that was still going on it, or a name, is dropped and makes no stray edit.
- **Not done:** cutting with the pointer (a click on a boundary line, or a double-click), and making the matching boundary in a linked lane.

#### W79 — A boundary stops at a landmark it would strand

A containment rule (W62) says a landmark lies inside an interval of a parent lane. Moving a boundary can leave one outside: the interval that holds a landmark loses it past the boundary, and the other interval cannot take it (it has no label, or its label is not the one a label rule asks for).

- **Behaves like every other limit:** the boundary stops at the landmark, dragged or nudged, as it stops at its neighbours (W58) and a landmark stops at the edge of its phone. Nothing is asked and nothing is said: it is the room the boundary has (`tiers/strand.ts`, folded into the `lo` / `hi` of each boundary), which a linked boundary in another lane shares (the group may go only where all of them may).
- **What counts:** only landmarks, and only ones held now (a landmark that is outside already is held by nothing, and a rule that an item already breaks does not limit it). Both neighbours labelled and able to take the landmark: no limit, since it stays held by one or the other. A landmark on the boundary is held by both and is limited only if one side cannot take it. A rule's slack widens what holds it; a rule that goes by label (`child_label`) covers only landmarks it names, and its `parent_label` decides which interval can take each.
- **Held elsewhere:** a rule is met when *any* lane its parent pattern names holds the landmark (W62), so a landmark that an interval of another such lane holds (an overflow lane, `phones 2`, or a second segmentation) is not stranded by this lane's boundary, and does not limit it. Found by review: the first version looked only at the lane the boundary is in, and stopped a move that left the landmark held.
- **Not covered:** intervals of other lanes as *children* (phones inside a word) are not looked at, and no cut, delete or replace checks it: a cut leaves a new unlabeled part that holds nothing until it is named (the toolbar already says what is outside), and a delete names the landmarks inside what it takes (W73).

#### W80 — Where nested lanes disagree: listed, not enforced

Decided after the measurements of `scripts/nesting-use.py` (docs/annotation-schema-defaults.md): boundaries stay linked by the same-instant tolerance whatever the lanes are (it links no lanes that should not link), and per-file inference is not safe as a gate (it misses 3 % of real nestings). What nesting is good for is **saying where nested lanes disagree**.

- **The check:** for lanes that nest (`nests`: a parent's boundary must be one of its child's) or are siblings (`siblings`: one segmentation shown twice, each lane's boundaries the other's), a boundary of the parent with no boundary of the child within `same_instant_ms` is a disagreement (a word that ends 29 ms from every phone boundary). Declared relations are used when there are any; a kind with none declared is inferred while `infer.nesting` is on (P nests C when P has fewer intervals and at least `min_share` of its labelled intervals are runs of C's; lanes with as many intervals sharing that many boundaries are siblings). Overflow lanes of one base are one lane. Siblings that are each other's nearest boundary are one disagreement, not two.
- **Said, not forbidden:** the toolbar has a **Nesting: N** button when any lane pairs are found, and N is how many disagreements there are. It opens a bar that goes through them as search results are gone through: **F8 / Shift+F8** (or the arrows) step to the next / previous in the order of the recording, round again, each said in words ("words, resti and in, at 0.897 s: the nearest boundary of phones is 29.4 ms before"), the interval after the boundary selected and the cursor on it, and **Zoom to it** if asked. Nothing is moved and nothing is blocked.
- **`nesting_check`** in the annotation rules: `advice` (the default) is what is above. `enforced` also makes a **save ask first** when disagreements remain ("Go to the first" / "Save anyway" / Cancel), and an autosave does not save a file that has one (an autosave asks nothing). The check is of the file being saved, as its edits leave it, which is not always the one on show; when edits are in several files each is asked about in its turn, and "Save anyway" is for that file only. A tier with no intervals is left out of the check. It still stops no edit and moves nothing.
- **Linking is untouched:** the page does what it did (W58); this only reports.
- **Not done:** the check looks at parent boundaries only (a phone boundary that is not a word boundary is not a disagreement), and does not look at what a boundary divides; it uses the file's own tier edges; inference per file is as unsafe here as the measurements say, so a corpus that wants every file checked should declare `nests`.

#### W81 — Split and Merge

The toolbar button that cut an interval in two (W78) is now called **Split**: it is only about intervals, and *Cut* is kept for the clipboard (copy, cut and paste are next). Nothing about what it does changes.

**Merge** (the button, or **Ctrl+J**) in Edit mode joins the selected interval, in the lane being edited, with the one after it: the boundary between them goes and the two are one interval from the start of the first to the end of the second.

- **The label:** with only one of the two labelled, or both reading the same, that is the label. With both labelled and different, the reader is asked: keep the first, keep the second, or **Join** them with a space (offered only if the joined text is a valid label). Cancel changes nothing. A merge therefore never loses a label by accident, and cannot leave a landmark outside an interval a label rule needs: a labelled interval is what is left when either was one.
- **One step:** the label and the boundary go together; one Undo puts both intervals back.
- **One lane:** as with Split (W78), only the lane being edited changes; a boundary of another lane at the same instant stays, and nothing is asked. (Delete, W72, asks because it removes intervals from other lanes too.)
- **Refused, with the reason:** the last interval of a lane has none after it.
- **Built on:** the model of Delete (W72): the second interval is taken out and the first runs on to where it ended; `tiers/merge.ts` adds the choice of label and the single step.
- **Not done:** merging with the *previous* interval (select that one), merging a run of several, and the same key for landmarks (they have no neighbour to join).

#### W82 — Copy and paste

**Ctrl+C** (or the **Copy** button) copies the selected label or landmark; **Ctrl+V** (or **Paste**) in Edit mode pastes it. The clipboard is the page's own, not the system's (decided with W81's discussion: the app only for now), so it lasts until the page is closed and works from one recording to another. The keys are the standard ones and act only when no text field is focused; Ctrl+C with text selected on the page is left to the browser.

- **What is copied:** an interval's label and how long it was; a landmark's label. An interval or a landmark with no label has nothing to copy (said, not copied). Copying works in View mode too, from any lane.
- **A landmark** is pasted at the cursor, in the landmark lane being edited, as Insert adds one (W74): refused where there is one already, outside the recording, or where a containment rule (W62) needs an interval that is not there. Not named afterwards: it already has its label. One step to undo.
- **An interval** is pasted into the selected interval of the lane being edited, else the one under the cursor.
  - *Into one with a label* only the label is replaced and the length stays: changing it would take time from, or give it to, a neighbour that is labelled.
  - *Into one with no label* (an unlabeled stretch, e.g. the part left by a Split) it gets the label **and the copied length from its start**, by cutting it there (W77): what is left stays an unlabeled stretch. If the copy is as long as the stretch or longer it keeps the length it has; a cut is never made so near an end that a part would be under a sample. This is the two-"a"-phones case: copy the first, split off room after the second's start, paste.
  - One step to undo, and only this lane changes (as W78 decided for a cut); no boundary of another lane at the same instant moves.
- **Said, not done:** pasting a label an interval already has changes nothing, so it says so (no step to undo); a selected interval in another lane than the one being edited is not pasted into silently by falling back to the cursor's, it is refused with the reason.
- **Same kind only:** a copied interval does not go into a landmark lane, nor a landmark into an interval lane; the status line says which lane is needed.
- **Not done:** Cut (done in W83), pasting a label onto a labelled interval with its length, pasting a landmark with the same offset into its interval, the system clipboard.

#### W83 — Cut

**Ctrl+X** (or the **Cut** button), in Edit mode, on the selected label or landmark of the lane being edited (another lane: "Choose that lane to edit first", as Delete says). It is Copy (W82) and then taking it out, as ONE step to undo; the clipboard is the same, so Ctrl+V pastes what was cut.

- **An interval:** the label and length are copied and the label is **cleared**. The interval stays where it is, unlabeled (W75, shown dashed): its boundaries are not ours to remove, other lanes may be tied to them, and no neighbour changes. Removing the interval itself is Delete (W73). An interval with no label has nothing to cut (said).
- **A landmark:** the label is copied and the landmark is **deleted**, this lane only (one with no label has nothing to cut: Delete removes it) (as W81 decided for linked lanes). There is no confirmation, unlike Delete: the step is undone with Ctrl+Z and the label is on the clipboard.
- **Keys:** Ctrl+X acts only when no text field is focused and no text is selected on the page (the browser's to cut), and not behind a dialog (the page's guard from W81).
- **Not done:** the system clipboard (W82); cutting a run of labels.

#### W84 — The annotation of record is the JSON document; the editor is moved onto it first

**Decided 2026-11-27** (design 13, answers to Q2, Q-N2, Q3, Q4, Q5). W34 already made `xkl.annotation/1` the file of record and TextGrid an import and export; the editor was built on TextGrid (W56 to W83) and is now moved to what W34 said.

- **Order:** before any of the new feature, in steps: a design for the move (14), then J1 (the document in Go), J2 (TextGrid import and export, ids minted at import, the semantic round trip), J3 (the page and API read and save the JSON document; a recording with only a TextGrid is imported on first open). Every existing window check must pass unchanged: that is the proof the editor did not change.
- **File name:** `<recording>.<variant>.annot.json` beside the audio, *variant* the header's label (`[A-Za-z0-9_-]{1,64}`, as the schema requires; default the schema's short name; refused if the recording has it). The name is a convenience: **what a file is lives in its header** (schema reference, variant, primary flag).
- **Several annotations of one recording, under different schemas, coexist.** A corpus is not tied to one schema, nor a schema to one corpus.
- **Schema identity:** each YAML schema has a fixed `id:` (a UUID) and a `revision:` the app raises on every write; an annotation names both.
- **Annotator:** a name set once in the settings file, written into each annotation's header.
- **Export:** TextGrid is export and legacy import only. A schema may declare an `export_tag` **only** for LaMIT-style names (`..._LEXI_LMm_VGm_C_N_G.TextGrid`, kept for backward compatibility); every other schema exports as `<recording>.<variant>.TextGrid`.
- **No code assumes LaMIT or TextGrid.** Enforced by a test that scans the non-test sources for corpus-specific lane names and for TextGrid assumptions outside the importer, exporter and legacy reader.

#### W85 — Schemas carry the lanes; four ship; the file is edited from the app or by hand

**Decided 2026-11-27** (design 13, Q-N1, Q6 and the design comments).

- **The schema file (W55) gains** `lanes:` (name, `kind: interval|point`, in screen order), `id`, `revision`, `short_name`, `export_tag` (W84). An annotation holds the lanes the user ticks when it is created; a rule that names a lane the annotation lacks is inert.
- **Four ship, embedded, YAML, a comment on every key:** *default* (`words`, `phonemes`, `landmarks`; phonemes in words, landmarks in phonemes), *LaMIT* (the ten lanes of the fullest file, one schema, no prediction lanes), *TIMIT* (`text`, `words`, `words 2`, `phones`), *Buckeye* (`words`, `canonical`, `realized`, `pos`, `phones`, `events`). They are the examples for writing a schema and **the unit-test fixtures**: the same tests run over each.
- **Editing:** the lane's *Properties* dialog changes the schema and writes the file at once, editing the YAML as a tree so comments survive; a change on disk is reloaded (an invalid file is not used, the last good one stays, the line is named); a write checks the file's hash first and asks rather than overwrite. *Open in editor* uses `MXKLAB_EDITOR`, `VISUAL`, `EDITOR`, then the system's; desktop only. **A shipped schema is copied to `~/.config/mxklab/schemas/` before it is edited.**
- **Lanes, from the lane header:** Add lane, **Properties** (name, kind, nesting; replaces Rename and Nesting), Move up and down, Delete lane (asks, Cancel focused). A new interval lane starts as one unlabeled interval; a landmark lane empty.

#### W86 — One Insert button; the toolbar by what it acts on

**Decided 2026-11-27** (design 13, Q1, Q-N4).

- **One button, *Insert*,** in place of *Add* and *Split*: it does what the Insert key does in the lane being edited (a landmark at the cursor in a landmark lane; cut the interval in two in an interval lane), and its tooltip says which. This replaces W81's name *Split* and the *Add* of W74/#90.
- **Rule:** the toolbar acts on the selection or the cursor; the lane header on a lane; the File menu on files; nothing in two places; every command shows its key. A **Delete** button is added; it asks first and names the object and the lane. The layout is tried in practice and adjusted after use.
- **Order of work:** J1 to J3, S1 (schemas), N2 and N3 (create), N4 (toolbar), N5 and N6 (lanes, the schema file); see design 13 §9.
- **Done in N4 (2026-11-27):** the toolbar is grouped (mode; history; make: Insert and Merge; clipboard and remove: Cut, Copy, Paste, Delete; review: Find and Nesting; the status; Save at the far right). One **Insert** button replaces Add and Split and says in its tooltip what it will do in the lane being edited; a **Delete** button asks first, and the question's title names the label or landmark and the lane (`Delete "a" from words?`). A tool that cannot act is dimmed with its reason in the tooltip, not hidden. **Not done:** the two-segment View/Edit control (the single mode button stays: every check reads it), and the File menu (its one entry, "New annotation…", stays beside the levels until there are more).

#### W87 — How the editor moves onto the JSON annotation

**Decided 2026-11-27** (design 14, Q1 to Q6). It is the plan for W84's first step.

- **Where it lives:** a **second `object.Service` over the corpus folder** (`store.OpenLocal`), used only for annotations, no catalog attached. A save is a revision with a base check, canonical JSON, the schema check, provenance and history in `<corpus>/.xkl/history/` (design 02's layout). The corpus folder stays as it is for audio and listing; making it a full store is later and moves no keys.
- **Import:** one document per TextGrid, the variant being the file's tag, written the first time a recording is opened; the original is **never touched again** (a save writes only the document; a TextGrid comes from Export); a folder that cannot be written is opened read-only with the reason. What is snapped or differs is reported.
- **Save:** the page sends the **whole document** with the base revision; the **server mints ids** (UUIDv7) for new items. The wire shape of `GET /api/tiers` and the page's `Edits` model stay (items gain ids, sets gain variant, revision and schema); lane positions change only with no edits pending.
- **The Go side also refuses an interval lane with a gap or an overlap**, as a last defence against a page bug (W41's "structure only" is widened by this one cheap check).
- **Hosted deployment:** annotations stay read-only there until sharing and ownership are decided.
- **Goes:** the save-mode dialogs, `.bak` and `_edited`, then the TextGrid patcher (its own PR). History replaces `.bak`; a stale base is a conflict the page asks about.
- **Steps:** J1 (the document and the service), J2 (import and export), J3 (the page reads and saves documents), J4 (remove the patcher). **Proof:** an equivalence test over every local corpus TextGrid, every existing window check unchanged, round trips, revisions, untouched originals, known-bad versions (design 14 §7).

#### W88 — The schemas live in their own repository, xkl-schemas

**Decided 2026-11-27.** The document types, their JSON Schemas, the specifications, the conformance fixtures and the annotation schemas that ship (default, LaMIT, TIMIT, Buckeye) are kept apart from the tools that use them, in a sibling repository, **`speech-coder/xkl-schemas`** (`~/xkl-schemas`), so that they belong to no one program and other tools, apps and languages can use them. The first user is this program, with no special standing there.

- **Licence MIT for everything** in it (specifications, schemas, fixtures, code). **Private** on GitHub while incubating, public when `xkl` and `xkl-ws` are released as MIT.
- **What moved:** `packages/annotation-schema` (the Zod definitions, generator, tests, fixtures, generated JSON Schemas) became xkl-schemas' `typescript/`, `fixtures/` and `json/`; the specifications are in its `specs/`; the new annotation schema type `xkl.annotation-schema-file/1` and the four YAML schemas are in its `annotation-schemas/`.
- **How this program gets them:** copies, committed, from `scripts/sync-schemas.sh`: `json/` to `api/schemas/data`, `fixtures/` to `api/schemas/fixtures`, `annotation-schemas/` to `api/annotation/shipped`. The build and the tests need nothing outside this repository; `go test ./schemas -run Copies` fails if the copies differ from `../xkl-schemas` and says so loudly when it is not there. A schema is changed in xkl-schemas, never here.
- **The Go side reads the new type** (`api/annotation`): `lanes`, `id`, `revision`, `description`, `short_name` and `export_tag`, with the rules JSON Schema cannot say (lane names unique, what a lane modifies is another lane, a modification lane says which); `schema:` is the type name or the number 1 this program wrote before (a tool's own compatibility, not part of the type); `annotation.ShippedSchemas()` lists the four, parsed by the same code as any user file. Run through the Go validator they validate against the published JSON Schema, the Go half of the equivalence the repository tests in TypeScript.
- **Not done:** choosing a schema and making an annotation from it (design 13, N2 and N3).

#### W89 — Making an annotation from a schema

**Decided 2026-11-27** (design 13, N2; the answers to its questions are W84 to W86).

- **`GET /api/annotation-schemas`** lists the schemas a new annotation can be made from (today the four that ship: default, LaMIT, TIMIT, Buckeye; the user's and a corpus's own come with the schema file work, N5 and N6). **`POST /api/annotations/{id}`** with `{schema, lanes?, variant?, annotator?, language?}` makes the annotation of a recording that has none and stores it as `<recording>.<variant>.annot.json` (the variant is the schema's short name unless given). Desktop only, as saving is.
- **What is made:** the lanes the person picked (all if none are named), always **in the schema's order**; an interval lane is **one unlabeled interval over the whole recording**, a point lane has no points; a modification lane refers to the lane it modifies by id. The header names the schema (`id`, `revision`), the variant, the recording (name, rate, length from its RIFF or RF64 header; any other audio container is refused with the reason), and the annotator.
- **The first annotation of a recording is primary**, the later ones are not. **A variant that exists is a conflict (409), never replaced**; a different variant is made beside it. A lane the schema lacks, a lane named twice, a modification lane picked without the lane it modifies, a bad variant: refused with the reason and nothing written.
- **The annotator** is the settings file's `annotator` (a name set once, W84), unless the request gives one.
- **A rule that names a lane that was not picked is inert**, not an error.
- **The TextGrid export** is named `<recording>_<export_tag>.TextGrid` where the schema declares a tag (LaMIT's, for backward compatibility) and `<recording>.<variant>.TextGrid` otherwise (`praat.ExportName`).
- **No code assumes a corpus or a file format** (W84): `api/internal/generic` fails on a corpus-specific lane name in a Go or TypeScript string, or on a TextGrid named outside the places that read and write them; shown to fail on code that breaks the rule.
- **Not done:** the panel that asks (design 13, N3), choosing which lanes in a dialog, the user's and the corpus's own schemas (N5, N6).

#### W90 — The form that makes an annotation, and what it showed

**Decided 2026-11-27** (design 13, N3).

- **A recording with no annotation shows a form where the lanes would be**: "This recording has no annotation yet", the schema to make it from, its lanes each ticked (with what kind they are and what they are for), the name it is saved under (the schema's short name unless changed), and the file it will write (`<recording>.<name>.annot.json`, beside the recording). **Create** is off, with the reason said, for a name that is not legal (letters, digits, `_`, `-`, 1 to 64) or that the recording already has, for no lane ticked, and for a modification lane ticked without the lane it modifies; the server checks all of it again and what it says is shown.
- **Made, it opens in Edit mode on the first lane**, each interval lane one empty stretch, ready to be cut (Insert) and labelled; every step of it can be undone back to the empty annotation, and one Ctrl+S saves it.
- **A recording that has annotations has "New annotation…"** beside its levels (the form says "Another annotation of this recording" and can be put away): another schema, or the same under another name, beside the first.
- **A landmark lane with nothing in it is drawn while editing** (not while viewing, where a level nobody used on this recording stays out of the way): a new annotation starts with every landmark lane empty and there was nowhere to add the first landmark.
- **A containment rule that names a lane the annotation does not have is inert** (W85 said so; the code did not): a landmark cannot be outside a phone that is not there. Shared by Go and TypeScript and fixed in their shared cases.
- The form is `lib/components/NewAnnotation.svelte`, which knows nothing of the page: it is given the schemas and says what was chosen.
- **Not done:** the toolbar's File menu entry (N4), the user's and a corpus's own schemas in the list (N5, N6), choosing the annotator in the form (it is the settings file's).

#### W91 — Lane commands: add, move, rename, delete

**Decided 2026-11-27** (design 13 §7, W85's lane header; the first half of N5).

- **From a lane's header, in Edit mode:** a ⋮ button (or a right click) opens the lane's menu: **Add lane…**, **Properties…**, **Move up**, **Move down**, **Delete lane…**. A command that cannot act is dimmed with the reason: the first lane cannot move up, nor the last down; the last lane of an annotation cannot be deleted; a lane that another lane modifies cannot be deleted from under it; and none can be used while the annotation has unsaved edits or is read-only.
- **Add lane** asks for a name (not another lane's), a kind (interval or landmark) and a place (before a lane, or at the end), and offers the lanes of the annotation's schema that it lacks (a click fills the name, kind and what it modifies); an interval lane starts as one unlabeled interval over the whole recording, a landmark lane empty. **Properties** today is the lane's name; its kind is shown and fixed (an interval lane cannot become a landmark lane without losing what it holds). **Delete lane** asks first, says what goes with it, and has Cancel focused.
- **Each is stored at once as the annotation's next revision** (`POST /api/lanes/{id}`, with the base revision: an old one is a conflict), so the lanes as they were are in its history. This is not one step of the page's Undo (that holds what is IN the lanes): design 13 said "one Undo", and a lane change is instead a revision that can be gone back to; there is no screen for the history yet. Because a save of what is in the lanes names them by their place, **lane changes are made with nothing unsaved in the annotation**: the page dims the commands and says to save or undo first.
- **Renaming a lane leaves the schema's rules behind** (rules find lanes by name): the Properties dialog lists the rules that name the lane and says a new name would no longer meet them; nothing else is changed. Following a rename into the schema file is the second half of N5.
- **While a lane change is saved the page is busy** (editing, saving and the shortcuts wait until the new lanes are read back), and **while a lane's menu is open the keys are the menu's**.
- The served annotation carries each lane's role and what it modifies, and the schema it was made under (`schema_id`, `schema_revision`).
- **The second half of N5 is W92** (nesting, written to the schema file). **Not done (N6):** adding a lane of one's own to the schema, and a rename followed into the schema's file (the editor button and the watching are W93).

#### W92 — A lane's nesting is written to its schema's file

**Decided 2026-11-27** (design 13 §7 and W85; the second half of N5).

- **Properties of a lane of an annotation made under a schema also holds its nesting:** the lane it **nests in** (its boundaries are the parent's where they coincide), the lanes it is **one segmentation with** (siblings), and the interval lanes it **lies inside**. The dialog shows what the schema's own file says of the lane (by its exact name; a rule that names lanes by a pattern is not shown) and writes only what is changed.
- **It is written to the schema's file, as a change to its text** (`annotation.ApplyEdit`): the lists it concerns (`nests`, `siblings`, `contain`) are rewritten, the entries that stay are copied as they were written (with the comments above them), and everything else, down to the blank lines, is byte for byte as it was. The file's `revision` rises by one. The result is read again by the schema reader before it is written; a change that would leave the file wrong is refused.
- **A shipped schema is never written.** The first change makes a copy of it in the user's schemas folder (`<config>/mxklab/schemas/`), which then **is** the schema (a file of the user's with a shipped schema's id replaces it in the list), and the page says it made one. Other files in that folder are the person's own schemas; one that cannot be used is listed with what is wrong, never skipped in silence. A change is **refused when the file is not as the page read it** (its hash), and written whole or not at all.
- **An annotation's rules are its schema's** (`annotation.LoadUnder`): the built-in defaults, then the schema it was made under, then the user's file, then the corpus's `schema.yaml` files, each more specific one winning. Until now a created annotation did not get its own schema's rules at all. The rules are now each annotation's own in the reply (not the recording's), and follow a change to the schema at the next read.
- **What an edit leaves alone:** a containment rule with a slack or a label pattern is the person's own and is not shown or changed (only the plain "lies inside" is); an entry that already says what is asked is kept as written, comments with it; siblings in two groups become one; the file's line endings (CRLF) and its layout (block or flow, any indent) are kept. Renaming a lane and changing its relations in one go writes the relations for the new name; entries under the old name stay (said in the dialog). Edits to the schema files are made one at a time.
- **Not done (N6):** adding a lane of one's own to the schema, and following a rename into it (the editor button and the watching are W93).


#### W93 — The schema file in an editor, and read again when it changes

**Decided 2026-11-27** (design 13 §5.3; the first half of N6).

- **Open in an editor** is a button at the foot of the lane's nesting in Properties: `POST /api/annotation-schemas/{id}/open`. The program is `MXKLAB_EDITOR`, else `VISUAL`, else `EDITOR`, else the system's (`xdg-open`, `open`, `rundll32 url.dll,FileProtocolHandler`, which does not pass the path through `cmd`). It is split on spaces and started with the file's path as its one argument, **with no shell**, and nothing that is started comes from the request. A shipped schema is copied to the person's folder first, as any edit does, and the page says so. **Desktop only** (403 where there is a sign-in), as editing is; it takes only `application/json` (415 otherwise), so a form or a `text/plain` body from another site's page cannot start a program even before the desktop guard looks at it.
- **A program that ends within 0.6 s with an error is reported** with the file's path and what to do: a terminal editor named by `VISUAL` or `EDITOR` (micro, vim) cannot be started from a window with no terminal, so the answer says to name a graphical one in `MXKLAB_EDITOR`. One that keeps running, or ends well, is the person's.
- **The page reads the schema files again every two seconds** while it is shown (not while saving or while a lane command is working), by their hashes, and says in the status line when the schema of the annotation on screen was **changed in its file** (with its new revision), is **gone**, or when the person's file **cannot be used** so that the shipped one is used instead; a file that is a problem and was not before is named. The rules of the annotations on screen are read again. A failure to read is not a change. Polling, not file-system events: it is the same on every system, and over the WSL boundary events from Windows editors do not arrive.
- **Not done:** see W94.


#### W94 — A lane of one's own, and a rename, followed into the schema's file

**Decided 2026-11-28** (design 13 §7; the second half of N6).

- **Asked first, by a box, never by default.** In the Add dialog, a name the annotation's schema lacks offers *Also add it to the schema X*; in Properties, a new name for a lane the schema's file names offers *Also rename it in the schema X*. Nothing is written to the schema unless the box is ticked: a schema is shared by every annotation made from it, and a shipped one is copied to the person's folder at the first change (W92), so this is a bigger step than changing one annotation.
- **Two more edits to the file's text** (`annotation.ApplyEdit`, the same hash check, copy-on-edit and revision bump as W92): **`add_lane`** puts `name` and `kind` in the schema's `lanes` (written in block style), before the schema's lane of that name if it has one, else at the end; a lane it already has is refused. **`rename_lane`** writes the new name in place of the old **wherever the file names the lane exactly**: a lane's `name` and `modifies`, `nests`, `contain`, `siblings`, `empty_means`. It replaces each value where the parser says it is and touches no other byte, quotes kept, quoted anew when the new name needs it. A pattern is left alone unless it is the name (`overflow_lanes`, `parent: "[ix]*"`); a name the file does not have, a new name that is another lane's, or a value that cannot be replaced safely (a block scalar) is refused.
- **A rename carries the lane's rules with it,** so renaming and changing its nesting in one go writes the nesting under the new name, over what was carried.
- **The annotation goes first.** The lane is added to, or renamed in, the annotation before the schema is asked; if the schema then refuses, the dialog closes (a retry would do the annotation's half twice) and the status line says what was done and what was not. A name with a line break or spaces at its ends is refused with that reason, and the box is not offered for a new name the schema already has for another lane. The list of schemas says every name a file gives a lane (`mentioned`, `empty_means` included), which is what the rename offer is judged on. **Known:** a pattern that matched the old name (`parent: "^words$"`) is not changed and no longer matches the lane; and a name the parser cannot replace safely (an anchor, a block scalar) is refused after the annotation was renamed, which the status line says.
- **Not done:** deleting a lane from the schema (a lane taken out of an annotation is not taken out of its schema), and a rename of a lane in the *other* annotations made from the schema.


#### W95 — Replace all beyond one lane; always ask before a lane is deleted or renamed

**Decided 2026-11-28.**

- **Replace all has a scope:** *the lane being edited* (as W71), *every lane of this annotation*, or *all the annotations of this recording* (offered when there is more than one). Edit mode only, as before. It is worked out first from the labels as they now read (unsaved edits included, deleted intervals out, cut ones and new landmarks in) and the question gives the numbers by annotation and lane. **Cancel changes nothing; confirmed, it is one step to undo whatever the number of annotations**, and nothing is saved until the person saves (each annotation is its own save). A lane chosen in the search bar narrows it by name in every annotation. An annotation that cannot be written to is left alone and said, with the number of matches it would have had; a replacement that would leave a label empty or on several lines is not made, as in W71. This relaxes W60's one-lane rule **for Replace all only**: nothing else edits more than one lane.
- **Later, not now:** a corpus-wide search and replace (every recording, not only the one open). It is a separate feature with its own preview and its own saves, annotation by annotation, each a normal revision with its history.
- **Always ask before a lane is deleted or renamed, and say that it may break existing annotations.** Deleting a lane already asked (W91); renaming now asks as well, naming both names and, when the schema's file is renamed with it (W94), the schema, and says: *Rules, schemas and other annotations find a lane by its name, so this may break any existing annotation that has a lane of this name.* Cancel keeps the name and the Properties dialog. **The same rule binds an annotation:** deleting or renaming an annotation (neither exists yet) must ask first and say what it may break.
- **Decided against:** removing a lane from the schema's file when it is deleted from an annotation. A schema is the template for every annotation made from it, and other annotations may keep the lane; the person who wants it gone from the schema edits the file (the editor button, W93). **Not done:** telling a person after a schema rename how many other annotations still have the old name (proposed, not asked for). **Later:** the corpus-wide search and replace.
- **A schema's lanes are matched to an annotation's by name** (they have no ids); written in xkl-schemas' `specs/annotation-schema-file.md`, with what a rename and a delete therefore do.

---

#### W96 — The tracks of a view are chosen from a menu; a hidden track does not ask (design 15, step WT1)

**Decided 2026-11-28 (the answers to design 15), built in WT1.**

- **The waveform, with its time axis, is always shown.** Every other track is optional, alone or in any combination: spectrogram, energy, F0, annotations (all lanes or none, no single lane), formants, spectral slice, detail. A **Tracks** button in the header opens a check-list with the presets of design 09 above it (`ui/src/lib/tracks`, `TracksMenu.svelte`).
- **A hidden track is not drawn and asks for nothing**: no spectrogram, no contour, and no slice while neither the spectral slice nor the formants is shown. Showing a track asks once; hiding it keeps what was had. The energy request also carries the manifest the timeline is built from, so with energy hidden the page asks for the same analysis over the first 10 ms and the whole contour only when it is shown.
- **A key for a hidden track says so** (the keys of the spectrogram, of the spectrum and of stepping through the annotations) rather than doing nothing. Edit mode shows the annotations and they cannot be hidden while it lasts; Find shows them.
- **`ui.tracks` in the settings file** (a list of names; left out is every track, `[]` the waveform alone, an unknown name an error naming it) is the default, applied once at start. For now the choice is the page's; it becomes the card's, and part of the workspace snapshot, with design 15's later steps.
- **The page's buttons share one style** (`ui/src/lib/theme/controls.css`: `.xk-button`, `.xk-menu`), so the Tracks menu and the editing toolbar (design 16) are one family. Buttons gain a hover colour they did not have.

---

#### W97 — The Edit/View toolbar is a command bar and a status strip (design 16, step WB1)

**Decided 2026-11-28 (the answers to design 16), built in WB1.**

- **A component, not markup in the page** (`EditToolbar.svelte`, props only, W17): a bar of what you can do (the View | Edit switch, the tools in four groups, Find, Nesting, Save in its states) over a strip of what is true (the lane being edited, the unsaved count, autosave, the last thing that happened, and the checks). The bar is outlined in the edit colour in Edit mode; in View mode the tools are not shown.
- **Behaviour did not change**: the same keys, the same tools and reasons; the dispatcher and the `?` list are as they were (the list names the View | Edit switch). The tooltip keys are one table (`tiers/toolkeys.ts`) that a test holds to the `?` list.
- **A command that cannot act is `aria-disabled`, drawn with a dashed edge, and keeps its tooltip with the reason**, so a keyboard can reach it; icons are drawn in the project (`Icon.svelte`, no library) and each icon-only button has a name of its own.
- **The containment check is a chip that opens a list** of the items (the first eight, "and n more"); choosing one goes to it. It is not Nesting, which keeps its own button, bar and F8.
- **Narrow bars fold** the clipboard tools and Delete into a "⋯" menu, by the toolbar's own width.
- **Not done, and said:** an Undo link beside the last message, a lane picker in the chip, a merged "Checks" entry, new keys, and a countdown to the autosave (§14 of design 16).

---

#### W98 — Insert asks for the label in a popup above the lane, pointing at the cursor

**Decided 2026-11-29 (a request), built on top of WB1.**

- **Insert a landmark and Insert a boundary** (the toolbar's Insert, the Insert key) open a popup over the page for the label of what was just made: *New landmark in LM* or *New boundary in ipa* (the label is the new interval's, the one that starts at the boundary), the time, one field called **Label**, and *Enter keeps it · Esc drops what was inserted* (`LabelPopup.svelte`). The keyboard is in the field with the label selected.
- **It leaves the editing lane in view and points at the cursor**: it sits above the lane being edited, centred on the cursor and kept inside the window, with an arrow down to the cursor; below the lane when there is no room above, never over it (`tiers/popupplace.ts`). The lane is scrolled into view, and the cursor is brought into view before inserting. **The cursor in the editing lane is drawn heavy**, in the edit colour with a halo, while the popup is open (the interval lane's cursor element, the landmark lane's canvas).
- **What did not change**: the rules (a place that has a landmark or boundary is refused; Escape drops what was inserted; Enter on the name it opened with keeps it, as "?" or unlabeled; leaving the field keeps a good label and leaves a bad or empty one as it was) are the same, and **changing a label that already exists (F2, a double click) still types over its own interval**: only the naming of what was just inserted moved.
- **Where it is measured**: the cursor's x from the timeline on the lane's own track (W6), the lane's top and bottom from the DOM. If the cursor is out of view there is nothing to point at, and the label is left as it was made, with the reader told, as before.

---

#### W99 — The label popup is also for a label that is already there, and has a Time field

*Superseded in part (2026-12-07, design 18, "one editor for what is already there"): a label that is already there is changed in the Properties dialog, and the popup, which names only what Insert just made, has no Time field; More… opens Properties.*

**Decided 2026-11-29 (a request), built on top of W98.**

- **Changing a label without the cursor on it.** F2, Enter on a focused label and a toolbar button **Label** (in the Create group) open the popup of W98 for the selected interval or landmark: *Label of the interval in ipa*. It points at the item's own start, with a heavy mark drawn there in the lane (the lanes' `cursorHot` became `hotSample`), and **the cursor stays where it is**. Escape leaves the label as it was. F2 used to find the interval through the end mark that selecting draws, which goes as soon as the cursor moves, so it worked only while the cursor was on the item; it now uses the selection, which stays.
- **The place of the start, typed.** The popup has a **Time** field, the start in ms (a landmark's place, an interval's start boundary; the first interval's, which is where the recording starts, is shown and cannot be changed). A place the item may not have is refused with the limits and the popup stays: the room dragging gives it (it stops at its neighbours and at a landmark it would strand), and, with the tick, the room of the boundaries of other lanes at the same instant that go with it. **The tick** ("with the n boundaries at the same instant in other lanes") is on, as a drag is; cleared, the boundary goes alone, as with Ctrl.
- **One step to undo.** The label and the place are one step (`joinSteps`); for what was just inserted they are part of the insert's own step, as the name always was. **Typing a place does not move the cursor** (dragging does).
- **A popup is more than one field**: moving between its fields is not leaving it; leaving it keeps a good label and place and leaves a bad or empty one as it was.
- **The view is moved to an item only when none of it is in view**; an interval whose start is off the left edge is pointed at at the edge of what is seen.
- **Not done:** both boundaries of an interval (the end is the next interval's start, and is changed there), and removing the inline field's code from the lanes, which nothing uses now.

---

#### W100 — Right-click changes a label; the browser's menu is not the page's; the keys dialog is a dialog

**Decided 2026-11-29 (requests), built on top of W99.**

- **A right click inside an interval, or on a landmark, opens its label popup** (W98, W99): the item is selected without moving the cursor, and **Edit mode is switched on if it was not** (a right click says what is wanted), unless the annotation cannot be edited, which is said.
- **The browser's own context menu ("Inspect element", "Reload"...) is left out of the page**, everywhere but in a field where text can be typed (copy and paste) and for **Shift + right-click**, which still brings it up for whoever is developing the page. It is done in the page, not by the shell's `DefaultContextMenuDisabled`, which would also take away copy and paste in the fields.
- **The keys dialog (`?`) is a native modal `<dialog>`**, as the others are, instead of a full-window overlay: never bigger than the window (its width is the window's less a margin, up to 1100 px; the list scrolls inside it, the header and footer stay), with a **close button (×)** that has the focus, Escape, `?` and a click on the backdrop. A report of the window going blank on Escape after the window was maximised with the overlay open could not be reproduced in a browser (the page does not throw and is not blank); it is a painting problem of the full-window overlay in the desktop's web view if it is anything, which the dialog's top layer avoids. **To be confirmed on the desktop.**

---

#### W101 — The header menu is "Show"; the annotation lane, toolbar included, is one component; the annotations are held while edited or unsaved; the keys are short

**Decided 2026-11-29 (requests).**

- **"Show", not "View"**: the header button that shows or hides tracks (design 15) is **Show ▾**, because *View* is the annotation lane's (View | Edit).
- **The annotation toolbar is part of the annotation lane** (`AnnotationPane.svelte`): one component draws the toolbar, the bars that search and check, the lanes and the notes under them, or **none of it** when the annotations are hidden. **The toolbar is visible only when the lanes are.** It holds no state and imports nothing from SvelteKit (W17); its parts come in as snippets, which is as far as it can go until the page's state is out of the page (the view controller of design 15, WR1 and WR2), after which it is one thing that a notebook (anywidget, Marimo) can take whole.
- **So the annotations cannot be hidden while there are edits not saved** (the toolbar, with its Save, goes with them), as they cannot be while a lane is being edited; a preset or a toggle that would is kept, and the page says why. This replaces the toolbar's earlier exception, which stayed on the page for unsaved edits.
- **The `?` list is short**: the essential, with active verbs, one line each (the long entries were two or three clauses).

---

#### W102 — The page's state and logic are a view controller (design 15, step WR1)

**Done 2026-11-29.**

- **The script of the page is `ViewController`** (`ui/src/lib/view/controller.svelte.ts`, outside `components/`, so W17 does not apply to it): one class holding the timeline, the analyses, the annotation sets and their edits, the selection, the searches and popups, and everything done to them. Every function is a field (an arrow function), every reactive value a field with its rune, and the 24 effects are in the constructor, in the order they had. The page (`+page.svelte`) is `const view = new ViewController()` and a template that reads it: 3,953 lines became 834 and 3,204.
- **No visible change, which is the rule of the step**: the window check is the same 115 checks, unchanged, all passing; the 1,187 unit tests are the same, and the tests that read the page's source read it and the controller as one (the name `view.x` or `this.x` is not what they are about).
- **How it was done**: by a script, not by hand (a TypeScript-aware rewrite: every reference to a top-level name resolved by the compiler's own symbol table, so a local that shadows a member is left alone; the template rewritten from Svelte's own AST, with its scopes for `{#each}`, snippets and `{@const}`, and shorthand attributes made explicit). The compiler's checks, not the script, are the proof that nothing was missed.
- **Next, WR2**: the template becomes a `ViewCard` component that is given a controller, and the page a host with one card.

---

#### W103 — A view is a card: `ViewCard` draws a controller, and the page is a host (design 15, step WR2)

**Done 2026-11-29.**

- **`ViewCard.svelte`** (`ui/src/lib/components/`) is the template of the page, with its styles and its window handlers: the header with the recording, the lanes and the readings, the annotation pane, the popups and the questions it asks. It is **given a controller** (`let { view } = $props()`, a `ViewController`, W102) and draws it. It imports nothing from SvelteKit (W17, held by the lint rule) and reaches the library by relative paths, as the other components do.
- **The page is a host**: `let view = $state(new ViewController())` and `<ViewCard bind:view />`, nothing else. The controller is a bindable prop because the card binds parts of it to the components it draws (`bind:query={view.query}` on the search bar), and Svelte asks, in development, that the owner of what is bound declares it so (found by running the app in development, which the window check, a production build, cannot show). **A host with several cards (WS1) does the same for each**: `<ViewCard bind:view={cards[i]} />`, not a plain `{view}`. The `$state(...)` wrapper is what lets the host bind a variable; it does not wrap the instance, which a class is not. A second recording's view is a second controller and a second card (design 15, WS1); which recordings, and the workspace that holds them, is WS2.
- **No visible change**: the window check is the same 115 checks, unchanged, all passing, and the 1,187 unit tests too.
- **What is not yet the card's alone**: the global handlers (`<svelte:window>` keys, resize, context menu) are drawn by the card, which is right for one card and is what WS1 changes (the host routes them to the active card); the header's brand mark, the keys button and the theme toggle are the card's for now, and become the host's with the workspace.

#### W104 — Several cards on one page: `AppContext` holds what they share, the host holds the cards (design 15, step WS1)

**Done 2026-11-29.**

- **What a card owns and what the application owns.** A `ViewController` keeps everything about one view (its recording, timeline, cursor, tracks, annotation sets, edits, popups). What several views share is in `AppContext` (`ui/src/lib/view/app.svelte.ts`): the theme and the fonts, the settings file (autosave, the tracks a new view starts with), the list of recordings, the shell's request to close, and the list of the cards themselves. It is made once, by the host, and each controller is given it.
- **The host** (`+page.svelte`) makes the cards, decides which is *active* and lays them out: **Add view** (header of a card; at most 8, `MAX_CARDS`) opens another view of the recording on show, with the same tracks, a fresh timeline and no cursor; **×** closes one (asking first if it has edits not saved; the last cannot be closed); **Columns** (Auto, 1 to 4) appears with more than one card. Auto gives 1, 2 (to four cards), 3 (to six) and 4 columns, never more than a card of 560 px fits in the window. The rules that can be stated without a page are in `ui/src/lib/view/cards.ts` and unit-tested (`columnsFor`, `nextActive`, `editingElsewhere`, `viewsToReload`).
- **The keyboard acts on the active card**, the one last pointed at or focused (an outline shows it when there are several). The window's key and context-menu handlers go to it; resize and scroll go to all.
- **One editing card per annotation (design 15 §5.5).** A card cannot go into Edit mode on an annotation that another card is editing or holds unsaved edits in; it says so (`This annotation is being edited in another view…`). Another *annotation*, of the same recording or another, is edited in its own card. When a card saves, the other cards of that recording that have no edits of their own read the annotations again, so that they show what is saved.
- **Saving and closing.** Ctrl+S saves the active card only. The close question (the desktop window, and the browser's own warning) counts every card: one with edits has the single "Save first"; several have one "Save <recording>" each. Autosave is the application's setting and acts on every card that has edits.
- **Found on the way:** a card's first spectrogram request was made with the timeline's placeholder (16 kHz) before the manifest had set it, and the service refused it (400) about half the time for a card added to a page. The lane is now given its recording only once the manifest has arrived (`pcmRate`). Switching a card to another recording while another rate is on show can still ask once with the old rate; not changed here.
- **Proof.** Window checks: 118, the 115 as before and three new (two cards on one recording, the second active; the annotation held by the first cannot be edited in the second; each has its own cursor and a key goes to the active one only; the second shows another recording and is edited there; the close question counts both; Ctrl+S saves the active one only and the other keeps its edit; closing the saved card leaves the other). Each was run against the defect it exists to catch (keys to every card, the close question counting only the active card, the edit rule removed) and the run failed. Unit tests: `cards.test.ts`, 17.
- **Not done (WS2 and later):** the workspace snapshot file, the workspace menu, "Open recording…". The cards are in memory only and the page opens with one. Each card still polls the annotation schemas on its own (every 2 s); the keys and Go-to-time dialogs are per card.

#### W105 — The top bar is a component and holds what is the window's: Add view and the keys list (design 15, after WS1)

**Done 2026-11-30.**

- **`AppBar.svelte`** (`ui/src/lib/components/`, props only, W17): the mxklab mark, **Add view**, **? keys**, then (with more than one view) **Columns**, then the theme. The page is left with the cards and the questions.
- **Why these two:** both are for the window and every view. Add view adds next to the active card; the keys list is the same for all, so there is **one** `KeyHelp` (the page's), opened from the bar or by `?` on the active card, and its open state is `AppContext.helpOpen` (a card's `helpOpen` is a view of it).
- **Show stays on its card** (decided with the reader): tracks are per card (design 15), so hiding one in a card changes that card only.
- **Proof:** window checks 118 as before, with the first of the three extended (the bar's order, no such buttons in a card's header, the keys button opens the one list); run with the keys button removed, the checks fail.

#### W106 — With several views, the wheel and the pointer act in the active view only (design 15, after WS1)

**Done 2026-11-30.**

- There is one active view at all times; the keyboard already acted on it (W104). Now the **wheel** over a lane and a **press** in the lanes of another view do nothing to that view: the press makes it the active one and is not also a click in its lanes, so a cursor cannot be moved in the wrong time slice. The next press seeks, the wheel then answers. With one view nothing changes.
- Done in `ViewCard` at the lanes' grid (`.workspace`): the wheel handler is skipped when the card is not active; a capture handler records, **before the press activates the card**, that it began on an inactive one, and swallows that press and its click. (Read after activation, the card already counts as active: found by the window check.)
- Not covered: the card's header and toolbar, the annotation pane and the popups work at the first click in any view, since they do not move its cursor or zoom.
- **Review fixes (2026-11-30):** the click of that press is swallowed in the capture phase, so it reaches no label, lane name or lane menu either; the flag is cleared by the next press and by a timer (a right-button press or a drag let go elsewhere has no click); the × of a card does not make it the active one before closing it; a view's recording rate (`pcmRate`) is reset when it switches recording, so that its spectrogram does not ask with the old rate; the clipboard is the application's (`AppContext.clip`), so a label copied in one view pastes in another. Left as they were: each view polls the schemas itself; creating an annotation or changing lanes in one view does not yet reload the others of that recording.
- **Proof:** window checks 118; the first multi-view check extended (wheel on an inactive view moves nothing, on the active one moves its cursor only; the first click on the other view activates it and leaves its cursor, the second seeks); run with the guard removed, it fails.

#### W107 — Print, Export to CSV, and twelve views (design 15, after WS1)

**Done 2026-11-30.**

- **Print.** The bar's **Print** button and **Ctrl+P** call `window.print()`: the whole page, every view as it is on screen. That is all Wails' `WebviewWindow.Print()` does on Linux (v3.1.0 runs `window.print();` in the page), so the page does it itself and the same code serves a browser. Ctrl+P is taken by the page (the web view has no print key of its own) and listed in `?` (group Page). On paper the window's controls stay off by `@media print` rules: the bar's buttons and Columns and the theme (`.no-print`), a view's buttons, Show menu, editing toolbar and New annotation, and the active view's outline; a view does not break across a sheet. **Not checked:** the platform's print dialog itself (a window check cannot answer it); the check holds that the call is made, once, and that the print rules exist, and the layout was looked at under emulated print media in a browser. The theme's colours print as they are on screen.
- **Export.** The bar's **Export** writes one CSV table for every view, of what is in view (`ui/src/lib/export/csv.ts`, pure and tested). A row is something at an instant of a recording, a column it lacks is empty: `recording, view, time_ms, f0_hz, energy_db, f1_hz, f2_hz, f3_hz, f4_hz, boundary_type, tier, boundary_label, annotation`. Rows: the F0 and energy frames whose instant is in view (frames at one sample share a row; zero F0 is a reading, a missing one is empty), one row at the cursor with its formants (F1..F4; the service gives them at the cursor only), and a row for each end of each interval (`interval_start`, `interval_end`, with the interval's label) and each landmark (`landmark`), in the annotation on show with its unsaved edits. Ordered by `recording`, then `time_ms` ascending, then `view`, so two views of one recording interleave in time. A track that is hidden contributes nothing. Times are milliseconds to the microsecond. UTF-8 with a byte order mark (so a spreadsheet reads IPA), CRLF, every string value in double quotes (a quote inside doubled, RFC 4180), numbers bare, a missing value nothing between the commas (so an empty label, `""`, is not a missing one); a label that begins with `=`, `+` or `@` gets a leading apostrophe so that a spreadsheet does not run it (every other label is exactly as it is). The name is `mxklab-view-YYYYMMDD-HHMMSS.csv`, the type `text/csv;charset=utf-8`.
- **Delivery, in both worlds** (`ui/src/lib/export/save.ts`): the page first posts the bytes to `/__shell/save`; the desktop shell (`desktop/save.go`) opens the system's own Save dialog (`Dialog.SaveFile`, the page's name only a suggestion: its last path element) and writes the file, answering where, or 204 for a cancel. A browser has no such route, so the page falls back to a Blob download under the file's name and type. The web view starts no download from a link, which is why the route exists. **Not checked:** the native Save dialog itself (a check writes to the folder in `XKL_CHECK_SAVE_DIR` instead).
- **Twelve views** (`MAX_CARDS`, was eight): Auto lays 7 to 12 out in four columns.
- **Proof:** unit tests for the table (17: what is in view, order, quoting, the formula guard, each run against the defect it exists to catch) and the delivery (6); Go tests for the route (6, the path guard run against its defect); window checks 123: the 118 and five new (Print and Ctrl+P and the print rules; the export's request and note; the file's format, its order from two recordings, and its content), run with the sort reversed and Ctrl+P not prevented, and failing. Also run in Chromium: the download, its name and bytes.

#### W108 — Printing is a figure: light theme, the screen's layout scaled to the sheet, a legend under each view (design 15, after W107)

**Done 2026-11-30.** Replaces the print rules of W107, which printed the live page: the first PDF made from it (Chromium's own) had **blank figures**. Cause: a print lays the page out at the sheet's width, a lane's canvas that is resized is cleared, and nothing redraws it.

- **Print is a mode** (`AppContext.printing`): the page is drawn in the **light theme** whatever was chosen (the canvases redraw for it; the chosen theme is not changed or stored), the layout is **held as it is on screen** (the page's width and its number of columns are frozen, so that no lane changes its width), and the whole page is **zoomed to fit a landscape sheet** (960 px of content at 96 dpi). The canvases are redrawn in that layout, three frames, before `window.print()` is called. `afterprint` puts everything back; a web view that returns from `print()` at once, with its dialog still open, is put back when its window is focused again.
- **On the sheet:** the figures (waveform, time axis, energy, F0, spectrogram, formants, spectrum, the annotation lanes, every tier and not the six that fit the window), and **under each view its legend** (`PrintLegend`, `lib/export/legend.ts`, tested): the recording, rate and length, the span shown, the cursor and what the annotation says there, the annotation, the spectrum at the cursor (window, DFT or LPC and its order, F0, the peaks), and a key to the colours drawn. **Not on it:** the bar's buttons, a view's buttons, Show menu and toolbar, the lanes' gutter buttons and option boxes, the hint lines; the recording's name is text.
- **Checked** in Chromium: a PDF made through this path has one landscape page and its figure images are filled (they were blank), and the page under print media shows the screen's arrangement, light, with the legends. The window check holds the mode: Print calls `print()` once, the page is light with a legend per view meanwhile, and `afterprint` restores the theme and the zoom; Ctrl+P likewise. **Not checked:** the desktop web view's own print output (WebKit): `zoom`, `afterprint` and the focus fallback are what is relied on there.

#### W109 — The annotation track can be hidden when nothing in it is pending (reverses part of W96)

**Done 2026-11-30.** W96 kept the annotations on the page while a lane was being edited or had edits not saved, whatever the Show menu or a preset asked, and dimmed the menu's item. A preset that left them out looked as though it had been ignored. Now:

- **Nothing pending:** hiding the annotation track is allowed, in Edit mode too: the view leaves Edit mode (Edit is about the lanes) and the track goes. It asks nothing.
- **Edits not saved:** a question first, **"There are pending annotations"**, with **"Undo the pending changes and hide the annotation track"** or **Cancel**. Undo drops this view's unsaved edits, leaves Edit mode and hides the track; Cancel changes nothing. (The toolbar with its Save goes with the track, so the edits would otherwise be out of sight.)
- While a save is in progress it is not done (a note says so).
- Applies to the Show menu's item and to every preset alike (`setShown`); the menu no longer dims the item. `cannotHide`, `keptNote` and `whileEditing` are gone; `hidesAnnotations` says when a change takes the track off.
- **Proof:** unit tests for `hidesAnnotations`; window checks 123, with the two that held the old rule rewritten (Edit mode with nothing pending hides and leaves Edit mode; with an edit pending the question appears with those choices and Cancel keeps everything), and one more assertion in the multi-view check (Undo and hide drops the edit, leaves Edit mode, hides the lanes, and shown again the label is as saved); run with the question removed, the checks fail.

---

#### W110 — "New annotation…" is in the editing bar; the keys list gets its height back in WebKit

**Done 2026-12-01.** Two faults found by trying the desktop app.

- **"New annotation…"** was a small button in a line of hint text under the lanes, so it was out of sight until the page was scrolled. It was a button of the editing bar (`EditToolbar`, `newAnnotation` and `onNew`), in View and in Edit mode, beside Find; since 2026-12 it is in the card header (design 16 §15): making another annotation of the recording is not an edit of the one on show. It is there under the same conditions as before (the recording has an annotation, the corpus can be written, the one on show is not read-only); while the form is open it is dimmed (`aria-disabled`) and says why (the form is modal now, so this is only seen if it is ever made non-modal); in a narrow bar it is the plus alone; it keeps the bar's single Tab stop when it comes and goes. An annotation with no lanes has no bar, so there the old plain button under the lanes stays. **The name stays "New annotation".** It makes a whole annotation (a file, from a schema), not a lane; a lane is added with "Add lane…" in a lane's menu (W91, W94). A "New tier" button for a lane is a separate question and is not decided here.
- **The keys list** (`KeyHelp`) was one line tall in the desktop window: its scrolling area had `flex: 1`, a flex basis of 0%, which WebKit collapses in a dialog that has no height of its own (Chromium lays it out, which is why no test in Chromium showed it). It is `flex: 1 1 auto` now.
- **Proof:** the window check measures the dialog (the dialog as tall as its content, up to the window less a margin; the scroll area was 14 px of 943 before) and that the button is in the bar, in sight, opens the form, and Cancel closes it; the old selfcheck step that clicked the button under the lanes uses the bar's. 125 window checks, none failed. Unit tests for the button (both modes, absent, dimmed while the form is open, one Tab stop as it comes and goes), each with a known-bad run that fails it. Not tested: the plain button for an annotation with no lanes.

#### W111 — "New annotation" is a modal dialog in the middle of the page (after W110)

**Done 2026-12-02.** The form that makes another annotation opened under the lanes, at the bottom of the page, out of sight. It is now a dialog of the page's own (`<dialog>`, `showModal`, like the lane, go-to-time and keys dialogs) in the middle of the window, with the page behind it out of reach. **Cancel, Escape and a click outside it close it**, except while the annotation is being made (then Escape and the outside click do nothing, as the rest of the page waits). It is `NewAnnotation`'s `modal` prop; the card sets it when the recording already has an annotation. **A recording with no annotation at all still shows the form in the page**, where the lanes would be: there is nothing behind it to put out of reach and nothing to cancel back to.

- **Proof:** unit tests (modal or plain; Escape, outside click and Cancel; inside click; busy), two of them seen failing against a known-bad change (cancel while busy; the outside click removed); window checks 126, none failed: the form is a dialog, its middle is the window's middle (within 40 px across, 60 px down), it lies wholly inside the window, and the dialog's own cancel event closes it. **Not covered:** a real Escape key press (a script cannot send a trusted one into the window); the cancel event is what the browser sends for it, and the unit tests cover the handler.
- **Review (high):** a press that begins inside the form and ends over the backdrop does not cancel it; the dialog is closed, not only removed, so focus goes back to the button that opened it; Cancel is dimmed while the annotation is being made.

#### W112 — Every dialog is the same frame, `ModalDialog` (after W111)

**Done 2026-12-02.** Five components each made their own `<dialog>`: the go-to-time box, the question with choices, the lane form, the keys list and the new-annotation form. Each opened it, closed it, answered Escape, sized it and painted it on its own, and they had drifted (only the keys list closed on a click outside; the others differed in border, width, backdrop and shadow). One component, `ModalDialog.svelte`, now holds all of that, and the five put their content in it. No component but the frame may contain a `<dialog>` (a unit test reads the sources and fails if one does).

- **Look:** one border, radius, shadow, backdrop and font; a width from `size` (`sm` question or one field, `md` short form, `lg` form with a list, `xl` the keys list); never taller than the window less a margin, and what does not fit scrolls.
- **Closing:** Escape and a click outside it both ask the owner; a press that began inside and ended over the backdrop does not, nor one that began on the backdrop and ended over the form; while the page is busy with what the dialog asked, neither does anything. It is closed, not only removed, when it goes, which gives the keyboard back to the control that opened it. A dialog the browser closes by itself (a second Escape while the owner refuses, in Chromium) is opened again, since the page still says it is open. `NewAnnotation` is a dialog only when it has a Cancel handler.
- **Focus:** `onOpen` puts the focus where the dialog wants it. Setting a form's starting values and then selecting its first box now waits for the page to draw them (`tick`), so the name is selected after it is set, not before.
- **Changes people can see, on purpose:** a click outside now cancels the question, go-to-time and the lane form as well (it did only in the keys list); the lane form ignores Escape while its change is being written; widths are the four sizes (the question is a little wider, go-to-time a little narrower); all have the shadow. Nothing else a dialog does changed.
- **Proof:** unit tests for the frame (open and close, Escape, outside click, drag, padding, busy, closed on removal, size, key), six of them seen failing against a known-bad change; the other dialogs' tests unchanged but for the keys list's two (its backdrop click now begins with a press; its header, list and footer are inside the frame's content box); window checks 127, none failed, with a new one that the keys list, go-to-time and the new-annotation form have one computed look.

#### W113 — The buttons of every dialog are at its bottom right, Cancel first and the action last (after W112)

**Done 2026-12-02.** The buttons at the foot of the dialogs were laid out by each dialog (some left, some right, the action first in two and last in one, the question's Cancel inside its list of answers, the keys list with none). One component, `DialogActions.svelte`, is the row now: right-aligned at the foot of the dialog, **Cancel then the action**, and it holds the look of the buttons (a plain one, and `class="primary"` for the answer). Go-to-time (Cancel, Go), the lane form (Cancel, Add or Rename), the new-annotation form (Cancel, Create) and the keys list (Close, beside its line about `?` and Esc) use it; the question keeps its answers as a list, each with its line of explanation, and has Cancel in the row at the foot, so Cancel is last.

- **A layout fault found on the way:** the frame's content box was a flex column, and in the desktop window (WebKit) a form that is itself a flex column was left 19 px taller than its contents, so the lane form's and the new-annotation form's buttons stood 19 px higher than go-to-time's. A dialog that is padded is a plain block now; the keys list, which lays out its own header, list and footer, is still a column.
- **Review (high):** the frame forgets where a press began once the click is over, so a click with no press before it (a screen reader's) is not one outside; the lane form's Cancel waits while its change is written, as Escape does; the new-annotation form is a card in the page whenever it is not a dialog. **Declined:** calling `onOpen` again when the browser closes a dialog and it is opened again (for the lane form that would reset what was typed).
- **Proof:** unit tests (the row's content; the order of the buttons of each of the five dialogs, one seen failing with the order swapped); window checks 128, none failed: the last button of the keys list, go-to-time, the new-annotation form and the lane form ends 21 px from the dialog's right edge, the three padded ones the same distance from its bottom, and the actions are Close, Go, Create and Add.

#### W114 — A recording with no annotation has the annotation toolbar, and New annotation opens the same dialog (after W111, W113)

**Done 2026-12-02.** A recording with no annotation showed the new-annotation form in the page, under the spectrogram, where the lanes would be: a different thing from every other case, with no Cancel, and the one case where the form was not a dialog. Now the annotation area of such a recording is the same as any other, with nothing in it:

- **The toolbar is there**, over no lanes. It says **"This recording has no annotation yet."**, Edit is off (its tooltip says why and what to do), and there is no Find, no tool and no Save. **The one thing it offers is "New annotation…"**, and clicking it opens the dialog of W111/W113, with Cancel, exactly as when the recording has an annotation. The form is not on the page until it is clicked (nothing opens by itself).
- **An annotation with no lanes** (a document or an import that has none) is the same: the bar says "This annotation has no lanes." and offers New annotation. This replaces the plain button for it under the lanes (W110), which had no test; the rule is now `ui/src/lib/tiers/bare.ts` (`bareReason`, `toolbarShown`, `canMakeAnother`), with unit tests.
- **A read-only corpus** (hosted) still says in words that annotations cannot be made here, and has no bar.
- **`NewAnnotation` is now always a dialog from the card**; the inline form remains in the component (its own tests) but the card no longer uses it.
- **Review (high; most of it about the earlier dialog work in this stack):** the keys list has one Close, at the foot, with the focus (its header × is gone, so a screen reader meets one); `NewAnnotation` is a dialog whenever it has a Cancel, and the separate `modal` prop is gone; the window check compares the buttons' offsets with the page's own rem, not with pixels. **Declined:** letting Cancel and Escape through while a write is under way (the rule of W112 is that a dialog waits for what it asked; the requests here are to the local service); a press on the dialog's 1 px border counting as a click outside (very unlikely; fixing it changes how the border is drawn); the accent-filled Cancel of a question whose safe answer is to do nothing (the answer with the accent is filled in every dialog now, as W113 says); the focus of a dialog the browser closed and was opened again (running `onOpen` again would reset the lane form).
- **Proof:** unit tests for `bare.ts`, for the toolbar over nothing (the reason, Edit off, no Find, no tool, no Save, New annotation; one seen failing with Edit left on), and the existing test that the toolbar's gate counts both kinds of lanes follows the change; window checks 129, none failed: a recording with no annotation has the bar saying so, Edit off, no Find, no tool, the form not on the page, and clicking New annotation opens it in a dialog with Cancel; the whole from-scratch flow after it (LaMIT with two lanes left out, cut, label, undo, save, on disk) passes unchanged.

#### W115 — New annotation waits while a save is under way (after W110)

**Done 2026-12-02.** Every command of the bar that changes the annotations is dimmed with "Wait: the edits are being saved" while a save runs; New annotation was not, though making an annotation switches the view to the new one. It is now the same: `aria-disabled` with that reason, and a click does nothing. **The form can already be open when a save starts** (Ctrl+S, autosave), so `makeAnnotation` waits too: Create during a save makes nothing and the form says to try again when the save is over (without it the save, finishing, would put the view back on the old annotation). The bar's commands share one sentence for the wait (`WAIT_SAVING`). **Proof:** unit tests (the button dimmed with the reason and inert while saving, on again after; Create during a save asks the service for nothing and says so, and asks when no save is under way; each seen failing without its gate); window checks unchanged (129 ok).

#### W116 — The workspace is kept and put back (design 15, WS2a; W53)

**Done 2026-12-02.** The page opens as it was left. The views it had open are a **snapshot**, kept in the desktop's data folder (`~/.local/share/mxklab/workspaces/Workspace.json`, with `.current` naming the one to open), apart from the corpus and every annotation: nothing of it is written beside a recording. It has no history and no revision; each save replaces the file whole (a temporary file renamed over it, mode 0600).

- **What is kept** (`api/workspace`, format `xkl.workspace/1`): the name, the columns, the active view, and for each view in order its recording (the name in the corpus folder, no hash), the annotation level (its file), the cursor sample, the left edge and zoom (zero for the whole recording, which depends on the lane's width and is not kept as a number), and the tracks (Q5: the choice belongs to the view). Read strictly (an unknown member, a repeated one, a name that is a path, more than twelve views, a negative position: refused with the reason) and limited to 256 KiB. The page reads it leniently: a view it does not understand is dropped and the rest open.
- **When:** a short while (0.8 s) after the last change, never per keystroke; on closing the window (the shell's close waits for it); and as the page goes away in a browser (`pagehide`, a request that outlives it).
- **Where it is served:** `GET` and `PUT /api/workspace`, only when the server was given a folder for it (`workspaces:` in the config; the desktop sets it, the development configuration puts it in `../workspaces`, which is ignored by git). Elsewhere (the cloud, a test) the reading says `enabled: false`, the replacement is refused with 501, and the page goes on as before with one view.
- **Putting back:** after the list of recordings has been read, each view takes its recording, annotation level (when it is still there), place, zoom, cursor and tracks, and the settings file's default tracks do not replace its own. **A recording that is no longer in the folder keeps its view, empty**, saying which recording it was and that it is gone, and the page does not choose another for it (§5.4's default, now confirmed in use).
- **Not done, on purpose:** the **active lane** (§5.4 lists it) is not kept, because a lane is active only in Edit mode and putting a view back into Edit mode would open an annotation for editing that the person had only been looking at; nothing is lost that is not unsaved edits, which are never kept. The workspace menu (New, Open, Rename, Duplicate, Delete) and *Open recording…* with its filter are WS2b; until then there is the one workspace, *Workspace*, and the recordings list is as it was.
- **Review (high):** a workspace file that cannot be read (edited by hand, from another version) is "kept here, nothing in it", so the page starts with one view and its next save replaces the file (it had turned saving off for good); a view not yet put back is reported as the workspace had it (cursor, place, zoom, level) until its recording and annotations have loaded, so a slow service or a large file cannot make the first save overwrite them; what a view was to be put back on is dropped if another recording is chosen first; a save that failed for any reason but "nothing is kept here" is tried again after five seconds; the cloud check is `Cloud()`; a name is at most 200 bytes, and does not end in a dot or name a Windows device (CON, NUL, COM1...). **Declined:** deriving a cheaper change key than the snapshot string on every cursor move (a few hundred bytes for at most twelve views; not measured as a cost). **Not covered:** the page's own handling of an unreadable file in the window (the client and the server each have a test).
- **Proof:** Go tests for the store (kept and read back, nothing kept is not an error, the file and its folder, replaced whole, every refusal, strict decoding, a damaged file and a pointer out of the folder named) and the routes (kept and given back, refused ones keep what was there, 415, 413, no folder, a broken file mended by the next save), each seen failing against a known-bad change; unit tests for the snapshot (written and read, dropped views, bounds) and for a view put back (place, zoom, cursor, level, clamping, not put back twice, a missing recording), each seen failing; **window checks 132, none failed, with three that quit the application and open it again on the same folder**: three views (two recordings and one with no annotation, cursors at 500, 1250 and 750 ms, the first zoomed, F0 and the spectrogram hidden in some, two columns, the third active) are kept in the file of the page's format; opened again they are where they were; with one recording taken out of the folder in between, its view is empty with the notice and nothing chose another for it. With the restore turned off the two restore checks fail and the save check does not.

#### W117 — A span dragged on the waveform becomes an annotation (design 17)

**Decided 2026-12-03, built in steps A1 to A4 (one PR each).** Drag over the waveform, and a dialog turns the span into a labelled interval of a lane, or one click-distance gesture into a landmark; the same by keyboard (`w`, `e`, then `a`). All nine questions of design 17 were answered as recommended: the drag works on the waveform only; with no annotation it does nothing (*New annotation…* is the one way to start); in View mode it only sets the region; the label may not be empty; a key `a`; a span that crosses a boundary is refused; the two cuts and the label are one undo step; OK selects the new piece and closes. **Q5 widened by the person who asked:** a click (under 3 px) moves the cursor as before, a **double-click** makes a landmark, and so does a drag whose ends are on the same sample.

- **A1 (done): the pure steps, `ui/src/lib/tiers/span.ts`.** `spanOf` (order and clamp), `gestureOf` (click, span or point), `planAnnotate` (the cuts and the label as one step) and `planLandmark`. **A deviation from the design, found while writing it: a span inside a *labelled* stretch is refused** ("already labelled ..."), where design 17 §6 said the middle piece is made inside an empty *or* labelled interval. Cutting a labelled interval leaves its tail without the label (a cut's second part is new and unnamed), which loses a name without saying so; the refusal keeps the rule that nothing here throws a label away, and an annotation goes where the lane is silent or new. An end past the recording's end is its end, and a span dragged to the last sample ends at the recording's end (`total`), or one sample would be left after it. The label is kept without the spaces at its ends. A boundary within a sample of the span's end is that boundary: no piece shorter than a sample.
- **A2 (done): the drag on the waveform.** `WaveformLane` hands the pointer to the card (`pressSpan`, `dragSpan`, `releaseSpan`, `abortSpan`, `doubleClickWave` in the controller, through the grid's one pointer path, W23). A press puts the cursor there; a drag draws the region with its length and scrolls on at the lane's edge; Escape or a cancelled pointer gives it up with the region as it was; the release sets the region, the cursor at its start and the lighter end mark, and **in Edit mode asks for the dialog (`annotate`, which A3 shows)**; in View mode it only sets the region and says so. A press and release within 3 px is a click as before; the click that follows a real drag is swallowed once. Not started on a control, with another button, or on a recording with no annotation or no lane. Window check: a real drag in the shell moves nothing but the region and cursor, whichever way it goes.
- **A3 (done): the Annotate dialog and OK.** `AnnotateDialog.svelte` on the shared frame (md): lane (the annotation's own lanes of the right kind, the one being edited first, then the schema's that it lacks, marked *new lane, from the schema*; **a deviation from design §4**, which offered the schema's lanes only when none fits, since offering them always costs nothing and saves a trip to the lane menu), label (focused, required, outer spaces dropped), begin and end in ms (typing moves the marks on the page), buttons Play, Cancel, OK at the bottom right. `submitAnnotate` makes the interval (`planAnnotate`) or the landmark (`planLandmark`, after the rules' `insertProblem`) as ONE step, selects it, makes its lane the one being edited and closes; a refusal stays in the dialog with its reason. A lane of the schema is added first and **saved at once, as every lane change is**, so what can be refused (label, span, a landmark's rules) is refused *before* it is added; it needs the annotation's edits saved (the dialog says so). OK waits while a save is under way, as *Create* does (W115). The dialog closes when Edit mode or the recording goes, and is not opened while another command holds a field or asks a question. Times are checked with half a hundredth of a millisecond of slack, since the dialog shows two decimals and a recording's own end can round up.
- **Review (high) of A3:** the end rounding that refused the end of a recording whose length is not a whole hundredth of a millisecond (it would have been hit at 16 kHz, 64002 samples); a lane added and saved and then a refusal (now checked first); an old error left showing (cleared on a new span, on a double-click, on leaving Edit mode, and when the lane or label changes); an old lane-change error shown for a guard (cleared first); `NaN` in the title while a box is retyped; the dialog opened over another command's field (now not); the test that did not test the wait and the blocked lane. **Declined:** none.
- **A4 (done): the `a` key, and `p` plays the label.** `a` (not in a text box, W32) opens the Annotate dialog on the region `w` and `e` made, whichever was set first; in View mode it says to switch to Edit; with an end missing it says which (`w` or `e`) in the status strip and does nothing else; both ends on one sample is a landmark; `e` at the last sample is the recording's end (`spanOf`, as for a drag). Cancel leaves the region, so `a` opens it again; it does nothing while the dialog or the key list is open. **Added at the user's request (2026-12-04): `p` plays the selected label** (interval or the one whose end mark is drawn), and the region `w`→`e` when no label is selected, or when the region was set (`w`, `e`, `W`, `E`, `^`) while that same label was already selected; a label selected after the region was set wins. The status strip says which it is playing. `P` plays the whole file, as before. A landmark has no span, so `p` falls back to the region. Window check: `w`, `e`, `a` opens the dialog on about 400 to 900 ms, and after Cancel `a` opens it again.
- **Review (high) of A4:** `a` re-run while the dialog was open or busy (now ignored); `a` while the key list was open (ignored); `w` pressed again at the same sample left `p` playing the label (the tag is refreshed on every `w`, `e`, `W`, `E`, `^`); `p` gave no cue which it played (the status strip says); the tutorial said `a` was not built. **Declined:** none.
- **Review (high):** the sliver after a drag to the edge (found, fixed, tested against the old behaviour); a landmark past the recording's end was accepted (it now takes the duration and is refused past it, not clamped); an untrimmed label (trimmed, before it is checked, so a line end at its end is taken off rather than refused); a drag out past the edge from the edge sample was a landmark (it is a click now). **Declined:** a start or end within less than a sample of a boundary is that boundary without saying so, which cannot happen to a whole sample (tested: one sample away is a different place); the keyboard's `e` at the last sample must be mapped to `total` by the controller in A3.
- **Proof:** unit tests for each case of the design (inside a silence, at its start, at its end, the whole of it, a lane just made, a second one beside the first, across a boundary, on a labelled stretch, backwards or empty or outside, a bad label, a piece under a sample, the edits given not changed, after a delete, landmarks), each of seven known-bad changes seen failing (labelled stretch allowed, crossing allowed, no single step, click distance off by one, no cut at the start, none at the end, ends not ordered).

#### W118 — Editing is done with a tool: Select, Insert or Delete (design 18)

**Decided 2026-12-05 (design 18, eleven questions, answered as recommended except Q6 and Q9, which differ), built 2026-12-06 to 2026-12-10 in T1 to T7, one PR each, and amended by the owner's use of it.** The Edit toolbar has one tool chosen at a time, and the tool says what a click in the lane being edited means. Before, the same click could do three things depending on a mode nobody could see.

- **Three tools, Select (the default), Insert and Delete** (Alt+S, Alt+I, Alt+D; Escape from Insert or Delete goes back to Select). The table of what each gesture means in each tool is data, `ui/src/lib/tiers/tools.ts`, tested cell by cell. **A fourth tool, Adjust, existed for a day and was folded into Select** (the owner: two tools that both select, differing in whether a drag moves, are a distinction nobody should make). **Delete stays until changed** (Q6), not back to Select after one; undo is the net.
- **Insert** acts on the signal as well as the lane (a click on the waveform, spectrogram, energy or F0 works on the lane being edited); a **drag** across the lane makes an interval, cut at both ends, as one step; the drag is finished wherever it is let go (the release is looked for on the window). **Delete** asks, names both neighbours, and offers delete, merge with the one before, merge with the one after.
- **One editor, Properties,** for what is already there: a double click is a right click (a label, a boundary, a landmark), and Enter or F2 on a focused label. The popup is only for a newly inserted label. With Insert or Delete on, a double click is two clicks of the tool. Both edges, relative times (`+10`), an edge at the edge of the lane and a snap to the parent's edge are in Properties.
- **A run of labels (T5)**, in Select, in the lane being edited: Shift+click, a drag across the lane, or Shift+arrows; marked with a bar on top as well as colour; it is the region, so `p` plays it; Escape or a click on one label gives it up; any edit ends it. What acts on one label (Label, Properties, Cut, Copy, Paste, Delete, and Enter/F2 on a member) is dimmed with the reason and refused by its key, never done to the anchor alone.
- **What a run can do (T6):** Merge (toolbar and Ctrl+J) after a question, which label is kept when they differ, one step; Ctrl+arrows move every boundary 1 ms (Shift 10 ms), this lane only, farthest first, **all or none** (a refusal says which boundary and why; the edits are put back). A run touching the start of the lane or the end of the recording is not moved. The question holds autosave and other edits off while it is open. **Not built:** a toolbar button for the nudge; export of a selection (Q9: the existing CSV of the view's items, W107, is the first version); merging landmarks (Q8).
- **Zoom has a key (T7):** `z` zooms to the selected label or run (half its length either side), a landmark (half a second either side), or else the region `w` to `e`; a landmark that was picked wins over the interval the cursor is in. This replaces zoom on a double click. **Deviation from the design:** no context-menu entry, because a right click is the one editor and the lane-name menu is for lanes.
- **Review and use found:** the tool chip and the dimmed tools with reasons; a toolbar focus that was kept after a click (#151); a drag let go outside the lane did nothing; a `pointercancel` listener left behind when a lane was destroyed mid-drag; a run's region left behind after an edit, or after shortening to the anchor; Enter/F2 bypassing the run guard; a merge question that did not hold autosave off; a landmark that lost to the stale interval in `z`. All fixed with tests; the window check (`desktop/check.sh`) holds the double click, the run and the keys.
- **Known gaps, left on purpose:** no toolbar button for the nudge; the "Go to end/start of interval" keys; attributes of an item moved between lanes by cut and paste; Cancel in Properties after More... keeps the item that was inserted.
- **Linux install:** the desktop window freezes when WebKitGTK lacks GStreamer's plugins (bad, libav, pulseaudio); `docs/troubleshooting-linux.md` says what to install.

#### W119 — Annotation UI: the F0 lane under the spectrogram, taller, with a set axis (design 19, step 1)

**Decided 2026-12-11 (design 19, revised after an independent review), step 1 built the same day.** The F0 lane is drawn immediately under the spectrogram, the energy lane after it (the Show menu, `ui.tracks` and the page share the order, and a test in each of Go and the SPA holds the two lists together). It is **twice the energy lane's height** by default.

- **Settings** (`ui.annotation.f0`): `height_factor` (default 2, 1 to `max_height_factor`, default 4, at most 8), `range` (`auto`, `low` 50-300, `mid` 75-500, `high` 100-800, or `[lo, hi]` Hz), `floor_hz` and `ceiling_hz` (50 and 500, **auto only**). A bad value is an error naming the key, never clamped (W32). The page reads them on every focus, so an edit shows.
- **The axis** is linear in Hz, fitted to the voiced values of the **whole recording** with a margin (W26: scrolling never moves it); a value beyond a fixed range is drawn on its edge, never dropped; unvoiced stretches are gaps.
- **No drag handle** (designs 09 and 15 stand: no resize handles, and the workspace file is read strictly). The height is the setting, the same for every view.
- Steps 2 to 5 of design 19 (the chosen lane and boundary lines, the duration, the pointer tip, the remaining keys) follow as W120 onward, or as amendments here.

#### W120 — The lane chosen to look at, and its boundary lines over the signal (design 19, step 2)

**Decided 2026-12-11 (design 19), built the same day.** A lane can be **chosen** by clicking its name (View mode gains the name button; in Edit mode the chosen lane *is* the one being edited). It is drawn in the shape of the edited lane but in its own colour, `--lane-focus`, never `--edited` (changed since the last save) or the accent (the lane stepping goes along). Clicking the chosen lane again chooses none; **`y`** goes to the next lane (the last is followed by the first) and **`Y`** to none (refused in Edit, which says why). The choice goes with the reader into Edit and back (out of Edit the edited lane stays chosen, unless none was chosen going in); it belongs to the annotation it was made in, and the lines are not drawn while Annotations is hidden.

- **The lines.** One thin translucent line per boundary of the chosen lane over the signal stack (waveform, time axis, spectrogram, F0, energy), one layer positioned only by the Timeline (W6), no pointer events. The end of an interval is the start of the next, so a boundary is one line; a landmark lane draws its points. Thinning is by cells of time, `min_spacing_px` wide, anchored at sample 0 (panning never flickers; two lines in neighbouring cells can be closer than a cell), the boundary at the cursor (within 6 px) is always kept and drawn stronger, and a 1 px halo in the lane's ground colour keeps the line visible over the spectrogram's light and dark; `theme/hover.test.ts` holds the colours.
- **Settings** (`ui.annotation.boundary_lines`): `enabled` (true), `alpha` (0.45), `alpha_near` (0.8), `min_spacing_px` (4), `thickness_px` (1). Bad values are errors naming the key.
- The lines use `--lane-focus` in Edit mode too, though the edited lane's outline is amber; the line is the same colour whichever mode drew it.

#### W121 — The hover label of an interval carries its length (design 19, step 3)

**Decided 2026-12-11 (design 19, §3.1), built the same day.** The label under the pointer in an annotation lane says how long the interval is, in a quieter span beside the label: `120 ms`; seconds from 1000 ms, with two decimals (`1.25 s`). Measured in samples (W7) and only then rounded, so 999.6 ms is `1.00 s` and never `1000 ms`. Setting `ui.annotation.hover.duration_unit`: `auto` (default), `ms` or `s`. A landmark lane has no hover label of its own; its label and time come with the tip below.

**Step 4 (the tip over the signal), built the same day.** While a lane is chosen (W120) and the pointer is over a signal track (waveform, spectrogram, F0, energy; mouse and pen only), the item of the chosen lane at the time under the pointer is shown in a tip near the pointer (its label and length; a landmark: its label and time) and its span is shaded over the signal stack, in `--lane-focus` at 12%. Which item: for an interval lane the interval that contains the time, and on a shared boundary the one that starts there (Q63); for a landmark lane the landmark within 6 CSS px (a hit area, not a guess); nothing otherwise. The pointer is the only source of position: no key moves the tip. It is a layer of its own, so moving the pointer redraws no track. Settings `ui.annotation.hover.over_signal` and `shade_span` (both true).

#### W122 — Source: the recording is chosen in a dialog with a pattern (design 20, step S1)

**Decided 2026-12-14 (design 20, Q1–Q3), built the same day.** The `<select>` in a card's header is gone. `Source.svelte` is a button with the recording's name; it opens a dialog (`ModalDialog`) with a pattern box and the list of recordings. The pattern is on the name the list shows (the folder and the file name, no extension: `timit/sa1`), ignores case and has three modes only: **contains** (the default), **starts with**, **ends with**. Nothing in it is special: no wildcards, no regular expressions. Enter picks the first match; a pattern with no match says "No match. Change the pattern." The rule is `tiers/source.ts` (`filterRecordings`), pure and tested.

- **Deviation from design 20 §5:** the list is still the whole `GET /api/corpus` list and is filtered in the page; a server-side filter comes when a folder is too big to send whole. The sources (several folders, a base URL), recording and saving are S2 and later.
- `chooseRecording(next)` no longer takes the `<select>`; with unsaved edits it still asks first.
- The desktop check reads and sets a card's recording through the dialog (`recOf`, `pickRec`, a shim `recSel` that keeps the old call sites), and checks the dialog itself.


#### W123 — Sources: one folder per card, and the references that name them (design 20, S1b, step 1)

**Decided 2026-12-14 (design 20, §3.1a), the API built the same day.** A source is a folder of recordings; each card opens its recordings from one. The first source is the corpus of `config.yaml`; the others are folders the user added, kept in `sources.json` in the user's data folder (`config.sources`; empty means none can be added, as on the hosted deployment). A recording's **reference** says which source: the first's are as they always were (`timit/sa1`), another's are `@name/timit/sa1`, so every route that takes a recording (`/api/audio`, `/api/tiers`, `/api/analyze`, saving, lanes) takes it unchanged, and the workspace file records the source with the recording. A source's name is its folder's name reduced to letters, digits, `.`, `_` and `-`, made different from the others (`corpus-2`). The annotation documents, their history and the schema files stay in their source.

- `GET /api/sources` lists them (name, base folder, missing, and `can_add`); `POST /api/sources {path}` adds an absolute folder that exists (403 where none can be kept, or behind the hosted identity); `GET /api/corpus?source=name` lists one source's recordings by reference.
- A reference that names no source is not found; one that climbs out of its source is refused as it is for the corpus (`corpus.Resolve`).
- **Step 2, the page (built 2026-12-14):** each view has a `sourceName` (the controller; it follows the source of the recording it opens, however that was chosen) and the Source dialog's first row, **Folder**, is a menu of the base folders (a folder that is not there is dimmed). Choosing a folder lists its recordings for that view only and leaves the open recording alone; opening one of another folder's moves the view there. `AppContext` holds the sources (`sources`, `canAddSource`) and each source's list (`itemsOf`, `loadSource`). The workspace needs nothing new: a view's recording is its reference, and a start lists the sources the saved views are on before putting them back. The row is not shown with one folder and no way to add another.
- Not yet: Add folder… (the system folder dialog that gives it its path; the menu entry appears when the page is given a way to ask for one).


#### W124 — The Source dialog: choose, then Open; it is as it was left; the name is cut in the middle (design 20, S1c)

**Decided 2026-12-14, built the same day.** A click on a row of the Source dialog only **chooses** it (the row is marked); **Open** (last in the row of buttons, dimmed with its reason until a row is chosen and shown by the pattern), Enter, or a double click on a row opens it. Enter in the pattern box opens the chosen row, else the first match of a pattern that was typed, else nothing. Why not open on a click: with a long list a slip of the mouse would ask "discard your edits?" about a recording nobody meant to open, and a chosen row leaves room for the file's details beside the list later.

- **Remembered** while the view is there (in memory, not in the workspace file): the pattern, the way to match and the chosen row; the dialog opens on the recording that is open when nothing was chosen before. An old pattern is not kept across starts: it would make the list look empty.
- **The name on the card's button** is read-only text (it is a button, not a field), shown whole when it fits and otherwise cut in the middle: the start, an ellipsis and the end, the end larger since it is the file name (`compactMiddle`, measured with the font it is drawn in and again when the width changes). The whole reference is its tooltip.

#### W125 — Add folder… opens the system's folder dialog (design 20, S1b step 3)

**Decided 2026-12-14, built the same day.** On the desktop the Folder menu ends with **Add folder…**, shown when the API says a folder can be added (`can_add`). It asks the shell (`POST /__shell/folder`, `desktop/save.go`, `folderHandler`), which opens the operating system's own folder dialog (Wails `OpenFile` with `CanChooseDirectories`); the path comes back as JSON, or 204 for a cancel. The page (`export/folder.ts`, `pickFolder`) hands the path to `POST /api/sources` (the API is what checks that it is a folder, W123), lists the new source and puts **this** view on it; the other views keep theirs. A browser has no such route: the answer is "none" and the dialog says that adding a folder needs the desktop app. A dialog that fails shows the shell's message. In a check the shell answers `XKL_CHECK_FOLDER` instead, as `XKL_CHECK_SAVE_DIR` stands in for the Save dialog.

#### W126 — The microphone in the desktop shell: `getUserMedia` (design 20, Q5)

**Spiked 2026-12-14.** The page is expected to record with `getUserMedia` in the shell on all three platforms, and there is to be no recording on the Go side; **only Linux was run**, the other two are an expectation from the source. Measured on Linux in the real window: secure context, `getUserMedia`, `MediaRecorder`, `AudioContext` and `AudioWorklet` are there, and a request is not refused (Wails' Linux backend answers WebKit's permission request: allow by default). The build machine (WSL2) gave a stream (one track, WSLg's virtual microphone; a context ran at 44100 Hz, which is the context's rate and not shown to be the device's: the recording rate is for S2 to settle, design 20 §9); the samples were not looked at. macOS and Windows are read from Wails 3.1.0's source and **not run**: macOS prompts and needs `NSMicrophoneUsageDescription` in the packaged app, Windows asks through WebView2. `desktop/check.sh` has the check (a stream, or `NotFoundError` with no device; `NotAllowedError` or a missing API fails), to be run on a Mac and a Windows machine when they are available.

#### W127 — A take: its WAV, its name, its length (design 20, S2a)

**Built 2026-12-15.** The parts of recording that need no microphone, each pure and tested (`tiers/recording.ts`): **`encodeWav`** writes the take as mono 16-bit PCM WAV at the rate it was captured at (no resampling, Q6), from the chunks the recorder will collect; a sample out of range is held at the end and one that is not a number is silence (checked on known samples, and against a wrong scale and a missing clamp). **`checkRecordingName`** applies the store's file-name rules (W48: no slash or `< > : " | ? *`, no control character, none ending in a dot or space, no Windows device name, not `.tmp-…`, at most 255 bytes with `.wav`) and says why; `wavFileName` adds `.wav` once; `recordingName` makes `recording-<date>-<time>`. **The longest take** is `ui.source.max_record_minutes` in the settings file: whole minutes from 1 to 60, 30 if left out (`api/settings` `Source`; a value out of range is named in the error and the defaults are used, as for every key; the page reads it on focus into `AppContext.maxRecordMinutes`). The take is **held as 16-bit samples** (`toInt16`, per captured chunk) and the file is made with `wavParts` (the header, then the chunks themselves, into a `Blob`), which avoids joining them into one array first; the Blob still copies the bytes into its own storage, so 60 minutes at 48 kHz, mono, is about 345 MB while recording and about **690 MB for a moment while the file is made** (the chunks are let go after it). That is why the limit has a top (an earlier 120, with floats and a copy, would have peaked near 2 GB). The shell side streams to a file (W128); the Blob's copy on the page side remains. The recorder reads the limit **once, when a take starts** (`maxTakeSamples`): a change in the settings file while it runs applies to the next take. The page's default and top are checked against the Go constants by a test.

#### W128 — Record: the microphone into a take, and Save As (design 20, S2b)

**Built 2026-12-15.** **Record…** is in the Source dialog's buttons wherever the page can record (`canRecord`: `getUserMedia` and `AudioWorkletNode`); it leaves the list and opens `RecordDialog.svelte`: a name (from the date and time, checked by the store's rules, W127), **Record**, **Stop**, **Play**, a clock (m:ss.t), the last minute's countdown, a level meter, and the rate the samples are at ("48000 Hz, mono, 16 bit": the context's, not claimed to be the device's, W126). The recorder (`audio/recorder.ts`) opens the microphone with echo cancellation, noise suppression and automatic gain **off** (the take is the signal, not a call), runs an `AudioWorklet` loaded from a Blob URL that hands on 4096-sample blocks of the first channel (no output, nothing is played back while recording), and lets the microphone, the graph, the context and the module go on **every** way out: a stop, a failure after the stream was opened, a prompt that timed out, a dialog closed before the microphone answered. `Take` holds the samples as 16-bit chunks and stops at its limit with exactly that many samples; the limit (`ui.source.max_record_minutes`) is read **once, when the take starts**. A take at the limit says "30 minutes reached. Save it, or record again."

**Icons**, in the page's own set (`Icon.svelte`, stroked, 24 by 24): a microphone on **Record…**, and on the dialog's buttons a circle (**Record**; red and filled while the microphone is open, the one sign that it is), a square (**Stop**) and a triangle (**Play**). A new `filled` option of `Icon` fills a shape with the text's colour.

**Save As** is the shell's existing route (`/__shell/save`), now taking the parts of a binary file: the page sends the WAV (the header, then the chunks) as a Blob, and `desktop/save.go` **streams it into a temporary file** before it opens the Save dialog, then copies it to the chosen path (the cap is 1 GiB, up from 64 MB, and nothing is held in the shell's memory; the temporary file is removed on every way out; **it needs room for the take in the operating system's temporary folder**, which can be a small RAM disk, and a failure to store it is an error of the shell's (500, with the reason), not of the page's). It is then copied to a file beside the chosen one and renamed over it only when whole, so a copy that fails half way leaves the file that was there. The Save dialog **starts in the base folder of the source that is shown** (the page sends it as `dir`; the shell uses it only if it is a folder that is there, and otherwise the system chooses), so a take lands in the corpus by default; the person may still pick another place. In a browser it is a download. A saved take is not dropped by the first Close: the dialog says it is not saved, and the second Close drops it. After a save, the sources are listed again, so a take saved inside a source is in the list. **Not verified here:** playing a take **aloud from a person's click**: the web view refuses a play() that a script's click starts (NotAllowedError, its autoplay rule), so the check proves only that the media element decodes the take (played muted), and the dialog says "Playing was blocked by the system. Click Play again." when that happens. Not yet: Upload (S3), opening the take that was just saved.

---

## 3. Still open

Decide before the code that depends on them, not before v1 starts.

| | Open question | Blocks |
|---|---|---|
| ~~**O1**~~ | ~~Annotation import/export contract.~~ **Resolved by W34:** native JSON is the file of record, TextGrid and other formats are import/export on demand, ids are minted at import. Round trip is checked semantically. | — |
| ~~**O2**~~ | ~~Service-registry YAML shape.~~ **Resolved by W22:** YAML registers endpoints; schemas come from `/capabilities`. | — |
| ~~**O3**~~ | ~~Full-text search engine for W11.~~ **Resolved by W35 and W40:** no SQL; `tiny-finder-ws` keeps a bbolt trigram index. | — |
| ~~**O4**~~ | ~~Whether the hosted deployment is private or public.~~ **Resolved by W44:** sign-up is by allow-list; public open sign-up remains a later decision. | — |
| **O5** | `nb-ws-collaboration.md` §3 (v2 sharing and merge) remains open in full. W8 is what keeps it *possible*; none of it is scheduled. | v2 |
| **O6** | **A user settings file** (`~/.config/mxklab/config.yaml`, YAML, read into a struct like the annotation schema, W55): **the UI zoom and the UI font size must be settable there (done in W69: `ui.zoom`, `ui.font_size`)**, so a person on a screen that does not scale can choose what suits them instead of the automatic zoom (`desktop/windowsize.go`, `-zoom`) and so the choice is kept between runs. The command-line flags `-zoom` and `-size` stay and win over the file; the file wins over the automatic value. Also candidates for it: **autosave** (opt-in; done in W65, the file now exists with that one key), the default save choice (replace or copy, now remembered per recording in the page's local storage), the same-instant tolerance of W55 (as a preference, with the schema able to override it), the title bar's size (follows the zoom now). Adjusting the zoom while the window is open (Ctrl + and -) goes with it. | the zoom/size flags becoming a lasting choice; the settings page |

## 4. Deferred, deliberately

Desktop packaging (W3, W51) · accounts beyond W44 · DuckDB/Arrow export of annotations (W19) · item-level merge and sharing between users (O5) · passkeys · the service registry
beyond one hardcoded entry (O2) · TIMIT and LaBB-CAT import adapters (W34 — the Praat
importer is part of W34) · `POST /synthesize`
and everything KLSYN93.

~~The spectrogram lane until W6's kernel is proven~~ — **done.** The kernel
held: every lane added since renders through it, including one that builds its
own `TimelineState`.

**Audio device warnings (W129).** Whether a microphone or speakers can be reached is the system's, and what each web view says differs (WebKitGTK, WKWebView, WebView2), so the page says what it knows, logs it with `console.warn` or `console.error`, and shows a line; what the web view does not tell is not a warning (`ui/src/lib/audio/devices.ts`, `playerror.ts`). (1) A refused `play()` or a failing audio element gives the cause and "check the system's audio output and sound server" (the waveform's playback and the take's). (2) The microphone: the Record dialog says when it opens that the system lists none (`enumerateDevices`; it can still be tried), and a refused `getUserMedia` says why. (3) Output: the waveform says once per page that the system lists no output, where the web view lists outputs at all. *(Withdrawn by W141: WebKitGTK lists none even while it plays.)* (4) A stall: an element that is playing, has its data and whose time has not moved after 1.5 s is a device that is not taking the sound (WSLg's did this with no error at all), and it says so; it is a warning and not an end. **Not verified:** macOS and Windows (WKWebView does not list outputs, so (3) is silent there); the stall check was seen only against the faked element and the real shell's check.

**Pinned f0 and formants (W130, design 21 P1).** A value of the f0 / formants lane can be pinned (the chips are buttons with `aria-pressed`); the spectrum slice and the detail waveform will show a pinned value (design 21 P2 and P3). A pin is a *label* (`F0`, `F1`…), kept as a `SvelteSet` on the view controller, and follows the cursor: what is drawn (`pins`, `ui/src/lib/view/pins.ts`) is the pinned labels that have a peak in the frame at the cursor, so a cursor move clears nothing and needs no hook. The numbering is the lane's (ascending peaks), so a pinned F2 can be a different resonance in the next frame; that is the analysis showing, and is not hidden. A pinned label with no peak in this frame (or F0 unvoiced) stays pinned and shows as a dashed, dimmed chip that unpins; "Clear pins" clears all. In memory, per view, kept across recordings. The F0 chip no longer wears the accent (it would read as pinned); a pinned chip has a filled dot and `--pin` / `--pin-alt` (every other pin), 4.5:1 on the page and surface in the four palettes (`contrast.test.ts`), none of the cursor's violet, the edit amber or the lane teal. Hover and the accessible name are `F2 1969 Hz, 39 dB, at 1250.4 ms`; a chip is 44 px on a coarse pointer. Breadcrumbs on the other lanes are left out (design 21 §3.5). **Not verified:** the lane in the real window (layout of the dot, and of 44 px chips in the lane's fixed height, which scrolls); macOS and Windows.

**Pins on the spectrum slice (W131, design 21 P2).** A pinned value is drawn over the plot by `SpectrumLane` from `pinMarks` (`spectrum/plot.ts`): a see-through band, a line down its middle, the label with the value ("F2 1969 Hz") on the plot's own ground, laid out together on rows so labels never cover each other (`labelRows`), and, for a peak, its arrow again heavier, all in `--pin` or, for every other formant (F2, F4, F6), `--pin-alt` (`pinIsAlt`, shared with the chips). The x is the arrow's own (`peakMarker`), so the two cannot disagree. The band is as wide as the analysis can tell frequencies apart, 1 / the window (about 39 Hz at 25.6 ms), not less than 3 px, kept inside the plot; the design said "as wide as the peak", but the service gives a peak no width, so the resolution is what is honest. An inferred peak's line is dashed. A value beyond the axis is not drawn. With no envelope shown (`d`), only F0 is drawn, since no peaks are marked then. **Not verified:** the drawing itself (a canvas; only `pinMarks`, the wiring and the colours are tested), in the real window; macOS and Windows.

**Pins on the detail waveform (W132, design 21 P3).** A pinned value draws lines in the detail panel at the cursor plus or minus whole periods, 1 / f (`periodMarks`, `ui/src/lib/waveform/periods.ts`): a faint hairline across the panel with a short solid tick at the top and bottom, so the signal stays visible, in `--pin` or `--pin-alt` as on the chips and the spectrum. None is drawn on the cursor, which the panel draws. Lines nearer than 6 px (`MIN_LINE_PX`) are not drawn; the tag says how many there would be ("F4 period 0.25 ms: 160 in view, too close to draw"). Every pin has a tag in the panel's top-left corner ("F2 period 0.51 ms from the cursor"). The lines are anchored at the cursor, not at the glottal pulses: for F0 they are evenly spaced but in general off the pulses, which is why the tag says "from the cursor"; for a formant 1 / F is a ruler and not a pitch period, since the formant rings inside each pitch cycle. **Not verified:** the drawing itself in the real window (a canvas: only `periodMarks`, the wiring and the colours are tested); tags stack 13 px each, so seven pins take 91 px of the panel's 150; macOS and Windows.

**The sidecar builds and stops on Windows and macOS (W133, release plan step 1a).** `desktop/sidecar` no longer calls Linux-only functions from files with no constraint: the process group stays on Unix (`proc_unix.go`), Linux keeps its parent-death signal (`start_linux.go`), macOS and the other Unixes start the child plainly (`start_other.go`, nothing ties it to the shell: a hard kill of the shell leaves it running, not done), and Windows puts the child in a job object that ends everything in it when its handle closes (`proc_windows.go`), which the operating system closes when the shell dies however it dies. A console program has no polite stop on Windows, so `Stop` ends the tree. The child gets no console window of its own. A test compiles the package for Windows, both macOS targets and Linux (it failed before, for three of the four), and the Windows tests (`Stop` ends the child and what it started; killing the shell hard ends the child) were run for real, as the test binary from WSL on the Windows host, and fail without the kill-on-close flag. `golang.org/x/sys` and `purego`, already imported, are direct requirements in `go.mod` (`go mod tidy`). The plan is `desktop/deploy/Building the Mxklab Desktop App.md`.

**Where the shell finds xkl-ws (W134, release plan step 1b).** `sidecar.Find` (`desktop/sidecar/find.go`) decides, as a function of the system's name, `WS_DIR`, the executable's path and the home folder, so the rules are tested on any system: `WS_DIR` if it is set (a checkout's `build/xkl-ws` or a release folder's `xkl-ws`), and when it holds nothing nothing else is tried (a choice is not overridden); else `xkl-ws/` beside the executable (a release folder holds the binary and its `config/config.yaml`); inside a macOS bundle `Contents/Resources/xkl-ws/`; else the developer's checkout, `~/xkl-ws/build/xkl-ws`. The binary is `xkl-ws.exe` on Windows, and a folder of that name is not the binary. With no home folder known (Windows has no `HOME`) the checkout is not looked for at all: the old lookup joined `""` and `xkl-ws` and searched relative to wherever the program was started. The shell asks the system for the home folder (`os.UserHomeDir`) here and for the data folder's default. `brand.DataDir` returns "" when no per-user place is known (no `XDG_DATA_HOME`, home or user config dir), and the shell then stops with exit code 2 and says to choose a folder with `-data`: files must not go to a folder relative to where the program was started (Copilot's review of the PR). The folder and binary it returns are absolute (a relative `WS_DIR` was resolved a second time below the sidecar's own working directory). When nothing is found the log line says every path it tried.

**`--version` and the headless self-check (W135, release plan step 1c).** `-version` (or `--version`) prints one line, `mxklab <version> (<os>/<arch>)`, and exits before anything is started or created; the version is stamped at build time (`-ldflags "-X main.version=<tag>"`, `version.go`) and is `dev` otherwise. `-check-headless` is the check a packaged build can run on a machine with no display or sound: the shell finds and starts its xkl-ws exactly as it does for the window (so it checks the package's own layout, W134, and the loopback-only rule), makes a one-second 120 Hz tone in a temporary folder of its own (never the person's corpus), and asks the orchestrator, in process and with no port, four things: its health route, that xkl-ws is reachable with analyzers (waited for, up to 30 s), that the corpus lists the tone, and that a spectral slice comes back with an f0 within 10% of the tone's (`headless.go`); it prints `ok` or `FAIL` for each, and exits 1 if any failed or if xkl-ws was not found (a check of a package without its service is a failed check). The window's own check (`-check`, `check.sh`) stays Linux-only; this one is for every leg of the release build. `check.sh` runs both flags.

**Where a windowed Windows build writes (W136, release plan step 1d).** A program built with `-ldflags "-H windowsgui"` has no console and, unless its streams were redirected, no standard handles either, so `--version`, `log.Printf` and the page's `/__shell/log` lines would go nowhere. `attachConsole` (`console_windows.go`) joins the console of the program that started it (`AttachConsole(ATTACH_PARENT_PROCESS)`) and points a missing stdout or stderr at it, so `mxklab --version` prints in a terminal. When there is no terminal to join (Start menu, Explorer), standard error and the `log` package write to `mxklab.log` in the data folder (`openLogFile`, `logfile.go`): appended, private to the user, and kept to two runs' worth (a log over 1 MiB at the start of a run becomes `mxklab.log.1`, replacing the one before). The file is opened before the data folder is checked and, if the data folder cannot hold it, in the system's temporary folder; it stays open until `main` has written the error `run` returned (independent review: the first version closed it before `log.Fatal` wrote, so a failure to start was lost). Nothing about the log's shape changed (Grafana later); only where it goes. Other systems are unchanged (`console_other.go`). Checked on a real Windows 11 host with a build made with `-H windowsgui`: redirected `--version`, `--version` from PowerShell, and a process started with no console (WMI `Win32_Process.Create`) that wrote its start line and its error to the file.

**The tip over the signal: the time, the track's reading, "length:" (W137, extends W121).** Asked for 2026-12-19. The tip near the pointer over a signal track no longer needs a chosen lane: it always gives **the time under the pointer**, in whole milliseconds (`time: 866 ms`, milliseconds at any length, as asked), and **what the track under the pointer has there**, on one quieter line (`time: 866 ms · F0: 120 Hz`): over the F0 lane the reading of the frame nearest the time, as the gutter picks it (`F0: 120 Hz`, `F0: unvoiced` where the frame has no pitch, nothing off the layer); over energy `energy: -29 dB`; over the spectrogram the pointer's frequency on the lane's linear axis and the level of the cell drawn there (`1850 Hz, -42 dB`: frame f painted from its t0 for one hop, channel 0 at the bottom, as `buildImage` lays them out, so the text and the picture agree; nothing outside the frames the last reply covers); over the waveform the amplitude in xkl's units (full scale 9997.56, the lane's axis), as the lane draws it: zoomed in so far that the samples are drawn, the sample nearest the pointer (`amplitude: 1234`); further out the extent of the pixel column under the pointer, the same samples `columns` draws as the column's bar (`amplitude: -1200 … 3400`); asked for the same day, after a first version gave the time only. A chosen lane's item is the line above it, now `she, length: 100 ms` (a landmark: `p, at: 500 ms`); the lane's own hover label reads `she, length: 100 ms` too, and gives no time (it sits on the interval, not at the pointer, and also shows on keyboard focus). The tracks name themselves in `data-signal` (`waveform`, `spectrogram`, and the trace lanes' `name`), which `onSignalMove` reads with the pointer's height in the track; the spectrogram lane hands each reply up with its recording (`onGram`) and a reply of another recording is never read. Readers are pure (`trace/readout.ts`). An inactive card shows no tip, as before. `ui.annotation.hover.over_signal: false` still turns the whole tip off. Independent review: the tip measured itself again only when the item changed, so a readout that grew under the same item could run off the window (both lines are read now); and a hidden lane or a failed request left the last reply to be read over a blank lane (the lane now says `onGram(null, null)` then). Copilot's review of #200: a failed request kept the view drawn before marked as served, so coming back to it fetched nothing and the tip stayed without Hz and dB (the lane now forgets it on a failure); and the spectrogram cell was picked by the rounded sample, so zoomed in (32 px a sample) the tip gave the next cell's level 8 px before the pointer reached it (the cell is now picked by the pointer's exact place; the time shown is still the rounded sample). **Not verified:** the tip in the real window (layout of the two lines; the readings are tested on known data).

**A click on an item in View chooses its lane (W138, extends W120).** Asked for 2026-12-19, once the tip of W137 was in use: in Edit a click on an interval or a landmark already made its lane the lane being edited, so the band (W121's shade over the signal) followed the click; in View it only selected the item, and the band showed only after a click on the lane's name. Now `selectLabel` and `selectLandmark` choose the lane in View as well (`setViewLane`), so the two modes behave alike. A click chooses and does not toggle: a second click in the same lane keeps it chosen, and a click on the lane's name (or `Y`) is still what chooses none. A click in another lane moves the choice there. Independent review asked whether a double click in View (which opens the interval for editing) should leave its lane chosen after Edit, since design 19 §1.2 says leaving Edit chooses no lane the reader never looked at: it does, by decision, because the first click of the double click is a click on the item, and a click on an item is looking at its lane; a single click and then Edit gives the same, and entering Edit from the toolbar with nothing clicked still leaves none chosen afterwards. Checked in a browser (headless Chromium on the dev stack): View mode, a click on a word, then the pointer over the spectrogram, gives the shade and the tip.

**One lane in View: the choice, the step keys and the selection agree; the Lines menu (W139, reverses part of W120).** Asked for 2026-12-19: there should be no lane or exactly one (none, words or phones), and only that lane's band and lines on screen, never words and phones together. The lines and the band already followed one lane (W120, W121); what showed more was three other things, each changed here:
- **The step keys' lane was independent of the chosen one** (W120 kept them apart on purpose), so View could show the words outlined in the accent (where `<`/`>` go) and the phones in `--lane-focus` (the chosen lane) at once. Now `chooseViewLane` makes the chosen lane the stepping lane too, and `setActiveTier` (which every place that sets the stepping lane now calls: a step, a match of Find, a disagreement, a click) moves the choice to that lane **while one is chosen**. With none chosen, stepping chooses nothing: "none" stays until the reader chooses. So in View there is one outline at a time: the chosen lane's, or with none chosen the plain accent outline of the lane the keys go along.
- **The selection outlived the choice**: a word's selection and its end line stayed when the phones (or none) were chosen. Choosing another lane, or none, now lets go of a selection in any other lane and of the end line; a selection in the lane chosen stays. The cursor stays where it is: it is the instant the slice and the formants are read at. (The shading of the interval the cursor is in, in every lane, is the cursor's and is unchanged.)
- **Nothing on screen said which lane was chosen**, except its outline. A **Lines** menu (`select[data-lines]`) at the start of the status strip under the toolbar, in View, lists none and the lanes in the order they are drawn (interval lanes, then landmark lanes; `y` goes along the same order). It sits outside the toolbar's roving group of buttons and outside the status's live region. In Edit there is no menu: the lane being edited is the chosen lane and the status names it.

Going to an item **as a click would** (a match of Find, a disagreement of the nesting check, a label opened by F2 or a right click, an item made by Annotate) chooses its lane in View (`lookAt`), so a selection is never left in a lane that is not chosen; in Edit only the step keys follow. A lane is moved to **by its number** wherever the caller knows it (an interval lane and a landmark lane may share a name, and the lane's own step buttons pass it); a step key along the lane the keys already go along never moves the choice. **Leaving Edit** goes through `chooseViewLane`, so the step keys and the selection follow the lane restored: with none looked at going in, the selection made in Edit goes too. In View with a lane chosen, `steppingTier` is **derived** from the chosen lane rather than kept in step with it, so nothing (a step in another annotation set, say) can set the two apart; a chosen lane with no name (some TextGrids have them) leaves the keys on the lane they fall back to, and the menu calls it `lane N (no name)`. What is let go on a change of lane: a selected interval in another lane with its end line and run, and a landmark in another lane; the end line of a region dragged over the signal is no lane's and stays with its region. (All of this came from four rounds of independent review of the first version.) A right click that opens a label or a landmark from View chooses its lane **before** entering Edit (`openForEditing(lane)`, after the checks that Edit is allowed), so Edit records it as the lane looked at and leaving Edit comes back to it with the selection (Copilot's review of #201: it entered Edit first, so with none chosen, leaving Edit went back to none and let go of the selection).

**Not done, known limits (from the last review round; older than W139):** the step keys, their stops and their outline go by a lane's **name** (`tierStopsByName`, `active={steppingTier === tier.name}`), as they always have. So with an interval lane and a landmark lane of the same name, choosing one can step along the other's stops and outline both; and with a chosen lane that has no name, the keys go along the lane they fall back to, which then has the accent outline beside the chosen lane's. Both need stepping keyed by the lane's number, a change of its own. Neither occurs in the corpora here.

Clicking the chosen lane's name still chooses none, `y` the next and `Y` none. In Edit none of this applies: the stepping lane, the lane being edited and the selection are as before (a test holds it). Checked in a browser (headless Chromium on the dev stack): the menu's eleven entries on `001/MGDB_001_v1`, a click on a word sets it to the words lane with one outline, choosing the phone lane from it moves the band and lines there, none removes them.


**A sound that will not play under WSLg names WSLg's sound server, and a script restarts it (W140).** Found 2026-12-20: under WSL, Play went silent after a few plays and the window could stop answering until focus moved to another application and back, after which every queued click was handled at once. The cause is outside the app. WSLg carries Linux sound to Windows through its Remote Desktop client; when that client stops reading, WSLg's PulseAudio blocks writing to it (its `rdp-sink` thread waits in `sock_alloc_send_pskb`, the main thread on the lock it holds), its socket stops answering, and every Linux app goes silent (WSL 3.0.5, WSLg 1.0.79, MSRDC 1.2.7391). It ignores a plain kill while stuck; `kill -9` as root in WSLg's system distribution ends it, and WSLGd starts a new one at once. It has also come back by itself, which is consistent with the client reading again when focus moves; that this is what holds the window is likely but not proven. The page's messages pointed elsewhere ("No audio output was found. Connect speakers…"), so:

- **The shell says when it runs under WSLg** (`WSL_DISTRO_NAME` set and `/mnt/wslg/PulseServer` present): `GET /__shell/audio-hint` gives one sentence naming the cause and the cure, or 204 (`desktop/audiohint.go`). The page asks once, only after a sound has failed, and adds it to that message: the waveform's play error and stall (`playError`) and the recording dialog's (`lib/audio/hint.ts`). It is shown at once without the hint and again with it, unless another message has replaced it by then. Only where the sound server can be at fault (`mayBeTheSoundServer`): a play refused by the autoplay rule, a missing decoder ("The system cannot play this audio", missing GStreamer plugins) and a recording that did not load (now said as such) get no hint, since each has another cure. A browser has no shell and gets none.
- **`desktop/wslg-audio-reset.sh`** says what state the server is in (its threads, and whether its socket answers the protocol's AUTH), restarts it only when stuck (`--force` always), waits for the new one and checks that it answers. Stuck means what lasts: a socket that does not answer, or `rdp-sink` still blocked writing 5 s after it was first seen so (it has cleared by itself before); a check that cannot be made (a permission, say, or a probe that fails in Python, whose own status is 1, so "does not answer" is 3) restarts nothing (Copilot's review of #202: a single look at the threads, and any error counted as an answer, were each enough to restart a working server or to call a failed one working). It runs from inside WSL through `wsl.exe --system`, and touches no WSL session or window.
- **Short.** Each message is what happened and, under WSLg, what to do, in about one line: "The sound did not start: the audio output is not taking it. Under WSL, WSLg's sound server may have hung: run desktop/wslg-audio-reset.sh, then play again." (The earlier wording, with "check the system's audio output and sound server" and the hint at twice the length, filled two lines across the window.)
- **Not done:** the cure itself in the app. Killing a process in WSLg's system distribution from an application is too much to do unasked; the script is one command. Reported upstream: [microsoft/wslg#1546](https://github.com/microsoft/wslg/issues/1546).

**No warning from the list of output devices (W141, withdraws W129 (3)).** Found 2026-12-20, once WSLg's sound worked again: Shift+P played the whole recording, and the page still said "No audio output was found". WebKitGTK's `enumerateDevices` lists the microphone (`["audioinput"]`) and never an output, even while it plays, so the rule "a list with something in it and none of this kind is a finding" fired on the first Play of every page in the desktop app; WKWebView lists no outputs at all. A list that does not show outputs says nothing about whether one works, so the waveform no longer asks it. A sound that does not come out is told by what it does: a refused `play()` or a failing element (W129 (1)) and a time that does not move (the stall, W129 (4)), each with W140's hint under WSLg. `missingDevice` is now for the microphone only, where WebKitGTK does list devices.

**After a play that stalled or failed, the next one rebuilds the playback (W142).** Found 2026-12-20: under WSLg, once the hung sound server had been restarted (W140's script, at 17:00), the server played a separate client's 3 s in real time, but the app played only "sim" of "simple" and then nothing, until it was restarted. The web view keeps its media pipeline, and with it its connection to the sound server, so the old connection went nowhere. Now a stall (W129 (4)), a refused `play()` or an element error marks the waveform's element, and the next Play lets the source go (`removeAttribute('src')`, `load()`), sets the same source again and loads it, at the time it was to play from (set at once, as the spec keeps it, and again on `loadedmetadata` for a web view that drops a seek made before the metadata; a newer play or Stop cancels that late seek, review finding): the web view builds a new pipeline, which connects to whatever server is there now. Once only: a play after a good one is left alone. The blob source of the desktop shell is kept, not fetched again. The recording dialog needs none of this: it makes a new element for every play. **Checked in WebKitGTK 2.52.6, not yet in the app** (2026-12-21, its MiniBrowser, a page with two elements on a 20 s tone): the server was stopped (`kill -STOP`) while one played, and restarted 6 s later by the script. While it was stopped, starting the second element froze the whole page (17 s, until the restart): the window that stops answering is this. After the restart the old element stalled with no error event, and every way out played: the element rebuilt as above (seek and play at once, from an http URL or a blob URL), a new element with the old ones kept, and a reload. So a rebuild is enough: GStreamer's one shared sound-server connection per process, which a bare `pulsesink` keeps while any old pipeline lives, does not hold WebKit back. The tests cover what the page does, with the element's `load()` faked. If the app still plays nothing after a restart, the server has most likely hung again (an `[ALSOFT]` line in the console means a new pipeline could not reach it): run the script again.

**A Reset sound button under WSLg (W143).** 2026-12-21, after W142 was checked in WebKitGTK: the hang itself cannot be fixed from
here (it is in WSLg's PulseAudio and the Windows Remote Desktop client, microsoft/wslg#1546), nor the window's freeze while it lasts
(WebKit's main thread blocks on the server), so what the app can do is make the way out one click. The red message that carries the
shell's WSLg hint (W140) has a **Reset sound** button (`SoundReset.svelte`, in the view's message and the recording dialog's): it
posts to `/__shell/audio-reset`, and the shell runs `wslg-audio-reset.sh`, embedded in the binary (an installed app has no
`desktop/` folder), with no option, so it restarts the server only if it is stuck. The hint says so: "Under WSL, WSLg's sound server
may have hung: Reset sound restarts it if so." What the script says last is the answer: a good one replaces the red message as a
passing note, a failed one stays in red (and is logged in full). Choices:

- **Only under WSLg.** The page shows the button only beside a message that ends with the shell's hint, which the shell gives only
  under WSLg (`WSL_DISTRO_NAME` and `/mnt/wslg/PulseServer`); the route answers 404 anywhere else. A browser has no shell, no hint
  and no button.
- **No `--force`.** A working server is left alone: the failure was something else, and restarting it would cut every other Linux
  app's sound. The script's message for that case now says "press Play again", which reads right in the app and in a terminal.
- **One at a time.** A second press while a reset runs is told so at once (409): two runs could see each other's new server as
  the hung one. 3 minutes at most (a run takes 5 to 15 s, its worst case about two; review finding), with its own message when it is stopped; the run is not tied to the request, so a reload does not stop it half-way.
- **The script is an argument, not stdin** (`bash -c`): `wsl.exe` reads stdin, and would eat the rest of a script fed that way.
- **After the reset nothing else is done:** the next play rebuilds the element (W142).
- **Copilot on #203.** Accepted: the script runs in a process group of its own, and the time limit kills the whole group, so no
  `wsl.exe` or `sleep` it started outlives the reply and overlaps the next reset (what a `wsl.exe` already asked of WSLg's own
  distribution runs there, out of reach; the one such step that matters, `kill -9`, is harmless twice); and in the recording
  dialog a good reset after a stall lets the stalled take go, since a stall is a warning and Play stayed disabled. Declined: telling
  apart two failures with the same text while a reset runs. The same text is the same failure, of the sound server the reset is
  restarting, and the reset's answer ("press Play again", or why not) is the answer to both.

**Play in the Source dialog, before opening (W144, extends W122).** Asked for 2026-12-21: a recording should be heard before it is
opened. The dialog's foot has **Play** just left of Cancel; it is off until a recording is chosen in the list (a click on a row, or
the open one, which the dialog starts on), and turns into **Stop** while it plays (**Loading…** while the bytes come). It plays the
chosen recording from its start until it ends or Stop. Choosing another row, opening one, Cancel, Escape or the dialog going away
stops it; a recording that finishes loading after a stop is not played. Choices:

- **Fetched whole and played from a blob** (`playBlob`, as the recording dialog plays a take), in a browser as in the desktop shell:
  the shell cannot hand an element a URL of its own scheme (W51), and one way for both is fewer to keep right. A long recording is
  fetched whole before it starts; the corpus's are seconds long.
- **A click chooses, it does not play.** A sound starting on every click while one looks down the list would be loud; Play is one
  more click, and Enter or a double click still opens.
- **Failures say why** in the dialog, as the lanes do: not loaded (`describeLoadError`), blocked by the system, or failed or stalled,
  with the shell's WSLg hint and **Reset sound** (W140, W143); a good reset frees a stalled play, so Play can be pressed again.
- The component takes the URL as a prop (`previewUrl`, the API's `audioUrl` from `ViewCard`; W17): with none, there is no Play.
- **Independent review**, all accepted: a Stop while the bytes came let the download run on (it is aborted now, and the abort is not
  a failure); another folder left the old recording playing with nothing in the list to show it (it stops when the list no longer has
  it); a stall warning stayed after the recording played to its end (taken back); a closed and reopened dialog showed what was said the
  last time (cleared on opening); and a failure's cause reached no console (logged, as the recording dialog does).
- **Not verified in the window:** that a corpus recording plays from the dialog in the desktop shell (the blob path is the one the
  lanes and the recording dialog already use there).

**The hover labels: a lane's only when its label is cut, and both narrower (W145, amends W121 and W137).** Asked for 2026-12-21:
the label over a lane covered the cursor and the place being edited, and hid the instant one was editing; and the labels were too
wide. Two changes:

- **A lane's hover label shows only for a label its box cuts** (wider than its interval, so not all of it can be read in the lane),
  on hover as on keyboard focus. A label that can be read where it is gets nothing over it. Measured, not reckoned from the text: the
  interval's button is wider inside than out (`scrollWidth > clientWidth`, with a pixel of slack). The length (W121) then shows with a
  cut label only; it is always in the tip over the signal (W137) while the lane is chosen.
- **Both labels are narrower and wrap**: the lane's is at most 18rem (and never wider than the lane's track), the tip over the signal
  at most 18rem with each line wrapping to three at most, instead of one long line or an ellipsis. A long label takes two or three
  lines.
- The window check (`desktop/check.sh`) hovers a label that fits (no label) and the same one squeezed to 6 px (its label, whole);
  its pattern for the label's text had not followed W137's `label, length: …` and now does. 147 checks passed in the window.
- **Independent review**, six accepted: a label cut by the lane's right edge (its box runs on past the lane, so the box does not cut
  it) counts as cut; both labels take their own width (`width: max-content`) before they are measured and placed, so near the window's
  right edge the tip goes left of the pointer rather than being squeezed into a column; the pointer on a label that fits no longer hides
  the focused one's label when that is cut; a label renamed, or an interval moved, under a still pointer or focus is measured again;
  the tip's lines are not clamped, so a long label does not lose its length; and the window check makes sure its first label fits
  before it calls the missing hover label a success, and puts back only the width it changed. **Declined:** that a label of two or
  three lines can be taller than its lane and spill over the lanes beside it. W121 kept it inside its lane on one line; narrow and
  wrapped is what was asked for here, and the lane under it stays readable at the label's sides.
- **Copilot on #205.** Accepted: the effect that drops the label when the view moves called `refreshLabel()` tracked, and that read
  `hover` after writing it, so zooming or scrolling with a cut label under the keyboard focus looped until Svelte stopped it
  (`effect_update_depth_exceeded`, reproduced by a test before the fix). `showLabel` now says whether it showed one, and
  `refreshLabel` runs untracked wherever it is called from.

**Insert names both sides of the new boundary (W146, design 22 step 1).** 2026-12-22, decided on `docs/design/22-boundary-popup.md`
(Q1, Q3 and Q4 as recommended; Q2 changed, for step 2: Play across plays from the start of the left interval to the end of the right
one, not a fixed span either side). A click with Insert that cuts an interval in two opens the label popup with **two cards**, laid
out as the intervals are in the lane: "Ends here" on the left, with the cut interval's label, and "Starts here" on the right, empty,
with the boundary's time between them on a spine and each card saying where its interval runs ("312–2252 ms · 1.94 s", the length
as the hover label writes it). Choices:

- **The focus starts on the first empty card, left first**, so the first boundary of an empty lane names the silence, then Tab
  takes you to the word. Tab in the left field goes to the right one and Shift+Tab back; past them Tab is the browser's, to the
  buttons. A press on a card away from its field gives that side the focus. The focused card is drawn in the lane-focus colour.
- **One step with the cut.** Enter or OK keeps both labels as part of the insertion's own step (`joinSteps`, as W118 did for one
  label): one Undo takes back the cut and both names. A side whose label was not changed is not touched (the page is handed no label
  for it). More… keeps both and opens Properties on the right-hand interval. Escape drops the cut, whatever was typed.
- **A bad label is refused on its own card**, which gets the focus; leaving the popup keeps each side that is good and leaves a bad
  or emptied one as it was (making a stretch unlabeled takes Enter, as before).
- **One card stays for** a landmark, a drag with Insert (two cuts; Q3), and any name that is not of a fresh cut.
- **`input.label-field` is still the field of what was inserted** (the right card's, when there are two); the left card's is
  `input.left-field`, so the window's self-check, which finds the popup's field by that class, works as it did. It now also checks
  the two cards' layout in the window, and names both sides and undoes them in one step.
- **About 36rem wide**, and the cards stack under 34rem of window. Steps 2 to 4 (play each side and across, move the boundary from
  the popup, light the side in the lane and over the signal) follow; then Q1, the same popup for an existing boundary.
- **Review.** One finding, fixed: the left card's label was compared untrimmed with what was typed, so an untouched label read with
  a space at an end (Praat files have them) was rewritten, trimmed, by Enter or by leaving the popup.
- **Checked in the real window** (`desktop/check.sh`): two new checks, the two cards' layout and naming both sides with one Undo,
  pass, and with #205 merged in all 149 pass.

**The boundary popup plays each side, and both (W147, design 22 step 2).** 2026-12-22. Each card of the two-card popup (W146) has
**Play**, which plays its interval: the left one from its start to the boundary, the right one from the boundary to its end; **Play
across**, at the foot, plays from the start of the left interval to the end of the right one (Q2 as decided). The one playing reads
**Stop**. `Alt+P` plays the focused side and `Alt+A` both, by the key and not the character; plain keys still type. Choices:

- **Web Audio, not the waveform lane's player** (the owner chose it when asked). The lane's audio element stops at the end of a region
  on its `timeupdate`, which WebKit fires about every 250 ms, so a side would run on into the next word, which is the very thing being
  listened for. `audio/clip.ts` cuts the stretch from the decoded samples (the same ones the waveform is drawn from, at the canonical
  rate) into an `AudioBuffer`, so it ends on the sample. `p` and the rest keep the element for now.
- **A 5 ms fade at each end** (a quarter of a stretch shorter than 20 ms), so a cut in the middle of a wave does not click (Q4: no
  snapping to a zero crossing).
- **The same failures as the element's, said in the popup.** A context that refuses to start says why (`describePlayError`); one whose
  time has not moved 1.5 s after it started is a stall (`STALL_MESSAGE`), and the play is given up, so the button is Play again for
  the press after a Reset sound. A message the sound server may be behind gets the shell's WSLg hint and **Reset sound** (W140, W143).
  After a failure or a stall the next play makes a new context, as W142 rebuilds the element.
- **WebKit starts Web Audio only after a real gesture.** In the desktop window a context made without one stays suspended and its
  `resume()` never answers (the window check measured it; MiniBrowser does the same with its default policy, and plays at once with
  `--autoplay-policy=allow`). The shell cannot change that: WebKit's website policies are fixed when the web view is made, and Wails
  makes it. A click on Play and `Alt+P` are gestures, so a person is not affected; a resume that has not answered in 1.5 s ends the play
  with "The sound did not start: the system did not let it play. Press Play again.", which a hung sound server may also cause, so the
  WSLg hint follows it. The window check's clicks are not gestures: it checks that path, and that sound really comes out is checked by
  hand.
- **Between plays the context is suspended**, so it holds no stream open on the sound server (under WSLg, what hangs), and it is closed
  when the view goes.
- **What it plays is read from the lane when Play is pressed**, so a boundary moved from the popup (step 3) plays from where it is.
- **One sound at a time.** A play from the popup stops the waveform lane's player and whatever the popup was playing; the popup's
  sound stops when it closes, however it closes. Nothing else can start a sound while it is open: a click anywhere outside it (another
  view, a play button) closes it first.
- **Review.** Accepted: a throw while starting after a late resume was lost, and left Stop on; a resume that answered after 1.5 s was
  called a stall although it then played; the context was never closed and stayed running between plays; after a stall the button
  stayed on Stop, so the press after a Reset sound only stopped. Declined: stopping the popup's sound wherever the lane's player starts,
  since nothing can start it while the popup is open (above).
- **Copilot on #207.** Both accepted: a play that ended while its context was resuming (stopped, the popup closed, or not in time)
  left the context running once the resume answered, holding the sound server's stream; it is now suspended again, unless a newer play
  has it. And a recording whose decoding failed was said to be "still loading" for ever (a failed decode is not tried again until the
  recording changes); the popup now says it could not be read, with the reason.

**The new boundary moves from the popup (W148, design 22 step 3).** 2026-12-22. The spine between the two cards of the boundary popup
(W146) has **‹** and **›** under the boundary's time; each moves the boundary 1 ms earlier or later, 10 ms with Shift. `Alt+,` and
`Alt+.` do the same from either field (with Shift, 10 ms), by the key and not the character, so a plain comma or full stop is still
typed. The lane, the two spans, the time on the spine, the cursor and the next Play follow it. Choices:

- **A drag's limits.** It stops where a drag of that boundary would: at its neighbours (W58) and at a landmark it would strand (W79),
  which are the `lo` and `hi` the lane already gives each boundary. A way it cannot go is a dimmed button, and the key that way does
  nothing; nothing is said, as for a drag. Dimmed with `aria-disabled`, not `disabled`, so a press on it still leaves the keyboard in the
  field.
- **This lane alone.** What was just cut is this lane's (W78), so no boundary of another lane at the same instant goes with it.
- **Part of the insertion's one step.** A move is folded into the cut's own step, as the names are (W146): Enter or OK keeps the labels
  and the place, Escape or Cancel drops the cut with every move, and one Undo takes all of it back. Only the boundary of a cut that is
  still being named moves: once the popup is gone (a late blur hands back its target), nothing does.
- **What is playing stops** on a move, since it is of the old place; the next Play is of the new one.
- **The popup is the same one as the boundary moves.** It was keyed by its lane and its place, so a move would have made it again and
  lost what was typed; it is keyed by what it names and by a count of insertions (`popupSerial`), so that an insertion with the number a
  dropped one had is still a new popup.
- **Checked:** the controller's moves, limits, one step, Escape and the count, and the popup's buttons and keys, each test watched failing
  against an injected defect (12); the window check moves the boundary with ›, `Alt+.` and Shift+‹ and finds the same popup, with what
  was typed and the keyboard in the field.

**The two-card boundary popup has no More… (W149).** 2026-12-24. Asked for by the owner after using step 3: More… kept both labels,
closed the popup and opened Properties on the right-hand interval, and Cancel there left the popup gone. Offered the choice (remove it,
or have Cancel in Properties return to the popup), the owner chose to remove it. The popup plays each side and moves the boundary itself
(W147, W148); what Properties adds (typing exact times, snapping to a parent lane) is a double or right click away once the boundary is
kept. The one-card popup (a landmark, an Insert drag) keeps its More…. `popupMore` no longer takes a left label. The window check's
two-card probe now also asks that there is no More….

**A boundary that was there opens in the two-card popup, in Edit and in View (W150, design 22 Q1).** 2026-12-24. Asked for by the
owner: a double or right click on a boundary opened Properties on the interval that starts there; it now opens the two intervals either
side of it in the same two-card popup as a boundary just inserted (W146–W148). A double or right click inside an interval still opens
Properties (or, from View, enters Edit for it, as before). The gesture was the owner's choice when asked: double or right click, not a
single one, so a press on a handle stays a drag. Choices:

- **In Edit** both labels can be changed, each side and both played, and the boundary moved with ‹ › and `Alt+,` `Alt+.`, as for a new
  one. Enter or OK keeps it all as **one step** from how it was when the popup opened; Escape or Cancel puts it back as it was, moves
  included; leaving the popup keeps what is good, as before. A boundary moved there and back is no step.
- **It moves as a drag of it does:** with the boundaries of other lanes at the same instant (W59), within the room they all have
  (`roomOf`); a boundary just cut still moves alone (W78, W148).
- **In View it only plays:** the labels are shown as text (an empty one as "no label"), with Play on each card, Play across and
  Close; a click on a card chooses the side `Alt+P` plays, `Alt+A` plays across, and Escape, Enter, Close or leaving it close it. View
  stays View and nothing is changed.
- **Where a boundary is, in a lane with no handles:** in View no lane has handles, so a double or right click within 4 px of an edge of a
  label's box is on the boundary there (an edge cut off by the view is not one, and the lane's own ends divide nothing, so the label is
  opened instead). A handle, where there is one, takes the click first. Only a click inside the box counts, so an event with no place is
  on the label.
- **While it is open in Edit, the page waits:** nothing else can change (the checks that gate a change, a replace and a delete say no),
  an autosave waits, and the page's keys pressed inside the popup (Ctrl+S, Ctrl+Z on one of its buttons) are the popup's, not the page's,
  so nothing is saved or undone under the step it is making. It closes if its boundary goes or the mode changes under it, keeping what it
  moved as one step.
- **Checked:** the controller (opening, one step, Escape, keeping a move, a late blur, the page held, View), the popup's read-only mode,
  and the lane's edge hit, each watched failing against an injected defect (18); the window check opens a boundary by a double click on its
  handle, moves it and puts it back with Escape, renames by a right click with one Undo, and opens one in View by a right click at a
  label's edge, read only.
- **Review.** All six accepted: a label read with a space at an end was rewritten (trimmed) by only opening and closing the popup, so
  the label is now compared trimmed, as the left card's already was; a late blur or Escape of a popup that had gone could close, or put
  back, the next one opened on the same boundary, so each opening is numbered and only the open one answers; a save started while it was
  open left its moves as separate steps, so a save keeps it first; a click refused because something else is open said nothing, and now
  says why; a label narrower than 12 px had no middle and so could not be opened at all, so such a box is the label's wherever it is
  clicked (zoom in for its boundaries); and edits replaced under it (another recording) had the old history grafted on when it closed, so
  it folds or puts back only edits that came from the ones it opened on. Each fix was watched failing its test with the fix taken out (8).
- **The window check's waits say what was on the page when they time out** (the dialogs open, the popup, the focus, the search bar): two
  runs of it failed at a Ctrl+F whose search bar did not come within 3 s, at different places and before anything of this was reached,
  and three runs after passed; it was not caught again, so the next time it happens says why.

**The popup's two sides are lit and hatched (W151, design 22 step 4).** 2026-12-24. While a two-card popup is open (a boundary just
inserted, or one that was there, in Edit or View), the side whose card has the focus is lit in the lane-focus colour and the other is
hatched, both in the popup's lane and over all the signal tracks, meeting at the boundary. `Tab` or a click on the other card swaps them,
and they follow the boundary as it moves (they are read from the lane, as what Play plays is). Choices:

- **One component for both places** (`SideShade`), placed by the timeline (W6) and taking no pointer, so a click or a drag under it is
  as before. It is not drawn on paper.
- **The hatching is in the text's own colour**, mixed thin, rather than the mockup's black, which would not show in the dark theme.
- **Nothing else looks lit while they show:** the hover's shade over the signal (W121) and the selected label's fill in the lane are
  off until the popup closes (review).
- **The popup says which side** (`onSide`); the page does not watch the focus. A popup with one card says none.

**No Actions menu; Merge is a button (W152).** 2026-12-24. The Edit toolbar is history, the tools (Select, Insert, Delete), **Merge**, Find, Checks and Save. The Actions menu is gone, and with it **Label**, **Cut**, **Copy** and **Paste** as controls: a label is edited where it is (double click, right click, Enter or F2; clearing an interval's label there does what Cut did to it). **Ctrl+C, Ctrl+X and Ctrl+V stay** (W82, W83), since copying a label with its length is what the other gestures do not do. This replaces the button parts of W82, W83 and W118's toolbar. In View, the lane menu keeps its name, **Lines**, and its tooltip is one short sentence.

**A second start shows the running window (W153).** 2026-12-24. One mxklab runs per data folder, since the catalog is one process's at a time (W35); a second start used to end with `catalog: timeout`, and from the Start menu with nothing at all. It now asks the first to show its window and ends. Another folder (`-data`) is another mxklab. Choices:

- **Our own, not the window library's single instance:** that one acts only when the window is made, after the catalog has already been refused; it is one per application, not per folder; and it needs a D-Bus session.
- **A lock file says who is first, a socket beside it carries the request.** The system drops the lock with the process, so a killed mxklab leaves nothing to clear. The first one writes where the socket is into the folder; a path too long for the system gets a private folder under the temporary one.
- **A first one that is starting or ending is waited for** (10 s), and then said to be not answering, with the folder.
- **Raising the window is a request the desktop may decline:** some show only a mark in the task bar.

**View changes nothing, and only the Edit switch leaves it (W154, amends W100, W150 and design 22).** 2026-12-27. Asked for by the
owner: a click on a boundary in View moved the cursor, and a right click on a label switched to Edit.

- **No gesture or key enters Edit but the Edit switch.** A right or double click on a label or landmark in View says "Click Edit to
  change a label." A new annotation is made and shown in View.
- **Undo and redo are Edit's:** Ctrl+Z and Ctrl+Y in View say to click Edit.
- **A click on a boundary leaves the cursor where it is.** Within 4 px of the edge of a label's box, a single click selects nothing.
  A double or right click there still opens the boundary's two cards, to play in View (W150).

**A view's messages move nothing (W155).** 2026-12-27. Asked for by the owner: the message about a sound that would not play pushed the
page down and brought up its scroll bar. A view's error and its keys' messages now float under its header, over what is there. An
error stays until it is replaced or dismissed with its ×; a keys' message still leaves after 6 s.

**In View a label opens to be played (W156, amends W154).** 2026-12-27. A right or double click on a label in View, or Enter or F2 on
it, opens its Properties read-only: Play, Close, and **Start boundary…** / **End boundary…**, which open the boundary's two cards
(W150) to play each side and across. A landmark has nothing to play and still says to click Edit.

**Reset sound is always there under WSLg, and it restarts (W157, amends W143).** 2026-12-27. A stuck sound was not always noticed,
so the button was not offered, and the script's own check could answer that the server was working. The button is in the editing
toolbar beside Checks (in the header when there is no toolbar), and a press runs the script with `--force`. The page stops what
plays and drops its playback, before and after. A window that has stopped answering cannot take the press: then run
`desktop/wslg-audio-reset.sh --force` in a terminal.
