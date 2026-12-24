# Tutorial: annotating a recording from scratch (TIMIT)

You have a recording with no annotation. By the end you will have its words marked, each with a label, and
you will know how to move the boundaries between them.

## The idea in one minute

- An annotation is made of **lanes**. The TIMIT schema has four: `text` (the whole sentence), `words`,
  `words 2` (only for words that overlap the one before) and `phones`.
- Each lane is made of **intervals** that fill the whole recording, end to end, with no gaps. A new lane is
  **one empty interval over the whole recording**. You never draw an interval out of nothing: you **cut**
  it into pieces and **label** the pieces.
- So "setting the beginning and end of an interval" means *putting boundaries* where it begins and ends.
  An interval's beginning is the boundary on its left, and its end is the boundary on its right. Moving
  one moves the neighbour's edge too, because they share it.
- Nothing can be changed until you switch to **Edit** mode, and only **one lane at a time** is edited.

## 1. Start the annotation

1. Open the recording. You see the waveform and no annotation lanes.
2. Click **Edit** in the toolbar, then **New annotation…** (it is the only thing the toolbar offers while
   there is no annotation).
3. Choose the schema **TIMIT**, leave the lanes ticked (untick `words 2` and `phones` if you want only the
   words for now), and press **Create**.

The lanes appear under the waveform, each one empty interval wide. Nothing is saved yet: **Ctrl+S** saves
(the toolbar says *Saved* or *Save*). Every step can be undone with **Ctrl+Z** (redo: Ctrl+Shift+Z).

## 2. Cut the waveform into words: the keyboard way

Set a region on the waveform, then annotate it.

| Key | What it does |
|---|---|
| `f` / `b` | move the cursor forward / back 10 ms (`F` / `B`: 50 ms; the arrow keys step too) |
| `←` / `→` | the cursor, finely |
| `↑` / `↓` | zoom in / out around the cursor |
| `t` | go to a time you type, in seconds |
| `p` | play the **selected label**; or the region `w`→`e` when no label is selected (the status line says which) |
| `P` / `0` / Space | play the whole file / stop / play-pause |
| `w` | **the beginning of the region**: the cursor's position |
| `e` | **the end of the region**: the cursor's position |
| `1` / `2` | jump the cursor to the beginning / the end of the region |
| `J` | zoom to the region |
| `^` | the whole file as the region |
| `?` | list every key |

To mark the first word: move the cursor to where it starts (zoom in until you can see it, play with `p` to
check), press `w`; move to where it ends, press `e`.

Then press **`a`**: the Annotate dialog opens on that region (see §3 for what it asks). If an end is missing, the
status line says which key to press (`w` or `e`). Cancel keeps the region, so `a` opens the dialog again.
`a` works in Edit mode only.

To hear one label: click it, then press `p`. To hear a stretch that has no label yet, set it with `w` and `e`
and press `p`.

## 3. Cut the waveform into words: drag with the mouse

This is the quickest way, and it is Edit mode only.

1. **Drag across the waveform** from where the word begins to where it ends. A readout shows the
   beginning, the end and the length while you hold the button down. Escape (or moving the pointer
   away and cancelling) drops the drag.
2. Let go. The **Annotate** dialog opens with:
   - **Lane**: choose `words` (your own lanes come first; lanes the schema has but this annotation lacks
     are offered last, marked *new lane*),
   - **Label**: type the word,
   - **begin / end** in milliseconds: you can correct them by typing; the marks on the waveform move,
   - **Play** to hear exactly that span.
3. Press **OK** (or Enter). The interval is cut out of the empty stretch and labelled, as **one undo step**.

What it refuses, and says why in the dialog: a span that crosses an existing boundary (annotate one piece
at a time, or move the boundary first), a stretch that is already labelled (change its label instead, §5),
and an empty label.

Two shortcuts with the same dialog:

- **Double-click** the waveform, or drag a hair's breadth (both ends on one sample), to make a
  **landmark** (a point) instead of an interval. It needs a point lane, such as a `landmarks` lane of the
  default schema; TIMIT's four lanes are all intervals.
- A **plain click** (under 3 px of movement) only moves the cursor.

In View mode, a drag only sets the region (`w` to `e`) and says so.

## 4. Cut with Insert

Insert only puts **one boundary, at the cursor**. It never asks for an end: a word's end is the next boundary,
so a word takes two Inserts.

1. Put the cursor where the word **begins** and press **Insert** (or the toolbar's *Insert*). The empty
   interval is cut in two; the right part has no label yet.
2. Put the cursor where the word **ends** and press **Insert** again. The right part is cut in two, and the
   piece between your two boundaries is the word.
3. Click that piece to select it, press **F2** or **Enter**, type the label, press **Enter**.

Repeat along the sentence. In the end the lane holds word, word, word... with the silences before and after
as intervals with no label. (Dragging, §3, or `w` `e` `a`, §2, do the two cuts and the label in one step.)

## 5. Name, change and remove

| Do this | To |
|---|---|
| Click an interval | select it |
| Double-click, right-click, **F2** or **Enter** | change its label in a popup (Enter keeps it, Escape drops it) |
| **Ctrl+J** or *Merge* | join the selected interval with the next one |
| **Delete** | delete the selected item (it asks first) |
| **Ctrl+C / V / X** | copy, paste, cut a label |
| **Ctrl+F** | find in the labels (Enter next, Esc close) |
| `<` / `>` | cursor to the previous / next annotation |
| **z** | zoom to the selection |

## 6. Move a boundary

In Edit mode a small **handle** sits on each boundary of the lane you are editing.

- **Mouse:** drag the handle. It shows the time it would go to, and the move is made when you let go. A
  boundary stops before it would cross its neighbour or strand a landmark.
- **Keyboard:** select the interval, press **Tab** to reach its boundaries, then **←** / **→** to nudge
  1 ms (**Shift**: 10 ms).
- **Alone or together:** boundaries of other lanes at the same instant (within a couple of ms, for TIMIT's
  words and phones) move with it, so words and their phones stay in step. Hold **Ctrl** (Cmd) while
  dragging or nudging to move this lane's boundary alone.

To change *where a word begins*, move the boundary at its left. To change *where it ends*, move the
boundary at its right. The neighbouring word changes with it, because the two share that boundary.

## 7. When it is done

Press **Ctrl+S**. Closing the window with unsaved edits asks first. Export a TextGrid when you need one;
the annotation itself is kept as a JSON file beside the recording.

---

*What this tutorial does and does not rest on:* it was written from reading the code and the key list the
app itself shows with `?`, not from a recorded session in the running app. The one gap I could not settle by
reading is the exact way a click on a lane picks the lane you are editing; if the toolbar names the wrong
lane, click an interval in the lane you want.
