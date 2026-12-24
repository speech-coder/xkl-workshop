# Design 22: Insert names both sides of the new boundary

Status: **decided** 2026-12-22 (Q1, Q3, Q4 as recommended; Q2 changed: Play across plays both whole intervals). Mockup: `22-boundary-popup-mockup.html` (rendered:
`22-boundary-popup-mockup.png`).

## 1. What is asked

A click with **Insert** in an interval lane cuts the interval under it: in effect it inserts a **boundary**. Today the
popup that follows (`LabelPopup`, W118) names only the interval that **starts** at the boundary; the one that ends there
keeps the label the cut interval had. Two needs are not met:

- **Starting from scratch.** The first boundary of an empty lane is nearly always between a silence and the first
  word (or phone). Both halves need a label, and today the left one has to be named afterwards, in another step.
- **Placing the boundary by ear.** A boundary is right when the left label sounds like the left word or phone and
  the right like the right, with neither bleeding into the other. That is judged by playing each side alone, moving
  the boundary a little, and playing again, but today the popup neither plays nor moves anything.

## 2. Proposal

The popup of a **new boundary** has two cards, one for each side, laid out as the intervals are in the lane: the
interval that **ends here** on the left, the one that **starts here** on the right. Between them is the boundary
itself (the *spine*), with its time and two buttons that move it. The arrow points at the boundary, as now.

- **One card has the focus at a time**, drawn in the lane-focus colour (teal). The same side lights up in the lane and
  over the signal (the shade of W121), and the other side is hatched, so you can see which part you are naming.
  `Tab` and `Shift+Tab`, or a click, move between the cards.
- **Each card plays its own side**: from the interval's start to the boundary, or from the boundary to the interval's
  end. **Play across** plays both sides in one go, from the start of the left interval to the end of the right one,
  so the two labels can be heard in order and the boundary refined by ear (Q2).
- **The boundary moves from the popup** by 1 ms (`Shift`: 10 ms), with the buttons or the keys. The lane redraws as it
  moves, and the next play uses the new place. Moving it is limited as a drag is (W79: it stops at a landmark it would
  strand, and at its neighbours).
- **Enter or OK keeps both labels and the place, as one undo step** with the insertion. Escape or Cancel drops the
  insertion, as now. ~~More… keeps both labels and opens Properties on the right-hand interval, as now.~~ **Changed after
  use (W149):** the two-card popup has no More…; it plays and moves the boundary itself, and Properties is a double or
  right click away once the boundary is kept.
- **What the cards start with:** the left card has the cut interval's label (empty in an empty lane); the right card is
  empty. The focus starts on the **first empty card, left first**. For the first boundary of an empty lane that is the
  silence, then `Tab` takes you to the word.
- **Keys inside the popup** (the field keeps every plain key for typing): `Alt+P` plays the focused side, `Alt+A`
  plays across, `Alt+,` and `Alt+.` move the boundary 1 ms (with `Shift`, 10 ms), `Tab` goes to the other side,
  `Enter` keeps everything, `Escape` drops it. A line of key hints sits at the foot.
- **Unchanged:** a landmark's popup (one card), and a **drag** with Insert, which makes an interval cut at both ends
  (one card, for the new interval; see Q3).

## 3. What I think

It is a good change, and the playing is the bigger half of it. Naming both sides saves a step. Playing each side alone
and moving the boundary without leaving the popup turns placing a boundary into a short loop (move, play, move) where
today it takes a drag, a region selection and `p`, then the next edit.

Costs and risks:

- **Width.** Two cards make the popup about 560 px wide (today's is 19rem, about 300 px). Near the lane's edges it
  slides sideways, as now; the arrow stays on the boundary. Under about 520 px of window, the cards stack.
- **Playing while a field has the focus.** Plain `P` must type a P, so playing needs a modifier. `Alt+letter` is free
  in the desktop window and in Chromium, but Firefox gives some `Alt` keys to its menus; the buttons always work.
- **An undo step that is longer.** Insertion, two labels and any moves are one step: Undo takes back all of it.
  Moves made in the popup are not separate steps.
- **The editor rule of W118** says Properties is the one editor of what already exists. This popup stays for **new**
  boundaries only, unless Q1 is answered yes.

## 4. Questions

- **Q1.** Should a right click on an **existing** boundary open this popup too (both labels, play, move), rather
  than Properties? Recommended: yes, later, as a second step. It is the same task when correcting a segmentation.
  **Decided:** yes, after the four steps below.
- **Q2.** Is the 300 ms either side right for Play across, or should it be a setting
  (`ui.annotation.play_across_ms`)? Recommended: a setting, 300 by default.
  **Decided otherwise:** no fixed span and no setting. Play across plays from the start of the left interval to the end
  of the right one, so what is heard is exactly the two labels being placed.
- **Q3.** A drag with Insert makes an interval with two new boundaries. Should its popup have three cards
  (left, new, right)? Recommended: no, keep one card. It is rarer, and three cards are too wide. **Decided:** one card.
- **Q4.** Should the boundary snap to the nearest zero crossing when moved from the popup, so that playing a side
  starts without a click? Recommended: no snapping. A small fade at each end of a played side avoids the click without
  moving the boundary. **Decided:** no snapping; a short fade at each end.

## 5. Steps

1. The popup with two cards, labels only (one undo step with the insertion); its tests.
2. Play this side and Play across, with a short fade at each end of a played side. **Changed when built (W147):** not
   through the waveform lane's player, whose audio element stops on `timeupdate` (about every 250 ms in WebKit) and so would
   run on past the boundary, but through Web Audio from the decoded samples, which ends on the sample; it has the same stall
   detection, messages and Reset sound under WSLg.
3. Moving the boundary from the popup, with the limits of a drag. **Built (W148):** in this lane alone (what was cut is this lane's),
   with a way it cannot go dimmed, and the popup kept the same one as it moves, with what was typed.
4. The light and the hatching of the sides in the lane and over the signal. **Built (W151):** in every two-card popup, in Edit and
   View, following the boundary as it moves.
5. Later (Q1): a right click on an existing boundary opens the same popup. **Built (W150):** a double or right click, in Edit (labels,
   play, move, one step) and in View (play only, the labels as text).
