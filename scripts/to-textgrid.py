#!/usr/bin/env python3
"""
Convert the text annotations of a TIMIT or Buckeye recording to a Praat TextGrid.

    python3 -I scripts/to-textgrid.py timit   <base>  [-o OUT.TextGrid]
    python3 -I scripts/to-textgrid.py buckeye <base>  [-o OUT.TextGrid]

<base> is the path without extension: /data/timit/LDC93S1 reads LDC93S1.wav, .wrd, .phn and .txt;
/data/buckeye/s01/s0101a/s0101a reads s0101a.wav, .words, .phones and .log. The WAV gives the
rate and the duration; nothing is written next to the inputs, the default output is
./<name>.TextGrid. Standard library only. Nothing is guessed or dropped without being said.

TextGrid rules that the formats do not share, and what is done about them:

* An interval tier covers [0, duration] with no gap. Time that no annotation covers (TIMIT's
  silence before the first word, Buckeye's end of the file) becomes an interval with an empty label,
  as Praat itself writes it.
* An interval tier cannot overlap. TIMIT's word tier does (a word's end after the next one's start,
  where speech runs together: "had your" is 'jh'). Each overlapping word goes to a further tier
  ("words 2"), and no time is changed.
* The TextGrid's `xmax` is the WAV's duration, so the annotation and the audio have one length.
* An annotation that starts after, or ends later than, the audio is an error, not clipped.

TIMIT  .wrd .phn .txt   `start end label`, times in SAMPLES at the WAV's rate (the .txt line is
                        `start end sentence`). Tiers: text, words, phones.
Buckeye .words .phones  xlabel files: after a header ending in `#`, `time colour label`, where the
                        time is the END of the segment and the first segment starts at 0. In .words the
                        label is `word; canonical phones; realized phones; part of speech`.
        .log            the same layout; the labels are point events (voice quality, interviewer
                        overlap). Tiers: words, canonical, realized, pos, phones, events (a point tier).
"""
import argparse
import os
import sys
import wave
from decimal import Decimal


class ConvertError(Exception):
    pass


# --- the TextGrid ---------------------------------------------------------------------------

def num(x):
    """A Decimal as Praat writes a number: no exponent, no trailing zeros."""
    s = format(x, "f")
    if "." in s:
        s = s.rstrip("0").rstrip(".")
    return s or "0"


def quote(text):
    return '"' + text.replace('"', '""') + '"'


def fill(intervals, xmax):
    """Cover [0, xmax] with no gap: intervals is [(start, end, label)] sorted and not overlapping."""
    out, t = [], Decimal(0)
    for a, b, text in intervals:
        if a < t:
            raise ConvertError(f"intervals overlap at {num(a)} (previous ends {num(t)})")
        if a > t:
            out.append((t, a, ""))
        out.append((a, b, text))
        t = b
    if t > xmax:
        raise ConvertError(f"an annotation ends at {num(t)}, after the audio ({num(xmax)})")
    if t < xmax:
        out.append((t, xmax, ""))
    return out


def layers(intervals):
    """Split intervals into as few non-overlapping lists as a greedy pass manages, in start order."""
    lanes, ends = [], []
    for iv in sorted(intervals, key=lambda v: (v[0], v[1])):
        for i, end in enumerate(ends):
            if iv[0] >= end:
                lanes[i].append(iv)
                ends[i] = iv[1]
                break
        else:
            lanes.append([iv])
            ends.append(iv[1])
    return lanes


def textgrid(xmax, interval_tiers, point_tiers=()):
    """interval_tiers: [(name, [(start, end, label)])], already covering [0, xmax];
    point_tiers: [(name, [(time, label)])]."""
    n = len(interval_tiers) + len(point_tiers)
    out = ['File type = "ooTextFile"', 'Object class = "TextGrid"', "",
           "xmin = 0 ", f"xmax = {num(xmax)} ", "tiers? <exists> ", f"size = {n} ", "item []: "]
    k = 0
    for name, ivs in interval_tiers:
        k += 1
        out += [f"    item [{k}]:", '        class = "IntervalTier" ', f"        name = {quote(name)} ",
                "        xmin = 0 ", f"        xmax = {num(xmax)} ", f"        intervals: size = {len(ivs)} "]
        for i, (a, b, text) in enumerate(ivs, 1):
            out += [f"        intervals [{i}]:", f"            xmin = {num(a)} ", f"            xmax = {num(b)} ",
                    f"            text = {quote(text)} "]
    for name, pts in point_tiers:
        k += 1
        out += [f"    item [{k}]:", '        class = "TextTier" ', f"        name = {quote(name)} ",
                "        xmin = 0 ", f"        xmax = {num(xmax)} ", f"        points: size = {len(pts)} "]
        for i, (t, text) in enumerate(pts, 1):
            out += [f"        points [{i}]:", f"            number = {num(t)} ", f"            mark = {quote(text)} "]
    return "\n".join(out) + "\n"


# --- the WAV --------------------------------------------------------------------------------

def wav_info(path):
    try:
        w = wave.open(path)
    except (OSError, wave.Error) as e:
        raise ConvertError(f"{path}: {e}")
    return w.getframerate(), w.getnframes()


# --- TIMIT ----------------------------------------------------------------------------------

def read_timit(path, rate):
    """[(start s, end s, label)] from a TIMIT file of `start end label` lines in samples."""
    out = []
    with open(path, encoding="utf-8") as f:
        lines = f.read().splitlines()
    for n, line in enumerate(lines, 1):
        if not line.strip():
            continue
        parts = line.split(None, 2)
        if len(parts) < 2 or not (parts[0].isdigit() and parts[1].isdigit()):
            raise ConvertError(f"{path}:{n}: not `start end label`: {line!r}")
        a, b = int(parts[0]), int(parts[1])
        if b < a:
            raise ConvertError(f"{path}:{n}: ends ({b}) before it starts ({a})")
        out.append((Decimal(a) / rate, Decimal(b) / rate, parts[2].strip() if len(parts) > 2 else ""))
    return out


def timit(base):
    rate, frames = wav_info(base + ".wav")
    xmax = Decimal(frames) / rate
    tiers, notes = [], []
    for ext, name in ((".txt", "text"), (".wrd", "words"), (".phn", "phones")):
        path = base + ext
        if not os.path.exists(path):
            notes.append(f"no {ext} file, no {name} tier")
            continue
        ivs = read_timit(path, rate)
        zero = [v for v in ivs if v[0] == v[1]]
        if zero:
            notes.append(f"{name}: {len(zero)} zero-length interval(s) left out")
            ivs = [v for v in ivs if v[0] != v[1]]
        lanes = layers(ivs)
        if len(lanes) > 1:
            notes.append(f"{name}: intervals overlap; {len(lanes)} tiers needed, "
                         f"{sum(len(lane) for lane in lanes[1:])} interval(s) moved off the first")
        for i, lane in enumerate(lanes):
            tiers.append((name if i == 0 else f"{name} {i + 1}", fill(lane, xmax)))
    return textgrid(xmax, tiers), notes


# --- Buckeye --------------------------------------------------------------------------------

def read_xlabel(path):
    """[(time, label)] of an xlabel file: the lines after the `#` that ends the header."""
    with open(path, encoding="utf-8", errors="strict") as f:
        lines = f.read().splitlines()
    try:
        start = lines.index("#") + 1
    except ValueError:
        raise ConvertError(f"{path}: no `#` line ending the header; not an xlabel file")
    out, last = [], Decimal(0)
    for n, line in enumerate(lines[start:], start + 1):
        if not line.strip():
            continue
        parts = line.split(None, 2)
        if len(parts) < 3:
            raise ConvertError(f"{path}:{n}: not `time colour label`: {line!r}")
        try:
            t = Decimal(parts[0])
        except Exception:
            raise ConvertError(f"{path}:{n}: not a time: {parts[0]!r}")
        if t < last:
            raise ConvertError(f"{path}:{n}: time {parts[0]} is before the previous one ({num(last)})")
        out.append((t, parts[2].strip()))
        last = t
    return out


def segments(marks):
    """xlabel marks (end time, label) to intervals: each starts where the one before ended."""
    out, t = [], Decimal(0)
    for end, label in marks:
        out.append((t, end, label))
        t = end
    return out


def buckeye(base):
    rate, frames = wav_info(base + ".wav")
    xmax = Decimal(frames) / rate
    tiers, points, notes = [], [], []

    words = read_xlabel(base + ".words")
    fields = [("words", 0), ("canonical", 1), ("realized", 2), ("pos", 3)]
    split = []
    for end, label in words:
        parts = [p.strip() for p in label.split(";")]
        if len(parts) != 4:
            raise ConvertError(f"{base}.words: {label!r} at {num(end)} is not `word; canonical; realized; pos`")
        split.append((end, parts))
    for name, i in fields:
        tiers.append((name, fill(segments([(end, p[i]) for end, p in split]), xmax)))

    if os.path.exists(base + ".phones"):
        tiers.append(("phones", fill(segments(read_xlabel(base + ".phones")), xmax)))
    else:
        notes.append("no .phones file, no phones tier")
    if os.path.exists(base + ".log"):
        points.append(("events", read_xlabel(base + ".log")))
    else:
        notes.append("no .log file, no events tier")
    last = words[-1][0] if words else Decimal(0)
    if last < xmax:
        notes.append(f"the last word ends at {num(last)} s, the audio at {num(xmax)} s: "
                     f"{num(xmax - last)} s left as an empty interval")
    return textgrid(xmax, tiers, points), notes


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("format", choices=["timit", "buckeye"])
    ap.add_argument("base", help="the path without extension")
    ap.add_argument("-o", "--output", help="the TextGrid to write (default ./<name>.TextGrid)")
    args = ap.parse_args(argv)
    try:
        text, notes = (timit if args.format == "timit" else buckeye)(args.base)
    except (ConvertError, OSError, UnicodeDecodeError) as e:
        sys.exit(f"to-textgrid: {e}")
    out = args.output or os.path.basename(args.base) + ".TextGrid"
    with open(out, "w", encoding="utf-8", newline="\n") as f:
        f.write(text)
    print(f"wrote {out} ({text.count('class = \"IntervalTier\"')} interval tiers, "
          f"{text.count('class = \"TextTier\"')} point tiers)")
    for n in notes:
        print("  note:", n)


if __name__ == "__main__":
    main()
