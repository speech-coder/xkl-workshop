# Design 09 — Workspaces and client-side routing

*Rewritten for JSON objects behind the storage gateway (04). Answers incorporated: route naming (Q19), one active card (Q21), optional time linking and your card-grid mock-up (Q18), uploads through the gateway (Q23), deletion semantics (Q25).*

## Concept

A **workspace** is a set of up to eight **cards** (see Layout), each a full waveform display with a user-chosen set of tracks, arranged in a responsive grid. "Panel" and "card" mean the same thing below. Each panel shows one recording with all its tracks and is fully independent: its own cursor, zoom, window and visible lanes. Optionally, panels can be **time-linked** so that moving one moves the others (comparing speakers on the same utterance); linking is a per-workspace toggle and per pair or group, off by default (Q18).

## Routes

| Route | Screen |
|---|---|
| `/login` | Login card (03) |
| `/workspaces` | List of the user's workspaces: create, rename, duplicate, delete |
| `/workspace/:id` | One workspace |
| `/workspace/:id/panel/:panelId` | Deep link to a single panel, opened focused (Q19). An optional time (a sample position) opens it at that instant; this is how a **search result's locator** opens a workspace at the matching annotation (Q51) |
| `/settings` | Settings and preferences (10) |

The browser back button steps through workspaces and panels as history entries. The Go binary (and Caddy for the cloud) must return the application shell for these client routes; this is part of embedding the SPA, not done yet (W21).

## Stored objects (JSON, in the user root, 02)

| Object | Schema | Versioned | Indexed | Why separate |
|---|---|---|---|---|
| `workspaces/<id>.json` | `xkl.workspace/1` | yes | yes | Structure: name, layout, panel list with recording references, track choices, settings override (10) |
| `workspaces/<id>.state.json` | `xkl.workspace-state/1` | **no** | no | Volatile view state: cursor sample, samples per pixel, view start, active tier per panel |

The split matters because the view state changes on every cursor move and is autosaved. If it lived in the structural document, every save would create a revision and a history entry and re-trigger indexing, burying real history. Volatile state is last-write-wins and is not kept (Q49).

View state is exactly what the page holds in memory today: integer-sample cursor, samples per pixel, left edge (W6, W7), the active tier **by name** (W33). Nothing new is invented; it is made serialisable.

A panel's **recording reference** is `(corpus id, name, content hash)`, never a path. The hash detects a changed or replaced file; a missing recording renders an inline "unavailable" panel and the workspace still opens.

## Layout (Q18, Q70): a responsive grid of cards, one kind of card

Your mock-up (`/home/giovanni/xkl/mockup-cards.html`) and your answers to Q70 settle the model.

**The grid.** A workspace is a wrapping flex grid of **cards**. The number of columns follows the card count by default, as in the mock-up (1, 2, 2, 3, 4 columns for 1, 2, 4, 6, 8 cards), steps down on narrower windows, and **the user can choose the number of columns** (1 to 4). The **limit is 8 cards**. Each card has a minimum width of about 320 px. There are no row ratios and no drag handles, so the stored layout is only the ordered list of cards and the chosen column count (or "automatic").

**One kind of card.** A card is the present single-page waveform display. It is **not** a spectrum-only widget: the mock-up's spectrum and detail panels are two of the tracks a card can show. Everything inside one card works exactly as the page does today and stays in sync with that card's waveform and cursor.

**The user chooses the tracks of each card.** The tracks are the ones the page already has: waveform, spectrogram, time axis, energy, F0, each annotation tier, formant readings, spectrum slice, detail. The user can pick any combination, with presets for the common ones: waveform only; waveform and spectrum slice; waveform and pitch contour; waveform and spectrogram; and **full**, which is today's page. The track list is part of the card's view state.

**One column means today's page.** When a card has the width of one full column, it shows **exactly the present single-page design**: time tracks on the left, the frequency-domain tracks on the right at 3fr / 2fr (W24). As a card gets narrower it follows the same rules the page follows now, but driven by **the card's own width** (container queries, as in the mock-up) instead of the window's: the right-hand tracks move beneath the time tracks, and below about 480 px each track's label strip moves above its plot. Width follows resolution (W24, W27), so a card never asks for more detail than it has pixels. Decided (Q78): both readings hold. A workspace with one card shows today's page, and any card as wide as one column does too.

**Cards are independent**, each with its own recording, cursor, zoom, window and tracks. Optional **time linking** between cards (Q18) is a workspace setting for comparing speakers on the same utterance.

**Load.** Up to eight cards, each with spectrogram and contour requests, multiply the requests to `xkl-ws`, which already sheds load with 503. Bounds: only cards that are visible fetch; each request is sized by the card's width, not the recording's length (W27); each card aborts and coalesces its own requests (W15).

## The panel refactor

`+page.svelte` (1,196 lines) is the whole application for one waveform. In order, each step keeping the 340 existing UI tests green:
1. Extract a **panel controller**, a plain module outside `components/` (Q20), holding timeline state, request handling with abort and coalescing (W15), caches, tier selection and edit state, reporting changes through a callback.
2. Extract `WaveformPanel`, composing the existing lanes through that controller; the components stay pure (W17).
3. The route becomes a thin host that creates one controller per panel.

Consequences handled in the design: gestures bind once **per panel** (W23's structural test is updated to count per panel); the Motif key map is dispatched to the active panel only; N panels multiply requests to `xkl-ws`, which already sheds load, so the six-panel cap and visible-only fetching bound it.

## Saving and restoring

- Structure saves on change (debounced) through the gateway with the base revision; a conflict shows both versions (the structural document is small, so the choice is easy).
- View state saves debounced and on tab hide; last write wins; read on open.
- Restore: load structure, then each panel loads its recording and applies its view state; failures degrade one panel at a time.
- Cloud mode on a second device sees changes after a sync (05) or an explicit refresh; there is no push channel.

## Adding recordings (Q23, Q24)

| Source | Behaviour |
|---|---|
| Existing corpus item | Choose from the user's corpora; stores a reference |
| Local file | Uploaded through the gateway into a corpus (to Garage in cloud mode, to `~/.mxklab` on desktop); the workspace references the uploaded copy. The dialog says so plainly |
| Microphone | Raw uncompressed capture written as WAV in the browser, then uploaded as above. Needs a secure context (HTTPS or localhost; both deployments qualify), permission handling, a level meter, an explicit capture sample rate, and a consent and licence prompt at the end of each recording (W8 metadata) |

## Deleting (Q25)

Removing a panel removes a reference. Deleting a workspace deletes its two documents. Neither deletes a recording; deleting a recording is a separate, guarded action, and is a soft delete (05).

## Search

Workspace names and recording names are searchable through the finder (06), as the structural document is indexed.

## Testing

Pure tests for layout arithmetic and schema migration; existing lane tests unchanged; new tests for panel independence (two panels, different cursors, one key moves only the active one) and for time linking; gateway contract tests for the two schemas; Playwright: log in or open locally, create a workspace, add two recordings, close, reopen, find both panels where they were.

## Risks

The panel extraction touches the file that holds most behaviour, so it goes first and alone. Debounced saves racing a tab close. The layout model awaits your mock-up.

## Open points

No open points. Decided: Q70, Q71 and Q78. A search hit whose recording is in no workspace opens in a scratch workspace named **Search Results**, which the user can rename and save (Q71).
