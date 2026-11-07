package server

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/annotation"
	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/praat"
	"github.com/speech-coder/xkl-workshop/api/schemas"
	"github.com/speech-coder/xkl-workshop/api/tiers"
)

// A recording with no annotation of any kind: 2 s at 16 kHz.
func bareSetup(t *testing.T) (root string, srv *Server) {
	t.Helper()
	root, srv = saveSetup(t)
	if err := os.WriteFile(filepath.Join(root, "b.wav"), wavOf(32000, 16000), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("annotator: A. Rossi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv.WithSettingsFile(cfg)
	return root, srv
}

func create(h http.Handler, id, body string) *httptest.ResponseRecorder {
	return postSave(h, "/api/annotations/"+id, body)
}

func getTiers(t *testing.T, h http.Handler, id string) reply {
	t.Helper()
	w := hit(h, "GET", "/api/tiers/"+id, nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got reply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestCreateAnnotationFromScratch is the proof of design 13 §6 Part A, run over every schema that ships: a recording with
// no annotation becomes one with exactly the schema's lanes. The lane lists come from the schema files, not from this
// test, so a fifth schema is a fifth run.
func TestCreateAnnotationFromScratch(t *testing.T) {
	shipped, err := annotation.ShippedSchemas()
	if err != nil || len(shipped) == 0 {
		t.Fatalf("%d shipped schemas: %v", len(shipped), err)
	}
	for _, sh := range shipped {
		t.Run(sh.Schema.ShortName, func(t *testing.T) {
			root, srv := bareSetup(t)
			h := srv.Routes()
			short := sh.Schema.ShortName
			w := create(h, "b", `{"schema":"`+short+`"}`)
			if w.Code != 201 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			// 1. the file is beside the audio, named for the variant, and a second one of that variant is refused and changes nothing
			file := filepath.Join(root, "b."+short+".annot.json")
			first, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if w2 := create(h, "b", `{"schema":"`+short+`"}`); w2.Code != 409 {
				t.Fatalf("a second one of the variant: %d %s", w2.Code, w2.Body)
			}
			if again, _ := os.ReadFile(file); string(again) != string(first) {
				t.Fatal("a refused creation changed the document")
			}
			// a different variant is allowed beside it: two annotations of one recording coexist
			if w3 := create(h, "b", `{"schema":"`+short+`","variant":"second"}`); w3.Code != 201 {
				t.Fatalf("another variant: %d %s", w3.Code, w3.Body)
			}
			// 2. it validates against the published JSON Schema, with the store's own provenance in it
			if _, problems := schemas.Builtin().Validate(first); len(problems) > 0 {
				t.Fatalf("the stored document: %+v", problems)
			}
			// 3. the lanes served are exactly the schema's, in order, with its kinds; an interval lane is one unlabeled
			// interval over the whole recording; a point lane has no points
			got := getTiers(t, h, "b")
			if len(got.Sets) != 2 {
				t.Fatalf("%d annotations, want the two variants", len(got.Sets))
			}
			var set = got.Sets[0]
			if set.Source != "b.second.annot.json" {
				set = got.Sets[1]
			}
			doc, err := document.Parse(first)
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Tiers) != len(sh.Schema.Lanes) {
				t.Fatalf("%d tiers, the schema has %d lanes", len(doc.Tiers), len(sh.Schema.Lanes))
			}
			for i, l := range sh.Schema.Lanes {
				tr := doc.Tiers[i]
				if tr.Name != l.Name || tr.Kind != l.Kind || tr.Role != l.Role {
					t.Errorf("lane %d is %s %q (%s), the schema says %s %q (%s)", i+1, tr.Kind, tr.Name, tr.Role, l.Kind, l.Name, l.Role)
				}
				if l.Kind == annotation.KindInterval {
					if len(tr.Intervals) != 1 || tr.Intervals[0].Start != 0 || tr.Intervals[0].End != 32000 || tr.Intervals[0].Label != "" {
						t.Errorf("%s: %+v", l.Name, tr.Intervals)
					}
				} else if len(tr.Points) != 0 {
					t.Errorf("%s has points", l.Name)
				}
				if l.Modifies != "" {
					var target string
					for _, o := range doc.Tiers {
						if o.ID == tr.ModifiesTierID {
							target = o.Name
						}
					}
					if target != l.Modifies {
						t.Errorf("%s modifies %q, the schema says %q", l.Name, target, l.Modifies)
					}
				}
			}
			// 4. the header says what it was made from, by whom, and for which recording
			if doc.AnnotationSchema == nil || doc.AnnotationSchema.ID != *sh.Schema.ID || doc.AnnotationSchema.Revision != int64(*sh.Schema.Revision) {
				t.Errorf("schema reference: %+v", doc.AnnotationSchema)
			}
			if doc.Variant == nil || doc.Variant.Label != short || !doc.Variant.Primary || doc.Annotator != "A. Rossi" {
				t.Errorf("header: %+v annotator %q", doc.Variant, doc.Annotator)
			}
			if doc.Recording.Name != "b" || doc.Recording.SampleRate != 16000 || doc.Recording.TotalSamples != 32000 {
				t.Errorf("recording: %+v", doc.Recording)
			}
			if set.Variant != "second" || len(set.Tiers) == 0 && len(sh.Schema.Lanes) > 0 && sh.Schema.Lanes[0].Kind == annotation.KindInterval {
				t.Errorf("served: %+v", set)
			}
			// 5. stored again unchanged it is the same document (write, read, write: no new revision)
			ds, _ := document.Open(root)
			key, _ := document.Key("b.wav", short)
			rd, err := ds.Get(ctx(), key)
			if err != nil {
				t.Fatal(err)
			}
			if res, err := ds.Write(ctx(), key, rd.Doc, rd.Rev, local, localClient); err != nil || !res.Unchanged {
				t.Fatalf("%+v %v", res, err)
			}
			// 6. exported as a TextGrid the existing reader reads: the same lanes in the same order
			out, err := praat.Export(doc)
			if err != nil {
				t.Fatal(err)
			}
			tg, err := tiers.Parse(strings.NewReader(string(out)))
			if err != nil {
				t.Fatal(err)
			}
			if len(tg.Tiers)+len(tg.PointTiers) != len(sh.Schema.Lanes) {
				t.Fatalf("the export has %d tiers", len(tg.Tiers)+len(tg.PointTiers))
			}
			// 7. and its file name is the corpus's own where the schema declares one, <recording>.<variant>.TextGrid otherwise
			want := "b." + short + ".TextGrid"
			if sh.Schema.ExportTag != "" {
				want = "b_" + sh.Schema.ExportTag + ".TextGrid"
			}
			if got := praat.ExportName(doc.Recording.Name, short, sh.Schema.ExportTag); got != want {
				t.Errorf("export name %q, want %q", got, want)
			}
		})
	}
}

func TestOnlyTheLanesPickedAreMade(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	// a subset, named in any order, comes out in the schema's order; the rules that name the others are inert
	w := create(h, "b", `{"schema":"lamit","lanes":["LEXI phoneme","words"]}`)
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(root, "b.lamit.annot.json"))
	doc, _ := document.Parse(b)
	if len(doc.Tiers) != 2 || doc.Tiers[0].Name != "words" || doc.Tiers[1].Name != "LEXI phoneme" {
		t.Fatalf("%+v", doc.Tiers)
	}
	got := getTiers(t, h, "b")
	if len(got.Sets) != 1 || len(got.Sets[0].Tiers) != 2 {
		t.Fatalf("%+v", got.Sets)
	}
	// a modification lane picked without the lane it modifies cannot be made: said, not guessed
	if w := create(h, "b", `{"schema":"lamit","variant":"m","lanes":["LmMods"]}`); w.Code != 422 || !strings.Contains(w.Body.String(), "not another lane") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(root, "b.m.annot.json")); err == nil {
		t.Fatal("a refused creation left a file")
	}
}

func TestCreationRefusesWhatItCannotDo(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	before := files(t, root)
	for name, c := range map[string]struct {
		id, body string
		code     int
	}{
		"a schema that does not ship":   {"b", `{"schema":"no-such"}`, 404},
		"no schema named":               {"b", `{}`, 404},
		"a lane the schema lacks":       {"b", `{"schema":"default","lanes":["words","nope"]}`, 400},
		"a lane named twice":            {"b", `{"schema":"default","lanes":["words","words"]}`, 400},
		"a variant with a space":        {"b", `{"schema":"default","variant":"my variant"}`, 400},
		"a recording that is not there": {"nothing", `{"schema":"default"}`, 404},
		"a member nobody knows":         {"b", `{"schema":"default","lanez":[]}`, 400},
		"a member twice":                {"b", `{"schema":"default","schema":"lamit"}`, 400},
		"junk after the value":          {"b", `{"schema":"default"} junk`, 400},
	} {
		if w := create(h, c.id, c.body); w.Code != c.code {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, c.code)
		}
	}
	// the schema can be named by its id as well
	list := hit(h, "GET", "/api/annotation-schemas", nil)
	var sch struct {
		Schemas []struct {
			ID        string `json:"id"`
			ShortName string `json:"short_name"`
		} `json:"schemas"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &sch)
	if shipped, _ := annotation.ShippedSchemas(); len(sch.Schemas) != len(shipped) || len(shipped) == 0 {
		t.Fatalf("%d schemas listed, %d ship", len(sch.Schemas), len(shipped))
	}
	if after := files(t, root); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("a refusal wrote: %v", after)
	}
	if w := create(h, "b", `{"schema":"`+sch.Schemas[0].ID+`","variant":"byid"}`); w.Code != 201 {
		t.Errorf("by id: %d %s", w.Code, w.Body)
	}
}

func TestOnlyTheFirstAnnotationIsPrimaryAndAnAnnotatorGivenWins(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	create(h, "b", `{"schema":"default"}`)
	create(h, "b", `{"schema":"timit","annotator":"B. Bianchi"}`)
	read := func(f string) *document.Document {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		d, _ := document.Parse(b)
		return d
	}
	a, b := read("b.default.annot.json"), read("b.timit.annot.json")
	if !a.Variant.Primary || b.Variant.Primary {
		t.Errorf("primary: first %v second %v", a.Variant.Primary, b.Variant.Primary)
	}
	if a.Annotator != "A. Rossi" || b.Annotator != "B. Bianchi" {
		t.Errorf("annotators %q %q", a.Annotator, b.Annotator)
	}
}

func TestAnAnnotationMadeFromASchemaIsEditedAndSavedThroughTheUsualRoute(t *testing.T) {
	_, srv := bareSetup(t)
	h := srv.Routes()
	if w := create(h, "b", `{"schema":"default"}`); w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	before := getTiers(t, h, "b").Sets[0]
	if before.Revision != 1 || before.Tiers[0].Name != "words" || before.Tiers[1].Name != "phonemes" {
		t.Fatalf("%+v", before)
	}
	w0 := before.Tiers[0].Intervals[0]
	// the one interval of `words` split in three and labelled, as the page's Insert and a typed name would
	body := `{"source":"b.default.annot.json","base_revision":1,"tiers":[{"item":1,"intervals":[` +
		`{"id":"` + w0.ID + `","start_sample":0,"end_sample":8000,"label":"il"},` +
		`{"start_sample":8000,"end_sample":20000,"label":"gatto"},` +
		`{"start_sample":20000,"end_sample":32000,"label":""}]}]}`
	if w := postSave(h, "/api/tiers/b", body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	after := getTiers(t, h, "b").Sets[0]
	iv := after.Tiers[0].Intervals
	if after.Revision != 2 || len(iv) != 3 || iv[0].ID != w0.ID || iv[1].ID == "" || iv[0].T1 != 0.5 || iv[1].T0 != 0.5 || iv[1].T1 != 1.25 || iv[2].T1 != 2 || iv[1].Text != "gatto" {
		t.Fatalf("%+v", after.Tiers[0])
	}
	// the other lanes are untouched: the same ids, still one unlabeled interval
	if after.Tiers[1].ID != before.Tiers[1].ID || len(after.Tiers[1].Intervals) != 1 || after.Tiers[1].Intervals[0].ID != before.Tiers[1].Intervals[0].ID {
		t.Fatalf("%+v", after.Tiers[1])
	}
}

func TestCreationIsBehindTheGuardAndNotInTheHostedCorpus(t *testing.T) {
	root, srv := bareSetup(t)
	srv.WithGuard(newGuard(t))
	if w := create(srv.Routes(), "b", `{"schema":"default"}`); w.Code != 401 {
		t.Errorf("no token: %d", w.Code)
	}
	_, hosted := bareSetup(t)
	hosted.WithIdentity(func(next http.Handler) http.Handler { return next })
	if w := create(hosted.Routes(), "b", `{"schema":"default"}`); w.Code != 403 {
		t.Errorf("hosted: %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "b.default.annot.json")); err == nil {
		t.Error("written without a token")
	}
}

func TestARecordingThatIsNotAWaveFileCannotBeAnnotatedFromAScratchAndSaysWhy(t *testing.T) {
	root, srv := bareSetup(t)
	if err := os.WriteFile(filepath.Join(root, "b.wav"), []byte("not a wave file"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := create(srv.Routes(), "b", `{"schema":"default"}`)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "RIFF") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func ctx() context.Context { return context.Background() }

func TestAVariantAnUnopenedTextGridWouldTakeIsRefused(t *testing.T) {
	root, srv := bareSetup(t)
	h := srv.Routes()
	// b has a TextGrid that has not been opened: b_default.TextGrid would be imported as the variant "default"
	if err := os.WriteFile(filepath.Join(root, "b_default.TextGrid"), []byte(saveGrid), 0o644); err != nil {
		t.Fatal(err)
	}
	w := create(h, "b", `{"schema":"default"}`)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "b_default.TextGrid") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(root, "b.default.annot.json")); err == nil {
		t.Fatal("the document was written over what the TextGrid would be")
	}
	// another variant is fine, and the TextGrid is still imported when the recording is opened
	if w := create(h, "b", `{"schema":"default","variant":"mine"}`); w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	got := getTiers(t, h, "b")
	if len(got.Sets) != 2 || got.Sets[0].Variant == got.Sets[1].Variant {
		t.Fatalf("%+v", got.Sets)
	}
}

func TestTheSchemaListSaysWhetherThisServerMakesAnnotations(t *testing.T) {
	var out struct {
		CanCreate bool `json:"can_create"`
	}
	_, desktop := bareSetup(t)
	_ = json.Unmarshal(hit(desktop.Routes(), "GET", "/api/annotation-schemas", nil).Body.Bytes(), &out)
	if !out.CanCreate {
		t.Error("the desktop makes annotations")
	}
	_, hosted := bareSetup(t)
	hosted.WithIdentity(func(next http.Handler) http.Handler { return next })
	out.CanCreate = true
	_ = json.Unmarshal(hit(hosted.Routes(), "GET", "/api/annotation-schemas", nil).Body.Bytes(), &out)
	if out.CanCreate {
		t.Error("the hosted corpus does not")
	}
}

func TestAVariantThatDiffersOnlyInCaseIsTheSameFileOnWindowsAndMac(t *testing.T) {
	_, srv := bareSetup(t)
	h := srv.Routes()
	if w := create(h, "b", `{"schema":"default","variant":"Mine"}`); w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := create(h, "b", `{"schema":"default","variant":"mine"}`); w.Code != 409 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
