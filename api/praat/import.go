// Package praat turns a Praat TextGrid into an annotation document and back (W84, design 14 §4 and §5). A TextGrid is
// the legacy format: it is read once, when a recording is first opened, and written only when someone exports.
//
// Importing does not mint ids (the store does, when it saves, so what is persisted is what is minted) and does not
// guess: whatever it had to change to make a TextGrid a valid document is *said*, in the Report, never done quietly.
package praat

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/tiers"
)

// Report says what an import did beyond copying.
type Report struct {
	// Notes are things a person may want to know, one sentence each: a tier that had no name, an interval that was
	// made to meet its neighbour, an item beyond the end of the audio.
	Notes []string
	// MaxSnap is the largest distance, in samples, a time was moved to land on the sample grid. At most 0.5.
	MaxSnap float64
}

// maxNotesKept is how many of a Report's notes the document keeps in its `notes`.
const maxNotesKept = 10

func (r *Report) note(format string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(format, a...)) }

// NotesPrefix begins the notes Import writes. Who imports another format through it takes this off and says their own.
const NotesPrefix = "Imported from a TextGrid. "

// Import makes the document of a parsed TextGrid, for the recording `rec` (name, the audio's sample rate and its
// length in samples) under the variant label `label`. Times are rounded to the nearest sample.
//
// What it refuses: a tier that does not start at 0, an interval tier with no interval, an interval that is shorter than
// half a sample (it would have no length on the grid). What it changes and says: a tier with no name is named
// "tier N"; an interval that does not start where the one before ended is made to (the source had a gap or overlap
// larger than half a sample); intervals after the end of the audio are dropped and points beyond either end are held at it;
// points out of order are put in order.
func Import(tg *tiers.File, rec document.Recording, label string) (*document.Document, *Report, error) {
	if rec.SampleRate <= 0 {
		return nil, nil, errors.New("the recording has no sample rate")
	}
	if rec.TotalSamples <= 0 {
		return nil, nil, errors.New("the recording has no samples: there is nothing to annotate")
	}
	rep := &Report{}
	d := &document.Document{
		Schema:    document.SchemaID,
		Recording: rec,
		Variant:   &document.Variant{Label: label},
	}
	if tg.XMin != 0 {
		return nil, nil, fmt.Errorf("the TextGrid starts at %g s, not 0", tg.XMin)
	}
	rate := float64(rec.SampleRate)
	snap := func(t float64) int64 {
		x := t * rate
		s := math.Round(x)
		if d := math.Abs(x - s); d > rep.MaxSnap {
			rep.MaxSnap = d
		}
		return int64(s)
	}

	// the file's own order of tiers, interval and point tiers together
	type slot struct {
		item int
		tier document.Tier
	}
	var slots []slot
	for _, t := range tg.Tiers {
		dt, err := importIntervals(t, rec, snap, rep)
		if err != nil {
			return nil, nil, err
		}
		slots = append(slots, slot{t.Item, dt})
	}
	for _, t := range tg.PointTiers {
		slots = append(slots, slot{t.Item, importPoints(t, rec, snap, rep)})
	}
	sort.SliceStable(slots, func(i, j int) bool { return slots[i].item < slots[j].item })
	for _, s := range slots {
		if strings.TrimSpace(s.tier.Name) == "" {
			s.tier.Name = fmt.Sprintf("tier %d", s.item)
			rep.note("tier %d has no name in the TextGrid; it is called %q", s.item, s.tier.Name)
		}
		d.Tiers = append(d.Tiers, s.tier)
	}
	if d.Tiers == nil {
		d.Tiers = []document.Tier{}
	}
	if len(rep.Notes) > 0 {
		// the document carries the first few: a badly aligned tier can have thousands, and the Report has them all
		shown := rep.Notes[:min(len(rep.Notes), maxNotesKept)]
		d.Notes = NotesPrefix + strings.Join(shown, " ")
		if more := len(rep.Notes) - len(shown); more > 0 {
			d.Notes += fmt.Sprintf(" (and %d more)", more)
		}
	}
	return d, rep, nil
}

func importIntervals(t tiers.Tier, rec document.Recording, snap func(float64) int64, rep *Report) (document.Tier, error) {
	out := document.Tier{Name: t.Name, Kind: document.Interval, Intervals: []document.IntervalItem{}}
	if len(t.Intervals) == 0 {
		return out, fmt.Errorf("tier %d (%q) has no interval", t.Item, t.Name)
	}
	if first := snap(t.Intervals[0].T0); first != 0 {
		return out, fmt.Errorf("tier %d (%q) starts at %g s, not 0", t.Item, t.Name, t.Intervals[0].T0)
	}
	rate := float64(rec.SampleRate)
	prev := int64(0)
	prevT1 := t.Intervals[0].T0
	for i, iv := range t.Intervals {
		start := prev
		end := snap(iv.T1)
		if gap := (iv.T0 - prevT1) * rate; math.Abs(gap) > 0.5 && i > 0 {
			rep.note("tier %d (%q), interval %d: the TextGrid has %s of %.1f samples before it; it starts where the one before ended", t.Item, t.Name, i+1, gapWord(gap), math.Abs(gap))
		}
		prevT1 = iv.T1
		if start >= rec.TotalSamples {
			rep.note("tier %d (%q): %d interval(s) from sample %d on are after the end of the audio (%d samples) and are left out", t.Item, t.Name, len(t.Intervals)-i, start, rec.TotalSamples)
			break
		}
		if end > rec.TotalSamples {
			rep.note("tier %d (%q), interval %d ends at sample %d, after the audio (%d samples); it is held at the end", t.Item, t.Name, i+1, end, rec.TotalSamples)
			end = rec.TotalSamples
		}
		if end <= start {
			if (iv.T1-iv.T0)*rate >= 1 {
				return out, fmt.Errorf("tier %d (%q), interval %d (%q) ends at %g s, not after where the one before it ended (sample %d): the intervals are out of order", t.Item, t.Name, i+1, iv.Text, iv.T1, start)
			}
			return out, fmt.Errorf("tier %d (%q), interval %d (%q) is %.3g s long: shorter than a sample at %d Hz", t.Item, t.Name, i+1, iv.Text, iv.T1-iv.T0, rec.SampleRate)
		}
		out.Intervals = append(out.Intervals, document.IntervalItem{Start: start, End: end, Label: iv.Text})
		prev = end
	}
	if last := out.Intervals[len(out.Intervals)-1].End; last < rec.TotalSamples {
		rep.note("tier %d (%q) ends at sample %d, %d samples before the end of the audio; it is kept as it is", t.Item, t.Name, last, rec.TotalSamples-last)
	}
	return out, nil
}

func gapWord(gap float64) string {
	if gap > 0 {
		return "a gap"
	}
	return "an overlap"
}

func importPoints(t tiers.PointTier, rec document.Recording, snap func(float64) int64, rep *Report) document.Tier {
	out := document.Tier{Name: t.Name, Kind: document.Point, Points: []document.PointItem{}}
	held, before := 0, 0
	for _, p := range t.Points {
		s := snap(p.T)
		if s > rec.TotalSamples {
			s, held = rec.TotalSamples, held+1
		}
		if s < 0 {
			s, before = 0, before+1
		}
		out.Points = append(out.Points, document.PointItem{Sample: s, Label: p.Text})
	}
	if held > 0 {
		rep.note("tier %d (%q): %d point(s) are after the end of the audio and are held at its end", t.Item, t.Name, held)
	}
	if before > 0 {
		rep.note("tier %d (%q): %d point(s) are before the start of the audio (a negative time) and are held at sample 0", t.Item, t.Name, before)
	}
	if !sort.SliceIsSorted(out.Points, func(i, j int) bool { return out.Points[i].Sample < out.Points[j].Sample }) {
		sort.SliceStable(out.Points, func(i, j int) bool { return out.Points[i].Sample < out.Points[j].Sample })
		rep.note("tier %d (%q): its points were not in time order in the TextGrid; they are now", t.Item, t.Name)
	}
	return out
}

var notLabel = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// IsSidecar says whether a TextGrid belongs to a recording: it has the recording's name, alone or followed by a
// separator (`_`, `.`, `-` or a space) and then a tag. `MGDB_003_v10_LEXI.TextGrid` is not a sidecar of
// `MGDB_003_v1.wav`, which a bare prefix test would say.
func IsSidecar(audioPath, textGridPath string) bool {
	_, ok := tagOf(audioPath, textGridPath)
	return ok
}

func tagOf(audioPath, textGridPath string) (string, bool) {
	base := strings.TrimSuffix(filepath.Base(audioPath), filepath.Ext(audioPath))
	name := strings.TrimSuffix(filepath.Base(textGridPath), filepath.Ext(textGridPath))
	rest, ok := strings.CutPrefix(name, base)
	if !ok {
		return "", false
	}
	if rest == "" {
		return "", true
	}
	if !strings.ContainsRune("_.- ", rune(rest[0])) {
		return "", false
	}
	return strings.TrimLeft(rest, "_.- "), true
}

// VariantLabel is the variant an imported TextGrid is given: the tag its file name carries after the recording's name
// (`MGDB_003_v1_LEXI_LMm.TextGrid` for `MGDB_003_v1.wav` is `LEXI_LMm`), which is how the corpus tells its files apart.
// A TextGrid with the recording's own name has no tag and is `textgrid`, and so is one that is not the recording's
// sidecar (IsSidecar). A character a label may not have is a `_`.
func VariantLabel(audioPath, textGridPath string) string {
	tag, _ := tagOf(audioPath, textGridPath)
	if tag == "" {
		tag = "textgrid"
	}
	tag = notLabel.ReplaceAllString(tag, "_")
	if len(tag) > 64 {
		tag = tag[:64]
	}
	return tag
}
