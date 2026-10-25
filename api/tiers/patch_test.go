package tiers

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// A TextGrid as Praat writes it: a words tier, a point tier, a phones tier, trailing spaces after numbers.
const gridSample = `File type = "ooTextFile"
Object class = "TextGrid"

xmin = 0 
xmax = 2 
tiers? <exists> 
size = 3 
item []: 
    item [1]:
        class = "IntervalTier" 
        name = "words" 
        xmin = 0 
        xmax = 2 
        intervals: size = 3 
        intervals [1]:
            xmin = 0 
            xmax = 0.5000000000000001 
            text = "" 
        intervals [2]:
            xmin = 0.5 
            xmax = 1.25 
            text = "hello" 
        intervals [3]:
            xmin = 1.25 
            xmax = 2 
            text = "world" 
    item [2]:
        class = "TextTier" 
        name = "LM" 
        xmin = 0 
        xmax = 2 
        points: size = 2 
        points [1]:
            number = 0.75 
            mark = "G" 
        points [2]:
            number = 1.5 
            mark = "V" 
    item [3]:
        class = "IntervalTier" 
        name = "phones" 
        xmin = 0 
        xmax = 2 
        intervals: size = 2 
        intervals [1]:
            xmin = 0 
            xmax = 1.25 
            text = "h ə l" 
        intervals [2]:
            xmin = 1.25 
            xmax = 2 
            text = "w" 
`

//go:fix inline
func f(v float64) *float64 { return new(v) }

//go:fix inline
func s(v string) *string { return new(v) }

func utf16bytes(text string, bigEndian bool) []byte {
	out := []byte{0xFF, 0xFE}
	if bigEndian {
		out = []byte{0xFE, 0xFF}
	}
	for _, u := range utf16.Encode([]rune(text)) {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

func mustPatch(t *testing.T, raw string, edits ...Edit) string {
	t.Helper()
	out, err := Patch([]byte(raw), edits)
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	return string(out)
}

func TestNoEditsIsTheSameBytes(t *testing.T) {
	for name, raw := range map[string][]byte{
		"utf8":     []byte(gridSample),
		"utf8 bom": append([]byte{0xEF, 0xBB, 0xBF}, gridSample...),
		"crlf":     []byte(strings.ReplaceAll(gridSample, "\n", "\r\n")),
		"utf16le":  utf16bytes(gridSample, false),
		"utf16be":  utf16bytes(gridSample, true),
	} {
		got, err := Patch(raw, nil)
		if err != nil || !bytes.Equal(got, raw) {
			t.Errorf("%s: %v, identical=%v", name, err, bytes.Equal(got, raw))
		}
	}
}

func TestATextEditChangesThatValueAndNothingElse(t *testing.T) {
	got := mustPatch(t, gridSample, Edit{Item: 1, Index: 2, Text: new("hullo")})
	want := strings.Replace(gridSample, `text = "hello" `, `text = "hullo" `, 1)
	if got != want {
		t.Errorf("got:\n%s", got)
	}
	// a point's mark, and IPA
	got = mustPatch(t, gridSample, Edit{Item: 2, Index: 1, Text: new("Nc")}, Edit{Item: 3, Index: 1, Text: new("ʃ ɛ")})
	want = strings.Replace(strings.Replace(gridSample, `mark = "G" `, `mark = "Nc" `, 1), `text = "h ə l" `, `text = "ʃ ɛ" `, 1)
	if got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestQuotesAreDoubledAndReadBack(t *testing.T) {
	got := mustPatch(t, gridSample, Edit{Item: 1, Index: 2, Text: new(`say "hi"`)})
	if !strings.Contains(got, `text = "say ""hi""" `) {
		t.Errorf("not doubled:\n%s", got)
	}
	file, err := Parse(strings.NewReader(got))
	if err != nil || file.Tiers[0].Intervals[1].Text != `say "hi"` {
		t.Errorf("read back %v %v", file, err)
	}
}

func TestABoundaryMoveIsBothSidesAndKeepsTheRest(t *testing.T) {
	got := mustPatch(t, gridSample, Edit{Item: 1, Index: 2, T1: new(1.3)}, Edit{Item: 1, Index: 3, T0: new(1.3)})
	want := strings.Replace(gridSample, "xmax = 1.25 \n            text = \"hello\"", "xmax = 1.3 \n            text = \"hello\"", 1)
	want = strings.Replace(want, "xmin = 1.25 \n            xmax = 2 \n            text = \"world\"", "xmin = 1.3 \n            xmax = 2 \n            text = \"world\"", 1)
	if got != want {
		t.Errorf("got:\n%s", got)
	}
	// the other tier that also has 1.25 is untouched
	if !strings.Contains(got, "xmax = 1.25 \n            text = \"h ə l\"") {
		t.Error("another lane's boundary changed")
	}
	// the unedited 0.5000000000000001 keeps its noise
	if !strings.Contains(got, "0.5000000000000001") {
		t.Error("an untouched time was rewritten")
	}
}

func TestOneSideOfABoundaryIsRefused(t *testing.T) {
	for _, e := range []Edit{{Item: 1, Index: 2, T1: new(1.3)}, {Item: 1, Index: 3, T0: new(1.3)}} {
		if _, err := Patch([]byte(gridSample), []Edit{e}); err == nil || !strings.Contains(err.Error(), "move both") {
			t.Errorf("%+v: %v", e, err)
		}
	}
}

// A boundary is the same number on both sides, exactly: near is not the same.
func TestANearlyMatchingOneSidedMoveIsRefused(t *testing.T) {
	for _, e := range [][]Edit{
		{{Item: 1, Index: 2, T1: new(1.2500000005)}},
		{{Item: 1, Index: 3, T0: new(1.2500000005)}},
		{{Item: 1, Index: 2, T1: new(1.3)}, {Item: 1, Index: 3, T0: new(1.3000000005)}},
	} {
		if _, err := Patch([]byte(gridSample), e); err == nil {
			t.Errorf("%+v accepted", e)
		}
	}
}

// A text edit beside a boundary written with noise (0.5000000000000001 against 0.5) is not a boundary edit.
func TestATextEditBesideNoisyBoundaryIsFine(t *testing.T) {
	mustPatch(t, gridSample, Edit{Item: 1, Index: 1, Text: new("x")})
	mustPatch(t, gridSample, Edit{Item: 1, Index: 2, Text: new("x")})
}

func TestBoundariesCannotCrossOrEmptyAnInterval(t *testing.T) {
	for name, edits := range map[string][]Edit{
		"past the next end":  {{Item: 1, Index: 2, T1: new(2.5)}, {Item: 1, Index: 3, T0: new(2.5)}},
		"before the start":   {{Item: 1, Index: 2, T1: new(0.4)}, {Item: 1, Index: 3, T0: new(0.4)}, {Item: 1, Index: 2, T0: new(0.6)}},
		"zero length":        {{Item: 1, Index: 2, T1: new(0.5)}, {Item: 1, Index: 3, T0: new(0.5)}},
		"tier start":         {{Item: 1, Index: 1, T0: new(0.1)}},
		"tier end":           {{Item: 1, Index: 3, T1: new(1.9)}},
		"not a number":       {{Item: 1, Index: 2, T1: new(math.NaN())}, {Item: 1, Index: 3, T0: new(math.NaN())}},
		"point out of order": {{Item: 2, Index: 1, T: new(1.6)}},
		"point outside":      {{Item: 2, Index: 2, T: new(2.5)}},
	} {
		if _, err := Patch([]byte(gridSample), edits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// a boundary may move right up to its neighbours: no gap is made
	mustPatch(t, gridSample, Edit{Item: 1, Index: 2, T1: new(1.9)}, Edit{Item: 1, Index: 3, T0: new(1.9)})
	mustPatch(t, gridSample, Edit{Item: 2, Index: 1, T: new(1.4)})
}

func TestAPointMoves(t *testing.T) {
	got := mustPatch(t, gridSample, Edit{Item: 2, Index: 2, T: new(1.75)})
	if got != strings.Replace(gridSample, "number = 1.5 ", "number = 1.75 ", 1) {
		t.Errorf("got:\n%s", got)
	}
}

func TestEncodingAndLineEndingsSurvive(t *testing.T) {
	edit := Edit{Item: 1, Index: 2, Text: new("hullo ə")}
	for name, c := range map[string]struct {
		raw  []byte
		want func(string) []byte
	}{
		"utf16le": {utf16bytes(gridSample, false), func(x string) []byte { return utf16bytes(x, false) }},
		"utf16be": {utf16bytes(gridSample, true), func(x string) []byte { return utf16bytes(x, true) }},
		"crlf": {[]byte(strings.ReplaceAll(gridSample, "\n", "\r\n")), func(x string) []byte {
			return []byte(strings.ReplaceAll(x, "\n", "\r\n"))
		}},
		"bom": {append([]byte{0xEF, 0xBB, 0xBF}, gridSample...), func(x string) []byte { return append([]byte{0xEF, 0xBB, 0xBF}, x...) }},
	} {
		got, err := Patch(c.raw, []Edit{edit})
		want := c.want(strings.Replace(gridSample, `text = "hello" `, `text = "hullo ə" `, 1))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: err=%v identical=%v", name, err, bytes.Equal(got, want))
		}
	}
}

func TestAFileThatDoesNotRoundTripIsRefusedNotMangled(t *testing.T) {
	latin1 := []byte(strings.Replace(gridSample, "h ə l", "caf\xe9", 1)) // Latin-1: not UTF-8
	if _, err := Patch(latin1, []Edit{{Item: 1, Index: 2, Text: new("x")}}); err == nil {
		t.Error("a Latin-1 file was patched")
	}
	// but with nothing to change it is still just returned
	if got, err := Patch(latin1, nil); err == nil && !bytes.Equal(got, latin1) {
		t.Error("changed with no edits")
	}
	lone := utf16bytes(gridSample, false)
	lone = append(lone, 0x00, 0xD8) // an unpaired high surrogate at the end
	if _, err := Patch(lone, []Edit{{Item: 1, Index: 2, Text: new("x")}}); err == nil {
		t.Error("a UTF-16 file with a lone surrogate was patched")
	}
	if _, err := Patch(utf16bytes(gridSample, false)[:len(utf16bytes(gridSample, false))-1], []Edit{{Item: 1, Index: 2, Text: new("x")}}); err == nil {
		t.Error("a truncated UTF-16 file was patched")
	}
}

func TestEditsThatNameNothingOrMisuseAFieldAreRefused(t *testing.T) {
	for name, e := range map[string]Edit{
		"no item":          {Item: 9, Index: 1, Text: new("x")},
		"item 0":           {Item: 0, Index: 1, Text: new("x")},
		"no interval":      {Item: 1, Index: 4, Text: new("x")},
		"no point":         {Item: 2, Index: 3, Text: new("x")},
		"index 0":          {Item: 1, Index: 0, Text: new("x")},
		"t on an interval": {Item: 1, Index: 2, T: new(float64(1))},
		"t0 on a point":    {Item: 2, Index: 1, T0: new(float64(1))},
		"newline":          {Item: 1, Index: 2, Text: new("a\nb")},
		"nul":              {Item: 1, Index: 2, Text: new("a\x00b")},
		"bad utf8":         {Item: 1, Index: 2, Text: new("a\xffb")},
	} {
		if _, err := Patch([]byte(gridSample), []Edit{e}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Patch([]byte(gridSample), []Edit{{Item: 1, Index: 2, Text: new("a")}, {Item: 1, Index: 2, Text: new("b")}}); err == nil {
		t.Error("the same value edited twice was accepted")
	}
}

func TestLabelsThatLookLikeStructureAreNotStructure(t *testing.T) {
	// a label over several lines, with doubled quotes, whose lines look like an interval and its start
	tricky := strings.Replace(gridSample, `text = "hello" `, "text = \"say \"\"x\"\"\nintervals [9]:\n            xmin = 7 \n\" ", 1)
	got := mustPatch(t, tricky, Edit{Item: 1, Index: 3, Text: new("earth")})
	if got != strings.Replace(tricky, `text = "world" `, `text = "earth" `, 1) {
		t.Errorf("got:\n%s", got)
	}
	if _, err := Patch([]byte(tricky), []Edit{{Item: 1, Index: 4, Text: new("x")}}); err == nil {
		t.Error("an interval inside a label was found")
	}
}

func TestLineSeparatorsAndLongTimesAreHandled(t *testing.T) {
	for _, r := range []string{"\u2028", "\u2029", "\u0085", "\x7f"} {
		if _, err := Patch([]byte(gridSample), []Edit{{Item: 1, Index: 2, Text: new("a" + r + "b")}}); err == nil {
			t.Errorf("%U accepted in a label", []rune(r)[0])
		}
	}
	v := 1.2345678901234567
	got := mustPatch(t, gridSample, Edit{Item: 2, Index: 2, T: new(v)})
	file, err := Parse(strings.NewReader(got))
	if err != nil || file.PointTiers[0].Points[1].T != v {
		t.Errorf("a time did not read back as written: %v %v", file.PointTiers[0].Points[1].T, err)
	}
}

func TestParseNumbersItemsAcrossBothKinds(t *testing.T) {
	file, err := Parse(strings.NewReader(gridSample))
	if err != nil {
		t.Fatal(err)
	}
	if file.Tiers[0].Item != 1 || file.PointTiers[0].Item != 2 || file.Tiers[1].Item != 3 {
		t.Errorf("items: %d %d %d", file.Tiers[0].Item, file.PointTiers[0].Item, file.Tiers[1].Item)
	}
}

// With a corpus on this machine: no edit is the same bytes, and "change" every label to itself is too (the
// text is written as it was), over every file.
func TestRealCorpusFilesPatchBackToThemselves(t *testing.T) {
	root := os.Getenv("MXKLAB_CORPUS")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".local", "share", "mxklab", "corpus")
	}
	var files []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".TextGrid") {
			files = append(files, p)
		}
		return nil
	})
	if len(files) == 0 {
		t.Skip("no corpus at", root)
	}
	same := 0
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		file, err := Parse(bytes.NewReader(raw))
		if err != nil {
			t.Errorf("%s: cannot be read: %v", p, err)
			continue
		}
		// every label rewritten as itself
		var edits []Edit
		for _, tr := range file.Tiers {
			for i, iv := range tr.Intervals {
				edits = append(edits, Edit{Item: tr.Item, Index: i + 1, Text: new(iv.Text)})
			}
		}
		got, err := Patch(raw, edits)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if !bytes.Equal(got, raw) {
			t.Errorf("%s: rewriting every label as itself changed the file", p)
			continue
		}
		same++
	}
	t.Logf("%d of %d files patched back to identical", same, len(files))
	if same != len(files) {
		t.Errorf("%d of %d files reached the identical-bytes check", same, len(files))
	}
}
