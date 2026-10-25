package tiers

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The words tier of gridSample: 1 "" [0, 0.5000000000000001], 2 "hello" [0.5, 1.25], 3 "world" [1.25, 2].
// The phones tier: 1 "h ə l" [0, 1.25], 2 "w" [1.25, 2]. The LM tier: 0.75 "G", 1.5 "V".

func del(item, index int) Edit { return Edit{Item: item, Index: index, Delete: true} }

func TestDeletingTheMiddleIntervalRemovesItsLinesRenumbersAndKeepsTheRest(t *testing.T) {
	got := mustPatch(t, gridSample, del(1, 2), Edit{Item: 1, Index: 1, T1: new(1.25)}, Edit{Item: 1, Index: 3, T0: new(1.25)})
	want := strings.Replace(gridSample, "        intervals [2]:\n            xmin = 0.5 \n            xmax = 1.25 \n            text = \"hello\" \n", "", 1)
	want = strings.Replace(want, "intervals: size = 3 \n        intervals [1]:\n            xmin = 0 \n            xmax = 0.5000000000000001 ", "intervals: size = 2 \n        intervals [1]:\n            xmin = 0 \n            xmax = 1.25 ", 1)
	want = strings.Replace(want, "        intervals [3]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"world\"", "        intervals [2]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"world\"", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	file, err := Parse(strings.NewReader(got))
	if err != nil || len(file.Tiers[0].Intervals) != 2 || file.Tiers[0].Intervals[1].Text != "world" {
		t.Errorf("read back: %+v %v", file.Tiers[0], err)
	}
	// the other tiers are the file's own
	if !strings.Contains(got, `text = "h ə l"`) || !strings.Contains(got, `mark = "V"`) {
		t.Error("another tier changed")
	}
}

func TestDeletingTheFirstIntervalTheNextOneTakesTheStart(t *testing.T) {
	got := mustPatch(t, gridSample, del(1, 1), Edit{Item: 1, Index: 2, T0: new(float64(0))})
	file, err := Parse(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	iv := file.Tiers[0].Intervals
	if len(iv) != 2 || iv[0].Text != "hello" || iv[0].T0 != 0 || iv[0].T1 != 1.25 || iv[1].Text != "world" {
		t.Errorf("%+v", iv)
	}
	if !strings.Contains(got, "intervals: size = 2 ") || strings.Contains(got, "intervals [3]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"world\"") {
		t.Errorf("not renumbered:\n%s", got)
	}
}

func TestDeletingTheLastIntervalThePreviousOneTakesTheEnd(t *testing.T) {
	got := mustPatch(t, gridSample, del(1, 3), Edit{Item: 1, Index: 2, T1: new(float64(2))})
	file, err := Parse(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	iv := file.Tiers[0].Intervals
	if len(iv) != 2 || iv[1].Text != "hello" || iv[1].T0 != 0.5 || iv[1].T1 != 2 {
		t.Errorf("%+v", iv)
	}
}

// The last block of the file has no header after it: it ends where the file does.
func TestDeletingTheLastIntervalOfTheLastTierAndTheLastPoint(t *testing.T) {
	got := mustPatch(t, gridSample, del(3, 2), Edit{Item: 3, Index: 1, T1: new(float64(2))})
	if want := strings.Replace(gridSample, "intervals: size = 2 \n        intervals [1]:\n            xmin = 0 \n            xmax = 1.25 \n            text = \"h ə l\" \n        intervals [2]:\n            xmin = 1.25 \n            xmax = 2 \n            text = \"w\" \n", "intervals: size = 1 \n        intervals [1]:\n            xmin = 0 \n            xmax = 2 \n            text = \"h ə l\" \n", 1); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	// a point tier at the very end of a file
	tail := gridSample[:strings.Index(gridSample, "    item [3]:")]
	got = mustPatch(t, tail, del(2, 2))
	if !strings.HasSuffix(got, "            mark = \"G\" \n") || !strings.Contains(got, "points: size = 1 ") {
		t.Errorf("%s", got)
	}
}

func TestDeletingNeighboursTogether(t *testing.T) {
	// 2 and 3 both: the first takes everything to the end
	got := mustPatch(t, gridSample, del(1, 2), del(1, 3), Edit{Item: 1, Index: 1, T1: new(float64(2))})
	file, err := Parse(strings.NewReader(got))
	if err != nil || len(file.Tiers[0].Intervals) != 1 || file.Tiers[0].Intervals[0].T1 != 2 {
		t.Errorf("%+v %v", file.Tiers[0], err)
	}
	// 1 and 2: the third takes everything from the start
	got = mustPatch(t, gridSample, del(1, 1), del(1, 2), Edit{Item: 1, Index: 3, T0: new(float64(0))})
	file, err = Parse(strings.NewReader(got))
	if err != nil || len(file.Tiers[0].Intervals) != 1 || file.Tiers[0].Intervals[0].Text != "world" || file.Tiers[0].Intervals[0].T0 != 0 {
		t.Errorf("%+v %v", file.Tiers[0], err)
	}
}

func TestADeletionThatLeavesAGapIsRefused(t *testing.T) {
	for name, edits := range map[string][]Edit{
		"middle, nothing closes it":                           {del(1, 2)},
		"middle, closes at a time the next does not start at": {del(1, 2), {Item: 1, Index: 1, T1: new(1.0)}},
		"first, nothing closes it":                            {del(1, 1)},
		"last, nothing closes it":                             {del(1, 3)},
		"last, closes short of the end":                       {del(1, 3), {Item: 1, Index: 2, T1: new(1.9)}},
	} {
		if _, err := Patch([]byte(gridSample), edits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Closing the gap at a different time than the deleted interval's end is a move of the boundary as well, and fine.
func TestADeletionCanMoveTheBoundaryItClosesAtToo(t *testing.T) {
	got := mustPatch(t, gridSample, del(1, 2), Edit{Item: 1, Index: 1, T1: new(1.0)}, Edit{Item: 1, Index: 3, T0: new(1.0)})
	file, err := Parse(strings.NewReader(got))
	if err != nil || len(file.Tiers[0].Intervals) != 2 || file.Tiers[0].Intervals[0].T1 != 1.0 || file.Tiers[0].Intervals[1].T0 != 1.0 {
		t.Errorf("%+v %v", file.Tiers[0], err)
	}
	// and the previous interval's end alone suffices when the next one already starts there
	if _, err := Patch([]byte(gridSample), []Edit{del(1, 2), {Item: 1, Index: 1, T1: new(1.25)}}); err != nil {
		t.Errorf("%v", err)
	}
}

func TestADeletionThatIsNonsenseIsRefused(t *testing.T) {
	for name, edits := range map[string][]Edit{
		"no such item":             {del(9, 1)},
		"no such interval":         {del(1, 4)},
		"index zero":               {del(1, 0)},
		"twice":                    {del(1, 2), del(1, 2), {Item: 1, Index: 1, T1: new(1.25)}, {Item: 1, Index: 3, T0: new(1.25)}},
		"and edited":               {del(1, 2), {Item: 1, Index: 2, Text: new("x")}},
		"and its time moved":       {del(1, 2), {Item: 1, Index: 2, T1: new(1.3)}},
		"with other fields":        {{Item: 1, Index: 2, Delete: true, Text: new("x")}},
		"a point with a time":      {{Item: 2, Index: 1, Delete: true, T: new(float64(1))}},
		"every interval of a tier": {del(3, 1), del(3, 2)},
		"every interval, three":    {del(1, 1), del(1, 2), del(1, 3)},
		"the object, not a tier":   {del(0, 1)},
	} {
		if _, err := Patch([]byte(gridSample), edits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDeletingAPointRemovesItAndNumbersTheRestDown(t *testing.T) {
	got := mustPatch(t, gridSample, del(2, 1))
	want := strings.Replace(gridSample, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:", "        points: size = 1 \n        points [1]:", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	got = mustPatch(t, gridSample, del(2, 2))
	file, err := Parse(strings.NewReader(got))
	if err != nil || len(file.PointTiers[0].Points) != 1 || file.PointTiers[0].Points[0].Text != "G" {
		t.Errorf("%+v %v", file.PointTiers[0], err)
	}
	// both: an empty point tier is allowed
	got = mustPatch(t, gridSample, del(2, 1), del(2, 2))
	file, err = Parse(strings.NewReader(got))
	if err != nil || len(file.PointTiers[0].Points) != 0 || !strings.Contains(got, "points: size = 0 ") {
		t.Errorf("%+v %v\n%s", file.PointTiers[0], err, got)
	}
}

func TestDeletionsWithOtherEditsInTheSameAndOtherTiers(t *testing.T) {
	got := mustPatch(t, gridSample,
		del(1, 1), Edit{Item: 1, Index: 2, T0: new(float64(0))}, Edit{Item: 1, Index: 3, Text: new("WORLD")},
		del(2, 2), Edit{Item: 2, Index: 1, T: new(0.8)},
		Edit{Item: 3, Index: 1, Text: new("x")}, Edit{Item: 3, Index: 1, T1: new(1.3)}, Edit{Item: 3, Index: 2, T0: new(1.3)})
	file, err := Parse(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if iv := file.Tiers[0].Intervals; len(iv) != 2 || iv[0].Text != "hello" || iv[1].Text != "WORLD" {
		t.Errorf("words: %+v", iv)
	}
	if pts := file.PointTiers[0].Points; len(pts) != 1 || pts[0].T != 0.8 {
		t.Errorf("LM: %+v", pts)
	}
	if iv := file.Tiers[1].Intervals; len(iv) != 2 || iv[0].Text != "x" || iv[0].T1 != 1.3 {
		t.Errorf("phones: %+v", iv)
	}
}

func TestDeletionKeepsLineEndingsAndEncoding(t *testing.T) {
	edits := []Edit{del(1, 2), {Item: 1, Index: 1, T1: new(1.25)}, {Item: 1, Index: 3, T0: new(1.25)}}
	base, err := Patch([]byte(gridSample), edits)
	if err != nil {
		t.Fatal(err)
	}
	crlf, err := Patch([]byte(strings.ReplaceAll(gridSample, "\n", "\r\n")), edits)
	if err != nil || string(crlf) != strings.ReplaceAll(string(base), "\n", "\r\n") {
		t.Errorf("crlf: %v\n%q", err, crlf)
	}
	for name, enc := range map[string]bool{"utf16le": false, "utf16be": true} {
		got, err := Patch(utf16bytes(gridSample, enc), edits)
		if err != nil || !bytes.Equal(got, utf16bytes(string(base), enc)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	bom, err := Patch(append([]byte{0xEF, 0xBB, 0xBF}, gridSample...), edits)
	if err != nil || !bytes.Equal(bom, append([]byte{0xEF, 0xBB, 0xBF}, base...)) {
		t.Errorf("utf8 bom: %v", err)
	}
}

func TestADeletedLabelThatLooksLikeStructureIsNotStructure(t *testing.T) {
	grid := strings.Replace(gridSample, `text = "hello" `, "text = \"a\nintervals [9]:\nxmin = 0 \nb\" ", 1)
	got := mustPatch(t, grid, del(1, 2), Edit{Item: 1, Index: 1, T1: new(1.25)}, Edit{Item: 1, Index: 3, T0: new(1.25)})
	file, err := Parse(strings.NewReader(got))
	if err != nil || len(file.Tiers[0].Intervals) != 2 || strings.Contains(got, "intervals [9]") {
		t.Errorf("%v\n%s", err, got)
	}
}

func TestAFileWithoutASizeLineCannotHaveAnythingDeleted(t *testing.T) {
	grid := strings.Replace(gridSample, "        points: size = 2 \n", "", 1)
	if _, err := Patch([]byte(grid), []Edit{del(2, 1)}); err == nil || !strings.Contains(err.Error(), "size") {
		t.Errorf("%v", err)
	}
}

// With a corpus on this machine: in every interval tier, deleting an interval (closing the gap) and in every point tier
// deleting a point gives a file that reads, with one fewer, and with every other tier as it was.
func TestRealCorpusFilesTakeADeletion(t *testing.T) {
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
		for _, tr := range before.Tiers {
			if len(tr.Intervals) < 2 {
				continue
			}
			// the middle one goes (the first, if there are only two); the one before it takes its end
			k := len(tr.Intervals) / 2
			var edits []Edit
			if k >= 1 {
				edits = []Edit{del(tr.Item, k+1), {Item: tr.Item, Index: k, T1: new(tr.Intervals[k].T1)}}
			}
			got, err := Patch(raw, edits)
			if err != nil {
				t.Errorf("%s tier %d: %v", p, tr.Item, err)
				continue
			}
			after, err := Parse(bytes.NewReader(got))
			if err != nil || len(after.Tiers) != len(before.Tiers) {
				t.Errorf("%s tier %d: does not read back: %v", p, tr.Item, err)
				continue
			}
			for i := range before.Tiers {
				if before.Tiers[i].Item == tr.Item {
					if len(after.Tiers[i].Intervals) != len(tr.Intervals)-1 {
						t.Errorf("%s tier %d: %d intervals, want %d", p, tr.Item, len(after.Tiers[i].Intervals), len(tr.Intervals)-1)
					}
				} else if !sameIntervals(before.Tiers[i], after.Tiers[i]) {
					t.Errorf("%s: tier %d changed when tier %d was edited", p, before.Tiers[i].Item, tr.Item)
				}
			}
			done++
		}
		for _, pt := range before.PointTiers {
			if len(pt.Points) == 0 {
				continue
			}
			got, err := Patch(raw, []Edit{del(pt.Item, 1)})
			if err != nil {
				t.Errorf("%s point tier %d: %v", p, pt.Item, err)
				continue
			}
			after, err := Parse(bytes.NewReader(got))
			if err != nil {
				t.Errorf("%s point tier %d: %v", p, pt.Item, err)
				continue
			}
			for i := range before.PointTiers {
				if before.PointTiers[i].Item == pt.Item && len(after.PointTiers[i].Points) != len(pt.Points)-1 {
					t.Errorf("%s point tier %d: %d points, want %d", p, pt.Item, len(after.PointTiers[i].Points), len(pt.Points)-1)
				}
			}
			done++
		}
	}
	t.Logf("%d deletions over %d files", done, len(files))
}

// Some corpus files have a point tier whose points are not all in order (a point 1 ms before the one before it).
// Editing such a tier is not refused for that, but a point moved out of order, or out of the file, still is.
func TestAPointTierThatWasOutOfOrderCanBeEditedButNotMadeWorse(t *testing.T) {
	grid := strings.Replace(gridSample, "number = 1.5 ", "number = 0.7 ", 1) // points: 0.75, 0.7
	if _, err := Patch([]byte(grid), []Edit{{Item: 2, Index: 1, Text: new("x")}}); err != nil {
		t.Errorf("a label beside the disorder: %v", err)
	}
	if _, err := Patch([]byte(grid), []Edit{del(2, 1)}); err != nil {
		t.Errorf("a deletion beside the disorder: %v", err)
	}
	outside := strings.Replace(gridSample, "number = 1.5 ", "number = 2.5 ", 1) // a point past the file's end
	if _, err := Patch([]byte(outside), []Edit{{Item: 2, Index: 1, Text: new("x")}}); err != nil {
		t.Errorf("a label beside a point that was already outside the file: %v", err)
	}
	if _, err := Patch([]byte(grid), []Edit{{Item: 2, Index: 2, T: new(0.6)}}); err == nil {
		t.Error("a point moved to a time that is not after the one before was accepted")
	}
	if _, err := Patch([]byte(gridSample), []Edit{{Item: 2, Index: 1, T: new(1.6)}}); err == nil {
		t.Error("a point moved past the next was accepted")
	}
	if _, err := Patch([]byte(gridSample), []Edit{{Item: 2, Index: 1, T: new(2.5)}}); err == nil {
		t.Error("a point moved outside the file was accepted")
	}
	if _, err := Patch([]byte(gridSample), []Edit{{Item: 2, Index: 2, T: new(1.6)}}); err != nil {
		t.Errorf("a point moved within its neighbours: %v", err)
	}
}

func TestADeleteIsSavedThroughSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.TextGrid")
	if err := os.WriteFile(path, []byte(gridSample), 0o644); err != nil {
		t.Fatal(err)
	}
	var edits []Edit
	if err := json.Unmarshal([]byte(`[{"item":1,"index":2,"delete":true},{"item":1,"index":1,"t1_s":1.25}]`), &edits); err != nil {
		t.Fatal(err)
	}
	if !edits[0].Delete || edits[1].Delete {
		t.Fatalf("%+v", edits)
	}
	res, err := Save(path, edits, Copy)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(res.Path)
	file, err := Parse(bytes.NewReader(got))
	if err != nil || len(file.Tiers[0].Intervals) != 2 {
		t.Errorf("%+v %v", file.Tiers[0], err)
	}
	if orig, _ := os.ReadFile(path); string(orig) != gridSample {
		t.Error("the original changed")
	}
	// refused: nothing is written
	if _, err := Save(path, []Edit{{Item: 1, Index: 2, Delete: true}}, Copy); err == nil {
		t.Error("a deletion that leaves a gap was saved")
	}
}
