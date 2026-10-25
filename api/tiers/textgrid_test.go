package tiers

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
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
        points: size = 2 
        points [1]:
            number = 1.25 
            mark = "x" 
        points [2]:
            number = 2.5 
            mark = "Nc" 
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

func TestPointTiersAreRead(t *testing.T) {
	// They used to be counted and discarded, which hid most of the annotation
	// in this corpus: the richest LaMIT level has two interval tiers and EIGHT
	// point tiers, and the point tiers are the ones carrying the Klatt/Stevens
	// landmark alphabet.
	f, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.PointTiers) != 1 {
		t.Fatalf("PointTiers = %d, want 1", len(f.PointTiers))
	}
	pt := f.PointTiers[0]
	if pt.Name != "LM" {
		t.Errorf("name = %q, want LM", pt.Name)
	}
	if len(pt.Points) != 2 {
		t.Fatalf("points = %d, want 2", len(pt.Points))
	}
	// Praat calls these `number` and `mark`, not `xmin` and `text`. A reader
	// written for intervals sees nothing at all in a point tier.
	if pt.Points[0].T != 1.25 || pt.Points[0].Text != "x" {
		t.Errorf("point 0 = %+v, want {1.25 x}", pt.Points[0])
	}
	// The LAST point needs an explicit flush at end of file, so it is the one
	// an off-by-one drops.
	if pt.Points[1].T != 2.5 || pt.Points[1].Text != "Nc" {
		t.Errorf("point 1 = %+v, want {2.5 Nc}", pt.Points[1])
	}
}

func TestAnEmptyMarkIsStillAPoint(t *testing.T) {
	// "Something happens here and it is not yet named" is a real annotation.
	// Requiring a mark would drop it and shift every landmark after it in a
	// reader that counts.
	const grid = `File type = "ooTextFile"
Object class = "TextGrid"
xmin = 0
xmax = 2
tiers? <exists>
size = 1
item []:
    item [1]:
        class = "TextTier"
        name = "marks"
        xmin = 0
        xmax = 2
        points: size = 2
        points [1]:
            number = 0.4
            mark = ""
        points [2]:
            number = 0.9
            mark = "x"
`
	f, err := Parse(strings.NewReader(grid))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.PointTiers[0].Points); n != 2 {
		t.Fatalf("points = %d, want 2 (the unnamed one was dropped)", n)
	}
	if f.PointTiers[0].Points[0].Text != "" {
		t.Error("the unnamed point gained a label")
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

// utf16Of encodes s the way Praat does when a label needs more than Latin-1: with a byte-order
// mark, in either byte order.
func utf16Of(s string, bigEndian bool) []byte {
	var out []byte
	put := func(u uint16) {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	put(0xFEFF) // the mark, which each byte order writes as its own FE FF or FF FE
	for _, u := range utf16.Encode([]rune(s)) {
		put(u)
	}
	return out
}

// 132 of the LaMIT corpus's 2,823 TextGrids are UTF-16. Read as UTF-8 they looked empty and
// the server skipped them, so whole annotation levels were missing from the page.
func TestUTF16TextGridsReadLikeTheSameTextInUTF8(t *testing.T) {
	// A label outside Latin-1, as IPA is, so the case is not an accident of ASCII.
	grid := strings.Replace(sample, `text = "`, `text = "ʃɛ `, 1)
	want, err := Parse(strings.NewReader(grid))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprintf("%+v", want.Tiers), "ʃɛ") {
		t.Fatalf("the test grid lost its non-Latin-1 label: %+v", want.Tiers)
	}
	for name, raw := range map[string][]byte{
		"UTF-16 big endian":    utf16Of(grid, true),
		"UTF-16 little endian": utf16Of(grid, false),
		"UTF-8 with a mark":    append([]byte{0xEF, 0xBB, 0xBF}, grid...),
	} {
		got, err := Parse(bytes.NewReader(raw))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s read differently:\n got %+v\nwant %+v", name, got, want)
		}
	}
}

func TestATruncatedUTF16TextGridIsRefusedNotMisread(t *testing.T) {
	raw := utf16Of(sample, true)
	if _, err := Parse(bytes.NewReader(raw[:len(raw)-1])); err == nil {
		t.Error("a UTF-16 file cut in the middle of a character parsed without error")
	}
}

// A tier with nothing in it must reach the SPA as [] and not null: the page reads
// `.length` of every tier, and `null` made it throw and draw nothing (041 v1 in the
// MGDB corpus, whose LMmods and comments tiers are empty).
func TestEmptyTiersAreEmptyListsInJSON(t *testing.T) {
	const grid = `File type = "ooTextFile"
Object class = "TextGrid"

xmin = 0
xmax = 1
tiers? <exists>
size = 2
item []:
    item [1]:
        class = "IntervalTier"
        name = "words"
        xmin = 0
        xmax = 1
        intervals: size = 0
    item [2]:
        class = "TextTier"
        name = "comments"
        xmin = 0
        xmax = 1
        points: size = 0
`
	f, err := Parse(strings.NewReader(grid))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("an empty tier came out as null: %s", b)
	}
	for _, want := range []string{`"intervals":[]`, `"points":[]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s in %s", want, b)
		}
	}
	// And a file with no tiers at all.
	g, err := Parse(strings.NewReader(`File type = "ooTextFile"
Object class = "TextGrid"
xmin = 0
xmax = 1
size = 0
`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(g)
	if strings.Contains(string(b), "null") {
		t.Errorf("a file with no tiers came out with null: %s", b)
	}
}
