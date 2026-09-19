# Open questions — answer sheet 4

The questions that remain after answers 1 to 3, numbered as in `open-issues.md`. Each gives the question, my recommendation and a slot for your answer. "Agreed" is enough where you accept the recommendation. The design for the new comparison feature is `12-annotation-compare.md`.

- **Q78. What does "one" mean in the card answer?** You wrote that if the user chooses 1, the view defaults to exactly the current single-page design. Two readings:
  (a) one **card**: a workspace with a single card shows today's page;
  (b) one **column**: each card spans the full width and shows today's page, however many cards there are (stacked).
  My design covers both: a card as wide as one column shows today's layout, and narrower cards reflow by their own width. Which did you mean, or both?
  Recommendation: both, as described.
  Answer: both, as described.

- **Q79. Annotation variants.** To compare two annotators or an aligner against a manual annotation, a recording needs more than one annotation document. Proposal: a recording may have several documents, each with a variant label in its header (for example `manual-A`, `aligner-X`) and in its file name; one is marked primary for display and search; any two can be compared; each has its own revision history.
  Recommendation: yes.
  Answer yes.

- **Q80. Tolerance and summary measures.** Boundary matching needs a tolerance window, a user setting that can also be set per workspace. The summary shows counts per kind of difference, label agreement, the mean and median absolute boundary shift, and the share of boundaries within several thresholds. What default tolerance, and which thresholds should the summary show (for example 10, 20 and 50 ms)?
  Recommendation: default 20 ms; thresholds 10, 20 and 50 ms.
  Answer: default 10 ms, that can be overridden by the user. It can be as short as 1 ms, or as long as 100 ms. The summary should show thresholds 10, 20 and 50 ms.

- **Q81. Where does comparison live?** As a mode of the annotation tracks inside a card, beside view and edit, using the card's own timeline, or as a separate card kind.
  Recommendation: a mode of the tracks, since it needs the same timeline and the cursor and keys of the card.
  Answer: a mode of the tracks, as recommended.

- **Q82. Default backup retention** for the operator configuration (Q74 chose the erasure-ledger approach; the maximum backup age is an operator parameter). I suggest 30 days as the shipped default.
  Answer Agreed.
