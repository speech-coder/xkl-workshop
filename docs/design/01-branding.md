# Design 01 — Branding: xklab → mxklab

## Goal

The product's display name becomes **mxklab** ("m" for modern, massive, marimo). Repository, binaries and package names do not change.

## Scope: what is renamed and what is not

| Renamed (user-visible) | Left alone (internal identity) |
|---|---|
| Wordmark in the page header | Repository `xkl-workshop`, Go module path, binary `xkl-workshop` |
| `<title>` and `app.html` | `xkl-ws`, `xkl-ui` component names |
| Favicon / icon (`static/xklab-icon.svg`) | CSS custom property names |
| Text in README, overview, executive summary | Decision numbers and history in `decisions.md` (historical text keeps "xklab") |
| Email sender name and subject lines (new, from design 03) | Log field names |
| Desktop product name and window title (Wails, W51; later) | |

## Approach

1. **One source of truth for the display name.** A single brand constant module in the SPA (name, wordmark letters, tagline), imported by header, title, login card and email text. The login card receives the name as a prop, so an embedding application can show its own branding (the request says the card must match the host's style).
2. **Wordmark.** Today the wordmark is five letters, each in one of the five theme hues (W28). "mxklab" has six letters. The new letter needs a colour decision (Q1), and the favicon, which carries the hues as literal hex, must stay in step with `theme.css`; `icon.test.ts` already enforces that.
3. **Icon.** The icon is the five hues in two palettes, light and dark. A new icon is a design task, not an engineering one; the plan keeps the existing icon until a new one exists, because a favicon that disagrees with the header for a while is harmless and a rushed one is not.
4. **Migration of stored keys.** The theme preference is stored in `localStorage` under `xkl.theme`, read by an inline script in `app.html` to avoid a flash of the wrong theme. Renaming the key would silently reset every existing user's theme. Keep the key (Q2). Server-side settings (design 10) will supersede it anyway.
5. **Documentation sweep.** Update README, `overview.md`, `executive-summary.md`. `CLAUDE.md` should note that "xklab" appears in history only.

## Tests

- A test that no user-visible string in `ui/src` still says "xklab" (allow-list the historical files).
- Existing theme and icon tests continue to pass; extend them to the sixth letter.

## Effort and risk

Small. The only real risk is the favicon rule from W28: it cannot use CSS variables, so any palette change must be made in two places.

## Decisions (your answers)

- **Q1** First answered as "reuse an existing hue or a neutral ink", and built that way (the text ink). **Reversed on 2026-11-01 after seeing it:** on the sand ground the ink read as near-black beside a brown "k", the opposite of a rainbow. The "m" now has a hue of its own, an orchid (`--title-0`) at about 295 degrees, in the widest gap of the colour wheel between the periwinkle and the rose, defined in all four palettes and held to each palette's contrast and lightness by `brand.test.ts`. The favicon keeps its five letters and does not carry the "m".
- **Q2** The `xkl.theme` storage key is kept.
- **Q3** Display name only: the product is **mxklab**; the engine is still **xkl**; no change to code, storage keys, repository or binary names.
