# Design 21 — Pin the f0 and the formants

## 1. What you asked for

In the f0 / formants lane, a reader can **pin** and **unpin** each value (F0, F1, F2 …). While a value is pinned, the spectrum slice and the detail waveform show it, in frequency and in time, so that a number can be checked against the picture: is the peak the picker chose the one the eye would choose, and is the period it names the period of the waveform?

Each value says what it is on hover: the value, the unit, and the time instant in ms.

## 2. What exists today

- `FormantLane` shows the chips for the slice at the cursor: F0, then the peaks of the smoothed spectrum in ascending order, then RMS. It says itself that the numbering is a reading aid and that Fn can be a different resonance in the next frame (`FormantLane.svelte`, the note at its top).
- `SpectrumLane` already marks the peaks with arrows labelled F1…Fn, in the cursor's colour, and F0 with a marker.
- `DetailLane` shows 40 ms of waveform centred on the cursor, with the analysis window drawn over it.
- The cursor's colour (the violet accent) means the cursor and nothing else; amber means edited, teal the chosen lane (`theme.css`). A highlight needs a colour of its own.
- Lanes get props and report through callbacks; the view controller owns the state (W6, W17). There is no event bus, and this design adds none.

## 3. The decisions

### 3.1 A pin is a label, and it follows the cursor

The state is one set of labels on the view controller, `pinned: Set<string>` (`'F0'`, `'F1'` …), with one method, `togglePin(label)`. Nothing else is added to the controller.

What is drawn is *derived*: the pinned labels that are among the peaks of the slice now at the cursor. When the cursor moves, the slice changes and the highlight moves with it, so a pinned F2 is "the second peak of whatever frame the cursor is on". That is a **track of pinned values**: it needs no time, no reset on a cursor move and no hook in the cursor's code, which is why it is simpler than clearing on every move, and it is what the reader sees when stepping through a vowel.

It is honest about the peak picker. The numbering shifts between frames (the note in `FormantLane`), and so will the highlight. That is a finding about the analysis and is not hidden.

- A pinned label with no such peak in this frame (a fifth peak that is not there, F0 when unvoiced) shows its chip as pinned and absent (dimmed, "not in this frame"), and nothing is drawn. It does not unpin.
- Pins belong to a view (a card), live in memory only, and are not saved with the workspace.
- **Clear pins** is a small button in the lane, shown while any pin is set. No key is added.

### 3.2 The chips are buttons

Each chip is a `<button aria-pressed>`: the keyboard and a touch screen can pin, which a hover-only design could not offer (the coarse-pointer rules in `theme/controls.css`, held by `theme/touch.test.ts`, give a button 44 px). The pointer cursor is the only visual change when idle.

- **Hover** is a native `title` and the same text as the accessible name: `F2 1969 Hz at 1250.4 ms`. The time is the only new information; the chip already shows value and unit.
- The F0 chip today has the accent border, which would read as "pinned". It is restyled to the same neutral border as the others.
- A pinned chip is marked by the pin colour (3.4) and a filled pin glyph, so colour is not the only sign.
- An inferred peak (the `*`) can be pinned like the others and is drawn dashed.

### 3.3 What a pin draws

**Spectrum slice.** The pinned peak's arrow is thicker, with its label (F2) kept and a value under the label; a thin band marks the frequency over the whole height of the plot (a 1-pixel-wide line at `freq_hz` plus a see-through band as wide as the peak's own width, with a minimum of 3 px). F0 draws the same band at f0. Peaks that are not pinned are drawn as today.

**Detail waveform.** Vertical lines are drawn at the cursor ± k · (1/f), for as many as the panel holds: for F0 the pitch period, for a formant the period of that frequency. The lines are thin and semi-transparent, so the signal underneath stays visible, and the line at k = 0 is the cursor itself, which is not drawn twice.

- *Density:* when the lines would be nearer than 6 px apart, they are not drawn and a tag in the corner of the panel says `F4 4071 Hz: 0.25 ms, 163 periods`. Above that spacing a dense forest of lines hides the very thing it is meant to show. (At 40 ms in about 800 px this draws F0 and F1, perhaps F2.)
- *Phase:* the lines are anchored at the cursor, which is the centre of the panel and of the analysis window. For F0 they will not in general sit on the glottal pulses, since the cursor is wherever the reader put it; the spacing is the point, not the phase, and the tag says so (`from the cursor`).
- *Meaning:* for a formant, 1/F is a ruler and not a pitch period. The formant rings inside each pitch cycle. The tag says "period of F2", not "period".

Each pin draws with its label next to the mark, so identity does not rest on colour alone.

### 3.4 Colour

One new token, `--pin`, in all four palettes, and a second lightness step, `--pin-alt`, used for every other pinned label so two neighbours can be told apart. Neither is violet, amber or teal. Both reach 3:1 on the lane's surface (1.4.11) and the label text 4.5:1; a test next to `contrast.test.ts` asserts it for the four palettes. No highlight is drawn over the spectrogram's colour ramp, which is what made the colour hard.

### 3.5 Not in this design: breadcrumbs

You asked for a way to leave marks on the waveform, the spectrogram and the pitch signal where a value was pinned. The marks would have to be dropped by hand: the service analyses one slice at the cursor, so the page has no formant values for other instants, and a trail drawn from the instants the cursor visited would look like a formant track that nobody computed. Hand-dropped marks need a list in the controller (`{sample, hz, label}`), their own removal and their own drawing in three lanes over the cursor, which is what you asked to avoid. Left out. If pins turn out to be used, the next design is a *drop mark* button on a pinned chip, drawn as small rings (so the cursor line shows through) on the spectrogram and the pitch lane.

## 4. Where it sits

- `view/controller.svelte.ts`: `pinned`, `togglePin`, `clearPins`, and a derived `pins` (label, freq_hz, amp, hidden) for the current slice. No other state.
- `FormantLane.svelte`: chips as buttons, props `pinned`, `atMs`, `onPin`, `onClear`.
- `SpectrumLane.svelte`, `DetailLane.svelte`: a `pins` prop; drawing only. Frequencies go through `peakMarker` / the lane's own axis helpers and time through `Timeline` (W6); nothing computes its own geometry.
- `theme/theme.css`: `--pin`, `--pin-alt`.
- `ViewCard.svelte`: passes the props (it passes `view.slice.peaks` to the lane and the spectrum already).

## 5. Order of work, one PR each

1. **P1 — pin state and chips.** The controller state and derivation, chips as buttons with `aria-pressed` and the hover text, the F0 chip restyled, Clear pins, the tokens and their test. Tests: toggling; a pin kept across a cursor move; a pin with no peak in the frame is absent and still pinned; the accessible name has the time; keyboard (Enter, Space) pins. Known-bad: a pin cleared by a move must fail the "kept across a cursor move" test.
2. **P2 — spectrum slice.** The emphasised arrow, the band and the F0 band. Tests on the geometry helper (the pinned x is the same as the arrow's x) and that unpinned peaks are drawn as before.
3. **P3 — detail waveform.** The period lines, the density rule and the tag. Tests: the line positions for a known cursor and frequency; no lines below 6 px, with the tag; the k = 0 line is not drawn.

## 6. Questions for the owner

- **Q1.** Is following the cursor (3.1) what you meant by "track pinned values", rather than clearing on a move? It is the simpler of the two; clearing would need a hook on the cursor.
- **Q2.** Is 6 px the right floor for the period lines, or would you rather see them denser?
- **Q3.** Should a pin survive a change of recording? It does, as designed, since a label means the same on any recording.

## 7. Decisions and status

P1 landed as W130, P2 as W131 and P3 as W132 in `decisions.md`.
