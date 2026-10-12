#!/usr/bin/env python3
"""
Which interval lanes nest in which, and how close are the boundaries two lanes share?

Read-only. Usage:   python3 -I scripts/lane-nesting.py <corpus root> [<corpus root> ...]
Reads every *.TextGrid under each root (UTF-16 with a BOM too). Standard library only.

For every ordered pair of interval tiers (P, C) in a file, and every boundary of P that is not the
file's start or end, it takes the distance to the NEAREST boundary of C. The question is what
"the same instant" means when an editor moves a boundary of one lane and must decide which boundaries
of other lanes go with it:

* the distribution of those distances, in buckets: exactly 0 (to the file's own rounding, 0.05 ms),
  up to 0.5, 1, 2, 5, 10, 20 ms, and beyond. A tolerance sits well inside a gap in this distribution.
* per pair, the share of P's intervals that are exactly a run of C's intervals ("P nests C": a word
  is a run of phones), where both of its boundaries have a C boundary within 0.05 ms.
* only parent -> child pairs are looked at: P has fewer intervals than C.
* a CONTROL: the same number of boundaries at random times, to see where 'close' stops meaning more than chance.
* the ambiguity of a tolerance: P boundaries with two or more C boundaries inside 1, 2 and 5 ms.
* the tiers of a file that have non-empty intervals overlapping (a tier cannot overlap itself in a
  TextGrid, so this is looked for ACROSS tiers of one family: names that differ by a trailing number).

Boundaries next to an empty interval (a pause) are counted apart from boundaries between two labelled
intervals: a pause's edge is a different decision from the edge between two words.
"""
import glob
import os
import random
import re
import sys
from collections import defaultdict

EXACT = 0.05  # ms
BUCKETS = [0.5, 1, 2, 5, 10, 20]


def read_text(path):
    raw = open(path, "rb").read()
    if raw[:2] in (b"\xfe\xff", b"\xff\xfe"):
        return raw.decode("utf-16")
    return raw.decode("utf-8-sig", errors="replace")


def interval_tiers(path):
    """{name: [(xmin, xmax, text)]} for the interval tiers of a TextGrid, in seconds."""
    out = {}
    for part in re.split(r"item \[\d+\]:", read_text(path))[1:]:
        if 'class = "IntervalTier"' not in part:
            continue
        name = re.search(r'name = "(.*?)"', part).group(1)
        out[name] = [(float(m.group(1)), float(m.group(2)), m.group(3))
                     for m in re.finditer(r'xmin = ([\d.e+-]+)\s+xmax = ([\d.e+-]+)\s+text = "(.*?)"', part, re.S)]
    return out


def bucket(ms):
    if ms <= EXACT:
        return "0"
    for b in BUCKETS:
        if ms <= b:
            return f"<={b}"
    return ">20"


ORDER = ["0"] + [f"<={b}" for b in BUCKETS] + [">20"]


def nearest(sorted_times, t):
    import bisect
    i = bisect.bisect_left(sorted_times, t)
    best = min((abs(sorted_times[j] - t) for j in (i - 1, i) if 0 <= j < len(sorted_times)), default=float("inf"))
    return best * 1000


def analyse(files):
    dist = defaultdict(lambda: defaultdict(int))     # (P, C, kind) -> bucket -> count
    nest = defaultdict(lambda: [0, 0, 0])            # (P, C) -> [nested exactly, intervals, nested within 2 ms]
    overlap = defaultdict(int)
    rng = random.Random(1)
    control = defaultdict(lambda: defaultdict(int))  # (P, C) -> bucket -> count, for random times
    crowd = defaultdict(lambda: [0, 0, 0, 0])        # (P, C) -> [boundaries, >1 C boundary within 1 ms, ... within 2 ms, ... within 5 ms]
    for path in files:
        tiers = interval_tiers(path)
        for p, pi in tiers.items():
            for c, ci in tiers.items():
                # only parent -> child: P is the coarser lane (fewer intervals); a phone boundary is
                # not expected to be a word boundary, a word boundary is expected to be a phone boundary
                if p == c or len(pi) >= len(ci):
                    continue
                cb = sorted({x[0] for x in ci} | {x[1] for x in ci})
                for _ in range(1, len(pi)):
                    control[(p, c)][bucket(nearest(cb, rng.uniform(cb[0], cb[-1])))] += 1
                for k in range(1, len(pi)):
                    both = pi[k - 1][2].strip() != "" and pi[k][2].strip() != ""
                    dist[(p, c, "between labels" if both else "next to a pause")][bucket(nearest(cb, pi[k][0]))] += 1
                for k in range(1, len(pi)):
                    row = crowd[(p, c)]
                    row[0] += 1
                    # one boundary written twice (the end of one interval, the start of the next, 1e-16 apart)
                    # is one boundary: C's times closer than EXACT are merged first
                    merged = [x for i, x in enumerate(cb) if i == 0 or (x - cb[i - 1]) * 1000 > EXACT]
                    for j, tol in enumerate((1, 2, 5), 1):
                        row[j] += sum(1 for x in merged if abs(x - pi[k][0]) * 1000 <= tol) > 1
                for a, b, text in pi:
                    if text.strip() == "":
                        continue
                    nest[(p, c)][1] += 1
                    nest[(p, c)][0] += nearest(cb, a) <= EXACT and nearest(cb, b) <= EXACT
                    nest[(p, c)][2] += nearest(cb, a) <= 2 and nearest(cb, b) <= 2
        # overlap between tiers of one family ("words", "words 2")
        for p, pi in tiers.items():
            m = re.match(r"(.*?) (\d+)$", p)
            if m and m.group(1) in tiers:
                a = [x for x in tiers[m.group(1)] if x[2].strip()]
                b = [x for x in pi if x[2].strip()]
                overlap[(m.group(1), p)] += sum(1 for x in b if any(y[0] < x[1] and x[0] < y[1] for y in a))
    return dist, nest, overlap, crowd, control


def report(root, files):
    dist, nest, overlap, crowd, control = analyse(files)
    print(f"\n===== {root}: {len(files)} files =====")
    for (p, c, kind), d in sorted(dist.items()):
        n = sum(d.values())
        if n < 5:
            continue
        print(f"\n  boundaries of [{p}] against the nearest boundary of [{c}], {kind}: {n}")
        print("    " + "  ".join(f"{b}:{100 * d.get(b, 0) / n:5.1f}%" for b in ORDER))
    print("\n  CONTROL: the same count of boundaries at RANDOM times, against the same child lane. Where the real")
    print("  distribution stops standing above this, a tolerance only catches chance.")
    for (p, c), d in sorted(control.items()):
        n = sum(d.values())
        if n >= 5:
            print(f"    [{p}] against [{c}]: " + "  ".join(f"{b}:{100 * d.get(b, 0) / n:5.1f}%" for b in ORDER))
    print("\n  share of [P]'s labelled intervals that are exactly a run of [C]'s intervals (both ends shared)")
    for (p, c), (k, n, k2) in sorted(nest.items()):
        if n >= 5:
            print(f"    {p:>14s} over {c:<14s} exactly {100 * k / n:5.1f}%  ({k} of {n});  within 2 ms {100 * k2 / n:5.1f}%")
    print("\n  AMBIGUOUS: P boundaries with MORE THAN ONE C boundary inside the tolerance (which one is 'the same'?)")
    for (p, c), (n, t1, t2, t5) in sorted(crowd.items()):
        if n >= 5:
            print(f"    {p:>14s} over {c:<14s} of {n}: within 1 ms {t1}, 2 ms {t2}, 5 ms {t5}")
    for (a, b), n in sorted(overlap.items()):
        print(f"\n  [{b}] holds {n} interval(s) that overlap one in [{a}] in time")


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    for root in sys.argv[1:]:
        files = sorted(glob.glob(os.path.join(root, "**", "*.TextGrid"), recursive=True))
        if not files:
            sys.exit(f"no TextGrid under {root}")
        report(root, files)


if __name__ == "__main__":
    main()
