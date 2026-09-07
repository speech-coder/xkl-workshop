package tiers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `File type = "ooTextFile"
Object class = "TextGrid"

xmin = 0 
xmax = 4.5 
tiers? <exists> 
size = 2
item []: 
    item [1]:
        class = "IntervalTier" 
        name = "words" 
        xmin = 0 
        xmax = 4.5 
        intervals: size = 3 
        intervals [1]:
            xmin = 0 
            xmax = 0.36 
            text = "" 
        intervals [2]:
            xmin = 0.36 
            xmax = 0.53 
            text = "il" 
        intervals [3]:
            xmin = 0.53 
            xmax = 0.91 
            text = "gatto" 
    item [2]:
        class = "TextTier" 
        name = "LM" 
        xmin = 0 
        xmax = 4.5 
        points: size = 1 
        points [1]:
            number = 1.25 
            mark = "x" 
`

func TestParsesIntervalTiers(t *testing.T) {
	f, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(f.Tiers) != 1 {
		t.Fatalf("tiers = %d, want 1 (the point tier is not one)", len(f.Tiers))
	}
	tier := f.Tiers[0]
	if tier.Name != "words" {
		t.Errorf("name = %q, want words", tier.Name)
	}
	if len(tier.Intervals) != 3 {
		t.Fatalf("intervals = %d, want 3", len(tier.Intervals))
	}
	if got := tier.Intervals[2]; got.T0 != 0.53 || got.T1 != 0.91 || got.Text != "gatto" {
		t.Errorf("third interval = %+v", got)
	}
}

func TestEmptyIntervalsAreKept(t *testing.T) {
	// Praat writes silence as an interval with empty text. Dropping them
	// would close the gaps and make every label start where the previous one
	// ended, which is a different annotation.
	f, _ := Parse(strings.NewReader(sample))
	if f.Tiers[0].Intervals[0].Text != "" {
		t.Error("the leading empty interval was dropped")
	}
	if f.Tiers[0].Intervals[0].T1 != 0.36 {
		t.Error("the leading empty interval lost its extent")
	}
}

func TestPointTiersAreCountedNotReturned(t *testing.T) {
	// They are marks rather than spans; a lane that draws intervals cannot
	// draw them, and silently dropping them would hide annotation levels.
	f, _ := Parse(strings.NewReader(sample))
	if f.PointTiers != 1 {
		t.Errorf("PointTiers = %d, want 1", f.PointTiers)
	}
}

func TestPointsDoNotLeakIntoTheTierBeforeThem(t *testing.T) {
	// The parser walks a flat line stream, so a point tier's xmin/xmax and
	// marks follow an interval tier's. If the state were not cleared they
	// would be appended to the wrong tier.
	f, _ := Parse(strings.NewReader(sample))
	if n := len(f.Tiers[0].Intervals); n != 3 {
		t.Errorf("interval tier picked up %d intervals, want 3", n)
	}
}

func TestFileExtent(t *testing.T) {
	f, _ := Parse(strings.NewReader(sample))
	if f.XMin != 0 || f.XMax != 4.5 {
		t.Errorf("extent = %v..%v, want 0..4.5", f.XMin, f.XMax)
	}
}

func TestQuotedLabels(t *testing.T) {
	in := strings.Replace(sample, `text = "gatto"`, `text = "he said ""hi"""`, 1)
	f, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := f.Tiers[0].Intervals[2].Text; got != `he said "hi"` {
		t.Errorf("text = %q, want %q", got, `he said "hi"`)
	}
}

func TestShortFormatIsRefusedNotMisread(t *testing.T) {
	// A different grammar. Reading it as the long format would yield a
	// plausible-looking empty result rather than an error.
	_, err := Parse(strings.NewReader("File type = \"ooTextFile short\"\n"))
	if err == nil {
		t.Error("short format parsed without error")
	}
}

func TestGarbageIsRefused(t *testing.T) {
	if _, err := Parse(strings.NewReader("hello\nworld\n")); err == nil {
		t.Error("a file with no header parsed without error")
	}
}

// The real corpus, when it is present.
func TestRealTextGrid(t *testing.T) {
	path := filepath.Join("..", "..", "corpus", "001", "MGDB_001_v1_LEXI.TextGrid")
	fh, err := os.Open(path)
	if err != nil {
		t.Skipf("corpus file not present: %v", err)
	}
	defer fh.Close()

	f, err := Parse(fh)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(f.Tiers) != 2 {
		t.Fatalf("tiers = %d, want 2 (words and LEXI phoneme)", len(f.Tiers))
	}
	if f.Tiers[0].Name != "words" {
		t.Errorf("first tier = %q", f.Tiers[0].Name)
	}
	var words []string
	for _, iv := range f.Tiers[0].Intervals {
		if iv.Text != "" {
			words = append(words, iv.Text)
		}
	}
	if len(words) == 0 {
		t.Fatal("no labelled intervals")
	}
	// Every interval must be ordered and inside the file's extent, or the
	// lane would draw a span backwards or off the end.
	for _, tier := range f.Tiers {
		for i, iv := range tier.Intervals {
			if iv.T1 < iv.T0 {
				t.Errorf("%s interval %d ends before it starts", tier.Name, i)
			}
			if iv.T0 < f.XMin || iv.T1 > f.XMax+1e-9 {
				t.Errorf("%s interval %d (%v..%v) outside %v..%v",
					tier.Name, i, iv.T0, iv.T1, f.XMin, f.XMax)
			}
		}
	}
	t.Logf("words: %s", strings.Join(words, " "))
}
