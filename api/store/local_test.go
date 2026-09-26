package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func newLocal(t *testing.T) *Local {
	t.Helper()
	s, err := OpenLocal(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func mustPut(t *testing.T, s Store, key, body string) Info {
	t.Helper()
	info, err := s.Put(context.Background(), key, strings.NewReader(body))
	if err != nil {
		t.Fatalf("Put(%q): %v", key, err)
	}
	return info
}

func mustRead(t *testing.T, s Store, key string) string {
	t.Helper()
	rc, _, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("Get(%q): %v", key, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// leftovers lists any temporary file under root. A failed Put must leave none.
func leftovers(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(d.Name(), tempPrefix) {
			found = append(found, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestPutThenGetRoundTrips(t *testing.T) {
	s := newLocal(t)
	before := time.Now().Add(-time.Second)
	body := `{"schema":"xkl.annotation/1"}`

	put := mustPut(t, s, "users/u1/corpora/c/utt001.annot.json", body)

	if got := mustRead(t, s, "users/u1/corpora/c/utt001.annot.json"); got != body {
		t.Errorf("read back %q, want %q", got, body)
	}
	// The digest is computed by the store while the bytes stream, and checked
	// here against one computed independently.
	if want := sha([]byte(body)); put.SHA256 != want {
		t.Errorf("Put SHA256 = %s, want %s", put.SHA256, want)
	}
	if put.Size != int64(len(body)) || put.Key != "users/u1/corpora/c/utt001.annot.json" {
		t.Errorf("Put info = %+v", put)
	}
	if put.ModTime.Before(before) {
		t.Errorf("ModTime %v is before the write started", put.ModTime)
	}

	stat, err := s.Stat(context.Background(), put.Key)
	if err != nil {
		t.Fatal(err)
	}
	if stat.Size != put.Size || stat.SHA256 != "" {
		// Stat does not hash: reading every object to answer a listing would
		// turn it into a scan.
		t.Errorf("Stat info = %+v", stat)
	}
}

func TestPutReplacesAnExistingObject(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "a", "first, and longer")
	mustPut(t, s, "a", "second")
	if got := mustRead(t, s, "a"); got != "second" {
		t.Errorf("got %q, want the replacement, with none of the old tail", got)
	}
}

func TestPutCanStoreNothing(t *testing.T) {
	s := newLocal(t)
	info := mustPut(t, s, "empty", "")
	if info.Size != 0 || info.SHA256 != sha(nil) {
		t.Errorf("empty object info = %+v", info)
	}
	if got := mustRead(t, s, "empty"); got != "" {
		t.Errorf("got %q", got)
	}
}

// A reader that gives some bytes and then fails, like a connection dropping
// during an upload.
type failingReader struct {
	data []byte
	err  error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

func TestAFailedPutLeavesTheOldObjectAndNoTemporaryFile(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "a/b", "the original")

	boom := errors.New("connection reset")
	_, err := s.Put(context.Background(), "a/b", &failingReader{data: []byte("half of the new o"), err: boom})
	if !errors.Is(err, boom) {
		t.Fatalf("Put error = %v, want the reader's error", err)
	}

	// This is the atomicity claim: an upload that dies half-way is invisible.
	if got := mustRead(t, s, "a/b"); got != "the original" {
		t.Errorf("after a failed Put the object reads %q", got)
	}
	if left := leftovers(t, s.Root()); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestAFailedPutOfANewKeyLeavesNothing(t *testing.T) {
	s := newLocal(t)
	_, err := s.Put(context.Background(), "new/key", &failingReader{data: []byte("part"), err: io.ErrUnexpectedEOF})
	if err == nil {
		t.Fatal("expected an error")
	}
	if _, err := s.Stat(context.Background(), "new/key"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a failed Put created the object: Stat = %v", err)
	}
	if left := leftovers(t, s.Root()); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestPutStopsWhenTheContextEnds(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "k", "old")

	ctx, cancel := context.WithCancel(context.Background())
	chunks := 0
	r := readerFunc(func(p []byte) (int, error) {
		chunks++
		if chunks == 3 {
			cancel() // the caller gives up part-way through the body
		}
		return copy(p, "0123456789"), nil // never ends by itself
	})

	done := make(chan error, 1)
	go func() { _, err := s.Put(ctx, "k", r); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Put error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Put kept reading after its context ended")
	}
	if got := mustRead(t, s, "k"); got != "old" {
		t.Errorf("a cancelled Put changed the object to %q", got)
	}
	if left := leftovers(t, s.Root()); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestEveryMethodRefusesAnEndedContext(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "k", "v")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, err := s.Get(ctx, "k"); !errors.Is(err, context.Canceled) {
		t.Errorf("Get = %v", err)
	}
	if _, err := s.Stat(ctx, "k"); !errors.Is(err, context.Canceled) {
		t.Errorf("Stat = %v", err)
	}
	if _, err := s.Put(ctx, "k2", strings.NewReader("x")); !errors.Is(err, context.Canceled) {
		t.Errorf("Put = %v", err)
	}
	if err := s.Delete(ctx, "k"); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete = %v", err)
	}
	if _, err := s.List(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("List = %v", err)
	}
}

func TestMissingObjects(t *testing.T) {
	s := newLocal(t)
	ctx := context.Background()
	if _, _, err := s.Get(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get = %v, want ErrNotFound", err)
	}
	if _, err := s.Stat(ctx, "no/such/deep/key"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Stat = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete = %v, want ErrNotFound", err)
	}
}

func TestDeleteRemovesTheObject(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "a/b", "x")
	if err := s.Delete(context.Background(), "a/b"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat(context.Background(), "a/b"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after Delete, Stat = %v", err)
	}
}

// A prefix is not an object. "a" in a/b is a folder on disk, and treating it
// as an object would let Delete("a") remove everything below it.
func TestAPrefixIsNotAnObject(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "a/b", "x")
	ctx := context.Background()

	if _, err := s.Stat(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Stat(prefix) = %v, want ErrNotFound", err)
	}
	if _, _, err := s.Get(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(prefix) = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete(prefix) = %v, want ErrNotFound", err)
	}
	if got := mustRead(t, s, "a/b"); got != "x" {
		t.Errorf("Delete(prefix) damaged what is below it: %q", got)
	}
}

func TestAnObjectCannotAlsoBeAPrefix(t *testing.T) {
	s := newLocal(t)
	ctx := context.Background()

	mustPut(t, s, "a", "an object")
	if _, err := s.Put(ctx, "a/b", strings.NewReader("x")); !errors.Is(err, ErrConflict) {
		t.Errorf("Put under an object = %v, want ErrConflict", err)
	}
	if _, err := s.Stat(ctx, "a/b"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Stat under an object = %v, want ErrNotFound", err)
	}

	mustPut(t, s, "p/q", "x")
	if _, err := s.Put(ctx, "p", strings.NewReader("y")); !errors.Is(err, ErrConflict) {
		t.Errorf("Put over a prefix = %v, want ErrConflict", err)
	}
	if got := mustRead(t, s, "p/q"); got != "x" {
		t.Errorf("a refused Put changed %q", got)
	}
}

func TestListIsSortedRecursiveAndWholeSegment(t *testing.T) {
	s := newLocal(t)
	for _, key := range []string{
		"corpora/a/x.json", "corpora/a/sub/y.json", "corpora/ab/z.json",
		"corpora/b.json", "settings/user.json", "top",
	} {
		mustPut(t, s, key, key)
	}
	ctx := context.Background()
	keys := func(prefix string) []string {
		t.Helper()
		infos, err := s.List(ctx, prefix)
		if err != nil {
			t.Fatalf("List(%q): %v", prefix, err)
		}
		var out []string
		for _, i := range infos {
			out = append(out, i.Key)
		}
		return out
	}
	same := func(got, want []string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}

	same(keys(""), []string{"corpora/a/sub/y.json", "corpora/a/x.json", "corpora/ab/z.json", "corpora/b.json", "settings/user.json", "top"})
	// Whole segments: "corpora/a" must not match "corpora/ab".
	same(keys("corpora/a"), []string{"corpora/a/sub/y.json", "corpora/a/x.json"})
	same(keys("corpora"), []string{"corpora/a/sub/y.json", "corpora/a/x.json", "corpora/ab/z.json", "corpora/b.json"})
	same(keys("corpora/a/sub"), []string{"corpora/a/sub/y.json"})
	// A prefix that is itself an object lists that object.
	same(keys("top"), []string{"top"})
	same(keys("corpora/b.json"), []string{"corpora/b.json"})
	// Nothing there is an empty list, not an error.
	same(keys("nothing/here"), nil)
	same(keys("top/below"), nil)
}

func TestListSkipsTemporaryFilesAndFolders(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "d/real", "x")
	// What a crashed Put leaves behind.
	stray := filepath.Join(s.Root(), "d", tempPrefix+"12345")
	if err := os.WriteFile(stray, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.Root(), "emptydir"), 0o700); err != nil {
		t.Fatal(err)
	}

	infos, err := s.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 || infos[0].Key != "d/real" {
		t.Errorf("List = %+v, want only d/real", infos)
	}
}

// The security-relevant ones. The check is on the RESOLVED path, because
// refusing ".." in a key catches the obvious attempt and misses a symlink that
// is already in the store and points out of it.
func TestSymlinksCannotLeadOutOfTheStore(t *testing.T) {
	s := newLocal(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("not yours"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(s.Root(), name)); err != nil {
			t.Skipf("cannot create symlinks here: %v", err)
		}
	}
	link(outside, "outdir") // a folder in the store that is really outside
	link(secret, "leak")    // an object that is really a file outside
	link("/does/not/exist", "dangling")
	ctx := context.Background()

	if _, err := s.Put(ctx, "outdir/planted", strings.NewReader("x")); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Put through a link out = %v, want ErrInvalidKey", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "planted")); err == nil {
		t.Error("a Put wrote outside the store")
	}
	if _, _, err := s.Get(ctx, "outdir/secret"); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Get through a link out = %v, want ErrInvalidKey", err)
	}
	if _, err := s.Stat(ctx, "outdir/secret"); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Stat through a link out = %v, want ErrInvalidKey", err)
	}
	if _, _, err := s.Get(ctx, "leak"); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Get of a link to an outside file = %v, want ErrInvalidKey", err)
	}
	if err := s.Delete(ctx, "outdir/secret"); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Delete through a link out = %v, want ErrInvalidKey", err)
	}
	// A listing does not follow a link, so the link itself lists as nothing;
	// going further through it is refused like any other access.
	if infos, err := s.List(ctx, "outdir"); err != nil || len(infos) != 0 {
		t.Errorf("List(link out) = %v, %v; want nothing and no error", infos, err)
	}
	if _, err := s.List(ctx, "outdir/sub"); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("List through a link out = %v, want ErrInvalidKey", err)
	}

	// Deleting the link removes the link, never what it points at.
	if err := s.Delete(ctx, "leak"); err != nil {
		t.Errorf("Delete(link) = %v", err)
	}
	if b, err := os.ReadFile(secret); err != nil || string(b) != "not yours" {
		t.Errorf("deleting a link damaged the file outside: %q, %v", b, err)
	}

	if _, _, err := s.Get(ctx, "dangling"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(dangling) = %v, want ErrNotFound", err)
	}
}

func TestSymlinksInsideTheStoreAreFollowed(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "real/x", "inside")
	if err := os.Symlink(filepath.Join(s.Root(), "real"), filepath.Join(s.Root(), "alias")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	// A large corpus kept elsewhere under the store, reached by another name,
	// is a reasonable thing to want; only a link OUT is refused.
	if got := mustRead(t, s, "alias/x"); got != "inside" {
		t.Errorf("read through an inside link: %q", got)
	}
	mustPut(t, s, "alias/y", "written through the link")
	if got := mustRead(t, s, "real/y"); got != "written through the link" {
		t.Errorf("a write through an inside link landed elsewhere: %q", got)
	}
	// A listing does not follow links: keys come out under the name asked for.
	infos, err := s.List(context.Background(), "alias")
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 0 {
		t.Errorf("List followed a link: %+v", infos)
	}
}

func TestConcurrentPutsNeverInterleaveAndReadersNeverSeeAPartialObject(t *testing.T) {
	s := newLocal(t)
	const writers, writes, size = 6, 8, 256 << 10

	payload := func(w int) []byte { return bytes.Repeat([]byte{byte('a' + w)}, size) }
	valid := make(map[string]bool)
	for w := 0; w < writers; w++ {
		valid[sha(payload(w))] = true
	}
	mustPut(t, s, "k", string(payload(0)))

	var wg sync.WaitGroup
	stop := make(chan struct{})
	var readerErr error
	var readerOnce sync.Once
	fail := func(err error) { readerOnce.Do(func() { readerErr = err }) }

	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			rc, _, err := s.Get(context.Background(), "k")
			if err != nil {
				fail(err)
				return
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				fail(err)
				return
			}
			if len(b) != size || !valid[sha(b)] {
				fail(fmt.Errorf("a reader saw a partial or mixed object: %d bytes", len(b)))
				return
			}
		}
	}()

	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < writes; i++ {
				if _, err := s.Put(context.Background(), "k", bytes.NewReader(payload(w))); err != nil {
					t.Errorf("writer %d: %v", w, err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(stop)

	if readerErr != nil {
		t.Fatal(readerErr)
	}
	final, _, err := s.Get(context.Background(), "k")
	if err != nil {
		t.Fatal(err)
	}
	defer final.Close()
	b, _ := io.ReadAll(final)
	if len(b) != size || !valid[sha(b)] {
		t.Errorf("final object is not exactly one writer's payload (%d bytes)", len(b))
	}
	if left := leftovers(t, s.Root()); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

// A waveform is large and this is the path it takes. The digest of 24 MiB that
// never sat in memory whole, against one computed independently.
func TestPutStreamsALargeObject(t *testing.T) {
	s := newLocal(t)
	const n = 24 << 20
	gen := func() io.Reader {
		return io.LimitReader(readerFunc(func(p []byte) (int, error) {
			for i := range p {
				p[i] = byte(i * 7)
			}
			return len(p), nil
		}), n)
	}
	want := sha256.New()
	if _, err := io.Copy(want, gen()); err != nil {
		t.Fatal(err)
	}

	info, err := s.Put(context.Background(), "audio/long.wav", gen())
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != n || info.SHA256 != hex.EncodeToString(want.Sum(nil)) {
		t.Errorf("info = %+v", info)
	}
}

func TestOpenLocal(t *testing.T) {
	t.Run("creates a missing root", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "not", "yet", ".mxklab")
		s, err := OpenLocal(root)
		if err != nil {
			t.Fatal(err)
		}
		mustPut(t, s, "k", "v")
	})
	t.Run("refuses a file as the root", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "afile")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenLocal(file); err == nil {
			t.Error("a file was accepted as a store root")
		}
	})
	t.Run("works when the root is reached through a symlink", func(t *testing.T) {
		real := t.TempDir()
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(real, link); err != nil {
			t.Skipf("cannot create symlinks here: %v", err)
		}
		s, err := OpenLocal(link)
		if err != nil {
			t.Fatal(err)
		}
		// Were the root left unresolved, every key would look like an escape.
		mustPut(t, s, "a/b", "x")
		if got := mustRead(t, s, "a/b"); got != "x" {
			t.Errorf("got %q", got)
		}
	})
}

func TestFilesAndFoldersArePrivateToTheUser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits")
	}
	s := newLocal(t)
	mustPut(t, s, "a/b", "x")
	for path, want := range map[string]os.FileMode{
		filepath.Join(s.Root(), "a"):      0o700,
		filepath.Join(s.Root(), "a", "b"): 0o600,
	} {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

// Messages name keys, never paths: where a store lives is private to it.
func TestErrorsDoNotRevealThePathOnDisk(t *testing.T) {
	s := newLocal(t)
	_, _, err := s.Get(context.Background(), "missing/key")
	if err == nil || strings.Contains(err.Error(), s.Root()) {
		t.Errorf("error %v mentions the root %s", err, s.Root())
	}
}

func TestGetRange(t *testing.T) {
	s := newLocal(t)
	body := "0123456789"
	mustPut(t, s, "a/b.wav", body)
	read := func(off, n int64) (string, Info, error) {
		rc, info, err := s.GetRange(context.Background(), "a/b.wav", off, n)
		if err != nil {
			return "", info, err
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		return string(b), info, err
	}
	for _, c := range []struct {
		off, n int64
		want   string
	}{
		{0, 10, body}, {0, -1, body}, {3, 4, "3456"}, {3, -1, "3456789"}, {9, 100, "9"}, {10, -1, ""}, {10, 5, ""}, {0, 0, ""}, {5, 0, ""},
	} {
		got, info, err := read(c.off, c.n)
		if err != nil || got != c.want {
			t.Errorf("range %d,%d: %q %v, want %q", c.off, c.n, got, err, c.want)
		}
		if info.Size != 10 || info.Key != "a/b.wav" {
			t.Errorf("the Info is the whole object's: %+v", info)
		}
	}
	for _, off := range []int64{-1, 11, 1 << 40} {
		if _, _, err := read(off, 1); !errors.Is(err, ErrInvalidRange) {
			t.Errorf("offset %d: %v", off, err)
		}
	}
	if _, _, err := s.GetRange(context.Background(), "a/missing.wav", 0, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("%v", err)
	}
	if _, _, err := s.GetRange(context.Background(), "../x", 0, 1); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.GetRange(ctx, "a/b.wav", 0, 1); err == nil {
		t.Error("an ended context was accepted")
	}
}

func TestGetRangeDoesNotReadTheRest(t *testing.T) {
	// A range of a large object costs the range, not the object.
	s := newLocal(t)
	if _, err := s.Put(context.Background(), "big.wav", io.LimitReader(zeros{}, 64<<20)); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	rc, _, err := s.GetRange(context.Background(), "big.wav", 60<<20, 1024)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	runtime.ReadMemStats(&after)
	if len(b) != 1024 || after.TotalAlloc-before.TotalAlloc > 4<<20 {
		t.Errorf("%d bytes read, %d allocated", len(b), after.TotalAlloc-before.TotalAlloc)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }
