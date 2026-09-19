# Design 11 — Consent, retention and erasure

*From Q68: parameters in operator-edited config files; the operator can delete all data for a user across Garage objects, history, search index entries and **backups**; consent forms in the login flow, consent recorded in the user profile. Voice recordings and email addresses are personal data under EU rules; this document is a technical design, not legal advice, and the wording of consent texts needs a legal reader.*

## Two kinds of consent, kept apart

| | Who consents | To what | Recorded where |
|---|---|---|---|
| **Service consent** | The account holder | Terms of use and the privacy notice of the service, including storing their email and their uploaded recordings | `tiny-auth-ws`, in the user record, with the text version and the time |
| **Recording consent** | The person who was recorded (often not the account holder) | Use, sharing and retention of that voice recording | In each recording's metadata object (`xkl.recording-meta/1`, W8), as the licence, consent and retention fields already designed |

The LaMIT paper states that informed consent was obtained from all speakers; that statement belongs in the recording metadata of imported corpora. The login flow can only collect the first kind. The microphone recorder and the upload dialog collect the second (09), and an upload with no consent statement is allowed but flagged.

## Consent in the login flow

On first login, after the code is verified and before the first session is issued, the login card shows the current consent texts and requires an explicit confirmation. `tiny-auth-ws` stores, in the user record: the consent text ids and versions accepted, the time, and the device. When the operator publishes a new version, the next login asks again. The texts and their versions are operator configuration (YAML), not code. Consent is never preselected, and declining ends the login without creating the account.

## Configurable parameters (operator, YAML)

Retention of deleted objects and history; retention of audit events and failed-login records; maximum age of backups; inactivity period after which an account is flagged; which consent texts are required and their versions. Defaults are conservative. These sit with the limits of 04 (Q67) in the services' own config files, each validated at startup with every problem reported together.

## Erasure: delete everything about one user

One operator action, run from `tiny-auth-cli`, orchestrated across the services and driven by the verified user id:

1. **`tiny-auth-ws`**: remove the user record, devices, pending challenges, allow-list entry; optionally keep a minimal tombstone (a keyed hash of the address and the erasure date) so the address is not silently re-created and the erasure is provable.
2. **Orchestrator**: delete everything under `users/<id>/`, including every history revision, tombstoned objects and derived caches; remove the user's catalog entries.
3. **`tiny-finder-ws`**: delete all documents owned by the user and their postings.
4. **Backups**: see below.
5. A signed **erasure record** (who, what, when, which systems confirmed) is written to the audit log, without personal content.

The action is idempotent and reports per-system results, so a partial failure is visible and can be re-run. Because "who owns what" comes from the key layout (02), step 2 and step 3 are a prefix delete, not a search for the user's data. Objects the operator owns (the legacy `lamit/…` data) are outside any user's erasure; reassigning one to a user is a copy, so erasing that user later removes the copy.

## Backups (the hard part, Q74)

A backup is a point-in-time copy, and a copy of a bbolt file or a bucket snapshot cannot be edited cheaply. Options:

| Option | How erasure reaches the backup | Cost |
|---|---|---|
| **A. Bounded retention plus an erasure ledger** (recommended) | Backups expire after the configured maximum age. A ledger of erased user ids is kept outside the backups; **any restore replays the ledger** before the system is exposed. A person erased today is therefore gone from live systems at once, and gone from every backup no later than the retention limit | Simple. Data exists in old backups for up to the retention period, which the privacy notice must state |
| B. Per-user encryption keys (crypto-shredding) | Each user's objects are encrypted with a key kept in a separate store; deleting the key makes every copy, including backups, unreadable | Strongest, but adds key management, breaks server-side validation and search of encrypted content unless done inside the gateway, and complicates sync |
| C. Rewrite every backup on erasure | Open each backup, remove the user | Expensive, error-prone, and impossible for immutable storage |

**Decided (Q74): A**, with a short retention limit, and the same ledger applied to the search index when it is rebuilt from the store. The maximum backup age is an operator parameter; the privacy notice must state the value the operator sets. The shipped default is **30 days** (decided, Q82).

## Operator access and audit (Q6)

Reading personal data needs a deliberate, logged command. Operational logs never contain codes, tokens, full addresses or recording content. The erasure record and the consent records are retained as long as the law requires, separately from user data.

## Out of scope here

The legal text of the consent forms and privacy notice; lawful-basis analysis; data-subject access requests beyond "export everything for one user", which the same prefix layout makes straightforward and which could be added next to erasure.

## Open points

Decided: Q74 (approach A) and Q75 (two kinds of consent, operator-configured texts and versions, decline ends the login, withdrawal flags the account and offers erasure, which the operator performs). No open points remain.
