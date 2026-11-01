# 13. Annotating a recording that has no annotation: lane sets, lanes, and the toolbar

*Revised 2026-11-27 after your answers, which were then recorded as W84 to W86 in `docs/decisions.md` (§10 is answered). Nothing here is built. Your answers changed the
design more than the questions did: the annotation itself is now a JSON document, TextGrid is an export,
and no code may assume LaMIT. §3 says what each answer decided and what it changes; §4 to §9 are the design
as it now stands; the open points that remain are in §10; your answers are kept verbatim in the appendices.
When §10 is answered, the decisions go to `docs/decisions.md` as W84 onward and the steps (§9) are built one
branch and one PR each.*

## 1. What is missing today

Every editing command (W57 to W83) works on a TextGrid that already exists: the file's own bytes are patched
(W56), and the lanes are the ones the file has. A recording with a `.wav` and no annotation shows a waveform and
no lanes, and there is nothing to click. Two things are missing:

1. **A way to start**: make the first set of lanes, from a schema.
2. **A way to change the lanes themselves**: add, rename, reorder and delete a lane, say what it nests in.

## 2. What "all the LaMIT lanes" is

Measured on `corpus/003` (MGDB speaker 003, recording v1), every TextGrid of the recording, in file order:

| File tag | Lanes in the file (type: name) |
|---|---|
| `LEXI` | interval `words`, interval `LEXI phoneme` |
| `LEXI_LM` | the two above, point `predLM` |
| `LEXI_LMm` | the two above, point `LM`, point `LmMods` |
| `LEXI_LMm_VG_C_N_G` | the four above, point `pred_vgplace`, `pred_cplace`, `pred_nasal`, `pred_glottal`, `comments` |
| `LEXI_LMm_VGm_C_N_G` | words, LEXI phoneme, LM, LmMods, point `VG Place`, point `VGMods`, `pred_cplace`, `pred_nasal`, `pred_glottal`, `comments` |

The paper (Table 1) lists twelve tiers, and the union of the names above is twelve: `words`, `LEXI phoneme`,
`predLM`, `LM`, `LmMods`, `pred_vgplace`, `VG Place`, `VGMods`, `pred_cplace`, `pred_nasal`, `pred_glottal`,
`comments`. **No one file has all twelve**: `predLM` is the unadjusted `LM`, and `pred_vgplace` the unadjusted
`VG Place`, so they never sit with their adjusted version. Two lanes are intervals; the other ten are points.

**Decided (your answer to Q-N1):** one LaMIT schema, with the names of the fullest file
(`LEXI_LMm_VGm_C_N_G`), ten lanes in that order; the user chooses which lanes an annotation includes. The
prediction lanes (`predLM`, `pred_vgplace`) are not in it.

## 3. What your answers decided

| Your answer | What it decides | What it changes |
|---|---|---|
| **One LaMIT schema file**, with the rules of the file with the most annotations; the user chooses which of its lanes an annotation includes. | The schema lists *the lanes a kind of annotation may have*; an annotation holds the lanes the user picked. | The *Create* panel is a checklist of the schema's lanes (all ticked), not a choice between templates. `predLM` and `pred_vgplace` are not in it (they belong to files with fewer annotations). A rule that names a lane the annotation lacks is inert, not an error (to be proved by a test, §6). |
| **File names follow the corpus's own convention, but several annotations of one recording, under different schemas, must coexist** and be told apart; the convention is fragile; **use our own JSON format** with schema reference and metadata; **TextGrid is legacy and an export**; LaMIT file names are an export convention, not a rule for other corpora. | **The annotation of record is JSON** (`xkl.annotation/1`, already decided by W34 and designed in 07 with variants, Q79). TextGrid is import and export only. | **This is the largest consequence.** Today the editor reads and patches TextGrid bytes (W56) and nothing in the Go or TypeScript code reads `.annot.json`. Making JSON the source of truth means the editor's load and save change, not only the new feature. See §4 and the new first steps in §9. |
| **One whole unlabeled interval** is an interval lane's first state. | As proposed. | Nothing further; confirmed. |
| **Rename "Split" to "Insert".** | I do not decide this one: it collides with *Add* and with the Insert key. | Question Q1 in §10. |
| **Toolbar layout is to be tried in practice; Delete as a button; make clear which object and lane; confirm.** | Adopted as §8. | Delete already always asks (W73); the dialog will state the lane's name as well as the object. |
| **Order: N1 to N3, then the toolbar, then lanes.** | Kept, but N1 to N3 now sit on top of new steps J1 to J3 (§9). | The steps are renumbered. |
| **Generic code**: no default schema assumed to be LaMIT, no output type assumed to be TextGrid. | A rule for all code, with a test (§6, "no LaMIT in the code"). | The self-check and some fixtures name LaMIT lanes today; they will name a test schema instead, or the shipped LaMIT one explicitly. |
| **Ship four schemas** (default, LaMIT, TIMIT, Buckeye), YAML, self-documenting, **used as unit tests**; the default has `words`, `phonemes`, `landmarks`, phonemes in words, landmarks in phonemes. | Built-in files, embedded; the default lane set is those three. | §5. |
| **A single "Properties" button** for a lane, replacing Rename and Nesting. | Adopted; Move up, Move down and Delete remain. | §7. |
| **The app edits the schema file on disk at once; the user may edit it in a text editor; the app reloads when it changes; a button opens the editor; an environment variable names the editor.** | Adopted, with the conditions in §5.3. | §5.3. |

## 4. The annotation is a JSON document; TextGrid is an export

**What exists** (checked 2026-11-27, so this is not a new design):

- `xkl.annotation/1`, in `packages/annotation-schema` (Zod) and its generated JSON Schema (`api/schemas/data/`):
  header (id, recording name / sha256 / sample rate / total samples, `annotation_schema` {id, revision},
  `variant` {label, primary}, language, notes), an ordered list of **tiers** (id, name, `kind` interval or
  point, `parent_tier_id`, `role`, `modifies_tier_id`, `alphabet_id`), and **items** with UUIDv7 ids and
  integer-sample times. The Go orchestrator validates a document against the JSON Schema (`api/schemas`).
- Design 07 already says several documents may exist for one recording, each with a variant label in its file
  name, one marked primary (Q79); and that TextGrid is imported with ids minted, exported on demand, never read
  back.

**What does not exist:** a Go struct for the document (the Go side only validates it), a reader or writer in
either language that the editor uses, the importer and exporter, and any use of the `variant` fields by the
page. The page edits TextGrid files through `api/tiers`.

**So "figure out a portable JSON format" is mostly answered; what remains is to make it the editor's format.**
The format meets your list: portable (plain JSON, integer samples, UTF-8), readable and editable (stable key
names, no data-dependent keys, an ordered `tiers` array, labels as plain strings), carries metadata (annotator,
revision and provenance are the server-set block of 04; the schema reference and variant are in the header),
and is the same for every corpus because the lanes and rules are in the *schema*, not the document.

**Needed from the format, for this design (small, to be confirmed in §10 Q3):**

- `annotation_schema` today holds a UUID and a revision. A shipped YAML schema needs a stable id too, so the
  YAML gets an `id:` (a fixed UUID) and a `revision:` the app raises on every change it writes. Alternatively a
  name plus a content hash; Q3.
- `annotator` (a name the user sets once in settings) in the header, since you named annotator identity. The
  server-set provenance is for the cloud; the desktop has no server to set it.

**File names.** `<recording>.<variant>.annot.json` beside the audio, where *variant* is the label from the
header (`[A-Za-z0-9_-]{1,64}`, as the schema already requires). The default variant for a new annotation is the
schema's short name (`lamit`, `timit`, `default`); the *Create* panel lets the person change it (`lamit-anna`,
`lamit-checked`), and refuses a label already used for the recording. The name is only a convenience for the
eye: **what a file is, is in its header** (schema reference, variant, primary flag), so a renamed file is still
understood, which is the fragility you named. The LaMIT convention (`..._LEXI_LMm_VGm_C_N_G.TextGrid`) appears
only as an **export** name: the exporter takes the lane list and writes the tags if the schema declares an
`export_tag` for the format (LaMIT does; the others do not).

**What the editor changes underneath.** Its edits are numbered by TextGrid item and index (W57 to W83). The
document stores items in arrays per tier, so the numbering can stay (tier position, item position) and a save
becomes *apply the edits, write the whole document atomically*, which is simpler than byte-patching and drops the
need for W56's byte-for-byte guarantee (07 says so: "byte-identical rewriting ... no longer applies"). The
guarantee that replaces it is a **semantic round trip**: write, read back, same document; and TextGrid import
then export then import gives the same document. The page's behaviour must not change; every existing window
check is the proof that it did not.

This is a step of its own, and the largest in this design (J3 in §9). It needs its own short design before it is
built (14), because it touches load, save, autosave, the unsaved-edit guard, copy-or-in-place saving (W56), the
catalog and the cloud gateway. I would not fold it into this document.

## 5. Schemas: lanes, rules, and the four that ship

### 5.1 The schema file

The schema stays YAML (W55) and gains the list of lanes. Everything W55 reads stays as it is.

```yaml
schema: 1
id: 0192b3f0-...           # fixed, so annotations can name it
revision: 1                # the app raises it whenever it writes the file
name: LaMIT
short_name: lamit          # the default variant label
lanes:                     # the lanes an annotation of this kind may have, in screen order
  - {name: words,        kind: interval}
  - {name: LEXI phoneme, kind: interval}
  - {name: LM,           kind: point}
  # ... ten in all
nests:   [{parent: words, child: LEXI phoneme}]
contain: [...]
export_tag: LEXI_LMm_VGm_C_N_G   # only for the TextGrid exporter
```

Every file carries comments saying what each key does and what the value means, since the four shipped files
are also the manual for writing one (your instruction). `kind` is `interval` or `point` (the page says
*landmark lane*, as everywhere).

### 5.2 The four shipped schemas

| Schema | Lanes | Source |
|---|---|---|
| **default** | `words` (interval), `phonemes` (interval), `landmarks` (point); phonemes nest in words, landmarks are contained in phonemes | your instruction |
| **LaMIT** | the ten of §2, `words` over `LEXI phoneme`; landmark lanes contained by phoneme as the corpus's own rules say | `corpus/003`, `docs/annotation-schema-defaults.md` |
| **TIMIT** | `text`, `words`, `words 2` (overflow of `words`), `phones` | `scripts/to-textgrid.py` |
| **Buckeye** | `words`, `canonical`, `realized`, `pos`, `phones` (intervals), `events` (point); the four word-level lanes are siblings | `scripts/to-textgrid.py` |

Each is embedded in the binary, listed in the *Create* panel, and **is a unit-test fixture** (§6): the same
tests run over all four, which is how "generic" is kept honest. A corpus folder's or the user's own `schema.yaml`
(W55's layers) may add schemas of the same kind; the shipped four are the examples.

### 5.3 Editing the schema file

- **From the app:** *Properties* on a lane (§7) changes the schema and **writes the file at once**. To keep a
  person's hand-written comments, the writer edits the YAML as a tree (`yaml.v3`'s node API, already a
  dependency) and changes only the keys it means to; it does **not** regenerate the file from structs, which
  would erase every comment. This is the part most likely to go wrong, and it gets its own tests (a file full of
  comments is edited, and every comment survives).
- **From a text editor:** the app watches the file and reloads it when it changes. A file that does not parse or
  fails the W55 checks is **not used**: the last good schema stays, and the status line says which line is wrong
  (W55 already reports lines).
- **Both at once:** every write is atomic (temp file and rename); before writing, the app compares the file's
  content hash with the one it last read, and if it changed underneath, it reloads and asks (*your editor's
  change or mine*) rather than overwrite. Last writer wins is not acceptable for a file a person edits by hand.
- **Open in editor:** a button in the lane Properties dialog and the File menu. Which editor: the environment
  variable `MXKLAB_EDITOR`, else `VISUAL`, else `EDITOR`, else the system's (`xdg-open`, `open`, `start`); not
  set and none found says so. **Desktop only**: the cloud deployment has no local file to open, and a web page
  that can start programs is not a thing to build; the cloud keeps schemas in the storage gateway and is its own
  design.
- **A shipped schema is read-only** (it is embedded): editing it copies it to the user's folder
  (`~/.config/mxklab/schemas/`) first and says so, and the copy is what is edited and used.
- **What an edit does to existing annotations:** each annotation names the schema and the revision it was last
  checked against (07). A changed schema raises the revision; annotations are re-checked against it and the
  differences are advice (W80's way), never a refusal to open.
- **Watching files on WSL:** change notices on the Windows side of `/mnt/c` are not reliable; the shell
  polls the file's modification time and hash once a second there. The folder `~/.config` is on the Linux side
  and is notified normally.

## 6. The tests

Written before the code, each shown to fail against a known-bad version (the repository's habit). Where a test
below says "each of the four", it runs over default, LaMIT, TIMIT and Buckeye; the lane lists are not repeated
in the test code, they come from the schema files, so adding a fifth schema adds a fifth run.

**Part A, Go (`TestCreateAnnotationFromScratch`), each of the four.** A WAV of known length and no annotation, in a
temporary folder. *Create* from the schema with every lane ticked, then:

1. `<recording>.<variant>.annot.json` exists; creating the same variant again refuses and changes nothing; a
   different variant is allowed beside it (two annotations of one recording coexist).
2. It **validates against the published JSON Schema** `xkl.annotation/1` with the existing validator (not a
   private check), and **reads back equal** (write, read, write: identical bytes).
3. Its tiers are exactly the schema's lanes, in order, with the schema's kinds; its header names the schema's
   id and revision, the variant and the recording (name, sample rate, total samples).
4. Each interval lane has exactly one interval from sample 0 to the recording's last sample, with an empty
   label; each point lane has no points.
5. **A subset:** with only some lanes ticked (for LaMIT: `words` and `LEXI phoneme`), the document holds exactly
   those; a rule naming an absent lane is inert (the checks that read the schema do not fail on it).
6. **Edited through the real editing model and saved:** `words` is split in three and labelled; saved; read back:
   three intervals meeting, labels as typed, every other tier unchanged.
7. **Export:** the TextGrid exporter writes the document; the existing `tiers.Parse` reads it and finds the same
   lanes and items; importing it back gives the same document except ids and header (ids are minted). Where
   `praat` is on the path it also opens the export and prints the right number of tiers; skipped, and said, when
   it is not.

**Known-bad versions it must fail:** a lane missing; a point lane written as an interval lane; lanes in another
order; an interval lane with no interval; the last sample one short; overwriting a variant that exists; an
export that drops a lane; a document that fails the JSON Schema (an id that is not a UUIDv7).

**Part B, no LaMIT in the code.** A test that scans the non-test Go and TypeScript sources and fails on a lane
name or file-type assumption that belongs to one corpus (`LEXI`, `LmMods`, `VG Place`, `.TextGrid` outside the
importer and exporter and the legacy reader). Known-bad: add the string to a file and watch it fail. This is how
"generic code" is a test and not an intention.

**Part C, schema files.** Each shipped file parses with the strict reader (W55), has a comment on every key,
passes the "comments survive an edit" test of §5.3, and is listed by the *Create* panel; the editor round-trip of
§5.3 (write while the file is changed underneath) is tested with a changed file and must ask, not overwrite.

**Part D, the real window (`desktop/check.sh`).** A folder with a WAV and no annotation: the panel appears and
names the file it will write; choosing LaMIT with two lanes unticked creates a document with eight; Insert (Split)
twice in `words`, label, Add a landmark, Save; reopening shows it; a second annotation made under the TIMIT
schema for the same recording appears beside it and either can be opened; editing the schema file in the
background changes the lanes offered on the next reload; Undo goes back through it all.

**What none of this proves:** that the authors would spell the lane names so, that Praat opens the export on
every version, or the behaviour on a two-hour recording.

## 7. Lanes after the start

Lane commands are on the **lane header** (the lane's name at the left, which also chooses the lane to edit,
W60), not on the editing toolbar. Right-click or the **⋮** at the header's edge:

| Command | What it does | Notes |
|---|---|---|
| **Add lane…** | Dialog: *Name*, *Kind* (Interval / Landmark), *Place* (Before / After a lane), then the same fields as Properties below. Offers the schema's lanes that the annotation does not have yet, so a lane left out at the start can be added later; or a lane of the person's own, which is **also written into the schema** (so the next annotation can have it) after asking. | An interval lane starts as one unlabeled interval; a landmark lane starts empty. One Undo. |
| **Properties…** | One dialog for the lane's **name, kind, nesting** (*nests in*, *siblings with*, *must be inside*), and whatever properties come later; *Open schema file in the editor* is at its foot. Replaces the separate Rename and Nesting of the first draft. | A rename asks if a rule names the old name: *rename the rule too / leave it / Cancel*. Changing *kind* of a lane that has items is refused (an interval lane cannot become a landmark lane without losing its meaning); it says so. Rules are written to the schema file at once (§5.3). |
| **Move up / Move down** | Alt+Up / Alt+Down on the focused header. | Order only. One Undo. |
| **Delete lane…** | Always asks, says how many items go and which rules name it; **Cancel is the focused answer**. | One Undo restores it. The last lane of an annotation cannot be deleted. |

## 8. The toolbar

The rule, unchanged: **the toolbar acts on the selection or the cursor; the lane header acts on a lane; the File
menu acts on files; nothing is in two places; every command shows its key.** Layout, as you asked, to be tried
in practice before it is fixed (Edit mode; in View mode only the ◇ groups show):

```
[ View | Edit ]  ◇  | Undo Redo | <insert> Merge | Cut Copy Paste Delete | Find ◇  Nesting ◇ |  status …   Save
```

- `<insert>` is Q1: today *Add* (landmark lanes) and *Split* (interval lanes), two buttons of which one is
  dimmed; or one *Insert* button that does what the Insert key does in the lane being edited.
- **Delete as a button**, enabled for a selected label or landmark of the lane being edited; its tooltip and its
  confirmation name both: *Delete the label "a" (interval, lane words)?* A lane is never deleted from here, only
  from its header, so the two cannot be confused.
- Tools that do not apply to the lane being edited are dimmed with the reason in the tooltip, not hidden.
- The layout is **N4, built behind nothing else and easy to change**; after a week of use it is adjusted.

## 9. Steps

One branch and one PR each. J1 to J3 are new and come first: without them the feature creates a file the
editor cannot open.

| | Step | Proof |
|---|---|---|
| **D14** | **A design, before any code, for making JSON the editor's source of truth** (load, save, autosave, the unsaved guard, copy-or-in-place, catalog, cloud). Its own document (14) | review |
| J1 | The document in Go: structs for `xkl.annotation/1` (json/v2), read, write (atomic), validate against the published schema; ids (UUIDv7) | Go tests, the schema as the oracle, known-bad documents |
| J2 | **TextGrid import and export** (ids minted at import; samples; the semantic round trip) over the corpus's own files | every TextGrid under `corpus/` imports; import-export-import is stable; Praat opens an export where installed |
| J3 | **The page and API read and save the JSON document**; TextGrid files are imported on first open | every existing window check passes unchanged; one new check for opening a TextGrid-only recording |
| S1 | **Schemas with lanes**: the `lanes:` list, `id`, `revision`, `short_name`, `export_tag`; the four shipped YAML files with comments; **Part C** | Go tests over the four |
| N2 | **Create an annotation from a schema** (Go, API), **Part A and Part B** | the tests of §6, with the known-bad versions |
| N3 | **The panel and *Create*** (checklist of lanes, variant label, the file it will write; File menu *Create annotation…*), **Part D** | the window check, with a mutation |
| N4 | **Toolbar** (§8), the Delete button and its confirmation naming the lane, the View/Edit control | existing checks pass except the labels they name |
| N5 | **Add lane**, **Properties** (writes the schema file, comments kept, hash check), **Move**, **Delete lane** | Go and window checks |
| N6 | **Schema file on disk**: watching, reload, the editor button, `MXKLAB_EDITOR` | Go tests; a window check that edits the file in the background |

## 10. Open points for you

1. **Q1. "Insert" for Split.** The Insert key already does both things (adds a landmark in a landmark lane, cuts
   an interval in an interval lane), and the button for the first is *Add*. If the interval button becomes
   *Insert*, the landmark button is *Add* beside it: two verbs for one key. My recommendation: **one button,
   *Insert***, enabled in either kind of lane, its tooltip saying what it will do there ("Insert a landmark at the
   cursor" / "Insert a boundary: cut this interval in two"). Your earlier choice was *Split* and *Add* by lane;
   say which you want.

One button, Insert, as you recommend. 

2. **Q2. Source of truth.** Making JSON the editor's format (J1 to J3) is a large piece of work before any of the
   new feature. I think it is right, it is what W34 decided, and doing the feature on TextGrid first would build
   the new feature twice. Do you want it done first, as in §9?


Yes, do it first, as in §9. This is a major contribution to the project.




3. **Q3. Schema identity.** The annotation names its schema by UUID and revision (existing format). Is a fixed
   `id:` in each YAML schema acceptable, or do you prefer name plus content hash?

Acceptable. 

4. **Q4. Annotator.** A name set once in the settings file and written into each annotation's header: yes?

yes.

5. **Q5. LaMIT export names.** Keep `export_tag` in the schema for the LaMIT-style TextGrid file names, as a
   property of the *export*, or drop file-name conventions altogether and export as `<recording>.<variant>.TextGrid`?

Keep `export_tag` in the schema only for the LaMIT-style TextGrid file names, as a property of the *export*, to be backward compatible. 

For other schemas, the export default pattern shall be `<recording>.<variant>.TextGrid`


6. **Q6. Shipped schemas that you edit.** Editing a shipped schema copies it to `~/.config/mxklab/schemas/` first;
   acceptable?

Yes.


## Appendix A. The questions, with your answers as written (2026-11-27)

- **Q-N1. Names.** May the LaMIT template use the names of the fullest file (`words`, `LEXI phoneme`, `LM`,
  `LmMods`, `VG Place`, `VGMods`, `pred_cplace`, `pred_nasal`, `pred_glottal`, `comments`), with the prediction
  lanes (`predLM`, `pred_vgplace`) in a second template? The alternative is to ask the authors first
  the template is a YAML file, so a later change is a text edit, not code.

Answer: use only one yaml file for the LaMIT schema template, with the rules for the file with the most annotations. For any given annotation, let the user choose which lanes shall be included in the current annotation. A user may want to use only a subset of the lanes, for example, if they are only interested in the words and phonemes. 

- **Q-N2. File name and place.** `<recording>_<file_tag>.TextGrid` beside the WAV (the corpus's own convention),
  or a plainer `<recording>.TextGrid`? A recording can have several TextGrids in LaMIT, which is why I propose the
  first.

Use the corpus own convention. Keep in mind that the user may want to create multiple annotations for the same recording in a corpus, using different annotation schemas, so the file name should reflect the specific annotation set being used. A corpus shall not be linked to a single annotation schema, and an annotation schema cannot be defined only for a single corpus. For example, an annotation may include speaker turns, or music and sound annotations, and another annotation include syntax and semantics, another one prosody and emotions, or one annotation may be LaMIT, and another TIMIT schema for the same recording. 

We need to include a way to distinguish between these different annotations, and the `<recording>_<file_tag>.TextGrid` naming convention allows for this, but is fragile.  Consider using our own json format for the annotation, which can include a reference to the schema being used, and all the necessary metadata information we want to add like annotator identity, version control, annotation id, schema url, etc. 

Treat TextGrid format as a legacy format. The LaMIT file-named based conventions should be considered as an "export" formats and corpus conventions, not a source of truth to apply to any other corpus. 

Figure out a portable, multi-platform, easily readable and editable json format for the annotation, that can be used across different corpora and annotation schemas.

- **Q-N3. Is the interval lane's first state one whole unlabeled interval** (proposed: it is what Praat does and
  what Split needs), or should an empty lane be shown with an explicit "Add the first interval" that does the
  same thing?

Yes. Let have one whole unlabeled interval as the first state of an interval lane. The user can then split it to create intervals and label them. This is consistent with Praat's behavior and provides a clear starting point for the user. Consider replacing the word "Split" with "Insert", it means the same thing, but it is more intuitive for a user to understand that they are inserting a new interval into the existing one.

- **Q-N4. Toolbar.** The layout of §7, or one of the alternatives? And is **Delete** as a button wanted, or
  is the key enough?

Layout to test is fine, we need to see it in practice, "Delete" as a button is good, but we need to make sure it is clear what is the object and the lane we are deleting. Consider adding a confirmation dialog when the user clicks "Delete" to prevent accidental deletions.

- **Q-N5. Order.** N1 to N3 first, then N4 (the toolbar), then lanes (N5 to N7), as proposed?

Yes.

## Appendix B. Your design comments, as written

All application code in Go and TypeScript should be generic, and not assume that the default annotation schema is LaMIT (or any other specific schema) or that the output file type is TextGrid. Treat TextGrid as a legacy format to export the annotation to, not as the source of truth. 

The annotation source of truth should be a modern JSON format that can support metadata features, a serialization of the internal representation of the annotation in the application, using Go structs annotations, and TypeScript JsonSchema. 

The application should ship with a default annotation schema file written in Yaml, that has three lanes: words, phonemes, and landmarks. Words and phonemes are interval lanes, and landmarks are point lanes. Phonemes are contained in wordss, and landmarks are contained in phonemes. 

Write additional yaml schemas for LaMIT, TIMIT, Buckeye and use them as examples of how to write a schema file, and unit tests. Use the default schema, and the four additional schemas as unit tests for the application.

The app should ship with 4 annotation schema files to choose from initially: default, LaMIT, TIMIT, Buckeye. All schema files should be written in Yaml with self documenting comments.

In the Edit section for lanes, replace the two entries "Rename" and "Nesting" with a single "Properties" button, that brings a dialog with the lane's name, type, and nesting properties, and any other future properties. 

Modifying the schema using the mxklab app shall modify the schema file immediately on disk. It should also be possible for the user to edit the schema file directly in a text editor, and have the app reload the schema file when it is changed on disk. There should be a button to edit the schema file in a text editor, and the app should detect when the schema file is changed on disk and reload it automatically. 

We can use an environment variable to specify the default text editor, and if it is not set, use the system default text editor.
