# mxklab — overview

The mxklab application brings the classic Klatt **xkl** speech-analysis program, a desktop application from the Motif era, to the web. An analyst opens a recording in the browser and sees the waveform, spectrogram, pitch, energy and annotations lined up on one time axis. Clicking anywhere shows the spectrum and formants at that instant.

## mxklab architecture

The mxklab application is made of three cooperating components, plus the speech corpora they analyze:

```
   ┌────────────────────────────────────────────┐
   │  xkl-ui          the browser application   │
   │  waveform · spectrogram · pitch · energy   │
   │  annotation tiers · spectrum · formants    │
   └─────────────────────┬──────────────────────┘
                         │
   ┌─────────────────────▼──────────────────────┐
   │  Orchestrator    the coordinating server   │
   │  corpus access · annotations · service list│
   └───────────┬─────────────────────┬──────────┘
               │                     │
   ┌───────────▼───────────┐   ┌─────▼────────────────────────┐
   │  xkl-ws               │   │  Speech corpora              │
   │  the analysis engine  │   │  local folders  ·  cloud (S3)│
   │  (former xkl desktop  │   └──────────────────────────────┘
   │  functions as a web   │
   │  service)             │      Further analysis services
   └───────────────────────┘      can be plugged in alongside xkl-ws
```

## Accomplishments

- **The desktop program now runs as a web service.** The analysis from the original Motif application was moved into **xkl-ws**, a standalone service. It reproduces the original program's measurements exactly (pitch, loudness and formant frequencies), and it adds new views the desktop version never had, such as pitch and energy contours.

- **A browser client built around one shared timeline.** Every display (waveform, spectrogram, pitch, energy, annotations) is drawn from the same time axis, so they stay aligned however far you zoom or scroll. It keeps the original program's keyboard shortcuts and look, offers three colour themes, and can display the labelled speech-event tiers used in phonetics research (including Praat annotation files).

- **An open server that is not tied to any one analysis tool.** The orchestrator discovers what each connected analysis service can do, so adding a new analyzer needs a configuration entry rather than a rebuild. Recordings are kept as ordinary folders of files, readable by Praat and other standard tools.

- **Corpora in local folders or in the cloud.** Recordings are served from a local folder today. A separate, working tool (`s3-go-client`) stores, lists and retrieves whole corpora on an S3-compatible cloud store; 1,200 files from one speaker corpus are already uploaded there.

- **Compact binary results for numeric data.** The analysis engine can return its results in Apache Arrow, a compact binary format that Python, DuckDB and other analysis tools read directly, instead of bulky text.

- **Carefully tested.** The orchestrator and browser client pass their automated test suites (340 tests for the client alone). The analysis engine is checked against the original program's own recorded results.
