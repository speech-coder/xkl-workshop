# Design 05 — Sync between desktop and cloud

*Q44: the cloud stores the contents of `~/.mxklab`, syncs between devices, and holds corpora that cloud analysis reads. You asked for a design; this is the first one, deliberately simple.*

## Shape of the problem

Two or more **replicas** of one user's tree (02): each desktop's `~/.mxklab`, and the cloud's `users/<id>/`. Each replica is run by an orchestrator with a catalog (04). Sync is the orchestrators comparing catalogs and exchanging objects, using the same storage API as everything else.

```
 desktop orchestrator ──(device bearer token)──► cloud orchestrator (through Caddy)
   local catalog                                   cloud catalog
   sync state: last-synced rev/hash per path       change feed since N
```

No new transport and no push channel: the desktop initiates, always.

## Two classes of object

| Class | Examples | Behaviour |
|---|---|---|
| **JSON objects** | settings, workspaces, annotations, annotation schemas, metadata | Small, versioned, carry revisions and server provenance; conflicts are possible |
| **Blobs** | waveforms | Large, effectively immutable, identified by content hash; a changed file is a new blob, so they never conflict |

## Algorithm (three-way, by revision)

For each path the desktop remembers the revision and hash at the **last successful sync** (the *base*). Comparing base, local and remote:

| Local vs base | Remote vs base | Action |
|---|---|---|
| unchanged | unchanged | nothing |
| changed | unchanged | upload (a normal write quoting the remote revision) |
| unchanged | changed | download |
| changed | changed | **conflict**, resolved by policy below |
| deleted | unchanged | propagate delete (tombstone) |
| deleted | changed | conflict; the change wins over the delete, by default |

Revisions, not file times, decide "changed": clocks on laptops are not trustworthy. The cloud's change feed (catalog sequence number) lets the desktop ask only for what changed since its last cursor.

## Conflict policy by kind (Q59)

| Kind | Policy |
|---|---|
| Volatile workspace state | Last write wins (it is a cursor and a zoom) |
| Settings and workspace structure | Keep the newer revision **and** keep the other as a conflicted copy, shown to the user once |
| **Annotations** | **Never overwrite.** Keep both: the other side becomes `<name>.conflict-<device>-<time>.annot.json`, flagged in the UI, and the user picks or merges by hand |
| Annotation schemas | Same as annotations |

Annotation ids (W8) make a real item-level merge possible later (O5). The conflicted-copy approach is chosen now because it loses nothing and needs no merge logic.

## What syncs

- Settings, workspaces, annotations, schemas, metadata: always, once cloud mode is on.
- **Waveforms**: large, so **selective, per corpus**, off by default (Q59). A corpus marked "cloud" has its waveforms uploaded; a corpus marked "local" never leaves the machine. Cloud analysis requires the waveform to be in the cloud.
- Derived caches (`.xkl/blobs`) and history never sync as content: history is rebuilt from revisions the server already holds; the cache is disposable.

## When it runs

Manual "Sync now"; on login; on opening a workspace; at an interval while online and in cloud mode. Offline work needs no queue because the catalog diff **is** the queue. Interrupted transfers resume: blobs by ranged upload through the gateway, JSON objects are small enough to retry.

## Mode switching and accounts (Q58)

- Local-only is the default. The banner says so.
- Logging in binds this desktop profile to **one** cloud account (recorded in the sync state). The first sync uploads the local tree, merging with whatever the account already holds; ids are UUIDv7, so independent creations never collide.
- Logging in as a *different* account on the same profile is refused unless the user explicitly unbinds, because it would mix two people's data.
- Logging out stops sync and keeps the local tree.

## Deletion

Soft deletes: a tombstone propagates; the objects stay recoverable from history for the retention period (Q49, Q67).

## Failure behaviour

The cloud may be unreachable for days; local work continues. A sync that fails midway is safe to repeat: every operation is idempotent by revision and hash. A device that was offline past its 30-day grant must log in again before syncing; its local data is untouched.

## Testing

A simulator with two replicas, a fake clock and injected network faults, and the properties: after any interleaving of edits and syncs, both replicas converge or hold a conflicted copy; no annotation is ever lost; repeated sync is a no-op; interrupting any step and re-running reaches the same end state. Each property is run against a deliberately broken sync (for example one that overwrites on conflict) to show it fails.

## Out of scope

Real-time collaboration, item-level merge, sharing between users, peer-to-peer sync between desktops.

## Open points

Q58, Q59, Q60, Q67.
