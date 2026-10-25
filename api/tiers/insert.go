package tiers

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// newPoint is a point to be inserted: where, with what mark, and after which of the tier's points (counted in the
// file as it is, 0 for before the first) it goes.
type newPoint struct {
	t      float64
	mark   string // the text, as Parse will read it back
	quoted string
	anchor int
}

// newInterval is an interval to be inserted into an interval tier: where it runs, with what text (which may be empty:
// an unlabeled stretch), and after which of the tier's intervals (counted in the file as it is, 0 for before the
// first) it goes in the file.
type newInterval struct {
	t0, t1 float64
	text   string
	quoted string
	anchor int
}

// plans are the insertions, per item.
type plans struct {
	pts map[int][]newPoint
	ivs map[int][]newInterval
}

// items are the tiers that have something inserted.
func (p plans) items() map[int]bool {
	out := map[int]bool{}
	for item := range p.pts {
		out[item] = true
	}
	for item := range p.ivs {
		out[item] = true
	}
	return out
}

// planInserts checks the inserts and says, per item, where each goes. A tier's points that are kept (not deleted)
// are taken as they will be after the other edits, and a new point goes after the last of them that is before it.
func planInserts(text string, idx []itemIndex, edits []Edit, deleted map[int]map[int]bool) (plans, error) {
	var out map[int][]newPoint
	ivOut := map[int][]newInterval{}
	var file *File
	for n, e := range edits {
		if !e.Insert {
			continue
		}
		fail := func(f string, a ...any) error {
			return fmt.Errorf("edit %d (insert in item %d): %s", n+1, e.Item, fmt.Sprintf(f, a...))
		}
		if e.Item < 1 || e.Item > len(idx) {
			return plans{}, fail("there is no item %d (the file has %d)", e.Item, len(idx))
		}
		if idx[e.Item-1].class == "IntervalTier" {
			ni, err := planInterval(e, len(idx[e.Item-1].ivs), fail)
			if err != nil {
				return plans{}, err
			}
			ivOut[e.Item] = append(ivOut[e.Item], ni)
			continue
		}
		if idx[e.Item-1].class != "TextTier" {
			return plans{}, fail("only a point tier or an interval tier takes a new item, and item %d is a %q", e.Item, idx[e.Item-1].class)
		}
		if e.Delete || e.T0 != nil || e.T1 != nil || e.Index != 0 {
			return plans{}, fail("an insertion says where (t_s) and what (text), and nothing else")
		}
		if e.T == nil || e.Text == nil {
			return plans{}, fail("it needs t_s and text")
		}
		if err := finite(*e.T); err != nil {
			return plans{}, fail("%v", err)
		}
		q, err := quote(*e.Text)
		if err != nil {
			return plans{}, fail("%v", err)
		}
		if file == nil {
			if file, err = parseFile(text); err != nil {
				return plans{}, err
			}
		}
		var tier *PointTier
		for i := range file.PointTiers {
			if file.PointTiers[i].Item == e.Item {
				tier = &file.PointTiers[i]
			}
		}
		if tier == nil || len(tier.Points) != len(idx[e.Item-1].pts) {
			return plans{}, fail("the point tier could not be read")
		}
		// each kept point's time once the other edits are made
		final := make([]float64, len(tier.Points))
		for k, p := range tier.Points {
			final[k] = p.T
		}
		for _, o := range edits {
			if o.Item == e.Item && !o.Insert && !o.Delete && o.T != nil && o.Index >= 1 && o.Index <= len(final) {
				final[o.Index-1] = *o.T
			}
		}
		anchor := 0
		for k := range final {
			if deleted[e.Item][k+1] {
				continue
			}
			if final[k] == *e.T {
				return plans{}, fail("a point is already at %v", *e.T)
			}
			if final[k] < *e.T {
				anchor = k + 1
			}
		}
		for _, other := range out[e.Item] {
			if other.t == *e.T {
				return plans{}, fail("two points are inserted at %v", *e.T)
			}
		}
		if out == nil {
			out = map[int][]newPoint{}
		}
		out[e.Item] = append(out[e.Item], newPoint{t: *e.T, mark: *e.Text, quoted: q, anchor: anchor})
	}
	for item := range out {
		sort.SliceStable(out[item], func(i, j int) bool { return out[item][i].t < out[item][j].t })
	}
	for item := range ivOut {
		sort.SliceStable(ivOut[item], func(i, j int) bool { return ivOut[item][i].t0 < ivOut[item][j].t0 })
	}
	return plans{pts: out, ivs: ivOut}, nil
}

// planInterval checks an insertion into an interval tier: Index is the interval of the file it goes after (0: before
// the first), T0 and T1 where it runs, Text what it says (empty is a stretch with no label).
func planInterval(e Edit, n int, fail func(string, ...any) error) (newInterval, error) {
	if e.Delete || e.T != nil {
		return newInterval{}, fail("an interval is inserted with t0_s, t1_s and text, and nothing else")
	}
	if n == 0 {
		return newInterval{}, fail("the tier has no interval to cut: it has nowhere to say where a new one runs")
	}
	if e.Index < 0 || e.Index > n {
		return newInterval{}, fail("it goes after interval %d, and the tier has %d", e.Index, n)
	}
	if e.T0 == nil || e.T1 == nil || e.Text == nil {
		return newInterval{}, fail("it needs t0_s, t1_s and text")
	}
	for _, v := range []float64{*e.T0, *e.T1} {
		if err := finite(v); err != nil {
			return newInterval{}, fail("%v", err)
		}
	}
	if !(*e.T1 > *e.T0) {
		return newInterval{}, fail("it would end (%v) at or before it starts (%v)", *e.T1, *e.T0)
	}
	q, err := quote(*e.Text)
	if err != nil {
		return newInterval{}, fail("%v", err)
	}
	return newInterval{t0: *e.T0, t1: *e.T1, text: *e.Text, quoted: q, anchor: e.Index}, nil
}

func parseFile(text string) (*File, error) {
	return Parse(strings.NewReader(text))
}

// renumber says what to do to the lines of one tier for its deletions and insertions: delete the blocks that go,
// write the new ones, number every block that is left, and write the size again.
func renumber(text string, it itemIndex, item int, gone map[int]bool, add []newPoint, addIv []newInterval) ([]splice, error) {
	if it.size == (span{}) {
		return nil, fmt.Errorf("item %d has no size line to write again after an edit that adds or removes", item)
	}
	var out []splice
	n := len(it.ivs)
	if it.class == "TextTier" {
		n = len(it.pts)
	}
	block := func(k int) (b, hdr span) {
		if it.class == "IntervalTier" {
			return it.ivs[k-1].block, it.ivs[k-1].hdr
		}
		return it.pts[k-1].block, it.pts[k-1].hdr
	}
	eol := lineEnding(text)
	number := 0
	place := func(np newPoint) {
		number++
		// the new block, made from a block of the tier's own
		var at int
		var block string
		if len(it.pts) > 0 {
			tpl := it.pts[0]
			raw := text[tpl.block.a:tpl.block.b]
			block = withValues(raw, tpl, np, number)
			if np.anchor > 0 {
				at = it.pts[np.anchor-1].block.b
			} else {
				at = tpl.block.a
			}
		} else {
			// an empty tier: the lines Praat writes, the fields one step in from the header
			line := text[:it.size.a]
			indent := line[strings.LastIndexByte(line, '\n')+1:]
			indent = indent[:len(indent)-len(strings.TrimLeft(indent, " \t"))] // the blocks start where the size line does
			block = indent + "points [" + strconv.Itoa(number) + "]:" + eol + indent + "    number = " + num(np.t) + " " + eol + indent + "    mark = " + np.quoted + " " + eol
			at = it.size.b
			if k := strings.IndexByte(text[at:], '\n'); k >= 0 {
				at += k + 1
			} else {
				at = len(text) // no line end after the size line: the fix below starts a line for the block
			}
		}
		// after a last block that has no line end of its own, the new one starts a line and ends without one
		if at > 0 && at <= len(text) && text[at-1] != '\n' {
			block = eol + strings.TrimSuffix(block, eol)
		}
		out = append(out, splice{span: span{at, at}, to: block})
	}
	placeIv := func(ni newInterval) {
		number++
		tpl := it.ivs[0]
		block := withIntervalValues(text[tpl.block.a:tpl.block.b], tpl, ni, number)
		at := tpl.block.a
		if ni.anchor > 0 {
			at = it.ivs[ni.anchor-1].block.b
		}
		if at > 0 && at <= len(text) && text[at-1] != '\n' {
			block = eol + strings.TrimSuffix(block, eol)
		}
		out = append(out, splice{span: span{at, at}, to: block})
	}
	for _, np := range add {
		if np.anchor == 0 {
			place(np)
		}
	}
	for _, ni := range addIv {
		if ni.anchor == 0 {
			placeIv(ni)
		}
	}
	for k := 1; k <= n; k++ {
		b, hdr := block(k)
		if gone[k] {
			out = append(out, splice{span: b, to: ""})
		} else {
			number++
			if number != k {
				out = append(out, splice{span: hdr, to: strconv.Itoa(number)})
			}
		}
		for _, np := range add {
			if np.anchor == k {
				place(np)
			}
		}
		for _, ni := range addIv {
			if ni.anchor == k {
				placeIv(ni)
			}
		}
	}
	out = append(out, splice{span: it.size, to: strconv.Itoa(number)})
	return out, nil
}

// withIntervalValues is an interval's block with a new number in its header and a new start, end and text.
func withIntervalValues(raw string, tpl ivSpans, ni newInterval, number int) string {
	base := tpl.block.a
	type rep struct {
		a, b int
		to   string
	}
	reps := []rep{
		{tpl.hdr.a - base, tpl.hdr.b - base, strconv.Itoa(number)},
		{tpl.xmin.a - base, tpl.xmin.b - base, num(ni.t0)},
		{tpl.xmax.a - base, tpl.xmax.b - base, num(ni.t1)},
		{tpl.text.a - base, tpl.text.b - base, ni.quoted},
	}
	sort.Slice(reps, func(i, j int) bool { return reps[i].a > reps[j].a })
	for _, r := range reps {
		raw = raw[:r.a] + r.to + raw[r.b:]
	}
	if !strings.HasSuffix(raw, "\n") {
		eol := "\n"
		if strings.Contains(raw, "\r\n") {
			eol = "\r\n"
		}
		raw += eol
	}
	return raw
}

// withValues is a point's block with a new number in its header and a new time and mark.
func withValues(raw string, tpl ptSpans, np newPoint, number int) string {
	base := tpl.block.a
	type rep struct {
		a, b int
		to   string
	}
	reps := []rep{
		{tpl.hdr.a - base, tpl.hdr.b - base, strconv.Itoa(number)},
		{tpl.number.a - base, tpl.number.b - base, num(np.t)},
		{tpl.mark.a - base, tpl.mark.b - base, np.quoted},
	}
	sort.Slice(reps, func(i, j int) bool { return reps[i].a > reps[j].a })
	for _, r := range reps {
		raw = raw[:r.a] + r.to + raw[r.b:]
	}
	if !strings.HasSuffix(raw, "\n") {
		eol := "\n"
		if strings.Contains(raw, "\r\n") {
			eol = "\r\n"
		}
		raw += eol
	}
	return raw
}

// lineEnding is the file's: the first line break in it says (a file is all one or the other, and the lines around
// an insertion may be few or none).
func lineEnding(text string) string {
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}
