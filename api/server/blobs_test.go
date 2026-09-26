package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

const wavKey = "corpora/c1/clip.wav"

func wavBytes(n int) []byte {
	b := make([]byte, n)
	copy(b, "RIFF\x00\x00\x00\x00WAVE")
	for i := 12; i < n; i++ {
		b[i] = byte(i * 13)
	}
	return b
}

func blobURL(k string) string { return "/api/store/blobs/" + k }

func (g *rig) upload(k string, data []byte, kv ...string) *httptest.ResponseRecorder {
	g.t.Helper()
	r := httptest.NewRequest("PUT", blobURL(k), bytes.NewReader(data))
	r.Header.Set("X-Test-User", "alice")
	r.Header.Set("Content-Type", "audio/wav")
	r.Header.Set("If-None-Match", "*")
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

func TestUploadDownloadDelete(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	data := wavBytes(50_000)
	w := g.upload(wavKey, data)
	status(t, w, 201)
	sum := sha256.Sum256(data)
	m := decode(t, w)
	if m["size"] != 50000.0 || m["sha256"] != hex.EncodeToString(sum[:]) || m["key"] != wavKey || w.Header().Get("X-Content-SHA256") != m["sha256"] {
		t.Errorf("%v %v", m, w.Header())
	}
	if _, err := g.st.Stat(context.Background(), "users/alice/"+wavKey); err != nil {
		t.Error("not under the user's root:", err)
	}

	w = g.do("GET", blobURL(wavKey), "")
	status(t, w, 200)
	if !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != "audio/wav" || w.Header().Get("Accept-Ranges") != "bytes" ||
		w.Header().Get("Content-Length") != "50000" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%v", w.Header())
	}

	w = g.do("HEAD", blobURL(wavKey), "")
	status(t, w, 200)
	if w.Body.Len() != 0 || w.Header().Get("Content-Length") != "50000" {
		t.Errorf("HEAD: %d body bytes, %v", w.Body.Len(), w.Header())
	}

	// It shows in the listing, and the object routes will not touch it.
	items := decode(t, g.do("GET", "/api/store/list", ""))["objects"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["size"] != 50000.0 {
		t.Errorf("%v", items)
	}
	if w := g.do("GET", obj(wavKey), ""); w.Code != 400 {
		t.Errorf("object route on a recording: %d", w.Code)
	}

	status(t, g.do("DELETE", blobURL(wavKey), ""), 204)
	status(t, g.do("GET", blobURL(wavKey), ""), 404)
	status(t, g.do("DELETE", blobURL(wavKey), ""), 404)
}

func TestRanges(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	data := wavBytes(10_000)
	status(t, g.upload(wavKey, data), 201)
	for _, c := range []struct {
		hdr      string
		code     int
		from, to int
		cr       string
	}{
		{"bytes=0-99", 206, 0, 100, "bytes 0-99/10000"},
		{"bytes=5000-", 206, 5000, 10000, "bytes 5000-9999/10000"},
		{"bytes=-100", 206, 9900, 10000, "bytes 9900-9999/10000"},
		{"bytes=9999-9999", 206, 9999, 10000, "bytes 9999-9999/10000"},
		{"bytes=9000-20000", 206, 9000, 10000, "bytes 9000-9999/10000"},
	} {
		w := g.do("GET", blobURL(wavKey), "", "Range", c.hdr)
		if w.Code != c.code || !bytes.Equal(w.Body.Bytes(), data[c.from:c.to]) || w.Header().Get("Content-Range") != c.cr {
			t.Errorf("%s: %d %q %d bytes", c.hdr, w.Code, w.Header().Get("Content-Range"), w.Body.Len())
		}
	}
	if w := g.do("GET", blobURL(wavKey), "", "Range", "bytes=10000-"); w.Code != 416 {
		t.Errorf("past the end: %d", w.Code)
	}
	if w := g.do("GET", blobURL(wavKey), "", "Range", "bytes=abc"); w.Code != 416 && w.Code != 200 {
		t.Errorf("garbage: %d", w.Code)
	}
	// Conditional: the ETag round-trips to a 304, and If-Range with a stale tag gives the whole file.
	etag := g.do("GET", blobURL(wavKey), "").Header().Get("ETag")
	if !strings.HasPrefix(etag, `W/"`) {
		t.Fatalf("etag %q", etag)
	}
	if w := g.do("GET", blobURL(wavKey), "", "If-None-Match", etag); w.Code != 304 {
		t.Errorf("If-None-Match: %d", w.Code)
	}
	if w := g.do("GET", blobURL(wavKey), "", "Range", "bytes=0-9", "If-Range", `"stale"`); w.Code != 200 || w.Body.Len() != 10000 {
		t.Errorf("stale If-Range: %d %d", w.Code, w.Body.Len())
	}
}

func TestARangeReadsOnlyTheRange(t *testing.T) {
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	spy := &spyStore{Store: st}
	g := newRigOn(t, st, object.Options{}, ObjectOptions{Blobs: blob.New(spy, blob.Options{MaxBytes: 64 << 20})})
	if _, err := st.Put(context.Background(), "users/alice/big.wav", io.MultiReader(bytes.NewReader(wavBytes(12)), io.LimitReader(zeroReader{}, 32<<20))); err != nil {
		t.Fatal(err)
	}
	w := g.do("GET", blobURL("big.wav"), "", "Range", "bytes=30000000-30001023")
	if w.Code != 206 || w.Body.Len() != 1024 {
		t.Fatalf("%d %d", w.Code, w.Body.Len())
	}
	if n := spy.served.Load(); n > 1<<20 {
		t.Errorf("the store served %d bytes for a 1 KiB range of a 32 MiB file", n)
	}
	// The same through a whole-file read is the whole file: the spy works.
	spy.served.Store(0)
	g.do("GET", blobURL("big.wav"), "")
	if n := spy.served.Load(); n < 32<<20 {
		t.Errorf("the spy saw only %d bytes of a whole read", n)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// spyStore counts the bytes read out of the store.
type spyStore struct {
	store.Store
	served atomic.Int64
}

type spyReader struct {
	io.ReadCloser
	n *atomic.Int64
}

func (s spyReader) Read(p []byte) (int, error) {
	k, err := s.ReadCloser.Read(p)
	s.n.Add(int64(k))
	return k, err
}

func (s *spyStore) GetRange(ctx context.Context, k string, off, n int64) (io.ReadCloser, store.Info, error) {
	rc, info, err := s.Store.GetRange(ctx, k, off, n)
	if err != nil {
		return nil, info, err
	}
	return spyReader{rc, &s.served}, info, nil
}

// --- what is refused ---------------------------------------------------------------------------

func TestUploadPreconditionsAndTypes(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	data := wavBytes(1000)
	if w := g.upload(wavKey, data, "If-None-Match", "-"); w.Code != 428 {
		t.Errorf("no precondition: %d", w.Code)
	}
	for _, v := range []string{"x", `"1"`, "W/*"} {
		if w := g.upload(wavKey, data, "If-None-Match", v); w.Code != 400 {
			t.Errorf("If-None-Match %s: %d", v, w.Code)
		}
	}
	if w := g.upload(wavKey, data, "If-Match", `"1"`); w.Code != 400 {
		t.Errorf("If-Match: %d", w.Code)
	}
	for _, ct := range []string{"text/plain", "application/json", "text/html", "", "audio/mpeg"} {
		if w := g.upload(wavKey, data, "Content-Type", ct); w.Code != 415 {
			t.Errorf("Content-Type %q: %d", ct, w.Code)
		}
	}
	for _, ct := range []string{"audio/x-wav", "audio/wave", "application/octet-stream", "audio/wav; foo=bar"} {
		k := "t/" + strings.ReplaceAll(ct, "/", "_") + ".wav"
		k = strings.NewReplacer(";", "", " ", "", "=", "").Replace(k)
		if w := g.upload(k, data, "Content-Type", ct); w.Code != 201 {
			t.Errorf("Content-Type %q: %d %s", ct, w.Code, w.Body.String())
		}
	}
	// By name and by content.
	for name, c := range map[string]struct {
		key  string
		data []byte
	}{
		"a document":           {"corpora/c1/x.json", data},
		"a document, any case": {"corpora/c1/x.JSON", data},
		"no extension":         {"corpora/c1/x", data},
		"not a wav":            {"corpora/c1/x.wav", []byte("GIF89a, definitely not audio")},
		"a page":               {"corpora/c1/y.wav", []byte("<html><script>alert(1)</script></html>")},
		"empty":                {"corpora/c1/z.wav", nil},
	} {
		if w := g.upload(c.key, c.data); w.Code != 415 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	for _, k := range []string{"corpora/c1/x.json", "corpora/c1/x", "corpora/c1/x.JSON"} {
		if w := g.do("GET", blobURL(k), ""); w.Code != 415 && w.Code != 404 {
			t.Errorf("GET %s: %d", k, w.Code)
		}
	}
}

func TestUploadingTwiceIs412AndLeavesTheFirst(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	first := wavBytes(2000)
	status(t, g.upload(wavKey, first), 201)
	status(t, g.upload(wavKey, wavBytes(3000)), 412)
	if w := g.do("GET", blobURL(wavKey), ""); !bytes.Equal(w.Body.Bytes(), first) {
		t.Error("the first recording was changed")
	}
	status(t, g.do("DELETE", blobURL(wavKey), ""), 204)
	status(t, g.upload(wavKey, wavBytes(3000)), 201)
}

func TestTheDocumentRoutesCannotReplaceARecordingOrViceVersa(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	status(t, g.upload("a/x.wav", wavBytes(500)), 201)
	g.create("a/doc.json", "x")
	if w := g.do("PUT", obj("a/x.wav"), annot("overwrite"), "If-Match", `"1"`); w.Code != 400 {
		t.Errorf("a document written over a recording: %d", w.Code)
	}
	if w := g.do("PUT", obj("a/x.wav"), annot("create"), "If-None-Match", "*"); w.Code != 400 {
		t.Errorf("%d", w.Code)
	}
	if w := g.upload("a/doc.json", wavBytes(500)); w.Code != 415 {
		t.Errorf("a recording written over a document: %d", w.Code)
	}
	if w := g.do("DELETE", blobURL("a/doc.json"), ""); w.Code != 415 {
		t.Errorf("a document deleted as a blob: %d", w.Code)
	}
	if w := g.do("GET", obj("a/doc.json"), ""); w.Code != 200 {
		t.Errorf("the document is gone: %d", w.Code)
	}
}

func TestOversizeUploadsAreCutOff(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{}) // blob limit 1 MiB
	// Declared: refused without reading.
	src := &countingSource{size: 1 << 30}
	r := httptest.NewRequest("PUT", blobURL(wavKey), src)
	r.ContentLength = 1 << 30
	for k, v := range map[string]string{"X-Test-User": "alice", "Content-Type": "audio/wav", "If-None-Match": "*"} {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != 413 || src.n.Load() != 0 {
		t.Errorf("declared: %d, %d bytes read", w.Code, src.n.Load())
	}
	// Undeclared: cut off at the limit.
	src = &countingSource{size: 1 << 30}
	r = httptest.NewRequest("PUT", blobURL(wavKey), src)
	r.ContentLength = -1
	for k, v := range map[string]string{"X-Test-User": "alice", "Content-Type": "audio/wav", "If-None-Match": "*"} {
		r.Header.Set(k, v)
	}
	w = httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != 413 {
		t.Errorf("undeclared: %d %s", w.Code, w.Body.String())
	}
	if src.n.Load() > 2<<20 {
		t.Errorf("read %d bytes of a 1 GiB upload", src.n.Load())
	}
	if _, err := g.st.Stat(context.Background(), "users/alice/"+wavKey); err == nil {
		t.Error("a cut-off upload was stored")
	}
	// A declared length that lies low is caught by the count.
	big := wavBytes(2 << 20)
	r = httptest.NewRequest("PUT", blobURL(wavKey), bytes.NewReader(big))
	r.ContentLength = 1000
	for k, v := range map[string]string{"X-Test-User": "alice", "Content-Type": "audio/wav", "If-None-Match": "*"} {
		r.Header.Set(k, v)
	}
	w = httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code == 201 {
		if _, err := g.st.Stat(context.Background(), "users/alice/"+wavKey); err == nil {
			info, _ := g.st.Stat(context.Background(), "users/alice/"+wavKey)
			if info.Size > 1<<20 {
				t.Errorf("stored %d bytes past the limit", info.Size)
			}
		}
	}
}

type countingSource struct {
	n    atomic.Int64
	size int64
}

func (c *countingSource) Read(p []byte) (int, error) {
	if c.n.Load() >= c.size {
		return 0, io.EOF
	}
	k := min(int64(len(p)), c.size-c.n.Load())
	copy(p, "RIFF\x00\x00\x00\x00WAVE")
	c.n.Add(k)
	return int(k), nil
}

func TestTenancyOfRecordings(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	status(t, g.upload(wavKey, wavBytes(500)), 201)
	bob := func(m, p string) *httptest.ResponseRecorder { return g.do(m, p, "", "X-Test-User", "bob") }
	status(t, bob("GET", blobURL(wavKey)), 404)
	status(t, bob("DELETE", blobURL(wavKey)), 404)
	for _, p := range []string{"/api/store/blobs/../alice/" + wavKey, "/api/store/blobs/%2e%2e/alice/" + wavKey, "/api/store/blobs/..%2Falice/" + wavKey} {
		if w := bob("GET", p); w.Code == 200 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	if w := g.upload("../alice/evil.wav", wavBytes(100), "X-Test-User", "bob"); w.Code == 201 {
		t.Error("bob wrote out of his tree")
	}
	if _, err := g.st.Stat(context.Background(), "users/alice/evil.wav"); err == nil {
		t.Error("landed in alice's tree")
	}
	// His own copy of the same name is separate.
	status(t, g.upload(wavKey, wavBytes(700), "X-Test-User", "bob"), 201)
	if w := g.do("GET", blobURL(wavKey), ""); w.Header().Get("Content-Length") != "500" {
		t.Errorf("alice's recording changed: %v", w.Header())
	}
}

func TestReservedAndBadNamesForRecordings(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	for _, k := range []string{".xkl/x.wav", "a/.XKL/x.wav", "a/.xkl/history/x.wav"} {
		if w := g.upload(k, wavBytes(100)); w.Code != 403 {
			t.Errorf("upload %s: %d", k, w.Code)
		}
		if w := g.do("GET", blobURL(k), ""); w.Code != 403 {
			t.Errorf("get %s: %d", k, w.Code)
		}
	}
	for _, k := range []string{"CON.wav", "a:b.wav", "a%5Cb.wav", ".tmp-x.wav", "a/b.wav."} {
		if w := g.upload(k, wavBytes(100)); w.Code != 400 && w.Code != 415 {
			t.Errorf("%q: %d", k, w.Code)
		}
	}
	for _, rt := range []struct{ m, p string }{{"GET", blobURL(wavKey)}, {"PUT", blobURL(wavKey)}, {"DELETE", blobURL(wavKey)}} {
		if w := g.do(rt.m, rt.p, "", "X-Test-User", "-"); w.Code != 401 {
			t.Errorf("%s without identity: %d", rt.m, w.Code)
		}
	}
	if w := g.do("PATCH", blobURL(wavKey), ""); w.Code != 405 || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
}

func TestNoBlobRoutesWithoutAService(t *testing.T) {
	st, _ := store.OpenLocal(t.TempDir())
	api := NewObjectAPI(object.New(st, object.Options{}), ObjectOptions{Auth: StaticUser(object.Identity{UserID: "me"}), Root: LocalRoot})
	mux := http.NewServeMux()
	api.Mount(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", blobURL(wavKey), nil))
	if w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}

// --- concurrency and slow clients ----------------------------------------------------------------------

func TestTwoUploadsOfOneNameOneWins(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	var wg sync.WaitGroup
	var created, busy, exists atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch w := g.upload(wavKey, wavBytes(200_000)); w.Code {
			case 201:
				created.Add(1)
			case 409:
				busy.Add(1)
			case 412:
				exists.Add(1)
			default:
				t.Errorf("%d %s", w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	if created.Load() != 1 || created.Load()+busy.Load()+exists.Load() != 12 {
		t.Errorf("%d created, %d busy, %d exists", created.Load(), busy.Load(), exists.Load())
	}
}

func TestAStalledUploadTimesOutAndLeavesNothing(t *testing.T) {
	old := blobIdleTimeout
	blobIdleTimeout = 300 * time.Millisecond
	defer func() { blobIdleTimeout = old }()
	g := newRig(t, object.Options{}, ObjectOptions{})
	srv := httptest.NewServer(g.h)
	defer srv.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: x\r\nX-Test-User: alice\r\nContent-Type: audio/wav\r\nIf-None-Match: *\r\nContent-Length: 100000\r\n\r\nRIFF\x00\x00\x00\x00WAVE", blobURL(wavKey))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	start := time.Now()
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil || time.Since(start) > 3*time.Second {
		t.Fatalf("the server waited %v: %v", time.Since(start), err)
	}
	if resp.StatusCode != 408 && resp.StatusCode != 400 {
		t.Errorf("%d", resp.StatusCode)
	}
	if _, err := g.st.Stat(context.Background(), "users/alice/"+wavKey); err == nil {
		t.Error("a stalled upload was stored")
	}
	// The name is free again.
	status(t, g.upload(wavKey, wavBytes(100)), 201)
}

func TestASlowButSteadyUploadIsNotCutOff(t *testing.T) {
	old := blobIdleTimeout
	blobIdleTimeout = 400 * time.Millisecond
	defer func() { blobIdleTimeout = old }()
	g := newRig(t, object.Options{}, ObjectOptions{})
	srv := httptest.NewServer(g.h)
	defer srv.Close()
	data := wavBytes(6000)
	pr, pw := io.Pipe()
	go func() {
		// Longer in total than the idle timeout, but never idle for it.
		for i := 0; i < len(data); i += 1000 {
			pw.Write(data[i : i+1000])
			time.Sleep(150 * time.Millisecond)
		}
		pw.Close()
	}()
	req, _ := http.NewRequest("PUT", srv.URL+blobURL(wavKey), pr)
	req.Header.Set("X-Test-User", "alice")
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set("If-None-Match", "*")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("%v %v", resp, err)
	}
	rc, _, _ := g.st.Get(context.Background(), "users/alice/"+wavKey)
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, data) {
		t.Errorf("stored %d bytes", len(got))
	}
}

func TestAClientThatHangsUpMidUploadLeavesNothing(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	srv := httptest.NewServer(g.h)
	defer srv.Close()
	conn, _ := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: x\r\nX-Test-User: alice\r\nContent-Type: audio/wav\r\nIf-None-Match: *\r\nContent-Length: 100000\r\n\r\nRIFF\x00\x00\x00\x00WAVEpartial", blobURL(wavKey))
	conn.Close()
	time.Sleep(300 * time.Millisecond)
	if infos, _ := g.st.List(context.Background(), ""); len(infos) != 0 {
		t.Errorf("%v", infos)
	}
	status(t, g.upload(wavKey, wavBytes(100)), 201)
}

func TestManyRangesAreRefused(t *testing.T) {
	g := newRig(t, object.Options{}, ObjectOptions{})
	status(t, g.upload(wavKey, wavBytes(100_000)), 201)
	ranges := func(n int) string {
		var parts []string
		for i := 0; i < n; i++ {
			parts = append(parts, fmt.Sprintf("%d-%d", i*10, i*10))
		}
		return "bytes=" + strings.Join(parts, ",")
	}
	// A player asks for one or a few; a header of thousands is an attack on the
	// store, one open per range.
	if w := g.do("GET", blobURL(wavKey), "", "Range", ranges(maxRanges)); w.Code != 206 {
		t.Errorf("%d ranges: %d", maxRanges, w.Code)
	}
	w := g.do("GET", blobURL(wavKey), "", "Range", ranges(maxRanges+1))
	if w.Code != 416 || w.Header().Get("Content-Range") != "bytes */100000" {
		t.Errorf("%d ranges: %d %v", maxRanges+1, w.Code, w.Header())
	}
	if w := g.do("GET", blobURL(wavKey), "", "Range", ranges(5000)); w.Code != 416 || w.Body.Len() > 1000 {
		t.Errorf("5000 ranges: %d, %d bytes", w.Code, w.Body.Len())
	}
}

// Found by the Copilot review of PR #11.

func TestAFileChangedMidDownloadIsABrokenResponseNotAShortOne(t *testing.T) {
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var replaced atomic.Bool
	hook := &swapStore{Store: st, onRange: func(n int) {
		if n == 3 && replaced.CompareAndSwap(false, true) {
			st.Delete(context.Background(), "users/alice/big.wav")
			st.Put(context.Background(), "users/alice/big.wav", bytes.NewReader(wavBytes(150_000)))
		}
	}}
	g := newRigOn(t, st, object.Options{}, ObjectOptions{Blobs: blob.New(hook, blob.Options{ReadChunk: 10_000})})
	if _, err := st.Put(context.Background(), "users/alice/big.wav", bytes.NewReader(wavBytes(100_000))); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(g.h)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+blobURL("big.wav"), nil)
	req.Header.Set("X-Test-User", "alice")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	// The status was already sent. What matters is that the client can tell:
	// the body ends in an error, and never looks like a complete download.
	if err == nil && int64(len(body)) == resp.ContentLength {
		t.Errorf("a download that hit a replaced file looks complete: %d bytes, status %d", len(body), resp.StatusCode)
	}
	// The log line is written after the connection is dropped, so wait for it.
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(g.logs.String(), "changed") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(g.logs.String(), "changed") {
		t.Errorf("the failure was not logged: %q", g.logs.String())
	}
}

type swapStore struct {
	store.Store
	n       atomic.Int32
	onRange func(n int)
}

func (s *swapStore) GetRange(ctx context.Context, k string, off, n int64) (io.ReadCloser, store.Info, error) {
	s.onRange(int(s.n.Add(1)))
	return s.Store.GetRange(ctx, k, off, n)
}
