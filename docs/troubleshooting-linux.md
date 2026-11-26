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

## What to look at first for any problem

- **Run it from a terminal.** WebKit and GStreamer say what is missing there, not in the window.
- **`502` on `/api/analyze` in the log** means the DSP service (`xkl-ws`) did not answer. Check that it is
  built (`~/xkl-ws/build/xkl-ws`, or `WS_DIR`) and that it starts; see `desktop/README.md`.
- **Run the self-check** with `desktop/check.sh`: it drives the real window and says which check failed.

## Still stuck

Open an issue with the terminal output from starting the app, the output of `gst-inspect-1.0
fakevideosink`, and the distribution and version (`cat /etc/os-release`).
