# mxklab — implementation plan, version 2

*Draft for review, 2026-11-01, updated after answers Q46–Q69. Replaces the first plan. Source: `docs/auth-modules.md` as edited, your answers in `open-questions-answers.md` (Q1–Q45), and your follow-up decisions, including the `tiny-finder-sketch.go` skeleton. No code is proposed; each document is a design to review.*

## Decisions this plan rests on

1. **Native JSON is the file of record for annotations.** TextGrid and other formats are import/export only, on demand (Q31, Q45).
2. **No SQL.** The SQLite/Postgres design is withdrawn. Each service that needs persistent state (`tiny-auth-ws`, `tiny-finder-ws`, and the orchestrator's catalog) keeps its **own bbolt file**, never shared (W35); everything else the user authors is **JSON objects in Garage** (cloud) or in `~/.mxklab` (desktop).
3. **Three cooperating cloud services plus Garage** behind one reverse proxy: `tiny-auth-ws` (login), the **orchestrator** (storage gateway, analysis, sync), `tiny-finder-ws` (search). `xkl-ws` stays the DSP service.
4. **The orchestrator mediates all file I/O.** Browsers never talk to Garage. It validates, stamps provenance, versions, and triggers indexing on every save.
5. **Identity is carried by a signed header** set by the proxy after `tiny-auth-ws` validates the session. Services verify the signature; they do not trust a bare user-id header.
6. **Desktop is local-first and single-user.** Files live in `~/.mxklab`; no auth service, no search service. Logging in switches on cloud features and sync.
7. **All annotation logic lives in client-side TypeScript packages** (Zod, serialised as JSON Schema). The server stores objects and validates their *structure* against a schema they name.

## Documents

| # | Document | Covers |
|---|---|---|
| 01 | [branding](01-branding.md) | xklab → mxklab |
| 02 | [architecture-and-trust](02-architecture-and-trust.md) | Components, proxy routes, identity header, desktop versus cloud, key layout |
| 03 | [tiny-auth-ws](03-tiny-auth-ws.md) | Passwordless login service, bbolt, devices, signed identity |
| 04 | [storage-gateway](04-storage-gateway.md) | The JSON-object storage API in the orchestrator: schema check, provenance, versions, file proxy, index trigger |
| 05 | [sync](05-sync.md) | Desktop ↔ cloud replication |
| 06 | [tiny-finder-ws](06-tiny-finder-ws.md) | Search service specification and review of your sketch |
| 07 | [annotation-model](07-annotation-model.md) | The native annotation data model, schemas, rules, import/export |
| 08 | [tier-editing](08-tier-editing.md) | Edit mode in the Svelte client |
| 09 | [workspaces](09-workspaces.md) | Routes, the card grid from your mock-up, saved state |
| 10 | [settings-preferences](10-settings-preferences.md) | Settings and preferences scopes |
| 11 | [privacy-and-erasure](11-privacy-and-erasure.md) | Consent in login, retention, erasure including backups |
| 12 | [annotation-compare](12-annotation-compare.md) | Comparing two tiers or two annotations for one waveform, with differences highlighted (new request, from Q76) |
| 13 | [annotation-from-scratch](13-annotation-from-scratch.md) | Annotating a recording with no TextGrid: lane sets (LaMIT), creating one, the test that proves it, lane commands, the toolbar layout (draft 2026-11-26) |
| 14 | [json-source-of-truth](14-json-source-of-truth.md) | Moving the editor from TextGrid to the JSON annotation: where it lives, the wire, import and export, what goes, the proof (draft 2026-11-27) |
| — | [open-issues](open-issues.md) | What is settled, and the remaining questions |
| — | [open-questions-answers-2](open-questions-answers-2.md) | Your answers to Q46–Q69 |
| — | [open-questions-answers-3](open-questions-answers-3.md) | Your answers to Q63–Q77 |
| — | [open-questions-answers-4](open-questions-answers-4.md) | Answer sheet for the questions that remain |

## Build order

Because desktop is local-first and needs no accounts, the application can be built and used **before** any cloud service exists. That decides the order.

```
 Track A (application)                    Track B (services, independent)
 ─────────────────────                    ───────────────────────────────
 A1 branding
 A2 shared TS packages: schemas           B1 tiny-auth-ws + identity verifier package
 A3 storage gateway, local store,         B2 tiny-finder-ws: from sketch, multi-tenant
    schema validation, versions, catalog     (owner scoping, short terms, case)
 A4 router + panel extraction
 A5 workspaces + settings as JSON objects xkl-ws: http(s) audio reader (blocks cloud analysis)
 A6 annotation model + edit mode,
    then A7 annotation compare (12)
        │                                       │
        └────────────── C1 cloud deployment: Caddy, Garage store, login card ──────┘
                                  │
                                  C2 index hook (gateway → finder)   C3 sync
```

1. **A1 Branding**, small, first.
2. **A2 Schemas and TS packages**: the Zod/JSON Schema package comes first because the gateway, the client and the finder all depend on the shapes it fixes.
3. **A3 Gateway on local files**: the existing corpus read paths move behind a `Store` interface; JSON-object API with schema validation, provenance and revisions works against `~/.mxklab` only.
4. **A4–A6** follow, each shippable: split the 1,196-line page into routes and a panel; workspaces and settings as JSON objects; the annotation model and edit mode.
5. **B1 and B2** proceed in parallel in their own repositories (Q69) and are tested against stubs. The `xkl-ws` http(s) reader (Q57) is a third, small, independent task that must land before cloud analysis.
6. **C1 Cloud mode** wires everything behind Caddy with the S3 store. **C2** adds the index hook. **C3** adds sync.

## Local end to end first (added 2026-11-11)

Before any cloud deployment, the whole cloud shape runs on one machine, with real components and no account at any provider:

```
 browser ─► Caddy (tiny-proxy-ws, local Caddyfile) ─┬─► tiny-auth-ws  ─► Mailpit (SMTP, inbox on :8025)
                                                    ├─► orchestrator (verify mode) ─► xkl-ws
                                                    └─► SPA
```

| Step | Work | Needs |
|---|---|---|
| L1 | `AUTH=1` mode of `dev.sh`; local `Caddyfile` in `tiny-proxy-ws` and its test that a forged identity header never reaches an upstream (done: tiny-proxy-ws PR #1). The orchestrator's verify mode needs a bucket, not a folder, so the stack also runs a local Garage | Caddy, Mailpit and Garage (Docker) |
| L2 | `tiny-auth-ui` login card, wired into the SPA: 401 guard, consent step, bypass banner | L1 |
| L3 | Playwright: the real flow reads the code from Mailpit's API; two fresh allowed addresses (`DEV_EMAIL`, `DEV_EMAIL_EXTRA`) for two-user isolation (done: `scripts/e2e.sh`; the consent step is not covered yet) | L2 |
| L4 | `api/app` extracted from `package main` (W51) (done: `app.New`, `main` is a thin wrapper) | none |
| L5 | Wails spike on Linux (W51): in-process handler, IPC, `<audio>` Range requests, sidecar (done: `desktop/`; `<audio>` fails through the handler, blob URL works; see its README) | L4 |
| Later | CI matrix and signing; Resend in production (an account and a verified `officinavoce.it` are the operator's task, not a blocker here); keychain login relay; sync | |

No continuous-integration pipeline is needed for any of L1–L5 (Q42 stands).

## Repositories and names (Q69)

Naming rule: `-ws` web service, `-cli` command line, `-ui` user interface, `-lib` library, `-test` test suite.

| Repository | Contains |
|---|---|
| `xkl-ws` (exists) | DSP service. **New work: an http(s) audio reader**, required because cloud analysis reads audio from a presigned URL (Q57) and today it accepts only `file://` |
| `xkl-workshop` (exists) | Orchestrator (storage gateway, sync, analysis forward), the SPA, and the TypeScript annotation packages |
| `tiny-auth-ws` | Login service. AGPL-3.0 (W49) |
| `tiny-auth-lib` | Go library that verifies the signed identity token, used by every service behind the proxy. MIT (W49, decided 2026-11-12) |
| `tiny-auth-ui` | The embeddable login card (Svelte). MIT (W49, decided 2026-11-12) |
| `tiny-auth-cli` | Admin tool: allow-list, devices, audit, erasure |
| `tiny-finder-ws` | Search service. AGPL-3.0 (W49) |
| `tiny-proxy-ws` | Caddy configuration, production and local, with its tests (W50) |
| `tiny-finder-cli` | Crawl and index legacy objects, query from the terminal (replaces the sketch's `finderctl`) |

Each service ships as its own Docker image beside the Garage stack, with its own tests and release cadence.

## What changed from the first plan

| Earlier | Now |
|---|---|
| Auth middleware inside the orchestrator, SQL database | Separate `tiny-auth-ws` with bbolt; orchestrator only verifies a signed header |
| Two SQL databases (W11 split) | None. Search index is bbolt inside `tiny-finder-ws` and is rebuildable; auth is bbolt inside `tiny-auth-ws` |
| Workspaces and settings as table rows | JSON objects validated against named schemas |
| TextGrid as file of record, id sidecar | Native JSON; TextGrid on demand |
| Presigned browser uploads (W16) | Gateway proxies all file I/O |
| Server validates annotation rules | Server validates **structure** against the schema the object names; semantic rules run in the client |

## Existing decisions this amends (to be recorded as new W numbers once you approve the designs)

| Existing | Effect |
|---|---|
| W8 | `.tiers.json` becomes the native annotation file; the schema string convention (`xkl.tiers/1`) is kept, renamed to `xkl.annotation/1` (Q47). Per-annotation ids stand |
| W9 | The `tiers` package is no longer in the Go binary: annotation logic is client-side TypeScript |
| W10 | Same-basename layout kept; annotation file is native JSON; `meta.yaml` becomes JSON (one human-readable format, Q44) |
| W11 | SQLite index withdrawn; search is `tiny-finder-ws`, still a derived, rebuildable index |
| W12 | Superseded by `tiny-auth-ws` |
| W16 | Superseded: the gateway proxies uploads and downloads (Q46) |
| W17 | Kept; extended to the annotation packages |
| W21 | Repository layout grows a `packages/` workspace; `tiny-auth-ws` and `tiny-finder-ws` are separate repositories |

## Deliberately later

DuckDB/Arrow export of annotations (W19), sharing and merge between users (O5), roles beyond owner, desktop packaging itself (W3, W51), passkeys/WebAuthn as a second factor.
