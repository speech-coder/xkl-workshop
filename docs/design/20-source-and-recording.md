# Design 20 — Source: open a recording from a folder or a URL, or record one

*Status: **answered (2026-12-14), ready to build in the order of §6, S2 after the microphone spike.** Nothing is built. It extends design 15 (Q6: "add a recording in the card menu, a list of the corpus folder with a filter") and uses the storage gateway of design 04 for the web.*

## 1. What you asked for

1. A **Source** Svelte component that **opens a recording**, either a **local file** or a **URL**, by browsing a **source folder** or a **source base URL**, with a **search pattern** on the file name.
2. It also **records a waveform** with the usual **record and play buttons**, and the user **gives it a name**.
3. A recording is **saved** with **Save As** to a local file (first version) or **uploaded to an S3 folder** (second version).
4. It is a **sibling of the other tracks** of a card (waveform, spectrogram, ...), and **one component for the desktop and the web**.
5. **On the web**, only two things: browse an **S3 source**, and **upload a local file** to S3.

## 2. What exists today

- A card shows one recording, chosen in the header's `<select>`, which lists the files of the one corpus folder (`GET /api/corpus`, `listCorpus`). Design 15 Q6 replaces that list with a card-menu list with a filter. Nothing opens a file outside the corpus folder, nothing takes a URL, and nothing records.
- The web side is designed, not built: the gateway (design 04) stores blobs in Garage S3 and streams uploads (`PUT /api/store/blobs/{key}`, `If-None-Match: *`, quota). Q23 and Q46 decided that the browser never talks to S3, and that every upload and download goes through the orchestrator.
- `xkl-ws` reads local files only. Design 00 lists an http(s) reader as new work (Q57).

## 3. The component

**Source** is a track of a card, in the Show menu with the others, and the card's first one when the card has no recording yet. It is pure props and callbacks like the other components (W17: nothing from SvelteKit). It has three parts in one panel:

| Part | What the user does | Gives the page |
|---|---|---|
| **Browse** | Picks a source, types a pattern, picks a file from the list | `onOpen(ref)`: the card loads that recording |
| **Record** | Presses Record, speaks, presses Stop, plays it back, names it | `onSave(take)` when the user saves it |
| **Save** | Save As (local), or Upload (S3) | the saved recording's `ref`, which the card then opens |

A **recording reference** (`ref`) is one string the page already understands: a corpus-relative path on the desktop; a gateway blob key on the web. The component never builds a path itself, so it works the same in both.

### 3.1 Browse

- **A source** is a folder (desktop) or a base URL (an S3 prefix on the web). The user can add several; the chosen one is remembered per workspace card (as design 15 Q5 does for tracks).
- **The search pattern** filters the file names in the list as the user types. The user picks one of three modes: **starts with**, **ends with** or **contains** (default). The match ignores case and is on the name the list shows: the folder and the file name, without the extension (`timit/sa1`), so a folder can be matched too. No wildcards and no regular expressions. It never searches inside the audio files.
### 3.1a Sources: one per card (decided 2026-12-14, S1b)

- **A source is a folder.** Each card has its own, so two cards can compare recordings from different folders. The first source is the corpus of `config.yaml`; others are added by the user (desktop) or set by the operator (web).
- **The dialog's first row is the source:** a menu of the sources, each shown by its base folder (or S3 prefix), and **Add folder…** at the end on the desktop. Choosing one reloads the list below it, for that card only.
- **A recording's reference carries its source.** The first source's references are as they always were (`timit/sa1`); another's are `@<source>/timit/sa1`. A source's name is its folder's name, made unique and limited to letters, digits, `.`, `_` and `-`. Every route that takes a recording (`/api/audio`, `/api/tiers`, `/api/analyze`, ...) takes the reference unchanged, so the workspace file already records the source with the recording.
- **Everything beside the audio stays in its source:** the annotation documents, `.xkl/history`, the schema files and the meta file. A source is read through the same checks as the corpus is today (a path is resolved and kept inside the folder).
- **Where the added folders are kept:** `sources.json` in the user's data folder (beside the `workspaces/` folder), as a list of absolute paths. A folder that is gone is listed as missing and the cards on it keep their view, as a missing recording does (design 15).
- **Web:** the sources are the user's S3 prefixes, set by the gateway, and there is no Add folder.
- **Order of work (S1b):** (1) the API: sources, references, `/api/sources`, the list of a source; (2) the page: the row, the source of a card, the workspace; (3) the desktop: Add folder… with the system dialog.

- **The list** shows the name, the length and the sample rate when known, and says "No match. Change the pattern." when empty. It lists only what `xkl-ws` can read (WAV).
- **Desktop:** a folder is chosen with the system's folder dialog (the shell gives the path to the API; the browser part never sees it). A **URL** is also accepted for a single file: the page asks the API to fetch it into the corpus (§5), so there is one place analysis reads from.
- **Web:** only S3 sources, listed through the orchestrator (`GET` on the blob prefix). No local folder browsing, no free URL: the server never fetches an address a user typed (design 04, "a schema can never make the server fetch anything", applies by the same reasoning).

### 3.2 Record

- Buttons: **Record**, **Stop**, **Play**, and a time readout. While recording, a level meter shows that the microphone works.
- The take is held in memory as 16-bit PCM and **written as WAV** by the page. The browser's `MediaRecorder` gives compressed WebM or Ogg, which `xkl-ws` does not read, so the first version captures raw samples (an `AudioWorklet`) and encodes the WAV header itself.
- The sample rate is the microphone's; the dialog says it ("48000 Hz"). The recording is not resampled when it is saved (Q6); the analysis rate is handled when a WAV copy is made (§3.3a).
- **Name:** a text field, prefilled `recording-<date>-<time>`, checked by the rules the corpus already uses for file names (no path separators, no trailing dot or space; the same rules as `decisions.md` on segment names).
- **Permission:** the first Record asks the system for the microphone. If it is refused or there is none, the panel says so and offers Browse. See §8 Q5: the desktop shell's support has to be proven first.

### 3.3 Save

- **Save As (first version, desktop):** the shell opens its save dialog; the API writes the WAV there. If the folder is inside a source, the list shows it at once.
- **Upload (second version, web and desktop):** `PUT /api/store/blobs/{key}` with `If-None-Match: *`. An existing name is refused (412) and the panel says: "That name is taken. Choose another." The quota (design 04) is shown as it is today: a refusal says how much is left.
- **Upload a local file** (web): the same Upload with a file picked from the user's disk instead of a take. This is the only way a local file reaches the web version (Q23).
- A save never replaces a recording. Nothing is deleted from here.

### 3.3a Length, and the rate for analysis

- **A take stops by itself at 30 minutes** (a setting, `ui.source.max_record_minutes`, default 30). The readout counts down in the last minute; at the limit the take is stopped and kept, and the panel says: "30 minutes reached. Save it, or record again." At 48 kHz, 16 bit, mono that is about 170 MB in memory, which the page can hold; the web upload still obeys the user's quota (design 04).
- **The take is saved as recorded**, at the microphone's rate (Q6). If analysis needs another rate (the analyzers' own rates, or the corpus's), a **derived WAV copy** is made at that rate, by the same rule as §7: the copy is a droppable file, the annotation names the copy's samples, and the original is kept. Which rates `xkl-ws` accepts directly, and so when no copy is needed, is checked in S2 against the manifest, not assumed here.

## 4. Where it sits

It is the card's **source of the recording**, so it sits **above** the waveform in the card, and shows as a one-line bar (the recording's name, "Change…") when a recording is open, and as the full panel when none is. It does not join the time axis: it has no time scale of its own (unlike the other tracks), so it is not drawn in the signal stack and takes no part in zoom, the cursor, or the hover label.

## 5. The API it needs

| Call | For | When |
|---|---|---|
| `GET /api/sources` | the configured sources (desktop: folders from `config.yaml` and the ones the user added; web: the user's S3 prefixes) | v1 |
| `GET /api/sources/{id}/files?pattern=&mode=` | the list, filtered on the server (a big folder is not sent whole). **S1 filters in the page** (W122), over `GET /api/corpus`, until a folder is too big | v1 |
| `POST /api/recordings` (body: WAV, name, target) | Save As on the desktop | v1 |
| `PUT /api/store/blobs/{key}` | Upload | v2 (exists in design 04) |
| `POST /api/recordings/fetch` (URL) | open a URL on the desktop by copying it into the corpus | v2, desktop only |

`GET /api/corpus` stays for the current header list until the Source component replaces it.

## 6. Order of work

1. **S1 — Browse, desktop:** sources, the pattern, the list, open. Replaces the header list. Tests: pattern filtering (starts with, ends with, contains; case ignored; the folder counts), empty state text, open calls `onOpen` with the `ref`.
2. **S2 — Record and Save As, desktop:** the WAV encoder (unit-tested on known samples), the buttons, the name rules. A spike first for the microphone in the WebKitGTK shell (§8 Q5).
3. **S3 — Web: S3 sources and Upload:** after the gateway's blob routes exist.
4. **S4 — Open a URL (desktop).**

5. **S5 — Other audio formats (later, after S1 to S3 are merged):** MP3, MP4/M4A (AAC), and others people ask for (FLAC, Ogg). See §7.

Each is its own branch and PR, with a desktop end-to-end check in the real shell where the shell is involved.

## 7. Other formats (S5, after WAV works)

The first versions take and make WAV only. S5 lets Browse and Upload accept MP3, MP4/M4A and similar. What the design needs to settle before it is built:

- **Annotations are sample-exact (W7), and a compressed file has no fixed sample grid.** MP3 and AAC decoders differ in the delay and padding at the start, so two decoders can give signals that are a thousand samples apart, and an annotation made on one would be misplaced on the other. Whatever is chosen must make the decoded signal **the same every time**.
- **Recommendation: convert once, on opening, to a WAV copy, and annotate the copy.** The original is kept; the copy sits beside it (or in `.xkl/`, a derived file that can be dropped and rebuilt, as W11 says), and the annotation names the copy's samples. `xkl-ws` and the page keep reading WAV only, so nothing downstream changes. The cost is disk space and a wait on first open, which the panel shows ("Converting…").
- **The decoder** is the open choice: a Go library per format (small, no external program, but MP4/AAC is the hard one), or an installed `ffmpeg` (every format, but a dependency to ship, and a licence to check against MIT for the desktop and AGPL for the cloud, W49). To decide with a spike on real files, not from memory.
- **On the web** the conversion happens on the server after the upload, never in the browser, so every user gets the same samples. A refused or unreadable file says why and what formats are accepted.
- **Recording** stays WAV; saving a take as MP3 is not needed for annotation.
- **Test:** the same file converted twice gives the identical WAV (byte for byte), and a boundary set on the copy stays on the same sample after a reload.

## 7a. Not in this design

Editing audio (trim, gain, noise); formats other than WAV in S1 to S4 (S5 above); recording while playing a prompt; several microphones; sharing a source between users; searching the annotation text across a source (the finder's job, design 06).

## 8. Questions for the owner (Q9 and Q10 are for S5)

| | Question | Recommendation |
|---|---|---|
| **Q1** | Is Source a **track in the Show menu**, or a fixed bar at the top of a card? | A bar that is always there, since a card cannot be without a recording; the Show menu would have an entry that cannot be unticked, which design 15 already avoids for the waveform. |
| **Q2** | Does Source **replace** the header `<select>` and the card-menu list of design 15 Q6? | Yes, in S1. Two ways to pick a recording is one too many. |
| **Q3** | The **search pattern**: plain substring with `*` and `?`, or regular expressions? | Substring and wildcards. A regex is easy to get wrong, and the finder (design 06) is where richer search goes. |
| **Q4** | **A URL on the desktop**: copy the file into the corpus, or stream it without a copy? | Copy: analysis reads from one place, the annotation sits beside the file, and a missing network later does not break the recording. Streaming needs the `xkl-ws` http(s) reader (design 00) and has no place to put the annotation. |
| **Q5** | The **microphone in the desktop shell**: does WebKitGTK under the Linux shell offer `getUserMedia`, and on macOS and Windows? | **Partly answered (§9): offered on Linux (measured); macOS and Windows expected from Wails' source, not run.** If it is not, record in the Go side (an audio library) and send the samples to the page. This would change §3.2. |
| **Q6** | **Recording format**: WAV at the microphone's rate, or fixed at 16 kHz mono (this corpus's rate)? | The microphone's rate, saved as it is; nothing in the page decides for the analysis. A fixed rate can come later as an option. |
| **Q7** | **Web upload target**: one S3 folder per user, or the user chooses a prefix among those they may write? | One folder per user, named by the gateway. A choice of prefix comes with workspaces and sharing, not here. |
| **Q8** | **Who may upload** on the web (design 04's quota and design 09's roles)? | Every authenticated user, within the quota, as Q38 and Q41 already say. |
| **Q9** | Convert compressed files to a **WAV copy** on opening, or decode on the fly? | Convert once and annotate the copy (§7): decoder delay makes on-the-fly decoding unsafe for sample-exact annotation. |
| **Q10** | **Decoder**: Go libraries per format, or `ffmpeg`? | Spike both on real MP3 and M4A files, then choose; check `ffmpeg`'s licence against the shipped builds before it is bundled. |

## 9. Decisions and status

**S1 built (2026-12-14, W122):** the Source bar and dialog with the three-mode pattern replace the header list, over the one corpus folder. The API for several sources (W123, step 1) and the page's Folder row, one source per card (step 2) are built too. Add folder… (the system folder dialog, step 3, W125) is built too. **S2a built (2026-12-15, W127):** the WAV encoder, the name rules and the `ui.source.max_record_minutes` setting. **S2b built (2026-12-15, W128):** Record…, the recorder, Play, the limit and Save As on the desktop. Not yet: Upload (S3), the server-side filter, trying the macOS and Windows shells.

Answers to §8 are recorded here as they come, with what each changed in the text above.

- **Q9 (2026-12-13), decided: convert once to a WAV copy and annotate the copy.** §7 stands as written. The decoder (Q10) is still open, to be settled by a spike.
- **Q1 (2026-12-14), decided:** a bar that is always there at the top of the card (§4), not a Show-menu entry.
- **Q2, decided:** Source replaces the header `<select>` and the card-menu list of design 15 Q6, in S1.
- **Q3, decided:** no wildcards, no regex. Three modes: starts with, ends with, contains (§3.1).
- **Q4, decided:** a URL on the desktop is copied into the corpus (S4).
- **Q5, decided:** spike the microphone (`getUserMedia`) on **all three platforms**, Linux, macOS and Windows, before S2; if one lacks it, record on the Go side for that platform (§3.2).
- **Q5, spike result (2026-12-14, W126):**
  - **Linux, measured in the real shell** (`desktop/check.sh`, WebKitGTK through Wails 3.1.0): the window is a secure context and has `getUserMedia`, `MediaRecorder`, `AudioContext` and `AudioWorklet`. Asking for the microphone gets a **stream** (one audio track, which an `AudioContext` takes as a source; WSLg's virtual microphone; the context made with no rate asked ran at 44100 Hz, which is the context's rate and not shown to be the device's). Wails' Linux backend answers WebKit's permission request itself (default: allow; `Permissions` in the window options can deny). **Not measured: the samples themselves** (that they are sound, and what the context's rate is for a real device); the check accepts a stream (with a track that a context can take as its source), or `NotFoundError`/`NotReadableError` where a machine has no microphone or it is busy, and fails on `NotAllowedError`, a prompt left unanswered (8 s) or a missing API.
  - **macOS and Windows: read from Wails 3.1.0's source, not run** (no such machine here). macOS: the window's `Permissions` is consulted and the default is WebKit's own prompt; **a packaged app needs `NSMicrophoneUsageDescription` in its Info.plist** (Wails' manifest has `microphone_usage_description`), or the system refuses without asking. Windows: WebView2's permission request, answered by the window's `Permissions` (default: the WebView2 prompt). So all three are expected to offer `getUserMedia`, and the Go-side recording of §3.2 is **not** needed; what is left is to **run the same check on a Mac and a Windows machine** when the packaging (design 08) reaches them, and to put the usage description in the macOS bundle.
  - **What S2 builds on:** `getUserMedia` into an `AudioContext` (an `AudioWorklet` gives the samples and the level for the meter; `MediaRecorder` is not used, since it compresses and the take is saved as recorded, Q6). **The rate is still to be settled in S2, and is not the context's by default:** a context's `sampleRate` is its processing rate (it can be the output device's), and the engine may resample the microphone into it. S2 reads the track's own rate (`getSettings().sampleRate`) where the engine gives it, makes the context at that rate, and where it does not, says the rate the samples were taken at in the dialog (what the context ran at) and does not claim the device's. The spike measured both on Linux: **WebKitGTK reports the track's `sampleRate` as 0** (not said), so there the fallback is the only way, and the context ran at 44100 Hz (`mic_track_rate`, `mic_context_rate` in the check's report); the other two platforms are to be measured the same way.
- **Q6, decided:** save the take as recorded, at the microphone's rate; the rate for analysis is dealt with when the WAV copy is made (§3.3a).
- **Q7, decided:** each user gets their own prefix in S3, derived from the user's UUID (for example `users/<uuid>/`), named by the gateway, never typed by the user.
- **Q8, decided:** every authenticated user may upload, within the quota. A take is limited to 30 minutes by a setting (§3.3a).
- **Q10, decided:** spike Go libraries and `ffmpeg` on real MP3 and M4A files, then choose (§7).
- All questions are now answered. What remains is to build in the order of §6.
