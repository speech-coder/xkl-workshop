# Open questions — answer sheet

Numbers match `open-issues.md`; read the matching entry there for the options and reasoning. Each item gives the question, my recommendation if I have one, and a slot for your answer. Writing "agree" is enough where you accept the recommendation.

Items marked **(decide first)** block other work.

## Branding

- **Q1. Colour and lettering of the new "m".**
  Recommendation: reuse one of the five existing wordmark hues, or a neutral ink, so no theme or favicon palette has to change.
  Answer: Agreed. 

- **Q2. Keep the `xkl.theme` storage key unchanged?**
  Recommendation: keep it; renaming would reset every user's theme.
  Answer: Agreed. 

- **Q3. Spelling and the engine's name.** Is it "mxklab" everywhere, and is "xkl" still what users see as the name of the analysis engine?
  Answer: No change to the code. The display name is for the visible branding of the product, not the storage key, or the analysis engine name. The engine name is still "xkl" and the product name is "mxklab".

## Persistence, encryption, email, storage

- **Q4. One database or two? (decide first)** Two files: an authoritative application database and a disposable search-index database.
  Recommendation: two.
  Answer: Agreed. See also Q44.

- **Q5. Query layer and SQLite driver.**
  Recommendation: one implementation over Go's `database/sql`, with repository interfaces and a pure-Go SQLite driver.
  Answer: Agreed.

- **Q6. Encryption.** Which columns are encrypted, and where does the master key live on a laptop (OS keychain, a file, a passphrase)? What is the recovery story if the key is lost?
  Recommendation: encrypt email, IP, device label and event detail only; not settings or workspaces.
  Answer: Agreed, as long as we can have a way to audit/log and troubleshoot access for admins. See also Q44. 

- **Q7. Email tooling.** Use the real Mailpit for end-to-end tests, or write our own mock? Who owns the DNS for the Resend sending domain on officinavoce.it?
  Recommendation: real Mailpit, plus a small in-process fake for unit tests.
  Answer: Agreed

- **Q8. Recording namespaces and ownership.** Private per-user area, shared read-only corpora, or both? Who may write where?
  Answer: Initial version assume one user per corpus, for simplicity. Later, we can add shared corpora with read-only access for other users, and possibly write access for collaborators.

- **Q9. SQLite to Postgres migration.** Is desktop data ever migrated to the cloud, or only server data?
  Recommendation: one-way export/import of records, encrypted columns stay encrypted, devices and pending codes not migrated.
  Answer: Agreed. See also Q44.

## Authentication

- **Q10. Desktop identity. (decide first)** Options: (1) the desktop app logs in through the cloud account, and its local backend relays the email request; (2) a local-only identity with no email; (3) the user supplies their own SMTP settings.
  Recommendation: option 1, with an offline grace period for devices already logged in.
  Answer: Agreed. See also Q44.

- **Q11. Local single-user bypass** for development, tests and possibly desktop, default off.
  Recommendation: yes, as a loud config switch.
  Answer : Agreed.

- **Q12. Public sign-up or an allow-list of emails? (decide first)**
  Recommendation: allow-list first.
  Answer: Agreed.

- **Q13. Device identity and embedding.** Device = a server-issued random token in a cookie, with the browser user-agent used only as a display label. For Marimo, Streamlit and iframes, also support a bearer token with an allowed-origins list. Agree?
  Answer: Agreed.

- **Q14. The 30 days.** Fixed from login, or sliding with use? Re-authenticate before sensitive actions such as revoking a device?
  Recommendation: fixed, as worded in the request.
  Answer: Agreed.

- **Q15. Link and code.** Send both in one email? If the link is opened on a different device than the one that asked, show "type the code on your other device"?
  Recommendation: yes to both.
  Answer: Agreed.

- **Q16. "Last page before logging out."** Remembered per user, or per device?
  Recommendation: per device.
  Answer: Agreed.

- **Q17. Abuse limits.** Code lifetime, attempts, sends per address and per IP, lockout.
  Recommendation: about 10 minutes, 5 attempts, a handful of sends per address per hour.
  Answer: Agreed. See also Q44.

## Workspaces

- **Q18. Layout model. (decide first)** The mock-up mentioned in `auth-modules.md` is not in `docs/`. Can you supply it? Meanwhile I assumed rows and columns with draggable proportions. Is linking the time position of two panels (to compare speakers on one utterance) wanted?
  Answer: I will supply a mock-up. Yes, optionally linking time positions is wanted.

- **Q19. Route names.** `/workspace/:id` as written, or `/workspaces/:id`? Should a single panel be deep-linkable? Should the browser back button step through workspaces?
  Answer: use "workspaces" for a route that returns a list of workpaces, and "workspace" for a route that returns a single workspace. A single panel should be deep-linkable, and the browser back button should step through workspaces.

- **Q20. Where fetching code lives**, given that W17 forbids it inside `components/`.
  Recommendation: controllers in a separate module outside `components/`, panel components stay pure.
  Answer: Agreed.

- **Q21. Limits.** Maximum panels per workspace, and fetch only for visible panels, with one active panel receiving keystrokes?
  Recommendation: soft limit of 4 to 6.
  Answer: 6. with one active panel. 

- **Q22. Saving workspace state.** Debounced autosave plus save on tab hide; revision numbers; on a conflict between devices, ask the user?
  Answer: Agreed, see Q45.

- **Q23. Recordings from the local disk in the web version.** The browser cannot give the server a file path, so the file must be uploaded and the workspace references the uploaded copy. Acceptable?
  Answer: Agreed. The file must be uploaded via the orchestrator to the S3 bucket, and the workspace will reference the uploaded copy.

- **Q24. Microphone recording.** Raw uncompressed audio saved as WAV, which sample rate, naming, where saved, and a consent/licence prompt at the end of each recording?
  Answer: Agreed. 

- **Q25. Deleting recordings** that other workspaces or users reference.
  Recommendation: deleting a workspace never deletes recordings; recording deletion is a separate, guarded action.
  Answer: Agreed.

## Settings and preferences

- **Q26. Source of the analysis-settings schema.** Derived live from what `xkl-ws` reports it accepts, or a fixed list kept in the orchestrator?
  Recommendation: derived live; invalid stored values are flagged, never silently clamped.
  Answer: Agreed.

- **Q27. Override rules.** A workspace stores only the keys it changes and inherits the rest; copying between workspaces copies overrides, not resolved values. Agree?
  Answer: Agreed.

- **Q28. Do changes made inside a panel** (LPC order, curve checkboxes) save automatically into the workspace settings?
  Recommendation: no; add an explicit "make this the workspace default".
  Answer: Agreed.

- **Q29. "Searchable and indexable."** What searches do you expect to run over settings and workspaces?
  Answer: parameter names, workspace names, waveform file names, text tiers and point tiers labels, text transcriptions. 

- **Q30. Theme before login.** Keep `localStorage` as the first-paint cache, with the server value winning after login?
  Answer: Agreed. 

## Tier editing

- **Q31. File of record for tiers. (decide first)** (A) the TextGrid is authoritative, with an id sidecar; (B) a JSON file is authoritative and the TextGrid is written through; (C) TextGrid only, no ids, which breaks W8.
  Recommendation: A.
  Answer: canonical native JSON of record; TextGrid on demand only.

- **Q32. The five cumulative TextGrid files per recording.** Edit one canonical, most-complete file and regenerate the others; edit each file independently; or treat them as one logical set? How do the corpus authors produce them?
  Answer: See my answer in Q45 about the data model for the text tiers. 

- **Q33. Terminology.** Is a "text tier" a third kind of tier, or just the label on interval and point tiers?
  Answer: I meant the text transcription. 

- **Q34. Moving boundaries.** Should boundaries that coincide on different tiers move together? Refuse a move that would collapse an interval to zero length?
  Recommendation: linking off by default with a per-edit toggle; refuse collapses.
  Answer: They should move together. Ageed: we should refuse collapses.

- **Q35. Annotation schema.** One schema file per corpus; rules start as warnings and the user promotes them to enforced; suggestions bootstrapped from existing TextGrids; how much tolerance at the edges of a containing interval (exact, or within one frame)?
  Answer: exact. 

- **Q36. Time and file fidelity.** Seconds in a TextGrid refer to the file's native sample rate; write enough digits to land on the same sample; an unmodified file must be rewritten byte-identical; also accept UTF-16 and the short text format?
  Answer: Agreed.

- **Q37. Saving, undo and history.** Check the file's hash on save to detect outside changes; undo and redo within a session; keep the previous version in `.xkl/history/` and for how long; explicit save only, or also autosave?
  Answer: explicit save only, with undo and redo within a session. 


- **Q38. Who may edit, and attribution.** A fixed local user until accounts exist; afterwards per-corpus roles (owner, editor, viewer)?
  Answer: See my answer in Q45 about the data model for the text tiers.

- **Q39. Entering IPA.** A symbol palette, search by name, X-SAMPA conversion, or a mix? Which font for full IPA coverage?
  Answer: We should support choosing the symbol from the alphabet, choosing either X-Sampa or IPA. A corpus must use one or the other, not both. 
  Follow-up 2026-11-14 (W52): the font is **Charis SIL**, bundled; X-SAMPA first, IPA or X-SAMPA as a user setting when settings exist.


- **Q40. After someone edits a file in Praat,** annotation ids are re-matched by tier, start and end, then label; unmatched ones become new or are kept as removed, and a report is shown. Agree?
  Answer: Agreed, but see my answer in Q45 about the data model for the text tiers.

## Cross-cutting

- **Q41. Services and users.** Once users exist, may a user register an analysis service, or only the operator?
  Answer: An authenticated user for now can view and edit the text annotations, or record waveforms, or upload waveforms. Only the operator can register an analysis service.

- **Q42. Test infrastructure.** Postgres, Mailpit and Playwright in continuous integration. What should CI run, and where?
  Answer: Deferred. For now run services locally in development, or in the remote VPS on the same mesh network for Garage, and run Playwright tests in CI locally. 

- **Q43. Recording the decisions.** Each approved answer becomes a new W number in `decisions.md`, with the amendments to W3, W8, W10, W11, W12, W16 and W17 stated. Agree?
  Answer: Agreed.


## Design Questions

- **Q44. (decide first) Architecture: Desktop and Cloud.** First, simplify the design for the offline desktop app: we only allow a single user usage. For the desktop all settings and preferences are stored locally for the user running the app, e.g. /home/user/.mxklab (Linux) or c:\users\user\.mxklab (Windows). Text annotations, text annotation rules, schemas and waveforms are stored locally by default. Workspaces are stored locally by default. Choose a common human-readable schema for all configuration files, e.g. JSON, that can be read and written by both the desktop and cloud versions.

In the desktop app, the user can create and edit workspaces, record waveforms, and annotate text without any cloud interaction. 

The local-only mode should be clearly indicated in the UI, and users should be able to switch to cloud mode if they choose to log in.

The cloud version shall support storing the content of /home/user/.mxklab to the cloud (garage bucket folder with settings, preferences), sync between devices, and is required to analyze waveforms in corpora stored to S3, or creating corpora on S3. 

The desktop app shall not host the authentication service or the search service. 

The three web services on the cloud provide features not available using the desktop alone:

  - cloud storage (garage.officinavoce.it, s3, as implemented)
  - passwordless authentication (login.officinavoce.it, to do)
  - cloud storage search (search.officinavoce.it, to do)

  The authentication service and the cloud storage search service shall be siblings of the garage service, written in Go, packaged as docker images and behind the reverse proxy server, be responsible for a specific feature, can be developed and tested independently.

- **Q45. (decide first) Data model for text tiers.** 

Design an original data model for the text tiers, that shall be the native unique source of truth for the text annotation, and include all the necessary features that are outside of the scope of Praat annotation files (e.g. authorship, versioning, reference to schemas, annotation rules for nesting and containnment, annotation alphabet, annotation grammar...)

The text tiers, annotation rules and annotation alphabets are stored and validated as TypeScript classes, serialized via JsonSchema, validated with Zod.

All annotation logic, data model and validation schemas shall be programmed in TypeScript packages and run completely on the client-side inside Svelte components. A user shall be able to add a validate the complete annotation for a waveform in browser, in Svelte components. The client side shall provide the single source of truth for text annotation, and use server-side endpoints only to store the annotations and retieve them. 

The Praat text tier format and any other text annotation formats for different corpora are treated as different file formats that the original mxklab annotation objects can be exported to or imported from.
