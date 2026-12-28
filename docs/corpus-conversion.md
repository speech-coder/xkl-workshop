# Converting TIMIT and Buckeye annotations to TextGrid

`scripts/to-textgrid.py` turns the text annotations of one TIMIT or Buckeye recording into a Praat TextGrid, which
the application reads (and Praat opens). Standard library only; tests in `scripts/test_to_textgrid.py`.

```
python3 -I scripts/to-textgrid.py timit   D:/officina/data/timit/LDC93S1            -o LDC93S1.TextGrid
python3 -I scripts/to-textgrid.py buckeye D:/officina/data/buckeye/s01/s0101a/s0101a -o s0101a.TextGrid
```

The argument is the path without extension; the WAV beside it gives the rate and the duration. Nothing is written
next to the inputs. To open a recording in the application, put the WAV and the TextGrid together in the corpus
folder (the TextGrid's name starts with the WAV's: `LDC93S1.wav`, `LDC93S1.TextGrid`).

## What the formats mean

| | TIMIT (`.wrd`, `.phn`, `.txt`) | Buckeye (`.words`, `.phones`, `.log`) |
|---|---|---|
| line | `start end label` | `time colour label` |
| unit | **samples** at the WAV's rate (16 kHz) | seconds |
| time is | the segment's start and end | the segment's **end**; the first one starts at 0 |
| tiers written | `text`, `words`, `phones` | `words`, `canonical`, `realized`, `pos`, `phones`, `events` (a point tier) |

Buckeye's `.words` label is `word; canonical phones; realized phones; part of speech`; the four fields become four
tiers with the same boundaries. The end-time reading is the xlabel convention, and it was checked on the audio: with
it, the 76 pauses (`SIL`, under 3 s) of `s0101a` average -60 dB and the 1,285 vowels -40 dB; read as start times the
two are -44 and -46 dB, which is not speech and silence.

## What the TextGrid needs that the formats do not give

- An interval tier covers `[0, duration]` with no gap: time no annotation covers becomes an interval with an empty
  label, as Praat writes it. Buckeye ends 8 ms before the audio does, TIMIT starts with 0.19 s of silence.
- An interval tier cannot overlap, and TIMIT's words do (*had* ends at sample 10337, *your* starts at 9190). The
  overlapping word goes to a further tier, `words 2`, and no time is changed.
- `xmax` is the WAV's duration. An annotation that ends after the audio is an error, not clipped.
- A zero-length interval is left out and the script says so. Labels with a quote are written with it doubled.

## What was tested (`LDC93S1`, `s0101a`)

- **The files are well formed.** Two independent TextGrid parsers (`praatio`, `textgrid`, in a throwaway virtual
  environment) read both and agree on every tier and its interval count; this application's reader (`api/tiers`)
  reads both. Praat itself was not available.
- **In the application** (the SPA on a corpus of the two recordings): TIMIT shows `text`, `words`, `words 2`, `phones`
  (37 phone intervals) with *she had dark suit ...* on the first word tier and *your* on the second; Buckeye shows six
  tiers with 3,389 phone intervals and 1,218 words over 623 s, in 3.6 s, with no page error.
- The converter's tests break when it is broken on purpose: end times read as start times, overlaps not moved to
  another tier, gaps not filled, `xmax` taken from the last annotation, quotes not doubled.

## Not done

- One recording of each. The rest of Buckeye (`BSC.db`, the other speakers) and TIMIT were not converted; the
  script takes one recording at a time.
- Buckeye's `.txt` (the transcript by turn, with no times) is not used.
- A ten-minute recording opens, but at full zoom its 3,389 phone labels overlap into a block: the page does not
  thin labels out at low zoom.
- Not opened in Praat.

## In the app

The app reads TIMIT and Buckeye label files itself (`api/labels`), by the same rules, so nothing needs converting
first: keep `<name>.phn`, `.wrd` (and `.txt`) or `<name>.words`, `.phones` (and `.log`) beside `<name>.wav`. They are
imported the first time the recording is opened, as the annotation `timit` or `buckeye`, and left as they are.
Unlike the script, the app holds a label that ends under 10 ms after the audio at its end, and leaves out a label of
no length, noting it in the annotation.

The `.wav` must be a RIFF file. The `.WAV` files of TIMIT's original distribution are NIST SPHERE, which is not read.
