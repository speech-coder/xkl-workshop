# 14. Moving the editor onto the JSON annotation

*Answered 2026-11-27 and recorded as W87 in `docs/decisions.md` (§9 is answered). Nothing here is built. W84 decided that the annotation of record is the JSON
document (`xkl.annotation/1`) and that this is done before the new-annotation feature of design 13. This
document says how, from what the code does today (read on 2026-11-27, so the facts below are checked, not
remembered). Section 9 lists what I need you to decide; the steps are in §8.*

## 1. What the code does today

| Part | Today |
|---|---|
| **Reading** | `GET /api/tiers/{id}` (`api/server/server.go`) globs `<recording>*.TextGrid` beside the WAV and parses each with `tiers.Parse`; every file is one *set* (`source` = its file name, `tiers`, `point_tiers`, `xmax_s`), plus the annotation rules (`annotation.Load`). Times are **seconds**, items are numbered by the **TextGrid item** (1-based tier position) and the interval's place in it. |
| **Editing** | The page keeps an `Edits` model (`ui/src/lib/tiers/edits.ts`): entries keyed by `source:item:index` (labels, boundary moves, landmark moves, inserted and deleted landmarks, intervals cut from others with a negative index). `liveIntervals` and the landmark equivalents give the lanes as they now are. |
| **Saving** | `editsFor` turns the model into a list of small `Edit`s (item, index, text, t0, t1, delete, insert); `POST /api/tiers/{id}` runs `tiers.Save`, which **patches the TextGrid's bytes** (`tiers.Patch`: about 1,900 lines of Go with `insert.go` and `index.go`) so nothing but the edit changes; the original is kept as `.bak`, or a copy is written as `_edited`. Two dialogs, three modes and the `.bak` rule exist because the TextGrid was someone else's file. |
| **The other half** | A complete **object gateway** exists and nothing in the page uses it: `api/object` (a `Service` over any `store.Store`: canonical JSON, validation against the published schema, revisions with a base check, history in `.xkl/history/`, provenance, one writer per object), `api/store.OpenLocal` (a folder), `api/schemas` (the JSON Schemas, including `xkl.annotation/1`), the catalog and change feed. The desktop opens it over `~/.local/share/mxklab/objects`, which is empty. |

So there are two separate worlds: the **corpus folder** (audio and TextGrids, read by `api/corpus`, edited in
place) and the **object store** (designed for documents, empty). W84 puts the annotation in the second kind of
thing; design 02's key layout puts it **inside the corpus folder** (`corpora/<id>/<name>.annot.json`, history in
`.xkl/history/` beside it). The two agree if the corpus folder *is* a store.

## 2. Where the document lives

**Decision for you (Q1).** Three ways, and my recommendation:

- **A. A file beside the audio, written by new Go code.** Smallest change; but it re-invents revisions, history,
  canonical form and atomic writes that `api/object` already has, and it would have to be replaced when sync
  (W39) arrives.
- **B. Move the whole corpus into the object store** (audio as blobs, the catalog listing it). Right in the end,
  and far too large for this step: the corpus list, the audio route and the catalog all change.
- **C (recommended). A second `object.Service`, over `store.OpenLocal(<corpus folder>)`, used only for
  annotations.** The corpus folder stays exactly as it is for audio and listing; `<recording>.<variant>.annot.json`
  is written *through the existing service*, so a save is a revision with a base check, canonical JSON, the
  schema check, provenance (the local user) and history in `<corpus>/.xkl/history/`, which is already design
  02's layout. No catalog is attached (it would scan and hash every recording). When the corpus later becomes a
  proper store (B), the same keys are in the same places and nothing moves.

Everything below assumes C. Annotations are written only on the **desktop**; the hosted deployment stays
read-only for annotations, as `saveTiers` already refuses (`identity != nil`), until who may edit what is decided.

## 3. The wire shape: the page changes as little as possible

The page's whole model is built on `{source, tiers[], point_tiers[], xmax_s}` with seconds and item numbers.
Rewriting it would be the largest and riskiest part of this change, and it would prove nothing. So:

- **`GET /api/tiers/{id}` keeps its shape.** Each set is now an annotation document of the recording: `source`
  is the file name (`<recording>.<variant>.annot.json`), `item` is the tier's 1-based position in the document,
  seconds are `sample / sample_rate` (exact for any value the page produced: the page snaps to samples, W7).
  New members: per item `id`, per set `variant`, `primary`, `revision`, `schema` (id and revision), `annotator`.
- **The page keeps its `Edits` model unchanged** and the numbering with it. A tier's `item` is its position;
  positions change only when a lane is added, moved or deleted (design 13, N5), which is applied with **no
  pending edits** (the page asks to save or discard first), so a position never changes under an unsaved edit.
  This is a stated limit, not a hidden one.
- **The save sends the whole document**, built by the page from the lanes as they now are (it already computes
  them: `liveIntervals`, the live landmarks) with the base revision, not a list of patches. Reasons: the gateway's
  own contract is "a document on top of the revision you looked at"; the server then needs no knowledge of what a
  boundary move is (W41: structure only); and the entire patching machinery has no reason to exist. The page
  never sends ids for new items; **the server mints them** (UUIDv7) before validating, so identity logic stays
  out of the browser, and a moved boundary or an edited label keeps its item's id.
- **`editsFor` is not used for the new save** (the page builds the tiers with `tiersToSave`); it was removed in J4 with the patcher.

## 4. Import: TextGrid becomes a source, once

W8 and design 07 say ids are minted at import and persisted at once, so a corpus is never stuck with accidental
ones. Therefore:

- **One document per TextGrid, not one per recording.** Merging them into one
  document is a LaMIT-specific interpretation (07 proposes it) and the code must not assume LaMIT (W84). So each
  TextGrid `X.TextGrid` becomes a variant whose label is the file's tag (`LEXI`, `LEXI_LMm`, ...), exactly the
  sets the page shows now, which is also what keeps the existing window checks meaningful. A schema that wants
  the merged view (or a "latest generation" rule) can say so later.
- **When:** the first time a recording is opened and has TextGrids but no annotation document for them: the
  documents are written (through the service, so they are revision 1 with provenance), the originals are
  **never touched again**, and the status line says so once ("Imported 5 annotation files as variants"). A folder
  that cannot be written to is read in memory, **read-only, with editing disabled and the reason shown**, rather
  than minting ids that differ at every read.
- **What is read from the TextGrid:** tier class and name; intervals and points in seconds, converted to samples
  at the **WAV's** rate (from its header) and snapped to the sample grid; the order of the tiers; the recording's
  name, rate and length for the header. **Reported, not dropped:** the largest snap (never more than half a
  sample), a TextGrid whose `xmax` is not the WAV's length (the last interval is kept as
  it is and the report says by how much), a tier the reader cannot represent. The report is kept in the
  document's `notes` and logged.
- **Which schema it names:** the annotation names the annotation schema that applies to the folder (W55 layers);
  when none is declared, the shipped *default* (design 13 §5). Importing never changes a file the user wrote.
- **Never read back automatically** (07): a TextGrid edited in Praat after the import is not noticed; re-import
  is an explicit command (a later step) that matches by tier, start, end, then label, and reports.

## 5. Export: the other direction

`export(document) -> TextGrid` (Go), on demand: `<recording>.<variant>.TextGrid`, or the schema's `export_tag`
name (W84, LaMIT only); samples back to seconds with enough digits to land on the same sample; hierarchy,
ids and metadata are lost by design. The proof is **semantic round trip**: import, export, import gives the
same document except ids and header, over every TextGrid in the local corpora (the LaMIT recordings, TIMIT,
Buckeye), and an export is read by the existing `tiers.Parse` and, where `praat` is installed, by Praat.
Where an export goes from the page (a file dialog, or a fixed folder) is design 13's File menu, not this step.

## 6. What the move simplifies, and what it removes

- **The save dialogs go.** The original TextGrid is never written, so *where to save* (replace with `.bak`,
  copy as `_edited`, overwrite the earlier copy) has no question left: a save writes the annotation document.
  `askWhere`, `askOverwrite`, `isEditedCopy`, `copyName`, `saveModeFor`, the remembered mode and the `.bak`
  logic are removed. Saving *as another variant* ("Save a copy as...") is the replacement, and a later step.
- **Autosave gets simpler:** the destination is always settled, so `autosaveTarget`'s "only where the
  destination is already settled" condition goes.
- **History replaces `.bak`:** every save is a revision in `.xkl/history/`, and the revisions can be listed and
  restored by the existing `restore` route (no UI for it yet; one is a natural later step).
- **Conflicts have a meaning:** a save quotes the revision it was based on; if the file changed meanwhile (a
  hand edit, a sync), the answer is 409 with the current revision, and the page asks: reload (losing the edits),
  save as a new variant, or Cancel. Until now a hand edit would be silently overwritten.
- **The TextGrid patcher is removed** (`Patch`, `Save`, `insert.go`, `index.go` and their tests), in its own PR
  after the page no longer calls it (J4). `tiers.Parse` stays: it is the importer's reader.

## 7. The proof

The editor's behaviour must not change, and that is testable as it stands:

1. **Equivalence.** For every TextGrid in the local corpora, import it, serve the document through the new
   `GET`, and compare with what the old `GET` served from the TextGrid: the same tiers, names, kinds, labels and
   item order, and every time equal to the sample (the old seconds rounded to the sample grid). A single
   difference fails it. This is run over the LaMIT, TIMIT and Buckeye recordings present, not a fixture.
2. **Every existing window check passes unchanged** (`desktop/check.sh`), except the lines that name the
   save-mode dialogs, which are replaced by one "a save writes the document and keeps the TextGrid as it was"
   check. This is the real guarantee that no editing command changed; the checks cover labels, boundaries,
   landmarks, delete, Split, Merge, Copy, Paste, Cut, find and replace, nesting, autosave and the close guard.
3. **Round trips:** document write then read is the same bytes; import, export, import is stable (§5).
4. **Revisions:** a stale base is refused with 409 and changes nothing; two saves make revisions 1, 2, 3 with
   history; restoring revision 1 brings the first back.
5. **The original is untouched:** the TextGrid's bytes and modification time are the same after open, edit and
   save.
6. **Known-bad versions that must fail:** a document whose intervals have a gap; an id that is not a UUIDv7; a
   sample past the recording's end; a save with no base revision for an existing document; an import that
   rounds instead of snapping to the nearest sample; an import that drops a tier.
7. **Read-only folder:** a corpus folder that cannot be written to opens, shows the lanes, and refuses edits
   with the reason; nothing is written.

## 8. Steps

One branch and one PR each; each leaves `main` working.

| | Step | Contents | Proof |
|---|---|---|---|
| **J1** | The document and the service | Go structs for `xkl.annotation/1` (json/v2, `omitzero` where it matters); read and write through a second `object.Service` over the corpus folder; the `annotator` header field added to the Zod schema, the generated JSON Schema and the Go embed (drift test); a UUIDv7 minter for server-minted ids | §7 items 3 (write/read), 4, 6 (document cases) |
| **J2** | Import and export | TextGrid to document (samples, snap, report, ids) and back, as a library and a small command; no page change | §7 items 3 (round trip), 6 (import cases), the corpora |
| **J3a** | The page reads documents | `GET /api/tiers` serves documents (importing on first open, §4), same shape plus ids and revision | §7 items 1, 7 |
| **J3b** | The page saves documents | The page builds and sends the whole document with the base revision; the save dialogs and modes go; conflict dialog; autosave simplified | §7 items 2, 4, 5 |
| **J4** | Remove the patcher | Delete `Patch`, `Save`, `insert.go`, `index.go`, `editsFor` and the dead modes; keep `Parse` | the suite, `go vet`, unused-code check |

**J3a and J3b are one change in practice** (a page that reads documents but saves TextGrids would write to the
wrong file), so they are one PR. It is the largest PR of the series and the
only one that touches the page's save path; its safety is §7's equivalence test and the unchanged window checks.

## 9. Open points for you

1. **Q1. Where the document lives.** C (a second object service over the corpus folder, history in
   `<corpus>/.xkl/history/`) as recommended, or A (a plain file written by new code), or B (the corpus becomes
   a store now)?

Yes, a second object service over the corpus folder, history in `<corpus>/.xkl/history/` as recommended. 

2. **Q2. Import: one document per TextGrid (variant = the file's tag), written the first time a recording
   is opened,** the original never touched again, and a read-only folder opened read-only. Right?
   (The alternative, merging a recording's TextGrids into one document, is 07's LaMIT-specific proposal and
   contradicts "no code assumes LaMIT".)

Right.

3. **Q3. Whole-document save from the page, ids minted by the server,** instead of sending patches the server
   applies: right? It removes the patcher and keeps the server ignorant of editing; the cost is that the page
   builds the document (it already holds every lane), so a save sends a few hundred KB for a long recording.

Right. 

4. **Q4. A server-side tiling check.** W41 says the server checks structure only. A document with a gap or an
   overlap in an interval lane is *structurally* fine and wrong. Should the Go side also refuse it
   (cheap, and a last defence against a page bug), or leave it to the client's rule as 07 says?

Go also refuses it (cheap, and a last defence against a page bug).

5. **Q5. Cloud.** Annotations stay read-only in the hosted deployment until sharing and ownership are decided;
   the cloud gateway already accepts `xkl.annotation/1` objects, so nothing here blocks it. Agreed?

Yes.

6. **Q6. What a save does to the TextGrid you were given.** Nothing, ever (§6). Anyone who wants a TextGrid
   gets it by Export. Confirmed?

Confirmed.
