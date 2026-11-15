# Design 17 — Direct annotation editing on the waveform

*Status: **answered (2026-12-03): the recommended option in every case, and Q5 widened (double-click and the shortest drag make a landmark). Ready to build in the order of §10.** Written from your note (§1) and from what the page does today (§2).*

## 1. What you asked for

*Your note, kept as written:*

> This is a new feature that should be unique to mxklab.
>
> If the annotation lane is available, when the user left-clicks over the waveform, the "begin-boundary" purple cursor starts there and as the user keeps the mouse down and drags the mouse right, the app highlights and extends the interval (I believe this may be already happening). When the user releases the mouse, the lighter "end-boundary" cursor appears, and the "edit annotation" dialog shows up, with the following choices:
>
> - annotation lane: if there are no annotation lanes or no schema, or the annotation lanes are in "view" mode, choose an annotation lane using the current workspace schema, and let the user choose what it is: a word, a phone, ....
> - annotation label.
> - play it
> - ok: commit the annotation in the appropriate lane in the annotation track.
> - cancel: do nothing, but keep the purple cursor.
>
> The click-and-drag action shall also be available with the keyboard (with some existing or new keys, like w and e)

In one sentence: **drag over the waveform, and a small dialog turns the dragged span into an annotation in a lane of your choice.**

## 2. What is there today (so what is new, and what is reused)

- **A click in any lane only moves the cursor** (`onLaneClick`, one handler for the whole grid). A drag does nothing: it is *not* already highlighting a span. Your "I believe this may be already happening" is half true: the waveform draws a highlighted **region** (`selectionStart`, `selectionEnd`), but only the keys make it.
- **`w` and `e` already set the region's start and end to the cursor** (`W`, `E`, `^` for the whole recording; `1` and `2` jump the cursor to them; `play-region` plays it). So the keyboard half of your note is mostly there; what is missing is the step from a region to an annotation.
- **The two coloured marks** are the cursor (start) and, when an interval is selected, `endSample` (the lighter end mark, `intervalEnd`). They are drawn in the waveform and the spectrogram.
- **Editing an interval lane today cuts**: *Insert* splits the interval under the cursor in two, and the new part is named at once (`splitIntervalHere`). Intervals tile the lane (design 08): there is no gap, so a *new annotation* in the middle of a lane is **two cuts and one label**, and one that is at a lane's end is one cut. A landmark lane gets one landmark (`insertLandmark`).
- **Every change is an edit with an inverse** (`tiers/edits.ts`), so undo, redo, the unsaved dot, autosave and the close guard already work for whatever this adds, if it is made as edits.
- **The lane dialog** (`LaneDialog`, with the schema's lanes that an annotation lacks) and **`NewAnnotation`** already know the schema; the shared frame is `ModalDialog` + `DialogActions` (W112, W113).
- **A recording with no annotation** shows only *New annotation…* (W114); this feature starts after that, or inside it (Q2).

## 3. The gesture

1. **Press** in the waveform (the gesture works on the waveform only; Q1): the cursor goes there, drawn as now. This is the **begin** mark.
2. **Drag right or left**: the span between the press and the pointer is highlighted (the existing region colour), with its length in the status strip. The view scrolls at its edge. Escape during the drag gives it up and changes nothing.
3. **Release**: the **end** mark appears (the lighter one) and the *Annotate* dialog opens (§4). A press and release closer than a few pixels is a **click**, as today (it moves the cursor, no dialog).
4. A drag leftwards makes the same span (begin is always the earlier). The cursor ends at the begin mark, so `2` and `1` still mean what they do.

It works when an annotation is on the card, in **Edit mode**, and also in **View mode** (Q3): in View mode a release does not open the dialog, it only leaves the region set, so a reader can still mark a span to play (`play-region`) without any risk of editing.

## 4. The Annotate dialog

One `ModalDialog` (size md), the same look as the rest, buttons at the bottom right. Its title says what it does: *Annotate 1.234–1.567 s*.

| Field | Meaning |
|---|---|
| **Lane** | A list of the card's annotation lanes that can take it (interval lanes; landmark lanes only when the span is a point, Q5), the **edited lane** first and chosen. If the annotation has no suitable lane, or the card is in View mode or has no annotation, the list is the **schema's lanes** the annotation lacks, each with its kind (*word*, *phone*, …), and picking one **adds the lane** (the same step as the lane dialog's *Add*) before the annotation is committed. With no schema at all, the dialog says so and offers *New annotation…* (design 13). |
| **Label** | A text box, focused; the alphabet palette and the rules of the lane apply as in any label edit (a label the lane's rules refuse is refused here, with the reason, and *OK* stays dimmed). May be empty (Q4). |
| **Begin / End** | The two times, in ms, editable: typing in them moves the marks. Shown so that a mis-drag is fixed without starting again. |
| **▶ Play** | Plays the span (what `play-region` plays) and keeps the dialog open. |
| **Cancel** | Closes the dialog and **changes nothing**; the begin mark (and the region) stay where they were, so the span can be adjusted with the keys and the dialog opened again (§5). |
| **OK** (primary) | Commits (§6). Enter in the label box is OK. |

The dialog is **modal** like the others: Escape cancels, nothing behind it takes the keyboard. While a save is under way, **OK waits** like *Create* in New annotation (W115).

## 5. The keyboard version

The same steps without a mouse, with keys that exist:

1. `w` sets the begin mark at the cursor (today: region start); move with the arrows, `Shift`+arrows or `<` `>`, as today.
2. `e` sets the end mark at the cursor (today: region end).
3. **New key `a`** (Q6): *Annotate the region*, opens the dialog on the region `w` and `e` made. If only one end is set the key says which is missing, in the status strip, and does nothing else. `a` is free in Edit mode, and a text box has the focus on its own keys as always (W32).
4. After *Cancel* the region is still set, so `a` opens the dialog again.

The keys go in the help list (`keys.ts` and the guard test that holds the list and the dispatcher together).

## 6. Committing

OK makes the annotation **in the lane, as a group of edits that undo as one step** (Q8):

- **Inside an interval** (the usual case, a span inside one empty or labelled interval): cut at *begin* and at *end* (two `splitInterval`s) and label the middle piece. An empty piece is how Praat shows silence, so this fills a gap with a labelled piece and leaves the rest alone.
- **At the lane's edge or on an existing boundary:** only the cut that is needed (no zero-length piece, ever; minimum one sample, as the cut already says).
- **A span that covers one or more whole boundaries of the lane** (it crosses existing intervals): **refused** with the reason and *OK* dimmed, **or** merged (Q7). The default is refuse, because a merge throws labels away.
- **Coincident boundaries in other lanes are not made** (as a cut today, W-note in `insertHere`): an annotation in *word* does not make boundaries in *phone*. Nesting rules (design 07) run as they do on any edit and show as the chips already do.
- **A landmark lane** gets one landmark, at the begin mark.

The new piece is **selected** afterwards, the end mark is on it, and the status strip says what was made. Nothing is saved until Save or autosave, as always.

## 7. What stays exactly as it is

Clicks move the cursor; the boundary handles of the edited lane are dragged as now (a press on a handle is the handle's, not a new span); the analysis cursor still drives the spectrum; one wheel and one click handler for the grid (W23), the pointer handler added to it, not a second one; with several cards only the **active** card answers (the first press on another card activates it and does nothing else, as W-card).

## 8. How it is built, and tested

- **`tiers/span.ts`**, pure: the span from two samples (order, clamp to the recording, minimum one sample), the plan of cuts for a lane (`planAnnotate(edits, source, tier, begin, end)` → the edits to make, or the reason it cannot); with tests for each case of §6, each with a known-bad mutation.
- **`ViewController`**: `spanDrag` state (begin, now), `annotateOpen`, `annotateSpan`, `commitAnnotate`; the region reuses `selectionStart/End`.
- **`AnnotateDialog.svelte`** on `ModalDialog` + `DialogActions`, with the lane list from the controller; tests with the existing dialog harness.
- **`WaveformLane`/`ViewCard`**: the pointer events through the grid's one handler, drag threshold, Escape, edge scrolling; the status-strip text.
- **Window checks** (`check.sh`): a real drag with the pointer opens the dialog with the right times; OK makes the piece, the lane shows it, Undo takes it away in one step; Cancel leaves the begin mark; `w`, `e`, `a` do the same; a recording with no lane offers the schema's lanes; the dialog's look is held by the same corner and button checks as the others.
- Independent review after, as always, and the decisions as **W117** (after WS2b's W-number if that comes first; the numbers follow merge order).

## 9. Decisions (answered 2026-12-03)

All agreed as recommended; Q5 as widened below.

1. **Q1. Where does the drag work?** The **waveform only** (recommended: the other lanes have their own gestures, and the waveform is what you named), or also the spectrogram. **Only the waveform**

2. **Q2. A recording with no annotation:** the drag opens the dialog with the schema's lanes (§4), and picking a lane **creates the annotation** if there is none (as *New annotation…* would, asking for the schema first), or the drag does nothing there until *New annotation…* is done (recommended: do nothing, one way to start from scratch).

**Agreed** 

3. **Q3. View mode:** the drag only sets the region, no dialog (recommended), or the dialog opens in View mode too and switches to Edit on OK (your note says lanes "in view mode" are chosen by schema, which I read as this; say if so).

**Agreed**


4. **Q4. An empty label:** allowed, it makes an unlabelled piece (recommended: no, OK is dimmed until there is a label, since an annotation with no label is a cut, and Insert makes cuts already).

**Agreed**

5. **Q5. Short gestures** (agreed, and widened by you: *support double-click and a very short drag as a landmark*). A press and release within a few pixels (3 px) is a **click**: it moves the cursor, as today. A **double-click** on the waveform opens the dialog for a **landmark** at that sample, and so does a drag whose begin and end fall on the **same sample** (possible when zoomed far in, where a pixel is under a sample). The dialog then offers landmark lanes (and the schema's landmark lanes), and no Begin/End pair, only *Time*. A drag longer than the click threshold but shorter than a sample is not possible, so there is no third case. The first click of a double-click has already moved the cursor, which is harmless.

**Agreed, maybe support double-click and a very short drag as a landmark?**

6. **Q6. The key:** `a` for *Annotate the region* (recommended), or another letter.

**Agreed**

7. **Q7. A span that crosses existing boundaries:** refuse with the reason (recommended), or merge the intervals it covers into one (a delete the user is asked about, as any merge).

**Agreed, tell the user they can use the "Split" command**

8. **Q8. Undo:** the two cuts and the label are **one** undo step (recommended), or three.

**Agreed**

9. **Q9. After OK:** the new piece is selected and the dialog closes (recommended), or the dialog stays for the next annotation (a rapid "word after word" mode: drag, type, Enter, drag...). That can be a later setting.

**Agreed**


## 10. Steps

One branch and PR per step, each with its review: **A1** `tiers/span.ts` and its tests, no UI. **A2** the drag and the region in the waveform (View and Edit), with the status text. **A3** the dialog and the commit, with the schema's lanes. **A4** the `a` key, help and window checks.
