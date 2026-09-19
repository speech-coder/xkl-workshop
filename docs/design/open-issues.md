# Open design issues, version 3

Questions Q1–Q45 are answered in `open-questions-answers.md` and Q46–Q69 in `open-questions-answers-2.md`. This file lists **what those answers settled, what the new architecture made obsolete, and what is still open**. The open ones are answered in `open-questions-answers-3.md`.

## Settled by your answers (and where it landed)

| Question | Outcome | Where |
|---|---|---|
| Q1–Q3 | Reuse an existing hue or neutral ink for "m"; keep `xkl.theme`; product name mxklab, engine name xkl, storage keys and code unchanged | 01 |
| Q7 | Real Mailpit plus an in-process fake; Resend in production | 03 |
| Q10, Q44 | Desktop is local-first and single-user, `~/.mxklab`; no auth or search service on the desktop; optional cloud login relays through the local orchestrator | 02, 05 |
| Q11 | A loud config switch, default off, bypasses login for development and tests. Separately, the desktop is single-user by design (Q44), with no login at all. Decided: the bypass is optional in dev and test, and lives in `tiny-auth-ws` | 02, 03 |
| Q12 | Allow-list sign-up | 03 |
| Q13–Q17 | Device token cookie plus bearer; fixed 30 days; code and link together; last page per device; abuse limits as proposed | 03 |
| Q18 | Optional time linking wanted; your card-grid mock-up is incorporated (responsive flex grid, columns follow card count) | 09 |
| Q19–Q21, Q25 | Route names, deep-linkable panels, one active card (the card limit is Q70), deletion semantics | 09 |
| Q22 | Debounced save, revisions, ask on conflict — now split between structural and volatile state | 04, 09 |
| Q26–Q30 | Settings schema derived live; override rules; nothing persists implicitly; searched fields; theme boot cache | 10, 06 |
| Q31 | **Native JSON is the file of record; TextGrid on demand only** | 07 |
| Q32 | Resolved by Q45, then refined after reading the LaMIT paper: see Q76 | 07 |
| Q33 | "Text tier" means the transcription | 07 |
| Q34, Q35, Q36, Q37, Q39, Q40 | Coincident boundaries move together, refuse collapse; exact containment; samples at native rate; explicit save with undo; IPA or X-SAMPA per corpus; id re-matching on re-import | 07, 08 |
| Q38, Q41 | Authenticated users view and edit annotations, record and upload; only the operator registers services | 04 |
| Q42 | CI deferred; run services and Playwright locally | — |
| Q43 | New W numbers once the designs are approved | 00 |

## Obsolete with the new architecture

- **Q4** (two databases), **Q5** (`database/sql` and driver), **Q9** (SQLite to Postgres): no SQL remains. Auth and search keep their own bbolt files; user documents are JSON objects.
- **Q6** is re-scoped to values in bbolt (email, IP, device label, event detail) with an admin audit path.
- **Q8** single-owner corpora stands; it now also drives the key layout and search scoping.
- **Q23** is answered by the gateway design: uploads and downloads go through the orchestrator (W16 superseded).

## Settled by Q46–Q69

| Question | Outcome | Where |
|---|---|---|
| Q46 | The orchestrator mediates all file I/O, streaming; presigned browser uploads withdrawn | 04 |
| Q47 | `schema` field with short ids (`xkl.annotation/1`); schemas published by the operator, starting set built in | 04 |
| Q48 | Authorship recorded by the server per revision; per-item blame derived | 04 |
| Q49 | Keep all revisions of annotations and schemas; cap structure and settings history; volatile state not versioned | 04, 09 |
| Q50 | Server rewrites saved JSON to a canonical one-key-per-line form | 04 |
| Q51 | Generic extractors first, then the client "search text" (`text`, `path`, opaque `locator`); a locator opens a workspace at that instant | 06, 09 |
| Q52 | Operator owns everything outside `users/` (the `lamit/…` objects); reassigning is a copy under the user's root | 02, 06 |
| Q53 | Case-sensitive form, boundary markers for short terms (whole-token semantics), NFC | 06 |
| Q54 | Gateway push, plus a finder crawl and a CLI for legacy objects | 06 |
| Q55, Q56, Q66 | Signed header, no validation caching at first; one origin with `/auth/*`; loopback token and Host/Origin checks | 02 |
| Q57 | Short-lived internal presigned URL; **needs an http(s) reader in `xkl-ws`** | 02, 00 |
| Q58, Q59 | Desktop relays through the local orchestrator; sync policy as proposed | 05 |
| Q60 | Rebuildable bbolt catalog in each orchestrator | 04 |
| Q61 | Three TypeScript packages; plain data and pure functions; Zod and JSON Schema must agree | 07 |
| Q62 | Import the LaMIT TextGrid files into one annotation, refined after reading the paper (Q76) | 07 |
| Q64 | Grammar for now is **containment** (landmarks in phonemes, phonemes in syllables and words); other grammars later | 07 |
| Q65 | Local draft buffer for unsaved edits | 08 |
| Q67 | All limits are operator parameters in YAML | 04 |
| Q68 | Operator-set parameters; erasure across everything including backups; consent in the login flow | 11 |
| Q69 | Separate repositories named by the `-ws/-cli/-ui/-lib/-test` rule | 00 |

## Settled by Q63–Q77

| Question | Outcome | Where |
|---|---|---|
| Q63 | A point does not move with a boundary unless selected with it; a point on a boundary belongs to the interval that starts there | 07, 08 |
| Q70 | One kind of card (a waveform display) with user-chosen tracks per card; limit 8; the user chooses the column count; one full-width card is exactly today's page | 09 |
| Q71 | A search hit with no workspace opens in a scratch workspace named "Search Results", which can be renamed and saved | 09, 06 |
| Q72 | Finder grammar v1.1: whole-token matching under three characters; `=` for case-sensitive | 06 |
| Q73 | Validator: `santhosh-tekuri/jsonschema` v6, after comparing it with `google/jsonschema-go` on a test schema | 07 |
| Q74 | Erasure from backups by bounded retention plus an erasure ledger replayed on restore | 11 |
| Q75 | Two kinds of consent; texts and versions in operator YAML; decline ends login; withdrawal flags the account and offers erasure | 11 |
| Q76 | LaMIT import as proposed; **plus a new feature request: comparing annotations** | 07, 12 |
| Q77 | Repository names as listed | 00 |

## Settled by Q78–Q82

| Question | Outcome | Where |
|---|---|---|
| Q78 | A workspace with one card, and any card as wide as one column, shows today's page; narrower cards reflow by their own width | 09 |
| Q79 | Several annotation documents per recording, distinguished by a variant label, one marked primary | 07, 12 |
| Q80 | Comparison tolerance default 10 ms, user-settable from 1 to 100 ms; summary thresholds 10, 20, 50 ms | 12 |
| Q81 | Comparison is a mode of the annotation tracks in a card | 12 |
| Q82 | Default backup retention 30 days, an operator parameter | 11 |

## Still open

**Nothing is open.** All questions Q1–Q82 have an answer. The designs in this folder are ready for you to review as a whole.

Suggested next steps, each needing your go-ahead:
1. Record the decisions in `decisions.md` as new W numbers, with the amendments to W3, W8, W9, W10, W11, W12, W16, W17 and W21 stated (agreed in Q43).
2. Start the first build step: the shared TypeScript schema package and the registry of schemas.
3. Commit the `docs/design/` folder.
