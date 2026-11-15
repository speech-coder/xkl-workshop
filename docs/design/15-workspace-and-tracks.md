# Design 15 — Tracks you can choose, and a workspace of several views

*Status: **answered (2026-11-28), ready to build in the order of §7.** Design 09 (workspaces, W42, W43, Q70, Q71, Q78) decided the model for the cloud; this document says what applies to the desktop as it is today, and in what order to build it. §6 records the answers to the nine questions and what each changed in the text; where a section below still shows a feature the answers removed, §6 wins and the section says so.*

## 1. What you asked for

1. **Replace the drop-down list of recordings with the idea of a workspace.** Today the header's `<select>` lists every file of the corpus folder, and the page shows the one chosen.
2. **Show more than one waveform view on the same page.**
3. **Choose which tracks are visible** in a view: waveform, spectrogram, energy, F0, annotations, spectral slice.

## 2. What is already decided (09), and what is not

Decided and kept: a workspace is a set of up to **eight cards**; a card is **today's page** for one recording, independent of the others (own cursor, zoom, window, tracks, active lane); the user chooses the tracks of each card, with presets (waveform only; waveform and spectrum slice; waveform and pitch; waveform and spectrogram; **full** = today's page); the grid follows the card count and the user may choose 1 to 4 columns; a card as wide as one column looks exactly like today's page and narrower cards reflow by their own width (container queries); ~~**the structure** of a workspace is **versioned**, and **the view state** is **not**~~ (**changed on the desktop, Q1: nothing in a workspace is versioned**; it is one snapshot of the last state of the application); time linking between cards is optional and off by default; only one card is active for the keyboard (Q21); a recording is referred to by `(corpus, name, content hash)`, never by an absolute path; removing a card removes a reference, never a recording.

Not decided, because 09 was written for the cloud before the desktop existed (§3 says what changed). The open points are in §6.

## 3. What is different now

- **The page is one 3,700-line file** (`+page.svelte`), not the 1,200 lines that 09 planned to split. Everything about one recording (timeline, requests, the annotation sets, **the edits and their undo stack**, search, the dialogs) is state of that one component. Several cards means that state exists several times; the split 09 calls "the panel refactor" is now the largest piece of work, and it comes first and alone.
- **A recording has several annotations** (design 13: variants, the JSON documents of 14), each with its own unsaved edits, revision and save. A card shows one annotation of its recording at a time (a level selector), and edits to the other annotations of the same recording are kept when the level is changed, and counted by the close guard (W61).
- **Editing is real.** Undo and redo, Save (Ctrl+S), autosave, the close guard and the conflict question all assume one recording on the page. With several cards each of these needs a rule (§6, Q2 and Q3).
- **There is no login, no gateway and no routes on the desktop**: one window, local files, a YAML settings file. Design 09's `/workspaces` and `/workspace/:id` routes, the gateway objects and Q71's "Search Results" are the cloud's; the desktop needs a *local* home for workspaces (§6, Q1) and does not need routes to begin with (§6, Q7).
- **Each track costs requests** to `xkl-ws` (spectrogram, energy, F0, formants, spectral slice). A track that is hidden must not ask (§4).

## 4. Part A — choosing the tracks of a view

**The tracks** (the page's own, in its order): **waveform** (with its **time axis**), **spectrogram**, **energy**, **F0** (pitch), the **annotation lanes** (interval and landmark lanes, §4.2), **formants**, **spectral slice** (the spectrum at the cursor), **detail** (the waveform around the cursor, "spectral slice waveform").

**A card always has the waveform** (Q-spec): it is not in the menu's check-list, cannot be hidden, and carries the time axis. Every other track is optional, alone or in any combination. (This replaces the earlier rule that the time axis could be hidden while it was not the only track: there is no longer a state in which it is the only one.)

**A Tracks menu** in the card's header (a button with a check-list, each entry with its key if it has one), with the presets of 09 at its head and *Show all* / *Waveform only*. The choice is **part of the card's state** (§5.4, Q5): it is saved with the workspace snapshot and is not remembered per recording. The settings file gets a default for a new card (`ui.tracks`, a list of names; none given means all, as today), so a person who never wants the detail track never sees it.

**4.1 What hiding means.** A hidden track is **not drawn and does not fetch**: no spectrogram request while the spectrogram is hidden, and so on. What each track asks for: *spectrogram*, *energy* and *F0* each their own layer; the **slice analysis** (the DFT, smoothed and LPC spectra and the formant peaks at the cursor) is asked while **the spectral slice or the formants** is shown, and for nothing else. (An earlier draft said the detail track and the gutter readouts also needed it; reading the code, the detail waveform draws the analysis window from a constant, and the F0 and energy readouts come from their own layers, so neither does.) Showing a track asks then, once, and what was had is kept when it is hidden again. **The energy request also carries the recording's manifest**, which the timeline is built from, so with the energy track hidden the page asks for the same analysis over the first 10 ms (which answers with the same manifest and one frame) and asks for the whole contour only when the track is shown. The layout closes the gap: the left column (time tracks: the waveform with its time axis, spectrogram, energy, F0, annotations) and the right column (frequency tracks: formants, spectral slice, detail) are today's 3fr/2fr; with no right-hand track the left takes the full width (the waveform is always shown, so the left column is never empty).

**4.2 The annotation lanes: all or none (Q4).** *Annotations* is one entry in the Tracks menu and shows or hides **every** lane of the card's annotation together. There is no tick per lane and no per-lane *Hide*. That removes the half-hidden state, so the rules the earlier draft needed for it (stepping that skips hidden lanes, linked boundaries moving lanes nobody sees, a status line counting them) are not needed: with the annotations shown every lane is visible, and with them hidden none is. A hidden annotation is hidden only in the view: its edits are kept, and it still counts for the close guard and for Find. **Edit mode needs the annotations shown**: choosing Edit shows them, and hiding them while editing is refused with the reason (leave Edit first).

**4.3 Dependencies stated in the menu, not discovered.** *Spectral slice* and *Formants* need a cursor (they show "Click a lane to analyse that instant" until there is one). *Edit mode* needs the annotations shown (§4.2). *Find* searches the lanes that exist, shown or not, and goes to a hidden annotation by showing it. A key whose track is hidden says so in the status line instead of doing nothing.

## 5. Part B — the workspace, and several views

**5.1 The workspace replaces the drop-down.** The header holds the **workspace name** (a menu: New, Open, Rename, Duplicate, Delete) and the **views** are the cards of the page. A card's header has its recording's name (a menu: *Open recording…*, which lists the corpus folder in a dialog with a filter, Q6), the annotation level, its Tracks menu and *Close view*. With one card, the page is today's page with that card header on top.

**5.2 Always a workspace.** There is no "no workspace" state: the first start makes one called *Workspace*, with one card on the first recording of the folder, as the page opens today. Closing the application leaves the workspace as it was (§5.4). The drop-down stops being hard-coded without losing a way to open any recording of the folder.

**5.3 Cards.** Up to eight, in a wrapping grid; columns automatic or 1 to 4; *Add view* (another recording, or **the same recording** at another cursor, Q2); *Close view*; one card is active (a thin accent line round it, as the lane being edited is marked today) and the keyboard acts on it only. Every card reflows by its own width. **One window only** (Q9), so the page is the same one the cloud version will serve.

**5.4 What is saved (Q1, Q5): a snapshot, not a history.** A workspace is **one JSON file** in the desktop's user-data folder, in a `workspaces/` subfolder of its own (Linux `~/.local/share/mxklab/workspaces/<name>.json`, and the equivalents of W53), **separate from the waveform, annotation and corpus folders**: nothing of it is written into a corpus. It has **no version history and no revision**: each save replaces the file with the **last state of the application**: the name, the page layout (the column choice), and, for each card in order, its recording (the name relative to the corpus folder, with no content hash), its annotation level, its display state (cursor sample, samples per pixel, left edge, the active lane **by name**) and **its tracks** (Q5: the track choice belongs to the card, not to the recording). The file is written when the state settles (a short delay after the last change, and on quit), never per keystroke, and by writing a temporary file and renaming it, so a crash cannot leave half a workspace. A recording that is no longer in the folder when the workspace opens keeps its card, empty, with the name and *Open recording…*, and is not dropped. A new card's tracks come from the settings file (`ui.tracks`). (This replaces 09's split into a versioned structure and an unversioned view state, and with it the question of what a toggle of the Tracks menu would cost: it costs a write of the snapshot.)

**5.5 Edits, undo and saving with several cards (Q3).** **All editing actions are local to one card, the active one; there is no global editing state.** The mode (View or Edit), the active lane, the selection, the undo and redo stacks and Save (Ctrl+S) belong to a card, and the keyboard acts on the active card only. The toolbar of §9 is the active card's. Two things are not editing state and stay application-wide: the **close guard**, which must count unsaved edits in *every* card (a card not in view still holds work), and the **clipboard** (W82), which is the application's.

Two cards on the same recording are the one case where "local to a card" can disagree with itself, and the rule is: **an annotation has one editing card at a time.** A second card on the same annotation shows it (with the first card's unsaved edits, read from the same document) but cannot enter Edit mode until the first leaves it, and says why. Two cards may edit two *different* annotations of one recording. *(Confirmed, §6.)* There is no *Save all*; the close guard instead lists the cards with unsaved edits and offers *Save* for each, *Close without saving* and *Cancel*, and does not close until each is saved or discarded. Autosave, if on, saves each dirty card's annotation, and skips (as today) one that would raise a question.

**5.6 Time linking** is **not part of this design** (Q8): it comes later, and only if users ask for it.

**5.7 Requests.** Each card's requests are sized by its own width (W27), abort and coalesce on their own (W15), and **only cards that are on screen fetch**. Hidden tracks (§4.1) do not fetch. The existing 503 shedding in `xkl-ws` is the backstop.

## 6. The decisions (answered 2026-11-28)

| | Question | Answer | Effect on this document |
|---|---|---|---|
| **Q1** | Where does a workspace live? | In the desktop user-data folder, subfolder `workspaces/`, separate from any waveform, annotation or corpus folder. **Not versioned**: a workspace is a snapshot of the last editing state of the application, the list of cards with their display state and the page layout | §5.4 rewritten; 09's versioned structure and `xkl.workspace/1` revisions are not used on the desktop; no content hash in the recording reference |
| **Q2** | Two cards on one recording? | **Yes**: two views of the same recording with the cursor centred at different instants | §5.3; the editing rule it needs is in §5.5 |
| **Q3** | Undo and save | **All editing actions are local to one active card; no global editing state** | §5.5 rewritten: no *Save all*, no workspace-wide undo; the close guard stays global (see below) |
| **Q4** | Annotation lanes | **All or none** | §4.2 rewritten: no per-lane tick, no per-lane *Hide* |
| **Q5** | Track choice remembered where? | **In the workspace card** | §4, §5.4 |
| **Q6** | How to add a recording | **In the card menu**, a list of the corpus folder **with a filter** | §5.1; a tree or search stays later with the finder |
| **Q7** | Routes | **None** in this design | §8 |
| **Q8** | Time linking | **Later, only if users request it** | §5.6; step WS4 is removed from §7 |
| **Q9** | Several windows | **One window**, to be compatible with the cloud version; several windows dropped | §5.3, §8 |

**Specification.** A card **must include the waveform** and, optionally, one or more of the other tracks: spectrogram, pitch (F0), energy, spectral slice, the detail waveform (§4).

**Confirmed (2026-11-28), recorded here because they decide the editing rules:**

1. **Text tiers are edited in one card at a time**: an annotation has one editing card (§5.5); the others show it and cannot edit it until it leaves Edit mode.
2. **The close guard stays global**: it counts every card and asks per card.
3. **Autosave** (W65) stays a setting of the application and acts on every dirty card.

Still a default, not asked: **a snapshot of a recording that has gone keeps its card, empty** (§5.4), rather than dropping it.

## 7. Order of work, one branch and one PR each

(The steps are WT, WR, WS and WB so that they are not taken for decision numbers W1 to W95.)

The refactor is the risk: the window checks (`desktop/check.sh`) and the unit tests are the net, and **no step may change what a check sees** until the step that is meant to.

| | Step | Proof |
|---|---|---|
| **WT1** | **Tracks menu on today's page** (done, W96) (Part A, §4): the menu with the waveform always on, the presets, *Annotations* all or none, hidden tracks do not fetch, the layout closes the gap, `ui.tracks` in the settings file. **No refactor needed**, and it delivers your third wish alone | unit tests of the track logic; a window check that hides a track and sees no request for it; every existing check unchanged |
| **WB1** | (done, W97) **The toolbar, redesigned** (§9; its own design document, `16-toolbar-design.md`, to be answered first): a presentational component taking everything through `$props()` (W17), two rows (command bar, status strip), mode switch, grouped icon tools, the nesting issues popover, the narrow layout and the dark theme. Changes what the checks see **on purpose**, so the checks that name toolbar buttons are updated in this step and in no other | unit tests of the component's states (View, Edit, saving, retry, disabled with reason); the window checks updated, then passing; the three themes |
| WR1 | (done, W102) **Pure state out of the page**: the timeline, requests, annotation sets and edits move into a plain module (a *view controller*, outside `components/`, W17) with the page using it once. No visible change | every check unchanged |
| WR2 | (done, W103) **`ViewCard` component** composing the lanes and **the toolbar of WB1** (done, W97: the card draws it, with the rest of the annotation pane) through a controller; the page is a host with one card | every check unchanged |
| WS1 | (done, W104) **Several cards** in the grid in memory (add, close, active card, columns, the keyboard and the toolbar following the active card, the edit and save rules of §5.5, including one editing card per annotation) | new checks: two cards on one recording with different cursors; Ctrl+S saves the active one only; the close guard counts both |
| WS2 | (WS2a done, W116: the snapshot is kept and put back; WS2b, the menu and *Open recording…*, is open) **The workspace snapshot** (Q1, §5.4): written when the state settles and on quit, read at start; the first-start workspace; the header's workspace menu (New, Open, Rename, Duplicate, Delete); *Open recording…* with its filter replaces the drop-down; cursor, zoom, window, active lane and tracks restored | a check that closes and reopens the app and finds the cards, their cursors and their tracks where they were; a missing recording keeps its card |

WT1 and WB1 are independent of the refactor and can go first, in either order; WB1 before WR2 means the toolbar is already a component that the card can take whole. WR1 and WR2 are the heavy ones; each is a pure move. The former WS3 (view state) is folded into WS2, because a snapshot has no separate view state; the former WS4 (time linking) is gone (Q8).

## 8. What I would not do yet

Routes and deep links (Q7), several windows (Q9), time linking (Q8), microphone and upload, the cloud gateway objects and sync (05, 09's storage), workspace versions and history (Q1), a card kind that is not a waveform view, per-lane hiding (Q4), a tree or a search to find recordings (Q6), drag-to-rearrange and resize handles (09 decided there are none: the stored layout is the order and the column count).

## 9. The toolbar (Edit/View): in scope now, as step WB1

**Decision: in scope, before the cards, as its own step.** Its design is **`16-toolbar-design.md`** (with its mockups in `16-toolbar/`), a document of its own to be answered before WB1 starts. Why now and not later: after WS1 the toolbar belongs to the *active card* (§5.5), so it has to be a component fed by props before a card can own one; doing it first means WR2 moves a finished component rather than about seventy lines of markup inside a 3,700-line page. WB1 changes the toolbar's markup and layout and **nothing it does**: the keys, the dispatcher and the `?` list stay as they are.
