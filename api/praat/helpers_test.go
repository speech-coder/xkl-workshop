package praat

import (
	"fmt"
	"math"
	"sort"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/tiers"
)

// equalToSource checks a document against the TextGrid it came from: the same tiers in the same order with the same
// names, labels and kinds, every time the nearest sample to the source's (or the end of the audio, where the source
// went past it).
func equalToSource(t *testing.T, name string, src *tiers.File, d *document.Document) {
	t.Helper()
	rate, total := float64(d.Recording.SampleRate), d.Recording.TotalSamples
	near := func(sec float64) int64 { return max(min(int64(math.Round(sec*rate)), total), 0) }
	type srcTier struct {
		item int
		name string
		iv   []tiers.Interval
		pt   []tiers.Point
		kind string
	}
	var all []srcTier
	for _, x := range src.Tiers {
		all = append(all, srcTier{x.Item, x.Name, x.Intervals, nil, document.Interval})
	}
	for _, x := range src.PointTiers {
		all = append(all, srcTier{x.Item, x.Name, nil, x.Points, document.Point})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].item < all[j].item })
	if len(all) != len(d.Tiers) {
		t.Errorf("%s: %d tiers in the TextGrid, %d in the document", name, len(all), len(d.Tiers))
		return
	}
	for i, s := range all {
		got := d.Tiers[i]
		want := s.name
		if want == "" {
			want = fmt.Sprintf("tier %d", s.item)
		}
		if got.Name != want || got.Kind != s.kind {
			t.Errorf("%s: tier %d is %s %q, want %s %q", name, i+1, got.Kind, got.Name, s.kind, want)
			continue
		}
		if s.kind == document.Interval {
			// intervals from the audio's end on are left out; what is kept is equal
			kept := 0
			for _, iv := range s.iv {
				if near(iv.T0) < total || iv.T0 == 0 {
					kept++
				}
			}
			if len(got.Intervals) != kept {
				t.Errorf("%s: tier %q has %d intervals, the TextGrid %d (%d before the end of the audio)", name, got.Name, len(got.Intervals), len(s.iv), kept)
				continue
			}
			for j, g := range got.Intervals {
				if g.Label != s.iv[j].Text {
					t.Errorf("%s: tier %q interval %d: label %q, TextGrid %q", name, got.Name, j+1, g.Label, s.iv[j].Text)
				}
				if g.End != near(s.iv[j].T1) {
					t.Errorf("%s: tier %q interval %d ends at sample %d, the nearest to %v s is %d", name, got.Name, j+1, g.End, s.iv[j].T1, near(s.iv[j].T1))
				}
			}
			continue
		}
		if len(got.Points) != len(s.pt) {
			t.Errorf("%s: tier %q has %d points, the TextGrid %d", name, got.Name, len(got.Points), len(s.pt))
			continue
		}
		// the same marks at the same instants (the order within an instant is the file's, so compare as sorted)
		type pm struct {
			s int64
			l string
		}
		var a, b []pm
		for _, p := range got.Points {
			a = append(a, pm{p.Sample, p.Label})
		}
		for _, p := range s.pt {
			b = append(b, pm{near(p.T), p.Text})
		}
		sort.SliceStable(b, func(i, j int) bool { return b[i].s < b[j].s })
		for k := range a {
			if a[k] != b[k] {
				t.Errorf("%s: tier %q point %d is %v, the TextGrid has %v", name, got.Name, k+1, a[k], b[k])
				break
			}
		}
	}
}

// sameContent says two documents hold the same annotation: ids and the notes about how they were made are not content.
func sameContent(t *testing.T, name string, a, b *document.Document) {
	t.Helper()
	if a.Recording != b.Recording || a.Variant.Label != b.Variant.Label || len(a.Tiers) != len(b.Tiers) {
		t.Errorf("%s: the header or the number of tiers differs", name)
		return
	}
	for i := range a.Tiers {
		x, y := a.Tiers[i], b.Tiers[i]
		if x.Name != y.Name || x.Kind != y.Kind || len(x.Intervals) != len(y.Intervals) || len(x.Points) != len(y.Points) {
			t.Errorf("%s: tier %d differs (%s %q, %d/%d items against %s %q, %d/%d)", name, i+1, x.Kind, x.Name, len(x.Intervals), len(x.Points), y.Kind, y.Name, len(y.Intervals), len(y.Points))
			continue
		}
		for j := range x.Intervals {
			p, q := x.Intervals[j], y.Intervals[j]
			if p.Start != q.Start || p.End != q.End || p.Label != q.Label {
				t.Errorf("%s: tier %q interval %d: %+v against %+v", name, x.Name, j+1, p, q)
				break
			}
		}
		for j := range x.Points {
			p, q := x.Points[j], y.Points[j]
			if p.Sample != q.Sample || p.Label != q.Label {
				t.Errorf("%s: tier %q point %d: %+v against %+v", name, x.Name, j+1, p, q)
				break
			}
		}
	}
}
