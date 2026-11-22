package server

import (
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/registry"
)

const saveGrid = `File type = "ooTextFile"
Object class = "TextGrid"

xmin = 0 
xmax = 2 
tiers? <exists> 
size = 1 
item []: 
    item [1]:
        class = "IntervalTier" 
        name = "words" 
        xmin = 0 
        xmax = 2 
        intervals: size = 2 
        intervals [1]:
            xmin = 0 
            xmax = 1 
            text = "hello" 
        intervals [2]:
            xmin = 1 
            xmax = 2 
            text = "world" 
`

func saveSetup(t *testing.T) (root string, srv *Server) {
	t.Helper()
	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.wav"), wavOf(32000, 16000), 0o644); err != nil { // 2 s at 16 kHz, as the grid says
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a_LEXI.TextGrid"), []byte(saveGrid), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside.TextGrid"), []byte(saveGrid), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := corpus.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, New(config.Default(), c, registry.New(nil, 0), slog.New(slog.DiscardHandler), logging.Default())
}

// wavOf is a mono 16-bit WAVE file of n samples at rate Hz: all the server reads of it is the header.
func wavOf(n, rate int) []byte {
	data := make([]byte, 2*n)
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00")
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(2*rate))
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

func postSave(h http.Handler, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// reply is what GET /api/tiers gives, as far as these tests read it.
type reply struct {
	Sets []struct {
		Source     string  `json:"source"`
		Variant    string  `json:"variant"`
		Revision   int64   `json:"revision"`
		DocID      string  `json:"doc_id"`
		SampleRate int64   `json:"sample_rate"`
		ReadOnly   string  `json:"read_only"`
		XMaxS      float64 `json:"xmax_s"`
		Tiers      []struct {
			ID        string `json:"id"`
			Item      int    `json:"item"`
			Name      string `json:"name"`
			Intervals []struct {
				ID   string  `json:"id"`
				T0   float64 `json:"t0_s"`
				T1   float64 `json:"t1_s"`
				Text string  `json:"text"`
			} `json:"intervals"`
		} `json:"tiers"`
	} `json:"sets"`
	Skipped []struct {
		Source string `json:"source"`
		Reason string `json:"reason"`
	} `json:"skipped"`
}

func get(t *testing.T, h http.Handler) reply {
	t.Helper()
	w := hit(h, "GET", "/api/tiers/a", nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got reply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

// helloSave relabels the first interval of the grid's one tier, on top of revision base.
func helloSave(base int64, ids ...string) string {
	id1, id2 := "", ""
	if len(ids) == 2 {
		id1, id2 = `"id":"`+ids[0]+`",`, `"id":"`+ids[1]+`",`
	}
	return fmt.Sprintf(`{"source":"a.LEXI.annot.json","base_revision":%d,"tiers":[{"item":1,"intervals":[{%s"start_sample":0,"end_sample":16000,"label":"hullo"},{%s"start_sample":16000,"end_sample":32000,"label":"world"}]}]}`, base, id1, id2)
}

func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			if !strings.Contains(rel, ".xkl") {
				out = append(out, rel)
			}
		}
		return nil
	})
	return out
}

func TestTheFirstOpenImportsTheTextGridAndNeverWritesItAgain(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	got := get(t, h)
	if len(got.Sets) != 1 || got.Sets[0].Source != "a.LEXI.annot.json" || got.Sets[0].Variant != "LEXI" || got.Sets[0].Revision != 1 || got.Sets[0].SampleRate != 16000 || got.Sets[0].ReadOnly != "" {
		t.Fatalf("%+v", got.Sets)
	}
	s := got.Sets[0]
	if s.XMaxS != 2 || len(s.Tiers) != 1 || s.Tiers[0].Item != 1 || s.Tiers[0].Name != "words" || len(s.Tiers[0].Intervals) != 2 {
		t.Fatalf("the lanes: %+v", s)
	}
	iv := s.Tiers[0].Intervals
	if iv[0].T0 != 0 || iv[0].T1 != 1 || iv[0].Text != "hello" || iv[1].T1 != 2 || iv[0].ID == "" || iv[1].ID == "" || iv[0].ID == iv[1].ID || s.DocID == "" {
		t.Fatalf("the intervals: %+v", iv)
	}
	// the document is beside the audio, the TextGrid is as it was, and the unrelated TextGrid was not imported
	if _, err := os.Stat(filepath.Join(root, "a.LEXI.annot.json")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a_LEXI.TextGrid")); string(b) != saveGrid {
		t.Fatal("the TextGrid was changed")
	}
	if len(got.Skipped) != 0 {
		t.Fatalf("skipped: %+v", got.Skipped)
	}
	// opened again it is the same annotation (same ids, same revision), and a change to the TextGrid is not noticed
	if err := os.WriteFile(filepath.Join(root, "a_LEXI.TextGrid"), []byte(strings.Replace(saveGrid, "hello", "bye", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	again := get(t, h)
	if len(again.Sets) != 1 || again.Sets[0].Revision != 1 || again.Sets[0].DocID != s.DocID || again.Sets[0].Tiers[0].Intervals[0].ID != iv[0].ID || again.Sets[0].Tiers[0].Intervals[0].Text != "hello" {
		t.Fatalf("a second open: %+v", again.Sets)
	}
}

func TestASaveIsTheNextRevisionAndKeepsTheIdsOfWhatWasThere(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	first := get(t, h).Sets[0]
	ids := []string{first.Tiers[0].Intervals[0].ID, first.Tiers[0].Intervals[1].ID}
	w := postSave(h, "/api/tiers/a", helloSave(1, ids...))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got struct {
		Saved    string `json:"saved"`
		Revision int64  `json:"revision"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.Saved != "a.LEXI.annot.json" || got.Revision != 2 {
		t.Fatalf("%+v", got)
	}
	s := get(t, h).Sets[0]
	if s.Revision != 2 || s.Tiers[0].Intervals[0].Text != "hullo" || s.Tiers[0].Intervals[0].ID != ids[0] || s.Tiers[0].Intervals[1].ID != ids[1] || s.DocID != first.DocID || s.Tiers[0].ID != first.Tiers[0].ID {
		t.Fatalf("after the save: %+v", s)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a_LEXI.TextGrid")); string(b) != saveGrid {
		t.Fatal("the TextGrid was changed by a save")
	}
	// nothing else appeared beside the audio: no .bak, no _edited copy
	if f := files(t, root); len(f) != 4 { // a.wav, a_LEXI.TextGrid, outside.TextGrid, a.LEXI.annot.json
		t.Fatalf("files: %v", f)
	}
	if _, err := os.Stat(filepath.Join(root, ".xkl")); err != nil {
		t.Fatalf("no history beside the document: %v", err)
	}
}

func TestAnIntervalWithNoIdIsGivenOne(t *testing.T) {
	_, srv := saveSetup(t)
	h := srv.Routes()
	first := get(t, h).Sets[0]
	// the second interval cut in two by the page: no id for the new part
	body := fmt.Sprintf(`{"source":"a.LEXI.annot.json","base_revision":1,"tiers":[{"item":1,"intervals":[{"id":"%s","start_sample":0,"end_sample":16000,"label":"hello"},{"id":"%s","start_sample":16000,"end_sample":24000,"label":"wor"},{"start_sample":24000,"end_sample":32000,"label":"ld"}]}]}`,
		first.Tiers[0].Intervals[0].ID, first.Tiers[0].Intervals[1].ID)
	if w := postSave(h, "/api/tiers/a", body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	iv := get(t, h).Sets[0].Tiers[0].Intervals
	if len(iv) != 3 || iv[2].ID == "" || iv[2].ID == iv[0].ID || iv[2].ID == iv[1].ID || iv[1].ID != first.Tiers[0].Intervals[1].ID {
		t.Fatalf("%+v", iv)
	}
}

func TestASaveOnAnOldRevisionIsRefusedAndChangesNothing(t *testing.T) {
	_, srv := saveSetup(t)
	h := srv.Routes()
	get(t, h)
	if w := postSave(h, "/api/tiers/a", helloSave(1)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	other := strings.Replace(helloSave(1), "hullo", "stale", 1)
	w := postSave(h, "/api/tiers/a", other)
	var got struct {
		Current int64 `json:"current_revision"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != 409 || got.Current != 2 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if s := get(t, h).Sets[0]; s.Revision != 2 || s.Tiers[0].Intervals[0].Text != "hullo" {
		t.Fatalf("%+v", s)
	}
}

func TestBadSaveRequestsAreRefusedAndWriteNothing(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	get(t, h)
	before := files(t, root)
	iv := func(a, b int, l string) string {
		return fmt.Sprintf(`{"start_sample":%d,"end_sample":%d,"label":"%s"}`, a, b, l)
	}
	save := func(source, tiers string) string {
		return `{"source":"` + source + `","base_revision":1,"tiers":` + tiers + `}`
	}
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"a source that is not the item's":         {save("outside.annot.json", `[{"item":1,"intervals":[`+iv(0, 32000, "x")+`]}]`), 404},
		"a path as the source":                    {save("../a.LEXI.annot.json", `[{"item":1,"intervals":[`+iv(0, 32000, "x")+`]}]`), 404},
		"the TextGrid as the source":              {save("a_LEXI.TextGrid", `[{"item":1,"intervals":[`+iv(0, 32000, "x")+`]}]`), 404},
		"a tier that is not there":                {save("a.LEXI.annot.json", `[{"item":2,"intervals":[`+iv(0, 32000, "x")+`]}]`), 400},
		"tier 0":                                  {save("a.LEXI.annot.json", `[{"item":0,"intervals":[`+iv(0, 32000, "x")+`]}]`), 400},
		"a tier twice":                            {save("a.LEXI.annot.json", `[{"item":1,"intervals":[`+iv(0, 32000, "x")+`]},{"item":1,"intervals":[`+iv(0, 32000, "y")+`]}]`), 400},
		"points in an interval tier":              {save("a.LEXI.annot.json", `[{"item":1,"points":[{"sample":5,"label":"V"}]}]`), 400},
		"no tiers":                                {save("a.LEXI.annot.json", `[]`), 400},
		"a gap":                                   {save("a.LEXI.annot.json", `[{"item":1,"intervals":[`+iv(0, 16000, "a")+`,`+iv(16100, 32000, "b")+`]}]`), 422},
		"an overlap":                              {save("a.LEXI.annot.json", `[{"item":1,"intervals":[`+iv(0, 16100, "a")+`,`+iv(16000, 32000, "b")+`]}]`), 422},
		"an interval past the end of the audio":   {save("a.LEXI.annot.json", `[{"item":1,"intervals":[`+iv(0, 32001, "a")+`]}]`), 422},
		"no interval at all":                      {save("a.LEXI.annot.json", `[{"item":1,"intervals":[]}]`), 422},
		"the first not starting at the beginning": {save("a.LEXI.annot.json", `[{"item":1,"intervals":[`+iv(5, 32000, "a")+`]}]`), 422},
		"a member twice":                          {`{"source":"a.LEXI.annot.json","source":"x","base_revision":1,"tiers":[]}`, 400},
		"a name in the wrong case":                {`{"Source":"a.LEXI.annot.json","base_revision":1,"tiers":[]}`, 400},
		"a float as a sample":                     {save("a.LEXI.annot.json", `[{"item":1,"intervals":[{"start_sample":0.5,"end_sample":32000,"label":"x"}]}]`), 400},
		"a lone surrogate in a label":             {save("a.LEXI.annot.json", `[{"item":1,"intervals":[{"start_sample":0,"end_sample":32000,"label":"a\ud800b"}]}]`), 400},
		"invalid UTF-8 in a label":                {"{\"source\":\"a.LEXI.annot.json\",\"base_revision\":1,\"tiers\":[{\"item\":1,\"intervals\":[{\"start_sample\":0,\"end_sample\":32000,\"label\":\"a\xffb\"}]}]}", 400},
		"an id that is not a UUIDv7":              {save("a.LEXI.annot.json", `[{"item":1,"intervals":[{"id":"x","start_sample":0,"end_sample":32000,"label":"a"}]}]`), 422},
		"null for the tiers":                      {`{"source":"a.LEXI.annot.json","base_revision":1,"tiers":null}`, 400},
	} {
		w := postSave(h, "/api/tiers/a", c.body)
		if w.Code != c.code {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, c.code)
		}
	}
	if after := files(t, root); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("files changed: %v -> %v", before, after)
	}
	if s := get(t, h).Sets[0]; s.Revision != 1 {
		t.Errorf("a refused save made revision %d", s.Revision)
	}
}

func TestTheHostedCorpusIsNotWrittenTo(t *testing.T) {
	root, srv := saveSetup(t)
	srv.WithIdentity(func(next http.Handler) http.Handler { return next })
	h := srv.Routes()
	// read: shown, read-only, and nothing is written
	got := get(t, h)
	if len(got.Sets) != 1 || got.Sets[0].ReadOnly == "" || got.Sets[0].Revision != 0 {
		t.Fatalf("%+v", got.Sets)
	}
	if w := postSave(h, "/api/tiers/a", helloSave(0)); w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 3 {
		t.Errorf("files written: %v", entries)
	}
}

func TestAFolderThatCannotBeWrittenToShowsTheAnnotationReadOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	root, srv := saveSetup(t)
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(root, 0o755)
	h := srv.Routes()
	got := get(t, h)
	if len(got.Sets) != 1 || got.Sets[0].ReadOnly == "" || got.Sets[0].Revision != 0 || len(got.Sets[0].Tiers[0].Intervals) != 2 {
		t.Fatalf("%+v", got.Sets)
	}
	if w := postSave(h, "/api/tiers/a", helloSave(0)); w.Code != 404 {
		t.Errorf("saving what is not stored: %d", w.Code)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 3 {
		t.Errorf("files written: %v", entries)
	}
}

func TestATextGridThatCannotBeImportedIsSaidNotSwallowed(t *testing.T) {
	root, srv := saveSetup(t)
	bad := strings.Replace(saveGrid, "xmin = 0 \nxmax = 2 \ntiers?", "xmin = 1 \nxmax = 2 \ntiers?", 1)
	if err := os.WriteFile(filepath.Join(root, "a_BAD.TextGrid"), []byte(strings.Replace(bad, `        xmin = 0 
        xmax = 2 
        intervals: size = 2 `, `        xmin = 0 
        xmax = 2 
        intervals: size = 0 `, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	got := get(t, srv.Routes())
	if len(got.Sets) != 1 || len(got.Skipped) != 1 || got.Skipped[0].Source != "a_BAD.TextGrid" || got.Skipped[0].Reason == "" {
		t.Fatalf("%+v %+v", got.Sets, got.Skipped)
	}
}

func TestATextGridBesideAudioThatIsNotAWaveFileIsSkippedWithTheReason(t *testing.T) {
	root, srv := saveSetup(t)
	if err := os.WriteFile(filepath.Join(root, "a.wav"), []byte("not a wave file"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := get(t, srv.Routes())
	if len(got.Sets) != 0 || len(got.Skipped) != 1 || !strings.Contains(got.Skipped[0].Reason, "sample rate") {
		t.Fatalf("%+v %+v", got.Sets, got.Skipped)
	}
}

func TestOnlyTheRecordingsOwnTextGridsAreImported(t *testing.T) {
	root, srv := saveSetup(t)
	// beside a.wav: a1.wav and its TextGrid (another recording whose name begins with a's), and a longer name
	if err := os.WriteFile(filepath.Join(root, "a1_LEXI.TextGrid"), []byte(saveGrid), 0o644); err != nil {
		t.Fatal(err)
	}
	got := get(t, srv.Routes())
	if len(got.Sets) != 1 || got.Sets[0].Source != "a.LEXI.annot.json" {
		t.Fatalf("%+v", got.Sets)
	}
}

func TestSavingIsBehindTheDesktopGuard(t *testing.T) {
	_, srv := saveSetup(t)
	srv.WithGuard(newGuard(t))
	h := srv.Routes()
	if w := postSave(h, "/api/tiers/a", `{}`); w.Code != 401 {
		t.Errorf("no token: %d", w.Code)
	}
}

func TestAnOversizedSaveRequestIsRefused(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	get(t, h)
	before := files(t, root)
	big := `{"source":"a.LEXI.annot.json","base_revision":1,"tiers":[{"item":1,"intervals":[{"start_sample":0,"end_sample":32000,"label":"` + strings.Repeat("x", maxSaveBody) + `"}]}]}`
	if w := postSave(h, "/api/tiers/a", big); w.Code != 400 {
		t.Errorf("%d", w.Code)
	}
	if after := files(t, root); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("files changed: %v", after)
	}
}

func TestNothingMayFollowTheSaveRequest(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	get(t, h)
	before := files(t, root)
	ok := helloSave(1)
	for name, tail := range map[string]string{
		"a second object":       `{"x":1}`,
		"junk":                  ` junk`,
		"a second save":         ok,
		"spaces past the limit": strings.Repeat(" ", maxSaveBody),
	} {
		if w := postSave(h, "/api/tiers/a", ok+tail); w.Code != 400 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if after := files(t, root); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("files changed: %v", after)
	}
	// trailing whitespace within the limit is only whitespace
	if w := postSave(h, "/api/tiers/a", ok+"\n\n"); w.Code != 200 {
		t.Errorf("trailing newline: %d %s", w.Code, w.Body)
	}
}

func TestTwoTextGridsWithTheSameVariantNameAreBothImported(t *testing.T) {
	root, srv := saveSetup(t)
	// a_LEXI.TextGrid exists; a.LEXI.TextGrid has the same tag
	if err := os.WriteFile(filepath.Join(root, "a.LEXI.TextGrid"), []byte(strings.Replace(saveGrid, "hello", "second", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	h := srv.Routes()
	got := get(t, h)
	if len(got.Sets) != 2 || len(got.Skipped) != 0 || got.Sets[0].Source != "a.LEXI.annot.json" || got.Sets[1].Source != "a.LEXI_2.annot.json" {
		t.Fatalf("%+v %+v", got.Sets, got.Skipped)
	}
	// opened again: the same two, nothing imported twice
	before := files(t, root)
	again := get(t, h)
	if len(again.Sets) != 2 || strings.Join(files(t, root), ",") != strings.Join(before, ",") {
		t.Fatalf("%+v", again.Sets)
	}
}

// The page edits a label and a place, not the free attributes: a save must not drop what it never saw.
func TestASaveKeepsTheAttributesOfWhatItKeeps(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	first := get(t, h).Sets[0]
	ds, err := document.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := document.Key("a.wav", "LEXI")
	rd, err := ds.Get(ctx(), key)
	if err != nil {
		t.Fatal(err)
	}
	doc := rd.Doc.Clone()
	doc.Tiers[0].Intervals[0].Attributes = []document.Attribute{{Key: "stress", Value: "primary"}}
	doc.Tiers[0].Intervals[1].Attributes = []document.Attribute{{Key: "note", Value: "breathy"}}
	res, err := ds.Write(ctx(), key, doc, rd.Rev, local, localClient)
	if err != nil {
		t.Fatal(err)
	}
	// the page: the first label edited, the second cut in two (the first part keeps its id, the new part has none)
	id0, id1 := first.Tiers[0].Intervals[0].ID, first.Tiers[0].Intervals[1].ID
	body := fmt.Sprintf(`{"source":"a.LEXI.annot.json","base_revision":%d,"tiers":[{"item":1,"intervals":[{"id":"%s","start_sample":0,"end_sample":16000,"label":"hullo"},{"id":"%s","start_sample":16000,"end_sample":24000,"label":"wor"},{"start_sample":24000,"end_sample":32000,"label":"ld"}]}]}`, res.Rev, id0, id1)
	if w := postSave(h, "/api/tiers/a", body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	after, err := ds.Get(ctx(), key)
	if err != nil {
		t.Fatal(err)
	}
	iv := after.Doc.Tiers[0].Intervals
	if len(iv) != 3 || len(iv[0].Attributes) != 1 || iv[0].Attributes[0].Value != "primary" || len(iv[1].Attributes) != 1 || iv[1].Attributes[0].Value != "breathy" || len(iv[2].Attributes) != 0 {
		t.Fatalf("attributes after the save: %+v", iv)
	}
}

func TestASaveWithOneIdTwiceIsRefusedAndKeepsTheAttributesWhereTheyWere(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	first := get(t, h).Sets[0]
	ds, _ := document.Open(root)
	key, _ := document.Key("a.wav", "LEXI")
	rd, _ := ds.Get(ctx(), key)
	doc := rd.Doc.Clone()
	doc.Tiers[0].Intervals[0].Attributes = []document.Attribute{{Key: "stress", Value: "primary"}}
	res, err := ds.Write(ctx(), key, doc, rd.Rev, local, localClient)
	if err != nil {
		t.Fatal(err)
	}
	id0 := first.Tiers[0].Intervals[0].ID
	body := fmt.Sprintf(`{"source":"a.LEXI.annot.json","base_revision":%d,"tiers":[{"item":1,"intervals":[{"id":"%s","start_sample":0,"end_sample":8000,"label":"a"},{"id":"%s","start_sample":8000,"end_sample":32000,"label":"b"}]}]}`, res.Rev, id0, id0)
	if w := postSave(h, "/api/tiers/a", body); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	after, _ := ds.Get(ctx(), key)
	if after.Rev != res.Rev || len(after.Doc.Tiers[0].Intervals[0].Attributes) != 1 {
		t.Fatalf("a refused save changed the annotation: rev %d, %+v", after.Rev, after.Doc.Tiers[0].Intervals)
	}
}
