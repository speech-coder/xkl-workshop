#!/usr/bin/env bash
#
# Runs the real SPA in the real shell window and checks what the page saw: it opens signed-in
# with no login card, lists the recording, analyses it through xkl-ws, and plays it from a blob
# URL (the audio adapter, ui/src/lib/audio). Needs a display and xkl-ws built (WS_DIR, default
# ~/xkl-ws) from a version that takes --listen (the shell passes it). Builds ui/build first unless NO_UI_BUILD=1. Exit 0 only if every check held.
set -uo pipefail
cd "$(dirname "$0")"
# Another local web service on port 3000, as a developer's machine often has. The sidecar no
# longer uses a fixed port, so this must make no difference; with the old fixed 3000 it would
# have collided, or been mistaken for the sidecar. If 3000 is already taken, that is the decoy.
decoy=""
if ! (exec 3<>/dev/tcp/127.0.0.1/3000) 2>/dev/null; then
	python3 -I -m http.server 3000 --bind 127.0.0.1 >/dev/null 2>&1 &
	decoy=$!
	for _ in $(seq 1 30); do (exec 3<>/dev/tcp/127.0.0.1/3000) 2>/dev/null && break; sleep 0.1; done
fi
trap '[[ -n ${decoy:-} ]] && kill "$decoy" 2>/dev/null; rm -rf "${tmp:-/nonexistent-no-tmp}"' EXIT
[[ ${NO_UI_BUILD:-} == 1 ]] || (cd ../ui && bun run build >/dev/null 2>&1) || { echo "the SPA did not build" >&2; exit 1; }
tmp=$(mktemp -d)
go build -tags desktop,purego -o "$tmp/shell" . || exit 1
mkdir -p "$tmp/data/corpus"
python3 -I - "$tmp/data/corpus/tone.wav" <<'E2'
import sys, wave, struct, math
w = wave.open(sys.argv[1], 'wb'); w.setnchannels(1); w.setsampwidth(2); w.setframerate(16000)
w.writeframes(b''.join(struct.pack('<h', int(12000 * math.sin(2 * math.pi * 440 * i / 16000))) for i in range(16000 * 4))); w.close()
E2
# The annotations: an IPA tier (with combining marks) and its X-SAMPA twin, as Praat would write them.
python3 -I - "$tmp/data/corpus/tone.TextGrid" <<'E2'
import sys
tiers = [("ipa", ["ʃ", "ɛ", "tʰɪŋ", "b̥ɐ̃ʲ", "ɑ", "a", "ˈfɔːnətɪk", "kʷa˥˩"]),
         ("xsampa", ["S", "E", "t_hIN", "b_06~_j", "A", "a", "\"fO:n@tIk", "k_wa_T"])]
out = ['File type = "ooTextFile"', 'Object class = "TextGrid"', '', 'xmin = 0 ', 'xmax = 4 ', 'tiers? <exists> ', 'size = %d ' % len(tiers), 'item []: ']
for i, (name, labels) in enumerate(tiers, 1):
    out += ['    item [%d]:' % i, '        class = "IntervalTier" ', '        name = "%s" ' % name, '        xmin = 0 ', '        xmax = 4 ', '        intervals: size = %d ' % len(labels)]
    for j, lab in enumerate(labels, 1):
        out += ['        intervals [%d]:' % j, '            xmin = %s ' % ((j - 1) * 0.5), '            xmax = %s ' % (j * 0.5), '            text = "%s" ' % lab.replace('"', '""')]
open(sys.argv[1], 'w', encoding='utf-8').write('\n'.join(out) + '\n')
E2
timeout 90 "$tmp/shell" -data "$tmp/data" -ui ../ui/build -check "$tmp/report.json" >"$tmp/log" 2>&1
[[ -s $tmp/report.json ]] || { echo "no report; the shell said:"; grep -v "libEGL\|MESA" "$tmp/log" | tail -8; exit 1; }
# Was the other service on 3000 left alone, still there? ("external": it was not ours to watch.)
if [[ -z $decoy ]]; then DECOY=external; elif kill -0 "$decoy" 2>/dev/null; then DECOY=alive; else DECOY=dead; fi
export DECOY
python3 -I - "$tmp/report.json" <<'E2'
import json, os, sys
d = json.load(open(sys.argv[1]))
a = d.get("audio") or {}
timed = [k for k in d if k.endswith("_timed_out")]
pw = d.get("probe_widths") or {}
checks = [
  ("served from the shell's own scheme, not http",   d.get("protocol") == "wails:"),
  ("no login card (the desktop has no sign-in)",     d.get("login_card_shown") is False),
  ("no sign-out button",                             d.get("sign_out_shown") is False),
  ("the recording is listed",                        d.get("recordings") == ["tone"]),
  ("analysed through xkl-ws (4.00 s shown)",         "4.00 s" in (d.get("meta") or "")),
  ("no error on the page",                           d.get("page_error") is None and "exception" not in d),
  ("the element has no source before first play",    d.get("audio_src_before") == ""),
  ("then plays from a blob URL",                     (d.get("audio_src_after") or "").startswith("blob:")),
  ("and is playing, with no media error",            a.get("paused") is False and (a.get("currentTime") or 0) > 0.2 and a.get("error") is None),
  ("another service on port 3000 made no difference", os.environ.get("DECOY") in ("alive", "external")),
  ("the interface text is in IBM Plex Sans",        (d.get("ui_font") or "").startswith("\"IBM Plex Sans\"")),
  ("the annotation labels are in Charis SIL",        (d.get("annotation_font") or "").startswith("\"Charis SIL\"")),
  ("both faces really loaded (not just asked for)",  any(f.startswith("IBM Plex Sans") for f in d.get("loaded_faces", [])) and any(f.startswith("Charis SIL") for f in d.get("loaded_faces", []))),
  ("the IPA labels are all on the page",             all(x in (d.get("interval_labels") or []) for x in ["ʃ", "ɛ", "tʰɪŋ", "b̥ɐ̃ʲ", "ɑ", "kʷa˥˩", "t_hIN", "S"])),
  # The fallback itself: Plex has none of these symbols, so text in the UI stack must be measured
  # exactly as Charis alone; if the system's font had taken over it would not be (a few px apart).
  ("IPA in the UI stack falls back to Charis SIL",   abs(pw.get("ui_stack", -1) - pw.get("charis_alone", -2)) < 0.5),
  ("...and not to the system's generic font",        abs(pw.get("ui_stack", 0) - pw.get("generic", 0)) > 2),
  ("Go to time opens a dialog titled Go to time",    d.get("goto_title") == "Go to time"),
  ("...with the keyboard focus in its field",        d.get("goto_input_focused") is True),
  ("...showing how long the recording is (4.000 s)",  "4.000 s" in (d.get("goto_length") or "")),
  ("...and confirming 1.500 (seconds) moves the cursor to 1500 ms and closes it", d.get("goto_open_after") is False and "1500" in (d.get("cursor_label") or "")),
  ("a double-click on a label zooms in 4x (its length and half either side)", abs((d.get("dbl_zoom_ratio") or 0) - 4) < 0.2),
  ("...with the label in the middle half of the lane", abs((d.get("dbl_left") or 0) - 0.25) < 0.01 and abs((d.get("dbl_right") or 0) - 0.75) < 0.01),
  ("zoomed in, no two labels overlap and the first starts at the lane's left edge", (d.get("lane_boxes") or 0) >= 3 and d.get("lane_overlaps") == 0 and abs(d.get("lane_first_left") if d.get("lane_first_left") is not None else 999) <= 1),
  ("selecting a label draws its end as a line in the waveform, the spectrogram and the energy and F0 traces", all((d.get(k) if d.get(k) is not None else 999) <= 12 for k in ("end_line_wave", "end_line_gram", "end_line_energy", "end_line_f0"))),
  ("...and in the time axis and the tier lane",       d.get("end_line_time") is True and (d.get("end_line_tiers") or 0) >= 1),
  ("...and every one of those goes when the cursor moves", all((d.get(k) or 0) >= 60 for k in ("end_gone_wave", "end_gone_gram", "end_gone_energy", "end_gone_f0")) and d.get("end_gone_elements") == 0),
  ("nothing timed out",                              not timed),
]
bad = 0
for name, ok in checks:
    print(("ok    " if ok else "FAIL  ") + name); bad += not ok
if bad: print(json.dumps(d, indent=1))
sys.exit(1 if bad else 0)
E2
