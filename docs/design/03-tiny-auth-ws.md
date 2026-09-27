# Design 03 — tiny-auth-ws: passwordless authentication service

*Replaces the earlier authentication design. Own repository, own Docker image, sibling of the Garage stack (Q69). Go with bbolt, one instance.*

## Responsibilities

Does: email one-time code and magic link; per-device 30-day grants; session validation for the proxy; signed identity tokens; allow-list; audit events; device list and revocation.

Does not: store settings, workspaces, annotations, or anything of the user's work; touch audio; know what the application is. Services behind it learn only a verified user id and device id.

## Requirements carried over from your answers

Allow-list sign-up (Q12), fixed 30-day device grant (Q14), code and link in one email, link bound to the requesting browser (Q15), device = server token not user-agent, bearer transport for embedded and desktop use (Q13), abuse limits about 10 minutes / 5 attempts / a few sends per address per hour (Q17), encrypt sensitive values with an admin audit and troubleshooting path (Q6), Mailpit for tests and Resend for production (Q7).

## Flow

1. **Challenge** `POST /auth/challenge {email}`. If the address is not on the allow-list the response is still identical (no enumeration); nothing is sent. Otherwise create a challenge holding a 6-digit code and a 256-bit link token, store only keyed hashes, email both.
2. **Verify** `POST /auth/verify {email, code}` or `GET /auth/link?token=…`. On a first login, or when the operator has published a new consent version, the card then shows the **consent texts** and requires explicit acceptance before any session exists; the acceptance (text ids, versions, time, device) is stored in the user record (11, Q75). Success creates the user record on first sight, creates a **device grant**, and returns the credential: an `HttpOnly`, `Secure`, `SameSite` cookie for browsers, or a bearer token in the response body for desktop and embedded callers.
3. **Validate** `GET /validate`, called by Caddy for every protected request. Returns 200 plus the signed identity token (see 02), or 401.
4. **Expiry** is 30 days **fixed** from login. After that, or on logout or revocation, step 1 repeats.
5. **First login** lands the user on `/settings`; later logins return to the last page *for that device* (Q16), which the application stores in `settings/user.json` per device id, not here.

## Storage (bbolt)

bbolt is a single-file, single-writer, single-process key-value store, which is exactly why this service runs as one instance.

| Bucket | Key | Value | Notes |
|---|---|---|---|
| users | keyed hash of normalised email | user id, email (encrypted), created, login count, last seen, verified-at, auth method | The hash is the lookup; the cleartext address is only for sending mail |
| allow | keyed hash of email | note, added by, time | Managed by the admin CLI; also loadable from YAML |
| challenges | challenge id | code hash, link-token hash, attempts, expiry, requesting-browser binding, IP (encrypted) | Swept after expiry |
| devices | hash of device token | user id, label (encrypted), created, **expires**, revoked, last seen | The 30-day grant |
| events | time-ordered id | kind, user id or none, detail (encrypted) | Append-only audit and error log |

bbolt has no native expiry, so a periodic sweeper removes expired challenges and grants. Hot backup uses bbolt's consistent snapshot, shipped to Garage on a schedule (a good use of the existing store).

Keys never live in the file: the encryption key and the hashing key come from the environment, injected as the Garage stack's credentials already are. Values carry a key id so rotation is lazy re-encryption.

## Admin path (Q6)

A command-line tool, `tiny-auth-cli` (the `-cli` suffix follows the repository naming, Q69), runs on the host (not exposed through Caddy): add or remove allow-list entries; look up a user by email (via the hash); list a user's devices and recent events; revoke a device; read the audit log; take a snapshot; erase a user across all services (11). Anything that decrypts personal data is a **logged, deliberate command** ("break-glass"), never a side effect of reading logs. Operational logs never contain codes, tokens or full addresses (Zen of Go §10).

## The signed identity token

Compact, signed with an Ed25519 private key; claims: user id, device id, issued-at, expiry (about a minute), issuer, key id. Verifiers use the public key. The verification code is a small shared Go library, `tiny-auth-lib`, used by the orchestrator and `tiny-finder-ws` (Q69), with tests that a tampered, expired, wrong-key or missing token is rejected.

## Security properties and their tests

| Concern | Design | Test (each also run against a deliberately broken build) |
|---|---|---|
| Guessable six digits | Short lifetime, 5 attempts then death, per-address and per-IP send limits, constant-time compare, keyed hash with the key outside the file | No attempt limit must fail the test |
| Account enumeration | Identical response and timing class for known and unknown addresses | Compare responses |
| Link on another device | Challenge bound to the requesting browser; elsewhere it says "type the code on your other device" | Open link without binding cookie |
| Credential theft from the file | Only hashes of tokens stored; email encrypted | Dump the file, find no cleartext |
| Forged identity | Signature check; proxy strips client copy | Forged header with and without session |
| Mail abuse | Per-recipient cap | Send flood |

Time and randomness are injected, so "day 29", "day 31" and "challenge expired" are tested without waiting.

## Email

A `Mailer` interface with SMTP (pointed at Mailpit in development and tests), Resend over HTTPS, and a recording fake for unit tests. End-to-end tests read the code from Mailpit's API. Resend needs a verified sending domain on `officinavoce.it` (DNS records you control) and its free-tier daily and monthly caps checked against expected sign-ups before launch (Q7 agreed; caps still to verify).

## Development and test bypass (Q11)

For interactive coding and automated tests, authentication can be switched off optionally, without removing or special-casing the code paths that production uses.

**Where the bypass lives: inside `tiny-auth-ws`, not in the other services.** In bypass mode `/validate` accepts every request and answers as a configured **dev user**, returning a properly *signed* identity token. The orchestrator and `tiny-finder-ws` therefore run unchanged: they still verify a signature, read a user id from claims and scope by owner. Only the email step is skipped. A bypass in each service would leave the real identity path untested, and the first sign of that would be in production.

| Mode | What it gives | Use |
|---|---|---|
| `off` (default) | Full email flow | Production, and the end-to-end suite that uses Mailpit |
| `dev-user` | Every request is the one configured dev user | Interactive coding; most Playwright tests |
| `dev-users` | The dev user can be picked per request (a header or query value, accepted **only** in this mode) from a short configured list | Tests of cross-user isolation in the gateway and the finder |

**Orchestrator on its own.** With no `tiny-auth-ws` and no Caddy, the orchestrator can run in the desktop-style single-user mode already designed in 02 (fixed local user, loopback only). That is the quickest loop for work on the application itself.

**Safeguards**, because a forgotten bypass is a full authentication failure:
1. Enabled only by an explicit setting *and* an environment variable, never by the config file alone.
2. Refuses to start if it is listening on anything but loopback or a configured dev hostname, or if the environment declares production.
3. Prints a banner at every start and on a timer, and adds a response header on every validated request; the SPA shows a visible "auth bypass" banner when it sees that header.
4. Never in a release image: the production image is built so that the setting is rejected, and a test asserts that starting it with the bypass on fails.
5. The dev users carry reserved ids that the allow-list and the real flow refuse, so a bypass identity can never be created in the real user store.

**In tests.** Go unit tests do not need the bypass at all: they inject a fake identity verifier. Playwright tests use `dev-user` for ordinary flows and `dev-users` for isolation, and a small, separate set runs the real flow against Mailpit so the login path stays covered.

## Local end-to-end test

The service sends to Mailpit with `TINY_AUTH_SMTP_ADDR=127.0.0.1:1025` and `TINY_AUTH_SMTP_INSECURE=1` (accepted for a relay on this machine only), and the code is read from Mailpit's inbox. Caddy (`tiny-proxy-ws`) calls `/validate`. No external account is needed; Resend is production delivery only. See the plan, L1–L3. Running the service against a real Mailpit is not yet done: its tests use in-process sinks.

## Licence

AGPL-3.0 (W49; the text is in the repository, PR #24). The login card, `tiny-auth-ui`, is MIT (decided 2026-11-12). The library that verifies its tokens, `tiny-auth-lib`, is MIT (decided 2026-11-12), so that the xkl repositories stay MIT. The AGPL is version 3 **only** (decided 2026-11-12).

## Frontend: the login card

A pure-props Svelte component (W17), kept in its own repository `tiny-auth-ui` per the naming rule, usable in the SPA, Marimo (anywidget), Streamlit and other hosts: takes the service base URL, brand name, and callbacks; fetches nothing itself. States: email, code, done, error, resend. Accessibility: one-time-code autofill, numeric keyboard, paste of six digits, focus management, live-region errors, help text on where the mail will arrive and what to do if it does not. Styled by the existing theme tokens so a host can restyle it.

## Desktop

Not hosted there. When a desktop user chooses to log in, the local orchestrator relays the challenge and verify calls to the cloud service and stores the bearer token in the keychain (02, Q58).

## Out of scope now

Passkeys (WebAuthn) are a natural later addition, since the model already grants per device. Roles and sharing (O5). Social login.

## Open points

Q55, Q56, Q67 (quotas), Q68 (privacy), Q69 (repositories), plus the Resend domain ownership item from Q7.
