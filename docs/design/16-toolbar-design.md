# 16. The Edit/View toolbar: a command bar and a status strip

*Status: **answered (2026-11-28), built as WB1 (W97); §14 says where the build differs from the text above** (§12 records the answers; the same way as 13, 14 and 15). It is step **WB1** of design 15 (§7, §9), which put it in scope before the cards. Nothing here is built. The mockups in `docs/design/16-toolbar/` were made from the real page (its fonts, the sand theme, the tokens `--edited`, `--danger`, `--surface`, `--border`) and touched no repository code; `mock.html` is their source. This document replaces an earlier version of this file that was only a description of those mockups; §11 says what in it was wrong or invented.*

## 1. What the toolbar is today

One flex row in `ui/src/routes/+page.svelte` (the `.toolbar` element, about lines 2939 to 3009, its CSS from about 3578), shown whenever the page has an annotation with lanes, **in View and in Edit mode alike**, followed by two bars that open under it (`CheckBar` for nesting, `SearchBar` for find). In order:

| Part | What it is | Notes |
|---|---|---|
| Mode | one button, label **"Viewing"** or **"Editing"**, `aria-pressed` | the label is the state it is in, not the action it does |
| History | Undo, Redo | Ctrl+Z, Ctrl+Shift+Z |
| Make | Insert, Merge | `tool.insert`, `tool.merge`: each has `enabled` and a `title` that says why not |
| Clipboard and remove | Cut, Copy, Paste, Delete | same `tool.*` shape; Copy needs no save, the rest are disabled while saving |
| Review | Find (Ctrl+F), Nesting | Nesting appears only when the schema has nested lanes (`nestingPairs > 0`), shows `: n` when there are disagreements, and opens `CheckBar` (F8 / Shift+F8 step) |
| Status | one wrapping sentence | `Editing <lane>` · `n unsaved edits` or `No changes` · `autosave on` · `settings file not used` · `n containment rules could not be read` · `n outside their parent lane` (a dotted-underline tooltip of up to 8 items) · the last message (`saveNote`) |
| Save | a button, right-aligned | Ctrl+S; disabled unless there is something to save |

Every enabled/disabled state and every reason already exists as page state (`tool.*`, `dirty`, `saving`, `saveNote`, `outside`, `nestingIssues`, `autosave`). **This design changes none of that state**; it changes how it is laid out and drawn.

## 2. What is wrong with it

Seen in the "before" frame (`16-toolbar/before.png`) and the code:

1. **Nine same-weight text buttons**, so nothing says which is the main action, and a disabled one differs from an enabled one only by a lighter text colour (`--faint`).
2. **The mode button reads as a status.** "Editing" is what you are, not what a click does, and the edit colour on the button is the only cue that it is a switch.
3. **View mode shows the edit tools too**, all dimmed or inert, which is noise when nothing can be edited.
4. **Save is far from the thing that explains it** (the unsaved count), with the status sentence between them, and nothing marks it as the main action.
5. **The status is one run-on sentence.** A message such as `Pasted "ɛ#": the label and its length (30 ms), the rest left unlabeled.` wraps under the other statuses and pushes the Save button down a line.
6. **The containment warning is a dotted underline with a tooltip** capped at 8 items: invisible to a keyboard or touch user, and you cannot go to an item from it.
7. **There is nowhere for this to go when there are several cards** (design 15): a toolbar written as ~70 lines of markup inside a 3,700-line page cannot be given to a card.

## 3. The design in one paragraph

Two rows, each with one job. **Row 1, the command bar, is what you can do**: the mode switch, then the tools grouped by what they do, then Find and Nesting, then Save. **Row 2, the status strip, is what is true**: which lane, whether there are unsaved edits, when autosave will run, what the last action was (with Undo), and the containment check. Edit mode is shown by an outline round the whole command bar in the edit colour, the same colour as the outline on the lane being edited, so the bar and the lane are visibly one thing. Row 1 holds only controls; row 2 holds only text and the two chips that open something.

![Edit mode](16-toolbar/edit.png)

## 4. Row 1: the command bar

Left to right:

1. **Mode switch: `View | Edit`**, a two-segment control (`role="radiogroup"` of two radios, or `aria-pressed` buttons; §8), the current segment raised. It replaces the "Viewing/Editing" button. Its behaviour is the existing `setEditMode`, including the existing refusals (`saving`, `setReadOnly`); a refused Edit segment is disabled with its reason as the tooltip and as `aria-describedby`.
2. **Tools, in four groups** separated by a thin divider, only in Edit mode:
   - **History**: Undo, Redo (icons).
   - **Create**: **Insert** (icon and the word: it is the one tool a newcomer does not guess) and Merge (icon).
   - **Clipboard**: Cut, Copy, Paste (icons).
   - **Remove**: Delete (icon, in the danger colour when enabled, as today).

   Each icon button has an **accessible name** (`aria-label`), and a tooltip made of its name, its key, and **when disabled the reason** (the string `tool.*.title` already carries). A disabled button is also drawn differently from an enabled one by more than a lighter colour: its icon is drawn at reduced weight *and* the button loses its hover and pressed states and is `aria-disabled` while still focusable, so its reason can be read by a keyboard user (a native `disabled` button cannot take focus or show a tooltip; the code's existing `<span class="tool" title=…>` wrapper is the same workaround and is kept in spirit).
3. **Find** (icon) and **Nesting** (icon, the word, and the count as a badge). Find is the existing toggle for `SearchBar`; Nesting is the existing toggle for `CheckBar`, shown only when `nestingPairs > 0`, with the badge shown only when `nestingIssues.length > 0`. Both stay available **in View mode** (they read, they do not change anything).
4. **Save**, the only filled button, right-aligned. It reads **"Save Ctrl S"**, and it changes with the state of the save (§6).

**View mode.** The tools of item 2 and Save are not shown; a one-line hint takes their place: *"Click Edit to change labels and boundaries."* (this was "Read-only. Switch to Edit to ..." until 2026-12; see §15) Find and Nesting stay. (If the annotation cannot be edited, `setReadOnly`, the hint is that reason instead.) Save is hidden because nothing in View mode can be unsaved. This holds only if leaving Edit mode with unsaved edits is not allowed to lose them, which is the existing behaviour (the edits stay on the page and the status strip still counts them); in that case the strip shows the count and **Save stays visible** (see the rule in §6).

![View mode](16-toolbar/view.png)

## 5. Row 2: the status strip

Three regions, each of which may be empty:

- **Left, the state of the work**: the **lane chip** (`✎ Lane IPA`, in the edit colour, replacing the text "Editing ipa"; it is only in Edit mode and is the lane the tools act on), then **`● n unsaved edits`** (or `● All changes saved`, green dot, or `● Saving n edits…`, or `● Not saved`, §6), then **`Autosaves in 5 s`** or `Autosave on` when autosave is enabled.
- **Middle, the last action**: a short message with an **Undo** link, for example `✓ Pasted "ɛ#" · 30 ms  Undo`. This is `saveNote.text` shortened; **the full sentence is the tooltip and the `aria-live` text** (the strip is `role="status"` as the existing one is), so a screen reader hears all of it and the strip stays one line. The Undo link is the same action as Undo in row 1 and is shown only for messages that are the result of an edit. A message that is a failure uses the danger colour and the `⚠` icon and stays until dismissed or replaced; others fade to nothing after a few seconds (an existing page rule is reused if there is one; otherwise this is a new constant, §11).
- **Right, the checks**: the **containment chip** (`⚠ 7 outside parent lane ▾`), shown only when `outside.length > 0`. It is a button that opens a **popover** (below). The two other notices the old status sentence carried, `settings file not used` and `n containment rules could not be read`, become chips of the same kind (warning style, a tooltip with the reason) in this region, and are shown only when present; they are about the setup, not about the edit, and have never been actionable.

![The popover](16-toolbar/popover.png)

**The containment popover** replaces the tooltip capped at 8. It lists the items outside their parent lane, as the page already computes them (`outside`: lane, label, time, reason), shows the first eight with *"and n more"*, and **choosing a row moves the cursor to that item** (it selects the item in its lane, as choosing a find result does). It is a popover under the chip, closed by Escape or a click outside, and it is reachable and operable by keyboard. It does **not** have a key of its own and **does not use F8**, which is Nesting's (§11, item 1).

**Two different checks, not one.** The mockup left open whether "7 outside parent lane" and "Nesting 2" are one check. Reading the code, **they are two**: `outside` is `checkContain` on the schema's `contain` rules (an item outside the interval that must contain it), shown in the status; `nestingIssues` is `disagreements` over the schema's `nests`, `siblings` and `bases` (a boundary of a parent lane with none of its child lane near it), with its own bar and its own keys. Their counts differ for that reason. They are kept as two, each in its own place: Nesting in row 1 because it is a toggle for a bar, containment in row 2 because it is a state with a list. Merging them into one "Checks" entry is possible and is a separate decision (§12, Q3).

## 6. The states of Save and of the strip

The `saving`, `dirty` and `saveNote?.failed` page state give exactly these cases:

| Page state | Save button | Status, left |
|---|---|---|
| clean (`!dirty`), autosave off | `✓ Saved`, outline only, disabled | `● No changes` |
| clean, autosave on | `✓ Saved`, outline only | `● All changes saved  Autosave on` |
| `dirty` | **`Save  Ctrl S`**, filled, enabled | `● n unsaved edits` and, if autosave is on, `Autosaves in s s` |
| `saving` | `Saving…` with a spinner, filled, dimmed, disabled | `● Saving n edits…` |
| `saveNote.failed` | **`Retry save`**, danger-filled | `● Not saved` then the reason, with a Retry link |

![The states](16-toolbar/states.png)

**Save is visible whenever `dirty` or `saving` or a save failed, in either mode.** In View mode with nothing unsaved it is hidden (§4). A dirty annotation never has its Save hidden.

The countdown "Autosaves in 5 s" is **new information**: today the strip says only "autosave on". It needs the time of the next autosave from the existing autosave timer; if the page does not expose it, WB1 shows `Autosave on` instead and does not add a timer for the sake of a label (§12, Q4).

## 7. Narrow windows, and the three themes

- **Narrow.** The strip and the bar are the width of their container (a container query, as design 15 uses for cards), not the window, because a card may be narrow in a wide window. Below about **500 px** the bar keeps the mode switch, Undo, Redo, Insert and Merge (icons only), Find, Nesting (icon and badge only), and Save (icon only); Cut, Copy, Paste and Delete fold into a **"⋯" menu**, each row with its icon, its name, its key and (when disabled) its reason. The containment chip shows only the icon and the count. Below about 340 px the lane chip is the only left item and the unsaved count moves into its tooltip; nothing is ever clipped without a menu to reach it.
- **Themes.** The three themes (W28) from the existing tokens; **no new colour is introduced**. The rust outline is `--edited`, the danger states `--danger`, the dark filled Save is the theme's strongest text colour on its surface; a test (as for W28) asserts that the Save button, the chips, the disabled and enabled icons and the outline meet the contrast the theme tests already require, in all three.

![Narrow](16-toolbar/narrow.png)
![Dark](16-toolbar/dark.png)

## 8. Keys, accessibility, and what must not change

- **No key changes.** The dispatcher, `keys.ts` and the `?` list (`KeyHelp`) are untouched, and the test that fails if the list and the dispatcher disagree must stay green. Each toolbar button's tooltip shows the key the dispatcher has for it, **read from the same table** (`keys.ts`), not retyped, so the two cannot drift.
- **Roles.** `role="toolbar"` with `aria-label="Editing annotations"` stays on row 1, with roving focus (arrow keys between its controls, Tab leaves it), which is what a toolbar is expected to do and what the existing one does not. The mode switch is a labelled group. Icon-only buttons have `aria-label`. The popover is a dialog-like popup (`aria-haspopup`, `aria-expanded` on its chip). The strip stays `role="status"`.
- **Not by colour alone.** Dirty, saved, failed and warning each carry an icon or a word as well as a colour; the disabled state differs by more than lightness (§4).
- **The edit outline** round the bar is decoration; the mode is stated by the switch.

## 9. As a component, and what it means for design 15

The toolbar becomes **`ui/src/lib/components/EditToolbar.svelte`** (and, if it is large, `ToolbarStatus.svelte` for row 2), taking everything through **`$props()`**: no import of `$app/*`, `$env/*` or `$lib/stores/*` (W17, an eslint error there). Its props are the state in §1 and the callbacks the page already has: `mode`, `readOnlyReason`, `tools` (the `tool.*` shape: `enabled`, `title`), `canUndo`, `canRedo`, `dirty`, `saving`, `editCount`, `saveNote`, `autosave`, `laneName`, `outside`, `unreadable`, `settingsError`, `nestingPairs`, `nestingIssues`, `findOpen`, `nestingOpen`, and `onMode`, `onUndo`, `onRedo`, `onInsert`, `onMerge`, `onCut`, `onCopy`, `onPaste`, `onDelete`, `onFind`, `onNesting`, `onSave`, `onGoTo`. **The component holds no editing state of its own**: it draws props and reports clicks, as the lanes do with the timeline (W6). (Open and closed popovers and the "⋯" menu are its own view state, which is not editing state.)

This is what lets design 15's step WR2 move the toolbar into a card whole, and what makes "the toolbar is the active card's" (design 15, §5.5) a matter of which card's props it is given. The page after WB1 passes it its props once.

## 10. The proof

- **Unit tests of the component** (vitest, as for `LaneMenu` and `SearchBar`): one for each row of §6; View mode shows the hint and no tools; Edit mode shows the groups; a disabled tool still shows its reason and is focusable; Nesting appears only with nested lanes and shows its badge only with disagreements; the containment chip opens the popover, shows eight and "and n more", and choosing a row calls `onGoTo` with that item; narrow width folds the clipboard group into the menu and the menu's rows call the same callbacks.
- **A test that each tool's tooltip key equals the dispatcher's** (the two-way `?` test's cousin), written, then run against a toolbar whose tooltip is deliberately wrong, and kept only after failing.
- **The window checks** (`desktop/check.sh`) that name toolbar buttons (they look for "Viewing", "Editing", "Undo", "Save" and similar) are **updated in this step and in no other**, then pass; the rest are unchanged. A check is added that Save is present with unsaved edits and absent in View mode with none.
- **The three themes** by the existing W28 tests, extended to the new elements.
- **A known-bad for each test** before it is kept, as the project does: a toolbar that hides Save while dirty; one that drops the reason from a disabled tool; one that opens the popover but does not move the cursor.

## 11. What in the first description was wrong or invented

That description (the previous content of this file) is kept in git history. Three things in it do not survive reading the code:

1. **"Step through them · F8" on the containment popover was wrong.** F8 and Shift+F8 already exist and step **Nesting** findings (`CheckBar`, the dispatcher, `keys.ts`). They are not the containment check's. The popover has no key; it is operated by choosing a row.
2. **The popover's item wording** (*"Starts before its parent interval ends"*, *"Boundary has no match in IPA"*, *"Extends past its parent interval"*, *"Boundary 12 ms from its parent's"*) was written for the mockup. The component shows the strings the page already makes for `outside` and for `describeIssue`; the mockup's wording does not ship.
3. **"Nesting 2" and "7 outside parent lane" are two checks**, not two views of one (§5), though the mockup could not tell.

Also **the mockup's numbers are invented** (2 unsaved edits, 7 outside, Nesting 2, "5 s", "Revision 8 exists on the server"); and its **"Lane IPA ▾" chip is drawn with a drop-down arrow**, which would make it a lane picker. Today the active lane is chosen by clicking the lane, not from the toolbar, and **WB1 does not add a picker**: the chip is a label, drawn without the arrow (§12, Q5).

## 12. Decisions (answered 2026-11-28: the recommended option in every case)

1. **Q1. Scope of WB1:** the restyle, the popover that goes to an item, the countdown if the page already has it, keyboard roving focus, and the "⋯" menu. **Not in WB1:** a lane picker in the chip, a merged "Checks" entry, new keys.
2. **Q2. Icons:** inline SVG components written for the project, in one file, each with a name; no icon library.
3. **Q3. Checks:** **two** (Nesting in row 1, the containment chip in row 2), as §5. F8 keeps stepping Nesting only.
4. **Q4. "Autosaves in 5 s":** only if the autosave timer's remaining time is already available on the page; otherwise `Autosave on` and no new timer.
5. **Q5. The lane chip** is a label only, drawn without an arrow; lanes are chosen on the page.
6. **Q6. Find** stays in the bar in View mode.

## 13. Steps

One branch and one PR, **WB1**, as design 15 lists it, in three commits so each can be reviewed and reverted alone:

1. **The component and its tests**, taking props, with the page not yet using it.
2. **The page uses it**, the old markup and the toolbar CSS removed, the window checks updated.
3. **The popover, the "⋯" menu and the narrow layout**, with their tests.

The branch is `wb1-toolbar`, from an up-to-date `main`, after design 15 is merged, and the PR carries the test output and, as images, the before and after frames of this document taken from the real page.

## 14. As built (WB1)

The component is `ui/src/lib/components/EditToolbar.svelte` (with `Icon.svelte` and `tiers/toolkeys.ts`), used by the page in place of the old markup. Everything in §3 to §9 is as described, with these differences, each found by building it:

1. **"No changes", not "All changes saved".** A clean annotation that was just opened has had nothing saved, so "All changes saved" would be a claim the page cannot make. The clean state says *No changes*, as it did; the Save button says *Saved* and is dimmed.
2. **No Undo link in the status strip** (§5, middle). Showing it only for messages that result from an edit needs the page to say which messages those are, which touches every place that sets a message; Undo is one click away in the bar. The message is shown whole, on one line, with the same text as its tooltip (not shortened).
3. **No countdown** (Q4): the autosave timer's remaining time is not available on the page, so the strip says *Autosave on*, and its tooltip says how long after the last change it saves.
4. **The two setup notices** (*settings file not used*, *n containment rules could not be read*) are chips on the right, beside the containment chip, outside the live status region.
5. **Narrow** (§7) is by the toolbar's own width (a container query), and has three steps: below about 520 px the clipboard tools and Delete fold into the "⋯" menu, Save is its icon alone, the mode switch drops its pencil, and the chips show their count; below about 340 px the autosave note and the last message are hidden; and the bar wraps rather than clip anything.
6. **The lane chip's tint** is 6%, not the mockup's: any more and the edit colour on it falls below 4.5:1 in the light theme. `controls.test.ts` holds ten colour pairs to a contrast in all three themes.
7. **A dimmed command** is `aria-disabled` with a dashed edge (added to `controls.css`), so it keeps the keyboard and its tooltip. The window checks that tested `.disabled` test `aria-disabled`.
8. **In View mode the tools are not shown** (as §4 said), so the one window check that expected them dimmed with a reason now expects them absent and the hint present.

The toolbar as built, from the real page (the mockups of §3 to §7 were drawn first; these are what shipped). View mode, then Edit mode with one edit unsaved in the sand and dark themes, then the narrow bar (460 px) with an unsaved edit and with its "⋯" menu open:

![View mode](16-toolbar/built-view-sand.png)
![Edit mode, sand](16-toolbar/built-edit-sand.png)
![Edit mode, dark](16-toolbar/built-edit-dark.png)
![Narrow, unsaved](16-toolbar/built-narrow-dirty.png)
![Narrow, menu open](16-toolbar/built-narrow-more.png)

## 15. Toolbar simplification (2026-12, three stacked PRs)

The bar right of Delete had nine controls (Merge, Label, Cut, Copy, Paste, New annotation, Find, Nesting, Save) once design 18's tool palette covered what Merge and Label were for. Three steps, each its own PR:

1. **One Actions menu**, first called Selection. Merge, Label, Cut, Copy and Paste are rows of one **Actions ▾** menu at every width, each with its key (`Ctrl+J`, `F2`, `Ctrl+X`, `Ctrl+C`, `Ctrl+V`) and, when dimmed, its reason. It replaces the Create and Clipboard groups and the narrow-only "⋯" menu. Nothing about a command, its key or its reason changes; Delete's own prompt still offers the merges, and Ctrl+J and F2 still work without the menu.
2. **One Checks button**. The Nesting button and the status strip's chips (`n outside their parent lane`, `settings file not used`, `n containment rules could not be read`) are replaced by one **Checks** button before Save, with one badge counting everything it has to say (items outside their parent lane + nesting disagreements + setup notices). It opens one panel with a section for each, kept apart because the fix differs: *Outside their parent lane* lists the items (first eight, "and n more"; choosing one goes to it), *Nesting* has one row that opens the stepper (`CheckBar`, F8 and Shift+F8 unchanged, the stepper's own bar is kept), *Setup* lists the two setup notices. The button is there when there is something to say or the schema has nested lanes, so the stepper stays reachable. It answers §12 Q3 as "one entry, sections inside"; the two computations (`outside`, `nestingIssues`) are unchanged. The button carries the three counts as `data-outside`, `data-nesting` and `data-setup` for the window checks.
3. **New annotation moves to the card header**, after the Tracks menu: it acts on the recording, not on a lane. The toolbar loses its `newAnnotation` and `onNew` props; the button's on/dimmed state and reason are `newAnnotationButton` in `tiers/bare.ts` (dimmed with the reason while a save is under way or while the form is open). A recording with no annotation still shows the bar, whose hint and disabled Edit tooltip say to make one with New annotation, now in the header above it.

**Why "Actions", not "Selection" (2026-12).** The tools (Select, Insert, Delete) are modes: one is active and it decides what a click does. Merge, Label, Cut, Copy and Paste are commands on the selection, and work in any tool (design 18). The menu sat beside the tools under the name "Selection", which read as a second Select. It is named for what it holds, stays after the divider that separates commands from tools, and does not depend on which tool is active. It is a plain menu button (a split button is for a default action with variants; Select has none), and not a bare "..." (Cut, Copy and Paste are frequent).

**Text of the bar (2026-12).** Tooltips, the reasons a command is dimmed, the View-mode hint, the Checks panel and the save and autosave text are short, in the active voice, and say what the user can do: *"Click Edit to change labels and boundaries."*, *"Select an item to copy it (Ctrl+C)."*, *"Saving your edits. Try again in a moment."* Rules: one short sentence (two at most), start with the verb the user performs, name the key in brackets, no design vocabulary ("run", "stepper" excepted where it is a control's name). `decisions.md` keeps the older wording as the record of what was decided then. The dialogs follow the same rules (New annotation, Annotate, Go to time, the lane dialogs and menu, the label popup, and the checks behind them: names, times, the annotate span). The view controller's status and key messages (`saveNote`, `keyMessage`, the dialogs' errors) follow them too: the long, passive ones are rewritten; the short ones are left. The key help (`timeline/keys.ts`), the Properties dialog, the find and replace bar, the Checks stepper, the Tracks menu, the lane header and the app bar tooltips follow them too. The hover tips on the signal show data (time, value) and have no sentences to shorten.

**Keys in the popups (2026-12).** In the Actions menu and the Checks panel, Up and Down move between the rows (round the ends), Home and End go to the first and last, Escape closes. Tab still works.
