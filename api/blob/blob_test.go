package blob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

var ctx = context.Background()

// wav returns n bytes that begin like a WAV file.
func wav(n int) []byte {
	b := make([]byte, n)
	copy(b, "RIFF\x00\x00\x00\x00WAVE")
	for i := 12; i < n; i++ {
		b[i] = byte(i * 7)
	}
	return b
}

func newService(t *testing.T, o Options) (*Service, *store.Local) {
	t.Helper()
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return New(st, o), st
}

func exists(st store.Store, key string) bool { _, err := st.Stat(ctx, key); return err == nil }

func list(t *testing.T, st store.Store) []string {
	t.Helper()
	infos, err := st.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, in := range infos {
		out = append(out, in.Key)
	}
	return out
}

func TestPutStoresAndHashes(t *testing.T) {
	s, st := newService(t, Options{})
	data := wav(5000)
	info, err := s.Put(ctx, "corpora/c1/clip.wav", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if info.Size != 5000 || info.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("%+v", info)
	}
	rc, _, _ := st.Get(ctx, "corpora/c1/clip.wav")
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, data) {
		t.Error("stored bytes differ")
	}
	// Upper-case extension is the same type.
	if _, err := s.Put(ctx, "corpora/c1/LOUD.WAV", bytes.NewReader(wav(100))); err != nil {
		t.Error(err)
	}
	// RF64 is accepted.
	rf := wav(100)
	copy(rf, "RF64")
	if _, err := s.Put(ctx, "corpora/c1/big.wav", bytes.NewReader(rf)); err != nil {
		t.Error(err)
	}
}

func TestOnlyAllowedTypesAreStored(t *testing.T) {
	s, st := newService(t, Options{})
	for name, c := range map[string]struct {
		key  string
		data []byte
	}{
		"json":            {"a/x.json", wav(100)},
		"JSON":            {"a/x.JSON", wav(100)},
		"no extension":    {"a/x", wav(100)},
		"only extension":  {"a/.wav", wav(100)},
		"other extension": {"a/x.mp3", wav(100)},
		"double":          {"a/x.wav.exe", wav(100)},
		"not riff":        {"a/x.wav", append([]byte("GIF89a......"), make([]byte, 100)...)},
		"riff not wave":   {"a/x.wav", append([]byte("RIFF\x00\x00\x00\x00AVI "), make([]byte, 100)...)},
		"empty":           {"a/x.wav", nil},
		"short":           {"a/x.wav", []byte("RIFF")},
		"html":            {"a/x.wav", []byte("<html><script>alert(1)</script></html>")},
	} {
		if _, err := s.Put(ctx, c.key, bytes.NewReader(c.data)); !errors.Is(err, ErrType) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := list(t, st); len(got) != 0 {
		t.Errorf("a refused file was stored: %v", got)
	}
}

func TestJSONCanNeverBeABlobType(t *testing.T) {
	for _, ext := range []string{".json", ".JSON", ".Json"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted as a blob type", ext)
				}
			}()
			New(nil, Options{Types: map[string]Type{ext: WAV}})
		}()
	}
}

// slow returns n bytes after the wav header, counting what was asked for.
type counting struct {
	n    atomic.Int64
	size int64
}

func (c *counting) Read(p []byte) (int, error) {
	if c.n.Load() >= c.size {
		return 0, io.EOF
	}
	k := min(int64(len(p)), c.size-c.n.Load())
	copy(p, "RIFF\x00\x00\x00\x00WAVE")
	c.n.Add(k)
	return int(k), nil
}

func TestTheLimitCutsTheUploadOff(t *testing.T) {
	s, st := newService(t, Options{MaxBytes: 100_000})
	src := &counting{size: 1 << 30}
	if _, err := s.Put(ctx, "a/big.wav", src); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("%v", err)
	}
	if src.n.Load() > 100_000+64<<10 {
		t.Errorf("read %d bytes of a 1 GiB upload before stopping", src.n.Load())
	}
	if got := list(t, st); len(got) != 0 {
		t.Errorf("%v", got)
	}
	// Exactly the limit is fine, one more is not.
	if _, err := s.Put(ctx, "a/exact.wav", bytes.NewReader(wav(100_000))); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	if _, err := s.Put(ctx, "a/over.wav", bytes.NewReader(wav(100_001))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("one over: %v", err)
	}
	if exists(st, "a/over.wav") {
		t.Error("stored")
	}
	// A reader that hands over its last bytes together with the end of input
	// must not slip one byte past the limit.
	if _, err := s.Put(ctx, "a/over2.wav", iotest.DataErrReader(bytes.NewReader(wav(100_001)))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("last bytes with EOF: %v", err)
	}
	if _, err := s.Put(ctx, "a/exact2.wav", iotest.DataErrReader(bytes.NewReader(wav(100_000)))); err != nil {
		t.Errorf("at the limit, last bytes with EOF: %v", err)
	}
	if exists(st, "a/over2.wav") {
		t.Error("stored")
	}
	if s.MaxBytes() != 100_000 {
		t.Error(s.MaxBytes())
	}
}

func TestAnUploadIsStreamedNotBuffered(t *testing.T) {
	s, _ := newService(t, Options{MaxBytes: 256 << 20})
	src := &counting{size: 96 << 20}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	if _, err := s.Put(ctx, "a/long.wav", src); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	// Copy buffers are a few tens of KiB; the file is 96 MiB.
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 8<<20 {
		t.Errorf("%d bytes allocated for a 96 MiB upload", grew)
	}
}

func TestABlobIsWrittenOnce(t *testing.T) {
	s, st := newService(t, Options{})
	first := wav(300)
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(first)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(400))); !errors.Is(err, ErrExists) {
		t.Fatalf("%v", err)
	}
	rc, _, _ := st.Get(ctx, "a/x.wav")
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, first) {
		t.Error("the refused upload changed the stored file")
	}
	// Replacing means deleting first.
	if err := s.Delete(ctx, "a/x.wav"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(400))); err != nil {
		t.Error(err)
	}
	if err := s.Delete(ctx, "a/missing.wav"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%v", err)
	}
}

// gate is a reader that holds an upload open until released.
type gate struct {
	started chan struct{}
	release chan struct{}
	sent    bool
}

func (g *gate) Read(p []byte) (int, error) {
	if !g.sent {
		g.sent = true
		copy(p, "RIFF\x00\x00\x00\x00WAVE")
		close(g.started)
		return 12, nil
	}
	<-g.release
	return 0, io.EOF
}

func TestTwoUploadsOfOneNameDoNotRace(t *testing.T) {
	s, st := newService(t, Options{})
	g := &gate{started: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := s.Put(ctx, "a/x.wav", g); done <- err }()
	<-g.started
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(100))); !errors.Is(err, ErrBusy) {
		t.Errorf("second upload: %v", err)
	}
	if err := s.Delete(ctx, "a/x.wav"); !errors.Is(err, ErrBusy) {
		t.Errorf("delete during upload: %v", err)
	}
	// Another name is not held up.
	if _, err := s.Put(ctx, "a/y.wav", bytes.NewReader(wav(100))); err != nil {
		t.Errorf("another name: %v", err)
	}
	close(g.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !exists(st, "a/x.wav") {
		t.Error("the first upload did not land")
	}
	if s.locks.Idle() != 0 {
		t.Errorf("%d names still locked", s.locks.Idle())
	}
}

type failing struct{ sent bool }

func (f *failing) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		copy(p, "RIFF\x00\x00\x00\x00WAVE")
		return 12, nil
	}
	return 0, errors.New("connection reset")
}

func TestAnInterruptedUploadLeavesNothingAndFreesTheName(t *testing.T) {
	s, st := newService(t, Options{})
	if _, err := s.Put(ctx, "a/x.wav", &failing{}); err == nil {
		t.Fatal("no error")
	}
	if got := list(t, st); len(got) != 0 {
		t.Errorf("%v", got)
	}
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(100))); err != nil {
		t.Errorf("the name stayed locked: %v", err)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Put(c, "a/z.wav", bytes.NewReader(wav(100))); err == nil {
		t.Error("an ended context was accepted")
	}
}

func TestKeysAreChecked(t *testing.T) {
	s, st := newService(t, Options{})
	for _, k := range []string{"", "/abs.wav", "a/../b.wav", "a//b.wav", "a\\b.wav", "CON.wav", "a:b.wav", ".tmp-x.wav"} {
		if _, err := s.Put(ctx, k, bytes.NewReader(wav(100))); !errors.Is(err, store.ErrInvalidKey) {
			t.Errorf("%q: %v", k, err)
		}
	}
	for _, k := range []string{".xkl/x.wav", "a/.XKL/x.wav", "a/.xKl/h/y.wav"} {
		if _, err := s.Put(ctx, k, bytes.NewReader(wav(100))); !errors.Is(err, object.ErrReservedKey) {
			t.Errorf("%q: %v", k, err)
		}
		if _, err := s.Open(ctx, k); !errors.Is(err, object.ErrReservedKey) {
			t.Errorf("open %q: %v", k, err)
		}
		if err := s.Delete(ctx, k); !errors.Is(err, object.ErrReservedKey) {
			t.Errorf("delete %q: %v", k, err)
		}
	}
	if got := list(t, st); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

func TestTheBlobRoutesWillNotReadAnObject(t *testing.T) {
	s, st := newService(t, Options{})
	if _, err := st.Put(ctx, "a/doc.json", strings.NewReader(`{"schema":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, "a/doc.json"); !errors.Is(err, ErrType) {
		t.Errorf("%v", err)
	}
	if err := s.Delete(ctx, "a/doc.json"); !errors.Is(err, ErrType) {
		t.Errorf("a document was deleted through the blob routes: %v", err)
	}
	if !exists(st, "a/doc.json") {
		t.Error("gone")
	}
}

// --- reading ---------------------------------------------------------------------------------

func TestFileIsASeekableReader(t *testing.T) {
	s, _ := newService(t, Options{})
	data := wav(10_000)
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	f, err := s.Open(ctx, "a/x.wav")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Info().Size != 10_000 || f.ContentType() != "audio/wav" {
		t.Errorf("%+v %s", f.Info(), f.ContentType())
	}
	buf := make([]byte, 100)
	read := func(off int64, whence int) []byte {
		pos, err := f.Seek(off, whence)
		if err != nil {
			t.Fatalf("seek %d,%d: %v", off, whence, err)
		}
		n, _ := io.ReadFull(f, buf)
		out := append([]byte(nil), buf[:n]...)
		if want := data[pos:min(pos+100, 10_000)]; !bytes.Equal(out, want) {
			t.Errorf("seek %d,%d: wrong bytes", off, whence)
		}
		return out
	}
	read(0, io.SeekStart)
	read(5000, io.SeekStart)
	read(-100, io.SeekEnd)
	read(0, io.SeekStart)
	if p, _ := f.Seek(50, io.SeekCurrent); p != 150 {
		t.Errorf("relative seek landed at %d", p)
	}
	if n, err := f.Seek(0, io.SeekEnd); n != 10_000 || err != nil {
		t.Errorf("%d %v", n, err)
	}
	if n, err := f.Read(buf); n != 0 || err != io.EOF {
		t.Errorf("at the end: %d %v", n, err)
	}
	if _, err := f.Seek(20_000, io.SeekStart); err != nil {
		t.Error("seeking past the end is allowed, as for a file")
	}
	if n, err := f.Read(buf); n != 0 || err != io.EOF {
		t.Errorf("past the end: %d %v", n, err)
	}
	for _, c := range [][2]int64{{-1, io.SeekStart}, {-20_001, io.SeekEnd}, {0, 9}} {
		if _, err := f.Seek(c[0], int(c[1])); err == nil {
			t.Errorf("seek %v accepted", c)
		}
	}
	// A whole read matches.
	f.Seek(0, io.SeekStart)
	all, _ := io.ReadAll(f)
	if !bytes.Equal(all, data) {
		t.Error("whole read differs")
	}
}

func TestSeekingOpensNothing(t *testing.T) {
	s, st := newService(t, Options{})
	s.Put(ctx, "a/x.wav", bytes.NewReader(wav(1000)))
	counting := &countingStore{Store: st}
	s2 := New(counting, Options{})
	f, _ := s2.Open(ctx, "a/x.wav")
	f.Seek(0, io.SeekEnd)
	f.Seek(500, io.SeekStart)
	f.Seek(0, io.SeekStart)
	if counting.ranges.Load() != 0 {
		t.Errorf("%d reads of the store before any byte was asked for", counting.ranges.Load())
	}
	io.ReadAll(f)
	if counting.ranges.Load() != 1 {
		t.Errorf("%d range reads for one sequential read", counting.ranges.Load())
	}
}

type countingStore struct {
	store.Store
	ranges atomic.Int32
}

func (c *countingStore) GetRange(ctx context.Context, k string, off, n int64) (io.ReadCloser, store.Info, error) {
	c.ranges.Add(1)
	return c.Store.GetRange(ctx, k, off, n)
}

func TestAFileReplacedWhileOpenIsReportedNotMixed(t *testing.T) {
	s, st := newService(t, Options{})
	s.Put(ctx, "a/x.wav", bytes.NewReader(wav(1000)))
	f, _ := s.Open(ctx, "a/x.wav")
	defer f.Close()
	if err := s.Delete(ctx, "a/x.wav"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	st.Put(ctx, "a/x.wav", bytes.NewReader(wav(2000)))
	if _, err := io.ReadAll(f); !errors.Is(err, ErrChanged) {
		t.Errorf("%v", err)
	}
	if _, err := s.Open(ctx, "a/none.wav"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%v", err)
	}
}

// Found by the independent review of PR #11.

func TestAnEnormousLimitDoesNotOverflow(t *testing.T) {
	s, _ := newService(t, Options{MaxBytes: math.MaxInt64})
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(100))); err != nil {
		t.Errorf("%v", err)
	}
}

func TestNamesThatDifferOnlyByCaseShareALock(t *testing.T) {
	// On a Windows or macOS disk these are one file, so they must not be
	// written at the same time.
	s, _ := newService(t, Options{})
	g := &gate{started: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := s.Put(ctx, "a/Clip.WAV", g); done <- err }()
	<-g.started
	if _, err := s.Put(ctx, "a/clip.wav", bytes.NewReader(wav(100))); !errors.Is(err, ErrBusy) {
		t.Errorf("a case variant was not held off: %v", err)
	}
	if err := s.Delete(ctx, "a/CLIP.wav"); !errors.Is(err, ErrBusy) {
		t.Errorf("%v", err)
	}
	close(g.release)
	<-done
}

// Found by the Copilot review of PR #11.

// rangeLog records each range the store is asked for, and can run a hook before
// answering the nth.
type rangeLog struct {
	store.Store
	mu     sync.Mutex
	calls  [][2]int64
	before func(n int)
}

func (r *rangeLog) GetRange(c context.Context, k string, off, n int64) (io.ReadCloser, store.Info, error) {
	r.mu.Lock()
	r.calls = append(r.calls, [2]int64{off, n})
	idx := len(r.calls)
	r.mu.Unlock()
	if r.before != nil {
		r.before(idx)
	}
	return r.Store.GetRange(c, k, off, n)
}

func TestReadsAreBoundedWindows(t *testing.T) {
	st, _ := store.OpenLocal(t.TempDir())
	log := &rangeLog{Store: st}
	s := New(log, Options{ReadChunk: 100})
	data := wav(1000)
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	f, _ := s.Open(ctx, "a/x.wav")
	defer f.Close()
	got, err := io.ReadAll(f)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("%v", err)
	}
	if len(log.calls) != 10 {
		t.Fatalf("%d store reads: %v", len(log.calls), log.calls)
	}
	for i, c := range log.calls {
		if c[0] != int64(i)*100 || c[1] != 100 {
			t.Errorf("read %d asked for offset %d length %d", i, c[0], c[1])
		}
	}
	// From the middle: only windows from there on, never an open-ended read.
	log.calls = nil
	f.Seek(950, io.SeekStart)
	tail, _ := io.ReadAll(f)
	if !bytes.Equal(tail, data[950:]) || len(log.calls) != 1 || log.calls[0] != [2]int64{950, 50} {
		t.Errorf("%d bytes, reads %v", len(tail), log.calls)
	}
	for _, c := range log.calls {
		if c[1] < 0 {
			t.Error("an unbounded read was requested")
		}
	}
}

func TestAReplacementBetweenWindowsIsDetected(t *testing.T) {
	st, _ := store.OpenLocal(t.TempDir())
	log := &rangeLog{Store: st}
	s := New(log, Options{ReadChunk: 100})
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(1000))); err != nil {
		t.Fatal(err)
	}
	f, _ := s.Open(ctx, "a/x.wav")
	defer f.Close()
	log.before = func(n int) {
		if n == 3 { // the file is replaced while the third window is being asked for
			st.Delete(ctx, "a/x.wav")
			st.Put(ctx, "a/x.wav", bytes.NewReader(wav(1200)))
		}
	}
	got, err := io.ReadAll(f)
	if !errors.Is(err, ErrChanged) {
		t.Errorf("%v after %d bytes", err, len(got))
	}
	if len(got) != 200 {
		t.Errorf("%d bytes were handed over before the change was noticed, want the 200 of the first two windows", len(got))
	}
}

func TestAFileThatShrinksIsAnErrorNotAShortRead(t *testing.T) {
	st, _ := store.OpenLocal(t.TempDir())
	log := &rangeLog{Store: st}
	s := New(log, Options{ReadChunk: 100})
	s.Put(ctx, "a/x.wav", bytes.NewReader(wav(300)))
	f, _ := s.Open(ctx, "a/x.wav")
	defer f.Close()
	// Truncate in place under the open window: the store says the bytes are not there.
	log.before = func(n int) {
		if n == 2 {
			st.Delete(ctx, "a/x.wav")
			st.Put(ctx, "a/x.wav", bytes.NewReader(wav(150)))
		}
	}
	if _, err := io.ReadAll(f); err == nil {
		t.Error("a file that shrank was read to a clean end")
	}
}

// --- the catalog is told ---------------------------------------------------------

type events struct {
	mu sync.Mutex
	es []change.Event
}

func (e *events) Record(_ context.Context, ev change.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.es = append(e.es, ev)
}

func (e *events) take() []change.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.es
	e.es = nil
	return out
}

func TestUploadsAndDeletesAreReportedAndFailuresAreNot(t *testing.T) {
	rec := &events{}
	s, _ := newService(t, Options{Recorder: rec, MaxBytes: 5000})
	data := wav(3000)
	info, err := s.Put(ctx, "a/x.wav", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got := rec.take()
	if len(got) != 1 || got[0].Key != "a/x.wav" || got[0].Kind != change.Blob || got[0].Size != 3000 || got[0].SHA256 != info.SHA256 ||
		got[0].Deleted || got[0].HistoryBytes != 0 || got[0].Modified.IsZero() {
		t.Fatalf("%+v", got)
	}
	// Nothing is reported for what did not happen.
	s.Put(ctx, "a/x.wav", bytes.NewReader(wav(100)))       // exists
	s.Put(ctx, "a/y.wav", bytes.NewReader(wav(9000)))      // too large
	s.Put(ctx, "a/z.wav", bytes.NewReader([]byte("nope"))) // not a wav
	s.Put(ctx, "a/w.wav", &failing{})                      // interrupted
	if got := rec.take(); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if err := s.Delete(ctx, "a/x.wav"); err != nil {
		t.Fatal(err)
	}
	got = rec.take()
	if len(got) != 1 || !got[0].Deleted || got[0].Key != "a/x.wav" || got[0].Kind != change.Blob {
		t.Errorf("%+v", got)
	}
	if err := s.Delete(ctx, "a/x.wav"); err == nil {
		t.Fatal("deleted twice")
	}
	if got := rec.take(); len(got) != 0 {
		t.Errorf("a failed delete was reported: %+v", got)
	}
}

// --- quota ----------------------------------------------------------------------------

type quotaFake struct {
	mu       sync.Mutex
	limit    int64
	used     int64
	inflight int64
	begun    int
	released int
	atRecord []int64
}

func (q *quotaFake) Record(_ context.Context, e change.Event) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.atRecord = append(q.atRecord, q.inflight)
	if e.Deleted {
		q.used = 0
		return
	}
	q.used += e.Size
}

func (q *quotaFake) Begin(string) change.Reservation {
	q.mu.Lock()
	q.begun++
	q.mu.Unlock()
	return &quotaRes{q: q}
}

type quotaRes struct {
	q    *quotaFake
	held int64
}

func (r *quotaRes) Add(n int64) error {
	r.q.mu.Lock()
	defer r.q.mu.Unlock()
	if n > 0 && r.q.used+r.q.inflight+n > r.q.limit {
		return &change.QuotaError{Limit: r.q.limit, Used: r.q.used + r.q.inflight, Wanted: n}
	}
	if n > 0 {
		r.q.inflight += n
		r.held += n
	}
	return nil
}

func (r *quotaRes) Release() {
	r.q.mu.Lock()
	defer r.q.mu.Unlock()
	r.q.inflight -= r.held
	r.q.released++
}

func TestAnUploadIsStoppedWhenItCrossesTheQuotaNotAfterwards(t *testing.T) {
	q := &quotaFake{limit: 1 << 20}
	s, st := newService(t, Options{Quota: q, Recorder: q, MaxBytes: 1 << 30})
	src := &counting{size: 1 << 30}
	if _, err := s.Put(ctx, "a/big.wav", src); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Fatalf("%v", err)
	}
	// Stopped near the line, not read to the end of a gigabyte.
	if src.n.Load() > (1<<20)+(128<<10) {
		t.Errorf("read %d bytes of an upload with room for 1 MiB", src.n.Load())
	}
	if got := list(t, st); len(got) != 0 {
		t.Errorf("a refused upload was stored: %v", got)
	}
	if q.begun != q.released || q.inflight != 0 {
		t.Errorf("reservations: %d opened, %d released, %d still held", q.begun, q.released, q.inflight)
	}
	// What did not fit does not stop what does.
	if _, err := s.Put(ctx, "a/small.wav", bytes.NewReader(wav(5000))); err != nil {
		t.Errorf("%v", err)
	}
}

func TestTheUploadReservationIsHeldUntilTheFileIsRecorded(t *testing.T) {
	q := &quotaFake{limit: 1 << 20}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(5000))); err != nil {
		t.Fatal(err)
	}
	if len(q.atRecord) != 1 || q.atRecord[0] <= 0 || q.inflight != 0 {
		t.Errorf("reserved when recorded: %v; afterwards: %d", q.atRecord, q.inflight)
	}
}

func TestAnUploadThatJustFitsIsStored(t *testing.T) {
	q := &quotaFake{limit: 400_000}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	info, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(400_000)))
	if err != nil || info.Size != 400_000 {
		t.Fatalf("%+v %v", info, err)
	}
	if q.used != 400_000 || q.inflight != 0 {
		t.Errorf("used %d, in flight %d", q.used, q.inflight)
	}
	if _, err := s.Put(ctx, "a/y.wav", bytes.NewReader(wav(100))); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("the user is exactly full: %v", err)
	}
	// A reader that returns its last bytes with EOF is counted too.
	q2 := &quotaFake{limit: 1000}
	s2, _ := newService(t, Options{Quota: q2, Recorder: q2})
	if _, err := s2.Put(ctx, "a/z.wav", iotest.DataErrReader(bytes.NewReader(wav(1001)))); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
}

func TestDeletingARecordingIsNeverRefusedForQuota(t *testing.T) {
	q := &quotaFake{limit: 1 << 20}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	if _, err := s.Put(ctx, "a/x.wav", bytes.NewReader(wav(1000))); err != nil {
		t.Fatal(err)
	}
	q.limit = 1 // lowered far below what is held
	if err := s.Delete(ctx, "a/x.wav"); err != nil {
		t.Errorf("%v", err)
	}
}

func TestUploadsThatEachFitButNotTogetherDoNotAllPass(t *testing.T) {
	q := &quotaFake{limit: 250_000}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	var wg sync.WaitGroup
	var ok, refused atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// The length is declared, as an HTTP upload's is: first come, first served.
			_, err := s.PutSized(ctx, fmt.Sprintf("a/r%d.wav", i), bytes.NewReader(wav(100_000)), 100_000)
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, change.ErrQuotaExceeded):
				refused.Add(1)
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 2 || ok.Load()+refused.Load() != 8 {
		t.Errorf("%d stored, %d refused: room for exactly two of 100 kB", ok.Load(), refused.Load())
	}
	if q.used > q.limit || q.inflight != 0 {
		t.Errorf("used %d of %d, %d in flight", q.used, q.limit, q.inflight)
	}
}

// Found by the independent review of PR #13.

// trickle delivers a WAV in two parts, holding the upload open between them.
type trickle struct {
	first   []byte
	rest    []byte
	started chan struct{}
	proceed chan struct{}
	stage   int
}

func (t *trickle) Read(p []byte) (int, error) {
	switch t.stage {
	case 0:
		t.stage = 1
		n := copy(p, t.first)
		t.first = t.first[n:]
		if len(t.first) == 0 {
			close(t.started)
			t.stage = 2
		} else {
			t.stage = 0
		}
		return n, nil
	case 2:
		<-t.proceed
		t.stage = 3
		fallthrough
	default:
		if len(t.rest) == 0 {
			return 0, io.EOF
		}
		n := copy(p, t.rest)
		t.rest = t.rest[n:]
		return n, nil
	}
}

func TestAnUploadInProgressHoldsOnlyWhatHasArrivedNotAStepAhead(t *testing.T) {
	// Two uploads that together fit the limit must both be accepted, however close
	// to the limit they come: 100 kB and 300 kB against 400 kB. Reserving ahead in
	// big steps would hold more for the first than has arrived and refuse the second.
	q := &quotaFake{limit: 400_000}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	data := wav(100_000)
	slow := &trickle{first: data[:20_000], rest: data[20_000:], started: make(chan struct{}), proceed: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := s.Put(ctx, "a/slow.wav", slow); done <- err }()
	<-slow.started
	if _, err := s.Put(ctx, "a/other.wav", bytes.NewReader(wav(300_000))); err != nil {
		t.Errorf("a second upload that fits beside the first was refused: %v", err)
	}
	close(slow.proceed)
	if err := <-done; err != nil {
		t.Errorf("the first upload: %v", err)
	}
	if q.used != 400_000 || q.inflight != 0 {
		t.Errorf("used %d, in flight %d", q.used, q.inflight)
	}
}

func TestUploadsOfUnknownLengthNeverOvershootEvenIfTheyCrowdEachOtherOut(t *testing.T) {
	// With no length to reserve up front each holds what has arrived, so near the
	// limit they can refuse each other when one of them would have fitted. That
	// costs an upload, never the limit.
	q := &quotaFake{limit: 250_000}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	var wg sync.WaitGroup
	var other atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Put(ctx, fmt.Sprintf("a/u%d.wav", i), bytes.NewReader(wav(100_000))); err != nil && !errors.Is(err, change.ErrQuotaExceeded) {
				other.Add(1)
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if q.used > q.limit || q.inflight != 0 {
		t.Errorf("used %d of %d, %d in flight", q.used, q.limit, q.inflight)
	}
}

func TestADeclaredLengthThatDoesNotFitIsRefusedBeforeAByteIsRead(t *testing.T) {
	q := &quotaFake{limit: 50_000}
	s, st := newService(t, Options{Quota: q, Recorder: q, MaxBytes: 1 << 30})
	src := &counting{size: 1 << 30}
	if _, err := s.PutSized(ctx, "a/big.wav", src, 10_000_000); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Fatalf("%v", err)
	}
	if src.n.Load() != 0 {
		t.Errorf("%d bytes were read of an upload that was never going to fit", src.n.Load())
	}
	if got := list(t, st); len(got) != 0 || q.inflight != 0 {
		t.Errorf("%v, %d in flight", got, q.inflight)
	}
	// One that fits is held for exactly its length, and what it does not use is given back.
	if _, err := s.PutSized(ctx, "a/ok.wav", bytes.NewReader(wav(1000)), 40_000); err != nil {
		t.Fatal(err)
	}
	if q.used != 1000 || q.inflight != 0 {
		t.Errorf("used %d, in flight %d: a client that sent less than it declared kept the rest", q.used, q.inflight)
	}
	// A declared length over the file limit is the file limit's refusal.
	s2, _ := newService(t, Options{Quota: &quotaFake{limit: 1 << 30}, MaxBytes: 1000})
	if _, err := s2.PutSized(ctx, "a/x.wav", bytes.NewReader(wav(100)), 5000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v", err)
	}
}

func TestAnUploadThatSendsMoreThanItDeclaredIsStillCounted(t *testing.T) {
	q := &quotaFake{limit: 10_000}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	// Declared 1000, sends 10500 a byte at a time (not possible over HTTP, possible
	// for another caller): what is used up of the declared credit stays used up.
	if _, err := s.PutSized(ctx, "a/liar.wav", iotest.OneByteReader(bytes.NewReader(wav(10_500))), 1000); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
	if q.used != 0 || q.inflight != 0 {
		t.Errorf("used %d, in flight %d", q.used, q.inflight)
	}
}

// --- an outcome the store could not settle (Copilot review of PR #15) ---------------------------------

type uncertainStore struct{ store.Store }

func (u uncertainStore) Put(c context.Context, k string, r io.Reader) (store.Info, error) {
	if _, err := u.Store.Put(c, k, r); err != nil { // carried out; the answer is lost
		return store.Info{}, err
	}
	return store.Info{}, fmt.Errorf("the answer was lost: %w", store.ErrUncertain)
}

type missingRec struct {
	events
	missed atomic.Int32
}

func (m *missingRec) Missed() { m.missed.Add(1) }

// A recording may have been stored though the upload was told otherwise. Nothing was
// recorded for it, so the catalog is told it is behind and will scan.
func TestAnUploadWhoseOutcomeIsUnknownTellsTheCatalogItIsBehind(t *testing.T) {
	local, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := &missingRec{}
	s := New(uncertainStore{local}, Options{Recorder: rec})
	_, err = s.Put(ctx, "a/x.wav", bytes.NewReader(wav(100)))
	if !errors.Is(err, store.ErrUncertain) {
		t.Fatalf("%v", err)
	}
	if rec.missed.Load() != 1 || len(rec.take()) != 0 {
		t.Errorf("missed %d, recorded %d: the catalog must be told it missed a change and nothing else", rec.missed.Load(), 0)
	}
}
