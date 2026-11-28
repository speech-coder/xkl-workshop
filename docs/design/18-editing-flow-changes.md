# Editing Flow Design Changes Using a State Machine Approach

Based on some early feedback from a demo, we need to make some changes to the editing flow to improve user experience. The current editing flow is confusing, and we need to make it more intuitive, and apply a common mental model to the editing process.

The main idea is to manage the editing process via editing states, with the appropriate allowed actions and state transitions. The editing tool for a lane can only be in one state at the time, without confusion about what is the current editing state. The editing state is determined by the selected tool, and the user can switch between tools to change the editing state.

For the user experience, the Edit toolbar shall have tool buttons that are enabled or disabled based on the current editing state.

For example, the user chooses and editing lane and the "Insert" tool. While the "Insert" tool is active, they can click to insert one or more boundaries or landmarks in the active lane. 


The user can switch from "Insert" to "Delete" tool. When the "Delete" tool is active, they can click on a boundary or landmark to delete it, and the app prompts them to either delete the interval, or merge it with the left or right interval. 

The user can also switch to the "Edit" tool, which allows them to modify the properties of a selected boundary or landmark, including changing its name, type, or other attributes, or moving a boundary or landmark to a different position within the lane.

There should be a "Select" tool that allows the user to select a sequence of one or more boundaries or landmarks, and then perform actions on them, such as playing them back, exporting to a file, or applying batch edits such as moving the boundaries left or right by x amount, or merging them into a single boundary or landmark.

I think a natural ordering of the editing tools would be: Insert, Delete, Select, Edit, Undo, Redo, and Save. This way, users can first add new elements, then remove any unwanted ones, and finally make adjustments to existing elements.

The general idea is: first, select a tool, then perform the action associated with that tool one time or several times, and finally save the changes.

Choosing a tool makes it clear what is the action that should be performed when the user clicks on the waveform or a lane. 

### Mouse Click Actions

In the "Insert", "Select", or "Edit" mode, double-clicking on a boundary or landmark will open the editing dialog for that item. In the "Delete" mode, double-clicking on a boundary or landmark will bring up the delete confirmation dialog.

We need also to decide what is happens when the user clicks and drags on the waveform or lane. A natural fit may be to use it with the "Select" tool. Another option is to use it with the "Insert" tool, allowing the user to insert the boundaries for a label at the start and end of the drag.

---

# Evaluation, options and execution plan

*Status: **answered (2026-12-05): the recommended option in every case except Q6 and Q9, which differ (the text below is updated to match).** Everything above this line is the author's note, unchanged. Everything below is an assessment against what the page does today (designs 08, 16, 17; W60, W73, W74, W79, W81, W95, W97, W117) and a plan. Built in T1 to T7 and recorded as W118 (see the amendments at the end, which are what was built).*

## E1. Verdict

**Go, with six changes to the proposal, and build it in stages that each leave the app working.** Tool-based editing fits this app: edits are already discrete commands with inverses (`tiers/edits.ts`), only one lane is edited at a time (W60), and the toolbar already tells a person why a tool cannot act (W97). A tool palette also fixes real gaps today: Insert works only at the *cursor* (so "click here to cut" is two steps), a boundary's drag handle shows only after you select it, and Delete and Merge are separate verbs with different reach (Merge goes right only).

What is **not** settled by the note, and would hurt if built as written:

1. **"Edit" is already a word.** The View | Edit mode switch (design 16) is called Edit. A tool also called Edit means "Edit mode, Edit tool". Rename the tool (recommend **Adjust**: it moves things and changes their attributes).
2. **Tools are not disabled by other tools.** The note says buttons are "enabled or disabled based on the current editing state". If that means Delete dims Insert, the person has to leave a tool to enter another. A tool is dimmed only for a reason that holds for every tool (View mode, no editable lane, a lane kind it does not suit). The *selected* tool is shown pressed (a radio group). The buttons that depend on the situation are the **actions** (E3).
3. **Click-to-insert collides with double-click.** The note has Insert insert on each click *and* double-click open the dialog. A double-click is two clicks first: the first inserts a boundary, the second hits the boundary just made. So double-click cannot mean anything in Insert. In Delete the click already asks, so a double-click that "brings up the confirmation" repeats the click. See E4.
4. **Clicking to insert on the waveform would take away the cursor.** Today a click on the waveform or spectrogram only moves the cursor, which drives the spectrum, the formant readings and the detail view. If every click in Insert also cuts, nobody can look at the spectrum without editing. Insert should act on clicks **in the edited annotation lane**; clicks on the waveform and spectrogram keep moving the cursor; the Insert key (and Enter, E5) cuts at the cursor, as now.
5. **The drag is already taken.** W117 (shipped, A1–A3) makes a drag on the waveform an annotation. The note's two options (Select or Insert) are not exclusive: see E4, where a drag on the waveform is Insert's (W117 as shipped), and a drag in the lane is Select's (a range) or Insert's (an interval), by tool.
6. **A boundary has two sides.** "Click a boundary to delete it, and choose to delete the interval or merge left or right" is ambiguous: which interval? Today's *Delete* (W73) removes the selected **interval** and lets the one before it grow; *Merge* (W81) joins the selected interval to the one after. The prompt must name both neighbours (`Delete "ka"`, `Merge "ka" with "a"`, `Merge "ta" with "ka"`).

## E2. Options considered

| | Option | For | Against |
|---|---|---|---|
| **A** | **The proposal**: four tools (Insert, Delete, Select, Adjust) plus commands | One mental model; each click means one thing; handles and hit targets can be tuned per tool; good for touch/pen; matches what ELAN and Audacity users know | Mode slips (a click that deletes because Delete is still on); fixing a boundary, the commonest job, costs a tool change; multi-selection and batch edits are new work; rewrites toolbar, tests and window checks |
| **B** | Stay modeless; make the existing verbs easier to find (handles always visible, a context menu on every item, click-in-lane inserts with Alt) | Smallest change; no mode slips | Does not answer the demo feedback that the flow is "confusing"; the number of invisible gestures keeps growing |
| **C** | **Two modes only**: Select (today's behaviour: click selects, drag a selected handle moves it, double-click labels) and Insert, with Delete staying a command on the selection | Fewest slips; Select is safe; least code | Does not give the "choose the verb, then act" model the note asks for; Select grows ever more hidden gestures |
| **D** | A, but **View is a tool** and the View \| Edit switch goes | One control, not two | Loses the read-only guard (W60, W61, the "view only" case of design 16 §4); a bigger rewrite |

**Recommendation: A, with the six changes of E1, shipped in the steps of E7.** Step T2 re-expresses *today's* behaviour as Select and Adjust, so the palette arrives with no behaviour change, and a **review gate** after step T4 (let the demo audience use it) decides whether to go on with the multi-selection or fall back to C. D is deferred, not rejected: once the tools are in, whether the mode switch still earns its place can be judged.

## E3. The model, stated exactly

State is **(mode, tool)** per card. The keyboard acts on the active card, so the tool belongs to the card, not to the page and not to a lane (only one lane is edited at a time, W60, so "per lane" adds nothing).

- **Mode**: View | Edit, as today. In View mode there are no tools; clicks select and move the cursor; Find and Nesting stay (design 16).
- **Tool** (Edit mode only; exactly one): **Select** (default on entering Edit mode), **Insert**, **Adjust**, **Delete**. Changing tool is not an edit: it is not undone and does not make anything unsaved.
- **Actions** are commands, not tools, and work in any tool when their precondition holds: Undo, Redo, Save; and on the selection: Label (F2), Cut, Copy, Paste, Merge, Play, and the batch ones of T6. They keep their keys and their reasons-when-dimmed (`tiers/toolbar.ts`). The note's order puts Undo, Redo and Save after the tools; draw them as separate groups with a divider, so that nobody reads them as tools.
- **Resets**: leaving Edit mode, or choosing another lane, returns to **Select**; so does Escape. **Delete stays on until another tool is chosen, like every other tool** (Q6); the nets against a mode slip are the confirmation, the status chip and cursor, and Undo (scenario 4 of E6). No tool is remembered between sessions.
- **Transitions** are free between any two tools; the table below is the only place a tool's meaning is written, as a pure function in `tiers/tools.ts` (tested without a window, the way `toolbar.ts` is).

## E4. What a gesture means in each tool

Targets: **item** (an interval or landmark in the edited lane), **boundary**, **empty lane space**, **waveform/spectrogram**. Other lanes are never edited by a tool (W60); a click there only moves the cursor.

| Gesture | Select | Insert | Adjust | Delete |
|---|---|---|---|---|
| Click item | selects it (and sets the region to it, so `p` plays it) | nothing on an item; on a **boundary inside the lane's room** nothing (it is already a cut) | selects it | asks (E1 item 6) |
| Click empty lane space (a gap in a landmark lane, or inside an interval) | moves the cursor | **cuts or adds a landmark there**; an interval is named at once, as `splitIntervalHere` does | moves the cursor | moves the cursor |
| Click waveform, spectrogram, energy, pitch | moves the cursor | **as a click in the edited lane** (A5 amended, see below) | moves the cursor | moves the cursor |
| Drag, in the lane | **range-selects** the items it crosses (a contiguous run, E5) | makes an interval of the dragged span, in this lane, with no dialog: the label popup opens on it | moves the boundary or landmark under the press (handles are shown for **all** boundaries of the lane, not only the selected one) | nothing |
| Drag, on the waveform | sets the region (as W117 does in View) | **W117 as shipped**: the Annotate dialog | sets the region | sets the region |
| Double-click item | edit label (same as F2) | nothing special (the clicks are Insert's) | opens the properties dialog (name, type, attributes, time) | nothing special |
| Double-click waveform | nothing | nothing (its first click has already cut or added) | nothing | nothing |
| Enter (keyboard "click at the cursor") | selects the item at the cursor | cuts at the cursor | opens the properties dialog of the item at the cursor | asks about the item at the cursor |
| Escape | clears the selection (the mode switch, not Escape, leaves Edit mode) | back to Select | back to Select | back to Select |

Two things this table settles that the note left open:

- **Double-click used to zoom to the interval** (`onZoom` in `TierLane`, `PointLane`). Select and Adjust take it for editing, as the note asks, so zoom needs a new home: a **context-menu entry** (the lanes already have `oncontextmenu`) and a key. Nothing is lost, but a gesture a reader may use daily changes; this is Q3 of E8.
- **The drag has one meaning per place and tool**, so the note's question "Select or Insert?" is answered: both, in different places. In View mode the waveform drag still only sets the region.

## E5. The new parts, and what they cost

- **A multi-selection ("a sequence of one or more").** Today `Selection` is one item. Recommend a **contiguous run in one lane** (an anchor and an extent), not an arbitrary set: it is what a sequence is, it is what drag, Shift+click and Shift+arrows produce, it maps onto one region for playback, and batch edits on a run have a clear meaning. Ctrl+click sets are later, if ever.
- **Batch actions on the run**, each **one undo step** (as W117 Q8):
  - *Play* — free: the run sets the region (`play-region`).
  - *Nudge by x ms* — `moveBoundaries` exists. Rules already there still bind: containment (W62), the strand rule (W79), a boundary may not pass its neighbour. A nudge that any boundary of the run could not make is **refused as a whole, with the reason**, never partly done.
  - *Merge into one* — intervals: the existing merge (W81) with its label question, extended to N. **Landmarks "merged into one" has no obvious meaning** (which time? which label?): recommend leaving it out until someone asks, and saying so in the dimmed tooltip.
  - *Export* — needs a decision of **what** (the audio of the span as WAV, the items as CSV or JSON, or both). Design 15 WS1 already has a CSV export of what the views show (W107); **decided (Q9): the first version is the existing export of all the view's items as CSV, unchanged; a selection-specific export and the span's audio come later.**
- **A Properties dialog** for Adjust's double-click: name, type, attributes, time. Label editing exists (F2, W57) and the Annotate dialog has Begin/End; "type" and "other attributes" depend on what design 07's schema lets an item carry. **Check before promising it**: if items have only a label and a time, the dialog is the Annotate dialog's fields without the lane.
- **Handles for every boundary in Adjust**, hit targets sized per theme and zoom (the rule: measure at the boundary, never derive).
- **A tool chip** in the status strip (`✎ Lane IPA · Insert`), and the pointer shape per tool, so the current tool is never in doubt, which is the note's first aim. A tool is also shown **not by colour alone**.

## E6. User-experience scenarios

| # | Scenario | Today | With the tools | Verdict |
|---|---|---|---|---|
| 1 | **Fix a misplaced boundary** (the commonest job) | click the interval, drag the handle that appears | Adjust, drag; or from Select: switch (Alt+A) then drag | One step more, but the handles are visible and the drag cannot select by mistake. Watch it in the review gate. |
| 2 | **Transcribe a recording into words** | place cursor, Insert, name; repeat | Insert, click in the lane at each word end; the name popup opens each time | Faster; the 2-step becomes 1 |
| 3 | **Look at the spectrum with Insert on** | n/a | clicks on the waveform move the cursor, only lane clicks cut | Must hold (E1 item 4); a test asserts a waveform click makes no edit in every tool |
| 4 | **Delete left on, then a stray click** | n/a | the click asks first; Delete stays on like the other tools; Escape; the danger-tinted chip and cursor; lane change resets; undo | Safe enough: the prompt and the undo are the nets (the tool itself stays, Q6). Danger tint on the chip and the cursor. |
| 5 | **Keyboard only** | keys do everything | every tool has a key; Enter applies the tool at the cursor; arrows move the cursor | Keeps the Motif habit (keys move the cursor, not the view) |
| 6 | **Screen reader** | toolbar is `role=toolbar` | tools are a `radiogroup` inside it; the current tool is announced in the `role=status` strip | Needs the live text to say the tool |
| 7 | **Touch or pen** | double-click is unreliable | tools make taps meaningful; drag-to-scroll conflicts | Better than today for taps; drag on touch is out of scope |
| 8 | **Several cards** | active card only (W104) | the tool is the active card's; a press on another card activates it and does nothing else | Same rule as W117 |
| 9 | **Landmark lane** | Insert adds a landmark; no Merge | Insert adds; Delete removes; Select run of landmarks; Merge dimmed with the reason | Consistent |
| 10 | **A reader, not an editor** | View mode | unchanged, no tools shown | The mode switch is kept (option D deferred) |
| 11 | **Someone who knows the old way** | click, handle, F2, Insert key | every key and the Edit-mode behaviour of Select are as before; only double-click-to-zoom moves | Low cost |

Not assessed because it needs the demo notes: **what exactly was confusing**. The note says the flow was; the tool model fixes confusion about *what a click will do*. If the confusion was about *finding* Insert or Merge, Option B would fix it for less. Q1.

## E7. Execution plan

One branch and PR per step, each with the independent review the project runs after every task, the tests in the PR, and a **known-bad mutation** for each new test. Decision number **W118**, written in T8. The steps follow merge order.

| Step | Branch | What | Behaviour change | Proof |
|---|---|---|---|---|
| **T0** | `docs/design-18-editing-flow` | This document, answered | none | review of the text |
| **T1** | `t1-tool-model` | `tiers/tools.ts`: `Tool`, the gesture table of E4 as data and as a pure function `gesture(tool, target, kind) → intent` (intents are serializable plain data that resolve to `Edits`, or a refusal with a reason, E7a), the reset rules, the enabled rules; `TOOL_KEYS` extended; no UI | none | table-driven tests of every cell of E4; a test that an intent exists for every (tool, target, gesture) so a cell cannot be forgotten; mutation: swap two cells |
| **T2** | `t2-tool-palette` | Tool radio group in `EditToolbar` (Select, Adjust first: they *are* today's behaviour); the tool chip and pointer shape; the Create and Remove groups become the palette and the actions group; the tool lives on the card; resets; the window checks that name Insert/Merge/Delete updated **in this step only** | none beyond the default; Select = today's Edit mode | component tests as in design 16 §10; W28 contrast for the new chip in three themes; `?` list and dispatcher test; window check |
| **T3** | `t3-insert-tool` | Insert: click and drag in the lane (E4), Enter at the cursor; the waveform click makes no edit | Insert acts on clicks in the lane | scenarios 2 and 3 as tests; the W117 drag unchanged |
| **T4** | `t4-delete-adjust` | Delete: click asks, names both neighbours, the three answers; Adjust: handles on every boundary, drag, properties dialog | Delete and Adjust as in the table | scenario 4; the existing remove/merge unit tests unchanged and green |
| | | **Review gate**: use it with the demo audience (and ask Q1 again). Go on, or stop and fold into Option C. | | |
| **T5** | `t5-range-select` | Select: the run, Shift+click, drag-select, Shift+arrows, the region, Play | selection becomes a run | `Selection` tests; scenario 9 |
| **T6** | `t6-batch-actions` | Nudge, Merge-N, Export (first version: the existing CSV of the view's items, W107, no new selection-specific export), each one undo step and refused whole | new actions | the rules of W62, W79 on a run; a nudge refused for one boundary changes none |
| **T7** | `t7-double-click-zoom` | Double-click moves to label/properties; zoom to the context menu and a key; help list and the guard test | zoom moves | `keys.test`, window check |
| **T8** | `t8-docs` | `decisions.md` W118, `CLAUDE.md` "what works today", `KeyHelp` | none | — |

Rough weight: T1 small, T2 medium (the most files touched: `EditToolbar`, `toolbar.ts`, `ViewCard`, the controller, `check.sh`), T3 and T4 medium, T5 to T7 each medium, T8 small. T5 and T6 are the only steps with new data-model work and are behind the gate.

**Risks.** (a) Mode slips: the nets in E3 and scenario 4 of E6. (b) T2 touches the toolbar WB1 just rebuilt: keep `EditToolbar` prop-only (W17). (c) `Selection` changing from one item to a run touches the clipboard, merge and label tools: do it in T5, not before, behind the gate. (d) Key clashes: bare letters are almost all taken by the Motif table (`b f t w e p d s l n u g` and more), so tool keys are `Alt` + a letter (Alt+S, Alt+I, Alt+A, Alt+D); a test holds them to the help list. (e) A Properties dialog that has nothing to hold: the check in E5.

## E7a. A further benefit: a surface for more tools, handles and agent-assisted editing

*Added at the author's request (2026-12-05).* A clear state, **(mode, tool)**, with **actions as named commands**, gives the app a small, explicit vocabulary for editing. That has three consequences beyond the user experience:

1. **More tools and commands are additions, not rewrites.** A new tool is one more row in the gesture table of E4 and one more entry in `tiers/tools.ts`; a new command is one more action with a precondition and a reason when it cannot act. Candidates that fit later: a *Split at landmarks* or *Snap to zero crossing* command, a *Label from list* tool, a *Boundary from F0 or energy event* tool. Nothing in the toolbar, the key help or the window checks needs a new pattern, because the toolbar draws the table and `keys.ts` holds the keys.
2. **Handles.** Because a tool says what a press on a target means, the page can show the right handle for the current tool (E5: handles on every boundary in Adjust, a rubber band in Select) and hit-test targets in one place, rather than each lane deciding on its own. A new tool brings its handles with it.
3. **A clean API for scripts and AI agents, later.** Today an edit is made by a gesture that is interpreted inside the controller. With the model of E3 and E4 an edit becomes an **intent**: *(tool or command, target, parameters)* such as `insert(lane, sample)`, `delete(lane, item, how)`, `nudge(lane, run, ms)`, `merge(lane, run, label)`, resolved to the same `Edits` the UI makes, so undo, redo, the unsaved count, autosave, the close guard, containment (W62), the strand rule (W79) and the schema rules apply unchanged. That is the shape an **MCP tool API** needs: a list of named tools with typed parameters, each of which either does one undoable step or **refuses with a reason** (the reasons already exist as strings: `insertProblem`, `splitProblem`, `labelProblem`, `canDeleteInterval`). A script or an agent could then read a recording's lanes and edit them (*find every "ka" in words and move its end boundary 5 ms right*; *label the unlabelled stretches as silence*) through the same rules a person is held to.

What this document does **not** do: it designs no API, no MCP server and no scripting language. It asks only that the work of **T1** keeps the door open, at no cost to the user:

- intents are **plain data** (serializable, no DOM events, no controller references), and the gesture table of E4 resolves a gesture *to an intent*; the controller applies intents, so a pointer and a script go through the same function;
- every intent returns **an applied step or a refusal with a reason**, never a half-done edit (as T6 already requires of a nudge);
- a batch of intents is **one undo step** when the caller asks (as W117 Q8);
- no intent bypasses `Edits`: a script is never able to write what the UI would refuse.

Open for a later design, not decided here: **who may call it** (sign-in and consent: an agent acting for a person is the person's own authority, and the desktop's cloud sign-in is not done), **where it runs** (the page holds the edits in memory and saves a revision with a base check, W87, so an agent in another process would need either the page or a server-side edit path, and the two must not both write), and **what the agent may see** (the corpus has consent and privacy rules, design 11).

## E8. Questions

Each has a recommendation; answer "as recommended" or say what differs.

1. **Q1. What did the demo audience find confusing?** If it was *finding* the tools or knowing what a click does, go with A. If it was the number of steps, Option C or B is cheaper. *Recommended: A, staged, with the gate.*

A1: as recommended 

2. **Q2. Name of the fourth tool.** *Recommended: **Adjust**,* because Edit is the mode's name. (Alternatives: Modify, Move.)

A2: as recommended


3. **Q3. Double-click used to zoom to an interval.** It becomes label/properties editing, and zoom moves to the context menu and a key. *Recommended: yes.* Alternative: keep double-click as zoom in View mode only.

A3: as recommended

4. **Q4. Order of the tools.** The note's order is Insert, Delete, Select, Edit. *Recommended: **Select, Insert, Adjust, Delete*** (Adjust was later folded into Select, see the amendment at the end): the safe default first, the destructive one last and apart. Undo, Redo and Save follow in their own groups.

A4: as recommended


5. **Q5. Insert on the waveform.** *Recommended: no*: the waveform keeps moving the cursor, and the lane takes the click. (Alternative: also cut on a waveform click when Insert is on, and use Shift+click to only move the cursor.)

A5: as recommended


6. **Q6. Delete's life.** *Recommended: it returns to Select after one completed delete, unless Shift was held.* (Alternative: stays until changed, which is what "one or more times" in the note says.)

A6: stays until changed, like all the other tools. It is mitigated by the Undo/Redo. 

7. **Q7. The multi-selection is a contiguous run in one lane.** *Recommended: yes.*

A7: as recommended

8. **Q8. Landmarks "merged into a single landmark".** *Recommended: leave out until needed.*

A8: as recommended

9. **Q9. Export of a selection:** *Recommended: the items as CSV first, the audio of the span later.*

A9: as recommended, with the current export of all the view's items as CSV (W107) as a first version, and the audio export later.

10. **Q10. The View | Edit switch stays** (Option D deferred). *Recommended: yes.*

A10: as recommended


11. **Q11. Tool keys:** `Alt`+letter (E7 risk d). *Recommended: yes.*

A11: as recommended

### Amendment (2026-12-06): Insert acts on the signal (A5 changed)

Found in use, on a TIMIT sentence, in an interval lane (Words): a boundary is placed where the change is seen, in the
waveform, the spectrogram, the energy or the pitch, so a click there did nothing while a double-click opened a landmark
dialog that said "no landmark lane". The owner's decision: **with Insert on, a click on any of those works on the lane being
edited, as a click in that lane does** (an interval lane cuts and asks the name; a landmark lane adds a landmark). The
double-click on the waveform means nothing more in Insert, since its first click has acted. Other tools are unchanged: a click
on the signal only moves the cursor (Select, Adjust, Delete), and so does one on a lane that is not being edited. To look at
the spectrum at a point with Insert on, move the cursor with the keys, or choose Select (Alt+S). The drag on the waveform is
still W117's.

### Amendment (2026-12-06): one tool, Select, where there were Select and Adjust (Q4 changed)

The owner, after using both: two tools that both select, and differ only in whether a drag moves things, is a distinction nobody
should have to make. **Select now has what Adjust had.** The palette is Select, Insert, Delete; Alt+A is gone.

- A click selects. A drag that starts on a boundary or a landmark of the lane being edited moves it (every landmark has a handle,
  not only the selected one). A drag over an interval or empty lane space is the range of T5, when it is built.
- A double-click on a label or a landmark of the lane being edited, or Enter on the selected one, opens **Properties**: the label
  and the time or the begin and the end. It replaces the double-click that zoomed to an interval in that lane; in other lanes the
  double-click still zooms. Enter with nothing selected does nothing.
- Undo reverses a move; a drag is one step. Escape from Insert or Delete goes back to Select, which is now the one tool that edits
  things in place.

The next step, asked for in the same message, is in Properties: snapping the begin or the end to the boundary of the label that
contains it in another lane (the parent lane of the schema's containment rules).

### Amendment (2026-12-06): both edges in Properties, relative times, and an edge at the edge of the lane

Found in use: on a phone that runs to the end of the recording, the End could not be typed (it is not a boundary, so it had no
room). And a duration is easier to say than a place.

- **Both edges are always there.** An edge at the edge of the lane (the start of the lane, the end of the recording) cannot move, but
  it can be *cut*: typing an End inside the last interval cuts it there, the interval keeps its label and its begin, and what is left
  over is a new interval with no label. Typing a Begin inside the first interval does the same at the start, and the label goes to the
  piece after the cut. In a lane that is all one stretch (a new lane, or one silence) both edges can be typed: it makes the interval
  with the two cuts. All of it is one step to undo.
- **A signed number is an interval from the other edge.** In End, `+10` is 10 ms after the begin; in Begin, `-10` is 10 ms before the
  end; the unit may be written (`+10.00 ms`). A plain number is a place, as before. The dialog shows the time it resolves to. Only one
  edge can be relative at a time, and a time that lands outside what the edge may be is refused by the same rules as any other.

## Amendment (2026-12-06): Insert, a drag in the lane makes an interval (T3b), and Properties can snap to the parent

- **Insert, drag across the lane being edited** makes an interval of the span: it is cut at both ends (an end already on a boundary needs
  no cut), as one step to undo, and its label is typed at once; Escape gives up both cuts. It is made inside one stretch of the lane that
  has no label: a span that crosses a boundary or lies on a labelled stretch is refused with the reason, and nothing changes. The drag
  starts on an interval or on empty space, not on a boundary handle; the click that ends a drag cuts nothing. (A drag on the waveform is
  still the W117 Annotate dialog.)
- **Properties: snap to the parent.** Under Begin and End a button fills the field with the start or end of the interval that holds this one
  in the parent lane (the lane the schema's containment rule names; the one it overlaps most, by the rule's label patterns). It only
  fills the field: the room and the containment rules judge it like any typed time.

## Amendment (2026-12-07): one editor for what is already there

There were two editors that overlapped: the popup (label and start time) and the Properties dialog (label, both edges, snaps). Now:

- **Properties is the only editor of an interval or a landmark that is already there.** F2, Enter on the selected label, the toolbar's Label, a
  right click and a double-click all open it, with the Label field selected. It is titled by the lane.
- **The popup is for naming what was just made** (Insert's cut or landmark): a Label field, OK, Cancel and a close mark; Enter keeps, Escape drops
  what was inserted. It has no Time field and no tick for the linked boundaries. **More…** keeps the label typed and opens Properties on the item,
  for the other edge, the place and the snaps.
- Properties moves an edge **in its lane only**, so the popup's "move with the boundaries at the same instant in other lanes" is gone.

## Amendment: a double click is a right click

A double click on a label, a boundary or a landmark does what a right click on it does: it enters Edit mode if needed and opens the
item's Properties (the one editor). A boundary opens the interval that starts there (the last boundary of a lane, the one that ends
there). With Insert or Delete on, a double click stays two clicks of the tool and opens nothing. This replaces zoom-to-interval on a
double click; the keyboard still zooms (the arrows up and down, and `J` for the selection).

## Amendment (2026-12-10): T5, a run of labels

With Select in the lane being edited, a **run** is a contiguous stretch of labels of that lane: the selected one (the anchor) and the label the run
was taken to. **Shift+click** takes it to the label clicked; a **drag** across the lane takes the labels it crosses (a label it only touches
is not crossed; one label is an ordinary selection); **Shift+←/→** makes it one label longer or shorter at the far end, and stops at the
ends of the lane. Escape gives the run up and keeps the anchor. A click on a label gives it up too. The run is also the region, so `p` plays
it. Labels are marked with a bar along their top as well as the colour.

A run does not survive an edit (the labels are numbered again). What acts on **one** label (Label/F2, Properties, Cut, Copy, Delete) is dimmed
with the reason and refused if asked by a key, never done to the anchor alone. Merge is the same until T6. A drag that is let go outside
the lane is the same drag (the release is looked for on the window).

## Amendment (2026-12-10): T6, what a run can do

- **Merge** (the toolbar's, and Ctrl+J) merges the run into one interval, after a question: with one label among them it only confirms;
  with several different ones it asks which is kept (the first, the last, or all of them joined with spaces). One step to undo. The question
  is about the labels it showed: if they changed before it was answered, nothing is merged and it says so. Landmarks have no run, so
  "merge into one" for them stays out, as E5 said.
- **Nudge**: Ctrl+←/→ move every boundary of the run, and the two at its ends, 1 ms (Shift: 10 ms), in this lane only (not the boundaries of
  other lanes at the same instant). One step. Each boundary is tried against the room it has (neighbours, the containment and strand
  rules), the farthest on the way first; if one cannot go, none does and the reason says which. A run that reaches the start of the lane or the
  end of the recording is not moved: those edges do not move. There is no toolbar button for it yet; the status line says how many labels are selected and what the keys do.
- **Export**: as Q9 decided, the existing export of the view's items; nothing selection-specific.

## Amendment (2026-12-10): T7, zoom has a key

A double click opens the item (see "a double click is a right click"), so **z** zooms: to the selected label, or the run, with half its
length either side; to a landmark, half a second either side; with neither, to the region w→e; with nothing it says what to select. The
context menu E4 named is not used: a right click is the one editor (Properties), and the lane-name menu is for lanes. The arrows ↑ ↓ and
J still zoom as before.
