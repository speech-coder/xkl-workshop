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

`api/blob` (G7). A recording is streamed in and out, never buffered whole, hashed on the way, size-limited and type-checked, and not parsed. It is written once, read many times with byte ranges so a browser can seek, and replaced by deleting it and writing another, so that a recording an annotation was made on cannot change under it.

**Names keep the two kinds apart.** An object is `*.json` and only the object routes touch it; a blob is `*.wav` (the allowed types are a table in code, `.json` can never be in it) and only the blob routes touch it. Otherwise a client could store a document at `x.wav` over a recording, or a recording where a document is expected. Both refuse the `.xkl` area, whatever the case.

**Upload.** `PUT /api/store/blobs/{key}` with `If-None-Match: *` (required, 428 otherwise; an existing name is 412) and a `Content-Type` of `audio/wav`, `audio/x-wav`, `audio/wave` or `application/octet-stream`. The first 12 bytes must begin like a WAV (`RIFF` or `RF64`, then `WAVE`) before anything is written, so a page renamed `x.wav` is refused with 415. The limit (`objects.max_blob_bytes`, default 512 MiB) is applied by declared length without reading, by a cap on the HTTP body, and by a cap inside the service that also catches a reader which returns its last bytes together with end-of-input. Nothing is visible until the whole file has arrived: the store writes to a temporary file and renames it into place, so a half-sent file leaves nothing, and a client that hangs up leaves nothing. An upload may take as long as the connection needs but may not go 30 seconds without sending a byte (408). Two uploads of one name do not queue: the second is 409. The response carries the size and SHA-256 computed while streaming.

**Download.** `GET` (and `HEAD`) with `Range`, `If-Range` and `If-None-Match` (a weak ETag from size and time), answered by `net/http`'s own range handling over a reader that turns each seek into a range read on the store (`Store.GetRange`), so a range of a large file reads only that range. The reader asks the store for bounded windows (4 MiB by default, `Options.ReadChunk`), never an open-ended read, so a client that stops early costs one window, and the file is checked against the version that was opened at every window. A request may name at most 16 ranges (each is a separate read of the store); more is 416. A file replaced between windows is detected at the next one and the download fails. Headers have been sent by then, so it cannot become an error status: the response ends short of its `Content-Length`, which makes `net/http` drop the connection (reset on HTTP/2), so a client sees a broken download and never one that looks complete; the server logs it. At most one window of the old version is delivered before the change is noticed. Locks are taken on the lower-cased name, because on a case-insensitive disk `A.wav` and `a.wav` are one file.

**Delete** is hard (204): a recording has no history. The total each user holds is the catalog's (G8); enforcing a quota against it comes after. For `xkl-ws` in the cloud see Q57.

## The catalog

`api/catalog` (G8). Each orchestrator keeps a small **bbolt catalog**, its own file beside the store (never inside it: it would be listed as an object), holding for every name: kind, revision, content hash, size, change time, a tombstone flag and the sequence number of the change that made it so. It is a *derived* index (W35): delete it and it is rebuilt from the store at the next start. Same code on desktop and cloud (Q60).

It exists for three reasons: listings that do not touch the store, a **change feed** for sync (05) to ask "what changed since N", and the **total each user holds**, which a quota needs.

**How it is kept.** The object and blob services tell it of every change (`change.Recorder`), after the change is made and with the name's lock held, so changes to one name arrive in the order they were made. It never fails a save: if it cannot write it logs and marks itself stale, and a repair loop (every minute, costing nothing while the catalog is healthy) reconciles without a restart. A healed head or deletion (after a crash) is reported when it is healed, because the crash never reported it, with the history entry it made. The catalog counts each history revision once (each entry records the newest revision in its total), so the same heal is counted exactly whether the process crashed and kept running or restarted and let the scan find the file. An entry that cannot be read is treated as absent and replaced, so damage to this derived file never stops the server starting.

**Reconciliation** makes the catalog agree with the store, at every start. It lists the store (a stat per name), reads a document only when its size or time differs from the catalog's, hashes a recording only when it is new or changed, and finds deleted objects through their history. Every difference becomes a change in the feed. A change a service records while a scan runs wins: the scan only replaces an entry that is unchanged since before it listed, and it resets the totals only if nothing at all was recorded while it ran (otherwise the totals, which are kept as changes arrive, are left alone and the catalog asks for another scan, which the repair loop makes when quiet). A missed change that arrives during a scan is likewise not cleared by it. A deletion found by a scan is dated by the marker's own `saved_at`, as the service that made it dated it. A rebuild from nothing gives the same catalog the services recorded live (a test holds them equal), with one exception that cannot be closed: a deleted recording leaves no trace in the store, so a rebuilt catalog cannot report it.

**The feed** holds the latest change of each name, so it is as small as the tree and a consumer reads each name once, in its newest state, a deletion arriving as an entry with `deleted`. It is per user (the changes under that user's root). The file has an **epoch**, made when it is created; a consumer that sends its epoch with its cursor gets **410** if the catalog was rebuilt, because sequence numbers from an earlier life mean nothing, and starts again from a full listing. That is also why a rebuilt catalog need not know of deleted recordings.

**Usage** counts every byte under a user's root, history included: heads and recordings, plus the history entry each write or delete made. It is kept as changes arrive and reset to the truth by a scan that nothing overlapped, so it does not drift.

| Route | Does |
|---|---|
| `GET /api/store/list?prefix=&after=&limit=` | with a catalog: live objects in key order, paged by a cursor (`next`, empty on the last page); `limit` is capped by the operator |
| `GET /api/store/changes?since=&epoch=&limit=` | the feed for the caller: `epoch`, `changes`, `cursor` to send as `since`, `more`; 410 for another epoch |
| `GET /api/store/usage` | `{"bytes": n}` |

Without a catalog the listing is the capped one and the other two routes do not exist.

**Not here, deliberately.** Retention of tombstones (they are kept). A periodic *full* reconcile (it runs at start, and again whenever a change was missed).

## Quota

`objects.quota_bytes` is how much each user may store, history and recordings included (0, the default, is no limit, which is right on the desktop). It is enforced against the catalog's total (above), and the hard part is not the arithmetic but concurrency: a check followed by a write lets two uploads that each fit both pass. So a writer **reserves** the bytes it is about to add, and the reservation counts against every other write for that user until the change has been recorded and the reservation released. The catalog implements it (`change.Quota`); the object and blob services ask it.

- **An object save** reserves its new head plus its history entry, less the head it replaces (so a small edit to a large document costs little), before anything is written. A refused save writes nothing and leaves no history entry.
- **An upload** reserves its declared length (the request's `Content-Length`) before reading a byte, so one that will not fit is refused at once with nothing sent, and two that together will not fit are decided first come first served. Without a declared length (chunked) it reserves exactly what has arrived, as it arrives, and is stopped when it crosses the line; those can crowd each other out near the limit (each holds what has arrived, so two can refuse each other when one would have fitted), which costs an upload and never the limit. Nothing is reserved ahead of what is declared or has arrived: reserving in steps refused a second upload from the same user that fitted beside the first (the review found that). Whatever was declared and not sent is given back.
- **The reservation is released after the change is recorded**, never before: the bytes are then counted by the reservation, or by the total, or for a moment by both, which can refuse a write that would just have fitted but can never let one through that would not.
- **Deleting is never refused**, however far over the limit the user is (an operator may lower it), so a user can always get back under. A save that adds nothing is not refused.
- The answer is **507 Insufficient Storage** (not 413: the document is a fine size, the user's store is full) with `limit` and `used`; `used` includes writes in progress, this one's so far among them. Each user has their own allowance; the limit is read at each write, so lowering it stops growth at once.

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
| `code` | What kind of problem, for a program to switch on. For a schema violation it is the JSON Schema keyword that failed (`required`, `additionalProperties`, `enum`, `const`, `type`, `minimum`, `maximum`, `pattern`, `minLength`, `dependentRequired`, `not`...), or `false` where the schema forbids a location outright (an unevaluated property, a `false` subschema). Otherwise `not_json`, `not_object`, `no_schema`, `bad_schema_field`, `duplicate_schema`, `ambiguous_schema`, `unknown_schema`, `duplicate_key`, `number_out_of_range`, `too_deep`, `invalid_string`, `too_large`, `truncated`, `internal` |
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

## The object service

`api/object` (G5) is the layer between the routes and the store. It has no HTTP in it.

**A write, in order.** Size limit (before anything is parsed); canonicalise, dropping any client-sent `_provenance`; validate the canonical bytes; check the schema is allowed at this key; then, under the object's lock, compare the base revision, build the provenance, write the history entry, write the head. Canonical comes before validation because the validator accepts things the canonical form refuses (a lone surrogate escape), and the other order would store a document the validator never judged. When canonicalisation fails, the validator's precise location is returned if it has one (repeated key, impossible number, excess nesting) and the canonicaliser's own problem otherwise (`invalid_string`, `too_large`).

**Names.** An object is named `*.json` (any case); the blob routes refuse that suffix, so the two never share a name.

**Layout.** The head is the object itself. Revision *n* is `<dir>/.xkl/history/<name>/<n, 16 digits>.json`, a full copy of that revision including its provenance. The `.xkl` segment is reserved: a client can neither write nor read a key containing it, and a key is refused up front if its history key would not be legal (too long). `List` hides the area.

**Revisions.** Numbers start at 1 and only grow, across deletes and restores. Every change quotes the revision it is based on; a mismatch is `ConflictError{Current, Deleted}` (409). Creating is base 0. After a delete the next write must quote the deletion's revision. Saving a document that canonicalises to the bytes already at the head makes no revision and says `Unchanged`, so an autosave of nothing cannot bury history.

**Delete and restore.** Delete writes a marker (`xkl.tombstone/1`, not in the registry, never served as a document) as the next revision, then removes the head. Restore re-validates an earlier revision's content (the document size limit applies to what a client sends, not to the larger stored form) and writes it as a new revision whose `source` says `restored from revision N`. History entries are never rewritten.

**Crashes.** History is written first. The only state a crash can leave is the newest history entry without a matching head (or, for a delete, a marker with the head still present). The next access to the object, under its lock, makes the head match history. A save or a deletion that fails with an error from the store takes back the history entry it just made (even if the request was cancelled, which is often why it failed), so an error means it did not happen: nothing is left, nothing was counted, and the same request can be made again from the same base. That covers a head that can never be written (the key is a prefix of another object, which a folder cannot hold) too: the key stays 404. Only a real crash, or a store that cannot even take the entry back, leaves history ahead of the head; in the second case the catalog is told it is behind so it scans within a minute. After either, the healed write is real, so a client that retried with the old base gets 409 and the current revision, and reads that rather than writing blind. Because deleting is soft, the history of `a/b.json` keeps `a/` alive, and `a` stays unavailable as a name while it does. Every access checks that the head is byte-for-byte its history entry (one extra read), that it is not a deletion marker, and that history is an unbroken run from revision 1. Anything else, including a head with no usable provenance or one edited by hand, is `ErrCorrupt`, reported and left alone: the edit is neither served nor overwritten.

**For G6 (routes).** `ErrInvalid` with `not_json`/`not_object` is 400, other problems 422; `ErrTooLarge` 413; `ErrConflict` 409 with `Current`; `ErrNotFound` 404; `ErrReservedKey`, `store.ErrInvalidKey`, `ErrSchemaNotAllowed` 403 (or 400 for malformed keys); `ErrBadRequest` and `ErrCorrupt` are server-side faults (500), the first being a bug in the caller of the service.

Not here, by design: the index hook, retention and quota enforcement (operator parameters), and any HTTP.

## The HTTP routes

`api/server/objects.go` (G6). Keys are relative to the caller's root; the server prepends it from the verified identity (`users/<id>/` in the cloud, nothing on the desktop), and a user id that is not one ordinary path segment is refused, because an id holding a slash would name a place in another user's tree.

| Route | Does |
|---|---|
| `GET /api/store/objects/{key}` (`?rev=N`) | the document; headers `X-Revision`, `X-Content-SHA256`, `ETag: "N"`; `X-Deleted: true` for a deletion marker |
| `PUT /api/store/objects/{key}` | save. `If-Match: "N"` to update, `If-None-Match: *` to create. 201 on create, 200 otherwise (also when nothing changed, with `unchanged: true`) |
| `DELETE /api/store/objects/{key}` | soft delete; `If-Match` required |
| `POST /api/store/restore/{key}?rev=N` | restore as a new revision; `If-Match` required |
| `POST /api/store/validate/{key}` | dry run of a PUT: same statuses, nothing written |
| `GET /api/store/history/{key}` (`?limit=N`) | revisions, newest first |
| `GET /api/store/list?prefix=` | objects, with relative keys; capped, with `truncated`; paged by a cursor when there is a catalog (see The catalog) |
| `GET /api/schemas`, `/api/schemas/{id}` | the published schemas |
| `PUT`, `GET`, `HEAD`, `DELETE /api/store/blobs/{key}` | recordings, see Blobs |

Optional request headers: `X-Client-Name` and `X-Client-Version` (together), `X-Source` (for imports). A change with neither precondition is 428, so nothing is overwritten without saying what was seen. A body must be `application/json` (415), and is refused at the size limit before it is buffered (413), by its declared length without reading it, and by a counting reader when it has none.

| Status | When |
|---|---|
| 400 | body is not JSON or not an object; malformed key, precondition or header |
| 401 | the `Authenticator` refused |
| 403 | a key in the server's area (`.xkl`); a schema not allowed at the key |
| 404 | no such object or revision (`deleted: true` if it was deleted) |
| 409 | stale base (`current`, `deleted` in the body); a name that conflicts with another object's |
| 413 / 415 / 428 | too large / not JSON / no precondition |
| 507 | the user's quota (see Quota) |
| 422 | a well-formed document that breaks the rules, with every problem; a revision that holds no content |
| 500 | a fault of the server or its data; the client is told nothing, the log everything |
| 503 | the request was cancelled |

Every answer carries `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`. The preconditions and the JSON-only body mean a form posted from another site cannot change anything.

**Identity** is one small interface, `Authenticator`, returning who is calling or an error (401). It has two implementations, chosen by the store (see "Identity (G13)"): `StaticUser`, the desktop's one person with a folder, and the verification of the signed identity token of design 02 in the cloud.

The reserved `.xkl` name is compared case-insensitively, because on the Windows and macOS desktop `.XKL` is the same folder. Windows 8.3 short names (`XKL~1`) are not considered; they exist only where an operator has left them enabled on the data volume. A document has 30 seconds to arrive, so a client that promises a body and does not send it cannot hold a connection. While `objects.dev_user` is in use the config refuses any `listen` address that is not loopback.

Not here: the per-launch token and Host/Origin checks of the desktop (Q66), the signed header, the catalog's cursor, blobs.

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
| G11 | `api/store` | The S3 store: the same `Store` in a bucket (Garage) |
| G12 | `api/`, `api/config` | Cloud mode: the S3 store wired into the configuration and `main`, the store fenced to `users/`, end-to-end tests of the binary |
| G13 | `api/`, `api/config` | Identity: the signed token verified (`tiny-auth-lib`), every route but the health check behind it, keys reloaded while running |

After these, in their own pull requests: the index hook to `tiny-finder-ws`, and sync; and, for C1 (cloud deployment), the Caddy and Garage setup around it.

## The S3 store

`api/store/s3.go` (G11) is the second implementation of `Store`. It uses the AWS SDK for Go v2, set up as `s3-go-client` sets it up for Garage: static credentials and nothing read from the ambient AWS environment, path-style addressing, and checksums only where an operation requires them (the `aws-chunked` trailers are not understood by every S3-compatible server). Credentials come from the environment or an untracked file, never a tracked one (W18). `OpenS3` does not contact the server; `Check` does (a `HeadBucket`), so startup can say the endpoint, the key or the bucket is wrong.

A bucket is not a folder, so the guarantees of `Store` are kept by the store and not by the medium:

- **`Put` streams and is atomic.** Up to one part (8 MiB by default) is a single `PutObject`; more is a multipart upload, which a bucket publishes only when it is completed. The most it holds in memory is a part, plus one byte it looks ahead to know whether the part is the last, and the buffer is **grown as the bytes arrive**, up to the part size and no further, and reused from part to part: a 200-byte object costs a few hundred bytes however large parts are set to be (an earlier version allocated a whole part before reading anything, so each small write cost 8 MiB, and a mistyped `part_size` was a way to exhaust the server). The part size is bounded in both places, 5 MiB (what S3 accepts) to 256 MiB (what an upload may hold), by `OpenS3` and by the configuration, and a test keeps the two numbers one. Any failure before the final request (the reader, the context, a part) aborts the upload, with a context of its own so that the caller's ending does not stop the cleanup, and leaves the old object as it was. No part is ever empty, and none but the last is short. The SHA-256 is taken as the bytes pass, whichever way they go. An error from the caller's own reader is passed on as it is, not described as a store failure, and **only the reader's own `io.EOF` ends the content**: `io.ErrUnexpectedEOF`, which `net/http` gives for a request body cut short, is a failure, so a truncated upload can never replace an object (`io.ReadFull` would have taken it for a short, complete one).
- **A lost answer is not a failure.** The one thing a network adds is a final request (`PutObject`, or completing the upload) that took effect and whose answer never came. "The old object is untouched" is then not something the store can promise, and a caller that undoes work on failure would undo it wrongly. So `Put` first notes the ETag of what is there, and after a failure that may have taken effect (no answer, a timeout, the context ending, a 5xx; not a 4xx refusal) it looks at the object with a context of its own: **ours** (its ETag is the MD5 of the content, or for a multipart upload the MD5 of the parts' MD5s and the part count) means it happened and `Put` reports success; **as it was** means it did not and the failure is plain; **neither, or unreadable** is `store.ErrUncertain`, "the outcome is unknown". The gateway treats that as what a crash leaves: `object` keeps the history entry (taking it back would leave a head with no history, a state nothing repairs; kept, history is ahead of the head or equal to it and is healed on the next access), `blob` and `object` tell the catalog it missed a change so it scans, and the writer is told the outcome is unknown (it looks, and an upload retried with `If-None-Match: *` learns the truth from the 412). A server whose ETags are not MD5s reaches `ErrUncertain` more often, never a wrong answer.
- **No object is a prefix of another.** A bucket would allow `a` and `a/b`; the desktop folder cannot, and the two trees are one tree (W39), so `Put` looks for an object below the key (one `List`) and at each whole-segment prefix of it (one `HEAD` each) and reports `ErrConflict`. The check and the write must be one step, or two writers could each find the other's name free. The gateway's locks are **per key**, not per tree, so a parent and a child of it can be written at once, and the store holds its own guard: a `Put` waits while another `Put` of a parent or a child of its key is in flight, holding from the check to the publication; writes of one key and of unrelated keys never wait for each other, and a waiting write ends with its context. This covers one process, which is what the orchestrator is (one instance, above); another process writing to the same bucket is not excluded, which `Local` gets from the filesystem. The bucket has no folders, so `Delete` has nothing to prune.
- **`Delete` of a missing key is `ErrNotFound`.** S3 says success; the store looks first.
- **Ranges.** `GetRange` asks the bucket for just those bytes; a length too large to add to the offset means "to the end" and is not allowed to overflow into a malformed range. An offset at the end gives an empty reader and past it `ErrInvalidRange` (S3 answers both with 416, so the size decides). A server that ignores `Range` and sends the whole object is handled: the range is taken from it here.
- **Listing.** (The conflict check lists too, encoded the same way, so a key some other tool left below ours that XML cannot carry cannot stop it finding the conflict.) Keys are asked for URL-encoded and decoded only when the response says they were, because a bucket shared with other tools can hold a key XML cannot carry, which a server sends raw and which breaks the whole page. Keys that are not valid keys of this tree are not listed, as with `Local`.
- **Errors name the key and nothing else**: not the endpoint, the bucket, the access key or what the SDK adds (request ids, URLs). `errors.Is` still sees the `Store` errors, and a deadline or cancellation comes back as the bare `context.DeadlineExceeded` or `context.Canceled`: with a client-level timeout the context is still live when the transport gives up, and its error wraps the whole URL.
- **Times are the bucket's.** `Put` reports the bucket's time for the object only if the object there is still the one it wrote (compared by ETag); if another writer replaced it meanwhile, it reports the clock, not that writer's time.

**Tests.** `conformance_test.go` is the contract of `store.go` as one suite, run against `Local` (which proves the suite right), against the S3 store on an in-memory fake with parts of 16 bytes, 1 MiB and the default (so both the single-request and the multipart paths are exercised), and, when a server is named in the environment, against a real one (`s3_integration_test.go`; it was run against `s2-server`, which keeps empty folders and labels local time as UTC, so two steps are skipped there and said so). The fake is strict where S3 is: it checks the signature's key and the payload hash, refuses a short part other than the last, and answers 416 for a range at or past the end. The tests were each checked by injecting the defect they exist to catch (no abort, a trailing empty part, no conflict check, SDK text in errors, decoding keys unasked, trusting `Range`, another writer's time, delete without looking, prefix listing without whole segments, hashing without the look-ahead; and, after review, no namespace guard, a guard that blocks the same key or ignores the context, `io.ErrUnexpectedEOF` as an end, never looking after a lost answer, taking any lost answer for success, never saying uncertain, looking with the caller's context, looking after a plain refusal, the SDK's timeout error, an overflowing range, an unencoded conflict check). The fake can lose a connection before or after a request takes effect, which a client cannot tell apart, and hold a request at the server, so these are tested as they happen.

**Not done in G11:** a guard across processes (see above), and testing against Garage itself, which was not available. The wiring is G12, below.

## Cloud mode (G12)

`objects.s3` in the configuration, instead of `objects.root`, serves the same `/api/store` routes from a bucket: `endpoint`, `region`, `bucket`, an optional `part_size`, and `objects.catalog`, which is required because there is no folder to put it beside (a local, derived file on the server). The configuration says which: `root` and `s3` together are refused.

- **Credentials are never in the file** (W18). `XKL_S3_ACCESS_KEY` and `XKL_S3_SECRET_KEY` in the environment, or `access_key_file` and `secret_key_file` for a mounted secret; the environment wins, each on its own. A key written in the configuration is refused at start-up and the message does not repeat it; nor does the message for a bad endpoint, which can itself carry a credential (`user:password@host`, a token in the query), so it names the field and the form and not the value. An `s3` section that is there but empty (`s3: {}`, or `s3:` with nothing under it) is still cloud mode and is reported for what it lacks, not taken for no section; with `root` as well it is refused as an alternative. Errors and the log name where the store is (endpoint, bucket), never a key.
- **The store is fenced to `users/`** (`store.Fence`). The bucket is shared: the operator's own objects (the `lamit/` corpus, Q52) live beside the users' trees. Behind the fence the gateway and the catalog cannot name one: a key outside `users/` is `ErrInvalidKey`, and a listing never leaves it. Without it the catalog's first scan would list the whole bucket and read every recording in it to hash it. The fence lists with `S3.ListBelow`, which asks the bucket for `users/` and not for the plain prefix `users` (a bucket's prefix is text, so that would also match `usersish/…` and `users-backup/…` and fetch their names and sizes to discard them), and an object named exactly `users` is never listed as one of the fence's keys. The one thing asked outside `users/` is a `HEAD` of the bare name `users`, the store's own check that no object has that name, which would clash with the tree below it.
- **A user's tree is `users/<id>/`** (`server.UserRoot`) and the catalog's owner of a key is the same prefix (`catalog.UserOwner`); on the desktop the root is the store and there is one owner. `dev_user` must be one path segment, checked at start-up.
- **It does not start with a store it cannot use.** Before listening the server does a `HeadBucket`; a refused key, a missing bucket or an unreachable endpoint stops it with the reason (and a non-zero exit) instead of a server that answers every request with an error. A plain-http endpoint that is not on this machine is warned about.
- **Who is calling is verified** (G13, below). The desktop guard (`XKL_LAUNCH_TOKEN`) still works in cloud mode as on the desktop.


## Identity (G13)

The orchestrator uses `tiny-auth-lib` (its own repository, `v0.1.0`) to verify the signed identity token that `tiny-auth-ws` makes and the proxy passes on in a header (design 02, Q55, Q69). What was a stopgap, one fixed `dev_user`, is now the desktop's alone.

The store decides how identity is known, and the pairing is checked at start-up:

| Store | `auth.mode` | Who is calling |
|---|---|---|
| a folder (`objects.root`) | `dev` | the one person who owns it, `objects.dev_user`, on loopback, as before |
| a bucket (`objects.s3`) | `verify` | the user the token names, on any interface |

`auth.mode dev` with a bucket is refused, and so is `objects.dev_user`. **There is no bypass of the orchestrator's own in the cloud**: design 03 puts it in `tiny-auth-ws`, which hands out a properly *signed* dev token, so that this code still verifies a signature, reads a user from claims and scopes by owner. A bypass in each service would leave the real identity path untested, and the first sign of that would be in production. (Design 03's other safeguards, the environment variable, the banner and the reserved dev ids, belong to that bypass and so to `tiny-auth-ws`.)

In `verify` mode (`auth.issuer`, `auth.keys_file`, optional `auth.header` and `auth.reload`):
- **Everything but `GET`/`HEAD /api/health` needs a verified token**, including the older corpus routes (`/api/corpus`, `/api/audio`, `/api/analyze`...) and any route added later: the check wraps the whole mux and names the public route, not the protected ones. A refusal is `401 {"error":"unauthenticated"}` with `Cache-Control: no-store` and `X-Content-Type-Options: nosniff` **on every path**, the older routes included (the wrapper that gives them to the object routes does not reach those, so `Server.WithIdentity` gives them to any 401 the identity layer writes, and only to a 401), and nothing about why; the reason (expired, bad signature, no token...) goes to the log, never the token.
- **The token says who is calling and nothing else does.** `X-User-Id`, `X-Forwarded-User` and the like, sent next to a valid token, change nothing. The user and the device come from the verified claims, and the object routes ask the context the check filled in, so a token is verified once.
- **Keys rotate with no restart.** The keys file (a JWK Set, Ed25519) is looked at every `auth.reload` (30 s by default) and, when it has changed, replaces the keys in force: add the new key, switch the signer, drop the old one a minute later. A file that has become unusable (junk, a small-order key, private key material, unreadable) is **not** used: the keys in force stay and it is logged once per change at error level, because the operator thinks they rotated and did not. At start-up the same file must be usable or the server does not start, and the log says which keys it believes (their ids, never the keys).
- A server that cannot verify (no keys, a key of small order) refuses to start, and the message holds no key material.

The pieces `tiny-auth-lib` leaves to its caller are done here: the proxy's header name (`X-Tiny-Auth-Token`, the library's default, kept equal by a test), the choice of public routes, and the keys file.

**Tests.** Unit tests of the identity code (`api/auth_test.go`) and of the configuration, and end-to-end tests that run the binary with a real `Signer` standing in for `tiny-auth-ws` (`api/e2e/identity_test.go`), on the in-memory S3 and, for the isolation and cloud scenarios, on a real server (`s2-server`). They cover: **two users who never see each other** (the same relative key holds a different document each, listings, recordings, usage and deletions are separate, a path into the other's tree is not one, the bucket holds two trees and the stored document carries the user and the device from the token); **nothing reachable without a verified token** (ten ways to present none or a bad one, forged, expired, from the future, another issuer, a bare user-id header, the token as a bearer, two copies, each against fifteen routes including the legacy ones and six look-alikes of the health path, every answer the same bare 401 with no-store, nothing written, no token in the log); **only the token says who** (`X-User-Id` and four relatives next to a valid token change nothing); **key rotation while running** (a key added, both work, the old one dropped, a damaged file changing nothing and reported once, a repaired one taken up); **the configured issuer, not an assumed one**; thirteen ways the server refuses to start on identity it cannot trust, none printing key material; and that a verifying server need not listen on loopback. Seventeen defects were injected one at a time (the check never installed, every route public, a prefix or any method of the health path public, the legacy routes public, the user read from a header, the device dropped, keys never reloaded, an unusable file replacing the keys, reported on every poll, the header or issuer from the wrong place, a refusal not logged, the check outside the security headers, the development mode or a fixed user or a loopback rule in the wrong place in the configuration); each fails a test. Two of those were not caught at first, and showed that no test used a configured issuer other than the usual one (it was hard-coded and nothing noticed) and that one mutation had not compiled; and the test written for the first failed for the wrong reason (it asked `Signer` for a token with no issuer, which it refuses) until that was seen and corrected.
**Tests.** `api/e2e` compiles the real binary and runs it as a command-line process, with a configuration file and environment variables, and talks to it over HTTP; it then looks in the bucket. Against the in-memory S3 server (`internal/s3fake`, shared with the store's own tests) and, when `XKL_S3_TEST_ENDPOINT` and its companions are set, against a real one (it was run against `s2-server`). It covers (all of it through real tokens from the library's `Signer`, so the identity path is the one under test): objects created, updated, refused when stale or unconditional, and soft-deleted, all landing under `users/<id>/` with their history and nothing outside; recordings uploaded in parts (a 6 MiB file as two 5 MiB parts), read whole and by range across a part boundary, refused when they are not WAV, and hard-deleted; state across a restart, and the catalog rebuilt from the bucket with a new epoch when its file is lost; the operator's and another user's objects untouched, unlisted, uncharged, unreachable by `..` in a path, and never asked about; a quota refusal that stores nothing; the desktop guard in cloud mode; nine ways to misconfigure it, each stopping at start-up with a reason that holds no secret, and an unreachable store; and the desktop mode unchanged (plain files, no `users/`). Ten defects were injected one at a time into the wiring (no fence, users not rooted, wrong catalog owner, no check at start-up, a key in the log, a key accepted in the file, the user id unchecked, any listen address, the part size ignored, a file beating the environment); each fails the tests.


## Open points

Q57 is decided: `xkl-ws` reads cloud audio through a short-lived internal presigned URL, which needs an http(s) reader added to `xkl-ws`. No open questions remain here.
