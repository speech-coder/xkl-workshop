package praat

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/document"
)

// Export writes the document as a TextGrid in Praat's long text format, UTF-8. Hierarchy, ids and metadata are not in a
// TextGrid and are not written (design 14 §5: an export is a snapshot, never read back by itself).
//
// Times are the samples divided by the rate, written with as many digits as it takes to read back as the same
// number, so importing the export lands on the same samples. The file's length (`xmax`) is the end of the
// document's longest interval tier, or of its last point, so a TextGrid imported with a tier that stopped short of
// the audio comes out the length it came in; an interval tier that ends before that gets one empty interval to
// reach it (Praat requires every interval tier to cover the whole length).
func Export(d *document.Document) ([]byte, error) {
	if d.Recording.SampleRate <= 0 {
		return nil, errors.New("the document has no sample rate")
	}
	rate := float64(d.Recording.SampleRate)
	sec := func(s int64) string { return strconv.FormatFloat(float64(s)/rate, 'f', -1, 64) }

	var end int64
	for _, t := range d.Tiers {
		switch t.Kind {
		case document.Interval:
			if n := len(t.Intervals); n > 0 {
				end = max(end, t.Intervals[n-1].End)
			}
		case document.Point:
			if n := len(t.Points); n > 0 {
				end = max(end, t.Points[n-1].Sample)
			}
		default:
			return nil, fmt.Errorf("tier %q: kind %q", t.Name, t.Kind)
		}
	}

	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w(`File type = "ooTextFile"`)
	w(`Object class = "TextGrid"`)
	w(``)
	w(`xmin = 0`)
	w(`xmax = %s`, sec(end))
	w(`tiers? <exists>`)
	w(`size = %d`, len(d.Tiers))
	w(`item []:`)
	for i, t := range d.Tiers {
		w(`    item [%d]:`, i+1)
		if t.Kind == document.Interval {
			ivs := t.Intervals
			// an interval tier covers the whole length: one that stops short, or has nothing, gets an empty interval for the rest
			from := int64(0)
			if n := len(ivs); n > 0 {
				from = ivs[n-1].End
			}
			if from < end {
				ivs = append(append([]document.IntervalItem(nil), ivs...), document.IntervalItem{Start: from, End: end})
			}
			w(`        class = "IntervalTier"`)
			w(`        name = %s`, quote(t.Name))
			w(`        xmin = 0`)
			w(`        xmax = %s`, sec(end))
			w(`        intervals: size = %d`, len(ivs))
			for j, iv := range ivs {
				w(`        intervals [%d]:`, j+1)
				w(`            xmin = %s`, sec(iv.Start))
				w(`            xmax = %s`, sec(iv.End))
				w(`            text = %s`, quote(iv.Label))
			}
			continue
		}
		w(`        class = "TextTier"`)
		w(`        name = %s`, quote(t.Name))
		w(`        xmin = 0`)
		w(`        xmax = %s`, sec(end))
		w(`        points: size = %d`, len(t.Points))
		for j, p := range t.Points {
			w(`        points [%d]:`, j+1)
			w(`            number = %s`, sec(p.Sample))
			w(`            mark = %s`, quote(p.Label))
		}
	}
	return []byte(b.String()), nil
}

// quote is a TextGrid string: in double quotes, a double quote inside doubled.
func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// ExportName is the file name an annotation's TextGrid export is given: when its schema declares an export tag
// (LaMIT's, `LEXI_LMm_VGm_C_N_G`) the corpus's own naming, `<recording>_<tag>.TextGrid`; otherwise
// `<recording>.<variant>.TextGrid`. `recording` is the recording's name as the document has it (`recording.name`: no extension).
func ExportName(recording, variant, exportTag string) string {
	if exportTag != "" {
		return recording + "_" + exportTag + ".TextGrid"
	}
	return recording + "." + variant + ".TextGrid"
}
