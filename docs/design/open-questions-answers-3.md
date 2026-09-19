# Open questions — answer sheet 3

The questions that remain after answers 1 and 2, numbered as in `open-issues.md`. Each gives the question, my recommendation and a slot for your answer. "Agreed" is enough where you accept the recommendation.

- **Q63. Points on boundaries (please restate).** Your earlier answer was "Yes. agreed.", but my recommendation was the opposite of "yes" for the first half. Two separate questions:
  (a) When a boundary moves, does a point lying exactly on it move too? My recommendation: no, unless the point is selected together with the boundary.
  (b) Does a point lying exactly on a boundary belong to the interval that **starts** there (half-open `[start, end)`)? My recommendation: yes.
  Answer (a): no, unless the point is selected together with the boundary.
  Answer (b): yes.

- **Q70. Card kinds and card limit.** Your mock-up is a responsive grid of cards (columns follow the card count: 1, 2, 2, 3, 4 for 1, 2, 4, 6, 8 cards), each card a spectrum panel above a detail panel. The present page's waveform, spectrogram, energy, F0 and tier lanes are time axes that need the full width.
  (a) A workspace holds two kinds of card: a **waveform card** (the multi-lane time view, able to span all columns) and a **spectrum card** (as in the mock-up). Agree?
  (b) A spectrum card can have its own recording and instant, or follow the cursor of a waveform card in the same workspace. Agree?
  (c) The user can override the automatic column count (1 to 4). Agree?
  (d) Card limit per workspace: Q21 said 6, the mock-up shows 8. Which number?
  Recommendation: yes to (a), (b), (c); a limit of 8 since the mock-up shows it, with visible-only fetching.
  Answer: (a) the user shall be able to choose what track is displayed in each card (e.g. waveform only, waveform and spectral slice, waveform and pitch contour, waveform and spectrogram track, etc...) 
  (b) all the visible tracks in one card work exactly as they do now in a single page design. They are in sync with the waveform within the same card. 
  (c) yes, the user can choose the number of columns.
  (d) 8. and if the user chooses 1, we default the view to exacly what is in the current single page design. 
 
- **Q71. Search hit in a recording that is in no workspace.** A search result's locator should open a workspace at that instant (Q51), but the recording may belong to no workspace. Add it to the current workspace as a new card, open it in a temporary "scratch" workspace that is not saved unless the user keeps it, or ask each time?
  Recommendation: add to the current workspace if one is open, otherwise a scratch workspace.
  Answer: agreed. We can call the scratch workspace "Search Results" that the user can rename and save if they want to keep it.

- **Q72. Finder grammar additions.** The query grammar is locked at v1. Two additions are needed:
  (a) Terms shorter than three characters match **whole tokens only** (the label `a`, the word `a`), because of the boundary-marker approach you chose in Q53. Terms of three or more characters keep substring matching.
  (b) A value starting with `=` is matched **case-sensitively**, for example `label:=S`.
  Recommendation: yes to both, recorded as grammar v1.1.
  Answer: yes to both.


- **Q73. Go JSON Schema validator.** You asked me to propose. Candidate: `santhosh-tekuri/jsonschema`, a pure-Go validator (no C toolchain, which suits the desktop sidecar) that supports the current JSON Schema drafts including 2020-12, which Zod can emit. I have not verified its present maintenance status, licence or API stability in this session; I would check those before you approve, and run it against the shared Zod fixtures as the first test. Alternatives exist but are older.
  Recommendation: shortlist this one, verify, then decide.
  Answer: compare with https://github.com/google/jsonschema-go and then decide which one to use.

- **Q74. Backups and erasure.** Options: (A) backups expire after a maximum age and a ledger of erased users is replayed on every restore, so erased data is gone from live systems at once and from all backups within the retention limit; (B) per-user encryption keys, so deleting the key makes every copy unreadable; (C) rewrite every backup on each erasure.
  Recommendation: A, with a short backup retention that the privacy notice states.
  What maximum backup age would you set?
  Answer A. 

- **Q75. Consent.**
  (a) Confirm the two kinds: consent of the account holder to the service terms and privacy notice (recorded at login), and consent of the recorded person (recorded in each recording's metadata).
  (b) Texts and their versions are operator YAML; a new version asks again at the next login.
  (c) Declining ends the login with no account created.
  (d) What should withdrawal of consent do: only stop future processing, or also trigger the full erasure of that user?
  Recommendation: yes to (a) to (c); for (d), withdrawal flags the account and offers erasure, which the operator performs.
  Answer: yes to (a) to (c); for (d), withdrawal flags the account and offers erasure, which the operator performs.


- **Q77. Repository names.** Confirm the list in `00-plan.md`: `tiny-auth-ws`, `tiny-auth-lib` (Go library verifying the signed identity), `tiny-auth-ui` (the embeddable login card), `tiny-auth-cli` (admin and erasure), `tiny-finder-ws`, `tiny-finder-cli` (crawl and legacy indexing). The annotation TypeScript packages stay inside `xkl-workshop` for now.
  Recommendation: yes.
  Answer yes.
