# Troubleshooting the desktop app on Linux

The desktop app (`desktop/`) shows the page in GTK and WebKitGTK, which load at run time and need
GStreamer for sound. A minimal Linux install, and WSL2 in particular, often lacks part of it. This
page lists what has gone wrong, how to tell, and what fixed it.

## The window freezes when audio plays

**Seen:** play a word (click an interval, press `p`), play a few more, switch lane, and the whole window
stops answering: clicks, selection, playing. After a while it comes back. Hover labels and the time
readout stop too, so it is the window and not one control.

**Cause:** WebKit's audio element runs on GStreamer, and the install lacked the `plugins-bad` package
(and the decoders and sound output). The terminal where the app was started printed:

```
WebKit wasn't able to find a WebVTT encoder. Subtitles handling will be degraded unless gst-plugins-bad is installed.
GStreamer element fakevideosink not found. Please install it
```

**Fix** (Debian, Ubuntu, and WSL2 with either):

```sh
sudo apt install gstreamer1.0-plugins-bad gstreamer1.0-libav gstreamer1.0-pulseaudio
```

Then start the app again. On Ubuntu 26.04 this was the cure: `plugins-base` and `plugins-good` were
installed already, and these three were not. On other distributions the packages are the GStreamer
"bad" plugins, the libav plugin and the PulseAudio sink (Fedora: `gstreamer1-plugins-bad-free`,
`gstreamer1-libav` from RPM Fusion; Arch: `gst-plugins-bad`, `gst-libav`). Those names are not tested here.

**To check:** `gst-inspect-1.0 fakevideosink` should describe the element, not say "No such element".
(`gst-inspect-1.0` is in `gstreamer1.0-tools`.)

## No sound under WSL, or the window stops answering until you switch away and back

**Seen** (WSL 3.0.5, WSLg 1.0.79, 2026-12-20): Play works a few times, then makes no sound. The page says "The sound
did not start" or "The sound could not be played", followed by a sentence about WSLg. At
times the whole window stops answering after Play; switching to another Windows application and back brings it back, and
every click made meanwhile happens at once. The terminal shows, at the moment of Play:

```
[ALSOFT] (EE) Failed to connect PipeWire event context (errno: 112)
```

**Cause:** not the app ([microsoft/wslg#1546](https://github.com/microsoft/wslg/issues/1546)). WSLg sends Linux sound to Windows through its Remote Desktop client, and when that client stops
reading, WSLg's own PulseAudio blocks writing to it and hangs. Every Linux app is then silent. GStreamer falls back to
OpenAL, which is where the `ALSOFT` line comes from. It sometimes recovers on its own.

**Fix:** press **Reset sound**, in the toolbar beside **Checks** (also beside the red message). It is there only under WSLg,
and runs the script below with `--force`: it restarts the server whether or not the script would find it stuck, which cuts
what other Linux programs are playing. The app stops what it was playing, and the next Play starts afresh (usually within
15 s, at most a few minutes). If the window itself has stopped answering, the button cannot take the press: use a terminal.

Or from a WSL terminal, in the xkl-workshop folder:

```sh
desktop/wslg-audio-reset.sh --force   # restarts it; without --force, only if the script finds it stuck
```

It needs nothing else closed. Without the script, from Windows PowerShell: `wsl --system -e pidof pulseaudio`, then
`wsl --system -u root -e kill -9 <that number>` (a plain `kill` is ignored while it is stuck). `wsl --shutdown` also
works, but closes every WSL application.

**To check:** `python3 -c "import socket; s=socket.socket(socket.AF_UNIX); s.settimeout(3); s.connect('/mnt/wslg/PulseServer')"`
fails with "Resource temporarily unavailable" while it is stuck (it may also connect and then never answer; the script
checks both).

## What to look at first for any problem

- **Run it from a terminal.** WebKit and GStreamer say what is missing there, not in the window.
- **`502` on `/api/analyze` in the log** means the DSP service (`xkl-ws`) did not answer. Check that it is
  built (`~/xkl-ws/build/xkl-ws`, or `WS_DIR`) and that it starts; see `desktop/README.md`.
- **Run the self-check** with `desktop/check.sh`: it drives the real window and says which check failed.

## Still stuck

Open an issue with the terminal output from starting the app, the output of `gst-inspect-1.0
fakevideosink`, and the distribution and version (`cat /etc/os-release`).
