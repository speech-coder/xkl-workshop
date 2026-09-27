# api — the xkl-workshop orchestrator

Go. Owns identity, corpora, annotation tiers, search, and the registry of DSP
services. Serves the SPA from `ui/` once built. **Contains no DSP**: `xkl-ws`
is a separate process (W2), and further analyzers register as further services
behind the same contract rather than linking in.

## Run

```sh
go build -o xkl-workshop . && ./xkl-workshop -config config.yaml

# a desktop build: no cloud identity, and none of the library that verifies it (W51)
go build -tags desktop -o xkl-workshop-desktop .
```

The config path is a flag, not a constant — the working directory is not part
of the deployment contract.

## Routes

| | |
|---|---|
| `GET /api/health` | this process only. Whether a DSP service is up is `/api/services`; a liveness probe that fails because a downstream is down turns one outage into everyone's |
| `GET /api/services` | registered services and the analyzers each **currently** offers, discovered from their `/capabilities` (W22) |
| `GET /api/corpus` | items, with which sidecars each has |
| `GET /api/audio/{id}` | the waveform, with range support so the SPA can seek |
| `POST /api/analyze` | forwarded to whichever service offers the analyzer |
| `POST /api/spectral-slice` | the cursor case: one frame at an exact time |

Analysis routes take an **item name**, not a path:

```json
{ "item": "utt001", "analyses": [{ "type": "energy" }] }
```

The orchestrator resolves it to a `file://` URI. That keeps the corpus layout
private to this process and keeps `xkl-ws` a pure function of
`(uri, analyses, params, range)` — C8. Everything else in the envelope is
passed through untouched, including the service's status codes: a `400` from
`xkl-ws` arrives as a `400`, because rewriting it would hide which layer
rejected the request.

## Adding a DSP service

An entry in `config.yaml` — name, base URL, health path. Nothing else. What it
can do is discovered by calling its `/capabilities`, so a registry entry cannot
go stale against the service it describes (W22).
