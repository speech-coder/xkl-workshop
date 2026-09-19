# Design 06 — tiny-finder-ws: the search service

*Specification, and review of your `tiny-finder-sketch.go`. Own repository and Docker image (Q69), Go with a bbolt trigram index, sibling of the Garage stack. Search is a derived, rebuildable index of the store (W11's principle survives).*

## What it must do (from your answers)

- Return a **list of matches with line context** inside JSON objects.
- Search other artifacts too: markdown, YAML, plain text, and **Praat and other text-annotation files**.
- Take a "search text" from the client, with a clear but not over-specific format.
- Serve parameter names, workspace names, waveform file names, tier and point labels, and transcriptions (Q29).
- Be per-user: a user must only ever see their own objects.

## Two ingest channels, introduced in phases (Q51)

**Phase 1: generic extractors, no client involvement.** The finder reads each stored object and flattens it to lines, as in your sketch: one entry per JSON leaf with its path, one per line for plain text, one per `text =`/`name =` line for TextGrid. This alone satisfies line context in JSON, markdown, YAML, text and legacy TextGrids (including the 1,200 LaMIT files already in Garage), with no format knowledge beyond "how to flatten a file". It is domain-agnostic.

**Phase 2: an optional client "search text" (projection).** A flattened leaf search cannot find a phrase that spans several annotations (the transcription "il gatto della vicina" is four separate interval labels) and cannot give the client a precise place to jump to. The client knows both. So the save envelope (04) may carry a small projection that the finder indexes as a **virtual document** attached to the object.

The projection format is kept generic on purpose, the same shape as the sketch's `Field`:

| Field | Meaning |
|---|---|
| `text` | the searchable string (required) |
| `path` | an optional label for the kind of text, usable in the query grammar (for example `transcript` or `tier.words`) |
| `locator` | optional **opaque JSON** that the finder stores and returns verbatim; the client defines it (for example tier id, annotation id, start sample) so a result can open a workspace at that instant (decided, Q51; see 09 for the deep link, and Q71 for a hit whose recording is in no workspace) |

Version tag `xkl.search/1`. Limits on number of fields and total size, enforced by the gateway. The finder never interprets `locator`; that is what keeps it agnostic. If the format later proves too specific, only phase 2 changes.

## API (logical)

| Route | Caller | Notes |
|---|---|---|
| Search | browser through Caddy, identity verified | Query, optional corpus/path prefix, limit, context lines, snippets per document, cursor. **Always filtered to the verified user's root** |
| Put document | orchestrator only (service credential) | Owner, path, revision, content or "fetch it", optional projection |
| Delete document | orchestrator only | |
| Reindex (full or incremental) | operator only | Crawl: list the bucket, compare ETags, re-extract changed objects |
| Status | operator | Index statistics and job progress |

Not routed by Caddy: every write route. The sketch's "bearer token plus allowed IP range" is replaced by the service credential from 02.

## Result format

For each matching document: path, revision, score, and snippets. A snippet carries: line number in the stored file, the flattened path (`tiers[*].intervals[*].label`), the matching text, **before and after context lines** (neighbouring leaves in document order, which for a JSON annotation are the sibling fields start, end, label), the **match ranges** within the line so the UI can highlight, an optional human `ref` for text formats (tier, interval, time for a TextGrid), and the projection's `locator` when the hit came from phase 2.

Line numbers are meaningful for JSON because the gateway stores a canonical, one-key-per-line form (04, Q50). A legacy or foreign file is searched as found.

## Review of the sketch

The sketch is a good, narrow base: the locked query grammar, a registry of extractors, a trigram posting-list index with compressed stored text, a crawl with ETag diff, a ripgrep-style CLI. These are the gaps between it and this design, in order of consequence:

1. **No tenancy (decided, Q52).** `/search` is open to the mesh and results are not scoped. Documents need an **owner**, taken from the key (`users/<id>/…`, 02) and set by the gateway, and every query must be filtered by the verified caller. Without this one user could read another's transcripts through the index even if the store is locked down. **Keys outside `users/` belong to the operator** (the existing `lamit/…` objects are of this kind). The operator can reassign an object by **copying** it to a key under the user's root; both copies are then indexed under their own owners, and the operator removes the original when finished.
2. **Short terms (decided, Q53).** Trigram lookup needs three bytes, yet phoneme and landmark labels are one or two characters (`a`, `n`, `G`, `V`, `Nc`). Decision: keep character-trigram search and index every **field value and every word within it between boundary markers**, so the term `a` is looked up as the three-character gram `\ba\b`. This makes short terms work, with one stated consequence: a term under three characters matches **whole tokens only** (the label `a`, the word `a`), not any `a` inside `bianco`, whereas three characters or more keep the grammar's substring rule (R4). This suits label search, which is what short terms are for. Boundary markers apply at the start and end of each value and at word breaks. The grammar text must say so; this is recorded as **grammar v1.1** (decided, Q72).
3. **Case-insensitive only.** X-SAMPA is case-sensitive (`S` is not `s`), IPA has case pairs, and landmark labels distinguish `G` from `g`. Decision: add a case-sensitive form to the grammar (Q53). Decided syntax (Q72): a value that begins with `=` is matched case-sensitively, so `label:=S`. Indexing stays case-folded for candidate lookup, with exact case confirmed in the precision pass.
4. **Unicode normalisation.** IPA uses combining diacritics, so `ã` can be one character or two. Normalise to one form (NFC) at index and query time, or the same symbol will not match itself. Byte trigrams are fine once text is normalised.
5. **JSON line numbers.** A decoded tree has no line numbers. The extractor must walk the token stream and compute lines from byte offsets to deliver the "line N" the result format promises.
6. **Query paths are restricted to letters, digits, `_`, `-`.** That works only if annotation keys are fixed identifiers, not data (a tier named "LEXI phoneme" is a *value* of a `name` field, never a key). A design rule for the annotation schema (07).
7. **What to index.** Only the head revision of each object. Exclude history, blobs and derived caches. Waveform file names are indexed from listings, not content.
8. **Ingest paths (decided, Q54).** The gateway pushes on save (primary). The finder's own crawl, with a read-only Garage key, is the repair path and the way to index objects that predate the gateway (LaMIT). The crawl must set the owner from the key (operator for keys outside `users/`). Both run from the service and from the command-line tool `tiny-finder-cli`, which crawls and indexes legacy objects on demand (the sketch's `finderctl`).
9. **Privacy of the index.** It holds a compressed copy of user text. It belongs inside the same trust boundary, on an encrypted volume, and erasure must remove index entries too (Q68).
10. **Grammar gaps worth deciding now:** a path-only query (`lpc_order:` is an error under R8) means "which documents mention this parameter" needs the bare-term route; no phrase search without quotes is intended and fine; no boolean OR. Keep v1 as locked.
11. **Smaller:** `Candidates` path filtering and `refOf` are unimplemented; ranking is only trigram coverage; result pagination; per-user rate limits and a maximum indexed size per document.

## Testing

Grammar tests (already table-driven in your build order); extractor round-trip tests on the corpus files; a **cross-user isolation** test (two owners, same words, never mixed) that is first shown to fail against an unscoped build; short-term, case and NFC/NFD tests with real IPA; repair-crawl equals push-indexing; delete and re-index leave no orphan postings.

## Open points

Decided: grammar v1.1 (Q72) adds whole-token matching under three characters and `=` for case-sensitive terms; a hit whose recording is in no workspace opens in a scratch "Search Results" workspace (Q71); erasure from the index follows the ledger approach (Q74, see 11).
