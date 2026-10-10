#!/usr/bin/env python3
"""Tests for scripts/to-textgrid.py. Standard library only: python3 -I scripts/test_to_textgrid.py

The inputs are tiny files made here, so the tests need no corpus. The TextGrid is read back with a
reader written for the test (a regular expression per field), not with the converter's own writer
in reverse, so a mistake in the writer's layout is not repeated in its check.
"""
import contextlib
import importlib.util
import io
import os
import re
import struct
import tempfile
import unittest
import wave
from decimal import Decimal

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("to_textgrid", os.path.join(HERE, "to-textgrid.py"))
tt = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tt)

RATE = 16000


def make_wav(path, seconds, rate=RATE):
    w = wave.open(path, "wb")
    w.setnchannels(1)
    w.setsampwidth(2)
    w.setframerate(rate)
    w.writeframes(struct.pack("<h", 0) * int(seconds * rate))
    w.close()


def write(path, text):
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def read_back(text):
    """{tier name: ('interval'|'point', [(xmin, xmax, text)] or [(t, mark)])}, and the grid's xmax."""
    xmax = Decimal(re.search(r"^xmax = (\S+) $", text, re.M).group(1))
    out = {}
    for part in re.split(r"^    item \[\d+\]:\n", text, flags=re.M)[1:]:
        kind = "interval" if 'class = "IntervalTier"' in part else "point"
        name = re.search(r'^        name = "(.*)" $', part, re.M).group(1).replace('""', '"')
        if kind == "interval":
            rows = [(Decimal(a), Decimal(b), t.replace('""', '"')) for a, b, t in re.findall(
                r'xmin = (\S+) \n\s+xmax = (\S+) \n\s+text = "(.*)" $', part.split("intervals: size", 1)[1], re.M)]
        else:
            rows = [(Decimal(a), t.replace('""', '"')) for a, t in re.findall(
                r'number = (\S+) \n\s+mark = "(.*)" $', part, re.M)]
        out[name] = (kind, rows)
    return xmax, out


def tiles(rows, xmax):
    """True if the intervals cover [0, xmax] with no gap and no overlap."""
    t = Decimal(0)
    for a, b, _ in rows:
        if a != t or b < a:
            return False
        t = b
    return t == xmax


class TimitTests(unittest.TestCase):
    def setUp(self):
        self.d = tempfile.TemporaryDirectory()
        self.base = os.path.join(self.d.name, "S1")
        make_wav(self.base + ".wav", 1.0)  # 16000 samples

    def tearDown(self):
        self.d.cleanup()

    def convert(self):
        text, notes = tt.timit(self.base)
        return read_back(text), notes

    def test_samples_become_seconds_and_gaps_become_empty_intervals(self):
        write(self.base + ".phn", "800 1600 a\n1600 4000 b\n")
        (xmax, tiers), _ = self.convert()
        self.assertEqual(xmax, Decimal(1))
        rows = tiers["phones"][1]
        self.assertEqual(rows, [(Decimal("0"), Decimal("0.05"), ""), (Decimal("0.05"), Decimal("0.1"), "a"),
                                (Decimal("0.1"), Decimal("0.25"), "b"), (Decimal("0.25"), Decimal("1"), "")])
        self.assertTrue(tiles(rows, xmax))

    def test_overlapping_words_move_to_another_tier_and_no_time_changes(self):
        # TIMIT's "had your": the second starts before the first ends.
        write(self.base + ".wrd", "1000 3000 had\n2000 4000 your\n5000 6000 dark\n")
        (xmax, tiers), notes = self.convert()
        words = [r for r in tiers["words"][1] if r[2]]
        words2 = [r for r in tiers["words 2"][1] if r[2]]
        self.assertEqual(words, [(Decimal("0.0625"), Decimal("0.1875"), "had"), (Decimal("0.3125"), Decimal("0.375"), "dark")])
        self.assertEqual(words2, [(Decimal("0.125"), Decimal("0.25"), "your")])
        for name in ("words", "words 2"):
            self.assertTrue(tiles(tiers[name][1], xmax), name)
        self.assertTrue(any("overlap" in n for n in notes))

    def test_no_second_tier_when_nothing_overlaps(self):
        write(self.base + ".wrd", "0 1000 a\n1000 2000 b\n")
        (_, tiers), notes = self.convert()
        self.assertNotIn("words 2", tiers)
        self.assertEqual(notes, ["no .txt file, no text tier", "no .phn file, no phones tier"])

    def test_text_line_is_one_sentence_over_its_samples(self):
        write(self.base + ".txt", "0 8000 She had your dark suit.\n")
        (xmax, tiers), _ = self.convert()
        self.assertEqual(tiers["text"][1], [(Decimal(0), Decimal("0.5"), "She had your dark suit."), (Decimal("0.5"), xmax, "")])

    def test_quotes_in_a_label_are_doubled_and_come_back(self):
        write(self.base + ".wrd", '0 1000 say "hi"\n')
        raw, _ = tt.timit(self.base)
        self.assertIn('text = "say ""hi""" ', raw)
        (_, tiers), _ = self.convert()
        self.assertEqual(tiers["words"][1][0][2], 'say "hi"')

    def test_an_annotation_after_the_audio_is_refused_not_clipped(self):
        write(self.base + ".phn", "0 20000 a\n")  # the audio is 16000 samples
        with self.assertRaises(tt.ConvertError):
            tt.timit(self.base)

    def test_a_malformed_line_is_refused_with_its_place(self):
        write(self.base + ".phn", "0 100 a\nnot numbers\n")
        with self.assertRaises(tt.ConvertError) as c:
            tt.timit(self.base)
        self.assertIn(":2:", str(c.exception))

    def test_zero_length_intervals_are_left_out_and_said(self):
        write(self.base + ".phn", "0 100 a\n100 100 x\n100 200 b\n")
        (_, tiers), notes = self.convert()
        self.assertEqual([r[2] for r in tiers["phones"][1] if r[2]], ["a", "b"])
        self.assertTrue(any("zero-length" in n for n in notes))


BUCKEYE_WORDS = """signal s.sd
type 0
comment made by hand
color 122
font -misc-*
separator ;
nfields 3
#
   0.250000 122 {B_TRANS}; B; B; null
   0.750000 122 hello; hh ah l ow; hh l ow; UH
   1.000000 122 <SIL>; S; S; null
"""
BUCKEYE_PHONES = BUCKEYE_WORDS.split("#")[0].replace("nfields 3", "nfields 1") + """#
   0.250000  121 {B_TRANS}
   0.500000  121 hh
   0.750000  122 l
   1.000000  121 SIL
"""
BUCKEYE_LOG = BUCKEYE_PHONES.split("#")[0] + """#
   0.600000  121 <VOICE=creaky>
   0.900000  121 <IVER_overlap-start>
"""


class BuckeyeTests(unittest.TestCase):
    def setUp(self):
        self.d = tempfile.TemporaryDirectory()
        self.base = os.path.join(self.d.name, "s0101a")
        make_wav(self.base + ".wav", 1.5)
        write(self.base + ".words", BUCKEYE_WORDS)
        write(self.base + ".phones", BUCKEYE_PHONES)
        write(self.base + ".log", BUCKEYE_LOG)

    def tearDown(self):
        self.d.cleanup()

    def convert(self):
        text, notes = tt.buckeye(self.base)
        return read_back(text), notes

    def test_the_time_is_the_END_of_the_segment_and_the_first_one_starts_at_zero(self):
        (xmax, tiers), _ = self.convert()
        self.assertEqual(tiers["words"][1][:3], [(Decimal(0), Decimal("0.25"), "{B_TRANS}"),
                                                 (Decimal("0.25"), Decimal("0.75"), "hello"),
                                                 (Decimal("0.75"), Decimal("1"), "<SIL>")])
        self.assertEqual(tiers["phones"][1][:3], [(Decimal(0), Decimal("0.25"), "{B_TRANS}"),
                                                  (Decimal("0.25"), Decimal("0.5"), "hh"),
                                                  (Decimal("0.5"), Decimal("0.75"), "l")])

    def test_the_four_word_fields_are_four_tiers_with_the_same_boundaries(self):
        (xmax, tiers), _ = self.convert()
        self.assertEqual([r[2] for r in tiers["words"][1]][:3], ["{B_TRANS}", "hello", "<SIL>"])
        self.assertEqual([r[2] for r in tiers["canonical"][1]][:3], ["B", "hh ah l ow", "S"])
        self.assertEqual([r[2] for r in tiers["realized"][1]][:3], ["B", "hh l ow", "S"])
        self.assertEqual([r[2] for r in tiers["pos"][1]][:3], ["null", "UH", "null"])
        starts = {tuple((a, b) for a, b, _ in tiers[n][1]) for n in ("words", "canonical", "realized", "pos")}
        self.assertEqual(len(starts), 1)

    def test_every_interval_tier_covers_the_audio_to_its_end(self):
        (xmax, tiers), notes = self.convert()
        self.assertEqual(xmax, Decimal("1.5"))
        for name, (kind, rows) in tiers.items():
            if kind == "interval":
                self.assertTrue(tiles(rows, xmax), name)
        # the last word ends at 1.0 s and the audio at 1.5 s: an empty interval, and a note
        self.assertEqual(tiers["words"][1][-1], (Decimal(1), Decimal("1.5"), ""))
        self.assertTrue(any("empty interval" in n for n in notes))

    def test_the_log_is_a_point_tier_at_the_times_given(self):
        (_, tiers), _ = self.convert()
        self.assertEqual(tiers["events"], ("point", [(Decimal("0.6"), "<VOICE=creaky>"), (Decimal("0.9"), "<IVER_overlap-start>")]))

    def test_a_missing_phones_or_log_file_only_drops_that_tier(self):
        os.remove(self.base + ".phones")
        os.remove(self.base + ".log")
        (_, tiers), notes = self.convert()
        self.assertEqual(list(tiers), ["words", "canonical", "realized", "pos"])
        self.assertEqual(len(notes), 3)

    def test_times_going_backwards_are_refused(self):
        write(self.base + ".words", BUCKEYE_WORDS.replace("0.750000 122 hello", "0.100000 122 hello"))
        with self.assertRaises(tt.ConvertError):
            tt.buckeye(self.base)

    def test_a_word_line_without_four_fields_is_refused(self):
        write(self.base + ".words", BUCKEYE_WORDS.replace("hello; hh ah l ow; hh l ow; UH", "hello; hh ah l ow"))
        with self.assertRaises(tt.ConvertError):
            tt.buckeye(self.base)

    def test_a_file_that_is_not_xlabel_is_refused(self):
        write(self.base + ".words", "just some text\n")
        with self.assertRaises(tt.ConvertError):
            tt.buckeye(self.base)


class CommandLineTests(unittest.TestCase):
    def test_writes_the_file_and_reports_the_tiers(self):
        with tempfile.TemporaryDirectory() as d:
            base = os.path.join(d, "S1")
            make_wav(base + ".wav", 1.0)
            write(base + ".wrd", "0 1000 a\n")
            out = os.path.join(d, "out.TextGrid")
            with contextlib.redirect_stdout(io.StringIO()) as said:
                tt.main(["timit", base, "-o", out])
            self.assertIn("wrote", said.getvalue())
            with open(out, encoding="utf-8") as f:
                text = f.read()
            self.assertTrue(text.startswith('File type = "ooTextFile"\nObject class = "TextGrid"\n'))
            xmax, tiers = read_back(text)
            self.assertEqual(list(tiers), ["words"])

    def test_a_missing_wav_is_an_error_not_a_traceback(self):
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(SystemExit):
                tt.main(["timit", os.path.join(d, "none"), "-o", os.path.join(d, "o")])


if __name__ == "__main__":
    unittest.main()
