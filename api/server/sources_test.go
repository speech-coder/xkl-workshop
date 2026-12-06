package server

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/registry"
)

func folder(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("RIFF"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAReferenceWithNoAtIsTheFirstSource(t *testing.T) {
	first := folder(t, "a/one.wav")
	c, _ := corpus.Open(first)
	set := newSources(c, "")
	src, id, err := set.open("a/one")
	if err != nil || src != set.list[0] || id != "a/one" {
		t.Fatalf("got %v %q %v", src, id, err)
	}
	if got := src.ref("a/one"); got != "a/one" {
		t.Fatalf("ref = %q", got)
	}
}

func TestAddedFoldersAreSourcesWithTheirOwnReferences(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	kept := filepath.Join(t.TempDir(), "sources.json")
	set := newSources(c, kept)
	other := folder(t, "x/two.wav")
	src, err := set.add(other)
	if err != nil {
		t.Fatal(err)
	}
	if src.name == "" || src.ref("x/two") != "@"+src.name+"/x/two" {
		t.Fatalf("name %q ref %q", src.name, src.ref("x/two"))
	}
	got, id, err := set.open(src.ref("x/two"))
	if err != nil || got != src || id != "x/two" {
		t.Fatalf("open: %v %q %v", got, id, err)
	}
	if again, _ := set.add(other); again != src {
		t.Fatal("the same folder added twice is two sources")
	}
	// kept for the next start
	next := newSources(c, kept)
	if len(next.list) != 2 || next.list[1].name != src.name {
		t.Fatalf("after a restart: %d sources", len(next.list))
	}
}

func TestSourceNamesAreSafeAndDifferent(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	set := newSources(c, filepath.Join(t.TempDir(), "s.json"))
	a := filepath.Join(t.TempDir(), "my corpus!")
	b := filepath.Join(t.TempDir(), "my corpus!")
	for _, p := range []string{a, b} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sa, _ := set.add(a)
	sb, _ := set.add(b)
	if sa.name != "my-corpus" || sb.name != "my-corpus-2" {
		t.Fatalf("names %q %q", sa.name, sb.name)
	}
}

func TestAnUnknownOrBrokenSourceReferenceIsRefused(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	set := newSources(c, filepath.Join(t.TempDir(), "s.json"))
	for _, ref := range []string{"@nope/x", "@nope", "@/x", "@"} {
		if _, _, err := set.open(ref); err == nil {
			t.Errorf("%q was accepted", ref)
		}
	}
}

func TestNoSourceCanBeAddedWhereNoFileIsKept(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	set := newSources(c, "")
	if _, err := set.add(folder(t)); err == nil {
		t.Fatal("added with nowhere to keep it")
	}
}

func TestAFolderThatIsNotThereOrNotAbsoluteIsRefused(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	set := newSources(c, filepath.Join(t.TempDir(), "s.json"))
	for _, p := range []string{filepath.Join(t.TempDir(), "gone"), "relative/dir", ""} {
		if _, err := set.add(p); err == nil {
			t.Errorf("%q was accepted", p)
		}
	}
}

// --- through the routes ---

func sourceServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	_, srv := saveSetup(t)
	cfg := config.Default()
	cfg.Sources = filepath.Join(t.TempDir(), "sources.json")
	srv = New(cfg, srv.corpus, registry.New(nil, 0), slog.New(slog.DiscardHandler), logging.Default())
	return srv, srv.Routes()
}

func getReq(h http.Handler, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAnAddedFolderIsListedOpenedAndSavedIntoOnItsOwn(t *testing.T) {
	srv, h := sourceServer(t)
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "b.wav"), wavOf(16000, 16000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "b_LEXI.TextGrid"), []byte(strings.ReplaceAll(saveGrid, "xmax = 2", "xmax = 1")), 0o644); err != nil {
		t.Fatal(err)
	}
	w := postJSON(h, "/api/sources", `{"path":`+strconv.Quote(other)+`}`)
	if w.Code != 200 {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var added sourceInfo
	if err := json.Unmarshal(w.Body.Bytes(), &added); err != nil || added.Name == "" {
		t.Fatalf("added %+v %v", added, err)
	}

	w = getReq(h, "/api/sources")
	var list struct {
		Sources []sourceInfo `json:"sources"`
		CanAdd  bool         `json:"can_add"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Sources) != 2 || !list.CanAdd || list.Sources[0].Name != "" || list.Sources[1].Name != added.Name {
		t.Fatalf("sources %+v %v", list, err)
	}

	// the first source lists as it always did; the added one lists its recordings by reference
	w = getReq(h, "/api/corpus")
	if !strings.Contains(w.Body.String(), `"id":"a"`) || strings.Contains(w.Body.String(), "@") {
		t.Fatalf("first source: %s", w.Body)
	}
	w = getReq(h, "/api/corpus?source="+added.Name)
	ref := "@" + added.Name + "/b"
	if !strings.Contains(w.Body.String(), `"id":"`+ref+`"`) || strings.Contains(w.Body.String(), `"id":"a"`) {
		t.Fatalf("added source: %s", w.Body)
	}
	if w = getReq(h, "/api/corpus?source=nope"); w.Code != 404 {
		t.Fatalf("unknown source: %d", w.Code)
	}

	// its annotations are read from, and saved into, its own folder
	w = getReq(h, "/api/tiers/"+ref)
	var got reply
	if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil || len(got.Sets) != 1 || got.Sets[0].XMaxS != 1 {
		t.Fatalf("tiers: %d %s", w.Code, w.Body)
	}
	matches, _ := filepath.Glob(filepath.Join(other, "b.*.annot.json"))
	if len(matches) != 1 {
		t.Fatalf("the document is in the added folder: %v", matches)
	}
	if m, _ := filepath.Glob(filepath.Join(srv.corpus.Root(), "b.*.annot.json")); len(m) != 0 {
		t.Fatal("a document went elsewhere")
	}
	if w = getReq(h, "/api/tiers/@nope/b"); w.Code != 404 {
		t.Fatalf("unknown source on a recording: %d", w.Code)
	}
	if w = getReq(h, "/api/tiers/@"+added.Name+"/../a"); w.Code == 200 {
		t.Fatalf("left the source: %d", w.Code)
	}
}

func TestSourcesCannotBeAddedWhereNoneIsKept(t *testing.T) {
	_, srv := saveSetup(t) // the default configuration keeps none
	w := postJSON(srv.Routes(), "/api/sources", `{"path":`+strconv.Quote(t.TempDir())+`}`)
	if w.Code != 403 {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var list struct {
		CanAdd bool `json:"can_add"`
	}
	if err := json.Unmarshal(getReq(srv.Routes(), "/api/sources").Body.Bytes(), &list); err != nil || list.CanAdd {
		t.Fatalf("can_add %v %v", list.CanAdd, err)
	}
}

func postJSON(h http.Handler, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAFolderIsOnlyAddedByAJSONBody(t *testing.T) {
	_, h := sourceServer(t)
	w := postSave(h, "/api/sources", `{"path":`+strconv.Quote(t.TempDir())+`}`) // no content type, as a plain form post is
	if w.Code != 415 {
		t.Fatalf("got %d", w.Code)
	}
}

func TestAFolderThatIsNotThereNowStaysASourceAndIsNotForgotten(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	kept := filepath.Join(t.TempDir(), "sources.json")
	set := newSources(c, kept)
	drive := folder(t, "d.wav")
	if _, err := set.add(drive); err != nil {
		t.Fatal(err)
	}
	moved := drive + "-away"
	if err := os.Rename(drive, moved); err != nil {
		t.Fatal(err)
	}
	// a restart with the drive away: still listed, named as before, and refused with its reason
	next := newSources(c, kept)
	if len(next.list) != 2 || next.list[1].name != set.list[1].name || next.list[1].corpus != nil {
		t.Fatalf("after a restart: %+v", next.list)
	}
	if _, _, err := next.open("@" + next.list[1].name + "/d"); err == nil || !strings.Contains(err.Error(), "not there") {
		t.Fatalf("open: %v", err)
	}
	// another folder added meanwhile does not erase it
	if _, err := next.add(folder(t)); err != nil {
		t.Fatal(err)
	}
	if got := readSourceFile(kept); len(got) != 2 || got[0] != set.list[1].path {
		t.Fatalf("kept: %v", got)
	}
	// and it is a source again when the drive is back
	if err := os.Rename(moved, drive); err != nil {
		t.Fatal(err)
	}
	if _, id, err := next.open("@" + next.list[1].name + "/d"); err != nil || id != "d" {
		t.Fatalf("back: %q %v", id, err)
	}
}

func TestTheSameFolderByALinkIsTheSameSource(t *testing.T) {
	c, _ := corpus.Open(folder(t))
	set := newSources(c, filepath.Join(t.TempDir(), "s.json"))
	dir := folder(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("no symlinks here")
	}
	a, _ := set.add(dir)
	b, err := set.add(link)
	if err != nil || a != b || len(set.list) != 2 {
		t.Fatalf("%v %v %d", b, err, len(set.list))
	}
}

func TestAnIdOfTheFirstSourceThatBeginsWithAtIsWrittenWithTwo(t *testing.T) {
	first := folder(t, "@backup/sa1.wav")
	c, _ := corpus.Open(first)
	set := newSources(c, "")
	ref := set.list[0].ref("@backup/sa1")
	if ref != "@@backup/sa1" {
		t.Fatalf("ref %q", ref)
	}
	src, id, err := set.open(ref)
	if err != nil || src != set.list[0] || id != "@backup/sa1" {
		t.Fatalf("open: %v %q %v", src, id, err)
	}
	if _, err := src.corpus.Resolve(id); err != nil {
		t.Fatal(err)
	}
}
