package tiers

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The words tier of gridSample: 1 "" [0, 0.5000000000000001], 2 "hello" [0.5, 1.25], 3 "world" [1.25, 2].
// Phones: 1 "h ə l" [0, 1.25], 2 "w" [1.25, 2].

// ivIn puts an interval into a tier after interval `after` of the file.
func ivIn(item, after int, t0, t1 float64, text string) Edit {
	return Edit{Item: item, Index: after, Insert: true, T0: new(t0), T1: new(t1), Text: new(text)}
}

func words(t *testing.T, got string) []Interval {
	t.Helper()
	file, err := Parse(strings.NewReader(got))
	if err != nil {
		t.Fatalf("does not read back: %v\n%s", err, got)
	}
	return file.Tiers[0].Intervals
}

func spans(iv []Interval) string {
	var out []string
	for _, x := range iv {
		out = append(out, x.Text+"@"+num(x.T0)+"-"+num(x.T1))
	}
	return strings.Join(out, " ")
}

func TestSplittingAnIntervalWritesTheNewOneInTheFilesOwnLayout(t *testing.T) {
	got := mustPatch(t, gridSample, Edit{Item: 1, Index: 2, T1: new(1.0)}, ivIn(1, 2, 1.0, 1.25, ""), Edit{Item: 1, Index: 3, T0: new(1.25)})
	want := strings.Replace(gridSample, "intervals: size = 3 \n", "intervals: size = 4 \n", 1)
	want = strings.Replace(want, "            xmax = 1.25 \n            text = \"hello\" \n        intervals [3]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"world\" \n",
		"            xmax = 1 \n            text = \"hello\" \n        intervals [3]:\n            xmin = 1 \n            xmax = 1.25 \n            text = \"\" \n        intervals [4]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"world\" \n", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if spans(words(t, got)) != "@0-0.5000000000000001 hello@0.5-1 @1-1.25 world@1.25-2" {
		t.Errorf("%s", spans(words(t, got)))
	}
	// the other tiers are the file's own
	if !strings.Contains(got, `text = "h ə l"`) {
		t.Error("another tier changed")
	}
}

func TestTheNewIntervalCanBeNamedAndSeveralCanBeCutFromOne(t *testing.T) {
	got := mustPatch(t, gridSample,
		Edit{Item: 1, Index: 2, T1: new(0.8)},
		ivIn(1, 2, 0.8, 1.0, "mid"), ivIn(1, 2, 1.0, 1.25, ""),
		Edit{Item: 1, Index: 3, T0: new(1.25)})
	if spans(words(t, got)) != "@0-0.5000000000000001 hello@0.5-0.8 mid@0.8-1 @1-1.25 world@1.25-2" {
		t.Errorf("%s", spans(words(t, got)))
	}
	if !strings.Contains(got, "intervals: size = 5 ") || !strings.Contains(got, "intervals [5]:") {
		t.Errorf("not numbered:\n%s", got)
	}
	// in either order they are written in time order
	rev := mustPatch(t, gridSample,
		Edit{Item: 1, Index: 2, T1: new(0.8)},
		ivIn(1, 2, 1.0, 1.25, ""), ivIn(1, 2, 0.8, 1.0, "mid"),
		Edit{Item: 1, Index: 3, T0: new(1.25)})
	if rev != got {
		t.Error("the order the edits are given in changed the file")
	}
}

func TestACutBesideNoisyBoundaryNeedsTheOtherSideSaidToo(t *testing.T) {
	// interval 1 ends at 0.5000000000000001 and interval 2 starts at 0.5: the file has the boundary twice, a hair apart
	if _, err := Patch([]byte(gridSample), []Edit{{Item: 1, Index: 1, T1: new(0.2)}, ivIn(1, 1, 0.2, 0.5000000000000001, "")}); err == nil || !strings.Contains(err.Error(), "same time") {
		t.Errorf("the noise was let through: %v", err)
	}
	got := mustPatch(t, gridSample, Edit{Item: 1, Index: 1, T1: new(0.2)}, ivIn(1, 1, 0.2, 0.5000000000000001, ""), Edit{Item: 1, Index: 2, T0: new(0.5000000000000001)})
	if spans(words(t, got)) != "@0-0.2 @0.2-0.5000000000000001 hello@0.5000000000000001-1.25 world@1.25-2" {
		t.Errorf("%s", spans(words(t, got)))
	}
}

func TestACutThatLeavesAGapOrAnOverlapIsRefused(t *testing.T) {
	for name, edits := range map[string][]Edit{
		"the old one not shortened":     {ivIn(1, 2, 1.0, 1.25, "")},
		"shortened past the new one":    {{Item: 1, Index: 2, T1: new(0.9)}, ivIn(1, 2, 1.0, 1.25, ""), {Item: 1, Index: 3, T0: new(1.25)}},
		"the new one ends short":        {{Item: 1, Index: 2, T1: new(1.0)}, ivIn(1, 2, 1.0, 1.2, ""), {Item: 1, Index: 3, T0: new(1.25)}},
		"the next not moved to meet it": {{Item: 1, Index: 2, T1: new(1.0)}, ivIn(1, 2, 1.0, 1.3, "")},
		"two that overlap":              {{Item: 1, Index: 2, T1: new(0.8)}, ivIn(1, 2, 0.8, 1.1, ""), ivIn(1, 2, 1.0, 1.25, ""), {Item: 1, Index: 3, T0: new(1.25)}},
		"the end of the tier moved":     {{Item: 1, Index: 3, T1: new(1.9)}, ivIn(1, 3, 1.9, 2.1, "")},
		"before the start of the tier":  {ivIn(1, 0, -0.5, 0, "")},
	} {
		if _, err := Patch([]byte(gridSample), edits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestACutBeforeTheFirstIntervalAndAfterTheLast(t *testing.T) {
	// a piece at the start: the first interval now begins after it
	got := mustPatch(t, gridSample, ivIn(1, 0, 0, 0.2, "head"), Edit{Item: 1, Index: 1, T0: new(0.2)})
	if spans(words(t, got)) != "head@0-0.2 @0.2-0.5000000000000001 hello@0.5-1.25 world@1.25-2" {
		t.Errorf("%s", spans(words(t, got)))
	}
	// and at the end: the last interval now ends before it
	got = mustPatch(t, gridSample, Edit{Item: 1, Index: 3, T1: new(1.8)}, ivIn(1, 3, 1.8, 2, "tail"))
	if spans(words(t, got)) != "@0-0.5000000000000001 hello@0.5-1.25 world@1.25-1.8 tail@1.8-2" {
		t.Errorf("%s", spans(words(t, got)))
	}
	if !strings.HasSuffix(got, "\n") && !strings.Contains(got, "intervals [4]") {
		t.Error("the last block is not where it should be")
	}
}

func TestCutsAmongDeletionsAndLabelEditsOfTheSameTier(t *testing.T) {
	// the interval that was cut is deleted: the one before it takes its place, as far as the piece that is left
	got := mustPatch(t, gridSample,
		Edit{Item: 1, Index: 2, Delete: true},
		ivIn(1, 2, 1.0, 1.25, "kept"),
		Edit{Item: 1, Index: 1, T1: new(1.0)},
		Edit{Item: 1, Index: 3, T0: new(1.25)},
		Edit{Item: 1, Index: 3, Text: new("WORLD")})
	if spans(words(t, got)) != "@0-1 kept@1-1.25 WORLD@1.25-2" {
		t.Errorf("%s", spans(words(t, got)))
	}
	if !strings.Contains(got, "intervals: size = 3 ") {
		t.Errorf("%s", got)
	}
	// a cut in one tier and a label in another
	got = mustPatch(t, gridSample, Edit{Item: 3, Index: 1, T1: new(0.6)}, ivIn(3, 1, 0.6, 1.25, ""), Edit{Item: 1, Index: 2, Text: new("hullo")})
	file, err := Parse(strings.NewReader(got))
	if err != nil || len(file.Tiers[1].Intervals) != 3 || file.Tiers[0].Intervals[1].Text != "hullo" {
		t.Errorf("%v %+v", err, file.Tiers)
	}
}

func TestACutKeepsEncodingAndLineEndings(t *testing.T) {
	edits := []Edit{{Item: 1, Index: 2, T1: new(1.0)}, ivIn(1, 2, 1.0, 1.25, "x"), {Item: 1, Index: 3, T0: new(1.25)}}
	base, err := Patch([]byte(gridSample), edits)
	if err != nil {
		t.Fatal(err)
	}
	crlf, err := Patch([]byte(strings.ReplaceAll(gridSample, "\n", "\r\n")), edits)
	if err != nil || string(crlf) != strings.ReplaceAll(string(base), "\n", "\r\n") {
		t.Errorf("crlf: %v", err)
	}
	for name, be := range map[string]bool{"utf16le": false, "utf16be": true} {
		got, err := Patch(utf16bytes(gridSample, be), edits)
		if err != nil || !bytes.Equal(got, utf16bytes(string(base), be)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	bom, err := Patch(append([]byte{0xEF, 0xBB, 0xBF}, gridSample...), edits)
	if err != nil || !bytes.Equal(bom, append([]byte{0xEF, 0xBB, 0xBF}, base...)) {
		t.Errorf("bom: %v", err)
	}
	// IPA with a quote
	got := mustPatch(t, gridSample, Edit{Item: 1, Index: 2, T1: new(1.0)}, ivIn(1, 2, 1.0, 1.25, `b̥ "x"`), Edit{Item: 1, Index: 3, T0: new(1.25)})
	if words(t, got)[2].Text != `b̥ "x"` {
		t.Errorf("%+v", words(t, got))
	}
}

func TestAnIntervalInsertThatMakesNoSenseIsRefused(t *testing.T) {
	fix := []Edit{{Item: 1, Index: 2, T1: new(1.0)}, {Item: 1, Index: 3, T0: new(1.25)}}
	with := func(e Edit) []Edit { return append(append([]Edit(nil), fix...), e) }
	for name, edits := range map[string][]Edit{
		"after an interval that is not there": with(ivIn(1, 9, 1.0, 1.25, "")),
		"after a negative number":             with(ivIn(1, -1, 1.0, 1.25, "")),
		"without a start":                     with(Edit{Item: 1, Index: 2, Insert: true, T1: new(1.25), Text: new("")}),
		"without an end":                      with(Edit{Item: 1, Index: 2, Insert: true, T0: new(1.0), Text: new("")}),
		"without a text":                      with(Edit{Item: 1, Index: 2, Insert: true, T0: new(1.0), T1: new(1.25)}),
		"ending where it starts":              with(ivIn(1, 2, 1.0, 1.0, "")),
		"ending before it starts":             with(ivIn(1, 2, 1.25, 1.0, "")),
		"with a point's time":                 with(Edit{Item: 1, Index: 2, Insert: true, T0: new(1.0), T1: new(1.25), Text: new(""), T: new(1.0)}),
		"and delete":                          with(Edit{Item: 1, Index: 2, Insert: true, Delete: true, T0: new(1.0), T1: new(1.25), Text: new("")}),
		"a label of two lines":                with(ivIn(1, 2, 1.0, 1.25, "a\nb")),
		"in no tier":                          with(ivIn(9, 2, 1.0, 1.25, "")),
	} {
		if _, err := Patch([]byte(gridSample), edits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// and a point still takes no index
	if _, err := Patch([]byte(gridSample), []Edit{{Item: 2, Index: 1, Insert: true, T: new(1.0), Text: new("X")}}); err == nil {
		t.Error("a point inserted with an index was accepted")
	}
}

func TestACutIsSavedThroughSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.TextGrid")
	if err := os.WriteFile(path, []byte(gridSample), 0o644); err != nil {
		t.Fatal(err)
	}
	var edits []Edit
	if err := json.Unmarshal([]byte(`[{"item":1,"index":2,"t1_s":1},{"item":1,"index":2,"insert":true,"t0_s":1,"t1_s":1.25,"text":""},{"item":1,"index":3,"t0_s":1.25}]`), &edits); err != nil {
		t.Fatal(err)
	}
	if !edits[1].Insert || edits[1].Text == nil || *edits[1].Text != "" || edits[1].Index != 2 {
		t.Fatalf("%+v", edits[1])
	}
	res, err := Save(path, edits, Copy)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(res.Path)
	if spans(words(t, string(got))) != "@0-0.5000000000000001 hello@0.5-1 @1-1.25 world@1.25-2" {
		t.Errorf("%s", got)
	}
	// and what the page writes for it comes back as it went (an empty text is a text)
	b, _ := json.Marshal(edits[1])
	if !strings.Contains(string(b), `"text":""`) || !strings.Contains(string(b), `"insert":true`) {
		t.Errorf("%s", b)
	}
}

// With a corpus on this machine: in every interval tier, the middle interval is cut in two at its midpoint (with the
// next one said to start where this one ended, as the noise in the file's times needs); the tier reads back with one
// more, the two halves meet, and every other tier is as it was.
func TestRealCorpusFilesTakeACut(t *testing.T) {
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
	done := 0
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		before, err := Parse(bytes.NewReader(raw))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		for i, tr := range before.Tiers {
			k := len(tr.Intervals)/2 + 1 // 1-based; the middle one (the first, if there is only one)
			iv := tr.Intervals[k-1]
			mid := (iv.T0 + iv.T1) / 2
			if !(mid > iv.T0 && mid < iv.T1) {
				continue
			}
			edits := []Edit{{Item: tr.Item, Index: k, T1: new(mid)}, ivIn(tr.Item, k, mid, iv.T1, "NEW")}
			if k < len(tr.Intervals) {
				edits = append(edits, Edit{Item: tr.Item, Index: k + 1, T0: new(iv.T1)})
			}
			got, err := Patch(raw, edits)
			if err != nil {
				t.Errorf("%s tier %d: %v", p, tr.Item, err)
				continue
			}
			after, err := Parse(bytes.NewReader(got))
			if err != nil || len(after.Tiers[i].Intervals) != len(tr.Intervals)+1 {
				t.Errorf("%s tier %d: does not read back one more: %v", p, tr.Item, err)
				continue
			}
			a := after.Tiers[i].Intervals
			if a[k-1].T1 != mid || a[k].T0 != mid || a[k].Text != "NEW" || a[k].T1 != iv.T1 {
				t.Errorf("%s tier %d: the halves are %+v and %+v", p, tr.Item, a[k-1], a[k])
			}
			for j := range before.Tiers {
				if j != i && !reflect.DeepEqual(before.Tiers[j], after.Tiers[j]) {
					t.Errorf("%s: tier %d changed when tier %d was cut", p, before.Tiers[j].Item, tr.Item)
				}
			}
			for j := range before.PointTiers {
				if !reflect.DeepEqual(before.PointTiers[j], after.PointTiers[j]) {
					t.Errorf("%s: a point tier changed", p)
				}
			}
			done++
		}
	}
	t.Logf("%d cuts over %d files", done, len(files))
}

// A tier with no intervals has nothing to cut, and nothing to say where a new one runs: refused, not a panic.
func TestAnIntervalInsertIntoAnIntervalTierWithNoIntervalsIsRefused(t *testing.T) {
	g := strings.Replace(gridSample, "intervals: size = 2 \n        intervals [1]:\n            xmin = 0 \n            xmax = 1.25 \n            text = \"h ə l\" \n        intervals [2]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"w\" \n", "intervals: size = 0 \n", 1)
	if g == gridSample {
		t.Fatal("the test file was not emptied")
	}
	for _, e := range []Edit{ivIn(3, 0, 0, 2, "x"), ivIn(3, 1, 0, 2, "x")} {
		if _, err := Patch([]byte(g), []Edit{e}); err == nil || !strings.Contains(err.Error(), "no interval") {
			t.Errorf("%+v: %v", e, err)
		}
	}
	// the rest of such a file can still be edited
	if _, err := Patch([]byte(g), []Edit{{Item: 1, Index: 2, Text: new("x")}}); err != nil {
		t.Errorf("another tier of the file: %v", err)
	}
}
