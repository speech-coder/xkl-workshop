package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"testing"
)

// The conformance suite: what every Store must do, whatever it keeps its
// objects in. It is the contract of store.go written as tests, and it is run
// against the local folder (which proves the suite is right, since Local has its
// own much longer tests) and against the S3 store, with parts of different sizes
// so that both its single-request and its multipart paths are exercised.
//
// A store that passes it can stand in for another: the desktop tree and the
// cloud tree are one tree (W39).

// conformanceCase is one behaviour.
type conformanceCase struct {
	name string
	run  func(t *testing.T, s Store)
}

// runConformance runs every case on a fresh store from mk. big is the size of
// the object the streaming case writes.
func runConformance(t *testing.T, mk func(t *testing.T) Store, big int) {
	t.Helper()
	cases := []conformanceCase{
		{"round trip", confRoundTrip},
		{"replace", confReplace},
		{"empty object", confEmpty},
		{"missing objects", confMissing},
		{"invalid keys", confInvalidKeys},
		{"ended context", confEndedContext},
		{"a failed put leaves the old object and no new one", confFailedPut},
		{"a put stops when the context ends", confPutStopsOnContext},
		{"an object and a prefix cannot share a name", confPrefixes},
		{"delete", confDelete},
		{"list", confList},
		{"get range", confGetRange},
		{"get range of an empty object", confGetRangeEmpty},
		{"concurrent puts never interleave", confConcurrent},
		{"a large object streams and reads back whole and in part", func(t *testing.T, s Store) { confLarge(t, s, big) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, mk(t)) })
	}
}

// serverKeepsEmptyFolders is set by the integration test for a server that keeps a
// folder after the last object in it is deleted, which a filesystem-backed
// emulator such as s2-server does and a bucket does not. Such a server cannot then
// give a name that was a folder to an object, so the two steps that do that are
// skipped, and the integration test says so.
var serverKeepsEmptyFolders bool

func isErr(err, want error) bool { return errors.Is(err, want) }

func confRoundTrip(t *testing.T, s Store) {
	ctx := context.Background()
	info, err := s.Put(ctx, "corpora/a/x.json", strings.NewReader("hello world"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Key != "corpora/a/x.json" || info.Size != 11 || info.SHA256 != sha([]byte("hello world")) {
		t.Errorf("Put reported %+v", info)
	}
	rc, got, err := s.Get(ctx, "corpora/a/x.json")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "hello world" || got.Size != 11 || got.Key != "corpora/a/x.json" || got.ModTime.IsZero() {
		t.Errorf("Get: %q %+v", b, got)
	}
	st, err := s.Stat(ctx, "corpora/a/x.json")
	if err != nil || st.Size != 11 || st.SHA256 != "" || st.ModTime.IsZero() {
		t.Errorf("Stat: %+v %v (the digest is empty from Stat)", st, err)
	}
	if info.ModTime.IsZero() {
		// Not checked against the clock here: a server's idea of the time is its own
		// (s2-server, used for the integration test, labels local time as UTC). The
		// stores' own tests pin the time exactly where the server is ours to control.
		t.Error("Put gave no modification time")
	}
}

func confReplace(t *testing.T, s Store) {
	mustPut(t, s, "x", "one")
	mustPut(t, s, "x", "the second, longer")
	if got := mustRead(t, s, "x"); got != "the second, longer" {
		t.Errorf("%q", got)
	}
	l, err := s.List(context.Background(), "")
	if err != nil || len(l) != 1 || l[0].Size != int64(len("the second, longer")) {
		t.Errorf("%+v %v", l, err)
	}
}

func confEmpty(t *testing.T, s Store) {
	info := mustPut(t, s, "empty", "")
	if info.Size != 0 || info.SHA256 != sha(nil) {
		t.Errorf("%+v", info)
	}
	if got := mustRead(t, s, "empty"); got != "" {
		t.Errorf("%q", got)
	}
	if st, err := s.Stat(context.Background(), "empty"); err != nil || st.Size != 0 {
		t.Errorf("%+v %v", st, err)
	}
}

func confMissing(t *testing.T, s Store) {
	ctx := context.Background()
	if _, _, err := s.Get(ctx, "nope"); !isErr(err, ErrNotFound) {
		t.Errorf("Get: %v", err)
	}
	if _, _, err := s.GetRange(ctx, "nope", 0, 1); !isErr(err, ErrNotFound) {
		t.Errorf("GetRange: %v", err)
	}
	if _, err := s.Stat(ctx, "nope"); !isErr(err, ErrNotFound) {
		t.Errorf("Stat: %v", err)
	}
	if err := s.Delete(ctx, "nope"); !isErr(err, ErrNotFound) {
		t.Errorf("Delete: %v", err)
	}
	if l, err := s.List(ctx, "nope"); err != nil || len(l) != 0 {
		t.Errorf("List: %v %v", l, err)
	}
}

func confInvalidKeys(t *testing.T, s Store) {
	ctx := context.Background()
	for _, k := range []string{"", "../x", "a/../b", "a//b", "/abs", "a/", `a\b`, "a/./b", "CON", "x\x00y", "a?b", ".tmp-1"} {
		if _, _, err := s.Get(ctx, k); !isErr(err, ErrInvalidKey) {
			t.Errorf("Get(%q): %v", k, err)
		}
		if _, _, err := s.GetRange(ctx, k, 0, 1); !isErr(err, ErrInvalidKey) {
			t.Errorf("GetRange(%q): %v", k, err)
		}
		if _, err := s.Stat(ctx, k); !isErr(err, ErrInvalidKey) {
			t.Errorf("Stat(%q): %v", k, err)
		}
		if _, err := s.Put(ctx, k, strings.NewReader("x")); !isErr(err, ErrInvalidKey) {
			t.Errorf("Put(%q): %v", k, err)
		}
		if err := s.Delete(ctx, k); !isErr(err, ErrInvalidKey) {
			t.Errorf("Delete(%q): %v", k, err)
		}
	}
	if _, err := s.List(ctx, "../x"); !isErr(err, ErrInvalidKey) {
		t.Errorf("List: %v", err)
	}
}

func confEndedContext(t *testing.T, s Store) {
	mustPut(t, s, "x", "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.Get(ctx, "x"); !isErr(err, context.Canceled) {
		t.Errorf("Get: %v", err)
	}
	if _, _, err := s.GetRange(ctx, "x", 0, 1); !isErr(err, context.Canceled) {
		t.Errorf("GetRange: %v", err)
	}
	if _, err := s.Stat(ctx, "x"); !isErr(err, context.Canceled) {
		t.Errorf("Stat: %v", err)
	}
	if _, err := s.Put(ctx, "y", strings.NewReader("y")); !isErr(err, context.Canceled) {
		t.Errorf("Put: %v", err)
	}
	if err := s.Delete(ctx, "x"); !isErr(err, context.Canceled) {
		t.Errorf("Delete: %v", err)
	}
	if _, err := s.List(ctx, ""); !isErr(err, context.Canceled) {
		t.Errorf("List: %v", err)
	}
	if got := mustRead(t, s, "x"); got != "x" {
		t.Errorf("an ended context changed the store: %q", got)
	}
}

// failAfter yields n bytes and then fails.
type failAfter struct {
	n   int
	err error
}

func (f *failAfter) Read(p []byte) (int, error) {
	if f.n <= 0 {
		return 0, f.err
	}
	if len(p) > f.n {
		p = p[:f.n]
	}
	for i := range p {
		p[i] = 'z'
	}
	f.n -= len(p)
	return len(p), nil
}

func confFailedPut(t *testing.T, s Store) {
	ctx := context.Background()
	mustPut(t, s, "old", "the old content")
	boom := errors.New("the reader broke")
	// 100 bytes is several parts of a store with small ones. io.ErrUnexpectedEOF is
	// what net/http gives for a request body cut short: it is a failure, not an end.
	for _, fault := range []error{boom, io.ErrUnexpectedEOF} {
		if _, err := s.Put(ctx, "old", &failAfter{100, fault}); !isErr(err, fault) {
			t.Errorf("replacing, %v: %v", fault, err)
		}
		if got := mustRead(t, s, "old"); got != "the old content" {
			t.Errorf("a failed Put (%v) changed the old object: %q", fault, got)
		}
		if _, err := s.Put(ctx, "new", &failAfter{100, fault}); !isErr(err, fault) {
			t.Errorf("new key, %v: %v", fault, err)
		}
		if _, err := s.Stat(ctx, "new"); !isErr(err, ErrNotFound) {
			t.Errorf("a failed Put (%v) of a new key left something: %v", fault, err)
		}
	}
	if _, err := s.Stat(ctx, "new"); !isErr(err, ErrNotFound) {
		t.Errorf("a failed Put of a new key left something: %v", err)
	}
	l, _ := s.List(ctx, "")
	if len(l) != 1 {
		t.Errorf("%+v", l)
	}
}

// endAfter yields data forever and cancels the context after n reads.
type endAfter struct {
	reads  int
	n      int
	cancel context.CancelFunc
}

func (e *endAfter) Read(p []byte) (int, error) {
	e.reads++
	if e.reads == e.n {
		e.cancel()
	}
	for i := range p {
		p[i] = 'q'
	}
	if e.reads > 200 {
		return 0, io.EOF // never reached if the store stops
	}
	return len(p), nil
}

func confPutStopsOnContext(t *testing.T, s Store) {
	mustPut(t, s, "old", "the old content")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := s.Put(ctx, "old", &endAfter{n: 3, cancel: cancel})
	if !isErr(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if got := mustRead(t, s, "old"); got != "the old content" {
		t.Errorf("%q", got)
	}
}

func confPrefixes(t *testing.T, s Store) {
	ctx := context.Background()
	mustPut(t, s, "a/b", "one")
	if _, _, err := s.Get(ctx, "a"); !isErr(err, ErrNotFound) {
		t.Errorf("a prefix is not an object: %v", err)
	}
	if _, err := s.Put(ctx, "a", strings.NewReader("x")); !isErr(err, ErrConflict) {
		t.Errorf("Put of a prefix of an object: %v", err)
	}
	if err := s.Delete(ctx, "a"); !isErr(err, ErrNotFound) {
		t.Errorf("Delete does not remove a prefix: %v", err)
	}
	if got := mustRead(t, s, "a/b"); got != "one" {
		t.Errorf("%q", got)
	}
	if _, err := s.Put(ctx, "a/b/c", strings.NewReader("x")); !isErr(err, ErrConflict) {
		t.Errorf("Put below an object: %v", err)
	}
	if _, err := s.Put(ctx, "a/b/c/d/e", strings.NewReader("x")); !isErr(err, ErrConflict) {
		t.Errorf("Put far below an object: %v", err)
	}
	// Near misses are not conflicts: whole segments only.
	mustPut(t, s, "a/bc", "near")
	mustPut(t, s, "ab", "near")
	if l, _ := s.List(ctx, ""); len(l) != 3 {
		t.Errorf("%+v", l)
	}
	// Once the object is gone the name is free for the other shape.
	for _, k := range []string{"a/b", "a/bc"} {
		if err := s.Delete(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	if serverKeepsEmptyFolders {
		return
	}
	mustPut(t, s, "a", "now an object")
	if _, err := s.Put(ctx, "a/b", strings.NewReader("x")); !isErr(err, ErrConflict) {
		t.Errorf("Put below the object that replaced the prefix: %v", err)
	}
}

func confDelete(t *testing.T, s Store) {
	ctx := context.Background()
	mustPut(t, s, "dir/x", "x")
	mustPut(t, s, "dir/y", "y")
	if err := s.Delete(ctx, "dir/x"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Get(ctx, "dir/x"); !isErr(err, ErrNotFound) {
		t.Errorf("%v", err)
	}
	if err := s.Delete(ctx, "dir/x"); !isErr(err, ErrNotFound) {
		t.Errorf("a second delete: %v", err)
	}
	if got := mustRead(t, s, "dir/y"); got != "y" {
		t.Errorf("a sibling was affected: %q", got)
	}
	// The last object of a folder goes, and the name is free for a deeper key.
	if err := s.Delete(ctx, "dir/y"); err != nil {
		t.Fatal(err)
	}
	if serverKeepsEmptyFolders {
		return
	}
	mustPut(t, s, "dir", "an object where the folder was")
}

func confList(t *testing.T, s Store) {
	ctx := context.Background()
	for _, k := range []string{"corpora/b", "corpora/ab/x", "corpora/a/y/z", "corpora/a/x", "top", "Zeta", "corpora/a.txt"} {
		mustPut(t, s, k, "12345")
	}
	keys := func(prefix string) string {
		l, err := s.List(ctx, prefix)
		if err != nil {
			t.Fatalf("List(%q): %v", prefix, err)
		}
		var ks []string
		for _, i := range l {
			if i.Size != 5 || i.ModTime.IsZero() {
				t.Errorf("List(%q) gave %+v", prefix, i)
			}
			ks = append(ks, i.Key)
		}
		return strings.Join(ks, " ")
	}
	for prefix, want := range map[string]string{
		"":              "Zeta corpora/a.txt corpora/a/x corpora/a/y/z corpora/ab/x corpora/b top", // byte order
		"corpora":       "corpora/a.txt corpora/a/x corpora/a/y/z corpora/ab/x corpora/b",
		"corpora/a":     "corpora/a/x corpora/a/y/z", // whole segments: not ab, not a.txt
		"corpora/a/y":   "corpora/a/y/z",
		"corpora/a.txt": "corpora/a.txt", // an object is at or below itself
		"top":           "top",
		"nothing":       "",
		"corpora/zz":    "",
	} {
		if got := keys(prefix); got != want {
			t.Errorf("List(%q) = %q, want %q", prefix, got, want)
		}
	}
}

func confGetRange(t *testing.T, s Store) {
	ctx := context.Background()
	mustPut(t, s, "digits", "0123456789")
	for _, c := range []struct {
		off, length int64
		want        string
	}{
		{0, 5, "01234"}, {3, 4, "3456"}, {7, -1, "789"}, {0, -1, "0123456789"}, {9, 1, "9"},
		{10, -1, ""}, {10, 3, ""}, {5, 100, "56789"}, {2, 0, ""}, {10, 0, ""},
		// A length too large to add to the offset is "to the end", not an overflow.
		{3, math.MaxInt64, "3456789"}, {0, math.MaxInt64, "0123456789"}, {9, math.MaxInt64 - 8, "9"}, {10, math.MaxInt64, ""},
	} {
		rc, info, err := s.GetRange(ctx, "digits", c.off, c.length)
		if err != nil {
			t.Errorf("GetRange(%d, %d): %v", c.off, c.length, err)
			continue
		}
		b, rerr := io.ReadAll(rc)
		rc.Close()
		if rerr != nil || string(b) != c.want || info.Size != 10 || info.Key != "digits" {
			t.Errorf("GetRange(%d, %d) = %q %+v %v, want %q and the whole size 10", c.off, c.length, b, info, rerr, c.want)
		}
	}
	for _, c := range []struct{ off, length int64 }{{11, -1}, {11, 3}, {100, 1}, {-1, 2}, {-1, -1}} {
		if _, _, err := s.GetRange(ctx, "digits", c.off, c.length); !isErr(err, ErrInvalidRange) {
			t.Errorf("GetRange(%d, %d): %v, want ErrInvalidRange", c.off, c.length, err)
		}
	}
}

func confGetRangeEmpty(t *testing.T, s Store) {
	ctx := context.Background()
	mustPut(t, s, "empty", "")
	for _, length := range []int64{-1, 0, 5} {
		rc, info, err := s.GetRange(ctx, "empty", 0, length)
		if err != nil {
			t.Errorf("length %d: %v", length, err)
			continue
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if len(b) != 0 || info.Size != 0 {
			t.Errorf("length %d: %q %+v", length, b, info)
		}
	}
	if _, _, err := s.GetRange(ctx, "empty", 1, -1); !isErr(err, ErrInvalidRange) {
		t.Errorf("%v", err)
	}
}

func confConcurrent(t *testing.T, s Store) {
	ctx := context.Background()
	const writers, rounds, size = 6, 5, 300 // several parts of a store with small ones
	bodies := make([]string, writers)
	valid := map[string]bool{}
	for i := range bodies {
		bodies[i] = strings.Repeat(string(rune('a'+i)), size)
		valid[bodies[i]] = true
	}
	mustPut(t, s, "k", bodies[0])

	var wg sync.WaitGroup
	stop := make(chan struct{})
	var bad sync.Map
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				rc, _, err := s.Get(ctx, "k")
				if err != nil {
					bad.Store("get: "+err.Error(), true)
					return
				}
				b, err := io.ReadAll(rc)
				rc.Close()
				if err != nil {
					bad.Store("read: "+err.Error(), true)
					return
				}
				if !valid[string(b)] {
					bad.Store(fmt.Sprintf("a torn read of %d bytes: %.20q...", len(b), b), true)
					return
				}
			}
		}()
	}
	var ww sync.WaitGroup
	for i := range writers {
		ww.Add(1)
		go func(i int) {
			defer ww.Done()
			for range rounds {
				info, err := s.Put(ctx, "k", strings.NewReader(bodies[i]))
				if err != nil {
					bad.Store("put: "+err.Error(), true)
					return
				}
				if info.Size != size || info.SHA256 != sha([]byte(bodies[i])) {
					bad.Store(fmt.Sprintf("Put reported %+v for its own %d bytes", info, size), true)
				}
			}
		}(i)
	}
	ww.Wait()
	close(stop)
	wg.Wait()
	bad.Range(func(k, _ any) bool { t.Error(k); return true })
	if !valid[mustRead(t, s, "k")] {
		t.Error("the final object is none of the bodies written")
	}
}

// pattern is a reader of n deterministic bytes that is never held whole.
type pattern struct {
	n, pos int
	h      interface{ Write([]byte) (int, error) }
}

func (p *pattern) Read(b []byte) (int, error) {
	if p.pos >= p.n {
		return 0, io.EOF
	}
	if len(b) > p.n-p.pos {
		b = b[:p.n-p.pos]
	}
	for i := range b {
		b[i] = byte((p.pos + i) * 31 / 7)
	}
	p.pos += len(b)
	if p.h != nil {
		p.h.Write(b)
	}
	return len(b), nil
}

func patternAt(off, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((off + i) * 31 / 7)
	}
	return b
}

func confLarge(t *testing.T, s Store, n int) {
	if testing.Short() && n > 1<<20 {
		t.Skip("large object")
	}
	ctx := context.Background()
	want := sha256.New()
	info, err := s.Put(ctx, "big/recording.wav", &pattern{n: n, h: want})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != int64(n) || info.SHA256 != hex.EncodeToString(want.Sum(nil)) {
		t.Fatalf("Put reported %d bytes and %s, want %d and %x", info.Size, info.SHA256, n, want.Sum(nil))
	}
	rc, got, err := s.Get(ctx, "big/recording.wav")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	copied, err := io.Copy(h, rc)
	rc.Close()
	if err != nil || copied != int64(n) || got.Size != int64(n) || hex.EncodeToString(h.Sum(nil)) != info.SHA256 {
		t.Fatalf("read back %d bytes, %v", copied, err)
	}
	off, length := n/3, n/5
	rc, ri, err := s.GetRange(ctx, "big/recording.wav", int64(off), int64(length))
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(rc)
	rc.Close()
	if ri.Size != int64(n) || !bytes.Equal(part, patternAt(off, length)) {
		t.Errorf("a range of %d bytes at %d came back wrong (%d bytes, whole size %d)", length, off, len(part), ri.Size)
	}
}
