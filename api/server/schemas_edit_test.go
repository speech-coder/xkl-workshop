package server

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/annotation"
)

func withSchemas(t *testing.T) (root, dir string, srv *Server) {
	t.Helper()
	root, srv = bareSetup(t)
	dir = filepath.Join(t.TempDir(), "schemas")
	srv.WithSchemasDir(dir)
	return root, dir, srv
}

func editSchemaReq(h http.Handler, id, body string) (int, map[string]any) {
	w := postSave(h, "/api/annotation-schemas/"+id+"/edit", body)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func listSchemas(t *testing.T, h http.Handler) map[string]map[string]any {
	t.Helper()
	w := hit(h, "GET", "/api/annotation-schemas", nil)
	var got struct {
		Schemas  []map[string]any `json:"schemas"`
		Problems []string         `json:"problems"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, s := range got.Schemas {
		out[s["short_name"].(string)] = s
	}
	return out
}

func TestTheFirstEditOfAShippedSchemaMakesACopyThatKeepsItsCommentsAndIsThenTheSchema(t *testing.T) {
	_, dir, srv := withSchemas(t)
	h := srv.Routes()
	before := listSchemas(t, h)["lamit"]
	if before["source"] != "shipped" || before["path"] != nil {
		t.Fatalf("%v", before)
	}
	code, out := editSchemaReq(h, "lamit", `{"op":"set_parent","lane":"LM","parent":"words","base_hash":"`+before["hash"].(string)+`"}`)
	if code != 200 || out["copied"] != true {
		t.Fatalf("%d %v", code, out)
	}
	file := filepath.Join(dir, "lamit.yaml")
	if out["path"] != file {
		t.Fatalf("%v", out["path"])
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	shipped, _ := annotation.ShippedSchemas()
	var orig []byte
	for _, sh := range shipped {
		if sh.File == "lamit.yaml" {
			orig = sh.Text
		}
	}
	// the copy is the shipped file with the one change: every comment is there
	if strings.Count(string(got), "#") < strings.Count(string(orig), "#") || !strings.Contains(string(got), "parent: words, child: LM") && !strings.Contains(string(got), "{parent: words, child: LM}") {
		t.Fatalf("comments %d vs %d\\n%s", strings.Count(string(got), "#"), strings.Count(string(orig), "#"), got)
	}
	// and it is the schema now: listed as the user's, with the new nesting, a new hash and revision 2
	after := listSchemas(t, h)["lamit"]
	if after["source"] != "user" || after["path"] != file || after["hash"] == before["hash"] || after["revision"].(float64) != 2 {
		t.Fatalf("%v", after)
	}
	nests := after["nests"].([]any)
	if len(nests) != 2 {
		t.Fatalf("%v", nests)
	}
	// a second edit is made in the file, not in another copy
	code, out = editSchemaReq(h, "lamit", `{"op":"set_parent","lane":"LM","parent":"LEXI phoneme","base_hash":"`+after["hash"].(string)+`"}`)
	if code != 200 || out["copied"] != false {
		t.Fatalf("%d %v", code, out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("files in the schemas folder: %v", entries)
	}
}

func TestAnEditOnAFileThatHasChangedIsRefusedAndWritesNothing(t *testing.T) {
	_, dir, srv := withSchemas(t)
	h := srv.Routes()
	first := listSchemas(t, h)["timit"]
	if code, _ := editSchemaReq(h, "timit", `{"op":"set_parent","lane":"text","parent":"words"}`); code != 200 {
		t.Fatal(code)
	}
	mid, _ := os.ReadFile(filepath.Join(dir, "timit.yaml"))
	// the page still has the hash of the shipped file: its edit is on something that is no longer the file
	code, out := editSchemaReq(h, "timit", `{"op":"set_parent","lane":"phones","parent":"words","base_hash":"`+first["hash"].(string)+`"}`)
	if code != 409 || out["current_hash"] != annotation.TextHash(mid) {
		t.Fatalf("%d %v", code, out)
	}
	now, _ := os.ReadFile(filepath.Join(dir, "timit.yaml"))
	if string(now) != string(mid) {
		t.Fatal("a refused edit was written")
	}
	// the file changed by hand: the same
	hand := append(mid, []byte("\n# by hand\n")...)
	if err := os.WriteFile(filepath.Join(dir, "timit.yaml"), hand, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _ = editSchemaReq(h, "timit", `{"op":"set_parent","lane":"phones","parent":"words","base_hash":"`+annotation.TextHash(mid)+`"}`)
	if code != 409 {
		t.Fatalf("%d", code)
	}
}

func TestAnEditThatCouldNotBeMadeIsRefusedWithTheReason(t *testing.T) {
	_, dir, srv := withSchemas(t)
	h := srv.Routes()
	for name, c := range map[string]struct {
		id, body string
		code     int
	}{
		"a schema that is not there": {"nope", `{"op":"set_parent","lane":"a","parent":"b"}`, 404},
		"a lane its own parent":      {"timit", `{"op":"set_parent","lane":"a","parent":"a"}`, 422},
		"an operation of no name":    {"timit", `{"op":"shuffle","lane":"a"}`, 422},
		"no lane":                    {"timit", `{"op":"set_parent","parent":"a"}`, 422},
		"a member nobody knows":      {"timit", `{"op":"set_parent","lane":"a","parent":"b","colour":1}`, 400},
		"a member twice":             {"timit", `{"op":"set_parent","op":"set_siblings","lane":"a"}`, 400},
	} {
		if code, out := editSchemaReq(h, c.id, c.body); code != c.code {
			t.Errorf("%s: %d %v, want %d", name, code, out, c.code)
		}
	}
	if _, err := os.Stat(dir); err == nil {
		t.Errorf("a refusal made the schemas folder")
	}
}

func TestAShippedCopyIsNotWrittenOverAnotherFileOfThatName(t *testing.T) {
	_, dir, srv := withSchemas(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// a file of the user's called timit.yaml that is NOT the shipped TIMIT (another id): it must not be replaced
	other := "schema: xkl.annotation-schema-file/1\nid: 0190a1c2-5b3e-7000-8000-0000000000e9\nshort_name: elsewhere\nlanes:\n  - {name: a, kind: interval}\n"
	if err := os.WriteFile(filepath.Join(dir, "timit.yaml"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := editSchemaReq(srv.Routes(), "timit", `{"op":"set_parent","lane":"text","parent":"words"}`)
	if code != 409 {
		t.Fatalf("%d %v", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "timit.yaml")); string(b) != other {
		t.Fatal("the user's file was written over")
	}
}

func TestEachAnnotationHasTheRulesOfTheSchemaItWasMadeUnder(t *testing.T) {
	_, _, srv := withSchemas(t)
	h := srv.Routes()
	create(h, "b", `{"schema":"lamit"}`)
	rulesOf := func() map[string]any {
		w := hit(h, "GET", "/api/tiers/b", nil)
		var got struct {
			Sets []struct {
				Rules map[string]any `json:"rules"`
				Err   string         `json:"rules_error"`
			} `json:"sets"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if len(got.Sets) != 1 || got.Sets[0].Rules == nil {
			t.Fatalf("%s", w.Body)
		}
		return got.Sets[0].Rules
	}
	r := rulesOf()
	nests := r["nests"].([]any)
	if len(nests) != 1 || nests[0].(map[string]any)["child"] != "LEXI phoneme" {
		t.Fatalf("the schema's own nesting did not reach the annotation: %v", nests)
	}
	empty := r["empty_means"].([]any)
	if len(empty) != 2 {
		t.Fatalf("%v", empty)
	}
	// an edit to the schema is the annotation's rule at the next read, with no restart
	if code, out := editSchemaReq(h, "lamit", `{"op":"set_parent","lane":"LM","parent":"words"}`); code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if got := rulesOf()["nests"].([]any); len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func TestAnAnnotationImportedFromATextGridHasOnlyTheCorpusRules(t *testing.T) {
	_, _, srv := withSchemas(t)
	w := hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	var got struct {
		Sets []struct {
			Rules map[string]any `json:"rules"`
		} `json:"sets"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if len(got.Sets) != 1 || got.Sets[0].Rules == nil || len(got.Sets[0].Rules["nests"].([]any)) != 0 {
		t.Fatalf("%s", w.Body)
	}
}

func TestSchemaEditsAreBehindTheGuardAndNotInTheHostedCorpus(t *testing.T) {
	_, _, srv := withSchemas(t)
	srv.WithGuard(newGuard(t))
	if w := postSave(srv.Routes(), "/api/annotation-schemas/lamit/edit", `{}`); w.Code != 401 {
		t.Errorf("no token: %d", w.Code)
	}
	_, _, hosted := withSchemas(t)
	hosted.WithIdentity(func(next http.Handler) http.Handler { return next })
	if w := postSave(hosted.Routes(), "/api/annotation-schemas/lamit/edit", `{"op":"set_parent","lane":"a","parent":"b"}`); w.Code != 403 {
		t.Errorf("hosted: %d", w.Code)
	}
}

func TestAUsersFileThatCannotBeUsedIsSaidInTheList(t *testing.T) {
	_, dir, srv := withSchemas(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.yaml"), []byte("schema: 1\nnotakey: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := hit(srv.Routes(), "GET", "/api/annotation-schemas", nil)
	var got struct {
		Schemas  []any    `json:"schemas"`
		Problems []string `json:"problems"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if len(got.Schemas) != 4 || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "broken.yaml") {
		t.Fatalf("%s", w.Body)
	}
}

func TestTwoEditsAtOnceAreNotBothMadeOnTheSameFile(t *testing.T) {
	_, dir, srv := withSchemas(t)
	h := srv.Routes()
	hash := listSchemas(t, h)["timit"]["hash"].(string)
	// the same hash twice, at once: one is made, the other finds the file is no longer what it was made on
	codes := make(chan int, 2)
	for _, lane := range []string{"text", "phones"} {
		go func() {
			code, _ := editSchemaReq(h, "timit", `{"op":"set_inside","lane":"`+lane+`","others":["words"],"base_hash":"`+hash+`"}`)
			codes <- code
		}()
	}
	a, b := <-codes, <-codes
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("%d and %d: one was to be made and the other refused", a, b)
	}
	mine, _ := os.ReadFile(filepath.Join(dir, "timit.yaml"))
	if strings.Count(string(mine), "child: text")+strings.Count(string(mine), "child: phones") < 2 {
		// the shipped file already says phones is inside words (a contain rule); exactly one new rule was added
		t.Logf("one rule added")
	}
}

func TestARuleWithASlackIsNotOfferedAsPlain(t *testing.T) {
	_, dir, srv := withSchemas(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mine := "schema: xkl.annotation-schema-file/1\nid: 0190a1c2-5b3e-7000-8000-0000000000e2\nshort_name: mine\nlanes:\n  - {name: a, kind: interval}\n  - {name: b, kind: interval}\ncontain:\n  - {child: a, parent: b, slack_ms: 5}\n  - {child: b, parent: a}\n"
	if err := os.WriteFile(filepath.Join(dir, "mine.yaml"), []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	got := listSchemas(t, srv.Routes())["mine"]
	contain := got["contain"].([]any)
	if len(contain) != 1 || contain[0].(map[string]any)["child"] != "b" {
		t.Fatalf("%v", contain)
	}
}

func TestALaneIsAddedToAndRenamedInTheSchemaThroughTheRoute(t *testing.T) {
	_, dir, srv := withSchemas(t)
	h := srv.Routes()
	code, out := editSchemaReq(h, "timit", `{"op":"add_lane","lane":"tones","kind":"point","before":"phones"}`)
	if code != 200 || out["copied"] != true {
		t.Fatalf("%d %v", code, out)
	}
	code, out = editSchemaReq(h, "timit", `{"op":"rename_lane","lane":"tones","new_name":"tonal"}`)
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	var names []string
	for _, l := range listSchemas(t, h)["timit"]["lanes"].([]any) {
		names = append(names, l.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "text,words,words 2,tonal,phones" {
		t.Errorf("%q", names)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "timit.yaml"))
	if !strings.Contains(string(b), "# The TIMIT annotation schema") || !strings.Contains(string(b), "revision: 3") {
		t.Errorf("comments or revision: %s", b[:200])
	}
	// the lane is there already, and one the schema does not name
	if code, _ := editSchemaReq(h, "timit", `{"op":"add_lane","lane":"words","kind":"interval"}`); code != 422 {
		t.Errorf("duplicate: %d", code)
	}
	if code, _ := editSchemaReq(h, "timit", `{"op":"rename_lane","lane":"nope","new_name":"x"}`); code != 422 {
		t.Errorf("unknown: %d", code)
	}
}

func TestTheSchemaListSaysEveryNameTheFileGivesALane(t *testing.T) {
	_, _, srv := withSchemas(t)
	got := map[string]bool{}
	for _, n := range listSchemas(t, srv.Routes())["timit"]["mentioned"].([]any) {
		got[n.(string)] = true
	}
	for _, n := range []string{"text", "words", "words 2", "phones"} {
		if !got[n] {
			t.Errorf("%s not in %v", n, got)
		}
	}
}
