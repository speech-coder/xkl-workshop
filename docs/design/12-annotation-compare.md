# Design 12 — Comparing annotations

*A new feature request from your answer to Q76: let the user select two annotation tiers for the same waveform and see the differences highlighted in one card. Uses: two manual annotations of one recording; a forced alignment against a manual one; two forced alignments; and the prediction against the adjusted tier in the LaMIT data (`predLM` against `LM`).*

## What can be compared

Two **sources**, both for the same waveform, each naming a tier:

| Pair | Example | Where the sources come from |
|---|---|---|
| Two tiers in one annotation | `LM` and `LMmods` | One document |
| One tier at two revisions | `words` at the first import and at head | The gateway's revision history (04) |
| Two annotation documents for the same recording | annotator A and annotator B; a forced alignment and a manual one | Two documents, which needs the *variants* model below (Q79) |
| A foreign file against the native one | a Praat TextGrid from another annotator, before import | The importer (07) run in memory, nothing saved |

Both sources use the recording's sample grid (W7), so there is no time conversion. A TextGrid compared before import has already been snapped to that grid.

## What the user sees

Comparison is a **mode of the annotation tracks** (decided, Q81), beside view and edit (08), and shows in the same card, on the same timeline (W6):

- The two tiers are drawn one above the other, labelled with their sources.
- **Differences are highlighted by both colour and shape**, never colour alone (accessibility, and the theme tests of W28 apply: the difference colours are theme tokens defined in all themes):
  - *unchanged*: drawn plain;
  - *label changed*: same extent, marked label;
  - *boundary moved*: a connector between the two boundaries, with its length proportional to the shift, and the shift in samples and milliseconds on hover and in the readout;
  - *added* / *removed*: hatched, present in one tier only;
  - *split* / *merged*: one item in one tier against several in the other, grouped by a bracket.
- A **summary strip** gives the totals and the agreement figures below.
- **Step to the next or previous difference** with keys, using the same rule as tier stepping (W33): strictly greater, null at the ends, buttons disabled at the ends. The spectrum caption names the differing item, as for stepping.
- The cursor readout shows both labels and the shift under the cursor.
- A short list of differences, sortable by size of shift, for working through them in order.

Comparison is **read-only**. Accepting one source's boundary or label into the other is an edit and belongs to edit mode (a possible later action: "take B's boundary"). Because everything runs in the client (Q45), no server involvement is needed beyond loading the two sources.

## How differences are found

Implemented in `annotation-core` as pure functions, so it runs in the browser and in Node (07). Ids **cannot** be relied on: the LaMIT landmark tier was regenerated, and two annotators or aligners never share ids. Matching is therefore geometric and by label:

- **Point tiers.** Pair each mark in one tier with the nearest unmatched mark in the other within a tolerance window; paired marks differ by shift and by label; unmatched marks are added or removed.
- **Interval tiers.** Align the two sequences of intervals by overlap, scoring overlap and label equality, with a standard sequence-alignment method, so that insertions, deletions, splits and merges are recognised instead of being shown as a cascade of moved boundaries. A boundary is matched to the nearest boundary within the tolerance.
- When both sources come from one lineage with shared ids (two revisions of one document), ids give an exact match first and geometry only fills the remainder.

Report contents: per-item classification, the list of shifts, and summary figures: counts per class, label agreement, mean and median absolute boundary shift, and the share of boundaries within tolerance thresholds. Boundary agreement within a fixed window is the usual measure for comparing a forced alignment with a manual one, so the **tolerance is a user setting** (and a workspace setting, 10). **Decided (Q80):** the default is **10 ms**, the user can set anything from **1 ms to 100 ms**, and the summary always shows the share of boundaries within **10, 20 and 50 ms**. The tolerance is converted to samples at the recording's rate.

## Data model consequence: annotation variants (Q79)

The present model has one annotation document per recording (`<name>.annot.json`). Comparing two annotators or an aligner against a manual annotation needs more than one document for the same recording. **Decided (Q79).** A recording may have several annotation documents distinguished by a **variant label** in the header (for example `manual-A`, `aligner-X`), stored beside each other with the variant in the file name. One is marked the **primary** for display and search; comparison can pick any two. Revisions of each variant work as before. Search and sync treat each variant as an ordinary object. This is a small, additive change to 07, not a redesign.

## Performance and limits

A recording has hundreds of items per tier, so matching is instantaneous. The practical limit is the display: ten tiers per source are drawn as the tier stack does now, scrolling inside a viewport-sized region (W33), with the compared pair pinned at the top.

## Batch use (later)

The same functions run in Node, so a corpus-wide evaluation (a forced aligner against the manual annotations over 800 sentences) can be a command-line job writing the summary figures to JSON. Not scheduled.

## Testing

Table-driven tests for each class of difference, including splits, merges and a regenerated tier with no shared ids; property tests (comparing a tier with itself gives all *unchanged*; comparing A with B and B with A gives mirrored results; shifting every boundary by a constant gives that shift for every pair); a test that fails if a difference class is distinguished by colour alone; each matching rule shown to fail against a deliberately broken version.

## Suggested slicing

1. Diff functions and report, in the package, with tests. 2. Compare mode for two tiers of one document, with highlights and stepping. 3. Revision comparison through history. 4. Variants and cross-document comparison. 5. Batch evaluation.

## Open points

All decided (Q79 variants, Q80 tolerance and thresholds, Q81 a mode of the tracks).
