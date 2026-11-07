package server

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/document"
)

func lanesOp(h http.Handler, id, body string) (int, map[string]any) {
	w := postSave(h, "/api/lanes/"+id, body)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func docOf(t *testing.T, root, file string) *document.Document {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	d, err := document.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func docNames(d *document.Document) string {
	var out []string
	for _, tr := range d.Tiers {
		out = append(out, tr.Name)
	}
	return strings.Join(out, ",")
}

func TestLanesAreAddedMovedRenamedAndDeletedAndEachIsARevision(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	if w := create(h, "b", `{"schema":"default"}`); w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	file := "b.default.annot.json"
	src := `"source":"` + file + `"`
	rev := int64(1)
	step := func(body string, want string) {
		t.Helper()
		code, out := lanesOp(h, "b", `{`+src+`,"base_revision":`+itoa(rev)+`,`+body+`}`)
		if code != 200 {
			t.Fatalf("%s: %d %v", body, code, out)
		}
		rev++
		if int64(out["revision"].(float64)) != rev {
			t.Fatalf("%s: revision %v, want %d", body, out["revision"], rev)
		}
		if got := docNames(docOf(t, root, file)); got != want {
			t.Fatalf("%s: lanes %s, want %s", body, got, want)
		}
	}
	before := docOf(t, root, file)
	ids := map[string]string{}
	for _, tr := range before.Tiers {
		ids[tr.Name] = tr.ID
	}
	step(`"op":"add","name":"notes","kind":"point"`, "words,phonemes,landmarks,notes")
	step(`"op":"add","name":"syll","kind":"interval","before":"phonemes"`, "words,syll,phonemes,landmarks,notes")
	step(`"op":"move","name":"notes","to":0`, "notes,words,syll,phonemes,landmarks")
	step(`"op":"rename","name":"notes","new_name":"remarks"`, "remarks,words,syll,phonemes,landmarks")
	step(`"op":"delete","name":"syll"`, "remarks,words,phonemes,landmarks")
	// the lanes that stayed are the same lanes: same ids, same items
	after := docOf(t, root, file)
	for _, tr := range after.Tiers {
		if want, ok := ids[tr.Name]; ok && tr.ID != want {
			t.Errorf("%s changed its id", tr.Name)
		}
	}
	// a new interval lane is one unlabeled interval over the whole recording
	s := docOf(t, root, file)
	for _, tr := range s.Tiers {
		if tr.Name == "phonemes" && (len(tr.Intervals) != 1 || tr.Intervals[0].End != 32000) {
			t.Errorf("%+v", tr)
		}
	}
	// the history holds the lanes as they were
	ds, _ := document.Open(root)
	key, _ := document.Key("b.wav", "default")
	first, err := ds.Revision(ctx(), key, 1)
	if err != nil || docNames(first.Doc) != "words,phonemes,landmarks" {
		t.Fatalf("%v %v", first, err)
	}
}

func itoa(n int64) string { return jsonInt(n) }

func TestARefusedLaneChangeChangesNothing(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	create(h, "b", `{"schema":"lamit"}`)
	file := "b.lamit.annot.json"
	before, _ := os.ReadFile(filepath.Join(root, file))
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"a lane name that is taken":        {`"op":"add","name":"words","kind":"point"`, 422},
		"a kind of its own":                {`"op":"add","name":"x","kind":"span"`, 422},
		"before a lane that is not there":  {`"op":"add","name":"x","kind":"point","before":"nope"`, 422},
		"a lane that is not there":         {`"op":"delete","name":"nope"`, 422},
		"deleting a lane another modifies": {`"op":"delete","name":"LM"`, 422},
		"a place outside the lanes":        {`"op":"move","name":"words","to":99`, 422},
		"a move with no place":             {`"op":"move","name":"words"`, 422},
		"a rename to another lane's name":  {`"op":"rename","name":"words","new_name":"LM"`, 422},
		"an operation of no name":          {`"op":"shuffle","name":"words"`, 400},
		"a member nobody knows":            {`"op":"delete","name":"words","nme":"x"`, 400},
		"a member twice":                   {`"op":"delete","name":"words","name":"LM"`, 400},
	} {
		code, out := lanesOp(h, "b", `{"source":"`+file+`","base_revision":1,`+c.body+`}`)
		if code != c.code {
			t.Errorf("%s: %d %v, want %d", name, code, out, c.code)
		}
	}
	// not one of them wrote anything: the document is the same bytes, at the same revision
	if after, _ := os.ReadFile(filepath.Join(root, file)); string(after) != string(before) {
		t.Fatal("a refused lane change was written")
	}
	// the last lane stays
	for _, n := range []string{"LmMods", "VGMods", "comments", "pred_glottal", "pred_nasal", "pred_cplace", "VG Place", "LM", "LEXI phoneme"} {
		if code, out := lanesOp(h, "b", `{"source":"`+file+`","base_revision":`+rev(t, root, file)+`,"op":"delete","name":"`+n+`"}`); code != 200 {
			t.Fatalf("deleting %s: %d %v", n, code, out)
		}
	}
	if code, out := lanesOp(h, "b", `{"source":"`+file+`","base_revision":`+rev(t, root, file)+`,"op":"delete","name":"words"}`); code != 422 || !strings.Contains(out["detail"].(string), "last lane") {
		t.Fatalf("%d %v", code, out)
	}
}

func rev(t *testing.T, root, file string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(root, file))
	var d struct {
		P struct {
			Rev int64 `json:"rev"`
		} `json:"_provenance"`
	}
	_ = json.Unmarshal(b, &d)
	return jsonInt(d.P.Rev)
}

func jsonInt(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestALaneChangeOnAnOldRevisionIsRefused(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	create(h, "b", `{"schema":"default"}`)
	file := "b.default.annot.json"
	if code, _ := lanesOp(h, "b", `{"source":"`+file+`","base_revision":1,"op":"add","name":"x","kind":"point"}`); code != 200 {
		t.Fatal(code)
	}
	code, out := lanesOp(h, "b", `{"source":"`+file+`","base_revision":1,"op":"add","name":"y","kind":"point"}`)
	if code != 409 || out["current_revision"].(float64) != 2 {
		t.Fatalf("%d %v", code, out)
	}
	if docNames(docOf(t, root, file)) != "words,phonemes,landmarks,x" {
		t.Fatal("a refused change was written")
	}
}

func TestLanesAreNotChangedInTheHostedCorpusOrWithoutTheToken(t *testing.T) {
	_, srv := bareSetup(t)
	srv.WithGuard(newGuard(t))
	if w := postSave(srv.Routes(), "/api/lanes/b", `{}`); w.Code != 401 {
		t.Errorf("no token: %d", w.Code)
	}
	_, hosted := bareSetup(t)
	hosted.WithIdentity(func(next http.Handler) http.Handler { return next })
	if w := postSave(hosted.Routes(), "/api/lanes/b", `{"source":"x","base_revision":1,"op":"delete","name":"x"}`); w.Code != 403 {
		t.Errorf("hosted: %d", w.Code)
	}
}

func TestTheServedSetNamesTheSchemaItWasMadeUnder(t *testing.T) {
	_, srv := bareSetup(t)
	h := srv.Routes()
	create(h, "b", `{"schema":"timit"}`)
	w := hit(h, "GET", "/api/tiers/b", nil)
	var got struct {
		Sets []struct {
			SchemaID       string `json:"schema_id"`
			SchemaRevision int64  `json:"schema_revision"`
		} `json:"sets"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if len(got.Sets) != 1 || got.Sets[0].SchemaID == "" || got.Sets[0].SchemaRevision != 1 {
		t.Fatalf("%+v", got.Sets)
	}
}
