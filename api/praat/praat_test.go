package praat

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/tiers"
)

const rate = 16000

var rec = document.Recording{Name: "clip", SampleRate: rate, TotalSamples: 16000} // 1 s

func iv(t0, t1 float64, s string) tiers.Interval { return tiers.Interval{T0: t0, T1: t1, Text: s} }

func grid(ts []tiers.Tier, ps []tiers.PointTier) *tiers.File {
	x := 0.0
	for _, t := range ts {
		if n := len(t.Intervals); n > 0 {
			x = max(x, t.Intervals[n-1].T1)
		}
	}
	return &tiers.File{XMax: x, Tiers: ts, PointTiers: ps}
}

func words() tiers.Tier {
	return tiers.Tier{Item: 1, Name: "words", Intervals: []tiers.Interval{iv(0, 0.25, "il"), iv(0.25, 0.5, ""), iv(0.5, 1, "gatto")}}
}

func imp(t *testing.T, f *tiers.File) (*document.Document, *Report) {
	t.Helper()
	d, rep, err := Import(f, rec, "LEXI")
	if err != nil {
		t.Fatal(err)
	}
	return d, rep
}

func TestTimesAreRoundedToTheNearestSample(t *testing.T) {
	// 0.30001 s is 4800.16 samples (down), 0.30003 s is 4800.48 (down), 0.300032 s is 4800.512 (up)
	for sec, want := range map[float64]int64{0.30001: 4800, 0.30003: 4800, 0.300032: 4801, 0.3: 4800} {
		d, rep := imp(t, grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, sec, "a"), iv(sec, 1, "b")}}}, nil))
		if got := d.Tiers[0].Intervals[0].End; got != want {
			t.Errorf("%v s became sample %d, want %d", sec, got, want)
		}
		if rep.MaxSnap > 0.5 {
			t.Errorf("%v s: a snap of %v samples", sec, rep.MaxSnap)
		}
	}
}

func TestTheTiersKeepTheFilesOrderWhateverTheirKind(t *testing.T) {
	f := grid([]tiers.Tier{{Item: 1, Name: "words", Intervals: []tiers.Interval{iv(0, 1, "x")}}, {Item: 3, Name: "phones", Intervals: []tiers.Interval{iv(0, 1, "y")}}},
		[]tiers.PointTier{{Item: 2, Name: "LM", Points: []tiers.Point{{T: 0.5, Text: "V"}}}})
	d, _ := imp(t, f)
	var got []string
	for _, tr := range d.Tiers {
		got = append(got, tr.Kind+":"+tr.Name)
	}
	if strings.Join(got, ",") != "interval:words,point:LM,interval:phones" {
		t.Fatalf("order %v", got)
	}
}

func TestTheSameBoundaryWrittenTwiceIsOneBoundaryAndNotNoted(t *testing.T) {
	// LaMIT writes the end of one interval and the start of the next 1e-16 s apart
	d, rep := imp(t, grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, 0.2086806153389983, "a"), iv(0.2086806153389984, 1, "b")}}}, nil))
	if len(rep.Notes) != 0 {
		t.Fatalf("notes: %v", rep.Notes)
	}
	if d.Tiers[0].Intervals[1].Start != d.Tiers[0].Intervals[0].End {
		t.Fatal("the intervals do not meet")
	}
}

func TestARealGapIsClosedAndSaid(t *testing.T) {
	// 5 samples missing between the intervals (0.5 to 0.50031 s)
	d, rep := imp(t, grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, 0.5, "a"), iv(0.50031, 1, "b")}}}, nil))
	if d.Tiers[0].Intervals[1].Start != 8000 {
		t.Fatalf("the second interval starts at %d", d.Tiers[0].Intervals[1].Start)
	}
	if len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], "a gap of 5.0 samples") {
		t.Fatalf("notes: %v", rep.Notes)
	}
	if !strings.Contains(d.Notes, "a gap") {
		t.Fatal("the document does not carry the note")
	}
}

func TestWhatGoesPastTheEndOfTheAudio(t *testing.T) {
	// 1.5 s of annotation on 1 s of audio: the interval that crosses the end is held at it, the one after is left out
	tt := tiers.Tier{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, 0.5, "a"), iv(0.5, 1.2, "b"), iv(1.2, 1.5, "c")}}
	pt := tiers.PointTier{Item: 2, Name: "LM", Points: []tiers.Point{{T: -0.001, Text: "G"}, {T: 0.5, Text: "V"}, {T: 1.3, Text: "Nc"}}}
	d, rep := imp(t, &tiers.File{XMax: 1.5, Tiers: []tiers.Tier{tt}, PointTiers: []tiers.PointTier{pt}})
	ivs := d.Tiers[0].Intervals
	if len(ivs) != 2 || ivs[1].End != 16000 || ivs[1].Label != "b" {
		t.Fatalf("intervals: %+v", ivs)
	}
	ps := d.Tiers[1].Points
	if len(ps) != 3 || ps[0].Sample != 0 || ps[2].Sample != 16000 {
		t.Fatalf("points: %+v", ps)
	}
	d.Mint(nil)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	if len(rep.Notes) != 4 {
		t.Fatalf("notes: %v", rep.Notes)
	}
}

func TestPointsOutOfOrderAreOrderedAndSaid(t *testing.T) {
	pt := tiers.PointTier{Item: 1, Name: "LM", Points: []tiers.Point{{T: 0.5, Text: "b"}, {T: 0.2, Text: "a"}, {T: 0.5, Text: "c"}}}
	d, rep := imp(t, &tiers.File{XMax: 1, PointTiers: []tiers.PointTier{pt}})
	var got string
	for _, p := range d.Tiers[0].Points {
		got += p.Label
	}
	if got != "abc" { // stable: b stays before c at the same instant
		t.Fatalf("order %q", got)
	}
	if len(rep.Notes) != 1 {
		t.Fatalf("notes: %v", rep.Notes)
	}
}

func TestATierWithNoNameIsNamedAndSaid(t *testing.T) {
	d, rep := imp(t, &tiers.File{XMax: 1, PointTiers: []tiers.PointTier{{Item: 4, Name: "", Points: nil}}})
	if d.Tiers[0].Name != "tier 4" || len(rep.Notes) != 1 {
		t.Fatalf("%q, %v", d.Tiers[0].Name, rep.Notes)
	}
}

func TestWhatItRefuses(t *testing.T) {
	for name, f := range map[string]*tiers.File{
		"a TextGrid that starts after 0":    {XMin: 0.1, XMax: 1, Tiers: []tiers.Tier{words()}},
		"an interval tier with no interval": grid([]tiers.Tier{{Item: 1, Name: "w"}}, nil),
		"a tier that starts after 0":        grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0.1, 1, "a")}}}, nil),
		"an interval shorter than a sample": grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, 0.5, "a"), iv(0.5, 0.5+1e-6, "b"), iv(0.5+1e-6, 1, "c")}}}, nil),
	} {
		if _, _, err := Import(f, rec, "x"); err == nil {
			t.Errorf("%s was imported", name)
		}
	}
	if _, _, err := Import(grid([]tiers.Tier{words()}, nil), document.Recording{Name: "x"}, "x"); err == nil {
		t.Error("a recording with no sample rate")
	}
}

func TestVariantLabel(t *testing.T) {
	for _, c := range []struct{ wav, tg, want string }{
		{"003/MGDB_003_v1.wav", "003/MGDB_003_v1_LEXI_LMm_VGm_C_N_G.TextGrid", "LEXI_LMm_VGm_C_N_G"},
		{"003/MGDB_003_v1.wav", "003/MGDB_003_v1_LEXI.TextGrid", "LEXI"},
		{"timit/LDC93S1.wav", "timit/LDC93S1.TextGrid", "textgrid"},
		{"a/clip.wav", "a/clip_edited.TextGrid", "edited"},
		{"a/clip.wav", "a/clip.take 2.TextGrid", "take_2"},
		{"a/clip.wav", "a/other.TextGrid", "textgrid"},
	} {
		if got := VariantLabel(c.wav, c.tg); got != c.want {
			t.Errorf("%s with %s: %q, want %q", c.wav, c.tg, got, c.want)
		}
	}
}

func TestExportIsPraatsLongFormat(t *testing.T) {
	d := &document.Document{Schema: document.SchemaID, Recording: rec, Tiers: []document.Tier{
		{Name: `the "words"`, Kind: document.Interval, Intervals: []document.IntervalItem{{Start: 0, End: 8000, Label: `say "a"`}, {Start: 8000, End: 16000, Label: ""}}},
		{Name: "LM", Kind: document.Point, Points: []document.PointItem{{Sample: 4000, Label: "V"}}},
	}}
	got, err := Export(d)
	if err != nil {
		t.Fatal(err)
	}
	want := `File type = "ooTextFile"
Object class = "TextGrid"

xmin = 0
xmax = 1
tiers? <exists>
size = 2
item []:
    item [1]:
        class = "IntervalTier"
        name = "the ""words"""
        xmin = 0
        xmax = 1
        intervals: size = 2
        intervals [1]:
            xmin = 0
            xmax = 0.5
            text = "say ""a"""
        intervals [2]:
            xmin = 0.5
            xmax = 1
            text = ""
    item [2]:
        class = "TextTier"
        name = "LM"
        xmin = 0
        xmax = 1
        points: size = 1
        points [1]:
            number = 0.25
            mark = "V"
`
	if string(got) != want {
		t.Fatalf("export:\n%s\nwant:\n%s", got, want)
	}
	// and the existing reader reads it, quotes and all
	f, err := tiers.Parse(strings.NewReader(string(got)))
	if err != nil || f.Tiers[0].Name != `the "words"` || f.Tiers[0].Intervals[0].Text != `say "a"` || f.PointTiers[0].Points[0].T != 0.25 {
		t.Fatalf("read back: %+v, %v", f, err)
	}
}

func TestExportLengthIsTheLongestTierAndShortOnesAreExtended(t *testing.T) {
	d := &document.Document{Schema: document.SchemaID, Recording: rec, Tiers: []document.Tier{
		{Name: "a", Kind: document.Interval, Intervals: []document.IntervalItem{{Start: 0, End: 16000, Label: "x"}}},
		{Name: "b", Kind: document.Interval, Intervals: []document.IntervalItem{{Start: 0, End: 12000, Label: "y"}}},
	}}
	got, _ := Export(d)
	f, err := tiers.Parse(strings.NewReader(string(got)))
	if err != nil || f.XMax != 1 {
		t.Fatalf("xmax %v, %v", f.XMax, err)
	}
	b := f.Tiers[1].Intervals
	if len(b) != 2 || b[1].T0 != 0.75 || b[1].T1 != 1 || b[1].Text != "" {
		t.Fatalf("the short tier: %+v", b)
	}
	if _, err := Export(&document.Document{Tiers: []document.Tier{{Name: "x", Kind: "span"}}, Recording: rec}); err == nil {
		t.Error("an unknown kind was exported")
	}
	if _, err := Export(&document.Document{}); err == nil {
		t.Error("a document with no rate was exported")
	}
}

func TestImportExportImportIsStable(t *testing.T) {
	f := grid([]tiers.Tier{words(), {Item: 3, Name: "ph", Intervals: []tiers.Interval{iv(0, 0.3333333333333333, "a b"), iv(0.3333333333333333, 1, `"q"`)}}},
		[]tiers.PointTier{{Item: 2, Name: "LM", Points: []tiers.Point{{T: 0.123456789, Text: "G"}, {T: 0.5, Text: ""}}}})
	a, _ := imp(t, f)
	out, err := Export(a)
	if err != nil {
		t.Fatal(err)
	}
	again, err := tiers.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := imp(t, again)
	sameContent(t, "stable", a, b)
	equalToSource(t, "source", f, a)
}

func TestStoreImportRemembersWhereItCameFromAndNeverReplaces(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/clip.wav", []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := document.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := imp(t, grid([]tiers.Tier{words()}, nil))
	key, _ := document.Key("clip.wav", "LEXI")
	me := object.Identity{UserID: "local"}
	if _, err := s.Import(context.Background(), key, d, me, object.Client{}, ""); err == nil {
		t.Fatal("an import with no source")
	}
	if _, err := s.Import(context.Background(), key, d, me, object.Client{}, "clip_LEXI.TextGrid"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Get(context.Background(), key)
	if err != nil || r.Prov.Source != "clip_LEXI.TextGrid" || r.Rev != 1 {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := s.Import(context.Background(), key, d, me, object.Client{}, "clip_LEXI.TextGrid"); !errors.Is(err, object.ErrConflict) {
		t.Fatalf("a second import over the first: %v", err)
	}
}

func TestARecordingWithNoSamplesIsRefusedAndDoesNotPanic(t *testing.T) {
	_, _, err := Import(grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, 1, "x")}}}, nil), document.Recording{Name: "x", SampleRate: rate}, "v")
	if err == nil || !strings.Contains(err.Error(), "no samples") {
		t.Fatalf("got %v", err)
	}
}

func TestIsSidecarNeedsTheNameToEndOrBeFollowedBySeparator(t *testing.T) {
	for tg, want := range map[string]bool{
		"003/MGDB_003_v1.TextGrid":       true,
		"003/MGDB_003_v1_LEXI.TextGrid":  true,
		"003/MGDB_003_v1.take2.TextGrid": true,
		"003/MGDB_003_v10_LEXI.TextGrid": false, // another recording
		"003/MGDB_003_v1b.TextGrid":      false,
		"003/other.TextGrid":             false,
	} {
		if got := IsSidecar("003/MGDB_003_v1.wav", tg); got != want {
			t.Errorf("%s: %v, want %v", tg, got, want)
		}
	}
	if got := VariantLabel("003/MGDB_003_v1.wav", "003/MGDB_003_v10_LEXI.TextGrid"); got != "textgrid" {
		t.Errorf("a longer recording's TextGrid got the variant %q", got)
	}
}

func TestTheDocumentKeepsFewNotesAndTheReportAll(t *testing.T) {
	// 40 five-sample gaps
	var ivs []tiers.Interval
	at := 0.0
	for range 40 {
		ivs = append(ivs, iv(at, at+0.01, "a"))
		at += 0.01 + 5.0/rate
		if at > 0.95 {
			break
		}
	}
	d, rep := imp(t, grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: ivs}}, nil))
	if len(rep.Notes) < 30 {
		t.Fatalf("only %d notes", len(rep.Notes))
	}
	if strings.Count(d.Notes, "a gap of") != maxNotesKept || !strings.Contains(d.Notes, "more)") {
		t.Fatalf("the document's notes: %q", d.Notes)
	}
}

func TestOutOfOrderIntervalsAreNotCalledShort(t *testing.T) {
	_, _, err := Import(grid([]tiers.Tier{{Item: 1, Name: "w", Intervals: []tiers.Interval{iv(0, 0.5, "a"), iv(0.3, 0.4, "b"), iv(0.4, 1, "c")}}}, nil), rec, "v")
	if err == nil || !strings.Contains(err.Error(), "out of order") || strings.Contains(err.Error(), "shorter than a sample") {
		t.Fatalf("got %v", err)
	}
}

func TestExportGivesAnEmptyIntervalTierItsWholeLength(t *testing.T) {
	d := &document.Document{Schema: document.SchemaID, Recording: rec, Tiers: []document.Tier{
		{Name: "a", Kind: document.Interval, Intervals: []document.IntervalItem{{Start: 0, End: 16000, Label: "x"}}},
		{Name: "empty", Kind: document.Interval},
	}}
	got, err := Export(d)
	if err != nil {
		t.Fatal(err)
	}
	f, err := tiers.Parse(strings.NewReader(string(got)))
	if err != nil || len(f.Tiers[1].Intervals) != 1 || f.Tiers[1].Intervals[0].T1 != 1 || f.Tiers[1].Intervals[0].Text != "" {
		t.Fatalf("%+v, %v", f, err)
	}
}
