# Design 19 — Annotation UI improvements

*Revised 2026-12-11 after a review of the first draft. Three changes: the boundary lines of the chosen lane (§1), a taller F0 lane under the spectrogram (§2), and a hover label that follows the pointer over the signal tracks (§3). Everything numeric is a setting (§4).*

## 0. Words

- **Chosen lane:** the annotation lane (for example `phones`, `words`) the analyst has picked as the one to look at. In **Edit** mode it *is* the lane being edited (W60): one state, not two. In **View** mode it is a state of its own, independent of the lane that label stepping goes along (the accent of W60); stepping does not change it. **View mode gains a lane-name button** (today only Edit has one); this is new, not "as today".
- **Signal tracks:** waveform, spectrogram, F0 (pitch), energy. The time axis is not one.

## 1. Boundary lines for the chosen lane

### 1.1 What the analyst sees

Choose a lane by clicking its name. Then:

- the lane is highlighted with the same *shape* as the lane being edited in Edit mode (the `.tier.active` treatment, so the stack never shifts by a pixel), but in a **new colour token, `--lane-focus`**, one value per theme (W28). It is not `--edited`: that is amber and means "changed since the last save" (W60), and using it in View would suggest unsaved edits. It also differs from the stepping accent;
- a thin, translucent vertical line in `--lane-focus` is drawn at **every boundary of that lane** over each *visible* signal track.

A boundary is drawn **once**. Interval lanes tile the timeline with no gap or overlap (design 07 and 08, always on), so the end of an interval *is* the start of the next and a boundary is one line. Landmarks are one line each. So the set is the distinct instants at which any item of the lane starts or ends. (A lane with a gap cannot exist, so there is no two-line case.)

### 1.2 States, and the click

Two states only: **a lane is chosen** or **none is**. (An earlier idea of a third state, "highlighted but lines hidden", is a setting, §4, not a gesture.)

| Gesture | In View | In Edit |
|---|---|---|
| Click the name of a lane that is not chosen | chooses it | changes the edited lane, as today (the tool goes back to Select, as it does now) |
| Click the name of the chosen lane | **chooses none** (the default look) | does nothing: an edit always has a lane |
| Escape | does nothing new | does nothing new |

Switching from View to Edit makes the chosen lane the edited lane. Switching from Edit to View keeps the edited lane as the chosen one. If no lane is chosen, Edit starts with the first lane as it does today.

Two keys, **next lane** and **no lane**, to be assigned in `keys.ts` so that they collide with nothing; the keys list and the dispatcher are tested to agree. In Edit, *next lane* is the same change of edited lane as the click, and *no lane* is dimmed with its reason ("an edit needs a lane").

### 1.3 Drawing

- **One overlay layer** over the stack of signal tracks, not a pass inside each track. Its x positions come from `Timeline` and nothing else (W6), so a line lands on the same pixel as the boundary in the lane at every zoom and scroll. `pointer-events: none`, so a click still moves the cursor.
- Tracks that are hidden (design 15) are not drawn on and cost nothing.
- **Density.** Only boundaries in view are drawn, found by a binary search of the lane's sorted times. Thinning is **deterministic and independent of scrolling**: time is cut into cells of the minimum spacing (default 4 CSS px) and the first boundary in each cell is drawn, so panning never makes lines flicker. The lane itself still shows all of them. The emphasised line (next point) is always drawn, whatever the thinning says.
- **Look.** 1 CSS pixel (rounded to whole device pixels, so a line is never blurred), colour `--lane-focus`, alpha default 0.45. Where no single colour can be read on the colour-mapped spectrogram, the line gets a 1 px halo in the track's own background colour. **Test:** over the spectrogram, the blended line colour is compared with the darkest, middle and brightest stops of the colour map, in each theme; over the waveform, F0 and energy, with their backgrounds. A line with no contrast against any of them fails.
- **The boundary nearest the cursor, or under the pointer, is drawn stronger** (alpha 0.8), and only if it is within 6 CSS px of it; otherwise none is. The pointer wins over the cursor while it is over a track.

### 1.4 Not in this step

Moving a boundary by dragging the overlay line. The overlay only shows.

## 2. A taller F0 lane, under the spectrogram

- **Order.** The F0 lane is drawn immediately under the spectrogram (the energy lane follows it). This changes the lane order of the page and of the Show menu, and the order is not a setting: three orders for one page is a thing nobody asked for.
- **Height.** The default is **twice today's**, from the setting `f0.heightFactor` (1 to `f0.maxHeightFactor`). **No drag handle in this step.** Designs 09 and 15 decided there are no resize handles and a stored layout is only the order and the columns; this design does not reopen that. A card's height is therefore the setting, and the same for every card. (A drag handle is a later question; it would need an `xkl.workspace/1` change, which is read strictly.)
- **The y axis follows the height.** A **linear** scale in Hz, ticks at round values (50, 100, 200, 500 Hz and the like), as many as fit with a minimum pixel gap, labelled in Hz. The range is **auto**: the voiced values of the **whole recording** (so scrolling and zooming never rescale the axis) with a margin, then limited to the floor and ceiling (default 50 and 500 Hz). A **preset** (low 50–300, mid 75–500, high 100–800) or an explicit `[lo, hi]` replaces the auto range, and the floor and ceiling apply to **auto only**. Voiced values outside a fixed range are drawn clipped at its edge, with the edge tick marked, and never dropped. Unvoiced stretches are **gaps in the line**, never interpolated.
- The cursor's F0 reading in the gutter stays (W30). The right-hand column does not change width when this lane grows.

## 3. The hover label, following the pointer over the signal

### 3.1 In the annotation lanes (today's label)

The hover label of an interval shows its **label and its duration**: `120 ms`, `1.25 s`, in the same face as now. A landmark shows its label and its time. The label sits in its own lane as now (`tiers/hoverplace.ts`), so it hides nothing else. Rounding: the duration is computed in samples (W7) and **then** rounded to the nearest whole millisecond; a result that rounds to 1000 ms or more is shown in seconds (`1.00 s`, then two decimals).

### 3.2 Over the signal tracks (new)

The label **follows the pointer**; it is not shown all the time.

- Only while a lane is chosen (§1) and the pointer is over a signal track: take the time under the pointer through `Timeline`, find the item of the chosen lane there, show its **label and duration** in a small tip near the pointer (kept inside the window, flipped near an edge), and shade that item's span over the signal tracks in `--lane-focus`, lighter than the lines.
- **Which item.** For an interval lane: the interval that contains the time, and a time exactly on a boundary belongs to the interval that starts there (Q63). For a landmark lane: the landmark within **6 CSS px** of the pointer (converted to time by `Timeline`); this is a hit area, as for clicking, not a guess. Nothing within it, nothing shown.
- No lane chosen: nothing is shown, as now.
- **One source of position.** The pointer, while it is over a signal track; otherwise nothing. There is no key-driven tip: the keyboard user has the lane and the status strip, and a tip that followed the cursor line on every step would cover the signal being read.
- **Cost.** The overlay is its own layer; hovering must not redraw the spectrogram or the waveform canvases. The lookup is a binary search. It is **allowed to be deferred**: it can be switched off in the settings (§4), and if measurement shows it slows the page it is built last, because the lane below always shows the label anyway.

## 4. Settings

All of these are keys under `ui.annotation` in the settings file (`~/.config/mxklab/config.yaml`, O6; design 10 for scopes), with the defaults above, validated and flagged on a bad value, never silently clamped (W32). This adds the `ui.annotation` namespace to the settings schema of design 10, a change made with the first key that lands.

In the file the keys are in snake_case, under `ui.annotation`, as `boundary_lines`, `f0` and `hover`:

| Key | Default |
|---|---|
| `boundary_lines.enabled` | `true` |
| `boundary_lines.alpha` | 0.45 |
| `boundary_lines.alpha_near` | 0.8 |
| `boundary_lines.min_spacing_px` (CSS px; the width of the thinning cells) | 4 |
| `boundary_lines.thickness_px` (CSS px) | 1 |
| `f0.height_factor` | 2.0 |
| `f0.max_height_factor` | 4.0 |
| `f0.range` | `auto`, `low`, `mid`, `high` or `[lo, hi]` in Hz |
| `f0.floor_hz` | 50 (auto only) |
| `f0.ceiling_hz` | 500 (auto only) |
| `hover.over_signal` | `true` |
| `hover.shade_span` | `true` |
| `hover.duration_unit` | `auto` (ms, then s from 1000 ms), `ms` or `s` |

## 5. Tests (each must fail on a known-bad change)

1. A boundary line is at the same x as its lane's boundary at several zooms and scroll offsets; a meeting pair makes one line; a landmark makes one.
2. No lane chosen: no overlay, no tip. Chosen then clicked again in View: none. The same click in Edit keeps the lane.
3. Density: at a zoom where lines are closer than the minimum spacing, the drawn count is bounded.
4. Contrast of the blended line and span colours, as set out in §1.3, in each theme.
5. The F0 lane sits under the spectrogram; its ticks stay inside the lane at the default and the doubled height; the axis does not change on scrolling; unvoiced stretches are gaps; values beyond a fixed range are clipped, not dropped.
6. The duration text: 120 ms, 999 ms, 999.6 ms (shown as 1.00 s), 1.25 s, a landmark with no duration.
7. The tip: the item for the time under the pointer; the interval that starts at a shared boundary; the landmark within the hit area and none outside it; none with no chosen lane; no canvas redraw on pointer movement.
8. The settings: each key changes what it names; a bad value is flagged and the default is used.
9. View mode: the lane-name button chooses and un-chooses; in Edit the same click on the edited lane does nothing; `--lane-focus` is not `--edited` in any theme.
10. Thinning: panning by one pixel never changes which lines are drawn except at the edges.

## 6. Decisions and status

Built 2026-12-11, one pull request each: (1) the F0 lane, **W119** (#160); (2) the chosen lane and the boundary lines, **W120** (#161); (3) the duration in the lane's hover label, and (4) the tip and span shade over the signal, both **W121** (#162, #163); (5) the settings keys, each added with its step, and this table brought in line with the file.

Differences from the text above, all recorded in `decisions.md`: the F0 lane has no drag handle (designs 09 and 15 stand); the boundary lines are in `--lane-focus` in Edit mode too; `min_spacing_px` is the width of the thinning cells, so two lines in neighbouring cells can be closer; a landmark lane has no hover label of its own, its label and time are in the tip over the signal.
