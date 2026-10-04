# Running the cloud shape on the VPS

**Status: a plan with a tested core, not a record of a deployment.** Nobody ran this on the VPS. What was tested
is marked; everything else is what the pieces are meant to do, and the last section lists what is still open.

## Who listens where

```
internet ─► Caddy :443
              ├─ /auth/*  ─► tiny-auth-ws   127.0.0.1:<AUTH>
              └─ /api/*   ─► (forward_auth to /validate) ─► orchestrator   127.0.0.1:<API>
                                                               ├─► xkl-ws   127.0.0.1:<WS>    (analysis)
                                                               └─► Garage   127.0.0.1:3900    (S3: users' objects)
```

Every service listens on **loopback**. Only Caddy is reachable from outside, and the firewall needs nothing but 80
and 443 for this. **`xkl-ws` is not in the Caddyfile**: it has no authentication and reads the `file://` URI it is
given, so it is reached only by the orchestrator, on the same host. The port appears in two places, `xkl-ws`'s own
command line and the orchestrator's `services` entry, and nowhere else.

Pick the three ports so they do not collide with what runs there (`ss -ltnp`). The Caddyfile has NetBird blocks,
commented out, that use `127.0.0.1:8080` and `:8081`, which are this repository's development ports for the
orchestrator and `tiny-auth-ws`; if NetBird runs locally, choose others.

## `xkl-ws`

It takes the address on the command line (xkl-ws `--listen HOST:PORT` and `--config`; needs a build that has them: the
`listen-argument` branch of `xkl-ws`):

```sh
/opt/xkl-ws/build/xkl-ws --config /etc/xkl-ws/config.yaml --listen 127.0.0.1:3000
```

`--listen` states the address, so a stray `0.0.0.0` in the file cannot win; the desktop shell passes the same flag
with `127.0.0.1` and a free port, and a server that really should listen on every interface would say `0.0.0.0:<port>`
here, on purpose. The file still carries everything else, above all
`custom_config.s3`: the shipped values point at a development S3 (`localhost:9000`, `devkey`). On the VPS they need
Garage's endpoint, region, bucket and a key made for it; keep the file readable only by the service's user, because
it holds the secret key.

A systemd unit, **untested**:

```ini
[Unit]
Description=xkl-ws DSP service
After=network.target

[Service]
User=xklws
ExecStart=/opt/xkl-ws/build/xkl-ws --config /etc/xkl-ws/config.yaml --listen 127.0.0.1:3000
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

`ProtectSystem=strict` makes the filesystem read-only for the service; if it needs to write somewhere (its log file,
a cache directory) add that path to `ReadWritePaths=`, which I have not checked. Install it as
`/etc/systemd/system/xkl-ws.service`, then `systemctl enable --now xkl-ws`.

## The orchestrator

Same port as above, in its configuration (the `api/config.yaml` shape):

```yaml
services:
  - name: xkl-ws
    base_url: "http://127.0.0.1:3000"
    health: "/health"
```

The cloud settings (verify mode over the Garage bucket, the issuer and keys file of `tiny-auth-ws`) are in
`api/README.md` and `docs/design/02-architecture-and-trust.md`; `dev.sh` with `AUTH=1` is a working example of the
whole set on one machine. If the orchestrator runs in Docker, `127.0.0.1` inside the container is the container: use
host networking, or bind `xkl-ws` to the Docker bridge address and keep the firewall closed to everything else.

## Caddy

The app's site uses the `xkl_app` snippet from `tiny-proxy-ws` (`snippets/xkl-app.caddy`), with
`XKL_AUTH_UPSTREAM` and `XKL_API_UPSTREAM` set to the loopback addresses of `tiny-auth-ws` and the orchestrator. The
snippet strips any client-supplied identity header and sets it only from `forward_auth`. It has a test against a
real Caddy (`tiny-proxy-ws`). Nothing in the Caddyfile mentions `xkl-ws`.

## After deploying, check

```sh
ss -ltnp | grep -E 'xkl-ws|:3000 '          # 127.0.0.1:3000, not 0.0.0.0 and not *
curl -s http://127.0.0.1:3000/health        # 200 from the host
curl -s -m 3 http://<public-ip>:3000/health # must fail from outside, and from the host's own public address
curl -s https://<site>/api/health           # 200 through Caddy
curl -s -o /dev/null -w '%{http_code}\n' https://<site>/api/store/list   # 401 without a session
```

## What was tested

- The flags and their errors, the loopback binding, and that the override path gives the **same analysis response,
  byte for byte,** as the file's own listener: `xkl-ws` tests (`tests/cli-test.cpp`) and a run of the real binary.
- Loopback-only is real on the development machine: with `--listen 127.0.0.1:N` the service answers on `127.0.0.1` and the
  connection is refused on the machine's network address.
- The proxy behaviour (`xkl_app`) against a real Caddy, and the whole cloud shape on one machine (`AUTH=1 ./dev.sh`,
  `scripts/auth-smoke.sh`, `scripts/e2e.sh`).

## What is not known

- **Nothing here ran on the VPS.** The unit file above, `ProtectSystem=strict` with the service's real write needs,
  and the user and paths are a sketch.
- **How audio gets from Garage to `xkl-ws` in the cloud.** The orchestrator's analysis routes resolve a corpus item
  to a `file://` path on a server folder, and verify mode keeps users' objects in the bucket. Whether and how those
  meet (a corpus folder on the VPS, objects copied down, or `xkl-ws`'s own S3 client reading the bucket) is not
  settled by anything I have read or run; decide it before treating analysis as available in the cloud.
- **What `xkl-ws` uses `custom_config.s3` for in production** (its waveform-state routes read and write documents
  there); I have not traced how that relates to the orchestrator's object store.
- **Resend, DNS and certificates** for the mail and the site: the operator's tasks, untouched here.
- A loopback-only `xkl-ws` is not private from other programs on the same host, and has no login: only keep
  untrusted code off that machine, or give it a Unix socket or a token later (design 02).
