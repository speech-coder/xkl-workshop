package tiers

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Edit changes one interval or one point of a TextGrid. Item and Index are 1-based, as the file counts
// them (Tier.Item, and the interval's or point's place in its tier). Only the fields that are set change.
//
// Moving a boundary between two intervals is two edits, the T1 of the first and the T0 of the second, to
// the same time: the file holds the boundary twice, and an edit that left them apart would be refused.
//
// Delete removes the interval or the point altogether: its block of lines goes, the ones after it are numbered
// down, and the tier's size is written again. Item and Index of every edit are as the file counts them BEFORE
// any edit, whatever is deleted. Deleting an interval leaves a gap, so the caller also says where its neighbours
// now meet: the T1 of the interval before it (or the T0 of the one after it, when it is the first) set to the
// time the deleted interval ended (began). A deletion that leaves the neighbours apart is refused, as is one that
// would leave a tier with no interval, or edit what is deleted.
//
// Insert adds a point: its block of lines is made from one of the tier's own (so layout and line endings are the
// file's), put where its time says, and the ones after it are numbered up and the tier's size written again.
type Edit struct {
	Item  int      `json:"item"`
	Index int      `json:"index"`
	Text  *string  `json:"text,omitzero"` // an interval's text, or a point's mark
	T0    *float64 `json:"t0_s,omitzero"` // an interval's start, seconds
	T1    *float64 `json:"t1_s,omitzero"` // an interval's end, seconds
	T     *float64 `json:"t_s,omitzero"`  // a point's time, seconds
	// Delete removes this interval or point.
	Delete bool `json:"delete,omitzero"`
	// Insert adds a point to a point tier, at T with the mark Text (Index is not used: it has no number in the file
	// yet). It goes in time order among the tier's points as they will be after the other edits.
	Insert bool `json:"insert,omitzero"`
}

// splice is one change to the text: what is in the span becomes `to`.
type splice struct {
	span
	to string
	// ord is the order they were made in, which settles where two are at the same place: the later is written later.
	ord int
}

// Patch applies edits to the bytes of a long-format TextGrid and returns the new bytes.
//
// It does not write the file out again from a model. It finds the value of each field to change and
// replaces just that, so everything else is the original's, byte for byte: the encoding and byte-order
// mark, the line endings, the layout and number formats Praat chose, tiers this package does not read,
// whitespace. With no edits the result IS the input. A rewrite from a model would instead change what
// nobody asked to change (the 1e-16 differences in LaMIT's times, trailing spaces, a tier's order).
//
// It refuses, and returns nothing, when the result would not be a valid TextGrid, when an edit names
// something that is not there, and when the file does not survive being decoded and encoded again
// unchanged (invalid UTF-8, an unpaired UTF-16 surrogate): patching such a file would alter bytes
// nobody meant to touch.
func Patch(raw []byte, edits []Edit) ([]byte, error) {
	if len(edits) == 0 {
		return raw, nil
	}
	enc, body := splitBOM(raw)
	text, err := enc.decode(body)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(enc.encode(text), body) {
		return nil, errors.New("the file does not survive being decoded and written back unchanged " +
			"(invalid UTF-8 or UTF-16); save it as UTF-8 or UTF-16 from Praat first")
	}
	idx, err := index(text)
	if err != nil {
		return nil, err
	}

	var splices []splice
	seen := map[span]bool{}
	put := func(sp span, to string) error {
		if seen[sp] {
			return errors.New("the same value is edited twice")
		}
		seen[sp] = true
		splices = append(splices, splice{span: sp, to: to})
		return nil
	}
	deleted := map[int]map[int]bool{} // item -> indexes removed
	for n, e := range edits {
		if !e.Delete {
			continue
		}
		fail := func(f string, a ...any) error {
			return fmt.Errorf("edit %d (item %d, index %d): %s", n+1, e.Item, e.Index, fmt.Sprintf(f, a...))
		}
		if e.Item < 1 || e.Item > len(idx) {
			return nil, fail("there is no item %d (the file has %d)", e.Item, len(idx))
		}
		if e.Text != nil || e.T0 != nil || e.T1 != nil || e.T != nil {
			return nil, fail("an edit that deletes says nothing else; what is deleted is not also changed")
		}
		it := idx[e.Item-1]
		var count int
		switch it.class {
		case "IntervalTier":
			count = len(it.ivs)
		case "TextTier":
			count = len(it.pts)
		default:
			return nil, fail("item %d is a %q, which is not edited", e.Item, it.class)
		}
		if e.Index < 1 || e.Index > count {
			return nil, fail("there is nothing numbered %d to delete (the tier has %d)", e.Index, count)
		}
		if deleted[e.Item] == nil {
			deleted[e.Item] = map[int]bool{}
		}
		if deleted[e.Item][e.Index] {
			return nil, fail("deleted twice")
		}
		deleted[e.Item][e.Index] = true
		if it.class == "IntervalTier" && len(deleted[e.Item]) >= count {
			return nil, fail("a tier keeps at least one interval")
		}
	}
	inserts, err := planInserts(text, idx, edits, deleted)
	if err != nil {
		return nil, err
	}
	for n, e := range edits {
		if e.Delete || e.Insert {
			continue
		}
		fail := func(f string, a ...any) error {
			return fmt.Errorf("edit %d (item %d, index %d): %s", n+1, e.Item, e.Index, fmt.Sprintf(f, a...))
		}
		if e.Item < 1 || e.Item > len(idx) {
			return nil, fail("there is no item %d (the file has %d)", e.Item, len(idx))
		}
		if deleted[e.Item][e.Index] {
			return nil, fail("it is also deleted")
		}
		it := idx[e.Item-1]
		switch it.class {
		case "IntervalTier":
			if e.T != nil {
				return nil, fail("t_s is for a point, and this is an interval tier")
			}
			if e.Index < 1 || e.Index > len(it.ivs) {
				return nil, fail("there is no interval %d (the tier has %d)", e.Index, len(it.ivs))
			}
			iv := it.ivs[e.Index-1]
			if e.Text != nil {
				q, err := quote(*e.Text)
				if err != nil {
					return nil, fail("%v", err)
				}
				if err := put(iv.text, q); err != nil {
					return nil, fail("%v", err)
				}
			}
			for _, f := range []struct {
				v  *float64
				sp span
			}{{e.T0, iv.xmin}, {e.T1, iv.xmax}} {
				if f.v == nil {
					continue
				}
				if err := finite(*f.v); err != nil {
					return nil, fail("%v", err)
				}
				if err := put(f.sp, num(*f.v)); err != nil {
					return nil, fail("%v", err)
				}
			}
		case "TextTier":
			if e.T0 != nil || e.T1 != nil {
				return nil, fail("t0_s and t1_s are for an interval, and this is a point tier")
			}
			if e.Index < 1 || e.Index > len(it.pts) {
				return nil, fail("there is no point %d (the tier has %d)", e.Index, len(it.pts))
			}
			pt := it.pts[e.Index-1]
			if e.Text != nil {
				q, err := quote(*e.Text)
				if err != nil {
					return nil, fail("%v", err)
				}
				if err := put(pt.mark, q); err != nil {
					return nil, fail("%v", err)
				}
			}
			if e.T != nil {
				if err := finite(*e.T); err != nil {
					return nil, fail("%v", err)
				}
				if err := put(pt.number, num(*e.T)); err != nil {
					return nil, fail("%v", err)
				}
			}
		default:
			return nil, fail("item %d is a %q, which is not edited", e.Item, it.class)
		}
	}

	// Deleted blocks go, inserted ones come in, the ones after are numbered, and the tier's size follows.
	items := map[int]bool{}
	for item := range deleted {
		items[item] = true
	}
	for item := range inserts.items() {
		items[item] = true
	}
	for item := range items {
		sp, err := renumber(text, idx[item-1], item, deleted[item], inserts.pts[item], inserts.ivs[item])
		if err != nil {
			return nil, err
		}
		splices = append(splices, sp...)
	}

	for i := range splices {
		splices[i].ord = i
	}
	// Where two meet, the wider goes first, so that an insertion at the start of what is deleted is whole.
	sort.Slice(splices, func(i, j int) bool {
		if splices[i].a != splices[j].a {
			return splices[i].a > splices[j].a
		}
		if splices[i].b != splices[j].b {
			return splices[i].b > splices[j].b
		}
		return splices[i].ord > splices[j].ord
	})
	var b strings.Builder
	b.Grow(len(text))
	end := len(text)
	pieces := make([]string, 0, 2*len(splices)+1)
	for _, sp := range splices {
		pieces = append(pieces, text[sp.b:end], sp.to)
		end = sp.a
	}
	pieces = append(pieces, text[:end])
	for _, piece := range slices.Backward(pieces) {
		b.WriteString(piece)
	}
	out := b.String()

	if err := checkEdited(text, out, edits, deleted, inserts); err != nil {
		return nil, err
	}
	return append(enc.bom(), enc.encode(out)...), nil
}

func finite(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return errors.New("a time must be a finite number")
	}
	return nil
}

// num writes a time as the shortest decimal that reads back as the same float64.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// quote writes a label as Praat does: in quotes, a quote inside doubled. A label is one line: this package
// reads one line per value, and a line break inside a label would be read back as something else.
func quote(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", errors.New("the text is not valid UTF-8")
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 || r == 0x85 {
			return "", fmt.Errorf("the text has a control character (%U); a label is one line", r)
		}
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`, nil
}

// checkEdited parses both versions and checks that the edit changed what was asked and left the rest alone,
// and that the tiers it touched are still tiers: intervals in order, none empty or backwards, a boundary
// the same on both sides, points increasing and inside the file.
func checkEdited(before, after string, edits []Edit, deleted map[int]map[int]bool, inserts plans) error {
	a, err := Parse(strings.NewReader(before))
	if err != nil {
		return err
	}
	b, err := Parse(strings.NewReader(after))
	if err != nil {
		return fmt.Errorf("the edit would leave a file that cannot be read: %w", err)
	}
	touched := map[int]bool{}
	for _, e := range edits {
		touched[e.Item] = true
	}
	for i := range a.Tiers {
		if !touched[a.Tiers[i].Item] {
			if !sameIntervals(a.Tiers[i], b.Tiers[i]) {
				return fmt.Errorf("internal: tier %d changed and was not edited", a.Tiers[i].Item)
			}
			continue
		}
		if err := checkIntervals(b.Tiers[i], a.Tiers[i], edits, deleted[a.Tiers[i].Item], inserts.ivs[a.Tiers[i].Item]); err != nil {
			return err
		}
	}
	for i := range a.PointTiers {
		if !touched[a.PointTiers[i].Item] {
			continue
		}
		if want := len(a.PointTiers[i].Points) - len(deleted[a.PointTiers[i].Item]) + len(inserts.pts[a.PointTiers[i].Item]); len(b.PointTiers[i].Points) != want {
			return fmt.Errorf("internal: tier %d has %d points after the edit, expected %d", a.PointTiers[i].Item, len(b.PointTiers[i].Points), want)
		}
		// Only a moved point is checked for order (and for being inside the file). A tier that was out of order in the
		// file (the corpus has some) is not refused for what it already was, and a deletion cannot make an order worse:
		// the two points it brings together were each in order with the one between them, unless the file was not.
		at := newPlaces(len(a.PointTiers[i].Points), deleted[a.PointTiers[i].Item])
		touchedPts := map[int]bool{}
		for _, e := range edits {
			if e.Item == a.PointTiers[i].Item && !e.Insert && e.T != nil {
				touchedPts[at[e.Index-1]] = true
			}
		}
		// an inserted point is where it was put, and is checked like a moved one
		for _, np := range inserts.pts[a.PointTiers[i].Item] {
			found := false
			for k, p := range b.PointTiers[i].Points {
				if p.T == np.t && p.Text == np.mark {
					touchedPts[k], found = true, true
					break
				}
			}
			if !found {
				return fmt.Errorf("internal: the point inserted at %v in tier %d is not in the result", np.t, a.PointTiers[i].Item)
			}
		}
		if err := checkPoints(b.PointTiers[i], b.XMin, b.XMax, touchedPts); err != nil {
			return err
		}
	}
	return nil
}

func sameIntervals(a, b Tier) bool {
	if len(a.Intervals) != len(b.Intervals) {
		return false
	}
	for i := range a.Intervals {
		if a.Intervals[i] != b.Intervals[i] {
			return false
		}
	}
	return true
}

// newPlaces says where each of the file's n items is once the deleted ones are gone (0-based), -1 for a deleted one.
func newPlaces(n int, gone map[int]bool) []int {
	at := make([]int, n)
	kept := 0
	for k := range at {
		if gone[k+1] {
			at[k] = -1
			continue
		}
		at[k] = kept
		kept++
	}
	return at
}

func checkIntervals(t, orig Tier, edits []Edit, gone map[int]bool, adds []newInterval) error {
	where := func(i int) string { return fmt.Sprintf("tier %d (%q), interval %d", t.Item, t.Name, i+1) }
	if want := len(orig.Intervals) - len(gone) + len(adds); len(t.Intervals) != want {
		return fmt.Errorf("internal: tier %d has %d intervals after the edit, expected %d", t.Item, len(t.Intervals), want)
	}
	// Where each of the file's intervals is in the edited tier (0-based) and each inserted one, and where the gaps
	// left by deleted ones are: the number of intervals that come before the gap.
	at, addAt, gapAt := finalPlaces(len(orig.Intervals), gone, adds)
	// which ends of which intervals were edited: a boundary is edited if either side of it was
	startEdited, endEdited := map[int]bool{}, map[int]bool{}
	for _, e := range edits {
		if e.Item != t.Item || e.Insert || e.Delete {
			continue
		}
		if e.T0 != nil {
			startEdited[at[e.Index-1]] = true
		}
		if e.T1 != nil {
			endEdited[at[e.Index-1]] = true
		}
	}
	// An interval put in is edited at both ends, so each must be the same on both sides.
	for _, p := range addAt {
		startEdited[p], endEdited[p] = true, true
	}
	// A deletion closes the gap: the boundary where the intervals either side now meet is edited, so it must be
	// the same on both sides.
	for _, g := range gapAt {
		if g-1 >= 0 {
			endEdited[g-1] = true
		}
		if g < len(t.Intervals) {
			startEdited[g] = true
		}
	}
	n := len(t.Intervals)
	for i, iv := range t.Intervals {
		if (startEdited[i] || endEdited[i]) && !(iv.T1 > iv.T0) {
			return fmt.Errorf("%s would end (%v) at or before it starts (%v)", where(i), iv.T1, iv.T0)
		}
		// The boundary between i and i+1 is written on both sides; an edited one must be the same number
		// on both, exactly: a one-sided move that lands near the other side is still one-sided.
		if i+1 < n && (endEdited[i] || startEdited[i+1]) && iv.T1 != t.Intervals[i+1].T0 {
			return fmt.Errorf("the boundary between %s and the next is %v on one side and %v on the other; move both to the same time",
				where(i), iv.T1, t.Intervals[i+1].T0)
		}
	}
	// What was put in is where and what it was meant to be: a block spliced in the wrong place, or with its text
	// quoted wrongly, can still leave a tier whose boundaries meet.
	for i, a := range adds {
		got := t.Intervals[addAt[i]]
		if got.T0 != a.t0 || got.T1 != a.t1 || got.Text != a.text {
			return fmt.Errorf("internal: the interval put in at %v to %v (%q) is %+v in the result", a.t0, a.t1, a.text, got)
		}
	}
	// The ends of the tier are the file's: not moved here.
	if t.Intervals[0].T0 != orig.Intervals[0].T0 {
		return fmt.Errorf("%s starts the tier; its start is the file's and is not moved", where(0))
	}
	if t.Intervals[n-1].T1 != orig.Intervals[len(orig.Intervals)-1].T1 {
		return fmt.Errorf("%s ends the tier; its end is the file's and is not moved", where(n-1))
	}
	return nil
}

// finalPlaces says where things are once the edits are made, counting from 0: each of the file's n intervals (-1 for
// a deleted one), each inserted one (in the order given, which is the order they are written), and for each deleted
// interval the number of intervals before the gap it leaves.
func finalPlaces(n int, gone map[int]bool, adds []newInterval) (at, addAt []int, gapAt map[int]int) {
	at = make([]int, n)
	addAt = make([]int, len(adds))
	gapAt = map[int]int{}
	pos := 0
	put := func(anchor int) {
		for i, a := range adds {
			if a.anchor == anchor {
				addAt[i] = pos
				pos++
			}
		}
	}
	put(0)
	for k := 1; k <= n; k++ {
		if gone[k] {
			at[k-1] = -1
			gapAt[k] = pos
		} else {
			at[k-1] = pos
			pos++
		}
		put(k)
	}
	return at, addAt, gapAt
}

func checkPoints(t PointTier, xmin, xmax float64, touched map[int]bool) error {
	for i, p := range t.Points {
		if touched[i] && (p.T < xmin || p.T > xmax) {
			return fmt.Errorf("tier %d (%q), point %d at %v is outside the file (%v to %v)", t.Item, t.Name, i+1, p.T, xmin, xmax)
		}
		if i > 0 && (touched[i] || touched[i-1]) && !(p.T > t.Points[i-1].T) {
			return fmt.Errorf("tier %d (%q), point %d at %v is not after the one before it (%v)", t.Item, t.Name, i+1, p.T, t.Points[i-1].T)
		}
	}
	return nil
}

// --- encodings ---------------------------------------------------------------------------------

type encoding int

const (
	utf8enc encoding = iota
	utf8bom
	utf16le
	utf16be
)

func splitBOM(raw []byte) (encoding, []byte) {
	switch {
	case len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF:
		return utf16be, raw[2:]
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE:
		return utf16le, raw[2:]
	case len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF:
		return utf8bom, raw[3:]
	}
	return utf8enc, raw
}

func (e encoding) bom() []byte {
	switch e {
	case utf16be:
		return []byte{0xFE, 0xFF}
	case utf16le:
		return []byte{0xFF, 0xFE}
	case utf8bom:
		return []byte{0xEF, 0xBB, 0xBF}
	}
	return nil
}

func (e encoding) decode(b []byte) (string, error) {
	switch e {
	case utf16le, utf16be:
		if len(b)%2 != 0 {
			return "", errors.New("UTF-16 file with an odd number of bytes: truncated")
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			if e == utf16be {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			} else {
				u[i] = uint16(b[2*i+1])<<8 | uint16(b[2*i])
			}
		}
		return string(utf16.Decode(u)), nil
	}
	if !utf8.Valid(b) {
		return "", errors.New("the file is not valid UTF-8 (Latin-1?); save it as UTF-8 or UTF-16 from Praat first")
	}
	return string(b), nil
}

func (e encoding) encode(s string) []byte {
	switch e {
	case utf16le, utf16be:
		u := utf16.Encode([]rune(s))
		out := make([]byte, 2*len(u))
		for i, v := range u {
			if e == utf16be {
				out[2*i], out[2*i+1] = byte(v>>8), byte(v)
			} else {
				out[2*i], out[2*i+1] = byte(v), byte(v>>8)
			}
		}
		return out
	}
	return []byte(s)
}
