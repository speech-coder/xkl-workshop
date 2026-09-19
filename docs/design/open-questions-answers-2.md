# Open questions — answer sheet 2

New questions Q46–Q69, numbered as in `open-issues.md`. Each gives the question, my recommendation, and a slot for your answer. "Agreed" is enough where you accept the recommendation.

Items marked **(decide first)** block work.

## Gateway and storage

- **Q46. All file I/O through the orchestrator.** Browsers and the desktop UI never touch Garage or the disk directly; uploads and downloads are streamed; presigned uploads are withdrawn.
  Recommendation: yes.
  Answer: yes.

- **Q47. Schema reference. (decide first)** A top-level `schema` field with an id like `xkl.annotation/1` (as W8 already does), or the `$schema` URL form? Schemas embedded in the binary, or published as objects by the operator?
  Recommendation: `schema` with short ids; published by the operator, with the starting set built in.
  Answer: yes.

- **Q48. Authorship.** Server records who saved each revision; per-item authorship is derived by comparing revisions, not trusted from the client.
  Recommendation: yes.
  Answer: yes.

- **Q49. History.** Keep every revision of annotations and schemas; cap structural and settings history; do not version volatile view state.
  Answer: yes.

- **Q50. Canonical JSON.** The server rewrites saved JSON into one stable, one-key-per-line form so line numbers and diffs are meaningful.
  Recommendation: yes.
  Answer: yes.  

- **Q57. How `xkl-ws` reads audio in the cloud. (decide first)** Internal short-lived presigned URL to Garage (needs an http(s) reader added to `xkl-ws`), or an internal-only blob route on the orchestrator.
  Recommendation: the presigned URL.
  Answer: yes.  

- **Q60. Catalog.** A rebuildable bbolt catalog in each orchestrator, used for listings and as the change feed for sync.
  Recommendation: yes.
  Answer: yes.

- **Q67. Limits.** Maximum JSON document size, per-user storage quota, maximum upload size, how long deleted data is kept.
  Answer: yes. parameters to be set by the operator in yaml config files.

## Search

- **Q51. Phasing and the search-text format.** Generic extractors first; the client's optional "search text" later, as `text`, optional `path`, and an opaque `locator`. Should a result's locator be able to open a workspace at that instant?
  Recommendation: yes to both.
  Answer: yes to both.

- **Q52. Search tenancy. (decide first)** Every document has an owner taken from its key, and every query is filtered to the verified caller. How should the existing `lamit/…` objects in Garage get an owner?
  Answer: default owner is the operator's Garage account; the operator can reassign ownership to a user by copying the object to a new key under that user's account. 

- **Q53. Finder matching.** Add a case-sensitive form (X-SAMPA needs it); handle terms under three bytes by a path-restricted scan; normalise text to NFC.
  Recommendation: yes to all three.
  Answer: yes to all three. Keep character trigram search, consider single character words as separated by boundary markers, ("a" -> "\ba\b") and normalise to NFC.

- **Q54. Ingest paths.** Gateway pushes on save; the finder's own crawl with a read-only Garage key is the repair path and indexes legacy objects.
  Recommendation: yes.
  Answer: yes. the finder shall also have a cli tool to crawl and index legacy objects.

## Identity and network

- **Q55. Signed identity header. (decide first)** Ed25519, key id, about one-minute lifetime, verified by every service; separate service credentials between services. Should Caddy cache validations briefly (faster, slower revocation, tolerates a short `tiny-auth-ws` outage)?
  Recommendation: signed header yes; no caching at first.
  Answer: yes.

- **Q56. Hostnames and cookies.** App and `/auth/*` on one origin through Caddy (host-only cookie, no CORS); `login.officinavoce.it` kept for embedded widgets using bearer tokens.
  Recommendation: yes.
  Answer: yes.

- **Q66. Desktop loopback hardening.** The local orchestrator requires a per-launch token and checks Host and Origin, so a web page or another local process cannot read or write the user's files.
  Recommendation: yes.
  Answer: yes.

## Desktop and sync

- **Q58. Desktop to cloud.** The desktop UI talks only to the local orchestrator, which relays login, sync and search with the device token in the OS keychain. One desktop profile binds to one account.
  Recommendation: yes.
  Answer: yes.

- **Q59. Sync policy.** Waveforms sync per corpus, off by default; annotations never overwritten (conflicted copy kept); settings and structure keep the newer and the other as a copy; volatile state last-write-wins; triggers are manual, on login, on opening a workspace, and on an interval; deleted items kept for a retention period.
  Answer: yes.

## Annotation model and editing

- **Q61. Packages. (decide first)** Three TypeScript packages in a workspace beside the SPA (`annotation-schema`, `annotation-core`, `annotation-formats`); plain data and pure functions; Zod and JSON Schema must agree, enforced by a shared-fixture test; anything a schema says must be expressible in both. Which Go JSON Schema validator to adopt is for me to propose and you to approve.
  Recommendation: yes.
  Answer: yes.

- **Q62. LaMIT stages.** Import the five TextGrid stages in order as successive revisions of one annotation, minting ids at import and persisting them at once.
  Recommendation: yes.
  Answer: yes. Refer to the document D:\officina\data\lamit\The_LaMIT_database_A_read_speech_corpus.pdf for explanation of the stages.

- **Q63. Points on boundaries.** When a boundary moves, does a point lying exactly on it move too? Does a point exactly on a boundary belong to the interval that starts there (half-open `[start, end)`)?
  Recommendation: points do not move with boundaries unless selected together; half-open.
  Answer: Yes. agreed.

- **Q64. Annotation grammar.** What should it cover (for example syllable structure over phonemes)? Proposed: only an extension point for now.
  Answer: Containment for now: e.g. landmarks are inside phonemes, and phonemes are inside syllables and words. 

- **Q65. Local draft buffer.** Keep unsaved edits in the browser across a crash or reload and offer to restore; never synced; not a save.
  Recommendation: yes.
  Answer yes.

## Operations and legal

- **Q68. Privacy.** Voice recordings and email addresses are personal data under EU rules. What consent must be recorded and enforced, how long is data kept, and how is erasure done across Garage objects, history, the search index and backups?
  Answer: keep these parameters in a config file, and let the operator set them. The operator must be able to delete all data for a user, including Garage objects, history, search index entries, and backups. Add consent forms to the login flow, and record consent in the user profile.

- **Q69. Repositories.** `tiny-auth-ws` and `tiny-finder` in separate repositories, each with its own Docker image; a small shared Go module for verifying the identity token.
  Recommendation: yes.
  Answer: yes, keep naming consistent with the other repos, e.g. `tiny-auth-ws` and `tiny-finder-ws`. (-ws: web service, -cli: command line interface, -ui: user interface, -lib: library, -test: test suite)

-- **Q18. Mockup.** See /home/giovanni/xkl/mockup-cards.html
