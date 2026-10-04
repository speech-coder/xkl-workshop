#!/usr/bin/env bash
#
# Runs the spike and checks its report against what README.md records. Needs a display.
# Exit 0 only if every recorded finding still holds, including the recorded FAILURE of
# <audio> through the asset handler: if that starts working (a newer WebKitGTK or Wails),
# this says so, and the blob-URL workaround may no longer be needed.
set -uo pipefail
cd "$(dirname "$0")"
# The sidecar answers on port 3000. Anything already there would be mistaken for it (its
# health route is all that is asked), and the check would pass on a process it did not start.
if (exec 3<>/dev/tcp/127.0.0.1/3000) 2>/dev/null; then
	echo "port 3000 is taken (a stray xkl-ws?): stop it first, or this checks the wrong process" >&2; exit 2
fi
out=$(mktemp); trap 'rm -f "$out"' EXIT
go build -tags desktop,purego -o "$out.bin" . || exit 1
SPIKE_OUT=$out timeout 120 "$out.bin" >/dev/null 2>&1; rm -f "$out.bin"
python3 -I - "$out" <<'E2'
import json, sys
d = json.load(open(sys.argv[1]))
a = lambda k: d.get(k) or {}
checks = [
  ("IPC reaches Go",                         d.get("ipc_ping") == "pong:hello"),
  ("handler answers a GET in-process",       a("fetch_health").get("status") == 200),
  ("handler takes a 160 KB PUT",             a("put_blob").get("status") == 201),
  ("handler answers a Range with 206",       a("fetch_range").get("status") == 206),
  ("audio via blob URL plays and seeks",     abs(a("audio_fetch_into_blob_url").get("afterSeek", 0) - 3.5) < 0.1),
  ("audio via loopback http plays",          a("audio_loopback_http").get("duration") == 5),
  # The recorded limitation is WebKit's "source not supported" (media error code 4), not any failure,
  # and the handler really answered the element's own request (a Range other than the page's own
  # 0-99 fetch, with 200 or 206): a 404 also ends in code 4, and is not this limitation.
  ("RECORDED FAILURE: audio via handler (code 4)", "audio error code 4" in str(a("audio_through_handler").get("error", ""))),
  ("  ...after the handler answered the element's request fine", any(
      r["Path"] == "/api/store/blobs/spike/tone.wav" and r["Range"] not in ("", "bytes=0-99") and r["Status"] in (200, 206)
      for r in d.get("handler_saw", []))),
  ("sidecar listed by the orchestrator",     bool(a("sidecar_via_orchestrator").get("services"))) if "sidecar_via_orchestrator" in d else ("sidecar skipped (xkl-ws not built)", True),
  ("sidecar stopped with the window",        a("sidecar_stopped_with_the_window").get("process_gone") is True) if "sidecar_stopped_with_the_window" in d else ("sidecar skipped", True),
]
bad = 0
for name, ok in checks:
    print(("ok    " if ok else "FAIL  ") + name); bad += not ok
sys.exit(1 if bad else 0)
E2
