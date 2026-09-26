package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/registry"
	"github.com/speech-coder/xkl-workshop/api/store"
)

const objKey = "corpora/c1/clip.annot.json"

func annot(notes string) string {
	return fmt.Sprintf(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",
"recording":{"name":"clip","sample_rate":16000,"total_samples":0},"notes":%q,"tiers":[]}`, notes)
}

// header-driven auth: the tests fill the small interface the routes ask for.
func testAuth(r *http.Request) (object.Identity, error) {
	u := r.Header.Get("X-Test-User")
	if u == "" {
		return object.Identity{}, ErrUnauthenticated
	}
	return object.Identity{UserID: u, DeviceID: "dev"}, nil
}

// syncBuffer is a log sink a test can read while the server is writing to it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type rig struct {
	h    http.Handler
	st   *store.Local
	logs *syncBuffer
	t    *testing.T
}

func newRig(t *testing.T, o object.Options, oo ObjectOptions) *rig {
	t.Helper()
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return newRigOn(t, st, o, oo)
}

func newRigOn(t *testing.T, st *store.Local, o object.Options, oo ObjectOptions) *rig {
	t.Helper()
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	if oo.Auth == nil {
		oo.Auth = AuthFunc(testAuth)
	}
	oo.Log = log
	if oo.Blobs == nil {
		oo.Blobs = blob.New(st, blob.Options{MaxBytes: 1 << 20})
	}
	api := NewObjectAPI(object.New(st, o), oo)

	c, _ := corpus.Open(t.TempDir())
	cfg := config.Default()
	h := New(cfg, c, registry.New(nil, 0), log, logging.Default()).WithObjects(api).Routes()
	return &rig{h: h, st: st, logs: logs, t: t}
}

func (g *rig) do(method, path, body string, kv ...string) *httptest.ResponseRecorder {
	g.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("X-Test-User", "alice")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "-" {
			r.Header.Del(kv[i])
		} else {
			r.Header.Set(kv[i], kv[i+1])
		}
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	return w
}

func obj(k string) string { return "/api/store/objects/" + k }

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("not JSON (%d): %q", w.Code, w.Body.String())
	}
	return m
}

func status(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body.String())
	}
}

func (g *rig) create(k, notes string) {
	g.t.Helper()
	status(g.t, g.do("PUT", obj(k), annot(notes), "If-None-Match", "*"), 201)
}

// --- authentication and the headers every answer carries ---------------------------

var allRoutes = []struct{ method, path, body string }{
	{"GET", obj(objKey), ""}, {"HEAD", obj(objKey), ""}, {"PUT", obj(objKey), annot("x")}, {"DELETE", obj(objKey), ""},
	{"POST", "/api/store/restore/" + objKey + "?rev=1", ""}, {"POST", "/api/store/validate/" + objKey, annot("x")},
	{"GET", "/api/store/history/" + objKey, ""}, {"GET", "/api/store/list", ""},
	{"GET", "/api/schemas", ""}, {"GET", "/api/schemas/xkl.annotation/1", ""},
}

func TestEveryRouteNeedsAnIdentity(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, rt := range allRoutes {
		w := g.do(rt.method, rt.path, rt.body, "X-Test-User", "-", "If-None-Match", "*")
		if w.Code != 401 {
			t.Errorf("%s %s without identity: %d", rt.method, rt.path, w.Code)
		}
	}
	if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
		t.Error("an unauthenticated request wrote")
	}
}

func TestNothingIsCachedOrSniffed(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "x")
	for _, rt := range allRoutes {
		for _, user := range []string{"alice", ""} {
			w := g.do(rt.method, rt.path, rt.body, "X-Test-User", map[bool]string{true: "-", false: user}[user == ""], "If-Match", `"1"`)
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s %s (%d): headers %v", rt.method, rt.path, w.Code, w.Header())
			}
		}
	}
}

func TestNewObjectAPIWithoutAnAuthenticatorPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("served objects with no idea who is asking")
		}
	}()
	NewObjectAPI(object.New(nil, object.Options{}), ObjectOptions{})
}

// --- the happy path -------------------------------------------------------------------------

func TestCreateReadUpdateHistoryDeleteRestore(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	w := g.do("PUT", obj(objKey), annot("one"), "If-None-Match", "*", "X-Client-Name", "mxklab-ui", "X-Client-Version", "0.0.1", "X-Source", "import.TextGrid")
	status(t, w, 201)
	if m := decode(t, w); m["rev"] != 1.0 || m["key"] != objKey || w.Header().Get("X-Revision") != "1" || w.Header().Get("ETag") != `"1"` {
		t.Errorf("%v %v", m, w.Header())
	}

	w = g.do("GET", obj(objKey), "")
	status(t, w, 200)
	if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("X-Revision") != "1" || len(w.Header().Get("X-Content-SHA256")) != 64 {
		t.Errorf("%v", w.Header())
	}
	doc := decode(t, w)
	prov := doc["_provenance"].(map[string]any)
	if prov["saved_by"] != "alice" || prov["source"] != "import.TextGrid" || prov["client"].(map[string]any)["name"] != "mxklab-ui" {
		t.Errorf("%v", prov)
	}

	status(t, g.do("PUT", obj(objKey), annot("two"), "If-Match", `"1"`), 200)
	// The same content again is a 200 that says nothing changed.
	w = g.do("PUT", obj(objKey), annot("two"), "If-Match", `"2"`)
	status(t, w, 200)
	if decode(t, w)["unchanged"] != true {
		t.Error("not reported as unchanged")
	}

	w = g.do("GET", obj(objKey)+"?rev=1", "")
	status(t, w, 200)
	if !strings.Contains(w.Body.String(), `"one"`) || w.Header().Get("X-Revision") != "1" {
		t.Errorf("old revision: %s", w.Body.String())
	}

	w = g.do("GET", "/api/store/history/"+objKey, "")
	status(t, w, 200)
	revs := decode(t, w)["revisions"].([]any)
	if len(revs) != 2 || revs[0].(map[string]any)["rev"] != 2.0 || revs[0].(map[string]any)["deleted"] != false {
		t.Errorf("%v", revs)
	}

	status(t, g.do("DELETE", obj(objKey), "", "If-Match", `"2"`), 200)
	w = g.do("GET", obj(objKey), "")
	status(t, w, 404)
	if decode(t, w)["deleted"] != true {
		t.Error("a deleted object should say so")
	}
	if w = g.do("GET", obj(objKey)+"?rev=3", ""); w.Code != 200 || w.Header().Get("X-Deleted") != "true" {
		t.Errorf("the deletion marker: %d %v", w.Code, w.Header())
	}

	w = g.do("POST", "/api/store/restore/"+objKey+"?rev=1", "", "If-Match", `"3"`)
	status(t, w, 200)
	if decode(t, w)["rev"] != 4.0 {
		t.Error(w.Body.String())
	}
	if !strings.Contains(g.do("GET", obj(objKey), "").Body.String(), `"one"`) {
		t.Error("not restored")
	}
}

func TestValidateIsADryRun(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	w := g.do("POST", "/api/store/validate/"+objKey, annot("fine"))
	status(t, w, 200)
	w = g.do("POST", "/api/store/validate/"+objKey, `{"schema":"xkl.annotation/1","bogus":1}`)
	status(t, w, 422)
	if p := decode(t, w)["problems"].([]any); len(p) == 0 {
		t.Error("no problems listed")
	}
	if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
		t.Error("a dry run wrote")
	}
}

func TestListShowsRelativeKeysAndHidesTheServersArea(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create("corpora/c1/a.annot.json", "a")
	g.create("corpora/c2/b.annot.json", "b")
	status(t, g.do("PUT", obj("corpora/c1/a.annot.json"), annot("a2"), "If-Match", `"1"`), 200)
	w := g.do("GET", "/api/store/list?prefix=corpora/c1", "")
	status(t, w, 200)
	items := decode(t, w)["objects"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["key"] != "corpora/c1/a.annot.json" {
		t.Errorf("%v", items)
	}
	all := decode(t, g.do("GET", "/api/store/list", ""))["objects"].([]any)
	if len(all) != 2 {
		t.Errorf("history leaked into the listing: %v", all)
	}
	// A limit is reported, not silently applied.
	g2 := newRig(t, object.Options{}, ObjectOptions{MaxListed: 1})
	g2.create("a.json", "a")
	g2.create("b.json", "b")
	m := decode(t, g2.do("GET", "/api/store/list", ""))
	if len(m["objects"].([]any)) != 1 || m["truncated"] != true {
		t.Errorf("%v", m)
	}
}

func TestSchemasArePublished(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	ids := decode(t, g.do("GET", "/api/schemas", ""))["schemas"].([]any)
	if len(ids) < 3 {
		t.Errorf("%v", ids)
	}
	w := g.do("GET", "/api/schemas/xkl.annotation/1", "")
	status(t, w, 200)
	if decode(t, w)["$id"] == nil {
		t.Error("not a schema")
	}
	status(t, g.do("GET", "/api/schemas/nope/1", ""), 404)
}

// --- preconditions -----------------------------------------------------------------------------

func TestAChangeMustSayWhatItSaw(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "one")
	for _, m := range []string{"PUT", "DELETE"} {
		w := g.do(m, obj(objKey), annot("x"))
		if w.Code != 428 {
			t.Errorf("%s with no precondition: %d", m, w.Code)
		}
	}
	if w := g.do("POST", "/api/store/restore/"+objKey+"?rev=1", ""); w.Code != 428 {
		t.Errorf("restore: %d", w.Code)
	}
	for _, v := range []string{"*", `W/"1"`, "abc", "0", `"-1"`, `"1", "2"`, `""`, "1.5", "+1", `"1`, `1"`, " 1x", "0x1", "01 2"} {
		if w := g.do("PUT", obj(objKey), annot("x"), "If-Match", v); w.Code != 400 {
			t.Errorf("If-Match %s: %d", v, w.Code)
		}
	}
	for _, v := range []string{"1", `"x"`, "W/*"} {
		if w := g.do("PUT", obj(objKey), annot("x"), "If-None-Match", v); w.Code != 400 {
			t.Errorf("If-None-Match %s: %d", v, w.Code)
		}
	}
	if w := g.do("PUT", obj(objKey), annot("x"), "If-Match", `"1"`, "If-None-Match", "*"); w.Code != 400 {
		t.Errorf("both: %d", w.Code)
	}
	// Bare numbers are accepted as well as quoted ones.
	status(t, g.do("PUT", obj(objKey), annot("two"), "If-Match", "1"), 200)
	if got := decode(t, g.do("GET", obj(objKey), ""))["notes"]; got != "two" {
		t.Errorf("%v", got)
	}
}

func TestAStaleBaseIs409WithTheCurrentRevision(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "one")
	status(t, g.do("PUT", obj(objKey), annot("two"), "If-Match", `"1"`), 200)
	w := g.do("PUT", obj(objKey), annot("three"), "If-Match", `"1"`)
	status(t, w, 409)
	if m := decode(t, w); m["current"] != 2.0 || m["deleted"] != false {
		t.Errorf("%v", m)
	}
	// Creating what exists is the same conflict.
	w = g.do("PUT", obj(objKey), annot("again"), "If-None-Match", "*")
	status(t, w, 409)
	if decode(t, w)["current"] != 2.0 {
		t.Error(w.Body.String())
	}
	if w := g.do("DELETE", obj(objKey), "", "If-Match", `"1"`); w.Code != 409 {
		t.Errorf("delete: %d", w.Code)
	}
}

func TestTwoRequestsOnTheSameBaseOneWins(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "base")
	var wins, conflicts atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch w := g.do("PUT", obj(objKey), annot(fmt.Sprint("w", i)), "If-Match", `"1"`); w.Code {
			case 200:
				wins.Add(1)
			case 409:
				conflicts.Add(1)
			default:
				t.Errorf("%d %s", w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 || conflicts.Load() != 11 {
		t.Errorf("%d won, %d conflicted", wins.Load(), conflicts.Load())
	}
}

// --- what a bad document gets ----------------------------------------------------------------------

func TestStatusForABadDocument(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	surrogate := strings.Replace(annot("x"), `"x"`, `"a\ud800b"`, 1)
	for name, c := range map[string]struct {
		body string
		want int
		code string
	}{
		"not json":        {`{"schema":`, 400, "not_json"},
		"not an object":   {`[1,2]`, 400, "not_object"},
		"no schema":       {`{"id":"x"}`, 422, "no_schema"},
		"unknown schema":  {`{"schema":"nope/1"}`, 422, "unknown_schema"},
		"violates schema": {`{"schema":"xkl.annotation/1","extra":1}`, 422, "additionalProperties"},
		"lone surrogate":  {surrogate, 422, "invalid_string"},
	} {
		if name == "lone surrogate" && !strings.Contains(c.body, `\ud800`) {
			t.Fatal("the escape was turned into a character")
		}
		w := g.do("PUT", obj(objKey), c.body, "If-None-Match", "*")
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d: %s", name, w.Code, c.want, w.Body.String())
			continue
		}
		if !strings.Contains(w.Body.String(), `"`+c.code+`"`) {
			t.Errorf("%s: no problem %q in %s", name, c.code, w.Body.String())
		}
	}
	// Every problem, with its location.
	w := g.do("PUT", obj(objKey), `{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001","recording":{"name":"c","sample_rate":16000,"total_samples":0},"tiers":[],"e1":1,"e2":2}`, "If-None-Match", "*")
	status(t, w, 422)
	var ptrs []string
	for _, p := range decode(t, w)["problems"].([]any) {
		ptrs = append(ptrs, p.(map[string]any)["pointer"].(string))
	}
	if strings.Join(ptrs, " ") != "/e1 /e2" {
		t.Errorf("%v", ptrs)
	}
	if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
		t.Error("a refused document was stored")
	}
}

func TestContentTypeMustBeJSON(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", "multipart/form-data", "-", "application/jsonx"} {
		if w := g.do("PUT", obj(objKey), annot("x"), "If-None-Match", "*", "Content-Type", ct); w.Code != 415 {
			t.Errorf("%q: %d", ct, w.Code)
		}
	}
	status(t, g.do("PUT", obj(objKey), annot("x"), "If-None-Match", "*", "Content-Type", "application/json; charset=utf-8"), 201)
}

// countingReader records how much of a body the server asked for.
type countingReader struct {
	n    atomic.Int64
	size int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	if c.n.Load() >= c.size {
		return 0, io.EOF
	}
	k := min(int64(len(p)), c.size-c.n.Load())
	for i := range p[:k] {
		p[i] = ' '
	}
	c.n.Add(k)
	return int(k), nil
}

func TestAnOversizeBodyIsCutOffNotBuffered(t *testing.T) {
	g := newRig(t, object.Options{MaxDocumentBytes: 10_000}, ObjectOptions{})
	// A declared length over the limit is refused without reading.
	big := strings.Repeat(" ", 10_001)
	if w := g.do("PUT", obj(objKey), big, "If-None-Match", "*"); w.Code != 413 {
		t.Errorf("declared: %d", w.Code)
	}
	// ...and without touching the body: the declared length alone decides.
	declared := &countingReader{size: 1 << 30}
	dr := httptest.NewRequest("PUT", obj(objKey), declared)
	dr.ContentLength = 1 << 30
	dr.Header.Set("X-Test-User", "alice")
	dr.Header.Set("Content-Type", "application/json")
	dr.Header.Set("If-None-Match", "*")
	dw := httptest.NewRecorder()
	g.h.ServeHTTP(dw, dr)
	if dw.Code != 413 || declared.n.Load() != 0 {
		t.Errorf("declared 1 GiB: %d, %d bytes read", dw.Code, declared.n.Load())
	}
	// An undeclared length (chunked) is cut off at the limit, not read to the end.
	rd := &countingReader{size: 1 << 30}
	r := httptest.NewRequest("PUT", obj(objKey), rd)
	r.ContentLength = -1
	r.Header.Set("X-Test-User", "alice")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("If-None-Match", "*")
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != 413 {
		t.Errorf("chunked: %d %s", w.Code, w.Body.String())
	}
	if rd.n.Load() > 100_000 {
		t.Errorf("read %d bytes of a 1 GiB body before refusing it", rd.n.Load())
	}
	// The same applies to a dry run.
	if w := g.do("POST", "/api/store/validate/"+objKey, big); w.Code != 413 {
		t.Errorf("validate: %d", w.Code)
	}
	// A document at the limit is fine.
	ok := annot(strings.Repeat("n", 9000))
	status(t, g.do("PUT", obj(objKey), ok, "If-None-Match", "*"), 201)
}

// --- keys and tenancy -----------------------------------------------------------------------------------

func TestUsersSeeOnlyTheirOwnTree(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	status(t, g.do("PUT", obj(objKey), annot("alices"), "If-None-Match", "*", "X-Test-User", "alice"), 201)
	if _, err := g.st.Stat(context.Background(), "users/alice/"+objKey); err != nil {
		t.Error("not stored under the user's root:", err)
	}
	status(t, g.do("GET", obj(objKey), "", "X-Test-User", "bob"), 404)
	status(t, g.do("GET", "/api/store/history/"+objKey, "", "X-Test-User", "bob"), 404)
	status(t, g.do("DELETE", obj(objKey), "", "X-Test-User", "bob", "If-Match", `"1"`), 404)
	if n := len(decode(t, g.do("GET", "/api/store/list", "", "X-Test-User", "bob"))["objects"].([]any)); n != 0 {
		t.Errorf("bob lists %d of alice's objects", n)
	}
	// Bob writing the same key makes his own object, revision 1.
	status(t, g.do("PUT", obj(objKey), annot("bobs"), "If-None-Match", "*", "X-Test-User", "bob"), 201)
	if !strings.Contains(g.do("GET", obj(objKey), "", "X-Test-User", "alice").Body.String(), "alices") {
		t.Error("bob changed alice's object")
	}
}

func TestAClientCannotNameAnotherUsersPrefix(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	status(t, g.do("PUT", obj(objKey), annot("alices"), "If-None-Match", "*", "X-Test-User", "alice"), 201)
	for _, p := range []string{
		"/api/store/objects/../alice/" + objKey, "/api/store/objects/%2e%2e/alice/" + objKey,
		"/api/store/objects/..%2Falice/" + objKey, "/api/store/objects/%2e%2e%2falice%2f" + objKey,
		"/api/store/objects/users/alice/" + objKey, // inside bob's own tree: a different, empty place
	} {
		w := g.do("GET", p, "", "X-Test-User", "bob")
		if w.Code == 200 || strings.Contains(w.Body.String(), "alices") {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
	}
	for _, p := range []string{"/api/store/list?prefix=../alice", "/api/store/list?prefix=..%2Falice", "/api/store/list?prefix=./../alice"} {
		w := g.do("GET", p, "", "X-Test-User", "bob")
		if w.Code == 200 && strings.Contains(w.Body.String(), "clip") {
			t.Errorf("%s leaked: %s", p, w.Body.String())
		}
	}
	// And writes the same way: nothing lands in alice's tree.
	g.do("PUT", "/api/store/objects/../alice/evil.json", annot("evil"), "X-Test-User", "bob", "If-None-Match", "*")
	if _, err := g.st.Stat(context.Background(), "users/alice/evil.json"); err == nil {
		t.Error("bob wrote into alice's tree")
	}
}

func TestPrefixesOfUserIdsDoNotLeak(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	status(t, g.do("PUT", obj("x.json"), annot("ab"), "If-None-Match", "*", "X-Test-User", "ab"), 201)
	if n := len(decode(t, g.do("GET", "/api/store/list", "", "X-Test-User", "a"))["objects"].([]any)); n != 0 {
		t.Errorf("user a lists %d objects of user ab", n)
	}
}

func TestAnIdentityThatCannotBeARootIsRefused(t *testing.T) {
	for _, id := range []string{"a/b", "..", "a/../b", "CON", "x:y", ""} {
		g := newRig(t, object.Options{}, ObjectOptions{})
		w := g.do("PUT", obj("x.json"), annot("x"), "If-None-Match", "*", "X-Test-User", id)
		if id == "" {
			if w.Code != 401 {
				t.Errorf("empty: %d", w.Code)
			}
			continue
		}
		if w.Code != 500 || strings.Contains(w.Body.String(), id) {
			t.Errorf("%q: %d %s", id, w.Code, w.Body.String())
		}
		if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
			t.Errorf("%q: something was written: %v", id, infos)
		}
	}
}

func TestTheServersAreaAndBadKeysAreRefused(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "x")
	for _, k := range []string{".xkl/x.json", "corpora/c1/.xkl/history/clip.annot.json/0000000000000009.json", "a/.xkl"} {
		for _, m := range [][2]string{{"PUT", annot("forged")}, {"GET", ""}, {"DELETE", ""}} {
			w := g.do(m[0], obj(k), m[1], "If-Match", `"1"`)
			if w.Code != 403 {
				t.Errorf("%s %s: %d", m[0], k, w.Code)
			}
		}
		if w := g.do("GET", "/api/store/history/"+k, ""); w.Code != 403 {
			t.Errorf("history %s: %d", k, w.Code)
		}
	}
	for _, k := range []string{"CON", "a:b", "a%5Cb", "a/b.", "a%00b", ".tmp-x"} {
		if w := g.do("PUT", obj(k), annot("x"), "If-None-Match", "*"); w.Code != 400 {
			t.Errorf("%q: %d %s", k, w.Code, w.Body.String())
		}
	}
	if w := g.do("GET", "/api/store/objects/", ""); w.Code == 200 {
		t.Errorf("an empty key: %d", w.Code)
	}
	// A folder cannot also be an object, nor an object a folder.
	g.create("d.json/x.json", "x")
	if w := g.do("PUT", obj("d.json"), annot("x"), "If-None-Match", "*"); w.Code != 409 {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	if w := g.do("PUT", obj(objKey+"/x.json"), annot("x"), "If-None-Match", "*"); w.Code != 409 {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	// Only *.json is an object's name; a recording has its own routes.
	if w := g.do("PUT", obj("corpora/c1/clip.wav"), annot("x"), "If-None-Match", "*"); w.Code != 400 {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

func TestSchemaPolicyIs403(t *testing.T) {
	g := newRig(t, object.Options{Allow: func(k, id string) bool { return !strings.HasPrefix(k, "users/alice/workspaces/") }}, ObjectOptions{})
	if w := g.do("PUT", obj("workspaces/w.json"), annot("x"), "If-None-Match", "*"); w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
}

func TestClientHeadersAreChecked(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, h := range [][]string{{"X-Client-Name", "n"}, {"X-Client-Version", "1"}, {"X-Client-Name", "n\x01", "X-Client-Version", "1"}, {"X-Source", strings.Repeat("s", 2000)}} {
		args := append([]string{"If-None-Match", "*"}, h...)
		if w := g.do("PUT", obj(objKey), annot("x"), args...); w.Code != 400 {
			t.Errorf("%q: %d", h, w.Code)
		}
	}
}

func TestMethodsOutsideTheTableAreRefused(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, m := range []string{"PATCH", "POST", "OPTIONS"} {
		if w := g.do(m, obj(objKey), ""); w.Code != 405 {
			t.Errorf("%s: %d", m, w.Code)
		}
	}
	if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
		t.Error("wrote")
	}
}

// --- server faults ------------------------------------------------------------------------------------------

func TestAServerFaultTellsTheClientNothingAndTheLogEverything(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "one")
	// A hand edit that the service reports as damage.
	if _, err := g.st.Put(context.Background(), "users/alice/"+objKey, strings.NewReader(`{"schema":"xkl.annotation/1"}`)); err != nil {
		t.Fatal(err)
	}
	for _, rt := range []struct{ m, p, b string }{{"GET", obj(objKey), ""}, {"PUT", obj(objKey), annot("two")}} {
		w := g.do(rt.m, rt.p, rt.b, "If-Match", `"1"`)
		if w.Code != 500 {
			t.Errorf("%s: %d", rt.m, w.Code)
			continue
		}
		body := w.Body.String()
		for _, leak := range []string{"damaged", "provenance", "users/alice", g.st.Root(), "differs", "corrupt"} {
			if strings.Contains(body, leak) {
				t.Errorf("%s leaks %q: %s", rt.m, leak, body)
			}
		}
	}
	if !strings.Contains(g.logs.String(), "damaged") {
		t.Errorf("the fault was not logged: %q", g.logs.String())
	}
}

func TestACancelledRequestIs503(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("GET", obj(objKey), nil).WithContext(ctx)
	r.Header.Set("X-Test-User", "alice")
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

// --- composition ------------------------------------------------------------------------------------------

func TestWithoutObjectsThereAreNoObjectRoutes(t *testing.T) {
	h, _ := newServer(t, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/store/list", nil))
	if w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}

func TestStaticUserAndLocalRoot(t *testing.T) {
	st, _ := store.OpenLocal(t.TempDir())
	api := NewObjectAPI(object.New(st, object.Options{}), ObjectOptions{Auth: StaticUser(object.Identity{UserID: "me"}), Root: LocalRoot})
	mux := http.NewServeMux()
	api.Mount(mux)
	r := httptest.NewRequest("PUT", obj("a/b.json"), strings.NewReader(annot("x")))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("If-None-Match", "*")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	status(t, w, 201)
	if _, err := st.Stat(context.Background(), "a/b.json"); err != nil {
		t.Errorf("the desktop tree is the store itself: %v", err)
	}
	if _, err := UserRoot(object.Identity{UserID: "a/b"}); err == nil {
		t.Error("a slash in a user id would name a place in another tree")
	}
	if got, err := UserRoot(object.Identity{UserID: "u1"}); err != nil || got != "users/u1/" {
		t.Errorf("%q %v", got, err)
	}
}

func TestASlowBodyIsNotWaitedForForever(t *testing.T) {
	old := bodyReadTimeout
	bodyReadTimeout = 300 * time.Millisecond
	defer func() { bodyReadTimeout = old }()
	g := newRig(t, object.Options{}, ObjectOptions{})
	srv := httptest.NewServer(g.h)
	defer srv.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// Promise 1000 bytes and send 10.
	fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: x\r\nX-Test-User: alice\r\nContent-Type: application/json\r\nIf-None-Match: *\r\nContent-Length: 1000\r\n\r\n{\"schema\":", obj(objKey))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	start := time.Now()
	line, _ := bufio.NewReader(conn).ReadString('\n')
	if time.Since(start) > 3*time.Second {
		t.Fatalf("the server waited %v for a body that was not coming", time.Since(start))
	}
	if line != "" && !strings.Contains(line, " 4") {
		t.Errorf("%q", line)
	}
	if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
		t.Error("a half body was stored")
	}
}

// Found by the Copilot review of PR #10.

func TestEvenARefusedMethodCarriesTheHeaders(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, c := range []struct{ m, p string }{
		{"PATCH", obj(objKey)}, {"POST", obj(objKey)}, {"DELETE", "/api/store/list"}, {"GET", "/api/store/nowhere"}, {"PUT", "/api/schemas"},
		{"GET", "/api/store/objects/../x"}, // redirected by the mux before any handler
	} {
		w := g.do(c.m, c.p, "")
		if w.Code == 200 {
			t.Errorf("%s %s: %d", c.m, c.p, w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s (%d): %v", c.m, c.p, w.Code, w.Header())
		}
	}
	// The other routes of the server are not touched.
	w := g.do("GET", "/api/health", "")
	if w.Header().Get("Cache-Control") == "no-store" {
		t.Error("the headers were applied to routes outside the object API")
	}
}

func TestDeleteAndRestoreSayTheNewRevisionInTheHeaders(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	g.create(objKey, "one")
	w := g.do("DELETE", obj(objKey), "", "If-Match", `"1"`)
	status(t, w, 200)
	if w.Header().Get("X-Revision") != "2" || w.Header().Get("ETag") != `"2"` {
		t.Errorf("delete: %v", w.Header())
	}
	w = g.do("POST", "/api/store/restore/"+objKey+"?rev=1", "", "If-Match", `"2"`)
	status(t, w, 200)
	if w.Header().Get("X-Revision") != "3" || w.Header().Get("ETag") != `"3"` {
		t.Errorf("restore: %v", w.Header())
	}
}

func TestTheBodyDeadlineDoesNotOutliveTheRequest(t *testing.T) {
	old := bodyReadTimeout
	bodyReadTimeout = 300 * time.Millisecond
	defer func() { bodyReadTimeout = old }()
	g := newRig(t, object.Options{}, ObjectOptions{})
	srv := httptest.NewServer(g.h)
	defer srv.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rd := bufio.NewReader(conn)
	body := annot("keep-alive")
	fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: x\r\nX-Test-User: alice\r\nContent-Type: application/json\r\nIf-None-Match: *\r\nContent-Length: %d\r\n\r\n%s", obj(objKey), len(body), body)
	resp, err := http.ReadResponse(rd, nil)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("%v %v", resp, err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	// The client is idle for longer than the body deadline, then reuses the connection.
	time.Sleep(700 * time.Millisecond)
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: x\r\nX-Test-User: alice\r\n\r\n", obj(objKey))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	resp, err = http.ReadResponse(rd, nil)
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("the connection was cut by a deadline left over from the first request: %v %v", resp, err)
	}
}
