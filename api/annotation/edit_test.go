package annotation

import (
	"os"
	"strings"
	"testing"
)

func lamitText(t *testing.T) []byte {
	t.Helper()
	return shipped(t)["lamit"].Text
}

func comments(text []byte) []string {
	var out []string
	for l := range strings.SplitSeq(string(text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

// the lines of a file that are not about the key an edit touched
func without(text []byte, key string) []string {
	lines := strings.Split(string(text), "\n")
	var out []string
	skip := false
	for _, l := range lines {
		if strings.HasPrefix(l, key+":") {
			skip = true
			continue
		}
		if skip && (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "-")) {
			continue
		}
		skip = false
		out = append(out, l)
	}
	return out
}

func TestAnEditKeepsEveryCommentAndEveryOtherLine(t *testing.T) {
	for _, name := range []string{"lamit", "timit", "buckeye", "default"} {
		text := shipped(t)[name].Text
		for _, e := range []Edit{
			{Op: "set_parent", Lane: "comments", Parent: "words"},
			{Op: "set_inside", Lane: "comments", Others: []string{"words"}},
			{Op: "set_siblings", Lane: "comments", Others: []string{"words"}},
		} {
			out, err := ApplyEdit(text, e)
			if err != nil {
				t.Fatalf("%s %s: %v", name, e.Op, err)
			}
			// every comment line is still there, in the same order (the new key's own, added if it had none, is extra)
			before, after := comments(text), comments(out)
			j := 0
			for _, c := range after {
				if j < len(before) && c == before[j] {
					j++
				}
			}
			if j != len(before) {
				t.Errorf("%s %s: a comment was lost or moved", name, e.Op)
			}
			// and every line that is not about the key changed is byte for byte as it was (the revision line aside)
			key := map[string]string{"set_parent": "nests", "set_inside": "contain", "set_siblings": "siblings"}[e.Op]
			a, b := without(text, key), without(out, key)
			for i := range a {
				if i < len(b) && a[i] != b[i] && !strings.HasPrefix(a[i], "revision:") {
					t.Errorf("%s %s: line %d changed: %q became %q", name, e.Op, i, a[i], b[i])
					break
				}
			}
			if _, err := Parse(out, name); err != nil {
				t.Errorf("%s %s: the result is not a schema: %v", name, e.Op, err)
			}
		}
	}
}

func TestSetParentNestsTheLaneAndReplacesWhatItHad(t *testing.T) {
	out, err := ApplyEdit(lamitText(t), Edit{Op: "set_parent", Lane: "LM", Parent: "words"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Parse(out, "x")
	if len(s.Nests) != 2 || s.Nests[0].Child != "LEXI phoneme" || s.Nests[1] != (Nest{Parent: "words", Child: "LM"}) {
		t.Fatalf("%+v", s.Nests)
	}
	// again with another parent: replaced, not added
	out, err = ApplyEdit(out, Edit{Op: "set_parent", Lane: "LM", Parent: "LEXI phoneme"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if len(s.Nests) != 2 || s.Nests[1] != (Nest{Parent: "LEXI phoneme", Child: "LM"}) {
		t.Fatalf("%+v", s.Nests)
	}
	// and none: gone
	out, err = ApplyEdit(out, Edit{Op: "set_parent", Lane: "LM"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if len(s.Nests) != 1 || s.Nests[0].Child != "LEXI phoneme" {
		t.Fatalf("%+v", s.Nests)
	}
	// the existing entry is still written as it was
	if !strings.Contains(string(out), "- parent: words\n    child: LEXI phoneme") {
		t.Errorf("the entry that stayed was rewritten:\n%s", out)
	}
}

func TestSetInsideAndSiblings(t *testing.T) {
	text := shipped(t)["buckeye"].Text
	out, err := ApplyEdit(text, Edit{Op: "set_inside", Lane: "events", Others: []string{"words", "phones"}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Parse(out, "x")
	if len(s.Contain) != 2 || s.Contain[0] != (Contain{Child: "events", Parent: "words"}) || s.Contain[1].Parent != "phones" {
		t.Fatalf("%+v", s.Contain)
	}
	// siblings: join the group that has one of the others
	out, err = ApplyEdit(text, Edit{Op: "set_siblings", Lane: "phones", Others: []string{"pos"}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if len(s.Siblings) != 1 || strings.Join(s.Siblings[0], ",") != "words,canonical,realized,pos,phones" {
		t.Fatalf("%v", s.Siblings)
	}
	// leave: the group is a lane smaller; one left with a single lane is gone
	out, err = ApplyEdit(out, Edit{Op: "set_siblings", Lane: "phones"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if len(s.Siblings) != 1 || strings.Join(s.Siblings[0], ",") != "words,canonical,realized,pos" {
		t.Fatalf("%v", s.Siblings)
	}
	two := []byte("schema: 1\nsiblings:\n  - [a, b]\n")
	out, _ = ApplyEdit(two, Edit{Op: "set_siblings", Lane: "a"})
	s, _ = Parse(out, "x")
	if len(s.Siblings) != 0 {
		t.Fatalf("%v", s.Siblings)
	}
}

func TestTheRevisionRisesByOne(t *testing.T) {
	out, _ := ApplyEdit(lamitText(t), Edit{Op: "set_parent", Lane: "LM", Parent: "words"})
	s, _ := Parse(out, "x")
	if *s.Revision != 2 {
		t.Fatalf("%d", *s.Revision)
	}
	// a file with no revision gets one after its schema line
	out, err := ApplyEdit([]byte("schema: 1\nname: x\n"), Edit{Op: "set_parent", Lane: "a", Parent: "b"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if s.Revision == nil || *s.Revision != 2 {
		t.Fatalf("%s", out)
	}
}

func TestAKeyThatIsNotThereIsAddedAndALayoutThatIsNotBlockStyleIsRead(t *testing.T) {
	out, err := ApplyEdit([]byte("# mine\nschema: 1\nnests: [{parent: a, child: b}]\nsame_instant_ms: 3\n"), Edit{Op: "set_parent", Lane: "c", Parent: "a"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Parse(out, "x")
	if len(s.Nests) != 2 || *s.SameInstantMs != 3 || !strings.HasPrefix(string(out), "# mine\n") {
		t.Fatalf("%+v\n%s", s.Nests, out)
	}
	out, err = ApplyEdit([]byte("schema: 1\n"), Edit{Op: "set_inside", Lane: "c", Others: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if len(s.Contain) != 1 {
		t.Fatalf("%s", out)
	}
	// names that need quoting are quoted
	out, err = ApplyEdit([]byte("schema: 1\n"), Edit{Op: "set_parent", Lane: "words 2: x", Parent: "# odd"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = Parse(out, "x")
	if len(s.Nests) != 1 || s.Nests[0].Child != "words 2: x" || s.Nests[0].Parent != "# odd" {
		t.Fatalf("%+v\n%s", s.Nests, out)
	}
}

func TestAnEditRefusesWhatItCannotMake(t *testing.T) {
	for name, e := range map[string]Edit{
		"no lane":                 {Op: "set_parent", Parent: "a"},
		"a lane its own parent":   {Op: "set_parent", Lane: "a", Parent: "a"},
		"a lane inside itself":    {Op: "set_inside", Lane: "a", Others: []string{"a"}},
		"an empty relation":       {Op: "set_siblings", Lane: "a", Others: []string{""}},
		"an operation of no name": {Op: "shuffle", Lane: "a"},
	} {
		if _, err := ApplyEdit([]byte("schema: 1\n"), e); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := ApplyEdit([]byte("schema: 1\nnests: yes\n"), Edit{Op: "set_parent", Lane: "a", Parent: "b"}); err == nil {
		t.Error("a nests that is not a list was accepted")
	}
	if _, err := ApplyEdit([]byte("schema: [\n"), Edit{Op: "set_parent", Lane: "a", Parent: "b"}); err == nil {
		t.Error("a file that does not parse was edited")
	}
}

func TestOtherLayoutsOfAListAreEditedToo(t *testing.T) {
	for name, text := range map[string]string{
		"a block list with the dashes at column 0": "schema: 1\nnests:\n- parent: a\n  child: b\nsame_instant_ms: 3\n",
		"a flow list over several lines":           "schema: 1\nnests: [\n  {parent: a, child: b},\n  {parent: c, child: d}\n]\nsame_instant_ms: 3\n",
		"a flow list on one line":                  "schema: 1\nnests: [{parent: a, child: b}]\nsame_instant_ms: 3\n",
		"an empty list":                            "schema: 1\nnests: []\nsame_instant_ms: 3\n",
	} {
		out, err := ApplyEdit([]byte(text), Edit{Op: "set_parent", Lane: "x", Parent: "a"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		s, err := Parse(out, name)
		if err != nil {
			t.Errorf("%s: the result is not a schema: %v\n%s", name, err, out)
			continue
		}
		last := s.Nests[len(s.Nests)-1]
		if last != (Nest{Parent: "a", Child: "x"}) || *s.SameInstantMs != 3 {
			t.Errorf("%s: %+v", name, s.Nests)
		}
		if name != "an empty list" && len(s.Nests) < 2 {
			t.Errorf("%s: the entries that were there are gone: %+v", name, s.Nests)
		}
	}
}

func TestARuleWithASlackIsTheUsersOwnAndIsLeftAlone(t *testing.T) {
	text := []byte("schema: 1\ncontain:\n  # five milliseconds of slack\n  - {child: phones, parent: words, slack_ms: 5}\n  - {child: phones, parent: syll}\n")
	out, err := ApplyEdit(text, Edit{Op: "set_inside", Lane: "phones", Others: []string{"syll", "clauses"}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Parse(out, "x")
	if len(s.Contain) != 3 || *s.Contain[0].SlackMs != 5 || s.Contain[0].Parent != "words" {
		t.Fatalf("the rule with a slack was not left alone: %+v", s.Contain)
	}
	if !strings.Contains(string(out), "# five milliseconds of slack") || !strings.Contains(string(out), "{child: phones, parent: syll}") {
		t.Fatalf("a comment or an entry that stays was rewritten:\n%s", out)
	}
	if s.Contain[2].Parent != "clauses" {
		t.Fatalf("%+v", s.Contain)
	}
	// taking one away takes only the plain one
	out, _ = ApplyEdit(out, Edit{Op: "set_inside", Lane: "phones", Others: []string{"clauses"}})
	s, _ = Parse(out, "x")
	if len(s.Contain) != 2 || s.Contain[0].Parent != "words" || s.Contain[1].Parent != "clauses" {
		t.Fatalf("%+v", s.Contain)
	}
}

func TestAnEntryThatAlreadySaysSoIsNotRewritten(t *testing.T) {
	text := []byte("schema: 1\nnests:\n  # the words fill the phrases\n  - parent: words   # (as written)\n    child: phones\n")
	out, err := ApplyEdit(text, Edit{Op: "set_parent", Lane: "phones", Parent: "words"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "# the words fill the phrases") || !strings.Contains(string(out), "- parent: words   # (as written)") {
		t.Fatalf("%s", out)
	}
}

func TestSiblingsOfLanesInTwoGroupsAreOneGroupAfter(t *testing.T) {
	text := []byte("schema: 1\nsiblings:\n  - [a, b]\n  - [c, d]\n  - [e, f]\n")
	out, err := ApplyEdit(text, Edit{Op: "set_siblings", Lane: "x", Others: []string{"b", "c"}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Parse(out, "x")
	if len(s.Siblings) != 2 {
		t.Fatalf("%v", s.Siblings)
	}
	got := map[string]bool{}
	for _, n := range s.Siblings[0] {
		got[n] = true
	}
	for _, n := range []string{"a", "b", "c", "d", "x"} {
		if !got[n] {
			t.Fatalf("%v is missing %s", s.Siblings[0], n)
		}
	}
	if strings.Join(s.Siblings[1], ",") != "e,f" {
		t.Fatalf("the group that was not involved changed: %v", s.Siblings)
	}
	if !strings.Contains(string(out), "- [e, f]") {
		t.Fatalf("an untouched group was rewritten:\n%s", out)
	}
}

func TestACRLFFileComesBackWithCRLFAndTheRevisionIsRaisedWhereItIs(t *testing.T) {
	text := []byte("schema: 1\r\nrevision: 3  # was 3 before\r\nnests: []\r\n")
	out, err := ApplyEdit(text, Edit{Op: "set_parent", Lane: "a", Parent: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ReplaceAll(string(out), "\r\n", ""), "\n") {
		t.Fatalf("mixed line endings: %q", out)
	}
	if !strings.Contains(string(out), "revision: 4  # was 3 before") {
		t.Fatalf("%q", out)
	}
	for name, bad := range map[string]string{
		"a revision written as a string":  "schema: 1\nrevision: \"3\"\n",
		"a revision that is not a number": "schema: 1\nrevision: 3abc\n",
	} {
		if _, err := ApplyEdit([]byte(bad), Edit{Op: "set_parent", Lane: "a", Parent: "b"}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestTwoFilesOfTheSameIdAreSaidNotOneSilentlyDropped(t *testing.T) {
	dir := t.TempDir()
	lamit := shipped(t)["lamit"].Text
	for _, f := range []string{"lamit.yaml", "lamit-old.yaml"} {
		if err := os.WriteFile(dir+"/"+f, lamit, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, problems := AvailableSchemas(dir)
	n := 0
	for _, a := range got {
		if a.Schema.ShortName == "lamit" {
			n++
		}
	}
	if n != 1 || len(problems) != 1 || !strings.Contains(problems[0].Error(), "same id") {
		t.Fatalf("%d listed, problems %v", n, problems)
	}
}
