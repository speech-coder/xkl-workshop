# desktop: the Wails shell (W51)

The SPA in a native window with the orchestrator inside the same process. The window's asset
handler is the SPA's files and, under `/api/`, `api/app`'s handler called directly, so **no
port is opened for the app**. A nested Go module, so Wails never enters the server's
dependency graph (`../api` is a `replace`). Linux only so far, and not yet an application:
no packaging, signing, keychain or cloud sign-in.

```sh
desktop/build.sh                        # SPA into desktop/web, then the binary (no cgo, no GTK headers)
desktop/xkl-workshop-desktop            # data in $XDG_DATA_HOME/mxklab (corpus/, objects/, catalog.db); see W53
desktop/xkl-workshop-desktop -data D -ui ../ui/build     # another folder; the SPA from a folder, not the embedded copy
desktop/xkl-workshop-desktop --version  # one line: product, version, system (a release is stamped with -ldflags "-X main.version=TAG")
desktop/xkl-workshop-desktop -check-headless   # no window: starts xkl-ws, checks one analysis of a tone it makes, exits 0 if all is well
# Windows, built with -ldflags "-H windowsgui": no console of its own. Started from a terminal it prints there; started from the
# Start menu it writes mxklab.log in the data folder (kept to two runs, mxklab.log.1 the earlier). See W136.
desktop/check.sh                        # the real SPA in the real window, checked (below)
```

**Trouble on Linux** (the window freezes when audio plays, missing GStreamer plugins): see [docs/troubleshooting-linux.md](../docs/troubleshooting-linux.md).

**Title-bar buttons.** On Linux the title bar is GTK's, and what it shows comes from its `gtk-decoration-layout`
setting, which GNOME defaults to `appmenu:close`: a window with only a x (WSLg, a bare compositor). At start the
shell changes that setting for its own windows to `appmenu:minimize,maximize,close` (`windowbuttons*.go`), but only
where the layout has a close button and neither of the others, so a layout someone chose is left alone. A
`settings.ini` does not do it on this system (GNOME's own setting wins), which is why the app asks GTK itself, in the GTK
the binary was built with (GTK 4, or GTK 3 with `-tags purego,gtk3`), chosen by build tag and never by what is installed.
macOS and Windows draw their own title bars. Tested: the layout rule (13 cases), and in-process against the real
GTK that the value goes in and comes out (`windowbuttons_linux_purego_test.go`); in the running app the layout
read `appmenu:minimize,maximize,close` after start; the real-GTK test passes in both the GTK 4 and the GTK 3 build.
**Not seen: the buttons themselves**, because a Wayland window
cannot be captured here.

**F11** toggles between full screen and the normal window (`keyBindings` in `main.go`; in a browser it is the
browser's own). Tested: the binding calls `ToggleFullscreen` (`fullscreen_test.go`), and calling it on a running window
took it from 1280x860 to the whole 1920x1200 screen, `_NET_WM_STATE_FULLSCREEN` set, and back. **Not tested: a real
F11 key press** (WSLg does not deliver synthetic X key events to the window, so none could be sent here).

- `main.go` is the shell. `ui.go` serves the built SPA (a file as itself, any other path as `index.html`).
  `sidecar/` starts and stops `xkl-ws` (found by `sidecar.Find`: `$WS_DIR` if set, else `xkl-ws/` beside the executable, inside a macOS bundle `Contents/Resources/xkl-ws/`, else the checkout at `~/xkl-ws/build/`) and ends it with the shell,
  even on `kill -9` (parent-death signal on Linux, job object on Windows, a watcher shell on macOS). `spike/` is the earlier experiment (below); `-tags desktop` leaves the cloud
  identity out; `-tags purego` is Wails' library-loading Linux backend. A window needs a display (WSLg works).
- **Audio.** WebKitGTK will not play `<audio>` from the shell's own scheme (below), so the SPA fetches the bytes
  into a `blob:` URL on the first play wherever the page is not served over http(s)
  (`ui/src/lib/audio/source.ts`, used by `WaveformLane`). In a browser nothing changes.

## The one port: `xkl-ws`

The app itself opens no port, but the DSP sidecar does. It has no authentication and reads the `file://` URI a
caller gives it, so it must not be reachable from the network, and it must not depend on a port some other local
service may already hold. So the shell:

- picks a **free loopback port** itself (`sidecar.FreePort`) and starts `xkl-ws` with **`--listen 127.0.0.1:N --config
  <checkout>/config/config.yaml`** (`sidecar.StartLoopback`). `--listen` listens on `127.0.0.1:N` whatever the
  config file says, so nothing is written anywhere and the checkout's own listener address (and a service already on
  3000) does not matter. This needs an `xkl-ws` built with `--listen` (xkl-ws branch `listen-argument`); an older one
  ignores the argument, and the shell's error says so and what the sidecar printed;
- tries again with another port, up to three times, if the sidecar dies while starting (the gap between choosing a
  port and binding it);
- then **checks** that nothing answers on this machine's other addresses (`sidecar.RequireLoopbackOnly`) and refuses
  to run if something does, in case a build ignored the argument in a way that exposed it.

`check.sh` starts a stand-in web service on port 3000 first, as a developer's machine often has one. (`spike/` still
uses 3000.) On a server the same flag takes the address from its unit file (`--listen 127.0.0.1:<port>`, or `0.0.0.0:<port>` when that is meant): see
`docs/deployment-vps.md`.

Loopback is not the same as private: other programs on this machine can still call the sidecar (and, in principle, so
can a web page in the user's browser; not tried). Closing that needs a Unix socket or stdio instead of TCP, or a launch
token like the orchestrator's guard (design 02). Not done.

## The window's size

It opens at 80% of the width and height of the screen it is on (never under 1100x700 unless the screen is smaller,
never over the screen), centred where the display system lets it be. It was a fixed 1280x860, which on a 3840x2400
panel that does not scale (WSLg over a high-resolution Windows monitor reports a scale of 1, so those are real
pixels) was a third of the width. `-size 1600x1000` sets it by hand, in the display system's own units, and
`-size auto` is the default. The check keeps 1280x860 whatever the screen, so its measurements do not depend on it.
Measured here: the monitor is reported as `rdp`, 3840x2400, scale 1, and the window comes up 3072x1920 (and
1600x1000 with `-size 1600x1000`), twelve runs in a row. The size is applied when the window is first shown:
asked for earlier, GTK sometimes does not have the window yet (seen once in four runs, as `GTK_IS_WINDOW` criticals).
The page is zoomed too (`-zoom auto|1.5`), because a display system that does not scale draws the page as it would
look on a 1920-pixel screen: on that 3840x2400 panel the text was half the size a person there expects, and the
column of lanes (limited to 1800 px) sat as a block in the middle of the window. Auto is the smaller of
width/1920 and height/1080, down to a quarter step, between 1 and 2.5, and 1 when the display system's own scale is
1.5 or more (it has done it). Here: x2. It is the webview's own zoom, so the page sees a viewport of 1536x940 and a
`devicePixelRatio` of 2, and the canvases are drawn sharp (measured: -zoom 1 gives 3072x1881 at 1; 2 gives
1536x940 at 2; 1.5 gives 2048x1254 at 1.5). The title bar is GTK's own (a header bar in GTK's pixels, 39 high here), so it is sized by the same factor through a GTK style rule (`windowtitlebar.go`): height, title font and button icons. Measured: the bar is 39, 58, 78 and 98 pixels at zooms 1, 1.5, 2 and 2.5, which is 39 times the zoom; at a zoom of 1 nothing is changed. What was not looked at: how the bar's text and buttons look at those sizes (the WSLg window cannot be captured here). Adjusting it while the window is open (Ctrl + and -) is not built, and the
chosen value is not remembered; both wait for a settings file.

## What it looks like

![The SPA in the desktop shell on Linux](../docs/screenshot-desktop.png)

The real SPA in the shell (Ubuntu 26.04, WSLg, WebKitGTK 2.52.6, 1280x860, Sand theme, 2026-11-14), on a synthetic
2.5 s vowel-like sound whose pitch glides from 130 to 210 Hz, so the jagged start of the F0 line is the sound's,
not the app's. Taken with `GDK_BACKEND=x11` and `xwd -id <window>`, because the default Wayland window cannot be
captured with the tools installed here. The design matches `docs/screenshot-2.png` (an older build, still named
"xklab", on another recording and zoom: compared by eye, not pixel by pixel).

One difference to know about: the header reads `16000 Hz`, where that screenshot reads `44,100 Hz`. The page formats
numbers with the system locale, and this machine has only `C.UTF-8`, which has no digit grouping. A normal locale
should group them; that was not tried. Not captured: the Light and Dark themes, other window sizes, a click on a lane.

## `check.sh`: the real SPA in the real window

Builds `ui/build`, writes a 4 s tone into a throwaway data folder, runs the shell with `-check`, which injects a
script into the page. The script looks at the page as a person would, presses **P** (play all) as a key, and posts
what it saw. Checked: served from `wails://`; no login card and no sign-out button (the desktop has no sign-in);
the recording is listed; analysed through `xkl-ws` (the header shows `4.00 s`, the page's default is 1 s); no error
on the page; the audio element has no source until the first play, then a `blob:` one, is playing, no media
error; then presses **t** and checks that "Go to time" opens as a dialog of the page's own, titled `Go to time`, with the
keyboard focus in its field, shows the recording's length (`4.000 s`), and that confirming `1.500` (seconds) moves the cursor to 1500 ms and closes it (the engine's
`window.prompt` is titled `JavaScript - wails://localhost/` in this window, which the page cannot change). It then double-clicks a label and checks that the view zooms to it, a
quarter of the recording wide with the label in the middle half of the lane, and clicks it to check that its end is drawn as a thin line
in every lane on the time axis (the waveform, spectrogram, energy and F0 from their pixels; the time axis and the tier lane as elements) and that the line goes when the cursor moves. After the zoom it checks, lane by lane, that no two labels overlap and the first box starts at the lane's left edge. It hovers a label and checks that it is shown whole in a layer of the theme turned over, inside its own lane (it must not cover the lane above), and gone when the pointer leaves. It then edits: F2 on a selected label opens a field with the label in it, Enter keeps the new text and marks it unsaved, Ctrl+S asks where in a dialog of the page's own, and saving a copy writes `_edited` beside the file with exactly the edited labels changed (the original untouched, compared byte for byte on disk); a second edit on the copy is saved in place without asking, and Ctrl+Z / Ctrl+Shift+Z undo and redo. It also moves a boundary: a drag shows the time and changes nothing until it is let go, undo and redo work on it, an arrow key on a focused handle moves it 1 ms, and once saved both sides of the boundary read back as the same new time while the other lane's boundary at that instant has not moved. Broken on
purpose, it fails: the audio adapter off (the element gets the `wails://` URL), the page deciding
it is signed out, and no `xkl-ws`. It refuses to run if port 3000 is taken, because a stray `xkl-ws` there would
be mistaken for the sidecar (that happened while this was written: see the PR).

**Not checked:** a person pressing keys (the key is dispatched by script); **sound**: playback advanced, nothing
was heard; the in-app look (no screenshot was taken); long recordings; first-press latency through the blob
fetch; what a second window does; packaging, an installer, a data folder chosen by the user.

# The spike (`spike/`)

The experiment that settled what W51 left open, kept because `spike/check.sh` still shows whether the findings hold
(including the recorded `<audio>` failure: if it starts to work, the blob adapter may no longer be needed).

```sh
go build -tags desktop,purego -o /tmp/spike ./spike && SPIKE_OUT=/tmp/spike.json /tmp/spike    # or: spike/check.sh
```

**Now on Wails `v3.2.0`** (2026-12-26). The findings below are from the first build, on `v3.1.0`. The app
keeps one instance per data folder with its own lock (`instance.go`), not with Wails' single-instance option.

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
| `xkl-ws` as a sidecar | **Works**: started from the shell in its own process group, answered `/health`, the orchestrator in the window listed its analyzers, and **on window close** it stopped (process gone, port closed). A hard kill of the shell (`kill -9`) first left it running; **fixed on Linux** with a parent-death signal (`Pdeathsig`), started from a goroutine that holds its OS thread because the signal follows the *thread* that forked the child. Tests (`sidecar_test.go`) kill a stand-in shell with SIGKILL, check `stop` ends the whole group, and check the sidecar survives the end of the thread that asked for it; each fails when its part is removed (including the naive start without the held thread). Confirmed with the spike and a real `xkl-ws`. **Windows** (W133): the sidecar belongs to a job object that kills on close, so `Stop` ends the whole tree and a hard kill of the shell ends it too; tested by running the Windows test binary on a Windows 11 host (`sidecar_windows_test.go`), and the package builds for Windows, macOS and Linux (`crossbuild_test.go`). **Not done: macOS** (no parent-death signal; needs the child to watch its parent, or a launcher): a hard kill of the shell leaves the sidecar running there. |

## Not established

- macOS and Windows: nothing here ran there. macOS WebKit may not share the custom-scheme media problem; check before assuming the blob workaround is needed everywhere.
- WebKitGTK on Ubuntu LTS 24.04 (the runtime that users will have): only 2.52.6 on 26.04 was tried.
- Audio **playback sound**: the elements were muted, and WSLg's audio path was not heard. Playback, seek and `currentTime` advancing were observed, not output.
- Long recordings through the blob workaround (memory, time to first sound).
- The real SPA in the window (the spike serves its own page), keychain, signing, packaging, CI.

## The Windows icon

`rsrc_windows_amd64.syso` puts `packaging/mxklab.png` in the `.exe` (resource 3, which Wails looks
for). `go build` links it by its name. After changing the picture, remake it in `desktop/`:

```sh
go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/winres/winres.json --arch amd64 --out rsrc
```

macOS builds its icon from the same picture while packaging (`scripts/package-desktop.py`).
