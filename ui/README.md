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

## Browser tests: installing the browser

The component tests run in happy-dom, which simulates a page. Anything that needs a real one
(focus, paste, layout, the sign-in through the proxy) runs in Playwright, driving Chromium's
headless shell: the browser without a window, which is all a test needs and is the smallest
download (about 100 MB, kept in `~/.cache/ms-playwright`).

```sh
cd ui
bun install                # brings @playwright/test (a dev dependency)
bun run e2e:install        # = npx playwright install chromium-headless-shell
```

Check it works:

```sh
node -e "import('@playwright/test').then(async ({chromium}) => { const b = await chromium.launch(); console.log(await b.version()); await b.close(); })"
```

Notes:

- No `sudo` and no `--with-deps` were needed on Ubuntu 26.04 under WSL2 (Playwright 1.65,
  Chromium 158). On a bare server or container image that lacks the shared libraries, the
  launch fails naming one; `sudo npx playwright install-deps chromium-headless-shell` installs
  them (apt, so it asks for sudo).
- Install `chromium-headless-shell`, not `chromium`: the full build is larger and only needed
  to see the window (`headless: false`).
- The browser is a download, not part of the repository; CI must run the same install step.
- Playwright is pinned by `bun.lock`; each Playwright release expects its own browser build, so
  rerun `bun run e2e:install` after updating it.

## Fonts

Three bundled families, as CSS tokens (`src/lib/theme/fonts.css`): `--font-ui` IBM Plex Sans, `--font-annotation` Charis SIL
(tier labels), `--font-code` Lilex (key names). Charis SIL is also the fallback in every stack, because it is the one
that has the IPA symbols (W52). The files in `static/fonts` are unmodified upstream builds (OFL 1.1); `NOTICE.md` there
has the sources and checksums, and `src/lib/theme/fonts.test.ts` fails if a file changes, if a stack can no longer show
every IPA symbol, or if a canvas lane sets a font by hand instead of reading the token. A canvas takes its font as a
string, so lanes use `canvasFont(style, size, role)`, and the route redraws them when a face finishes loading.

![Tiers in IPA and X-SAMPA, in the desktop shell](../docs/screenshot-desktop-fonts.png)
