#!/usr/bin/env python3
"""
What would using the schema's `nests` / `siblings` / nesting inference change in boundary linking?

Read-only. Usage:   python3 -I scripts/nesting-use.py <corpus root> [<corpus root> ...]
Standard library only. Reads every *.TextGrid under each root.

Today the editor links, for a boundary moved in lane A, the nearest boundary of each other lane (not an overflow of A's
own base) that is within same_instant_ms (2 ms): the schema's `nests`, `siblings` and `infer` are read but not used. Using
them would link only lanes that are RELATED to A: one nests the other, or they are siblings (one segmentation shown
twice). This script asks, over the real corpus:

 1. which pairs of lanes the inference (docs/annotation-schema-defaults.md, proposal 1) finds related: P nests C when
    at least `min_share` (0.8) of P's labelled intervals are a run of C's intervals with both ends within the tolerance;
    siblings when two lanes have the same number of intervals and at least min_share of the boundaries shared;
 2. for every inner boundary of every lane: the lanes it links to by tolerance alone, and by tolerance among related
    lanes; how many boundaries differ, and which lane pairs they are (the links that nesting would NOT make);
 3. how stable the inferred relations are from one recording to the next (a relation found in some files of a family
    and not in others is a sign that inference per file is not safe on its own).

What is counted is TOLERANCE CANDIDATES, not the editor's links: a boundary of another lane within the tolerance,
whatever else is true. The editor (ui/src/lib/tiers/links.ts, linksOf) also drops a candidate when two boundaries of
a lane are equally near, and when its movement room does not overlap the group's. Neither is modelled here, so the
editor's links are a subset of these candidates and its totals can only be equal or lower.
"""
import glob
import os
import re
import sys
from collections import Counter, defaultdict

TOL = 0.002  # seconds: same_instant_ms
MIN_SHARE = 0.8


def read_text(path):
    raw = open(path, "rb").read()
    if raw[:2] in (b"\xfe\xff", b"\xff\xfe"):
        return raw.decode("utf-16")
    return raw.decode("utf-8-sig", errors="replace")


def interval_tiers(path):
    out = {}
    for part in re.split(r"item \[\d+\]:", read_text(path))[1:]:
        if 'class = "IntervalTier"' not in part:
            continue
        name = re.search(r'name = "(.*?)"', part).group(1)
        out[name] = [(float(m.group(1)), float(m.group(2)), m.group(3))
                     for m in re.finditer(r'xmin = ([\d.e+-]+)\s+xmax = ([\d.e+-]+)\s+text = "(.*?)"', part, re.S)]
    return out


def base(name):
    m = re.match(r"^(.*) [0-9]+$", name)
    return m.group(1) if m else name


def inner(tier):
    return [iv[1] for iv in tier[:-1]]


def near(sorted_ts, t):
    """The nearest of sorted_ts to t, and its distance."""
    import bisect
    i = bisect.bisect_left(sorted_ts, t)
    best = None
    for j in (i - 1, i):
        if 0 <= j < len(sorted_ts):
            d = abs(sorted_ts[j] - t)
            if best is None or d < best:
                best = d
    return best


def nests(parent, child):
    """The share of parent's labelled intervals that are a run of child's intervals, both ends within TOL."""
    cb = sorted({iv[0] for iv in child} | {iv[1] for iv in child})
    lab = [iv for iv in parent if iv[2].strip()]
    if not lab:
        return 0.0
    ok = sum(1 for iv in lab if near(cb, iv[0]) is not None and near(cb, iv[0]) <= TOL and near(cb, iv[1]) <= TOL)
    return ok / len(lab)


def siblings(a, b):
    if len(a) != len(b):
        return 0.0
    bb = sorted(inner(b))
    ts = inner(a)
    if not ts:
        return 0.0
    return sum(1 for t in ts if near(bb, t) is not None and near(bb, t) <= TOL) / len(ts)


def analyse(path):
    tiers = interval_tiers(path)
    names = list(tiers)
    related = {}
    for p in names:
        for c in names:
            if p == c or base(p) == base(c):
                continue
            tp, tc = tiers[p], tiers[c]
            if len(tp) < len(tc) and nests(tp, tc) >= MIN_SHARE:
                related[(p, c)] = "nests"
                related[(c, p)] = "nests"
            elif len(tp) == len(tc) and p < c and siblings(tp, tc) >= MIN_SHARE:
                related[(p, c)] = "siblings"
                related[(c, p)] = "siblings"
    differ = Counter()
    boundaries = 0
    linked_tol = 0
    linked_rel = 0
    for a in names:
        for t in inner(tiers[a]):
            boundaries += 1
            for b in names:
                if b == a or base(a) == base(b):
                    continue
                d = near(sorted(inner(tiers[b])), t) if len(tiers[b]) > 1 else None
                if d is not None and d <= TOL:
                    linked_tol += 1
                    if (a, b) in related:
                        linked_rel += 1
                    else:
                        differ[(a, b)] += 1
    return names, related, boundaries, linked_tol, linked_rel, differ


def main():
    roots = sys.argv[1:]
    if not roots:
        sys.exit(__doc__)
    for root in roots:
        files = sorted(glob.glob(os.path.join(root, "**", "*.TextGrid"), recursive=True))
        total = Counter()
        pairs = Counter()           # (family of P, family of C, kind) -> files where it is found
        seen_pairs = Counter()      # (family P, family C) -> files that have both lanes
        diff_pairs = Counter()
        for f in files:
            names, related, boundaries, lt, lr, differ = analyse(f)
            total["files"] += 1
            total["boundaries"] += boundaries
            total["tolerance candidates"] += lt
            total["links among related lanes"] += lr
            for (a, b), kind in related.items():
                if a < b:
                    pairs[(a, b, kind)] += 1
            for a in names:
                for b in names:
                    if a < b and base(a) != base(b):
                        seen_pairs[(a, b)] += 1
            for k, v in differ.items():
                diff_pairs[k] += v
        print(f"\n== {root}: {total['files']} files, {total['boundaries']} inner boundaries")
        lt, lr = total["tolerance candidates"], total["links among related lanes"]
        print(f"   tolerance candidates: {lt}; among related lanes: {lr}; not made if relations were used: {lt - lr}"
              f" ({(100.0 * (lt - lr) / lt) if lt else 0:.2f} %)")
        print("   relations found (pair, kind): files where found / files that have both lanes")
        for (a, b, kind), n in sorted(pairs.items(), key=lambda kv: -kv[1])[:12]:
            print(f"      {a} / {b}  {kind}: {n} / {seen_pairs[(a, b)]}")
        unrelated = [(k, v) for k, v in diff_pairs.most_common(8)]
        if unrelated:
            print("   links tolerance makes between lanes that were NOT found related (moved lane -> linked lane: boundaries)")
            for (a, b), n in unrelated:
                print(f"      {a} -> {b}: {n}")


if __name__ == "__main__":
    main()
