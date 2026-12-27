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
trap '[[ -n ${decoy:-} ]] && kill "$decoy" 2>/dev/null; chmod -R u+w "${tmp:-/nonexistent-no-tmp}" 2>/dev/null; rm -rf "${tmp:-/nonexistent-no-tmp}"' EXIT
[[ ${NO_UI_BUILD:-} == 1 ]] || (cd ../ui && bun run build >/dev/null 2>&1) || { echo "the SPA did not build" >&2; exit 1; }
tmp=$(mktemp -d)
go build -tags desktop,purego -o "$tmp/shell" . || exit 1
# Run first, so that a window run that leaves no report still has these said. The shell with no window (headless.go, version.go): the check a packaged build gets in CI, and --version
HEADLESS_OUT=$(timeout 120 "$tmp/shell" -check-headless 2>&1); HEADLESS_RC=$?
VERSION_OUT=$("$tmp/shell" --version 2>&1); VERSION_RC=$?
export HEADLESS_OUT HEADLESS_RC VERSION_OUT VERSION_RC
mkdir -p "$tmp/data/corpus" "$tmp/saved"
python3 -I - "$tmp/data/corpus/tone.wav" <<'E2'
import sys, wave, struct, math
w = wave.open(sys.argv[1], 'wb'); w.setnchannels(1); w.setsampwidth(2); w.setframerate(16000)
w.writeframes(b''.join(struct.pack('<h', int(12000 * math.sin(2 * math.pi * 440 * i / 16000))) for i in range(16000 * 4))); w.close()
E2
# The annotations: an IPA tier (with combining marks) and its X-SAMPA twin, as Praat would write them.
python3 -I - "$tmp/data/corpus/tone.TextGrid" <<'E2'
import sys
tiers = [("ipa", ["ʃ", "ɛ", "tʰɪŋ", "b̥ɐ̃ʲ", "ɑ", "a", "ˈfɔːnətɪk", "kʷa˥˩"]),
         ("xsampa", ["S", "E", "t_hIN", "b_06~_j", "A", "a", "\"fO:n@tIk", "k_wa_T"]),
         ("loose", ["1", "2", "3", "4", "5", "6", "7", "8"])]
out = ['File type = "ooTextFile"', 'Object class = "TextGrid"', '', 'xmin = 0 ', 'xmax = 4 ', 'tiers? <exists> ', 'size = %d ' % (len(tiers) + 1), 'item []: ']
for i, (name, labels) in enumerate(tiers, 1):
    off = 0.05 if name == "loose" else 0  # this lane's boundaries are 50 ms off the others': not the same instant
    out += ['    item [%d]:' % i, '        class = "IntervalTier" ', '        name = "%s" ' % name, '        xmin = 0 ', '        xmax = 4 ', '        intervals: size = %d ' % len(labels)]
    for j, lab in enumerate(labels, 1):
        out += ['        intervals [%d]:' % j, '            xmin = %s ' % (0 if j == 1 else (j - 1) * 0.5 + off), '            xmax = %s ' % (4 if j == len(labels) else j * 0.5 + off), '            text = "%s" ' % lab.replace('"', '""')]
# a landmark lane (a TextTier), item 4: three points, each inside a labelled ipa interval
out += ['    item [4]:', '        class = "TextTier" ', '        name = "LM" ', '        xmin = 0 ', '        xmax = 4 ', '        points: size = 3 ']
for j, (t, lab) in enumerate([(0.25, "V"), (1.4, "G"), (2.75, "Sc")], 1):
    out += ['        points [%d]:' % j, '            number = %s ' % t, '            mark = "%s" ' % lab]
open(sys.argv[1], 'w', encoding='utf-8').write('\n'.join(out) + '\n')
E2
printf 'schema: 1\ncontain:\n  - {child: loose, parent: ipa}\n  - {child: LM, parent: ipa}\n  - {child: LM, parent: "[ix]*"}\nsiblings:\n  - [ipa, xsampa]\nempty_means:\n  - {lane: ipa, means: silence}\n' > "$tmp/data/corpus/schema.yaml"  # the "loose" lane is 50 ms off the ipa lane: none of it is inside
cp "$tmp/data/corpus/tone.wav" "$tmp/data/corpus/zebra.wav"; cp "$tmp/data/corpus/tone.TextGrid" "$tmp/data/corpus/zebra.TextGrid"
# a second annotation of each recording (variant B): the recording then has two, which a page with several levels is for
cp "$tmp/data/corpus/tone.TextGrid" "$tmp/data/corpus/tone_B.TextGrid"; cp "$tmp/data/corpus/tone.TextGrid" "$tmp/data/corpus/zebra_B.TextGrid"
# a recording with no annotation at all: the page offers to make one from a schema
cp "$tmp/data/corpus/tone.wav" "$tmp/data/corpus/zzbare.wav"
# a second source (design 20, S1b): a folder kept in the data folder's sources.json, with a recording and its TextGrid of its own
mkdir -p "$tmp/other"; cp "$tmp/data/corpus/tone.wav" "$tmp/other/elsewhere.wav"; cp "$tmp/data/corpus/tone.TextGrid" "$tmp/other/elsewhere.TextGrid"
printf '["%s"]' "$tmp/other" > "$tmp/data/sources.json"
# a third folder, the one the shell answers in place of the folder dialog (Add folder…)
mkdir -p "$tmp/third"; cp "$tmp/data/corpus/tone.wav" "$tmp/third/afar.wav"; cp "$tmp/data/corpus/tone.TextGrid" "$tmp/third/afar.TextGrid"
# a recording in a folder that cannot be written to: its TextGrid is shown, and cannot be edited
mkdir -p "$tmp/data/corpus/zz/ro"; cp "$tmp/data/corpus/tone.wav" "$tmp/data/corpus/zz/ro/ro.wav"; cp "$tmp/data/corpus/tone.TextGrid" "$tmp/data/corpus/zz/ro/ro.TextGrid"; sed -i 's/name = "loose" /name = "" /' "$tmp/data/corpus/zz/ro/ro.TextGrid"; chmod 555 "$tmp/data/corpus/zz/ro"
# the editor the schema file is opened in: it returns at once, and three seconds later changes the file as a person's editor would
printf '#!/bin/sh\necho "$1" >> "%s/editor.log"\n( sleep 3; sed -i "s/^revision: .*/revision: 3/" "$1"; echo "# a person added this in an editor" >> "$1" ) >/dev/null 2>&1 &\n' "$tmp" > "$tmp/fake-editor"; chmod +x "$tmp/fake-editor"
XKL_CHECK_SAVE_DIR="$tmp/saved" XKL_CHECK_FOLDER="$tmp/third" MXKLAB_EDITOR="$tmp/fake-editor" XDG_CONFIG_HOME="$tmp/config" timeout 330 "$tmp/shell" -data "$tmp/data" -ui ../ui/build -check "$tmp/report.json" >"$tmp/log" 2>&1
[[ -s $tmp/report.json ]] || { echo "no report; the shell said:"; grep -v "libEGL\|MESA" "$tmp/log" | tail -8; echo "(the no-window check, run first, exited $HEADLESS_RC:)"; echo "$HEADLESS_OUT" | tail -8; exit 1; }
# Was the other service on 3000 left alone, still there? ("external": it was not ours to watch.)
if [[ -z $decoy ]]; then DECOY=external; elif kill -0 "$decoy" 2>/dev/null; then DECOY=alive; else DECOY=dead; fi
export DECOY
[[ -n ${KEEP_REPORT:-} ]] && cp "$tmp/report.json" "$KEEP_REPORT"
# The workspace (design 15, §5.4): the application quits and opens again on the same data folder (selfcheck_workspace.go). The first
# run sets up three views and waits for the page to keep them; one recording is then taken out of the folder; the second reports.
ws="$tmp/ws"; mkdir -p "$ws/data/corpus"
for f in tone.wav tone.TextGrid zebra.wav zebra.TextGrid zzbare.wav schema.yaml; do cp "$tmp/data/corpus/$f" "$ws/data/corpus/$f"; done
# view 2 of the workspace is on a recording of a second folder, which must come back from the kept workspace (design 20, S1b)
printf '["%s"]' "$tmp/other" > "$ws/data/sources.json"
XKL_CHECK_MODE=ws_a XDG_CONFIG_HOME="$tmp/config_ws" timeout 120 "$tmp/shell" -data "$ws/data" -ui ../ui/build -check "$ws/a.json" >"$ws/a.log" 2>&1
cp "$ws/data/workspaces/Workspace.json" "$ws/kept.json" 2>/dev/null
rm -f "$ws/data/corpus/zzbare.wav"
XKL_CHECK_MODE=ws_b XDG_CONFIG_HOME="$tmp/config_ws" timeout 120 "$tmp/shell" -data "$ws/data" -ui ../ui/build -check "$ws/b.json" >"$ws/b.log" 2>&1
export WS_DIR_CHECK="$ws"
[[ -n ${KEEP_REPORT:-} ]] && { rm -rf "${KEEP_REPORT}.ws"; cp -r "$ws" "${KEEP_REPORT}.ws"; }
python3 -I - "$tmp/report.json" <<'E2'
import json, os, sys
d = json.load(open(sys.argv[1]))
a = d.get("audio") or {}
timed = [k for k in d if k.endswith("_timed_out")]
wsdir = os.environ.get("WS_DIR_CHECK", "")
def wsload(name):
    try: return json.load(open(os.path.join(wsdir, name)))
    except Exception: return {}
wa, wb, wk = wsload("a.json"), wsload("b.json"), wsload("kept.json")
wbefore, wafter = wa.get("before") or {}, wb.get("after") or {}
def safe(f):
    try: return bool(f())
    except Exception: return False
pw = d.get("probe_widths") or {}
corpus = os.path.join(os.path.dirname(sys.argv[1]), "data", "corpus")
d0 = json.load(open(sys.argv[1]))
first = d0.get("first_rec") or "tone"
doc_path = os.path.join(corpus, first + ".textgrid.annot.json")
try:
    # the TextGrids are as they were written, and the annotation is a JSON document with the edited labels in it
    orig = open(os.path.join(corpus, first + ".TextGrid"), encoding="utf-8").read()
    orig_b = open(os.path.join(corpus, first + "_B.TextGrid"), encoding="utf-8").read()
    doc = json.load(open(doc_path, encoding="utf-8"))
    ipa = [t for t in doc["tiers"] if t["name"] == "ipa"][0]["items"]
    labels = [i["label"] for i in ipa]
    ids = [i["id"] for t in doc["tiers"] for i in t["items"]] + [t["id"] for t in doc["tiers"]] + [doc["id"]]
    v7 = all(len(x) == 36 and x[14] == "7" and x[19] in "89ab" for x in ids) and len(set(ids)) == len(ids)
    again = "tʰɪŋɡ" in labels and "ɛː" in labels and "tʰɪŋ" not in labels
    saved_ok = orig.count('text = "tʰɪŋ" ') == 1 and orig == orig_b and again and v7 and doc["_provenance"]["rev"] >= 3 and doc["variant"]["label"] == "textgrid" and doc["recording"]["sample_rate"] == 16000 and doc["recording"]["total_samples"] == 64000 and not os.path.exists(os.path.join(corpus, first + ".TextGrid.bak"))
except (OSError, KeyError, IndexError, ValueError):
    saved_ok = False
    again = False
doc2 = os.path.join(corpus, "zzbare.lamit.annot.json")
try:
    nd = json.load(open(doc2, encoding="utf-8"))
    names8 = [t["name"] for t in nd["tiers"]]
    words = [t for t in nd["tiers"] if t["name"] == "words"][0]["items"]
    lm = [t for t in nd["tiers"] if t["name"] == "LM"][0]["items"]
    saved_new_ok = (names8 == ["words", "LEXI phoneme", "LM", "LmMods", "VG Place", "VGMods", "pred_cplace", "pred_nasal"]
        and [(i["start_sample"], i["end_sample"], i["label"]) for i in words] == [(0, words[0]["end_sample"], ""), (words[0]["end_sample"], words[1]["end_sample"], "il"), (words[1]["end_sample"], 64000, "gatto")]
        and 15000 < words[0]["end_sample"] < 17000 and 39000 < words[1]["end_sample"] < 41000
        and len(lm) == 1 and lm[0]["label"] == "V" and abs(lm[0]["sample"] - 24000) < 300
        and nd["annotation_schema"]["revision"] == 1 and nd["variant"] == {"label": "lamit", "primary": True}
        and nd["recording"]["total_samples"] == 64000)
except (OSError, KeyError, IndexError, ValueError):
    saved_new_ok = False
cfgdir = os.path.join(os.path.dirname(sys.argv[1]), "config", "mxklab", "schemas")
try:
    mine = open(os.path.join(cfgdir, "timit.yaml"), encoding="utf-8").read()
    copy_ok = ("# The TIMIT annotation schema" in mine and "# The phones fill the words, in both word lanes." in mine and "child: text" in mine and "revision: 5" in mine and "name: tonal" in mine and "# a person added this in an editor" in mine
        and mine.count("#") >= 20 and sorted(os.listdir(cfgdir)) == ["timit.yaml"])
except OSError:
    copy_ok = False
try:
    editor_ok = open(os.path.join(os.path.dirname(sys.argv[1]), "editor.log"), encoding="utf-8").read().strip().endswith("timit.yaml")
except OSError:
    editor_ok = False
try:
    td = json.load(open(os.path.join(corpus, "zzbare.timit.annot.json"), encoding="utf-8"))
    timit_ok = [t["name"] for t in td["tiers"]] == ["text", "words", "phones", "comments"] and td["variant"]["primary"] is False and td["_provenance"]["rev"] >= 5 and all(len(t["items"]) == 1 and t["items"][0]["label"] == "" for t in td["tiers"][:3]) and td["tiers"][3]["kind"] == "point" and td["tiers"][3]["items"] == []
except (OSError, KeyError, IndexError, ValueError):
    timit_ok = False
extra = [n for n in os.listdir(corpus) if not n.startswith(("zebra", "tone", "schema.yaml", ".xkl", "zz")) or ".bak" in n or "_edited" in n]
import re
import csv as _csv, io as _io
EXPORT_COLS = ["recording", "view", "time_ms", "f0_hz", "energy_db", "f1_hz", "f2_hz", "f3_hz", "f4_hz", "boundary_type", "tier", "boundary_label", "annotation"]
import struct
try:
    wavp = os.path.join(os.path.dirname(sys.argv[1]), "saved", "check-take.wav")
    wavbytes = open(wavp, "rb").read()
    wav_rate = struct.unpack("<I", wavbytes[24:28])[0]
    wav_ok = (wavbytes[:4] == b"RIFF" and wavbytes[8:16] == b"WAVEfmt " and struct.unpack("<HH", wavbytes[20:24]) == (1, 1) and struct.unpack("<H", wavbytes[34:36])[0] == 16
        and wavbytes[36:40] == b"data" and struct.unpack("<I", wavbytes[40:44])[0] == len(wavbytes) - 44 and len(wavbytes) - 44 >= 2 * wav_rate // 2 and struct.unpack("<I", wavbytes[4:8])[0] == len(wavbytes) - 8)
except Exception:
    wav_ok, wav_rate = False, 0
try:
    sd = os.path.join(os.path.dirname(sys.argv[1]), "saved")
    files = sorted(f for f in os.listdir(sd) if f.endswith(".csv"))
    raw = open(os.path.join(sd, files[0]), "rb").read()
    table = list(_csv.reader(_io.StringIO(raw.decode("utf-8")[1:], newline="")))
    hdr, body = table[0], table[1:]
    recs = [dict(zip(hdr, r)) for r in body]
    keyed = [(r["recording"], float(r["time_ms"])) for r in recs]
    export_ok = (len(files) == 1 and re.fullmatch(r"mxklab-view-\d{8}-\d{6}\.csv", files[0]) is not None and raw.startswith(b"\xef\xbb\xbf") and b"\r\n" in raw
        and hdr == EXPORT_COLS and all(len(r) == len(EXPORT_COLS) for r in body) and len(body) > 50)
    lines = raw.decode("utf-8")[1:].split("\r\n")[1:-1]
    export_quoted_ok = (len(lines) == len(body) and all(re.match(r'^"[^"]+",\d+,-?[\d.]+,', l) and l.endswith('"') for l in lines)
        and sum(1 for l in lines if re.search(r',"(interval_start|interval_end|landmark)","[^"]*","', l)) == sum(1 for r in recs if r["boundary_type"]))
    export_order_ok = keyed == sorted(keyed) and len({r["recording"] for r in recs}) == 2 and {r["view"] for r in recs} == {"1", "2"}
    export_content_ok = (any(r["f0_hz"] for r in recs) and any(r["energy_db"] for r in recs) and any(r["f1_hz"] for r in recs)
        and {"interval_start", "interval_end"} <= {r["boundary_type"] for r in recs} and all(r["tier"] for r in recs if r["boundary_type"]) and all(r["recording"] for r in recs))
except (OSError, IndexError, KeyError, ValueError):
    export_ok = export_order_ok = export_content_ok = export_quoted_ok = False
try:
    tip = int(re.match(r"(\d+)", d0.get("drag_tip") or "").group(1))
except AttributeError:
    tip = None
nudge_ok = tip is not None and abs((d0.get("nudge_ms") or 0) - (tip + 1)) <= 1.01
ms_, me_, oe_ = d0.get("moved_start"), d0.get("moved_end"), d0.get("other_lane_end")
bound_ok = ms_ is not None and ms_ == me_ and me_ > 1.05 and tip is not None and abs(me_ * 1000 - (tip + 1)) <= 1.01 and oe_ == me_ and d0.get("loose_end") == 1.05
# the hover label is the label whole, a comma, a no-break space and its length ("length: 500 ms", "length: 1.25 s"): design 19, step 3; W137
def hover_whole(text, label):
    return bool(text) and bool(label) and re.fullmatch(re.escape(label) + r",\u00a0length: \d+(?:\.\d+)? (?:ms|s)", text) is not None

checks = [
  ("no window: -check-headless starts xkl-ws, reaches it through the orchestrator and finds the pitch of a tone it made, exiting 0",
   os.environ.get("HEADLESS_RC") == "0" and "headless self-check passed" in os.environ.get("HEADLESS_OUT", "") and "FAIL" not in os.environ.get("HEADLESS_OUT", "")),
  ("--version prints one line with the product, a version and the system, and exits 0",
   os.environ.get("VERSION_RC") == "0" and len(os.environ.get("VERSION_OUT", "").splitlines()) == 1 and os.environ.get("VERSION_OUT", "").startswith("mxklab ")),
  ("served from the shell's own scheme, not http",   d.get("protocol") == "wails:"),
  ("no login card (the desktop has no sign-in)",     d.get("login_card_shown") is False),
  ("no sign-out button",                             d.get("sign_out_shown") is False),
  ("source: the dialog lists every recording with the open one marked, the pattern box has the focus, contains finds the name anywhere, starts with does not, a pattern with no match says so, and Enter opens the first match", safe(lambda: d.get("src_all") == ["tone", "zebra", "zz/ro/ro", "zzbare"] and d.get("src_focus") is True and d.get("src_current") == d["first_rec"] and d.get("src_contains") == ["zebra"] and d.get("src_starts_none") == [] and d.get("src_starts") == ["zebra"] and d.get("src_none_text") == "No match. Change the pattern." and not d.get("src_zebra_timed_out") and not d.get("src_back_timed_out"))),
  ("source: a click on a row only chooses it (the page stays on its recording and the dialog stays open), Open opens it, the open recording is chosen when the dialog opens, and opened again after Cancel the dialog has the pattern, the way to match and the row it was left with", safe(lambda: d.get("src_open_marked") == d["first_rec"] and d.get("src_open_enabled") is True and d.get("src_row_opened_nothing") is True and d.get("src_zebra_marked") == "zebra" and d.get("src_remembered") == ["zeb", "starts", "zebra"])),
  ("microphone (design 20, Q5): the window is a secure context and has getUserMedia, MediaRecorder, AudioContext and AudioWorklet, and asking for the microphone gets a stream, (with a track that a context can take as its source), or NotFoundError / NotReadableError where there is no microphone or it is busy, never NotAllowedError (the shell refused), a timeout (a prompt nobody answered) or a missing API", safe(lambda: d.get("mic_secure") is True and d.get("mic_api") is True and d.get("mic_recorder") is True and d.get("mic_audio_context") is True and d.get("mic_worklet") is True and ((d.get("mic_result") == "stream" and (d.get("mic_tracks") or 0) >= 1 and d.get("mic_source") is True) or d.get("mic_result") in ("NotFoundError", "NotReadableError")))),
  ("recording (design 20, S2): Record… is offered where the page can record; the dialog starts with a name from the date and time and nothing to stop, play or save; Record opens the real microphone, says the rate, and the clock runs; Stop keeps the take, the media element takes it as a WAV (muted: a click made by a script may not play aloud), Play answers with playing or with the message that it was blocked, and Save As… writes a WAV under the chosen name into the folder the shell answers: RIFF, mono, 16-bit, the rate the dialog said, and at least half a second of samples", safe(lambda: re.fullmatch(r"recording-\d{4}-\d{2}-\d{2}-\d{6}", d.get("rec_name0") or "") is not None and d.get("rec_idle") is True and ("%d Hz" % wav_rate) in (d.get("rec_rate_text") or "") and d.get("rec_level_meter") is True and d.get("rec_take_decodes") == "ok" and ((d.get("rec_play_note") or "") == "" or "blocked" in d.get("rec_play_note")) and "check-take.wav" in (d.get("rec_note") or "") and wav_ok and not d.get("rec_running_timed_out") and not d.get("rec_time_timed_out") and not d.get("rec_saved_timed_out"))),
  ("source: Add folder… in the Folder menu takes the folder the shell answers, makes it a source (kept), puts the view on it, and lists its recordings by reference", safe(lambda: d.get("addf_list") == ["@third/afar"] and d.get("addf_menu") == ["", "other", "third", "__add__"] and d.get("addf_kept") == ["", "other", "third"] and not d.get("addf_closed_timed_out"))),
  ("source: with two folders the dialog has a Folder menu of both base folders (the first chosen); choosing the other lists its recordings by reference, opening one loads its audio and its annotation from that folder, and the view goes back to the first folder's recording", safe(lambda: d.get("srcf_menu") == 2 and d.get("srcf_add_entry") is True and d.get("srcf_first_selected") == "" and d.get("srcf_list") == ["@other/elsewhere"] and d.get("srcf_opened") == "@other/elsewhere" and (d.get("srcf_intervals") or 0) > 0 and d.get("srcf_back") == d["first_rec"] and not d.get("srcf_open_timed_out") and not d.get("srcf_back_timed_out"))),
  ("the recordings are listed (and one in a folder that cannot be written to)", d.get("recordings") == ["tone", "zebra", "zz/ro/ro", "zzbare"]),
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
  ("a slice already had is not asked for again: a new place asks the service, going back to the place just left and again to the new one ask it nothing", (d.get("slice_new_place_asked") or 0) >= 1 and d.get("slice_back_asked") == 0 and d.get("slice_again_asked") == 0),
  ("the buttons of every dialog are at its bottom right: the keys list, go-to-time, the new-annotation form, the lane form and the annotate dialog each end their row at the dialog's bottom right corner, the action last", len(d.get("dialog_corners") or []) >= 4 and all(c and abs(c["right"] - (1.25 * c["rem"] + 1)) < 2 and 0 <= c["bottom"] < 1.25 * c["rem"] for c in d["dialog_corners"]) and len({round(c["bottom"]) for c in d["dialog_corners"] if c["label"] != "Close"}) == 1 and sorted(c["label"] for c in d["dialog_corners"]) == ["Add", "Close", "Create", "Go", "OK"]),
  ("every dialog is the same frame: the keys list, go-to-time, the new-annotation form and the lane form have one look (border, radius, colour, font, shadow)", len(d.get("dialog_looks") or []) >= 4 and len(set(d["dialog_looks"])) == 1),
  ("the New annotation form is a modal dialog over the page: in the middle of the window, whole inside it; its cancel event (what Escape sends) closes it as Cancel does", (lambda m: bool(m) and abs(m["cx"] - m["w"] / 2) < 40 and abs(m["cy"] - m["h"] / 2) < 60 and m["top"] >= 0 and m["left"] >= 0 and m["bottom"] <= m["h"] and m["right"] <= m["w"] and d.get("new_form_escaped") is True)(d.get("new_form_modal"))),
  ("New annotation is a button of the card header, in sight without scrolling, opens the form, and Cancel puts it away; nothing is left under the lanes", (lambda n: bool(n) and "New annotation" in n["label"] and 0 <= n["top"] and n["bottom"] <= n["window"] and n["below_lanes"] is False and d.get("new_form_opened") is True and d.get("new_form_closed") is True)(d.get("new_button"))),
  ("the keys list is as tall as its list, up to the window less a margin: not one line (WebKit collapsed a flex basis of 0)", (lambda k: bool(k) and k["dialog"] >= min(k["content"], k["window"] - 32) - 2 and k["scroll"] > 100)(d.get("keys_dialog"))),
  ("the Tracks menu: every track is a lane to begin with, the menu opens, and lists the waveform and the seven others ticked, in the order they are drawn", d.get("tracks_all_lanes") == ["annotations", "detail", "energy", "f0", "formants", "slice", "spectrogram"] and d.get("tracks_menu_opens") is True and d.get("tracks_menu_ticks") == ["Waveform:true", "Spectrogram:true", "Pitch (F0):true", "Energy:true", "Annotations:true", "Formants:true", "Spectral slice:true", "Detail waveform:true"]),
  ("...an arrow key while the menu is open is the menu's, and does not move the cursor", d.get("tracks_menu_keeps_keys") is True),
  ("Waveform only draws no other lane, and the page is one column", d.get("tracks_none_lanes") == [] and d.get("tracks_none_single_column") is True),
  ("...and moving the cursor then asks the service for nothing (no slice, no analysis), though the cursor moves", d.get("tracks_none_asked") == [] and d.get("tracks_none_cursor_moved") is True),
  ("...a key for a track that is hidden (u, the spectrogram's window) says so, naming the track, in a message that floats: nothing below it moves", d.get("tracks_key_note_floats") is True and "spectrogram track, which is hidden" in (d.get("tracks_key_note") or "")),
  ("another recording with every track hidden asks the service only for its manifest (10 ms of energy), nothing else", d.get("tracks_switch_asked") == ["energy@manifest"]),
  ("showing the slice asks for the slice at the cursor and for nothing else; showing the pitch asks for the F0 contour only; the energy, the whole energy contour only", bool(d.get("tracks_slice_on_asked")) and all(x == "slice" for x in d.get("tracks_slice_on_asked")) and d.get("tracks_f0_on_asked") == ["f0"] and d.get("tracks_energy_on_asked") == ["energy"] and d.get("tracks_some_lanes") == ["energy", "f0", "slice"]),
  ("hiding a track and showing it again asks for nothing: what was had is kept", d.get("tracks_f0_toggled_asked") == []),
  ("in Edit mode with nothing pending, a preset that leaves the annotations out hides them, leaves Edit mode and asks nothing",  d.get("tracks_edit_hides_annotations") is True and d.get("tracks_edit_left") is True),
  ("with edits not saved, a preset that leaves the annotations out asks first (\"There are pending annotations\": Undo the pending changes and hide the annotation track, or Cancel), and Cancel keeps the annotations, their toolbar and its Save, and the edit", d.get("hide_title") == "There are pending annotations" and d.get("hide_choices") == ["undo:Undo the pending changes and hide the annotation track", "cancel:Cancel"] and d.get("unsaved_keeps_annotations") is True),
  ("the Everything preset brings every track back", d.get("tracks_back_lanes") == ["annotations", "detail", "energy", "f0", "formants", "slice", "spectrogram"]),
  ("a double-click on a label does what a right click does: in Edit mode, its Properties with the label in them", d.get("dbl_opens_properties") is True),
  ("...and Cancel puts them away", d.get("dbl_closed") is True),
  ("zoomed in, no two labels overlap and the first starts at the lane's left edge", (d.get("lane_boxes") or 0) >= 3 and d.get("lane_overlaps") == 0 and abs(d.get("lane_first_left") if d.get("lane_first_left") is not None else 999) <= 1),
  ("the label hovered first fits its box at the check's zoom (the precondition of the next check, not W145 itself)", d.get("hover_fits_pre") is True),
  ("hovering a label that fits its box shows no hover label: it would hide the cursor and the place edited (W145)", d.get("hover_fits_none") is True),
  ("hovering a label its box cuts shows it whole, with its length (design 19, W137), in the theme turned over, inside its own lane (it covers no other)", hover_whole(d.get("hover_text"), d.get("hover_label")) and d.get("hover_bg_ok") is True and d.get("hover_inverted") is True and d.get("hover_in_window") is True and d.get("hover_in_lane") is True and d.get("hover_visible") is True),
  ("...and leaving it removes the label",             d.get("hover_gone") is True),
  ("selecting a label draws its end as a line in the waveform, the spectrogram and the energy and F0 traces", all((d.get(k) if d.get(k) is not None else 999) <= 12 for k in ("end_line_wave", "end_line_gram", "end_line_energy", "end_line_f0"))),
  ("...and in the time axis and the tier lane",       d.get("end_line_time") is True and (d.get("end_line_tiers") or 0) >= 1),
  # the waveform is probed at one pixel that can sit near the line's colour where the (unzoomed) tone is drawn: 20 there (a drawn tone can be 28 away), 60 for the blank ones
  ("...and every one of those goes when the cursor moves", (d.get("end_gone_wave") or 0) >= 20 and all((d.get(k) or 0) >= 60 for k in ("end_gone_gram", "end_gone_energy", "end_gone_f0")) and d.get("end_gone_elements") == 0),
  ("F2 on a selected label opens a field over it, focused, with the label in it", d.get("edit_field_label") == "tʰɪŋ" and d.get("edit_field_focused") is True),
  ("Enter keeps the new label, closes the field, and marks it as unsaved", d.get("edit_label_shown") is True and d.get("edit_field_gone") is True and d.get("edit_marked") is True and "1 unsaved edit" in (d.get("edit_status") or "")),
  ("Ctrl+S saves at once and asks nothing, every id in the annotation is the same after the save; the page says which annotation and which revision, clears the unsaved mark and shows the label", d.get("save_asked") is False and d.get("ids_kept") is True and ("Saved " + first + ".textgrid.annot.json (revision 2)") in (d.get("save_note") or "") and d.get("save_unsaved_left") is False and d.get("save_level") == "textgrid" and d.get("save_label_after") is True),
  ("on disk: the annotation is a JSON document with the edited labels, ids that are UUIDv7 and unique, the recording's rate and length, and revision 3 or more; both TextGrids are exactly as they were written, with no .bak or _edited copy", saved_ok),
  ("a second edit is saved the same way, as the next revision, without asking, and nothing but the annotations appears beside the recording", d.get("save2_asked") is False and ("Saved " + first + ".textgrid.annot.json (revision 3)") in (d.get("save2_note") or "") and not extra),
  ("Ctrl+Z takes an edit back (label and mark), Ctrl+Shift+Z puts it back", d.get("undo_before") is True and d.get("undo_after") is True and d.get("redo_after") is True),
  ("choosing another recording with nothing unsaved asks nothing", d.get("switch_asked") is False),
  ("edits in two annotations of one recording: the page counts both", "2 unsaved edits" in (d.get("multi_status") or "")),
  ("...one Ctrl+S saves both, one after the other, with no question, the page has nothing unsaved, and each reads back with its own edits and not the other's", d.get("multi_asked") is False and d.get("multi_left") is False and "ɛ#" in (d.get("multi_main_texts") or []) and "b̥ɐ̃ʲY" in (d.get("multi_main_texts") or []) and "ɛ!" not in (d.get("multi_main_texts") or []) and "ɛ!" in (d.get("multi_other_texts") or []) and "ɛ#" not in (d.get("multi_other_texts") or []) and "ɛ" not in (d.get("multi_other_texts") or [])),
  ("a recording with no annotation has the annotation toolbar over no lanes: it says so, Edit is off, there is no Find and no tool, the header's New annotation is the way out, and clicking it opens the same dialog, with Cancel", (lambda b: bool(b) and b["hint"] == "No annotation yet." and b["edit_off"] == "true" and b["find"] is False and b["tools"] == 0 and b["form_before"] is False and d.get("na_in_dialog") is True)(d.get("na_bare"))),
  ("a recording with no annotation offers to make one: the form says so, there are no lanes yet, and it says the file it will write for the schema chosen, with every lane ticked", d.get("na_title") == "No annotation yet" and d.get("na_no_lanes_yet") is True and d.get("na_file") == "zzbare.lamit.annot.json" and d.get("na_ticked_all") is True and d.get("na_create_on") is True),
  ("made from LaMIT with two lanes left out it has the other eight in the schema's order (two interval lanes, six landmark lanes), the form is gone, it is shown in View and the Edit switch starts on the first lane, and each interval lane is one empty stretch", d.get("na_interval_lanes") == "words,LEXI phoneme" and d.get("na_point_lanes") == "LM,LmMods,VG Place,VGMods,pred_cplace,pred_nasal" and d.get("na_panel_gone") is True and d.get("na_editing") is True and d.get("na_one_stretch") is True),
  ("it is cut and labelled and given a landmark; Undo takes it back step by step to the empty annotation and Redo puts it all back; one Ctrl+S saves it", d.get("na_three_intervals") is True and d.get("na_unsaved") is True and d.get("na_undone") is True and d.get("na_redone") is True and "Saved zzbare.lamit.annot.json" in (d.get("na_save_note") or "")),
  ("on disk: eight lanes in order, the words in three intervals that meet and cover the recording, one landmark, the schema named by id and revision, the variant primary", saved_new_ok),
  ("Properties also holds the lane's nesting, written to the schema's file: the shipped TIMIT is copied to the user's schemas folder at the first change, every comment and the rest of the file stay as they were, its revision is 2, the annotation's own rules follow at once, the page says it made a copy, and an edit on a file that has changed since (a wrong hash) is refused", d.get("lc_nesting_shown") is True and "Made your copy of TIMIT" in (d.get("lc_nesting_note") or "") and d.get("lc_schema_user") is True and d.get("lc_rules_follow") is True and d.get("lc_stale_hash") == 409 and copy_ok),
  ("the schema file opens in the person's editor (MXKLAB_EDITOR) from Properties, the page says so, and when the person changes the file there the page reads it again by itself and says the schema was changed, with its new revision, which the schema list then gives", "Opened" in (d.get("ed_opened_note") or "") and "timit.yaml" in (d.get("ed_opened_note") or "") and "revision 3" in (d.get("ed_watch_note") or "") and d.get("ed_schema_rev") == 3 and editor_ok),
  ("a lane of one's own is added to the schema too when the box is ticked (the dialog offers it, the page says it wrote it, the schema's file has it, its revision rose), a rename follows into the schema's file when that box is ticked, and the annotation is left as it was after the lane is deleted", d.get("sc_offer_add") is True and "Wrote the lane tones to" in (d.get("sc_add_note") or "") and d.get("sc_added_lanes") == "text,words,words 2,phones,tones" and d.get("sc_added_rev") == 4 and d.get("sc_offer_rename") is True and "tonal in place of tones" in (d.get("sc_rename_note") or "") and d.get("sc_renamed_lanes") == "text,words,words 2,phones,tonal" and d.get("sc_renamed_rev") == 5 and d.get("sc_annotation_after") == "text,words,phones,comments" and d.get("sc_rename_ask") is True and d.get("sc_delete_warns") is True),
  ("Replace all can work wider than the lane being edited: the bar offers the lane, every lane of the annotation, and all the annotations of the recording; each asks first with the numbers by annotation and lane (the annotation's own lanes, then more than one annotation), Cancel changes nothing, and confirmed it is one step to undo whatever the number of annotations", d.get("replace_scope_options") == "lane,annotation,recording" and "Replace in" in (d.get("wide_annotation_title") or "") and d.get("wide_cancel_nothing") is True and d.get("wide_annotation_one_step") is True and "annotations" in (d.get("wide_recording_title") or "") and (d.get("wide_recording_body") or "").count(";") >= 1 and d.get("wide_recording_more") is True and d.get("wide_recording_one_step") is True),
  ("a second annotation of the same recording, from TIMIT, appears beside the first (the form is titled New annotation), and the first is still there with its labels", d.get("na_second_title") == "New annotation" and d.get("na_levels") == "lamit,timit" and d.get("na_first_still") == "il|gatto" and timit_ok),
  ("lane commands from a lane's header (the ⋮ menu): Add lane puts a landmark lane before phones, Move down moves it after, Properties renames it (its kind is fixed), Delete lane asks first with Cancel focused and takes the overflow lane out; each is saved at once and the page shows it; with an edit unsaved every command is dimmed with the reason, and Undo gives them back", d.get("lc_menu_items") == "Add lane…|Properties…|Move up|Move down|Delete lane…" and d.get("lc_menu_up_on") is True and d.get("lc_dialog_title") == "Add a lane" and d.get("lc_added") == "text,words,words 2,notes,phones" and d.get("lc_added_editing") is True and d.get("lc_moved") == "text,words,words 2,phones,notes" and d.get("lc_props_title") == "Properties of the lane notes" and d.get("lc_props_kind_fixed") is True and d.get("lc_renamed") == "text,words,words 2,phones,comments" and d.get("lc_delete_title") == "Delete the lane words 2?" and d.get("lc_delete_cancel_focused") is True and d.get("lc_deleted") == "text,words,phones,comments" and d.get("lc_rename_title") == "Rename the lane notes to comments?" and d.get("lc_rename_warns") is True and d.get("lc_rename_cancel_kept") is True and d.get("lc_blocked") is True and d.get("lc_unblocked") is True),
  ("a TextGrid in a folder that cannot be written to is shown as a read-only level, the Edit segment is off and says why, and clicking it changes nothing", "Read-only: this folder cannot be written to" in (d.get("ro_note") or "") and d.get("ro_mode_off") is True and d.get("ro_stays_viewing") is True and sorted(os.listdir(os.path.join(corpus, "zz", "ro"))) == ["ro.TextGrid", "ro.wav"]),
  ("what the import changed is said on the page: a tier the TextGrid left with no name is named, and the page says so", d.get("ro_import_notes") is True),
  ("with two annotations edited and the second changed by someone else, saving the first does not let the second overwrite that change: its save is a conflict, and the other change is still there", d.get("stale_title") == "The annotation was changed" and d.get("stale_not_overwritten") is True and d.get("stale_edit_kept") is True),
  ("a save on a revision that is no longer current is refused, not forced: the dialog says the annotation was changed, Cancel is the focused answer and keeps the edit; Reload takes the other change and drops the page's", d.get("conflict_other_saved") is True and d.get("conflict_title") == "The annotation was changed" and d.get("conflict_choices") == "reload,cancel" and d.get("conflict_cancel_focused") is True and d.get("conflict_kept") is True and d.get("conflict_reloaded") is True),
  ("it opens in View mode with no boundary handles, and F2 changes nothing but says to click Edit", d.get("view_default") is True and d.get("view_f2") is True),
  ("Edit mode marks ONE lane (the selected label's) as being edited, says so, and only it has handles", d.get("edit_lane_marked") is True),
  ("clicking anywhere in another lane's side column (its readout, not the name) makes it the lane being edited, and the column of that lane clicks back", d.get("column_chooses") is True and d.get("column_back") is True),
  ("the toolbar: in View mode with nothing unsaved there is no Save and a line says it is read-only; with an unsaved edit Save is there and says Save Ctrl S", d.get("save_absent_view") is True and d.get("save_present_dirty") is True),
  ("the Checks button opens a list of the 7 items outside their parent lane, and choosing one closes it and puts the cursor at that item", d.get("outside_rows") == 7 and d.get("outside_goto") is True),
  ("a containment rule in the corpus's schema.yaml is checked: 7 of the 8 labels of the lane 50 ms off (the last one ends with its parent) are said to be outside their parent lane", d.get("contain_outside") == 7),
  ("a boundary has a handle each: 7 on the 8-interval tier", d.get("drag_handles") == 7),
  ("dragging one shows its time and changes nothing until it is let go; then its boundary is marked unsaved", bool(re.match(r"^\d+ ms$", d.get("drag_tip") or "")) and d.get("drag_before_release") is False and "2 unsaved edits" in (d.get("drag_status") or "") and d.get("drag_marked") is True),
  ("with Ctrl held a boundary goes alone: no linked preview, and the twin lane's boundary stays where it was", d.get("alone_no_preview") is True and d.get("alone_twin_stayed") is True and d.get("alone_one_undo") is True),
  ("a boundary of another lane at that instant goes with the drag, shown at the same place, and is marked once let go; one 50 ms off does not", d.get("drag_linked_preview") is True and d.get("drag_loose_preview") is False and d.get("drag_linked_marked") is True),
  ("while a boundary is dragged the purple cursor is on it and the white mark is the interval's other edge; let go, they stay there", d.get("follow_cursor_start") is True and d.get("follow_white_end") is True and d.get("follow_cursor_kept") is True),
  ("dragging the interval's end: the cursor goes with the end and the white mark is at the start; Escape puts both back", d.get("follow_end_cursor") is True and d.get("follow_end_white") is True and d.get("follow_dropped") is True),
  ("moving the selected interval's start keeps it selected: F2 still finds it and its end is still marked", d.get("follow_f2") is True and d.get("follow_end_marked") is True),
  ("with a label field open, no boundary can be dragged in the lane being edited either, and nothing else changed", d.get("lock_other_lane") is True and d.get("lock_unchanged") is True),
  ("Ctrl+Z puts the boundary back and Ctrl+Shift+Z moves it again", d.get("drag_undone") is True and d.get("drag_redone") is True),
  ("an arrow key on a focused handle moves it 1 ms, and the page's own arrow is not used", d.get("nudge_prevented") is True and nudge_ok),
  ("saved, both sides of the boundary are the same new time, and the twin lane's boundary there moved to it while the one 50 ms off stayed", bound_ok),
  ("closing the window with an edit unsaved asks: save first, close without saving, or Cancel (the only way to keep editing)", d.get("close_dirty") is True and d.get("close_title") == "Close with unsaved edits?" and d.get("close_choices") == ["save", "discard", "cancel"]),
  ("...Cancel leaves the window and the edit as they are (past the shell's time limit)", d.get("close_kept") is True),
  ("several views: the bar across the top has the mark, Add view and the keys list (which opens the one list), and a view's own header neither; with one view there is no Close or Columns; Add view opens a second on the same recording, active, with a Close on each and a Columns choice; the annotation that the first holds with an edit not saved cannot be edited in the second (it says why)", d.get("mc_bar") is True and d.get("mc_bar_keys") is True and d.get("mc_one_card") is True and d.get("mc_two_cards") is True and d.get("mc_same_recording") is True and d.get("mc_edit_refused") is True),
  ("...each view has its own cursor, a key, the wheel and a click go to the active view only (the first press on another view only makes it the active one), and the second can show another recording and be edited there (the first still shows its own)", d.get("mc_cursors_differ") is True and d.get("mc_third_edits_other") is True and d.get("mc_switch_refused") is True and d.get("mc_third_kept_annotation") is True and d.get("mc_key_to_active") is True and d.get("mc_wheel_inactive") is True and d.get("mc_wheel_active") is True and d.get("mc_click_activates_only") is True and d.get("mc_click_active_seeks") is True and d.get("mc_label_activates_only") is True and d.get("mc_label_active_acts") is True and d.get("mc_other_recording") is True and d.get("mc_second_dirty") is True),
  ("print: the bar's Print and Ctrl+P (which the browser's own handling does not get) each ask the platform to print the page, once, with the page in the light theme and a legend under each view while it is got ready, and put back after; the bar's buttons and the views' own controls are marked to stay off paper by a print media rule", d.get("mc_print") is True and d.get("mc_print_css") is True and d.get("mc_print_light") is True and d.get("mc_print_restored") is True),
  ("export: the bar's Export hands every view's data in view to the shell as one CSV file, named for the moment, sent with the type text/csv;charset=utf-8, and the bar says how many rows from how many views were saved where", d.get("mc_export_sent") is True and str(d.get("mc_export_note") or "").startswith("Saved ") and " rows from 2 views to " in str(d.get("mc_export_note"))),
  ("...the file saved is UTF-8 with a byte order mark and CRLF lines, with the header recording, view, time_ms, f0_hz, energy_db, f1_hz..f4_hz, boundary_type, tier, boundary_label, annotation; every row has all the columns; every string is in double quotes and no number is", export_ok and export_quoted_ok),
  ("...its rows are ordered by recording and then time ascending, from both views (two recordings, views 1 and 2)", export_order_ok),
  ("...it holds F0 and energy frames, the formants at the cursor, and interval boundaries with their tier", export_content_ok),
  ("...the close question counts both views (a save for each, then close without saving, then Cancel), Ctrl+S saves the active view only, the question is then about the other one alone, \"Undo the pending changes and hide the annotation track\" drops that view's edit, leaves Edit mode and hides the lanes, and shown again the label is as it was saved; and closing the saved view leaves the other with its edit", d.get("mc_close_choices") == ["save:0", "save:1", "discard", "cancel"] and "2 edits in 2 views" in str(d.get("mc_close_body")) and d.get("mc_save_active_only") is True and d.get("mc_put_back") is True and d.get("mc_undo_and_hide") is True and d.get("mc_undone_label") is True and d.get("mc_close_choices_one") == ["save", "discard", "cancel"] and d.get("mc_closed") is True and d.get("mc_exception") is None),
  ("...and \"Close without saving\" closes the window, through the guard", d.get("window_closed_by_guard") is True),
  ("a landmark: clicking its tick in Edit mode makes its lane the one edited, and the selected landmark has a handle where it is", d.get("lm_lane_marked") is True and d.get("lm_handle") is True),
  ("...dragging it past its phone's end stops at the end (the containment rule), and the move and a new label are two unsaved edits", d.get("lm_drag_clamped") is True and d.get("lm_status_edits") is True),
  ("...and the purple cursor goes with the landmark while it is held, the time readout saying where", d.get("lm_cursor_follows") is True),
  ("...saved, the landmark is at the phone's end with the new label, and the other landmarks are where they were", d.get("lm_saved") is True),
  ("find: Ctrl+F opens the bar with the keyboard in its field", d.get("search_opened") is True),
  ("...a whole-label search in one lane steps to its matches, selects the interval with the cursor at its start, and comes round saying so", d.get("search_selects") is True and (d.get("search_position") or "").startswith("1 of 1") and d.get("search_cursor_at_start") is True and d.get("search_wrapped") is True and d.get("search_reveals") is True),
  ("...a regular expression in the landmark lane goes to a landmark; zoom to match zooms; nothing was edited; Escape closes the bar", d.get("search_landmark") is True and d.get("search_zoomed") is True and d.get("search_changed_nothing") is True and d.get("search_closed") is True),
  ("replace, in Edit mode: \"Replace all\" asks first (cancel changes nothing), then replaces in the lane being edited as one step to undo; \"Replace\" goes on to the next match", d.get("replace_edit_mode") is True and "Replace in 2 labels" in (d.get("replace_dialog_title") or "") and d.get("replace_cancel_changed_nothing") is True and d.get("replace_one_cancel") is True and d.get("replace_all_done") is True and d.get("replace_all_gone") is True and d.get("replace_one_undo") is True and d.get("replace_one_replaced_one") is True),
  ("...matches in other lanes are left and said so; while Viewing the replace controls are unavailable, and are back in Edit mode", d.get("replace_other_lanes") is True and d.get("replace_view_disabled") is True and d.get("replace_view_refused") is True and d.get("replace_edit_enabled") is True),
  ("delete (Edit mode): the question names the interval and its lane in its title, says what happens, offers the linked boundary of the other lane as a choice and the merges with the one before and the one after, has one Cancel with the focus, and Cancel changes nothing", d.get("delete_title") == "Delete \"tʰɪŋ\" from ipa?" and d.get("delete_choices") == "linked,here,mergeBefore,mergeAfter,cancel" and d.get("delete_one_cancel") is True and d.get("delete_explains") is True and d.get("delete_cancel_nothing") is True),
  ("...\"this lane only\" deletes in this lane, the one before is made longer to where it ended, one Undo puts it back; \"linked too\" takes the other lane's interval as one step", d.get("delete_here") is True and d.get("delete_absorbed") is True and d.get("delete_undone") is True and d.get("delete_linked") is True and d.get("delete_linked_one_undo") is True),
  ("...a landmark deleted from the find bar (asked first), and brought back by Undo; saved, the file has both lanes numbered down and the intervals still meeting", str(d.get("delete_landmark_title") or "").startswith("Delete the landmark") and d.get("delete_landmark_gone") is True and d.get("delete_landmark_back") is True and d.get("delete_same_instant_next") is True and d.get("delete_saved_file") is True and d.get("delete_saved_meets") is True),
  ("insert a landmark (Edit mode, landmark lane): Insert at the cursor opens its name at once, naming it is one edit and one Undo, a place that has one is refused, Escape drops it, and saved the file has it in order", d.get("insert_field_open") is True and d.get("insert_one_edit") is True and d.get("insert_escape_on_rename") is True and d.get("insert_refused_here") is True and d.get("insert_one_undo") is True and d.get("insert_undo_clears_selection") is True and d.get("insert_redo") is True and d.get("insert_escape_drops") is True and d.get("insert_default_kept") is True and d.get("insert_saved") is True),
  ("an interval with no label (Edit mode): clearing a label with Enter makes it a dashed stretch named by the schema's `empty_means` (\"(silence)\"), it can be named again, and deleting it asks about \"(silence)\"; View mode does not draw it", d.get("empty_cleared") is True and d.get("empty_named_silence") is True and d.get("empty_renamed") is True and d.get("empty_delete_asks") is True and d.get("empty_hidden_in_view") is True and d.get("empty_all_undone") is True),
  ("cut an interval (Edit mode, interval lane): Insert on a boundary is refused; inside an interval it cuts it in two, with the new part dashed and its name open; naming it is one edit and one Undo; Escape cuts nothing; Enter on the name leaves it unlabeled; saved, the file has one more and the parts meet", d.get("cut_refused_on_boundary") is True and d.get("cut_field_open") is True and d.get("cut_named_one_edit") is True and d.get("cut_one_undo") is True and d.get("cut_redo") is True and d.get("cut_escape_on_rename") is True and d.get("cut_escape_on_unlabeled") is True and d.get("cut_escape_cuts_nothing") is True and d.get("cut_unlabeled_kept") is True and d.get("cut_saved") is True),
  ("a boundary stops at a landmark: with the interval after it unlabeled (it cannot take the landmark) the end of the interval that holds the landmark may not go before it, a drag past it stops there, and labelled again the room is the neighbours' again", d.get("strand_room") is True and d.get("strand_stops_at_landmark") is True and d.get("strand_room_back") is True and d.get("strand_other_way") is True and d.get("strand_held_elsewhere") is True),
  ("nesting (the schema says ipa and xsampa are siblings): moving a boundary of one alone makes a disagreement that the Checks button counts; its panel opens the bar, which goes through them with F8, each said in words, round again and back with Shift+F8, zoom to each if asked; undone, it is gone", d.get("nest_button") is True and d.get("nest_within_tolerance") is True and d.get("nest_counts_it") is True and d.get("nest_bar_open") is True and d.get("nest_goes_through") is True and d.get("nest_back") is True and d.get("nest_zoom") is True and d.get("nest_undone") is True and d.get("nest_bar_closed") is True),
  ("...and with `nesting_check: enforced` in the schema a save asks first: Cancel saves nothing, \"Go to the first\" opens the bar, \"Save anyway\" saves; with advice (the default) it asks nothing", d.get("nest_none_no_button") is True and d.get("nest_enforced_asks") is True and d.get("nest_advice_saves") is True),
  ("the toolbar is a View | Edit switch, then history, the tool palette (Select, Insert, Delete: Select chosen and named in the status line; the Insert tool, once chosen, cuts an interval where it is clicked and asks the name, Escape cuts nothing, a click on the waveform cuts in the lane being edited too, as a click in the lane does, and Escape goes back to Select; the Select tool, which is the tool a lane starts with, puts a handle on every landmark and opens the properties of a label on a double-click, OK changes the label as one step and Cancel changes nothing; the Delete tool asks about the interval clicked, with the merges as other answers, and about a boundary, Cancel changes nothing and the tool stays on), then Merge (there is no Actions menu), Find and Checks, with Save at the far right; the Insert tool's tooltip says what a click will do in the lane being edited (a landmark in a landmark lane, a cut in an interval lane); Merge is dimmed in a landmark lane with the reason; the Delete key is for the selection in the lane being edited and asks first, naming the landmark and the lane; the editing tools are not there while viewing, and a line says to switch to Edit", d.get("tb_groups") == "History:Undo+Redo | Actions:Merge" and d.get("tb_order") == "View,Edit,Undo,Redo,Select tool,Insert tool,Delete tool,Merge,Find," + ("Reset sound," if os.environ.get("WSL_DISTRO_NAME") and os.path.exists("/mnt/wslg/PulseServer") else "") + "Checks,Save" and d.get("tb_palette") == "Select tool:true:on,Insert tool:false:on,Delete tool:false:on" and d.get("tb_palette_chip") is True and d.get("tb_select_chosen") is True and d.get("tb_select_all_handles") is True and d.get("tb_select_dialog") is True and d.get("tb_select_cancel_nothing") is True and d.get("tb_select_ok_changes") is True and d.get("tb_select_one_undo") is True and d.get("tb_select_stays") is True and d.get("tb_insert_chosen") is True and d.get("tb_insert_click_cuts") is True and d.get("tb_insert_escape_cuts_nothing") is True and d.get("tb_insert_waveform_click_cuts") is True and d.get("tb_insert_waveform_escape_cuts_nothing") is True and d.get("tb_insert_escape_to_select") is True and d.get("tb_delete_tool_asks") is True and d.get("tb_delete_tool_boundary") is True and d.get("tb_delete_tool_nothing_changed") is True and d.get("tb_delete_tool_stays") is True and d.get("tb_landmark_selected") is True and d.get("tb_lm_insert") is True and d.get("tb_lm_merge_off") is True and d.get("tb_lm_delete") is True and str(d.get("tb_delete_title") or "").startswith("Delete the landmark") and str(d.get("tb_delete_title") or "").endswith(" from LM?") and d.get("tb_iv_insert") is True and d.get("tb_iv_merge") is True and d.get("tb_other_lane_off") is True and d.get("tb_view_off") is True and d.get("tb_back_editing") is True),
  ("insert a landmark: its name is asked in a popup over the page, with the keyboard in its Label field and no field over the lane; the popup does not cover the lane being edited, its arrow is on the cursor, and the cursor in that lane is drawn heavy", d.get("insert_popup") is True and d.get("insert_popup_clear") is True and d.get("insert_popup_on_cursor") is True and d.get("insert_cursor_hot") is True),
  ("insert a boundary: the same popup (New boundary in ipa) above the lane, arrow on the cursor, the cursor in the lane drawn heavy and no field over it; once named, the popup and the heavy cursor are gone", d.get("cut_popup") is True and d.get("cut_popup_clear") is True and d.get("cut_popup_on_cursor") is True and d.get("cut_cursor_hot") is True and d.get("cut_popup_gone") is True),
  ("insert a boundary names both sides (design 22): two cards side by side with the boundary's time between them, the cut interval's label on the left, the new one empty on the right with the focus, no More… (W149), all inside the window", d.get("cut_two_cards") is True),
  ("Play across in the boundary popup (Web Audio, W147): where the window lets Web Audio start without a real gesture, Stop while it plays and Play again once the sound ended, nothing said; where it does not (WebKit's rule, and these clicks are not gestures), the play ends by itself saying the system did not let it play; the keyboard stays in the field (Web Audio resume without a gesture: " + str(d.get("two_wa_resume")) + ")", d.get("two_play") is True),
  ("the new boundary moves from the popup (design 22 step 3): › and Alt+. move it 1 ms later each and Shift+‹ 10 ms earlier, its time on the spine following; the popup stays the same one, with what was typed and the keyboard in the field (" + str(d.get("two_moved_dbg")) + ")", d.get("two_moved") is True),
  ("both sides named in the popup: the left card renames the cut interval and the right names the new one; Enter keeps both, and one Undo takes back the cut, the moves and both names", d.get("two_left_was") is True and d.get("two_named") is True and d.get("two_one_undo") is True),
  ("a boundary that was there (W150): in Select a double click on its handle opens both sides in the two-card popup (no Properties, no More…), its › moves it and Escape puts it back with nothing unsaved (" + str(d.get("pair_dbg")) + ")", d.get("pair_edit") is True and d.get("pair_escape") is True),
  ("the side being named is lit and the other hatched, in the lane and over the signal at the same places, swapped by moving to the other card, and gone with the popup (" + str(d.get("pair_sides_dbg")) + ")", d.get("pair_sides") is True and d.get("pair_sides_gone") is True),
  ("a boundary that was there, opened by a right click: a label typed and Enter is one edit, which one Undo takes back", d.get("pair_kept") is True),
  ("in View a right click at the edge of a label opens the boundary's two cards only to play: the labels as text, Play across and Close, no fields and no move; Close closes and View stays View, nothing changed (" + str(d.get("pair_view_dbg")) + ")", d.get("pair_view") is True and d.get("pair_view_closed") is True),
  ("changing a label that is there, with the cursor elsewhere: F2 opens the Properties dialog (titled by the lane, modal, with the label selected, and for an interval its begin and end) for the selected landmark or interval, which is one edit and one Undo, and leaves the cursor where it was", d.get("rn_landmark_popup") is True and d.get("rn_landmark_done") is True and d.get("rn_landmark_undone") is True and d.get("rn_interval_popup") is True and d.get("rn_points_at_item") is True and d.get("rn_interval_done") is True and d.get("rn_interval_undone") is True),
  ("the Properties dialog's Begin is the start of the interval in ms: a place it may not have is refused, with the limits, and OK is off; one it may have moves the start (in this lane), leaves the cursor, is one Undo, and reopening shows the new place, and after the Undo the old", d.get("rn_time_shown") is True and d.get("rn_time_refused") is True and d.get("rn_time_moved") is True and d.get("rn_time_new_place") is True and d.get("rn_time_one_undo") is True and d.get("rn_time_undone") is True),
  ("a right click on an interval opens its label popup in Edit mode (in View it is read-only, with Play, and leads to the cards of its boundary), with the cursor where it was; the browser's own menu is kept away on the page and left alone for Shift", d.get("rc_view") is True and d.get("rc_view_boundary") is True and d.get("rc_interval") is True and d.get("rc_menu_kept_away") is True),
  ("the keys dialog is never bigger than the window, has a close button (with the focus) that closes it, ? closes it too, and the page is intact after", d.get("keys_bounded") is True and d.get("keys_close_button") is True and d.get("keys_closed_by_button") is True and d.get("keys_closed_by_question_mark") is True and d.get("keys_page_intact") is True),
  ("merge (Edit mode): the toolbar says Insert and Merge, with no Add or Split; Ctrl+J on the interval with the next one asks which label is kept (both are labelled and differ), Cancel changes nothing, Join makes one interval named by both, one Undo puts both back, Redo again; the last interval has none after it; while the question is open, Ctrl+Shift+Z and Ctrl+J behind it do nothing", d.get("merge_buttons") is True and d.get("merge_asks_which") is True and d.get("merge_cancel_changes_nothing") is True and d.get("merge_joined") is True and d.get("merge_one_undo") is True and d.get("merge_redo") is True and d.get("merge_last_refused") is True and d.get("merge_modal_isolated") is True),
  ("copy and paste (Edit mode, Ctrl+C / Ctrl+V): there is no Paste button; an interval pasted into one with no label gives it the label and the copied length, the rest staying unlabeled; into a labelled one only the label, the length staying; a landmark is refused where there is one and pasted at the cursor; pasting a label an interval already has says so and changes nothing; each is undone with Ctrl+Z; the cursor is back where it was", d.get("cp_no_buttons") is True and d.get("cp_copied") is True and d.get("cp_into_unlabeled") is True and d.get("cp_into_labelled") is True and d.get("cp_ghost_back") is True and d.get("cp_undone") is True and d.get("cp_point_refused_here") is True and d.get("cp_point_pasted") is True and d.get("cp_point_undone") is True and d.get("cp_same_label") is True and d.get("cp_cursor_back") is True),
  ("cut (Edit mode, Ctrl+X; the toolbar says Insert, not Add or Split): a label is cut to the clipboard and the interval stays with no label, the same length; pasting puts it back; Undo gives the label back; a landmark is cut (deleted) and brought back by Undo", d.get("cx_tools") is True and d.get("cx_interval") is True and d.get("cx_pasted_back") is True and d.get("cx_interval_undone") is True and d.get("cx_point") is True and d.get("cx_point_undone") is True and d.get("cx_cursor_back") is True),
  ("autosave, turned on in the settings file while the app runs: the status says so, and a moved landmark is saved on its own, to the working copy, with nothing left unsaved", d.get("autosave_shown") is True and d.get("autosave_edit_pending") is True and d.get("autosaved") is True and abs((d.get("autosave_point") or 0) - 1.501) < 0.0006),
  ("...and turned off again, the same kind of edit stays unsaved", d.get("autosave_off_holds") is True),
  ("ui.font_size in the settings file sets the page's font size, a value out of range is refused (the status says the file is not used, the page's own size is back), and leaving it out puts the page's own back", d.get("font_size_applied") is True and d.get("font_size_refused") is True and d.get("font_size_back") is True),
  ("annotate: a span dragged on the waveform in Edit mode opens a dialog titled with the two times, the focus in the label, the lane words chosen, the times filled in (begin before end), buttons Play, Cancel, OK in that order, and OK dimmed until there is a label", safe(lambda: (d.get("an_title") or "").startswith("Annotate ") and d.get("an_focus_label") is True and d.get("an_lane") == "words" and d["an_times"][0] < d["an_times"][1] and d.get("an_buttons") == "▶ Play|Cancel|OK" and d.get("an_ok_off") is True and d.get("an_ok_on") is True)),
  ("annotate: OK makes the interval in the lane (one labelled piece, unsaved edits shown) and closes the dialog", safe(lambda: d.get("an_made") == "lo" and "unsaved" in (d.get("an_unsaved") or ""))),
  ("annotate: a span across the new boundary is refused in the dialog with the reason (it stays open), Cancel closes it and changes nothing, and one Undo takes the annotation away", safe(lambda: "crosses the boundary" in (d.get("an_refused") or "") and d.get("an_still_open") is True and d.get("an_after_refusal") == "lo" and d.get("an_undone") is True)),
  ("annotate: w and e then a opens the dialog on that region (about 400 to 900 ms), and after Cancel a opens it again", safe(lambda: d.get("an_key_opened") is True and abs(d["an_key_times"][0] - 400) < 30 and abs(d["an_key_times"][1] - 900) < 30 and d.get("an_key_again") is True)),
  ("span: a span dragged on the waveform in View mode sets the region (the page says so), puts the cursor at its start whichever way it was dragged, the click that ends the drag does not move it, and a press and release in one place moves it there", safe(lambda: d.get("span_view_note") is True and d["span_view"]["first"] > 0 and d["span_view"]["second"] == d["span_view"]["first"] and d["span_view"]["third"] > d["span_view"]["first"])),
  ("workspace: three views set up (the recordings, cursors at 500, 1250 and 750 ms, the spectrogram and F0 hidden in some, two columns, the third active) are kept in the data folder's workspaces folder as one file of the page's own format: three views in order, the recordings by name, a cursor each, the tracks of each, two columns", safe(lambda: len(wk.get("cards") or []) == 3 and wk.get("format") == "xkl.workspace/1" and [c["recording"] for c in wk["cards"]] == wbefore.get("rec") and wk.get("columns") == "2" and wk.get("active") == 2 and [c.get("cursor") for c in wk["cards"]] == [8000, 20000, 12000] and wk["cards"][0]["samples_per_pixel"] > 0 and wk["cards"][1]["samples_per_pixel"] == 0 and "spectrogram" not in wk["cards"][0]["tracks"] and "f0" in wk["cards"][0]["tracks"] and "f0" not in wk["cards"][1]["tracks"] and "exception" not in wa and not [k for k in wa if k.endswith("_timed_out")])),
  ("workspace: opened again on the same folder, the page has the three views where they were: the same recordings in order (the one taken out of the folder aside), the cursors, the zoom of the first, the tracks of each, two columns, the third active; nothing was asked of the corpus for a view but its own recording", safe(lambda: wafter.get("n") == 3 and wafter["rec"][:2] == wbefore["rec"][:2] and wafter["cursor"][:2] == wbefore["cursor"][:2] and wafter["zoom"][:2] == wbefore["zoom"][:2] and wbefore["zoom"][0] != wbefore["zoom"][1] and wafter["lanes"][:2] == wbefore["lanes"][:2] and wafter.get("columns") == "2" and wafter.get("active") == 2 and "exception" not in wb)),
  ("workspace: a recording that is no longer in the folder keeps its view, empty: it says which recording it was, has none chosen, and the page did not pick another for it or show an error", safe(lambda: bool(wafter) and wafter["rec"][2] == "" and wbefore["rec"][2] in wafter["notes"][2] and "not in the folder" in wafter["notes"][2] and wafter["errors"] == ["", "", ""])),
  ("nothing timed out",                              not timed),
]
bad = 0
for name, ok in checks:
    print(("ok    " if ok else "FAIL  ") + name); bad += not ok
print("info  one slice from the page to the service and back, six asks, ms:", d.get("slice_round_trip_ms"))
if bad: print(json.dumps(d, indent=1))
sys.exit(1 if bad else 0)
E2
