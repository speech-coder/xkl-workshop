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

// The LM tier of gridSample (item 2): 0.75 "G", 1.5 "V". Its file is 2 s long.

func ins(item int, t float64, text string) Edit {
	return Edit{Item: item, Insert: true, T: new(t), Text: new(text)}
}

func lm(t *testing.T, got string) []Point {
	t.Helper()
	file, err := Parse(strings.NewReader(got))
	if err != nil {
		t.Fatalf("does not read back: %v\n%s", err, got)
	}
	return file.PointTiers[0].Points
}

func marks(pts []Point) string {
	var out []string
	for _, p := range pts {
		out = append(out, p.Text)
	}
	return strings.Join(out, ",")
}

func TestInsertingBetweenTwoPointsWritesTheBlockInTheFilesOwnLayout(t *testing.T) {
	got := mustPatch(t, gridSample, ins(2, 1.0, "X"))
	want := strings.Replace(gridSample, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1.5 \n            mark = \"V\" \n",
		"        points: size = 3 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1 \n            mark = \"X\" \n        points [3]:\n            number = 1.5 \n            mark = \"V\" \n", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInsertingBeforeTheFirstAfterTheLastAndSeveralInOrder(t *testing.T) {
	got := mustPatch(t, gridSample, ins(2, 1.9, "Z"), ins(2, 0.1, "A"), ins(2, 1.0, "X"), ins(2, 1.2, "Y"))
	pts := lm(t, got)
	if marks(pts) != "A,G,X,Y,V,Z" {
		t.Errorf("%s", marks(pts))
	}
	for i := 1; i < len(pts); i++ {
		if !(pts[i].T > pts[i-1].T) {
			t.Errorf("not in order: %+v", pts)
		}
	}
	if !strings.Contains(got, "points: size = 6 ") || !strings.Contains(got, "points [6]:") {
		t.Errorf("not numbered:\n%s", got)
	}
	// the other tiers are the file's own
	if !strings.Contains(got, `text = "hello"`) || !strings.Contains(got, `text = "h ə l"`) {
		t.Error("another tier changed")
	}
}

func TestInsertAmongOtherEditsOfTheSameTier(t *testing.T) {
	// a neighbour moved past the new point, in the same save: the new point goes by where the neighbour will be
	got := mustPatch(t, gridSample, ins(2, 1.0, "X"), Edit{Item: 2, Index: 1, T: new(1.2)})
	if marks(lm(t, got)) != "X,G,V" {
		t.Errorf("%s", marks(lm(t, got)))
	}
	// the point it would follow is deleted
	got = mustPatch(t, gridSample, ins(2, 1.0, "X"), Edit{Item: 2, Index: 1, Delete: true})
	if marks(lm(t, got)) != "X,V" || !strings.Contains(got, "points: size = 2 ") {
		t.Errorf("%s\n%s", marks(lm(t, got)), got)
	}
	// the ones after it are deleted
	got = mustPatch(t, gridSample, ins(2, 1.0, "X"), Edit{Item: 2, Index: 2, Delete: true})
	if marks(lm(t, got)) != "G,X" {
		t.Errorf("%s", marks(lm(t, got)))
	}
	// everything deleted, one inserted
	got = mustPatch(t, gridSample, ins(2, 1.0, "X"), Edit{Item: 2, Index: 1, Delete: true}, Edit{Item: 2, Index: 2, Delete: true})
	if marks(lm(t, got)) != "X" || !strings.Contains(got, "points: size = 1 ") {
		t.Errorf("%s\n%s", marks(lm(t, got)), got)
	}
	// a label and a time changed beside it
	got = mustPatch(t, gridSample, ins(2, 1.0, "X"), Edit{Item: 2, Index: 2, Text: new("Vv")}, Edit{Item: 2, Index: 1, T: new(0.8)})
	if marks(lm(t, got)) != "G,X,Vv" || lm(t, got)[0].T != 0.8 {
		t.Errorf("%+v", lm(t, got))
	}
	// and an interval tier edited in the same save
	got = mustPatch(t, gridSample, ins(2, 1.0, "X"), Edit{Item: 1, Index: 2, Text: new("hullo")})
	if !strings.Contains(got, `text = "hullo"`) || marks(lm(t, got)) != "G,X,V" {
		t.Error("the two edits did not both happen")
	}
}

func TestInsertingIntoATierWithNoPoints(t *testing.T) {
	empty := strings.Replace(gridSample, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1.5 \n            mark = \"V\" \n", "        points: size = 0 \n", 1)
	got := mustPatch(t, empty, ins(2, 1.0, "X"), ins(2, 0.5, "W"))
	want := strings.Replace(empty, "        points: size = 0 \n", "        points: size = 2 \n        points [1]:\n            number = 0.5 \n            mark = \"W\" \n        points [2]:\n            number = 1 \n            mark = \"X\" \n", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if marks(lm(t, got)) != "W,X" {
		t.Error("does not read back")
	}
	// and the same file with CRLF line ends
	crlf := mustPatch(t, strings.ReplaceAll(empty, "\n", "\r\n"), ins(2, 1.0, "X"), ins(2, 0.5, "W"))
	if crlf != strings.ReplaceAll(want, "\n", "\r\n") {
		t.Errorf("crlf:\n%q", crlf)
	}
}

func TestInsertAtTheEndOfAFileWithNoFinalLineEnd(t *testing.T) {
	tail := strings.TrimSuffix(gridSample[:strings.Index(gridSample, "    item [3]:")], "\n")
	got := mustPatch(t, tail, ins(2, 1.9, "Z"))
	if marks(lm(t, got)) != "G,V,Z" || strings.HasSuffix(got, "\n") {
		t.Errorf("%q", got[len(got)-80:])
	}
	// and an empty last tier without one
	emptyTail := strings.Replace(tail, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1.5 \n            mark = \"V\"", "        points: size = 0", 1)
	got = mustPatch(t, emptyTail, ins(2, 1.0, "X"))
	if marks(lm(t, got)) != "X" {
		t.Errorf("%q", got)
	}
}

func TestInsertKeepsEncodingAndLineEndings(t *testing.T) {
	edits := []Edit{ins(2, 1.0, "X")}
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
	// an IPA mark with quotes
	got := mustPatch(t, gridSample, ins(2, 1.0, `b̥ "x"`))
	if lm(t, got)[1].Text != `b̥ "x"` {
		t.Errorf("%+v", lm(t, got))
	}
}

func TestAnInsertThatMakesNoSenseIsRefused(t *testing.T) {
	for name, edits := range map[string][]Edit{
		"where a point is":            {ins(2, 0.75, "X")},
		"where a point will be":       {ins(2, 1.2, "X"), {Item: 2, Index: 1, T: new(1.2)}},
		"twice at one time":           {ins(2, 1.0, "X"), ins(2, 1.0, "Y")},
		"in an interval tier":         {ins(1, 1.0, "X")},
		"in no tier":                  {ins(9, 1.0, "X")},
		"without a time":              {{Item: 2, Insert: true, Text: new("X")}},
		"without a mark":              {{Item: 2, Insert: true, T: new(float64(1))}},
		"with an index":               {{Item: 2, Index: 1, Insert: true, T: new(float64(1)), Text: new("X")}},
		"with t0":                     {{Item: 2, Insert: true, T: new(float64(1)), Text: new("X"), T0: new(float64(0))}},
		"and delete":                  {{Item: 2, Insert: true, Delete: true, T: new(float64(1)), Text: new("X")}},
		"before the file":             {ins(2, -0.5, "X")},
		"after the file":              {ins(2, 2.5, "X")},
		"a label of two lines":        {ins(2, 1.0, "a\nb")},
		"a time that is not a number": {{Item: 2, Insert: true, T: new(float64(0)) /* replaced below */, Text: new("X")}},
	} {
		if name == "a time that is not a number" {
			nan := 0.0
			nan = nan / nan
			edits = []Edit{{Item: 2, Insert: true, T: &nan, Text: new("X")}}
		}
		if _, err := Patch([]byte(gridSample), edits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAPointTierThatWasOutOfOrderTakesAnInsertButNotOneOutOfOrder(t *testing.T) {
	grid := strings.Replace(gridSample, "number = 1.5 ", "number = 0.7 ", 1) // 0.75, 0.7: not in order in the file
	if _, err := Patch([]byte(grid), []Edit{ins(2, 1.0, "X")}); err != nil {
		t.Errorf("an insert beside the disorder: %v", err)
	}
}

func TestInsertedAndSavedThroughSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.TextGrid")
	if err := os.WriteFile(path, []byte(gridSample), 0o644); err != nil {
		t.Fatal(err)
	}
	var edits []Edit
	if err := json.Unmarshal([]byte(`[{"item":2,"insert":true,"t_s":1.0,"text":"X"}]`), &edits); err != nil {
		t.Fatal(err)
	}
	if !edits[0].Insert || edits[0].Index != 0 {
		t.Fatalf("%+v", edits)
	}
	res, err := Save(path, edits, Copy)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(res.Path)
	if marks(lm(t, string(got))) != "G,X,V" {
		t.Errorf("%s", got)
	}
}

// With a corpus on this machine: a point inserted between the first two points of every point tier that has two
// at different times (or at the middle of the file, for the others) reads back with one more, in order, and every
// other tier is as it was.
func TestRealCorpusFilesTakeAnInsert(t *testing.T) {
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
		for i, pt := range before.PointTiers {
			at := (before.XMin + before.XMax) / 2
			if len(pt.Points) >= 2 && pt.Points[0].T < pt.Points[1].T {
				at = (pt.Points[0].T + pt.Points[1].T) / 2
			} else if len(pt.Points) > 0 {
				continue
			}
			got, err := Patch(raw, []Edit{ins(pt.Item, at, "NEW")})
			if err != nil {
				t.Errorf("%s point tier %d: %v", p, pt.Item, err)
				continue
			}
			after, err := Parse(bytes.NewReader(got))
			if err != nil || len(after.PointTiers[i].Points) != len(pt.Points)+1 {
				t.Errorf("%s point tier %d: does not read back one more: %v", p, pt.Item, err)
				continue
			}
			found := false
			for _, q := range after.PointTiers[i].Points {
				found = found || (q.T == at && q.Text == "NEW")
			}
			if !found {
				t.Errorf("%s point tier %d: the new point is not there", p, pt.Item)
			}
			for j := range before.Tiers {
				if !sameIntervals(before.Tiers[j], after.Tiers[j]) {
					t.Errorf("%s: an interval tier changed", p)
				}
			}
			for j := range before.PointTiers {
				if j != i && !reflect.DeepEqual(before.PointTiers[j], after.PointTiers[j]) {
					t.Errorf("%s: point tier %d changed when point tier %d was edited", p, before.PointTiers[j].Item, pt.Item)
				}
			}
			done++
		}
	}
	t.Logf("%d insertions over %d files", done, len(files))
}

func TestInsertWhereADeletedPointWasAndAfterAPointThatIsGone(t *testing.T) {
	// replacing a point by a new one at the same time
	got := mustPatch(t, gridSample, Edit{Item: 2, Index: 1, Delete: true}, ins(2, 0.75, "X"))
	if marks(lm(t, got)) != "X,V" || lm(t, got)[0].T != 0.75 {
		t.Errorf("%+v", lm(t, got))
	}
	// the points before it are gone, and it is placed by those that are left
	got = mustPatch(t, gridSample, Edit{Item: 2, Index: 1, Delete: true}, Edit{Item: 2, Index: 2, Delete: true}, ins(2, 1.7, "X"), ins(2, 0.2, "W"))
	if marks(lm(t, got)) != "W,X" {
		t.Errorf("%s", marks(lm(t, got)))
	}
}

func TestInsertIntoAnEmptyLastTierWithoutAFinalLineEndKeepsCRLF(t *testing.T) {
	tail := strings.TrimSuffix(gridSample[:strings.Index(gridSample, "    item [3]:")], "\n")
	emptyTail := strings.Replace(tail, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1.5 \n            mark = \"V\"", "        points: size = 0", 1)
	crlf := strings.ReplaceAll(emptyTail, "\n", "\r\n")
	got := mustPatch(t, crlf, ins(2, 1.0, "X"))
	if strings.Count(got, "\n") != strings.Count(got, "\r\n") {
		t.Errorf("a line end that is not CRLF:\n%q", got)
	}
	if marks(lm(t, got)) != "X" {
		t.Errorf("%q", got)
	}
	// a one-line-ending file the other way stays LF
	if g := mustPatch(t, emptyTail, ins(2, 1.0, "X")); strings.Contains(g, "\r") {
		t.Errorf("CR in an LF file: %q", g)
	}
}

func TestInsertIntoAnEmptyLastTierWithoutAFinalLineEndAndBeforeTheOnlyPoint(t *testing.T) {
	tail := strings.TrimSuffix(gridSample[:strings.Index(gridSample, "    item [3]:")], "\n")
	emptyTail := strings.Replace(tail, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1.5 \n            mark = \"V\"", "        points: size = 0", 1)
	got := mustPatch(t, emptyTail, ins(2, 1.0, "X"))
	want := emptyTail[:strings.LastIndex(emptyTail, "        points: size = 0")] + "        points: size = 1 \n        points [1]:\n            number = 1 \n            mark = \"X\" "
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
	// the only point is the last line of the file, with no line end: a new one before it starts a line of its own
	one := strings.Replace(tail, "        points: size = 2 \n        points [1]:\n            number = 0.75 \n            mark = \"G\" \n        points [2]:\n            number = 1.5 \n            mark = \"V\"", "        points: size = 1 \n        points [1]:\n            number = 1.5 \n            mark = \"V\"", 1)
	got = mustPatch(t, one, ins(2, 0.5, "X"))
	if marks(lm(t, got)) != "X,V" || !strings.Contains(got, "            mark = \"X\" \n        points [2]:") {
		t.Errorf("%q", got)
	}
}

func TestInsertLeavesAnotherPointTierAlone(t *testing.T) {
	two := strings.Replace(gridSample, "size = 3 \nitem []:", "size = 4 \nitem []:", 1) + "    item [4]:\n        class = \"TextTier\" \n        name = \"MORE\" \n        xmin = 0 \n        xmax = 2 \n        points: size = 1 \n        points [1]:\n            number = 1.1 \n            mark = \"M\" \n"
	before, err := Parse(strings.NewReader(two))
	if err != nil || len(before.PointTiers) != 2 {
		t.Fatalf("%v %d", err, len(before.PointTiers))
	}
	got := mustPatch(t, two, ins(2, 1.0, "X"))
	after, err := Parse(strings.NewReader(got))
	if err != nil || len(after.PointTiers[0].Points) != 3 || !reflect.DeepEqual(before.PointTiers[1], after.PointTiers[1]) {
		t.Errorf("%+v %v", after.PointTiers, err)
	}
	// and the other way round: inserting into the last tier leaves the first
	got = mustPatch(t, two, ins(4, 0.4, "N"))
	after, _ = Parse(strings.NewReader(got))
	if len(after.PointTiers[1].Points) != 2 || !reflect.DeepEqual(before.PointTiers[0], after.PointTiers[0]) {
		t.Errorf("%+v", after.PointTiers)
	}
}
