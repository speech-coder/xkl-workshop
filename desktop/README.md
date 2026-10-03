# desktop — the Wails shell (spike)

**This is the L5 spike (W51), not the desktop application.** It exists to answer what W51 left
unverified, on Linux, before the shell is built on. A nested Go module, so Wails never enters
the server's dependency graph (`../api` is a `replace`).

```sh
cd desktop
go build -tags desktop,purego -o /tmp/spike .          # no cgo, no GTK headers needed
SPIKE_OUT=/tmp/spike.json /tmp/spike                   # opens a window, runs, writes the report, exits
```

It mounts `api/app`'s handler in-process as the Wails asset handler (no port), opens one
window whose page asks each question and reports what it saw, starts `xkl-ws` from
`$WS_DIR` (default `~/xkl-ws`) if it is built, and stops it when
the window closes. `-tags desktop` leaves the cloud identity out (W51); `-tags purego` is
Wails' own switch for its library-loading Linux backend. A window needs a display (WSLg works).

## What was found (2026-11-13, Ubuntu 26.04 under WSL2/WSLg, Go 1.27.3, Wails v3.1.0, WebKitGTK 2.52.6)

| Question | Result |
|---|---|
| Which Wails | `v3.0.0` and `v3.1.0` are tagged and not pre-releases; **pinned `v3.1.0`**. Linux defaults to GTK4 + WebKitGTK 6.0; `-tags gtk3` still exists in it. |
| Builds without `-dev` packages or cgo | **Yes, on Linux, with `-tags purego`**: Wails loads GTK and WebKit at run time. It built with no GTK/WebKit headers installed and also with `CGO_ENABLED=0`, and ran. The runtime libraries (`libgtk-4-1`, `libwebkitgtk-6.0-4`) must be on the user's machine. The default (cgo) build was not tried: it needs the `-dev` packages, which this machine lacks. |
| The cloud identity stays out | `go version -m` of the binary lists no `tiny-auth-lib`. |
| Calls from the page into Go (IPC) | **Works**: `Call.ByName('main.Spike.Ping', …)` returned its value. Bindings generation (`wails3 generate bindings`) was not tried. |
| Requests from the page to the in-process handler | **Works**: `fetch` GET, a 160 KB `PUT` (201), a `Range` fetch (206 with `Content-Range`), all answered by `api/app` with no port. |
| **`<audio>` through the asset handler** | **Fails**: `audio.error.code` 4 (source not supported), for the orchestrator's blob route, and equally for a plain handler answering 206 and one answering 200 with the whole body and a `Content-Length`. WebKit does send the request (`Range: bytes=0-1445`) and gets its answer, then refuses. Matches the open WebKit bug [146351](https://bugs.webkit.org/show_bug.cgi?id=146351) (media on a custom URI scheme). So the Range support the orchestrator has is not the problem and does not help here. |
| `<audio>` workaround: fetch into a `blob:` URL | **Works**: through the handler, `fetch` → `Blob` → `URL.createObjectURL` → `<audio>`: duration 5 s, seek to 3.5 s, played. Costs the whole file in memory (the SPA already decodes a whole recording for the waveform). |
| `<audio>` workaround: loopback HTTP server for audio only | **Works** (random port on 127.0.0.1, answers only with this run's token). It is a port, which the in-process design avoids; keep it only if the blob URL is not enough. |
| `xkl-ws` as a sidecar | **Works**: started from the shell in its own process group, answered `/health`, the orchestrator in the window listed its analyzers, and **on window close** it stopped (process gone, port closed). A hard kill of the shell (`kill -9`) first left it running; **fixed on Linux** with a parent-death signal (`Pdeathsig`), started from a goroutine that holds its OS thread because the signal follows the *thread* that forked the child. Tests (`sidecar_test.go`) kill a stand-in shell with SIGKILL, check `stop` ends the whole group, and check the sidecar survives the end of the thread that asked for it; each fails when its part is removed (including the naive start without the held thread). Confirmed with the spike and a real `xkl-ws`. **Not done: macOS** (no parent-death signal; needs the child to watch its parent, or a launcher) **and Windows** (a job object; `sidecar.go` also uses `syscall.Kill`, so it does not compile there yet). |

## Not established

- macOS and Windows: nothing here ran there. macOS WebKit may not share the custom-scheme media problem; check before assuming the blob workaround is needed everywhere.
- WebKitGTK on Ubuntu LTS 24.04 (the runtime that users will have): only 2.52.6 on 26.04 was tried.
- Audio **playback sound**: the elements were muted, and WSLg's audio path was not heard. Playback, seek and `currentTime` advancing were observed, not output.
- Long recordings through the blob workaround (memory, time to first sound).
- The real SPA in the window (the spike serves its own page), keychain, signing, packaging, CI.
