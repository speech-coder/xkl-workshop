package annotation

import (
	"slices"
	"strings"
	"testing"
)

func laneNames(t *testing.T, text []byte) []string {
	t.Helper()
	sc, err := Parse(text, "test")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range sc.Lanes {
		out = append(out, l.Name)
	}
	return out
}

func TestAddingALaneToEachShippedSchemaKeepsEveryCommentAndTheOtherLines(t *testing.T) {
	for name, sh := range shipped(t) {
		out, err := ApplyEdit(sh.Text, Edit{Op: "add_lane", Lane: "my notes", Kind: "point"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := append(laneNames(t, sh.Text), "my notes")
		if got := laneNames(t, out); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if !slices.Equal(comments(out), comments(sh.Text)) {
			t.Errorf("%s: the comments changed", name)
		}
		if !slices.Equal(without(out, "lanes"), without(sh.Text, "lanes")) && !strings.Contains(string(out), "revision:") {
			t.Errorf("%s: other lines changed", name)
		}
		sc, _ := Parse(out, "t")
		if last := sc.Lanes[len(sc.Lanes)-1]; last.Kind != "point" {
			t.Errorf("%s: kind %q", name, last.Kind)
		}
	}
}

func TestAddingALaneBeforeAnotherAndWhenThatOneIsNotThere(t *testing.T) {
	text := shipped(t)["timit"].Text
	out, err := ApplyEdit(text, Edit{Op: "add_lane", Lane: "tones", Kind: "interval", Before: "words 2"})
	if err != nil {
		t.Fatal(err)
	}
	if got := laneNames(t, out); !slices.Equal(got, []string{"text", "words", "tones", "words 2", "phones"}) {
		t.Errorf("%q", got)
	}
	out, err = ApplyEdit(text, Edit{Op: "add_lane", Lane: "tones", Kind: "interval", Before: "not a lane"})
	if err != nil {
		t.Fatal(err)
	}
	if got := laneNames(t, out); got[len(got)-1] != "tones" {
		t.Errorf("%q", got)
	}
}

func TestAddingALaneTheSchemaHasOrOfNoKindIsRefused(t *testing.T) {
	text := shipped(t)["timit"].Text
	if _, err := ApplyEdit(text, Edit{Op: "add_lane", Lane: "words", Kind: "interval"}); err == nil || !strings.Contains(err.Error(), "already has a lane") {
		t.Errorf("%v", err)
	}
	if _, err := ApplyEdit(text, Edit{Op: "add_lane", Lane: "x", Kind: "tier"}); err == nil {
		t.Error("kind")
	}
}

func TestAddingALaneRaisesTheRevisionAndNamesWithOddCharactersAreQuoted(t *testing.T) {
	text := shipped(t)["timit"].Text
	out, err := ApplyEdit(text, Edit{Op: "add_lane", Lane: "a: b #c", Kind: "interval"})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := Parse(text, "t")
	b, _ := Parse(out, "t")
	if *b.Revision != *a.Revision+1 {
		t.Errorf("%d %d", *a.Revision, *b.Revision)
	}
	if got := laneNames(t, out); got[len(got)-1] != "a: b #c" {
		t.Errorf("%q", got)
	}
}

const renameSample = `schema: 1
id: 0198a1b2-c3d4-7e5f-8a6b-7c8d9e0f1a2b
revision: 4
name: Demo
short_name: demo
# the lanes
lanes:
  - name: words   # the words
    kind: interval
  - name: "my lane"
    kind: point
    modifies: words
  - name: phonés
    kind: interval
nests:
  - {parent: words, child: phonés}
contain:
  - child: "my lane"
    parent: words
    slack_ms: 5
  - {child: 'my lane', parent: "[ix]*"}
siblings:
  - [words, phonés]
  - - "my lane"
    - other
empty_means:
  - {lane: words, means: silence}
overflow_lanes: '^(.*) [0-9]+$'
`

func TestARenameIsMadeEverywhereTheFileNamesTheLaneAndNowhereElse(t *testing.T) {
	out, err := ApplyEdit([]byte(renameSample), Edit{Op: "rename_lane", Lane: "words", NewName: "tokens"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(
		"name: words   # the words", "name: tokens   # the words",
		"modifies: words", "modifies: tokens",
		"{parent: words, child: phonés}", "{parent: tokens, child: phonés}",
		"    parent: words\n", "    parent: tokens\n",
		"[words, phonés]", "[tokens, phonés]",
		"{lane: words, means: silence}", "{lane: tokens, means: silence}",
		"revision: 4", "revision: 5",
	).Replace(renameSample)
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	// the pattern that only looks like the name is left
	if !strings.Contains(string(out), "'^(.*) [0-9]+$'") {
		t.Error("the overflow pattern was changed")
	}
}

func TestARenameKeepsQuotesAndNamesWithMarksAndQuotesTheNewNameWhenItNeedsIt(t *testing.T) {
	out, err := ApplyEdit([]byte(renameSample), Edit{Op: "rename_lane", Lane: "my lane", NewName: "my: lane"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{`- name: 'my: lane'`, `child: 'my: lane'`, `{child: 'my: lane', parent: "[ix]*"}`, `  - - 'my: lane'`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %s in\n%s", w, s)
		}
	}
	out, err = ApplyEdit([]byte(renameSample), Edit{Op: "rename_lane", Lane: "phonés", NewName: "phones"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "phonés") || strings.Count(string(out), "phones") != 3 {
		t.Errorf("%s", out)
	}
}

func TestARenameToAnotherLanesNameOrOfALaneTheFileDoesNotNameIsRefused(t *testing.T) {
	if _, err := ApplyEdit([]byte(renameSample), Edit{Op: "rename_lane", Lane: "words", NewName: "phonés"}); err == nil || !strings.Contains(err.Error(), "already has a lane") {
		t.Errorf("%v", err)
	}
	if _, err := ApplyEdit([]byte(renameSample), Edit{Op: "rename_lane", Lane: "nope", NewName: "x"}); err == nil || !strings.Contains(err.Error(), "does not name") {
		t.Errorf("%v", err)
	}
	if _, err := ApplyEdit([]byte(renameSample), Edit{Op: "rename_lane", Lane: "words", NewName: "words"}); err == nil {
		t.Error("same name")
	}
}

func TestARenameInEveryShippedSchemaChangesOnlyLinesThatHaveTheName(t *testing.T) {
	for name, sh := range shipped(t) {
		sc, _ := Parse(sh.Text, "t")
		lane := sc.Lanes[0].Name
		out, err := ApplyEdit(sh.Text, Edit{Op: "rename_lane", Lane: lane, NewName: "zz-renamed"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		a, b := strings.Split(string(sh.Text), "\n"), strings.Split(string(out), "\n")
		if len(a) != len(b) {
			t.Fatalf("%s: the number of lines changed", name)
		}
		for i := range a {
			if a[i] != b[i] && !strings.Contains(a[i], lane) && !strings.HasPrefix(a[i], "revision:") {
				t.Errorf("%s: line %d changed though it does not have the name: %q", name, i+1, a[i])
			}
		}
		if got := laneNames(t, out); got[0] != "zz-renamed" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestANameWithALineBreakOrSpacesAtItsEndsIsRefusedWithTheReason(t *testing.T) {
	text := shipped(t)["timit"].Text
	for _, n := range []string{"a\nb", " x", "x ", "  "} {
		if _, err := ApplyEdit(text, Edit{Op: "add_lane", Lane: n, Kind: "interval"}); err == nil || strings.Contains(err.Error(), "yaml") {
			t.Errorf("add %q: %v", n, err)
		}
		if _, err := ApplyEdit(text, Edit{Op: "rename_lane", Lane: "words", NewName: n}); err == nil || strings.Contains(err.Error(), "yaml") {
			t.Errorf("rename %q: %v", n, err)
		}
	}
}
