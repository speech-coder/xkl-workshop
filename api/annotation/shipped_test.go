package annotation

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/speech-coder/xkl-workshop/api/schemas"
)

func shipped(t *testing.T) map[string]Shipped {
	t.Helper()
	list, err := ShippedSchemas()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]Shipped{}
	for _, s := range list {
		m[s.Schema.ShortName] = s
	}
	return m
}

func lanes(s *Schema) []string {
	var out []string
	for _, l := range s.Lanes {
		out = append(out, l.Kind+":"+l.Name)
	}
	return out
}

func TestFourSchemasShip(t *testing.T) {
	list, err := ShippedSchemas()
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	ids := map[string]bool{}
	for _, s := range list {
		files = append(files, s.File)
		if ids[*s.Schema.ID] {
			t.Errorf("%s: its id is another schema's", s.File)
		}
		ids[*s.Schema.ID] = true
		if s.Schema.ShortName+".yaml" != s.File {
			t.Errorf("%s: its short name is %q", s.File, s.Schema.ShortName)
		}
		if !strings.Contains(string(s.Text), "# ") {
			t.Errorf("%s: no comments", s.File)
		}
	}
	if strings.Join(files, ",") != "buckeye.yaml,default.yaml,lamit.yaml,timit.yaml" {
		t.Fatalf("the shipped files are %v", files)
	}
}

func TestTheDefaultHasWordsPhonemesAndLandmarks(t *testing.T) {
	d := shipped(t)["default"].Schema
	if got := strings.Join(lanes(d), ","); got != "interval:words,interval:phonemes,point:landmarks" {
		t.Fatalf("%s", got)
	}
	r, err := (Rules{}).With(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Nests) != 1 || r.Nests[0].Parent != "words" || r.Nests[0].Child != "phonemes" || len(r.Contains) != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestLaMITHasTheTenLanesOfItsRichestFileInItsOrder(t *testing.T) {
	l := shipped(t)["lamit"].Schema
	want := "interval:words,interval:LEXI phoneme,point:LM,point:LmMods,point:VG Place,point:VGMods,point:pred_cplace,point:pred_nasal,point:pred_glottal,point:comments"
	if got := strings.Join(lanes(l), ","); got != want {
		t.Fatalf("%s", got)
	}
	if l.ExportTag != "LEXI_LMm_VGm_C_N_G" {
		t.Errorf("export tag %q", l.ExportTag)
	}
	mods := map[string]string{}
	for _, x := range l.Lanes {
		if x.Role == "modification" {
			mods[x.Name] = x.Modifies
		}
	}
	if mods["LmMods"] != "LM" || mods["VGMods"] != "VG Place" || len(mods) != 2 {
		t.Errorf("modification lanes %v", mods)
	}
}

func TestTIMITAndBuckeyeHaveTheLanesTheConverterWrites(t *testing.T) {
	if got := strings.Join(lanes(shipped(t)["timit"].Schema), ","); got != "interval:text,interval:words,interval:words 2,interval:phones" {
		t.Errorf("timit: %s", got)
	}
	b := shipped(t)["buckeye"].Schema
	if got := strings.Join(lanes(b), ","); got != "interval:words,interval:canonical,interval:realized,interval:pos,interval:phones,point:events" {
		t.Errorf("buckeye: %s", got)
	}
	if len(b.Siblings) != 1 || strings.Join(b.Siblings[0], ",") != "words,canonical,realized,pos" {
		t.Errorf("siblings %v", b.Siblings)
	}
}

func TestEveryShippedSchemaLayersOverTheBuiltInRules(t *testing.T) {
	base, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range shipped(t) {
		if _, err := base.With(s.Schema); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What xkl-schemas tests with Zod and Ajv, run here through the Go validator the gateway uses: the same YAML, as JSON,
// against the same JSON Schema. Both halves must hold, or the two languages read the type differently.
func TestEveryShippedSchemaValidatesAgainstThePublishedJSONSchema(t *testing.T) {
	reg := schemas.Builtin()
	for name, s := range shipped(t) {
		var tree any
		if err := yaml.Unmarshal(s.Text, &tree); err != nil {
			t.Fatal(err)
		}
		doc, err := json.Marshal(tree)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, problems := reg.Validate(doc); len(problems) > 0 {
			t.Errorf("%s: %+v", name, problems)
		}
	}
}

func TestBothSpellingsOfTheFormatAreRead(t *testing.T) {
	for _, head := range []string{"schema: 1\n", "schema: xkl.annotation-schema-file/1\n"} {
		s, err := Parse([]byte(head+"same_instant_ms: 3\n"), "f")
		if err != nil || s.Version != Version {
			t.Errorf("%q: %v", head, err)
		}
	}
	for head, want := range map[string]string{
		"schema: xkl.annotation-schema-file/2\n": "xkl.annotation-schema-file/1",
		"schema: yes\n":                          "or the number 1",
		"schema: [1]\n":                          "or the number 1",
		"schema: 2\n":                            "this version reads 1",
	} {
		if _, err := Parse([]byte(head), "f"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want it to say %q", head, err, want)
		}
	}
}

func TestWhatALaneSetMustBe(t *testing.T) {
	head := "schema: xkl.annotation-schema-file/1\n"
	for name, c := range map[string]struct{ yaml, want string }{
		"a repeated name":         {"lanes:\n  - {name: a, kind: interval}\n  - {name: a, kind: point}\n", "unique"},
		"no name":                 {"lanes:\n  - {name: ' ', kind: interval}\n", "lanes[0].name"},
		"a kind of its own":       {"lanes:\n  - {name: a, kind: span}\n", "lanes[0].kind"},
		"a role of its own":       {"lanes:\n  - {name: a, kind: point, role: guess}\n", "lanes[0].role"},
		"modifies nothing":        {"lanes:\n  - {name: a, kind: point, modifies: b}\n", "not another lane"},
		"modifies itself":         {"lanes:\n  - {name: a, kind: point, modifies: a}\n", "not another lane"},
		"a modification of none":  {"lanes:\n  - {name: a, kind: point, role: modification}\n", "which lane it modifies"},
		"an id that is not v7":    {"id: 5b3f1c2e-1d4a-4f6b-9c8d-0123456789ab\n", "UUIDv7"},
		"a revision of 0":         {"revision: 0\n", "revisions are from 1"},
		"a short name with space": {"short_name: my schema\n", "short_name"},
		"an export tag with /":    {"export_tag: a/b\n", "export_tag"},
		"an unknown lane key":     {"lanes:\n  - {name: a, kind: point, colour: red}\n", "colour"},
	} {
		if _, err := Parse([]byte(head+c.yaml), "f.yaml"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to say %q", name, err, c.want)
		}
	}
	ok := head + "id: 0190a1c2-5b3e-7000-8000-0000000000d9\nrevision: 2\nshort_name: x\nexport_tag: A_b\nlanes:\n  - {name: a, kind: interval}\n  - {name: m, kind: point, role: modification, modifies: a}\n"
	if _, err := Parse([]byte(ok), "f.yaml"); err != nil {
		t.Errorf("a good lane set: %v", err)
	}
}

// The Go reader and the published JSON Schema must agree on what a file is. xkl-schemas keeps JSON fixtures for the type
// (JSON is YAML), each marked valid or invalid: this reader must give the same verdict on every one.
func TestTheReaderAgreesWithTheFixturesOfTheJSONSchema(t *testing.T) {
	raw, err := os.ReadFile("../schemas/fixtures/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest []struct {
		File   string `json:"file"`
		Schema string `json:"schema"`
		Valid  bool   `json:"valid"`
		Why    string `json:"why"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range manifest {
		if m.Schema != FormatName {
			continue
		}
		n++
		doc, err := os.ReadFile("../schemas/fixtures/" + m.File)
		if err != nil {
			t.Fatal(err)
		}
		_, perr := Parse(doc, m.File)
		switch {
		case m.Valid && perr != nil:
			t.Errorf("%s (%s) is valid by the JSON Schema and this reader refuses it: %v", m.File, m.Why, perr)
		case !m.Valid && perr == nil && !strings.Contains(m.File, "wrong-format"):
			t.Errorf("%s (%s) is invalid by the JSON Schema and this reader accepts it", m.File, m.Why)
		}
	}
	if n < 15 {
		t.Fatalf("only %d fixtures of the type: the gate cannot run", n)
	}
}

func TestWhatTheJSONSchemaLimitsTheReaderLimitsToo(t *testing.T) {
	head := "schema: xkl.annotation-schema-file/1\n"
	long := func(n int) string { return strings.Repeat("x", n) }
	for name, c := range map[string]string{
		"a name of 201":              "name: " + long(201) + "\n",
		"a description of 2001":      "description: " + long(2001) + "\n",
		"a lane name of 201":         "lanes:\n  - {name: " + long(201) + ", kind: point}\n",
		"a lane description of 501":  "lanes:\n  - {name: a, kind: point, description: " + long(501) + "}\n",
		"a revision past 2^53":       "revision: 9007199254740992\n",
		"a name that is empty":       "name: ''\n",
		"a role that is empty":       "lanes:\n  - {name: a, kind: point, role: ''}\n",
		"a modifies that is empty":   "lanes:\n  - {name: a, kind: point, modifies: ''}\n",
		"a short name that is empty": "short_name: ''\n",
	} {
		if _, err := Parse([]byte(head+c), "f.yaml"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, c := range map[string]string{
		"a name of 200":           "name: " + long(200) + "\n",
		"a description of 2000":   "description: " + long(2000) + "\n",
		"an empty description":    "description: ''\n",
		"an upper-case UUIDv7 id": "id: 0190A1C2-5B3E-7000-8000-0000000000D2\n",
		"a revision of 2^53 - 1":  "revision: 9007199254740991\n",
	} {
		if _, err := Parse([]byte(head+c), "f.yaml"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPickIsInTheSchemasOrderAndSaysTheFirstUnknownLaneAsked(t *testing.T) {
	l := shipped(t)["lamit"].Schema
	got, err := l.Pick([]string{"LM", "words"})
	if err != nil || len(got) != 2 || got[0].Name != "words" || got[1].Name != "LM" {
		t.Fatalf("%+v %v", got, err)
	}
	for range 20 { // the same words every time, not whichever a map yields first
		if _, err := l.Pick([]string{"words", "zzz", "yyy"}); err == nil || !strings.Contains(err.Error(), `"zzz"`) {
			t.Fatalf("%v", err)
		}
	}
	if all, err := l.Pick(nil); err != nil || len(all) != len(l.Lanes) {
		t.Fatalf("no names is every lane: %d %v", len(all), err)
	}
	if _, err := l.Pick([]string{"words", "words"}); err == nil {
		t.Fatal("a lane named twice")
	}
}

func TestAUsersFileWithAShippedIdReplacesIt(t *testing.T) {
	dir := t.TempDir()
	lamit := shipped(t)["lamit"]
	edited, err := ApplyEdit(lamit.Text, Edit{Op: "set_parent", Lane: "LM", Parent: "words"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/lamit.yaml", edited, 0o644); err != nil {
		t.Fatal(err)
	}
	mine := "schema: xkl.annotation-schema-file/1\nid: 0190a1c2-5b3e-7000-8000-0000000000e1\nshort_name: mine\nlanes:\n  - {name: a, kind: interval}\n"
	if err := os.WriteFile(dir+"/mine.yaml", []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/broken.yaml", []byte("schema: 1\nnotakey: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/fragment.yaml", []byte("schema: 1\nsame_instant_ms: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, problems := AvailableSchemas(dir)
	var names []string
	src := map[string]string{}
	for _, a := range got {
		names = append(names, a.File)
		src[a.File] = a.Source
	}
	if strings.Join(names, ",") != "buckeye.yaml,default.yaml,lamit.yaml,mine.yaml,timit.yaml" {
		t.Fatalf("%v", names)
	}
	if src["lamit.yaml"] != "user" || src["mine.yaml"] != "user" || src["timit.yaml"] != "shipped" {
		t.Fatalf("%v", src)
	}
	for _, a := range got {
		if a.File == "lamit.yaml" && (len(a.Schema.Nests) != 2 || a.Path != dir+"/lamit.yaml" || a.Hash != TextHash(edited)) {
			t.Fatalf("%+v", a.Schema.Nests)
		}
	}
	// the two that cannot be used are said, not skipped in silence
	if len(problems) != 2 {
		t.Fatalf("%v", problems)
	}
	if p := fmt.Sprint(problems); !strings.Contains(p, "broken.yaml") || !strings.Contains(p, "fragment.yaml") {
		t.Fatalf("%v", problems)
	}
	// no folder: just the shipped
	none, p2 := AvailableSchemas(dir + "/nope")
	if len(none) != 4 || len(p2) != 0 {
		t.Fatalf("%d %v", len(none), p2)
	}
}
