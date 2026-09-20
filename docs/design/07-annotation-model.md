# Design 07 — The native annotation model

*Q45: an original data model, native and unique source of truth for text annotation, richer than Praat (authorship, versioning, schema references, nesting and containment rules, alphabets, grammar). Implemented as client-side TypeScript, validated with Zod, serialised as JSON Schema; the server only stores and structurally validates.*

## Packages

Framework-free TypeScript packages in a workspace beside the SPA (Q61), runnable in the browser, in Node (batch validation, CI) and inside an anywidget bundle for Marimo (W17):

| Package | Contents |
|---|---|
| `annotation-schema` | Zod definitions of every document type; generation of the JSON Schema files published to the registry (04); schema ids and versions |
| `annotation-core` | Pure functions: edit operations and their inverses, selection and stepping, boundary linking, validation against a corpus schema, report generation. No DOM, no I/O |
| `annotation-formats` | Importers and exporters behind one adapter interface: Praat TextGrid first, then TIMIT and LaBB-CAT later |

The Svelte components (08) are the only consumers that touch the DOM. The existing display-only TextGrid reader in the Go orchestrator becomes obsolete once the TypeScript importer exists.

**Go-side validator (Q73, decided).** The gateway uses `santhosh-tekuri/jsonschema` v6, chosen over `google/jsonschema-go` after a test on one schema with a cross-document reference and a deliberately bad document. The first reported all eight problems, each with its instance location as a JSON pointer, which is what the 422 response needs; the second stopped at the first failure and named the schema path, not the instance path. Also in its favour: it supports drafts 4 to 2020-12 including format assertions, is Apache-2.0 licensed with one extra dependency (`golang.org/x/text`), and had a release in June 2026. The Google library has no dependencies, is MIT licensed, v0.4.3 from April 2026, and ignores `format`. Either would suit the structural check if the multi-error output were not needed. Re-run the same test against the Zod-generated fixtures when the schema package exists, since that is the real equivalence gate.

**Style (Q61).** Serialisable data plus pure functions, in the manner of the existing `Timeline` kernel, rather than classes with hidden state. "TypeScript classes" are fine where behaviour belongs to a type, but the stored form is always plain data validated by Zod. Rule: anything in a schema must be expressible in **both** Zod and JSON Schema, because the Go gateway validates with the JSON Schema. A test ships the same fixtures through both validators and fails on any disagreement. Constraints JSON Schema cannot express (containment, tiling, alphabets) are **rules**, not schema, and run in `annotation-core`.

## Document types

All carry a top-level schema reference (`xkl.<type>/<n>`, Q47). Fixed-name keys only: no data-dependent keys, so search paths stay valid (06).

**`xkl.annotation/1`** (one per recording, `<name>.annot.json`):
- **Header**: document id (UUIDv7); recording reference (name, content hash, sample rate, total samples); reference to the **annotation schema** (id and revision it was last validated against); language; free notes.
- **Tiers** (an ordered list): id (UUIDv7), name, **kind** (`interval` or `point`), optional parent tier id (the nesting hierarchy), optional alphabet id.
- **Interval item**: id, start sample, end sample, label, optional extra attributes. **Point item**: id, sample, label, optional attributes.
- **Time** is integer samples at the recording's own sample rate (W7, Q36); seconds exist only in exported formats.
- **Server-set provenance block** (04): who saved it, when, revision, content hash. Reserved name, stripped and rewritten by the server.
- **Per-item authorship** is not stored as trusted fields; blame is derived from revisions (Q48).

**`xkl.annotation-schema/1`** (per corpus, `annotation-schema.json`):
- **Alphabets**: id, name, **encoding** (`ipa`, `xsampa`, `words`, `free`; a corpus uses IPA or X-SAMPA, never both, Q39), symbols (symbol, optional name and category), and whether matching is case-sensitive.
- **Tier templates**: name, kind, alphabet, parent template. These define the hierarchy: landmark ⊂ phoneme ⊂ syllable ⊂ word ⊂ phrase.
- **Rules**: id, type, severity (`off`, `warn`, `enforce`), parameters. **Containment is the grammar for now** (Q64): landmarks inside phonemes, phonemes inside syllables and words, along the tier hierarchy declared by the tier templates. Alongside it: **alphabet membership**, **tiling** (interval tiers have no gaps or overlaps, always on) and **ordering**. Further rule types, including sequence grammars such as syllable structure, register through an extension point and are not designed yet.
- **Containment tolerance is exact** (Q35). A point lying exactly on a boundary uses **half-open intervals** `[start, end)`, as W33 does for reading a label under the cursor. A point does **not** move with a boundary it lies on, unless it is selected together with it (decided, Q63).
- **Tier roles and relations.** The LaMIT convention pairs a *prediction* tier with a *modifications* tier (landmarks `LM` and `LMmods`, vowel place `VGplace` and `VGmods`). The schema can declare a tier's **role** (`manual`, `predicted`, `modification`) and a **relation** (`modifies` another tier), so tools can show a prediction beside its corrections. Alphabets need not be closed: the modification tiers hold free notes (`double burst?`, `Sc+x`), so such tiers use an alphabet rule at `warn`, never `enforce`.

**`xkl.recording-meta/1`**: speaker, licence, consent, retention (W8), now JSON instead of YAML.

## Schema learning, "on the fly" (from the earlier design, kept)

As the user annotates, `annotation-core` observes labels and nesting and **proposes** alphabet additions and rules ("`ʃ` is not in the Phone alphabet, add it?"). Rules start at `warn`; the user promotes them to `enforce`. A first schema can be bootstrapped from imported TextGrids. Because the model runs entirely in the client, this needs no server round-trip.

## Validation: who checks what

| Layer | Checks | Authority |
|---|---|---|
| Client (`annotation-core`) | Everything: structure, alphabets, containment, tiling, ordering | Immediate feedback; the user can validate a whole recording in the browser |
| Gateway (04) | Structure only, against the JSON Schema the object names | The only thing the server enforces |
| Batch tool (Node) | The same code as the client over a whole corpus | CI and audit |

Semantic rules are therefore **advisory at the server**: a different client can store a document that violates containment. Each save records the schema revision it was checked against and the client's report summary, so such documents are findable. This is the cost of a server that does not know the domain, and it is the trade you chose.

## Import and export

Adapters implement one contract: `import(bytes) → document + report`, `export(document) → bytes`, with the extensions they handle.

**TextGrid import.** Interval tier → interval tier; point tier ("TextTier") → point tier; seconds converted to samples at the recording's native rate, snapped to the sample grid. Ids are **minted at import** and persisted immediately, so the corpus is never stuck with accidental ones (the O1 concern). Tier order and names are kept. Unknown content is reported, not dropped silently.

**TextGrid export** is on demand: samples back to seconds with enough digits to land on the same sample; hierarchy and ids are lost by design; an export is a snapshot and is never read back automatically. A re-import of a file edited in Praat matches existing ids by tier, start, end, then label, and reports what is new, changed or gone (Q40).

Semantic round-trip (import then export then import gives the same document) is the gate; byte-identical rewriting, which mattered when TextGrid was the file of record, no longer applies.

## Testing

Schema equivalence test (Zod and JSON Schema agree on a shared fixture set); property tests for every operation and its inverse; import of every TextGrid in the corpus; sample-grid round-trip at 10, 16 and 44.1 kHz; each rule shown to fail against a deliberately broken rule.

## As built in step A2

The `annotation-schema` package (`packages/annotation-schema/`) implements the three document types above. Where the build made a choice the design left open, it is recorded in that package's README under "Choices made here, for review": the reserved `_provenance` block, the `$id` base, attributes as key/value pairs, `symbol_encoding` stated once per corpus, alphabets carrying `closed` and `case_sensitive`, tiling being implicit, extension rules named `x-...`. The other two packages (`annotation-core`, `annotation-formats`) are later steps.

## Open points

Annotation variants (Q79, decided): a recording may hold several annotation documents, each with a variant label in its header and file name (for example `manual-A`, `aligner-X`), one marked primary for display and search; see 12. The Go JSON Schema validator is decided: `santhosh-tekuri/jsonschema` v6 (Q73, below).
