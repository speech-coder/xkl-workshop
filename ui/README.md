# ui — the xkl-workshop SPA

SvelteKit in SPA mode, compiled to static assets and embedded in the Go binary
(W21). Svelte 5 with runes.

```sh
bun install
bun run dev      # Vite on :5173, /api proxied to the Go binary on :8080
bun run test     # vitest
bun run lint     # eslint, including the W17 rule below
bun run build    # static output in build/, copied into api/web/ for embedding
```

## Two rules that are not style preferences

**Everything geometric goes through `Timeline` (W6).** `src/lib/timeline/` is
the single source of truth for time-to-pixel mapping. No lane computes its own
`(value / duration) * 100`, and wavesurfer.js is a *consumer* of the timeline
rather than the owner of it.

Four lanes each deriving geometry independently do not stay aligned — not under
zoom, not under scroll, not at fractional device pixels — and the drift shows
up as annotation boundaries that no longer sit where the analyst put them.
That is fatal for a tool whose whole thesis is that the panels are
time-aligned.

Times are **integer samples**. Milliseconds appear only at the `xkl-ws`
boundary; seconds are a display format. `float32` milliseconds cannot address
this corpus: past 17.5 minutes two adjacent 16 kHz samples collapse onto the
same value, and there is a test that demonstrates it.

**Components in `src/lib/components/` import nothing that assumes SvelteKit
(W17).** Enforced by eslint, not by convention: `$app/*`, `$env/*` and
`$lib/stores/*` are errors there. Everything arrives through `$props()`.

That buys two things — components testable in isolation with no SvelteKit
harness, and the ability to ship them as an ESM bundle exporting
`render({ model, el })` for anywidget, so the same waveform and tier lanes work
inside a Marimo notebook. It costs nothing today and is a rewrite in month six.

Composition, routing and data loading live in `src/routes/`, which may import
anything.

## The API base URL is empty on purpose

Code always fetches a relative `/api/...`. In development Vite proxies that to
the Go binary; in production the Go binary serves both and there is no proxy.
An absolute base would bypass the proxy and produce CORS failures that look
like server errors.
