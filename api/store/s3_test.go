package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/internal/s3fake"
)

func TestOpenS3RefusesOptionsItCannotWorkWith(t *testing.T) {
	ok := S3Options{Endpoint: "http://x", AccessKey: "a", SecretKey: "s", Bucket: "b"}
	if _, err := OpenS3(ok); err != nil {
		t.Fatalf("good options: %v", err)
	}
	for want, mutate := range map[error]func(*S3Options){
		ErrS3Endpoint:    func(o *S3Options) { o.Endpoint = "" },
		ErrS3Credentials: func(o *S3Options) { o.AccessKey = "" },
		ErrS3Bucket:      func(o *S3Options) { o.Bucket = "" },
		ErrS3PartSize:    func(o *S3Options) { o.PartSize = 1 << 20 },
	} {
		o := ok
		mutate(&o)
		if _, err := OpenS3(o); !errors.Is(err, want) {
			t.Errorf("want %v, got %v", want, err)
		}
	}
	o := ok
	o.SecretKey = ""
	if _, err := OpenS3(o); !errors.Is(err, ErrS3Credentials) {
		t.Errorf("an empty secret key: %v", err)
	}
}

func TestS3SignsWithTheGivenKeyAndAddressesThePathStyle(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	mustPut(t, s, "dir/x.json", "x")
	mustRead(t, s, "dir/x.json")
	if len(f.SignedAs()) != 1 || !f.SignedAs()[f.AccessKey] {
		t.Errorf("signed as %v", f.SignedAs())
	}
	for _, line := range f.Log() {
		if _, path, _ := strings.Cut(line, " "); !strings.HasPrefix(path, "/"+f.Bucket) {
			t.Errorf("not path-style: %q", line)
		}
	}
	// A wrong key is refused by the server, and the store says so without saying which key.
	bad, err := OpenS3(S3Options{Endpoint: f.URL(), AccessKey: "AKWRONG", SecretKey: "s", Bucket: f.Bucket, Attempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = bad.Get(context.Background(), "dir/x.json")
	if err == nil || !strings.Contains(err.Error(), "InvalidAccessKeyId") || strings.Contains(err.Error(), "AKWRONG") {
		t.Errorf("%v", err)
	}
}

func TestS3CheckSaysWhetherTheBucketIsReachable(t *testing.T) {
	f := s3fake.New(t)
	if err := storeFor(t, f, 0).Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	other, _ := OpenS3(S3Options{Endpoint: f.URL(), AccessKey: f.AccessKey, SecretKey: "s", Bucket: "no-such-bucket", Attempts: 1})
	err := other.Check(context.Background())
	if err == nil || strings.Contains(err.Error(), "no-such-bucket") || !strings.Contains(err.Error(), "no such bucket") {
		t.Errorf("a missing bucket must be said in words, without its name: %v", err)
	}
	wrongKey, _ := OpenS3(S3Options{Endpoint: f.URL(), AccessKey: "AKWRONG", SecretKey: "s", Bucket: f.Bucket, Attempts: 1})
	err = wrongKey.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "refused") || strings.Contains(err.Error(), "AKWRONG") {
		t.Errorf("a refused key must be said in words, without the key: %v", err)
	}
	f.Close()
	if err := storeFor(t, f, 0).Check(context.Background()); err == nil {
		t.Error("a server that is down passed the check")
	}
}

// A failure must name the key and nothing else: not where the store is, which
// bucket, who we are, or what the SDK adds (request ids, URLs).
func TestS3ErrorsDoNotRevealTheEndpointTheBucketOrTheCredentials(t *testing.T) {
	for name, mode := range map[string]func(f *s3fake.Server){
		"server error":   func(f *s3fake.Server) { f.Inject = func(*http.Request) int { return 500 } },
		"access denied":  func(f *s3fake.Server) { f.Inject = func(*http.Request) int { return 403 } },
		"server is down": func(f *s3fake.Server) { f.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			f := s3fake.New(t)
			s := storeFor(t, f, 0)
			mustPut(t, s, "k/x", "body")
			host := strings.TrimPrefix(f.URL(), "http://")
			mode(f)
			ctx := context.Background()
			var errs []error
			_, _, e1 := s.Get(ctx, "k/x")
			_, _, e2 := s.GetRange(ctx, "k/x", 1, 2)
			_, e3 := s.Stat(ctx, "k/x")
			_, e4 := s.Put(ctx, "k/y", strings.NewReader("z"))
			e5 := s.Delete(ctx, "k/x")
			_, e6 := s.List(ctx, "k")
			e7 := s.Check(ctx)
			errs = append(errs, e1, e2, e3, e4, e5, e6, e7)
			for i, err := range errs {
				if err == nil {
					t.Errorf("call %d did not fail", i+1)
					continue
				}
				for _, secret := range []string{host, "127.0.0.1", f.Bucket, "secret-never-shown", f.AccessKey, "RequestID", "http://", "dial tcp"} {
					if strings.Contains(err.Error(), secret) {
						t.Errorf("call %d: %q reveals %q", i+1, err, secret)
					}
				}
			}
			if !strings.Contains(e3.Error(), `"k/x"`) {
				t.Errorf("the error does not name the key: %v", e3)
			}
		})
	}
}

// partsOf runs a Put of n bytes with 16-byte parts and says what reached the server.
func putOf(t *testing.T, n int) (*s3fake.Server, Info, []byte) {
	t.Helper()
	f := s3fake.New(t)
	f.MinPart = 16
	s := storeFor(t, f, 16)
	body := patternAt(0, n)
	info, err := s.Put(context.Background(), "obj", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	return f, info, body
}

func TestS3PutSplitsAtPartBoundariesAndNeverSendsAnEmptyPart(t *testing.T) {
	for _, n := range []int{0, 1, 15, 16, 17, 31, 32, 33, 48, 100} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			f, info, body := putOf(t, n)
			wantParts := 0
			if n > 16 {
				wantParts = (n + 15) / 16
			}
			if len(f.PartSizes()) != wantParts {
				t.Errorf("%d parts %v, want %d", len(f.PartSizes()), f.PartSizes(), wantParts)
			}
			for i, size := range f.PartSizes() {
				last := i == len(f.PartSizes())-1
				if size == 0 || (!last && size != 16) || (last && size > 16) {
					t.Errorf("part %d is %d bytes", i+1, size)
				}
			}
			if (wantParts > 0) != (f.Completed() == 1) || f.OpenUploads() != 0 {
				t.Errorf("completed %d, open %d", f.Completed(), f.OpenUploads())
			}
			// The bytes, the size and the digest, whichever path they took (the digest
			// must see each byte once, including the one looked at to find the end).
			got, _ := f.Get("obj")
			if string(got) != string(body) || info.Size != int64(n) || info.SHA256 != sha(body) {
				t.Errorf("stored %d bytes, reported %+v", len(got), info)
			}
		})
	}
}

func TestS3ASmallObjectIsOneRequestAndALargeOneNeverHoldsMoreThanAPart(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	mustPut(t, s, "x", "small")
	for _, line := range f.Log() {
		if strings.Contains(line, "uploads") || strings.Contains(line, "uploadId") {
			t.Errorf("a small object went by multipart: %q", line)
		}
	}
	f2 := s3fake.New(t)
	s2 := storeFor(t, f2, 1024)
	if _, err := s2.Put(context.Background(), "big", &pattern{n: 50 * 1024}); err != nil {
		t.Fatal(err)
	}
	if f2.MaxBody() > 1024 {
		t.Errorf("a request carried %d bytes with 1 KiB parts", f2.MaxBody())
	}
	if len(f2.PartSizes()) != 50 {
		t.Errorf("%d parts", len(f2.PartSizes()))
	}
}

// A multipart upload is abandoned on every failure, whichever call fails, so the
// bucket is not left holding parts that are billed and never used.
func TestS3AFailedMultipartPutIsAbortedAndTheOldObjectIsKept(t *testing.T) {
	for name, failOn := range map[string]func(r *http.Request, parts *int) bool{
		"the third part": func(r *http.Request, parts *int) bool {
			if r.Method == http.MethodPut && r.URL.Query().Has("partNumber") {
				*parts++
				return *parts >= 3 // the third and every one after, so both Puts below fail
			}
			return false
		},
		"the first part": func(r *http.Request, parts *int) bool {
			return r.Method == http.MethodPut && r.URL.Query().Get("partNumber") == "1"
		},
		"completing it": func(r *http.Request, _ *int) bool {
			return r.Method == http.MethodPost && r.URL.Query().Has("uploadId")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := s3fake.New(t)
			f.MinPart = 16
			s := storeFor(t, f, 16)
			mustPut(t, s, "old", "the old content")
			mustPut(t, s, "keep", "k")
			parts := 0
			f.Inject = func(r *http.Request) int {
				if failOn(r, &parts) {
					return 500
				}
				return 0
			}
			body := strings.Repeat("n", 100)
			if _, err := s.Put(context.Background(), "old", strings.NewReader(body)); err == nil {
				t.Fatal("the Put did not fail")
			}
			if _, err := s.Put(context.Background(), "new", strings.NewReader(body)); err == nil {
				t.Fatal("the Put of a new key did not fail")
			}
			f.Inject = nil
			if f.OpenUploads() != 0 || f.Aborted() != 2 {
				t.Errorf("%d uploads left open, %d aborted", f.OpenUploads(), f.Aborted())
			}
			if got := mustRead(t, s, "old"); got != "the old content" {
				t.Errorf("the old object is now %q", got)
			}
			if keys := strings.Join(f.Keys(), " "); keys != "keep old" {
				t.Errorf("objects: %s", keys)
			}
		})
	}
}

func TestS3AFailedBeginningLeavesNothingToAbort(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 16)
	f.Inject = func(r *http.Request) int {
		if r.Method == http.MethodPost && r.URL.Query().Has("uploads") {
			return 500
		}
		return 0
	}
	if _, err := s.Put(context.Background(), "x", strings.NewReader(strings.Repeat("n", 100))); err == nil {
		t.Fatal("did not fail")
	}
	if f.OpenUploads() != 0 || f.Aborted() != 0 || len(f.Keys()) != 0 {
		t.Errorf("%d open, %d aborted, %v", f.OpenUploads(), f.Aborted(), f.Keys())
	}
}

// The caller's context may be what ended the Put; the abort that cleans up must
// not be stopped by it.
func TestS3AbortsEvenWhenTheContextIsWhatEndedThePut(t *testing.T) {
	f := s3fake.New(t)
	f.MinPart = 16
	s := storeFor(t, f, 16)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := s.Put(ctx, "x", &endAfter{n: 8, cancel: cancel}) // several parts in, then cancelled
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	if f.OpenUploads() != 0 || f.Aborted() != 1 {
		t.Errorf("%d uploads left open, %d aborted", f.OpenUploads(), f.Aborted())
	}
}

func TestS3AReaderFailureMidUploadIsAbortedToo(t *testing.T) {
	f := s3fake.New(t)
	f.MinPart = 16
	s := storeFor(t, f, 16)
	boom := errors.New("boom")
	if _, err := s.Put(context.Background(), "x", &failAfter{100, boom}); !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
	if f.OpenUploads() != 0 || f.Aborted() != 1 {
		t.Errorf("%d uploads left open, %d aborted", f.OpenUploads(), f.Aborted())
	}
}

// What Put reports is what it stored. If the bucket's copy is another writer's by
// the time we ask, its time is not ours to report.
func TestS3PutReportsItsOwnModificationTime(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	ours := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	f.Clock = func() time.Time { return ours }
	info := mustPut(t, s, "x", "ours")
	if !info.ModTime.Equal(ours) {
		t.Errorf("the bucket's time for our object was %v, got %v", ours, info.ModTime)
	}
	theirs := time.Date(2002, 3, 4, 5, 6, 7, 0, time.UTC)
	f.AfterPut = func(key string) {
		f.Clock = func() time.Time { return theirs }
		f.Put(key, "somebody else's")
	}
	info = mustPut(t, s, "x", "ours again")
	if info.ModTime.Equal(theirs) || time.Since(info.ModTime) > time.Minute {
		t.Errorf("reported another writer's time: %v", info.ModTime)
	}
	if info.Size != int64(len("ours again")) || info.SHA256 != sha([]byte("ours again")) {
		t.Errorf("%+v: it must describe what it wrote", info)
	}
}

// Some S3-compatible servers answer a Range request with the whole object and a
// 200. The bytes handed back must still be the range.
func TestS3GetRangeWhenTheServerIgnoresRange(t *testing.T) {
	f := s3fake.New(t)
	f.IgnoreRange = true
	s := storeFor(t, f, 0)
	mustPut(t, s, "digits", "0123456789")
	ctx := context.Background()
	for _, c := range []struct {
		off, length int64
		want        string
	}{{0, 5, "01234"}, {3, 4, "3456"}, {7, -1, "789"}, {10, -1, ""}, {5, 100, "56789"}} {
		rc, info, err := s.GetRange(ctx, "digits", c.off, c.length)
		if err != nil {
			t.Errorf("(%d, %d): %v", c.off, c.length, err)
			continue
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if string(b) != c.want || info.Size != 10 {
			t.Errorf("(%d, %d) = %q %+v, want %q", c.off, c.length, b, info, c.want)
		}
	}
	if _, _, err := s.GetRange(ctx, "digits", 11, -1); !errors.Is(err, ErrInvalidRange) {
		t.Errorf("%v", err)
	}
}

func TestS3ListPagesThroughEveryObjectAndSkipsKeysTheTreeCannotHold(t *testing.T) {
	f := s3fake.New(t)
	f.PageSize = 2
	s := storeFor(t, f, 0)
	var want []string
	for i := range 7 {
		k := fmt.Sprintf("p/%02d.json", i)
		mustPut(t, s, k, "x")
		want = append(want, k)
	}
	// Put in the bucket by some other tool: none is a key this tree can hold.
	for _, k := range []string{"p/a//b", "p/x/../y", "p/.tmp-1", "p/CON", "p/trailing.", "p/ctl\x01"} {
		f.Put(k, "alien")
	}
	l, err := s.List(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range l {
		got = append(got, i.Key)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("%v, want %v", got, want)
	}
	pages := 0
	for _, line := range f.Log() {
		if strings.Contains(line, "list-type=2") {
			pages++
		}
	}
	if pages < 7 { // 13 keys at 2 a page
		t.Errorf("%d list requests: it did not page", pages)
	}
}

func TestS3KeysWithSpacesAndNonASCIIRoundTrip(t *testing.T) {
	for _, noEncoding := range []bool{false, true} {
		t.Run(fmt.Sprintf("server ignores encoding-type=%v", noEncoding), func(t *testing.T) {
			testSpecialKeys(t, noEncoding)
		})
	}
}

func testSpecialKeys(t *testing.T, noEncoding bool) {
	f := s3fake.New(t)
	f.NoEncoding = noEncoding
	s := storeFor(t, f, 0)
	ctx := context.Background()
	for _, k := range []string{"corpora/é à/ü ö.json", "a b/c+d/e%20f.json", "100%/a&b'c.json", "日本語/ファイル.wav"} {
		info := mustPut(t, s, k, "body")
		if info.Key != k {
			t.Errorf("%q", info.Key)
		}
		if got := mustRead(t, s, k); got != "body" {
			t.Errorf("%q: %q", k, got)
		}
		if _, err := s.Stat(ctx, k); err != nil {
			t.Errorf("%q: %v", k, err)
		}
		l, err := s.List(ctx, k)
		if err != nil || len(l) != 1 || l[0].Key != k {
			t.Errorf("%q: %v %v", k, l, err)
		}
		if err := s.Delete(ctx, k); err != nil {
			t.Errorf("%q: %v", k, err)
		}
	}
}

// A refused Put must not have written anything, and a Delete of what is not there
// must not ask the bucket to delete (S3 would say yes).
func TestS3DoesNotWriteWhenItRefusesAndDoesNotDeleteWhatIsNotThere(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	mustPut(t, s, "a/b", "one")
	f.ResetLog()
	if _, err := s.Put(context.Background(), "a", strings.NewReader("x")); !errors.Is(err, ErrConflict) {
		t.Fatalf("%v", err)
	}
	if _, err := s.Put(context.Background(), "a/b/c", strings.NewReader("x")); !errors.Is(err, ErrConflict) {
		t.Fatalf("%v", err)
	}
	if err := s.Delete(context.Background(), "a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	for _, line := range f.Log() {
		if strings.HasPrefix(line, "PUT") || strings.HasPrefix(line, "DELETE") || strings.Contains(line, "uploads") {
			t.Errorf("wrote after refusing: %q", line)
		}
	}
	if got := mustRead(t, s, "a/b"); got != "one" {
		t.Errorf("%q", got)
	}
}

// gate is a latch for holding requests at the fake. It is released when the test
// ends, whatever happened, so that a failing test cannot leave a request held and
// the fake server's cleanup waiting for it.
type gate struct {
	c    chan struct{}
	once sync.Once
}

func newGate(t *testing.T) *gate {
	g := &gate{c: make(chan struct{})}
	t.Cleanup(g.open)
	return g
}
func (g *gate) open() { g.once.Do(func() { close(g.c) }) }
func (g *gate) wait() { <-g.c }

// --- Copilot review of PR #15 -------------------------------------------------------------

// The gateway locks one key at a time, so a parent and a child of it can be written
// at once, and each would see the other's name free. The store must not let both in.
func TestS3ConcurrentParentAndChildWritesCannotBothSucceed(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	held := newGate(t)
	reached := make(chan struct{}, 4)
	f.Hook = func(r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == "/"+f.Bucket+"/a" {
			reached <- struct{}{} // "a" has passed its checks and is about to be published...
			held.wait()           // ...and is held there
		}
	}
	ctx := context.Background()
	errA, errB := make(chan error, 1), make(chan error, 1)
	go func() { _, err := s.Put(ctx, "a", strings.NewReader("parent")); errA <- err }()
	select {
	case <-reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the parent's write never reached the server")
	}
	go func() { _, err := s.Put(ctx, "a/b", strings.NewReader("child")); errB <- err }()
	time.Sleep(200 * time.Millisecond) // long enough for an unguarded child to finish
	held.open()
	ea, eb := <-errA, <-errB
	keys := strings.Join(f.Keys(), " ")
	if keys == "a a/b" || (ea == nil && eb == nil) {
		t.Fatalf("both the parent and the child were stored (%q; errors %v, %v)", keys, ea, eb)
	}
	if ea != nil || !errors.Is(eb, ErrConflict) || keys != "a" {
		t.Errorf("parent: %v, child: %v, objects: %q", ea, eb, keys)
	}
}

// Writes of keys that are not parent and child must not wait for each other, and
// writes of one key must not either (Local lets them race to rename).
func TestS3UnrelatedWritesDoNotWaitForEachOther(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	hold := newGate(t)
	arrived := make(chan string, 8)
	f.Hook = func(r *http.Request) {
		if r.Method == http.MethodPut && !r.URL.Query().Has("partNumber") {
			arrived <- strings.TrimPrefix(r.URL.Path, "/"+f.Bucket+"/")
			hold.wait() // every write is held at the server, so what got there is what was not waiting
		}
	}
	ctx := context.Background()
	keys := []string{"a/x", "a/x", "a/y", "ab", "a/xz", "b/x"} // the same key twice, and its near misses
	errs := make(chan error, len(keys))
	for _, k := range keys {
		go func() { _, err := s.Put(ctx, k, strings.NewReader("v")); errs <- err }()
	}
	got := map[string]int{}
	for range keys {
		select {
		case k := <-arrived:
			got[k]++
		case <-time.After(3 * time.Second):
			t.Fatalf("only %v reached the server: a write waited for an unrelated one", got)
		}
	}
	hold.open()
	for range keys {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if got["a/x"] != 2 {
		t.Errorf("%v", got)
	}
}

func TestS3AWaitingWriteEndsWithItsContext(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	hold := newGate(t)
	f.Hook = func(r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == "/"+f.Bucket+"/a" {
			hold.wait()
		}
	}
	go func() { _, _ = s.Put(context.Background(), "a", strings.NewReader("parent")) }()
	time.Sleep(150 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := s.Put(ctx, "a/b", strings.NewReader("child")); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("a write waiting for its parent did not end when its context did")
	}
	hold.open()
}

// A source that fails with io.ErrUnexpectedEOF (what net/http gives for a request
// body cut short) is a failed upload, not a short one that is complete.
func TestS3ATruncatedSourceIsNotACompleteObject(t *testing.T) {
	for _, part := range []int64{16, 0} { // the multipart path and the single-request path
		f := s3fake.New(t)
		f.MinPart = int(part)
		s := storeFor(t, f, part)
		mustPut(t, s, "old", "the old content")
		if _, err := s.Put(context.Background(), "old", &failAfter{100, io.ErrUnexpectedEOF}); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("part %d: replacing: %v", part, err)
		}
		if _, err := s.Put(context.Background(), "new", &failAfter{100, io.ErrUnexpectedEOF}); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("part %d: new key: %v", part, err)
		}
		if got := mustRead(t, s, "old"); got != "the old content" || strings.Join(f.Keys(), " ") != "old" || f.OpenUploads() != 0 {
			t.Errorf("part %d: %q, objects %v, %d uploads open", part, got, f.Keys(), f.OpenUploads())
		}
	}
}

// S3 can carry out the final request and lose the answer. The store looks to see
// what became of it.
func TestS3ALostAnswerIsSettledByLookingAtTheObject(t *testing.T) {
	lostOnce := func(f *s3fake.Server, match func(r *http.Request) bool, mode s3fake.DropMode) {
		var done atomic.Bool
		f.Set(func() {
			f.Drop = func(r *http.Request) s3fake.DropMode {
				if match(r) && done.CompareAndSwap(false, true) {
					return mode
				}
				return s3fake.DropNone
			}
		})
	}
	isPut := func(r *http.Request) bool {
		return r.Method == http.MethodPut && !r.URL.Query().Has("partNumber") && r.URL.Path == "/test-bucket/k"
	}
	isComplete := func(r *http.Request) bool { return r.Method == http.MethodPost && r.URL.Query().Has("uploadId") }
	body := strings.Repeat("n", 100)

	for name, c := range map[string]struct {
		part  int64
		match func(r *http.Request) bool
	}{
		"a single request":    {0, isPut},
		"completing a upload": {16, isComplete},
	} {
		t.Run(name+", it took effect", func(t *testing.T) {
			f := s3fake.New(t)
			f.MinPart = int(c.part)
			s := storeFor(t, f, c.part)
			mustPut(t, s, "k", "old")
			lostOnce(f, c.match, s3fake.DropAfter)
			info, err := s.Put(context.Background(), "k", strings.NewReader(body))
			if err != nil {
				t.Fatalf("the object was stored, and Put said: %v", err)
			}
			if info.Size != 100 || info.SHA256 != sha([]byte(body)) || mustRead(t, s, "k") != body {
				t.Errorf("%+v", info)
			}
		})
		t.Run(name+", it did not take effect", func(t *testing.T) {
			f := s3fake.New(t)
			f.MinPart = int(c.part)
			s := storeFor(t, f, c.part)
			mustPut(t, s, "k", "old")
			lostOnce(f, c.match, s3fake.DropBefore)
			_, err := s.Put(context.Background(), "k", strings.NewReader(body))
			if err == nil || errors.Is(err, ErrUncertain) {
				t.Fatalf("it never happened, so it is a plain failure: %v", err)
			}
			if mustRead(t, s, "k") != "old" || f.OpenUploads() != 0 {
				t.Error("the old object changed, or an upload is left open")
			}
		})
		t.Run(name+", and the object cannot be looked at either", func(t *testing.T) {
			f := s3fake.New(t)
			f.MinPart = int(c.part)
			s := storeFor(t, f, c.part)
			mustPut(t, s, "k", "old")
			var lost atomic.Bool
			f.Set(func() {
				f.Drop = func(r *http.Request) s3fake.DropMode {
					switch {
					case c.match(r) && lost.CompareAndSwap(false, true):
						return s3fake.DropAfter
					case lost.Load() && r.Method == http.MethodHead && strings.HasSuffix(r.URL.Path, "/k"):
						return s3fake.DropBefore // the look fails too
					}
					return s3fake.DropNone
				}
			})
			_, err := s.Put(context.Background(), "k", strings.NewReader(body))
			if !errors.Is(err, ErrUncertain) {
				t.Fatalf("it could not be settled, and the error must say so: %v", err)
			}
			f.Set(func() { f.Drop = nil })
			if mustRead(t, s, "k") != body {
				t.Error("this case is meant to be one where the write did happen")
			}
		})
	}
}

// A context that ends just as the write commits does not undo the write. What the
// caller is told is what happened.
func TestS3AContextEndingAsTheWriteCommitsReportsTheWrite(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.AfterPut = func(string) { cancel() } // after it is stored, before the answer
	info, err := s.Put(ctx, "k", strings.NewReader("stored"))
	if err != nil || info.Size != 6 {
		t.Fatalf("%+v %v", info, err)
	}
	f.Set(func() { f.AfterPut = nil })
	if mustRead(t, s, "k") != "stored" {
		t.Error("not stored")
	}
}

// With a client-level timeout the context can still be live while the transport
// gives up, and its error wraps the whole URL.
func TestS3ATransportTimeoutRevealsNothingButStillIsADeadline(t *testing.T) {
	f := s3fake.New(t)
	f.Hook = func(r *http.Request) {
		if r.Method == http.MethodGet {
			time.Sleep(400 * time.Millisecond)
		}
	}
	s, err := OpenS3(S3Options{Endpoint: f.URL(), AccessKey: f.AccessKey, SecretKey: "secret-never-shown", Bucket: f.Bucket,
		Attempts: 1, HTTPClient: &http.Client{Timeout: 100 * time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	f.Put("k", "x")
	_, _, err = s.Get(context.Background(), "k")
	if err == nil {
		t.Fatal("did not time out")
	}
	host := strings.TrimPrefix(f.URL(), "http://")
	for _, leak := range []string{host, "127.0.0.1", f.Bucket, "http://", "Client.Timeout"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("%q reveals %q", err, leak)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a deadline must stay a deadline: %v", err)
	}
}

// A key by which another tool left something XML cannot carry below ours must not
// stop the check that finds it.
func TestS3ConflictCheckSurvivesAnAlienKeyBelowIt(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, 0)
	f.Put("a/b/ctl\x01", "alien")
	if _, err := s.Put(context.Background(), "a/b", strings.NewReader("x")); !errors.Is(err, ErrConflict) {
		t.Errorf("%v", err)
	}
	// And the same for a listing.
	if _, err := s.List(context.Background(), "a"); err != nil {
		t.Errorf("List: %v", err)
	}
}

// A refusal (a 4xx) did not take effect, so there is nothing to look into: only a
// lost answer or a server failure is settled by looking at the object.
func TestS3ARefusalIsNotFollowedByALookAtTheObject(t *testing.T) {
	for name, status := range map[string]int{"refused": 403, "server failed": 500} {
		t.Run(name, func(t *testing.T) {
			f := s3fake.New(t)
			s := storeFor(t, f, 0)
			mustPut(t, s, "k", "old")
			f.Set(func() {
				f.Inject = func(r *http.Request) int {
					if r.Method == http.MethodPut && r.URL.Path == "/test-bucket/k" {
						return status
					}
					return 0
				}
			})
			f.ResetLog()
			_, err := s.Put(context.Background(), "k", strings.NewReader("new"))
			if err == nil || errors.Is(err, ErrUncertain) {
				t.Fatalf("%v", err)
			}
			log := f.Log()
			last := log[len(log)-1]
			looked := strings.HasPrefix(last, "HEAD") // the look after the failed PUT
			if status == 403 && looked {
				t.Errorf("a refusal was followed by a look at the object: %q", last)
			}
			if status == 500 && !looked {
				t.Errorf("a server failure was not followed by a look at the object: %q", last)
			}
		})
	}
}

// --- Copilot review of PR #17: a part is held in memory ------------------------------------------------

func TestOpenS3RefusesAPartTooLargeToHoldInMemory(t *testing.T) {
	ok := S3Options{Endpoint: "http://x", AccessKey: "a", SecretKey: "s", Bucket: "b"}
	for _, n := range []int64{MaxS3PartSize + 1, 1 << 30, 5 << 30, 1 << 62} {
		o := ok
		o.PartSize = n
		if _, err := OpenS3(o); !errors.Is(err, ErrS3PartSize) {
			t.Errorf("part size %d: %v", n, err)
		}
	}
	o := ok
	o.PartSize = MaxS3PartSize
	if _, err := OpenS3(o); err != nil {
		t.Errorf("the ceiling itself: %v", err)
	}
}

// bytesAllocated is what running fn allocates, in total, whether or not it is kept.
func bytesAllocated(fn func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	fn()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// A Put holds what it has read, not what a part could hold: a small object costs a
// small amount of memory however large the part size is set.
func TestS3ASmallPutDoesNotAllocateAWholePart(t *testing.T) {
	f := s3fake.New(t)
	s := storeFor(t, f, MaxS3PartSize) // the largest part size there is
	got := bytesAllocated(func() {
		for i := 0; i < 5; i++ {
			if _, err := s.Put(context.Background(), fmt.Sprintf("k/%d", i), strings.NewReader(strings.Repeat("x", 200))); err != nil {
				t.Fatal(err)
			}
		}
	})
	if got > 8<<20 {
		t.Errorf("five 200-byte Puts allocated %d MiB with a %d MiB part size", got>>20, MaxS3PartSize>>20)
	}
}

// The buffer a Put reads each part into is reused from part to part, and never grows
// past the part size. (Measured on fill itself: counting what a whole Put allocates
// would count the fake server's own copies of every part.)
func TestFillReusesItsBufferAndNeverGrowsPastTheLimit(t *testing.T) {
	const limit = 1 << 20
	src := &pattern{n: 24*limit + 123}
	var buf []byte
	var first *byte
	var parts, total int
	for {
		var err error
		buf, err = fill(src, buf, limit)
		total += len(buf)
		if cap(buf) > limit {
			t.Fatalf("the buffer grew to %d, past the limit %d", cap(buf), limit)
		}
		if len(buf) > 0 {
			if first == nil && cap(buf) == limit {
				first = &buf[0] // the backing array once it has reached the limit
			}
			if first != nil && &buf[0] != first {
				t.Fatalf("part %d was read into a new buffer", parts+1)
			}
			parts++
		}
		if err != nil {
			if err != io.EOF {
				t.Fatal(err)
			}
			break
		}
	}
	if total != 24*limit+123 || parts != 25 {
		t.Errorf("%d bytes in %d parts", total, parts)
	}
}

func TestFillGrowsWithTheDataAndNotWithTheLimit(t *testing.T) {
	buf, err := fill(strings.NewReader(strings.Repeat("x", 200)), nil, MaxS3PartSize)
	if err != io.EOF || len(buf) != 200 {
		t.Fatalf("%d bytes, %v", len(buf), err)
	}
	if cap(buf) > 1<<20 {
		t.Errorf("200 bytes were read into a buffer of %d bytes with a %d byte limit", cap(buf), MaxS3PartSize)
	}
	// And it is exactly a full part when the data is exactly one part: nil, not io.EOF.
	buf, err = fill(strings.NewReader(strings.Repeat("y", 5000)), nil, 5000)
	if err != nil || len(buf) != 5000 {
		t.Errorf("%d bytes, %v", len(buf), err)
	}
	// An error from the source after some bytes is that error, with what arrived.
	boom := errors.New("boom")
	buf, err = fill(&failAfter{300, boom}, nil, 5000)
	if err != boom || len(buf) != 300 {
		t.Errorf("%d bytes, %v", len(buf), err)
	}
}
