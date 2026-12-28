// Package labels reads the label files of speech corpora that are not Praat TextGrids, TIMIT's and Buckeye's, as the
// tiers a TextGrid would hold, so that both are imported by the one importer (praat.Import). Its rules are those of
// scripts/to-textgrid.py.
//
// TIMIT: <name>.phn and .wrd, with .txt beside them; lines `start end label`, in SAMPLES.
// Buckeye: <name>.words and .phones, with .log beside them; xlabel files, `time colour label` after a line `#`, where
// the time is the END of the segment and the first starts at 0.
package labels

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/speech-coder/xkl-workshop/api/tiers"
)

// Set is the label files of one format beside a recording: one annotation.
type Set struct {
	Format string            // "timit" or "buckeye": also the variant the annotation is given
	Files  map[string]string // by extension, lower case and with its dot
}

// Name is the files, for a message.
func (s Set) Name() string {
	var out []string
	for _, f := range s.Files {
		out = append(out, filepath.Base(f))
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// formats are the extensions of each: `any` of them makes the set, `with` only joins one (.txt and .log alone are
// ordinary files).
var formats = []struct {
	name      string
	any, with []string
}{
	{"timit", []string{".phn", ".wrd"}, []string{".txt"}},
	{"buckeye", []string{".words", ".phones"}, []string{".log"}},
}

// Detect finds the label sets of the recording among the file names of its folder. The name before the extension must
// be the recording's; the extension is taken in any case, as TIMIT's own files are in capitals.
func Detect(audio string, siblings []string) []Set {
	dir := filepath.Dir(audio)
	stem := strings.TrimSuffix(filepath.Base(audio), filepath.Ext(audio))
	byExt := map[string]string{}
	for _, f := range siblings {
		ext := filepath.Ext(f)
		if strings.TrimSuffix(f, ext) == stem {
			byExt[strings.ToLower(ext)] = filepath.Join(dir, f)
		}
	}
	var sets []Set
	for _, f := range formats {
		files := map[string]string{}
		for _, ext := range f.any {
			if p, ok := byExt[ext]; ok {
				files[ext] = p
			}
		}
		if len(files) == 0 {
			continue
		}
		for _, ext := range f.with {
			if p, ok := byExt[ext]; ok {
				files[ext] = p
			}
		}
		sets = append(sets, Set{Format: f.name, Files: files})
	}
	return sets
}

// Read makes the tiers of the set for a recording of that rate and length. The notes say what could not be kept as it
// was written.
func (s Set) Read(sampleRate, frames int64) (*tiers.File, []string, error) {
	if sampleRate <= 0 || frames <= 0 {
		return nil, nil, errors.New("the recording's rate and length are needed")
	}
	g := &grid{rate: float64(sampleRate), frames: frames}
	var err error
	switch s.Format {
	case "timit":
		err = g.timit(s.Files)
	case "buckeye":
		err = g.buckeye(s.Files)
	default:
		err = fmt.Errorf("unknown label format %q", s.Format)
	}
	if err != nil {
		return nil, nil, err
	}
	g.file.XMax = g.seconds(g.frames)
	return &g.file, g.notes, nil
}

// grid gathers the tiers. Times are settled to whole samples here, as the importer does, so that nothing shorter than
// a sample is left for it to refuse.
type grid struct {
	rate   float64
	frames int64
	file   tiers.File
	notes  []string
	items  int
}

func (g *grid) note(format string, a ...any) { g.notes = append(g.notes, fmt.Sprintf(format, a...)) }

func (g *grid) seconds(sample int64) float64 { return float64(sample) / g.rate }

// sample is the sample of a time. Label files round their times, and can end a hair after the audio: up to 10 ms past
// it is held at the end, and more is a file that does not belong to this audio.
func (g *grid) sample(name string, t float64) (int64, error) {
	n := int64(math.Round(t * g.rate))
	if n <= g.frames {
		return n, nil
	}
	if float64(n-g.frames) > g.rate/100 {
		return 0, fmt.Errorf("%s: a label ends at %g s, after the audio (%g s)", name, t, g.seconds(g.frames))
	}
	return g.frames, nil
}

func (g *grid) noteLeftOut(tier string, labels []string) {
	if len(labels) > 0 {
		g.note("%s: %d label(s) of no length are left out: %s.", tier, len(labels), strings.Join(labels[:min(len(labels), 5)], ", "))
	}
}

// tier adds an interval tier covering the whole audio: time that no label covers is an interval with no label.
func (g *grid) tier(name string, ivs []tiers.Interval) error {
	var out []tiers.Interval
	var dropped []string
	at := int64(0)
	add := func(a, b int64, text string) {
		out = append(out, tiers.Interval{T0: g.seconds(a), T1: g.seconds(b), Text: text})
	}
	for _, iv := range ivs {
		a, err := g.sample(name, iv.T0)
		if err != nil {
			return err
		}
		b, err := g.sample(name, iv.T1)
		if err != nil {
			return err
		}
		if a < at {
			return fmt.Errorf("%s: intervals overlap at %g s", name, iv.T0)
		}
		if b <= a {
			dropped = append(dropped, fmt.Sprintf("%q at %g s", iv.Text, iv.T0))
			continue
		}
		if a > at {
			add(at, a, "")
		}
		add(a, b, iv.Text)
		at = b
	}
	if at < g.frames {
		add(at, g.frames, "")
	}
	g.noteLeftOut(name, dropped)
	g.items++
	g.file.Tiers = append(g.file.Tiers, tiers.Tier{Item: g.items, Name: name, Intervals: out})
	return nil
}

func (g *grid) timit(files map[string]string) error {
	for _, f := range []struct{ ext, name string }{{".txt", "text"}, {".wrd", "words"}, {".phn", "phones"}} {
		path, ok := files[f.ext]
		if !ok {
			g.note("There is no %s file, so no %s tier.", f.ext, f.name)
			continue
		}
		lines, err := readLines(path)
		if err != nil {
			return err
		}
		var ivs []tiers.Interval
		for n, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			first, rest := field(line)
			second, label := field(rest)
			a, errA := strconv.ParseUint(first, 10, 62)
			b, errB := strconv.ParseUint(second, 10, 62)
			if errA != nil || errB != nil || b < a {
				return fmt.Errorf("%s:%d: not `start end label`: %q", filepath.Base(path), n+1, line)
			}
			ivs = append(ivs, tiers.Interval{T0: float64(a) / g.rate, T1: float64(b) / g.rate, Text: strings.TrimSpace(label)})
		}
		// Before the overlaps are sorted out: a label of no length inside another would get a tier of its own.
		var none []string
		ivs = slices.DeleteFunc(ivs, func(iv tiers.Interval) bool {
			if iv.T0 < iv.T1 {
				return false
			}
			none = append(none, fmt.Sprintf("%q at %g s", iv.Text, iv.T0))
			return true
		})
		g.noteLeftOut(f.name, none)
		// An interval tier cannot overlap, and TIMIT's words do where speech runs together: each overlapping one
		// goes to a further tier, and no time is changed.
		lanes := layers(ivs)
		if len(lanes) > 1 {
			g.note("%s: intervals overlap, so there are %d tiers.", f.name, len(lanes))
		}
		for i, lane := range lanes {
			name := f.name
			if i > 0 {
				name = fmt.Sprintf("%s %d", f.name, i+1)
			}
			if err := g.tier(name, lane); err != nil {
				return err
			}
		}
	}
	return nil
}

func layers(ivs []tiers.Interval) [][]tiers.Interval {
	slices.SortStableFunc(ivs, func(a, b tiers.Interval) int { return cmp.Or(cmp.Compare(a.T0, b.T0), cmp.Compare(a.T1, b.T1)) })
	var lanes [][]tiers.Interval
next:
	for _, iv := range ivs {
		for i, lane := range lanes {
			if iv.T0 >= lane[len(lane)-1].T1 {
				lanes[i] = append(lane, iv)
				continue next
			}
		}
		lanes = append(lanes, []tiers.Interval{iv})
	}
	return lanes
}

type mark struct {
	t     float64
	label string
}

func readXlabel(path string) ([]mark, error) {
	lines, err := readLines(path)
	if err != nil {
		return nil, err
	}
	start := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "#" })
	if start < 0 {
		return nil, fmt.Errorf("%s: no `#` line ending the header; not an xlabel file", filepath.Base(path))
	}
	var out []mark
	last := 0.0
	for n := start + 1; n < len(lines); n++ {
		if strings.TrimSpace(lines[n]) == "" {
			continue
		}
		at, rest := field(lines[n])
		_, label := field(rest) // the colour
		t, err := strconv.ParseFloat(at, 64)
		label = strings.TrimSpace(label)
		if err != nil || label == "" {
			return nil, fmt.Errorf("%s:%d: not `time colour label`: %q", filepath.Base(path), n+1, lines[n])
		}
		if !(t >= last) {
			return nil, fmt.Errorf("%s:%d: time %s is before the one above", filepath.Base(path), n+1, at)
		}
		out = append(out, mark{t, label})
		last = t
	}
	return out, nil
}

// segments turns marks, each at the END of its segment, into intervals; label gives each its text.
func segments(marks []mark, label func(int) string) []tiers.Interval {
	var out []tiers.Interval
	t := 0.0
	for i, m := range marks {
		out = append(out, tiers.Interval{T0: t, T1: m.t, Text: label(i)})
		t = m.t
	}
	return out
}

func (g *grid) buckeye(files map[string]string) error {
	if path, ok := files[".words"]; ok {
		words, err := readXlabel(path)
		if err != nil {
			return err
		}
		split := make([][]string, len(words))
		for i, w := range words {
			split[i] = strings.Split(w.label, ";")
			if len(split[i]) != 4 {
				return fmt.Errorf("%s: %q at %g s is not `word; canonical; realized; pos`", filepath.Base(path), w.label, w.t)
			}
		}
		for i, name := range []string{"words", "canonical", "realized", "pos"} {
			if err := g.tier(name, segments(words, func(k int) string { return strings.TrimSpace(split[k][i]) })); err != nil {
				return err
			}
		}
	} else {
		g.note("There is no .words file, so no words tiers.")
	}
	if path, ok := files[".phones"]; ok {
		phones, err := readXlabel(path)
		if err != nil {
			return err
		}
		if err := g.tier("phones", segments(phones, func(k int) string { return phones[k].label })); err != nil {
			return err
		}
	} else {
		g.note("There is no .phones file, so no phones tier.")
	}
	if path, ok := files[".log"]; ok {
		events, err := readXlabel(path)
		if err != nil {
			return err
		}
		pts := []tiers.Point{}
		for _, e := range events {
			n, err := g.sample("events", e.t)
			if err != nil {
				return err
			}
			pts = append(pts, tiers.Point{T: g.seconds(n), Text: e.label})
		}
		g.items++
		g.file.PointTiers = append(g.file.PointTiers, tiers.PointTier{Item: g.items, Name: "events", Points: pts})
	}
	return nil
}

func readLines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("%s is not UTF-8 text", filepath.Base(path))
	}
	return strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n"), nil
}

// field splits off the first run of characters that are not white space.
func field(s string) (string, string) {
	s = strings.TrimLeft(s, " \t")
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}
