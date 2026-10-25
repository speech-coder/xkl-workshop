package server

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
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
	if err := os.WriteFile(filepath.Join(root, "a.wav"), []byte("RIFF"), 0o644); err != nil {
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

func postSave(h http.Handler, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const helloEdit = `[{"item":1,"index":1,"text":"hullo"}]`

func TestSavingAsACopyWritesEditedAndTheListingShowsIt(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	w := postSave(h, "/api/tiers/a", `{"source":"a_LEXI.TextGrid","mode":"copy","edits":`+helloEdit+`}`)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got["saved"] != "a_LEXI_edited.TextGrid" || got["backup"] != "" {
		t.Errorf("%v", got)
	}
	orig, _ := os.ReadFile(filepath.Join(root, "a_LEXI.TextGrid"))
	if string(orig) != saveGrid {
		t.Error("the original changed")
	}
	// the listing names the copy, with the edited label
	g := hit(h, "GET", "/api/tiers/a", nil)
	var list struct {
		Sets []struct {
			Source string `json:"source"`
			Tiers  []struct {
				Item      int `json:"item"`
				Intervals []struct {
					Text string `json:"text"`
				} `json:"intervals"`
			} `json:"tiers"`
		} `json:"sets"`
	}
	if err := json.Unmarshal(g.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var sources []string
	for _, s := range list.Sets {
		sources = append(sources, s.Source)
		if s.Source == "a_LEXI_edited.TextGrid" && (s.Tiers[0].Intervals[0].Text != "hullo" || s.Tiers[0].Item != 1) {
			t.Errorf("%+v", s)
		}
	}
	if len(sources) != 2 || sources[0] != "a_LEXI.TextGrid" || sources[1] != "a_LEXI_edited.TextGrid" {
		t.Errorf("sources %v", sources)
	}
}

func TestSavingByReplacingKeepsABackup(t *testing.T) {
	root, srv := saveSetup(t)
	w := postSave(srv.Routes(), "/api/tiers/a", `{"source":"a_LEXI.TextGrid","mode":"replace","edits":`+helloEdit+`}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"backup":"a_LEXI.TextGrid.bak"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(root, "a_LEXI.TextGrid.bak"))
	f, _ := os.ReadFile(filepath.Join(root, "a_LEXI.TextGrid"))
	if string(b) != saveGrid || !strings.Contains(string(f), `"hullo"`) {
		t.Error("backup or file wrong")
	}
}

func TestOnlyTheItemsOwnAnnotationFilesCanBeWritten(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	for _, src := range []string{"outside.TextGrid", "../a_LEXI.TextGrid", "/etc/passwd", "a_LEXI.TextGrid/../outside.TextGrid", "", "a.wav"} {
		body, _ := json.Marshal(map[string]any{"source": src, "mode": "replace", "edits": jsontext.Value(helloEdit)})
		if w := postSave(h, "/api/tiers/a", string(body)); w.Code != 404 {
			t.Errorf("source %q: %d", src, w.Code)
		}
	}
	if w := postSave(h, "/api/tiers/none", `{"source":"a_LEXI.TextGrid","mode":"copy","edits":`+helloEdit+`}`); w.Code != 404 {
		t.Errorf("no such item: %d", w.Code)
	}
	for _, name := range []string{"outside.TextGrid", "a_LEXI.TextGrid"} {
		if b, _ := os.ReadFile(filepath.Join(root, name)); string(b) != saveGrid {
			t.Errorf("%s changed", name)
		}
	}
}

func TestBadSaveRequestsAreRefusedAndWriteNothing(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"not json":          {`nope`, 400},
		"unknown field":     {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[],"path":"/x"}`, 400},
		"unknown edit key":  {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"txt":"x"}]}`, 400},
		"bad mode":          {`{"source":"a_LEXI.TextGrid","mode":"overwrite","edits":` + helloEdit + `}`, 422},
		"no edits":          {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[]}`, 422},
		"half a boundary":   {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"t1_s":1.5}]}`, 422},
		"an interval gone":  {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":9,"text":"x"}]}`, 422},
		"a newline":         {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"text":"a\nb"}]}`, 422},
		"a time as a words": {`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"t1_s":"soon"}]}`, 400},
	} {
		if w := postSave(h, "/api/tiers/a", c.body); w.Code != c.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 3 {
		t.Errorf("files written: %v", entries)
	}
}

func TestAnEditCanMoveABoundaryOnBothSides(t *testing.T) {
	_, srv := saveSetup(t)
	w := postSave(srv.Routes(), "/api/tiers/a",
		`{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"t1_s":1.25},{"item":1,"index":2,"t0_s":1.25}]}`)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestTheHostedCorpusIsNotWrittenTo(t *testing.T) {
	root, srv := saveSetup(t)
	srv.WithIdentity(func(next http.Handler) http.Handler { return next })
	w := postSave(srv.Routes(), "/api/tiers/a", `{"source":"a_LEXI.TextGrid","mode":"copy","edits":`+helloEdit+`}`)
	if w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 3 {
		t.Errorf("files written: %v", entries)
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
	big := `{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"text":"` + strings.Repeat("x", maxSaveBody) + `"}]}`
	if w := postSave(srv.Routes(), "/api/tiers/a", big); w.Code != 400 {
		t.Errorf("%d", w.Code)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 3 {
		t.Errorf("files written: %v", entries)
	}
}

func TestNothingMayFollowTheSaveRequest(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	ok := `{"source":"a_LEXI.TextGrid","mode":"copy","edits":` + helloEdit + `}`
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
	if entries, _ := os.ReadDir(root); len(entries) != 3 {
		t.Errorf("files written: %v", entries)
	}
	// trailing whitespace within the limit is only whitespace
	if w := postSave(h, "/api/tiers/a", ok+"\n\n"); w.Code != 200 {
		t.Errorf("trailing newline: %d %s", w.Code, w.Body)
	}
}

// What encoding/json/v2 reads more strictly than v1, on the one request that writes a file.
func TestTheSaveRequestIsReadStrictly(t *testing.T) {
	root, srv := saveSetup(t)
	h := srv.Routes()
	edit := `[{"item":1,"index":1,"text":"x"}]`
	for name, body := range map[string]string{
		"a member twice":              `{"source":"a_LEXI.TextGrid","mode":"copy","mode":"replace","edits":` + edit + `}`,
		"an edit member twice":        `{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"text":"x","text":"y"}]}`,
		"a name in the wrong case":    `{"Source":"a_LEXI.TextGrid","mode":"copy","edits":` + edit + `}`,
		"an edit name in wrong case":  `{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"Text":"x"}]}`,
		"a lone surrogate in a label": `{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1,"text":"a\ud800b"}]}`,
		"invalid UTF-8 in a label":    "{\"source\":\"a_LEXI.TextGrid\",\"mode\":\"copy\",\"edits\":[{\"item\":1,\"index\":1,\"text\":\"a\xffb\"}]}",
		"a float as an index":         `{"source":"a_LEXI.TextGrid","mode":"copy","edits":[{"item":1,"index":1.5,"text":"x"}]}`,
		"null for the edits":          `{"source":"a_LEXI.TextGrid","mode":"copy","edits":null}`,
	} {
		w := postSave(h, "/api/tiers/a", body)
		if w.Code != 400 && w.Code != 422 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 3 {
		t.Errorf("files written: %v", entries)
	}
	// and the ordinary request, in exactly the case the page sends it, still saves
	if w := postSave(h, "/api/tiers/a", `{"source":"a_LEXI.TextGrid","mode":"copy","edits":`+edit+`}`); w.Code != 200 {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}
