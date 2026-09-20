# Design 04 — The storage gateway (in the orchestrator)

*The one component through which every user file is read and written, in both deployments. It is where authorship, versioning, structural validation and index triggering happen. Resolves Q23 and supersedes W16.*

## Principles

1. **One door.** Browsers never reach Garage. The desktop UI never touches `~/.mxklab` directly. Both go through the same API, which is why one code path serves both modes.
2. **Two kinds of object.** **JSON objects** carry a schema reference and are validated, versioned and indexed. **Blobs** (waveforms and other opaque files) are streamed, size-limited and hashed, not parsed.
3. **The server does not know what an annotation is.** It knows that an object names a schema, that the schema is published, and that the object satisfies it. Domain rules (containment, alphabets) belong to the client packages (07).
4. **The store is a plug-in.** A `Store` interface has two implementations, local folder and S3 (built from the existing `s3-go-client`). Everything above it is identical.

## JSON-object API (logical)

All paths are relative to the caller's root (02); the server prepends the verified user id.

| Operation | Behaviour |
|---|---|
| Read object | Returns the document, its revision, its content hash, and the server-set provenance |
| Write object | Body is an **envelope**: the document, the revision it was based on, and an optional search projection (06). See below |
| Delete | Soft delete: becomes a tombstone, the last revision stays in history |
| List | Names, revisions, sizes, change times, from the catalog, with a cursor |
| History | Revisions of one object with their provenance; restore writes a **new** revision containing old content, never rewrites history |
| Validate | Dry-run of a write, returning every problem |
| Schemas | Read a published schema by id |

The API shape (an envelope) is not the file shape (the plain document). What lands in Garage or on disk is just the document plus the server's provenance block, readable by any tool.

### "I am this object; validate me against this schema"

Every JSON document carries a top-level **schema reference** named `schema`, with a short id in the form already used by W8 (`xkl.tiers/1`), now e.g. `xkl.annotation/1` (decided, Q47). Schemas are published by the operator as objects in the registry; the starting set is built into the binary. On write the server:

1. **Rejects** any JSON object with no schema reference, or an unknown one, with 422 and a pointer to the offending place.
2. Strips any client-supplied reserved provenance block.
3. **Validates structure** against the named JSON Schema with a generic validator. Schemas are data in a registry the operator publishes; the Go code never learns annotation concepts.
4. Enforces limits: maximum document size, maximum depth, allowed schema ids per path (a workspace schema cannot be written to an annotation path). All limits are **operator parameters in the YAML config file** (Q67): document size, per-user quota, upload size, retention of deleted data and history.
5. Canonicalises the formatting (stable key order, indentation) so line numbers and diffs are stable and the content hash is well-defined (Q50). Line-based search context (06) depends on this.
6. Adds the server provenance block.

Schema versions are explicit; a document that names an older version is validated against that older schema, and a migration is the client's job, never a silent rewrite.

### Server-set provenance (never trusted from the client)

A reserved block, overwritten on every save, holds: the user id and device id from the verified identity (or the local user on desktop), save time, the revision number and base revision, the content hash of the document without the block, the client name and version (informational), and for imports the source description. Per-annotation authorship inside a document is a separate question (Q48): client-claimed fields can be forged, so the design records authorship **per revision** on the server, and per-item blame is derived by comparing revisions.

### Concurrency and versions

- Every update must quote the revision it was based on. A mismatch returns 409 with the current revision, so a second device cannot silently overwrite the first.
- The orchestrator runs as **one instance**, so a per-object in-process lock serialises writes. The design therefore does **not** depend on S3 conditional writes or bucket versioning, neither of which I could confirm that Garage supports.
- Write order: history copy first, then head, then catalog. A crash between steps leaves history ahead of head, which the startup repair detects and heals from history.
- History is kept per object under `.xkl/history/`. Retention is a policy (Q49). **Volatile documents** (cursor and zoom state) are stored separately and are **not** versioned or indexed, otherwise autosave would bury real history.

## Blobs (waveforms and other files)

Streamed through the orchestrator, never buffered whole (today's audio route buffers up to 256 MB; that goes away). Checks: allowed types, size limit per user and per file (Q67), hash computed while streaming and recorded in the catalog. Writes go to an incoming key and are then moved into place, so a half-uploaded file is never visible. Reads support byte ranges so the browser can seek. For `xkl-ws` in the cloud see Q57.

Waveform and metadata objects do not need a schema; metadata JSON (`xkl.recording-meta/1`) does.

## The catalog

Each orchestrator keeps a small **bbolt catalog**: path → revision, content hash, size, change time, tombstone flag, and a monotonically increasing change sequence number. It is a *derived* index of the store: it can be dropped and rebuilt by scanning, which preserves the W11 principle. It exists for two reasons: listings without reading every object, and a **change feed** that sync (05) can ask "what changed since N". Same code on desktop and cloud (Q60).

## Triggering the index

After a successful commit the gateway sends the new or deleted object to `tiny-finder-ws` asynchronously, with the owner and path from the verified identity and the service credential. Failure never fails the save: it is retried, and a periodic repair crawl by the finder (06) closes any gap. The index is therefore always derivable from the store. The gateway also forwards an optional search projection supplied in the envelope.

## Erasing a user

The gateway provides the prefix delete the privacy design needs: everything under one user's root, including history, tombstones and catalog entries, in one idempotent operation (11).

## What the gateway does not do

Interpret annotation content; run containment rules; export to Praat or any other format; decide who may read another user's data (single-owner corpora, Q8).

## Problems: what a 422 says

Validation returns a list of **problems**, never just the first, so a client fixing a document sees them all at once. Each is:

| Field | Meaning |
|---|---|
| `pointer` | An RFC 6901 JSON Pointer to where the document is wrong: `""` for the document as a whole, `/schema` for its type field, and for a missing or unknown key **the key's own location** (`/tiers/0/labell`, not `/tiers/0`). Tokens are escaped (`~0`, `~1`), so a stray key `recording/name` is `/recording~1name` and cannot be mistaken for the valid field `/recording/name` |
| `code` | What kind of problem, for a program to switch on. For a schema violation it is the JSON Schema keyword that failed (`required`, `additionalProperties`, `enum`, `const`, `type`, `minimum`, `maximum`, `pattern`, `minLength`, `dependentRequired`, `not`...), or `false` where the schema forbids a location outright (an unevaluated property, a `false` subschema). Otherwise `not_json`, `not_object`, `no_schema`, `bad_schema_field`, `duplicate_schema`, `ambiguous_schema`, `unknown_schema`, `duplicate_key`, `number_out_of_range`, `too_deep`, `truncated`, `internal` |
| `message` | English, for a person, at most 200 characters; a key it names is cut to 64 |

What makes the list usable, each tested:
- **Only the closest branch of a union is reported.** A rule is one of three kinds; a document written for one lacks the other kinds' fields and has their unknowns. Reporting every branch would flag fields that are fine, so only the branch with the fewest problems is kept.
- **A duplicate key is a problem** (`duplicate_key`, at the key), in any object. JSON permits it and readers disagree about which copy counts, so a document could be validated as one and displayed as the other.
- **Cost follows the document, not its shape.** The scan holds one small frame per open container and one string per open key, and builds a pointer only when it reports a problem; it keeps scanning after it has listed enough problems, so a pile of duplicate keys cannot hide a hostile number from the guard. Memory is linear in nesting depth (the first version was quadratic: a 20 KB document of nested arrays cost 100 MB).
- **A number no reader could hold is refused before the schema sees it** (`number_out_of_range`): an exponent beyond 400, or a literal over 400 characters. The validator compares numbers exactly (which is how 2^53 and 2^53+1 are told apart), and an exact parse of `1e999999` costs tens of milliseconds and megabytes, so a document of many of them would be a lever on the server.
- **The answer is bounded.** The list is sorted by location then code, then cut at 100 problems or 64 KiB, whichever comes first. A final entry `truncated`, which is not part of the sort, says how many were left out. A pointer longer than 4096 bytes is cut back to its nearest ancestor that fits (still a valid pointer, to a place that is wrong; the message says so), because a pointer must stay exact and cannot be clipped mid-token. Without these a document of a few hundred kilobytes of long keys made a response of a few hundred kilobytes times a hundred. The same document always gets the same answer in the same order.
- **A schema can never make the server fetch anything.** A `$ref` to a URL or a file is refused when the registry is built; the library's default loader reads `file:` references.

Mapping to the HTTP status is the route's concern (G6): `not_json` and `not_object` are a 400; everything else a 422; `internal` a 500.

## The canonical form

`api/canonical` (G4) rewrites a document into one byte-exact shape, so the content hash is defined and a line number names one thing:

- Keys sorted by the UTF-8 bytes of the decoded key (code point order, not JCS's UTF-16 order); two-space indent; one member or element per line; `"key": value`; `{}` and `[]` for empty containers; LF, one trailing newline.
- Numbers are never rounded. The exact decimal is kept and written one way whatever it was written as: whole numbers up to 21 digits in full, fractions down to 1e-6 as decimals, anything else as `d.ddde+N`. `-0` is `0`.
- Strings are decoded and re-encoded with the fewest escapes: `/` never escaped, controls as `\b \f \n \r \t` or lower-case `\u00xx`, U+2028 and U+2029 escaped, surrogate pairs written as the character.
- It is strict, not forgiving. A lone surrogate, invalid UTF-8, a duplicate key (also when written two ways), nesting past 256, an exponent beyond 17 digits, or output more than 8 times the input (an operator-settable factor) is an error, never a repair, because repairing would change what the document says and so its hash.
- `Omit` and `Set` (top-level keys only) let G5 hash the document without its provenance block and then add it, in one pass.

For G5: `canonical.Error` values must be mapped to Problems (`duplicate_key`, `too_deep`, `number_out_of_range`, `not_json`, `invalid_string`). A lone surrogate written as an escape is accepted by Validate today and refused here, so G5 must canonicalise before it trusts a validation, or the two must be made to agree.

## Errors

401 no valid identity; 403 path outside the caller's root or schema not allowed there; 404; 409 revision conflict (with current revision); 413 too large; 415 type not allowed for a blob; 422 missing, unknown or failed schema, with all problems listed as JSON pointers.

## Testing

Contract tests run against both stores. Properties: missing schema is rejected; a client-supplied provenance block is overwritten; two writers on one base revision yield exactly one success; a crash injected between history and head heals; history is never rewritten; path escapes (`..`, symlinks, encodings, absolute) are refused (the existing resolved-path confinement test pattern carries over); list/catalog rebuild equals the incremental catalog.

## Risks

The gateway becomes the single hot path for all data: keep it stateless apart from the rebuildable catalog. Streaming large uploads through Caddy and the orchestrator needs matching timeouts. Canonicalising JSON means the server rewrites what the client sent, so clients must treat the response as authoritative.

## Build slices

The gateway is built as small pull requests, each reviewable alone and each leaving `main` green. Nothing is wired into the running server until the HTTP slice.

| Slice | Package or area | What it adds |
|---|---|---|
| G1 | `api/store` | The `Store` interface and the local-folder implementation: atomic streaming writes, confinement on the resolved path, listing |
| G2 | `api/schemas` | The generated JSON Schemas embedded in the binary, a drift test against `packages/annotation-schema`, lookup by `schema` id |
| G3 | `api/schemas` | Validation with `santhosh-tekuri/jsonschema` v6 returning every problem with its pointer; the 29 shared fixtures run through it, the Go half of the equivalence gate |
| G4 | `api/canonical` | Canonical JSON (stable key order, one key per line) as a pure package |
| G5 | `api/object` | The object service: provenance, revisions, history, per-object lock, soft delete, restore. No HTTP |
| G6 | `api/server` | The HTTP routes for objects, with the error model (401, 403, 404, 409, 413, 422) |
| G7 | `api/blob` | Streamed upload and download with hashing and range reads |
| G8 | `api/catalog` | The bbolt catalog and the change feed |

After these, in their own pull requests: the S3 store, the identity middleware from `tiny-auth-lib`, the index hook to `tiny-finder-ws`, and sync.

## Open points

Q57 is decided: `xkl-ws` reads cloud audio through a short-lived internal presigned URL, which needs an http(s) reader added to `xkl-ws`. No open questions remain here.
