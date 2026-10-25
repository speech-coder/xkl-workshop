# Default annotation-schema rules for editing: what the data says

Editing a boundary in one lane has to decide which boundaries of other lanes go with it. That
decision belongs to an *annotation schema* (which lanes nest in which, what counts as the same
instant). Until a user can supply one, the editor needs defaults, and they should come from the
corpora we have, not from a guess. `scripts/lane-nesting.py` (read-only, standard library only)
produced every number here:

    python3 -I scripts/lane-nesting.py ~/.local/share/mxklab/corpus/SPEAKER_MGDB
    python3 -I scripts/lane-nesting.py ~/.local/share/mxklab/corpus/timit ~/.local/share/mxklab/corpus/buckeye

## What was measured

For each parent lane P (fewer intervals) and child lane C, every inner boundary of P against the
nearest boundary of C. Buckeye is five recordings of the s01 folder (s0101a to s0103a, 5719 word
boundaries); the converter refused two of them as it is (see the end), so the analysis used a copy
of it that lets a word end up to a sample past the audio.

| | LaMIT MGDB (words / LEXI phoneme) | Buckeye, 5 recordings (words, canonical, realized, pos / phones) | TIMIT LDC93S1 (words / phones) |
|---|---|---|---|
| boundaries | 8709 | 5719 per lane | 13 |
| exactly shared (within 0.05 ms) | 97.5 % | 87.6 % | 100 % |
| within 1 ms | 99.2 % | 92.9 % | 100 % |
| within 2 ms | 99.3 % | 96.6 % | 100 % |
| within 5 ms | 99.4 % | 99.0 % | 100 % |
| parent intervals that are exactly a run of child intervals | 95.2 % | 78.4 % | 100 % |
| ...with both ends within 2 ms | 98.7 % | 93.5 % | 100 % |
| a parent boundary with two child boundaries within 1 ms / 2 ms / 5 ms | 0 / 0 / 5 | 0 / 2 / 2 | 0 / 0 / 0 |

The recordings do not agree. Buckeye words against phones, exactly shared and within 2 ms:

| recording | exactly shared | within 2 ms | words that are runs of phones, both ends within 2 ms |
|---|---|---|---|
| s0101a | 96.1 % | 99.8 % | 99.8 % |
| s0101b | 92.4 % | 98.0 % | 96.1 % |
| s0102a | 93.7 % | 99.1 % | 98.2 % |
| s0102b | 71.1 % | 91.0 % (1 to 2 ms alone: 13.9 %) | 83.0 % |
| s0103a | 80.9 % | 93.3 % | 87.0 % |

In s0102b a seventh of the word boundaries sit 1 to 2 ms from a phone boundary, in both directions
(141 early, 195 late), with many at exactly 1.0 ms: not a shift, a looser alignment. The same offsets
in LaMIT are almost absent (0.1 % between 1 and 2 ms).

**Control.** The same number of boundaries at random times against the same phone lane lands within
2 ms about 2 to 4 % of the time and within 5 ms about 7 to 10 %. So 1 to 2 ms is far above chance in
Buckeye (s0102b: 13.9 % against 0.6 %), while 2 to 5 ms is mostly at chance (s0103a: 3.7 % against
3.3 %; s0102b: 7.7 % against 3.4 %, a little above). A tolerance past 2 ms mostly links boundaries
that are not the same one.

Boundaries next to a pause behave like those between two words (LaMIT 97.6 % exact). Words,
canonical, realized and pos in Buckeye share 100 % of their boundaries: one segmentation shown four
ways.

Limits of the sample: one TIMIT sentence, five Buckeye recordings of one speaker folder, one LaMIT
speaker. The shares are good enough to choose defaults; they do not prove
them.

There is no clean gap in the distances. Exactly shared is the main case, then a thin smear from
0.05 ms to tens of ms (47 ms at most in LaMIT, over 800 ms for one Buckeye word). So a tolerance is a
judgement, informed by the control above: what is plausibly the same boundary, and what is not.

## Overlap

* TIMIT's word tier overlaps (`had your`: the second word starts before the first ends). A TextGrid
  lane cannot overlap, so the converter puts the overlapping word on a further lane, `words 2`.
* The Buckeye recordings have no overlapping lanes. Two people speaking at once shows only as point
  events (`<IVER_overlap-start>`) in the `events` lane (37 to 48 `<IVER>` words per recording in
  `.words`); the interviewer's words are not in the file.
* LaMIT has no overlap.

## Proposed defaults

1. **Nesting is declared per pair, parent over child.** Default when no schema is given: A is a
   parent of C when at least 80 % of A's labelled intervals are a run of C's intervals, both ends
   within the tolerance (measured: 83 to 100 % in every recording; exact match alone would fail
   Buckeye, 54 to 93 %). That finds words over phones in all three corpora, and does not call phones
   a parent of words.
2. **The same instant: 2 ms** (a setting, stored in milliseconds, not scaled by zoom). It takes
   91 to 100 % of the boundaries in every recording (1 ms would leave up to a seventh of Buckeye's
   behind), and past 2 ms the control says it is mostly chance. When two child boundaries are inside
   it (2 cases in about 14000), the nearer one is the match.
3. **A shared boundary moves both ways.** Moving a parent boundary moves the child's boundary at
   that instant, and moving that child boundary moves the parent's. Child boundaries inside the
   parent stay where they are.
4. **Every lane whose boundary matches moves**, siblings included (Buckeye's four word-level lanes).
   All of them are set to exactly the dragged time. A drag preview highlights the boundaries that
   will move.
5. **A near boundary beyond the tolerance does not move,** and the editor says that a boundary a few
   ms away was left (2 to 5 ms is the band where some of them are real, s0102b).
6. **A lane named `X N` is an overflow of lane `X`, not a child.** Boundary linking applies between
   each of them and the lanes beneath, on its own.
7. **Point (landmark) lanes never move** with an interval boundary.
8. **No move may leave an interval shorter than one sample**, in any lane involved; then the whole
   move stops.
9. **Pauses are not special:** the boundary between a word and an empty interval links like any other.

## Found on the way: the converter refuses a word one sample past the audio

`scripts/to-textgrid.py` refused two of the five Buckeye recordings: the last annotation ends at
558.63 s and the WAV at 558.6299375 s, one sample (0.0625 ms at 16 kHz) shorter. The rule "an
annotation after the audio is an error" is right for a real overrun and too strict for one sample of
rounding; it should allow one sample and say so. Not changed here.

## What using `nests`, `siblings` and inference would change (measured 2026-11-26)

The schema reads `nests`, `siblings` and `infer` (W55) but the editor does not use them: it links, for a boundary
moved in one lane, every boundary of another lane (not an overflow of the same base) within `same_instant_ms`.
`scripts/nesting-use.py` (read-only, standard library only) asks what linking only *related* lanes would change. What it counts are **tolerance candidates** (a boundary of another lane within the tolerance), not the editor's links: `linksOf` also drops a candidate when two boundaries of a lane are equally near and when its movement room does not overlap the group's, which the script does not model, so the editor's links are a subset and its totals can only be equal or lower.
Related = one nests the other (at least 80 % of the parent's labelled intervals are a run of the child's, both ends
within 2 ms), or siblings (same number of intervals, at least 80 % of the boundaries shared). Over the corpora here:

| | files | inner boundaries | tolerance candidates | candidates among related lanes | candidates that would not be made |
|---|---|---|---|---|---|
| LaMIT MGDB | 880 | 47125 | 17320 | 16904 | 416 (2.4 %) |
| Buckeye | 1 | 8257 | 24332 | 24332 | 0 |
| TIMIT | 1 | 52 | 30 | 30 | 0 |

* **Tolerance alone links no lanes that should not link.** Every candidate it makes in MGDB is between `words` and
  `LEXI phoneme`, which nest. There is no case, in any of the three corpora, of a link between unrelated lanes. Gating
  links by nesting would solve a problem the data does not show.
* **Per-file inference is not safe as a gate.** It finds `words` over `LEXI phoneme` in 853 of 880 MGDB files and not
  in 27 (3 %), where the share of words that are a run of phonemes is 56 to 78 %: in those files 208 word boundaries
  in each direction link by tolerance and would stop linking altogether, although the lanes do nest. The words that
  do not match are real misalignments, not a different structure: in MGDB 093 (v2), `resti` ends at 0.8974 s and the
  nearest phoneme boundary is 29.4 ms away; `collegamento` ends 16.9 ms from one. Speakers 034, 075, 083, 037, 063, 087
  account for most of them.
* **Buckeye and TIMIT are found as expected:** words over phones, `canonical`, `realized`, `pos` and `words` as siblings
  (100 % of their boundaries shared), and TIMIT's `words 2` as a nester like `words`.

So the measurements argue against making the editor's linking depend on them. They do suggest a use that gating cannot
give: **saying where nested lanes disagree** (a word boundary 17 to 29 ms from every phoneme boundary of its lane),
in the toolbar as the containment rules do ("outside its parent lane"), not forbidden, since a person passes through such
states and some are real elisions.
