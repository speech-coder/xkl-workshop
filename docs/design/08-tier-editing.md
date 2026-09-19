# Design 08 — Editing text tiers in the client

*The user-facing side of 07. Everything here runs in the browser (or the desktop webview); saving goes through the storage gateway (04).*

## What you asked for

An **edit mode** for the tier track (the current behaviour is **view mode**): add, delete and modify annotations; edit label, landmark time, start time and end time; add by clicking in the waveform or the tier lane; two coloured guide lines for the start and end of the selected annotation; select, move left or right, delete. Landmark (point) tiers, interval tiers and transcription text.

## Answers incorporated

- **Boundaries that coincide on different tiers move together** (Q34), with a modifier to detach for one edit. A move that would collapse an interval to zero length is refused.
- **Explicit save only**, with undo and redo within a session (Q37). Because there is no autosave, a local **draft buffer** in the browser keeps unsaved edits across a crash or reload and offers to restore them (Q65). A draft is not a save and is never synced.
- **Choose symbols from the alphabet**, in IPA or X-SAMPA as the corpus declares, never mixed (Q39).
- **Containment is exact** (Q35).
- Edits are **attributed on the server** per revision (04), not by a client-set name.

## The edit model

Operations are commands with exact inverses, so undo and redo are the same machinery as editing:

| Operation | Interval tier | Point tier |
|---|---|---|
| Add | Insert a boundary inside an interval: it splits in two, and the new part asks for a label | Insert a mark at the cursor |
| Delete | Remove a boundary: the neighbours merge, and their labels are reconciled by a prompt | Remove the mark |
| Move boundary | Drag or nudge one boundary; neighbours stretch or shrink; coincident boundaries on other tiers move with it | Move the mark |
| Relabel | Edit text; symbols can be picked from the alphabet | Same |
| Shift interval | Move both boundaries together; neighbours absorb the change; refused if one would collapse | n/a |

Praat-style interval tiers tile the timeline: there is no "gap", so every delete is a merge. Times are integer samples and snap to the sample grid (W7). A point lying exactly on a moved boundary **does not** move with it unless it is selected together with the boundary, and a point exactly on a boundary belongs to the interval that starts there (decided, Q63).

## Guide lines and gestures

The existing single cursor stays the **analysis cursor** (it drives the spectrum). In edit mode a selected interval shows two additional lines in two theme colours for start and end, draggable and nudgeable by one sample or one frame from the keyboard; a selected point shows one. Colours are theme tokens, covered by the same theme tests as everything else (W28). These lines belong to the panel's single gesture handler (W23): wheel and click are still bound once per panel.

## Keyboard and modes

The Motif single-letter keys remain in view mode. While a text field or palette has focus, shortcuts are suspended, as they already are (W32). Edit mode adds a short listed set (select previous or next, nudge, add, delete, undo, redo, save), under the existing guard that fails if the help list and the dispatcher disagree. The edit target is the same "active tier" that `<` and `>` stepping already uses (W33), so stepping and editing agree.

## Entering symbols

A palette built from the corpus alphabet, filterable by typing or by symbol name, showing IPA or X-SAMPA as declared. X-SAMPA has multi-character symbols (for example a base letter plus a modifier), so entry by picking, or by the same longest-match rule the palette uses, avoids ambiguous tokenising. A font with full IPA coverage is added to the type stack (Q39 follow-up).

## Feedback from rules

Rules from 07 run continuously over the changed region: warnings and violations are shown on the item, in the tier lane gutter and in a problems list. At `enforce` severity a violating edit is refused with the reason. A "validate recording" action reports everything at once. Suggestions to extend the alphabet or promote a rule appear unobtrusively.

## Save

Save writes the document through the gateway with the revision it was based on. A conflict (another device saved first) is shown with both versions available; the user chooses. The response carries the server's canonical form and new revision, which replaces the client's copy. Saving also sends the optional search projection (06).

## Interaction with the rest of the page

Edit state belongs to the panel controller (09), not to a global, so two panels can show two annotations; one is active and receives keys. Stepping, the spectrum caption and the tier stack behave as in W33.

## Testing

Component tests with the existing lane harness; operation and inverse property tests live in the package (07); Playwright: add a boundary by clicking, label it from the palette, nudge with the keys, undo, save, reload, and confirm the document and the exported TextGrid open correctly in a Praat-compatible parser.

## Suggested slicing

1. Model package with import, no UI. 2. Edit mode: select, relabel, move, undo and redo. 3. Add and delete, with the two guide lines. 4. Alphabets and the palette. 5. Rules in warn mode, then enforce. 6. Schema learning.

## Open points

All decided (Q63, Q64, Q65). Comparison of annotations, a mode beside view and edit, is designed in 12.
