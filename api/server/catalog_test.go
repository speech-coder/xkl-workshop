package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/catalog"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// newCatalogRig is the routes over services that tell a catalog of every change.
func newCatalogRig(t *testing.T, maxListed int) (*rig, *catalog.Catalog) {
	t.Helper()
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Open(filepath.Join(t.TempDir(), "c.db"), catalog.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	g := newRigOn(t, st, object.Options{Recorder: cat}, ObjectOptions{
		Blobs:   blob.New(st, blob.Options{MaxBytes: 1 << 20, Recorder: cat}),
		Catalog: cat, MaxListed: maxListed,
	})
	return g, cat
}

func listKeys(t *testing.T, m map[string]any) []string {
	t.Helper()
	var out []string
	for _, o := range m["objects"].([]any) {
		out = append(out, o.(map[string]any)["key"].(string))
	}
	return out
}

func TestTheListingIsPagedByACursor(t *testing.T) {
	g, _ := newCatalogRig(t, 1000)
	for i := 0; i < 11; i++ {
		g.create(fmt.Sprintf("corpora/c1/k%02d.json", i), "x")
	}
	status(t, g.upload("corpora/c1/rec.wav", wavBytes(300)), 201)
	g.create("corpora/c2/other.json", "x")

	var seen []string
	after := ""
	for pages := 0; pages < 20; pages++ {
		u := "/api/store/list?prefix=corpora/c1&limit=4"
		if after != "" {
			u += "&after=" + after
		}
		w := g.do("GET", u, "")
		status(t, w, 200)
		m := decode(t, w)
		seen = append(seen, listKeys(t, m)...)
		next, _ := m["next"].(string)
		if (next != "") != (m["truncated"] == true) {
			t.Fatalf("next %q but truncated %v", next, m["truncated"])
		}
		if next == "" {
			break
		}
		after = next
	}
	if len(seen) != 12 || seen[0] != "corpora/c1/k00.json" || seen[11] != "corpora/c1/rec.wav" {
		t.Errorf("%v", seen)
	}
	// Fields a client needs.
	m := decode(t, g.do("GET", "/api/store/list?prefix=corpora/c2", ""))
	o := m["objects"].([]any)[0].(map[string]any)
	if o["kind"] != "object" || o["rev"] != 1.0 || len(o["sha256"].(string)) != 64 || o["size"].(float64) < 100 || o["modified"] == "" {
		t.Errorf("%v", o)
	}
	// The server's area and deleted objects are not listed.
	status(t, g.do("DELETE", obj("corpora/c2/other.json"), "", "If-Match", `"1"`), 200)
	if k := listKeys(t, decode(t, g.do("GET", "/api/store/list?prefix=corpora/c2", ""))); len(k) != 0 {
		t.Errorf("%v", k)
	}
	for _, k := range listKeys(t, decode(t, g.do("GET", "/api/store/list", ""))) {
		if strings.Contains(strings.ToLower(k), ".xkl") {
			t.Errorf("the server's area is listed: %s", k)
		}
	}
	// A limit is capped at the operator's maximum, and bad ones refused.
	g2, _ := newCatalogRig(t, 2)
	for i := 0; i < 5; i++ {
		g2.create(fmt.Sprintf("k%d.json", i), "x")
	}
	if n := len(listKeys(t, decode(t, g2.do("GET", "/api/store/list?limit=100", "")))); n != 2 {
		t.Errorf("a limit above the cap gave %d", n)
	}
	for _, q := range []string{"limit=0", "limit=-1", "limit=abc"} {
		if w := g.do("GET", "/api/store/list?"+q, ""); w.Code != 400 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
	for _, p := range []string{"prefix=.xkl", "prefix=a/.XKL", "prefix=../x", "prefix=a//b"} {
		if w := g.do("GET", "/api/store/list?"+p, ""); w.Code != 403 && w.Code != 400 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func TestListingAndFeedsAreEachUsersOwn(t *testing.T) {
	g, _ := newCatalogRig(t, 1000)
	status(t, g.do("PUT", obj("a.json"), annot("alices"), "If-None-Match", "*"), 201)
	status(t, g.do("PUT", obj("b.json"), annot("bobs"), "If-None-Match", "*", "X-Test-User", "bob"), 201)
	status(t, g.do("PUT", obj("c.json"), annot("abs"), "If-None-Match", "*", "X-Test-User", "ab"), 201)
	if k := listKeys(t, decode(t, g.do("GET", "/api/store/list", ""))); strings.Join(k, ",") != "a.json" {
		t.Errorf("alice lists %v", k)
	}
	if k := listKeys(t, decode(t, g.do("GET", "/api/store/list", "", "X-Test-User", "bob"))); strings.Join(k, ",") != "b.json" {
		t.Errorf("bob lists %v", k)
	}
	// "a" is a prefix of "ab" and must not see their files.
	if k := listKeys(t, decode(t, g.do("GET", "/api/store/list", "", "X-Test-User", "a"))); len(k) != 0 {
		t.Errorf("a lists %v", k)
	}
	feed := func(user string) []any {
		w := g.do("GET", "/api/store/changes", "", "X-Test-User", user)
		status(t, w, 200)
		return decode(t, w)["changes"].([]any)
	}
	if f := feed("alice"); len(f) != 1 || f[0].(map[string]any)["key"] != "a.json" {
		t.Errorf("%v", f)
	}
	if f := feed("bob"); len(f) != 1 || f[0].(map[string]any)["key"] != "b.json" {
		t.Errorf("%v", f)
	}
	if f := feed("a"); len(f) != 0 {
		t.Errorf("user a's feed holds %v", f)
	}
	// A cursor that reaches into another's keys finds nothing of theirs.
	w := g.do("GET", "/api/store/list?after=../bob/b.json", "")
	if k := listKeys(t, decode(t, w)); strings.Contains(strings.Join(k, ","), "b.json") {
		t.Errorf("%v", k)
	}
}

func TestTheChangeFeed(t *testing.T) {
	g, cat := newCatalogRig(t, 1000)
	g.create("a.json", "one")
	status(t, g.upload("r.wav", wavBytes(400)), 201)
	status(t, g.do("PUT", obj("a.json"), annot("two"), "If-Match", `"1"`), 200)
	status(t, g.do("DELETE", obj("a.json"), "", "If-Match", `"2"`), 200)

	w := g.do("GET", "/api/store/changes", "")
	status(t, w, 200)
	m := decode(t, w)
	if m["epoch"] != cat.Epoch() || m["more"] != false {
		t.Errorf("%v", m)
	}
	ch := m["changes"].([]any)
	// Each name once, in its newest state, oldest change first: the recording, then the deletion.
	if len(ch) != 2 {
		t.Fatalf("%v", ch)
	}
	r, d := ch[0].(map[string]any), ch[1].(map[string]any)
	if r["key"] != "r.wav" || r["kind"] != "blob" || r["deleted"] != false || len(r["sha256"].(string)) != 64 ||
		d["key"] != "a.json" || d["deleted"] != true || d["rev"] != 3.0 || d["seq"].(float64) <= r["seq"].(float64) {
		t.Errorf("%v", ch)
	}
	cursor := uint64(m["cursor"].(float64))
	// Since the cursor, nothing; after one more change, only that.
	if c := decode(t, g.do("GET", fmt.Sprintf("/api/store/changes?since=%d&epoch=%s", cursor, cat.Epoch()), ""))["changes"].([]any); len(c) != 0 {
		t.Errorf("%v", c)
	}
	g.create("b.json", "x")
	c := decode(t, g.do("GET", fmt.Sprintf("/api/store/changes?since=%d&epoch=%s", cursor, cat.Epoch()), ""))["changes"].([]any)
	if len(c) != 1 || c[0].(map[string]any)["key"] != "b.json" {
		t.Errorf("%v", c)
	}
	// Paging.
	for i := 0; i < 5; i++ {
		g.create(fmt.Sprintf("p%d.json", i), "x")
	}
	var n int
	since := uint64(0)
	for pages := 0; pages < 20; pages++ {
		m := decode(t, g.do("GET", fmt.Sprintf("/api/store/changes?since=%d&limit=3", since), ""))
		n += len(m["changes"].([]any))
		since = uint64(m["cursor"].(float64))
		if m["more"] != true {
			break
		}
	}
	if n != 8 { // r.wav, a.json (deleted), b.json, p0..p4
		t.Errorf("%d changes over the pages", n)
	}
	for _, q := range []string{"since=abc", "since=-1", "limit=0"} {
		if w := g.do("GET", "/api/store/changes?"+q, ""); w.Code != 400 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
}

func TestACursorFromAnotherLifeOfTheCatalogIsGone(t *testing.T) {
	g, cat := newCatalogRig(t, 1000)
	g.create("a.json", "x")
	w := g.do("GET", "/api/store/changes?since=1&epoch=0123456789abcdef", "")
	status(t, w, 410)
	if m := decode(t, w); m["epoch"] != cat.Epoch() {
		t.Errorf("the new epoch is not offered: %v", m)
	}
	status(t, g.do("GET", "/api/store/changes?since=0", ""), 200) // starting needs no epoch
}

func TestUsageIsWhatTheCallerHoldsHistoryIncluded(t *testing.T) {
	g, _ := newCatalogRig(t, 1000)
	usage := func(user string) float64 {
		w := g.do("GET", "/api/store/usage", "", "X-Test-User", user)
		status(t, w, 200)
		return decode(t, w)["bytes"].(float64)
	}
	if usage("alice") != 0 {
		t.Error("a new user holds something")
	}
	g.create("a.json", "x")
	one := usage("alice")
	head := g.do("GET", obj("a.json"), "").Body.Len()
	if one != float64(2*head) {
		t.Errorf("usage %v, want the head (%d) and its history copy", one, head)
	}
	status(t, g.upload("r.wav", wavBytes(5000)), 201)
	if usage("alice") != one+5000 {
		t.Errorf("%v", usage("alice"))
	}
	if usage("bob") != 0 {
		t.Error("bob holds alice's bytes")
	}
	status(t, g.do("DELETE", blobURL("r.wav"), ""), 204)
	if usage("alice") != one {
		t.Errorf("a deleted recording is still counted: %v", usage("alice"))
	}
}

func TestWithoutACatalogThereIsNoFeedAndTheListingStillWorks(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, p := range []string{"/api/store/changes", "/api/store/usage"} {
		w := httptest.NewRecorder()
		g.h.ServeHTTP(w, newReq(p))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	g.create("a.json", "x")
	if k := listKeys(t, decode(t, g.do("GET", "/api/store/list", ""))); len(k) != 1 {
		t.Errorf("%v", k)
	}
	for _, rt := range []string{"/api/store/changes", "/api/store/usage"} {
		if w := g.do("GET", rt, "", "X-Test-User", "-"); w.Code != 404 && w.Code != 401 {
			t.Errorf("%d", w.Code)
		}
	}
}

func newReq(path string) *http.Request {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("X-Test-User", "alice")
	return r
}

func TestTheCatalogRoutesNeedAnIdentity(t *testing.T) {
	g, _ := newCatalogRig(t, 1000)
	for _, p := range []string{"/api/store/changes", "/api/store/usage", "/api/store/list"} {
		w := g.do("GET", p, "", "X-Test-User", "-")
		if w.Code != 401 || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v", p, w.Code, w.Header())
		}
	}
}

// --- quota ----------------------------------------------------------------------------

func newQuotaRig(t *testing.T, limit func(string) int64) (*rig, *catalog.Catalog) {
	t.Helper()
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Open(filepath.Join(t.TempDir(), "c.db"), catalog.Options{Limit: limit, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	g := newRigOn(t, st, object.Options{Recorder: cat, Quota: cat}, ObjectOptions{
		Blobs:   blob.New(st, blob.Options{MaxBytes: 64 << 20, Recorder: cat, Quota: cat}),
		Catalog: cat,
	})
	return g, cat
}

func TestAFullUserGets507WithTheNumbers(t *testing.T) {
	g, _ := newQuotaRig(t, func(string) int64 { return 6000 })
	status(t, g.upload("a.wav", wavBytes(3000)), 201)
	w := g.upload("b.wav", wavBytes(5000))
	status(t, w, 507)
	m := decode(t, w)
	if m["limit"] != 6000.0 || m["used"].(float64) < 3000 || m["error"] != "storage quota exceeded" {
		t.Errorf("%v", m)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%v", w.Header())
	}
	if _, err := g.st.Stat(context.Background(), "users/alice/b.wav"); err == nil {
		t.Error("a refused upload was stored")
	}
	// A document that does not fit is refused the same way, and leaves nothing.
	g2, _ := newQuotaRig(t, func(string) int64 { return 300 })
	w = g2.do("PUT", obj("a.json"), annot("x"), "If-None-Match", "*")
	status(t, w, 507)
	if infos, _ := g2.st.List(context.Background(), ""); len(infos) != 0 {
		t.Errorf("%v", infos)
	}
}

func TestDeletingFreesRoomAndIsNeverRefused(t *testing.T) {
	limit := int64(10_000)
	g, _ := newQuotaRig(t, func(string) int64 { return limit })
	status(t, g.upload("a.wav", wavBytes(6000)), 201)
	g.create("a.json", "x")
	status(t, g.upload("b.wav", wavBytes(6000)), 507)
	// The operator lowers the limit under what is held: deleting still works.
	limit = 100
	status(t, g.do("DELETE", blobURL("a.wav"), ""), 204)
	status(t, g.do("DELETE", obj("a.json"), "", "If-Match", `"1"`), 200)
	// And nothing can be added until the user is back under it.
	status(t, g.upload("c.wav", wavBytes(500)), 507)
	limit = 100_000
	status(t, g.upload("c.wav", wavBytes(500)), 201)
}

func TestEachUserHasTheirOwnRoom(t *testing.T) {
	g, _ := newQuotaRig(t, func(string) int64 { return 6000 })
	status(t, g.upload("a.wav", wavBytes(5000)), 201)
	status(t, g.upload("b.wav", wavBytes(5000)), 507)
	status(t, g.upload("a.wav", wavBytes(5000), "X-Test-User", "bob"), 201) // bob's own allowance
	// And the usage route says what each holds.
	for user, want := range map[string]float64{"alice": 5000, "bob": 5000} {
		w := g.do("GET", "/api/store/usage", "", "X-Test-User", user)
		if decode(t, w)["bytes"] != want {
			t.Errorf("%s: %s", user, w.Body.String())
		}
	}
}

func TestAnOversizeUploadIsStoppedMidStreamOverHTTP(t *testing.T) {
	g, _ := newQuotaRig(t, func(string) int64 { return 1 << 20 })
	src := &countingSource{size: 1 << 30}
	r := httptest.NewRequest("PUT", blobURL("big.wav"), src)
	r.ContentLength = -1
	for k, v := range map[string]string{"X-Test-User": "alice", "Content-Type": "audio/wav", "If-None-Match": "*"} {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != 507 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if src.n.Load() > 2<<20 {
		t.Errorf("read %d bytes of an upload with room for 1 MiB", src.n.Load())
	}
}

func TestNoLimitMeansTheRoutesNeverRefuse(t *testing.T) {
	g, _ := newQuotaRig(t, nil)
	status(t, g.upload("a.wav", wavBytes(200_000)), 201)
	g.create("a.json", "x")
}

func TestADeclaredUploadThatDoesNotFitIsRefusedWithoutReadingIt(t *testing.T) {
	g, _ := newQuotaRig(t, func(string) int64 { return 1 << 20 })
	src := &countingSource{size: 10 << 20}
	r := httptest.NewRequest("PUT", blobURL("big.wav"), src)
	r.ContentLength = 10 << 20
	for k, v := range map[string]string{"X-Test-User": "alice", "Content-Type": "audio/wav", "If-None-Match": "*"} {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != 507 || src.n.Load() != 0 {
		t.Errorf("%d, %d bytes read", w.Code, src.n.Load())
	}
}
