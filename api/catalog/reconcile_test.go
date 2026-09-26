package catalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"math"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

var alice = object.Identity{UserID: "alice", DeviceID: "d"}

func annotation(notes string) []byte {
	return []byte(fmt.Sprintf(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",
"recording":{"name":"clip","sample_rate":16000,"total_samples":0},"notes":%q,"tiers":[]}`, notes))
}

func wav(n int) []byte {
	b := make([]byte, n)
	copy(b, "RIFF\x00\x00\x00\x00WAVE")
	for i := 12; i < n; i++ {
		b[i] = byte(i)
	}
	return b
}

type world struct {
	st  *store.Local
	obj *object.Service
	blb *blob.Service
}

// newWorld builds the services over one store, with rec (may be nil) told of changes.
func newWorld(t *testing.T, st *store.Local, rec change.Recorder) *world {
	t.Helper()
	if st == nil {
		var err error
		st, err = store.OpenLocal(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
	}
	return &world{st: st, obj: object.New(st, object.Options{Recorder: rec}), blb: blob.New(st, blob.Options{Recorder: rec})}
}

func (w *world) write(t *testing.T, key, notes string, base int64) {
	t.Helper()
	if _, err := w.obj.Write(ctx, object.WriteRequest{Key: key, Doc: annotation(notes), BaseRev: base, By: alice}); err != nil {
		t.Fatal(err)
	}
}

func (w *world) put(t *testing.T, key string, n int) {
	t.Helper()
	if _, err := w.blb.Put(ctx, key, bytes.NewReader(wav(n))); err != nil {
		t.Fatal(err)
	}
}

// workload does a bit of everything.
func (w *world) workload(t *testing.T) {
	t.Helper()
	w.write(t, "users/alice/corpora/c1/a.annot.json", "one", 0)
	w.write(t, "users/alice/corpora/c1/a.annot.json", "two", 1)
	w.write(t, "users/alice/corpora/c1/a.annot.json", "three", 2)
	w.write(t, "users/alice/corpora/c1/b.annot.json", "b", 0)
	w.write(t, "users/alice/settings/user.json", "s", 0)
	w.write(t, "users/bob/corpora/c1/a.annot.json", "bobs", 0)
	w.write(t, "operator/lamit/meta.json", "op", 0)
	// A deleted object, a deleted-and-restored one, and a recreated one.
	if _, err := w.obj.Delete(ctx, "users/alice/corpora/c1/b.annot.json", 1, alice, object.Client{}); err != nil {
		t.Fatal(err)
	}
	w.write(t, "users/alice/settings/user.json", "s2", 1)
	w.put(t, "users/alice/corpora/c1/clip.wav", 5000)
	w.put(t, "users/alice/corpora/c1/gone.wav", 700)
	if err := w.blb.Delete(ctx, "users/alice/corpora/c1/gone.wav"); err != nil {
		t.Fatal(err)
	}
	w.put(t, "users/bob/rec.wav", 1234)
}

// view is what two catalogs must agree on: not the sequence numbers, which
// depend on the order things were noted in.
func view(t *testing.T, c *Catalog) map[string]string {
	t.Helper()
	m := map[string]string{}
	es, _, err := c.List("", "", 100000)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		m[e.Key] = fmt.Sprintf("%s rev=%d sha=%s size=%d mod=%s hist=%d", e.Kind, e.Rev, e.SHA256, e.Size, e.Modified.Format("15:04:05.000000000"), e.HistRev)
	}
	// Tombstones too, of objects. A deleted recording leaves no trace in the store
	// (it has no history), so a rebuilt catalog cannot know of it; consumers of the
	// feed start again after a rebuild (the epoch changes), so nothing is lost.
	for _, root := range []string{"users/alice/", "users/bob/", ""} {
		changes, _, _, _ := c.Changes(root, "", 0, 100000)
		for _, e := range changes {
			if e.Deleted && e.Kind == change.Object {
				m[e.Key] = fmt.Sprintf("deleted %s rev=%d sha=%s mod=%s hist=%d", e.Kind, e.Rev, e.SHA256, e.Modified.Format("15:04:05.000000000"), e.HistRev)
			}
		}
	}
	for _, root := range []string{"users/alice/", "users/bob/", ""} {
		n, _ := c.Usage(root)
		m["usage "+root] = fmt.Sprint(n)
	}
	return m
}

func diff(a, b map[string]string) string {
	var out []string
	for k, v := range a {
		if b[k] != v {
			out = append(out, fmt.Sprintf("%s:\n   live    %s\n   rebuilt %s", k, v, b[k]))
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, "only rebuilt: "+k)
		}
	}
	return strings.Join(out, "\n")
}

// The property the design rests on: the catalog is derived. What the services
// recorded as they went, and what a scan of the store finds from nothing, are the
// same catalog.
func TestARebuiltCatalogEqualsTheOneRecordedLive(t *testing.T) {
	live := open(t)
	w := newWorld(t, nil, live)
	w.workload(t)

	rebuilt := open(t)
	rep, err := rebuilt.Reconcile(ctx, w.st, ReconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if d := diff(view(t, live), view(t, rebuilt)); d != "" {
		t.Errorf("a rebuilt catalog differs from the live one:\n%s", d)
	}
	if rep.Added == 0 || rep.Tombstones != 1 || rep.Damaged != 0 {
		t.Errorf("%+v", rep)
	}
	// The totals are the sum of every file in the store, history included.
	var sum int64
	infos, _ := w.st.List(ctx, "")
	for _, in := range infos {
		if strings.HasPrefix(in.Key, "users/alice/") {
			sum += in.Size
		}
	}
	if n, _ := live.Usage("users/alice/"); n != sum {
		t.Errorf("live usage %d, the store holds %d", n, sum)
	}
	if n, _ := rebuilt.Usage("users/alice/"); n != sum {
		t.Errorf("rebuilt usage %d, the store holds %d", n, sum)
	}
}

func TestReconcilingARightCatalogChangesNothingAndReadsNothing(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, c)
	w.workload(t)
	before, _ := c.Seq()
	spy := &getSpy{Store: w.st}
	rep, err := c.Reconcile(ctx, spy, ReconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	after, _ := c.Seq()
	if before != after || rep.Added+rep.Updated+rep.Removed+rep.Tombstones != 0 {
		t.Errorf("a right catalog was changed: seq %d -> %d, %+v", before, after, rep)
	}
	if spy.gets.Load() != 0 {
		t.Errorf("%d documents were read to confirm what was already known", spy.gets.Load())
	}
}

type getSpy struct {
	store.Store
	gets  atomic.Int32
	lists atomic.Int32
}

func (g *getSpy) List(c context.Context, p string) ([]store.Info, error) {
	g.lists.Add(1)
	return g.Store.List(c, p)
}

func (g *getSpy) Get(c context.Context, k string) (io.ReadCloser, store.Info, error) {
	g.gets.Add(1)
	return g.Store.Get(c, k)
}

func TestReconcileFindsWhatHappenedBehindTheCatalogsBack(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, c)
	w.workload(t)
	feed := func() uint64 { n, _ := c.Seq(); return n }
	mark := feed()

	// Written by hand, deleted by hand, and a recording added, all unseen.
	hand := w.st
	if _, err := hand.Put(ctx, "users/alice/notes/hand.json", strings.NewReader(`{"schema":"x","_provenance":{"saved_by":"u","saved_at":"2026-11-01T12:00:00Z","rev":7,"base_rev":6,"content_sha256":"`+strings.Repeat("c", 64)+`"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := hand.Delete(ctx, "users/alice/corpora/c1/clip.wav"); err != nil {
		t.Fatal(err)
	}
	if _, err := hand.Put(ctx, "users/alice/corpora/c1/new.wav", bytes.NewReader(wav(300))); err != nil {
		t.Fatal(err)
	}
	// A document with no provenance is listed, not hidden.
	if _, err := hand.Put(ctx, "users/alice/notes/damaged.json", strings.NewReader(`{"schema":"x"}`)); err != nil {
		t.Fatal(err)
	}

	rep, err := c.Reconcile(ctx, hand, ReconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 3 || rep.Removed != 1 || rep.Damaged != 1 {
		t.Errorf("%+v", rep)
	}
	e, ok, _ := c.Get("users/alice/notes/hand.json")
	if !ok || e.Rev != 7 || e.SHA256 != strings.Repeat("c", 64) {
		t.Errorf("%+v", e)
	}
	if e, _, _ := c.Get("users/alice/notes/damaged.json"); e.Rev != 0 {
		t.Errorf("%+v", e)
	}
	if e, _, _ := c.Get("users/alice/corpora/c1/clip.wav"); !e.Deleted {
		t.Errorf("a recording removed by hand is still live: %+v", e)
	}
	// Every difference is a change in the feed, so a consumer sees them.
	es, _, _, _ := c.Changes("users/alice/", "", mark, 100)
	if len(es) != 4 {
		t.Errorf("%d changes in the feed: %v", len(es), keys(es))
	}
	// And it is done: another pass finds nothing.
	rep, _ = c.Reconcile(ctx, hand, ReconcileOptions{})
	if rep.Added+rep.Updated+rep.Removed+rep.Tombstones != 0 {
		t.Errorf("a second pass found more: %+v", rep)
	}
}

func TestAnEditedDocumentIsUpdated(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, c)
	w.write(t, "users/alice/a.json", "one", 0)
	e1, _, _ := c.Get("users/alice/a.json")
	// An edit by hand that changes the content and leaves a provenance block.
	b, _ := readHeadBytes(w.st, "users/alice/a.json")
	b = bytes.Replace(b, []byte(`"one"`), []byte(`"ONE, edited"`), 1)
	if _, err := w.st.Put(ctx, "users/alice/a.json", bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	rep, _ := c.Reconcile(ctx, w.st, ReconcileOptions{})
	e2, _, _ := c.Get("users/alice/a.json")
	if rep.Updated != 1 || e2.Size == e1.Size || e2.Seq <= e1.Seq {
		t.Errorf("%+v %+v %+v", rep, e1, e2)
	}
}

func readHeadBytes(st store.Store, key string) ([]byte, error) {
	rc, _, err := st.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func TestTombstonesAreFoundThroughHistoryAlone(t *testing.T) {
	// Deleted before there was a catalog: only the history says so.
	w := newWorld(t, nil, nil)
	w.write(t, "users/alice/a.json", "one", 0)
	w.write(t, "users/alice/gone.json", "x", 0)
	if _, err := w.obj.Delete(ctx, "users/alice/gone.json", 1, alice, object.Client{}); err != nil {
		t.Fatal(err)
	}
	c := open(t)
	rep, err := c.Reconcile(ctx, w.st, ReconcileOptions{})
	if err != nil || rep.Tombstones != 1 {
		t.Fatalf("%+v %v", rep, err)
	}
	e, ok, _ := c.Get("users/alice/gone.json")
	if !ok || !e.Deleted || e.Rev != 2 {
		t.Errorf("%+v", e)
	}
	live, _, _ := c.List("users/alice", "", 100)
	if keys(live) != "users/alice/a.json" {
		t.Errorf("%q", keys(live))
	}
	// An object whose history is ahead of its head (a crash) is not called deleted.
	w.write(t, "users/alice/a.json", "two", 1)
	if err := w.st.Delete(ctx, "users/alice/a.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if e, _, _ := c.Get("users/alice/a.json"); e.Deleted {
		t.Error("a head missing after a crash was taken for a deletion")
	}
}

// listHook runs fn after the store has answered a listing, as a service writing
// while a scan is in progress would.
type listHook struct {
	store.Store
	fn func()
}

func (l *listHook) List(c context.Context, p string) ([]store.Info, error) {
	out, err := l.Store.List(c, p)
	if l.fn != nil {
		fn := l.fn
		l.fn = nil
		fn()
	}
	return out, err
}

func TestAWriteDuringAScanWinsOverTheScan(t *testing.T) {
	c := open(t)
	local, _ := store.OpenLocal(t.TempDir())
	// Revision 1 was written while the catalog was not listening, so the scan
	// will find a document the catalog has never heard of...
	newWorld(t, local, nil).write(t, "users/alice/a.json", "one", 0)
	live := newWorld(t, local, c)
	// ...and after the scan has listed the store, a service records revision 2.
	hook := &listHook{Store: local, fn: func() { live.write(t, "users/alice/a.json", "two", 1) }}
	rep, err := c.Reconcile(ctx, hook, ReconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	e, _, _ := c.Get("users/alice/a.json")
	if e.Rev != 2 || rep.Skipped != 1 {
		t.Errorf("the scan overwrote a newer change: rev %d, %+v", e.Rev, rep)
	}
	// The next scan sees the truth and has nothing to fix.
	if rep, _ := c.Reconcile(ctx, local, ReconcileOptions{}); rep.Added+rep.Updated != 0 {
		t.Errorf("%+v", rep)
	}
}

func TestAnEndedContextStopsAScanAndLeavesACoherentCatalog(t *testing.T) {
	w := newWorld(t, nil, nil)
	for i := 0; i < 30; i++ {
		w.write(t, fmt.Sprintf("users/alice/k%02d.json", i), "x", 0)
	}
	c := open(t)
	cx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Reconcile(cx, w.st, ReconcileOptions{}); err == nil {
		t.Error("an ended context did not stop the scan")
	}
	// A later complete scan is unaffected.
	if rep, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil || rep.Added != 30 {
		t.Errorf("%+v %v", rep, err)
	}
	if n, _ := c.Usage("users/alice/"); n == 0 {
		t.Error("no usage")
	}
}

func TestRecordingsAreHashedWhenFoundUnlessToldNot(t *testing.T) {
	w := newWorld(t, nil, nil)
	w.put(t, "users/alice/r.wav", 4000)
	infos, _ := w.st.List(ctx, "")
	_ = infos
	c := open(t)
	if _, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	rc, _, _ := w.st.Get(ctx, "users/alice/r.wav")
	h := sha256.New()
	io.Copy(h, rc)
	rc.Close()
	e, _, _ := c.Get("users/alice/r.wav")
	if e.SHA256 != hex.EncodeToString(h.Sum(nil)) {
		t.Errorf("%q", e.SHA256)
	}
	c2 := open(t)
	if _, err := c2.Reconcile(ctx, w.st, ReconcileOptions{SkipBlobHashes: true}); err != nil {
		t.Fatal(err)
	}
	if e, _, _ := c2.Get("users/alice/r.wav"); e.SHA256 != "" {
		t.Errorf("hashed though told not to: %q", e.SHA256)
	}
}

func TestReconcileClearsTheStaleMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.db")
	c, _ := Open(path, Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	defer c.Close()
	c.missed.Add(1)
	w := newWorld(t, nil, c)
	if _, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if c.Stale() {
		t.Error("a complete scan did not clear the mark")
	}
}

func TestUsageIsReplacedByTheScan(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, c)
	w.write(t, "users/alice/a.json", "one", 0)
	// The catalog drifts: a change it was told of twice, and an owner that no longer exists.
	c.Record(ctx, change.Event{Key: "users/ghost/x.json", Kind: change.Object, Rev: 1, Size: 999, HistoryBytes: 999, Modified: t0})
	c.Record(ctx, change.Event{Key: "users/alice/zz.json", Kind: change.Object, Rev: 1, Size: 5000, Modified: t0})
	if _, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if n, _ := c.Usage("users/ghost/"); n != 0 {
		t.Errorf("an owner with nothing in the store still holds %d", n)
	}
	var sum int64
	infos, _ := w.st.List(ctx, "")
	for _, in := range infos {
		sum += in.Size
	}
	if n, _ := c.Usage("users/alice/"); n != sum {
		t.Errorf("usage %d, the store holds %d", n, sum)
	}
	// The phantom entries the catalog held are removed.
	if e, _, _ := c.Get("users/ghost/x.json"); !e.Deleted {
		t.Errorf("%+v", e)
	}
}

// Found by the independent review of PR #12.

// headFails fails the Put of one key once, as a store error between the history
// write and the head write would.
type headFails struct {
	store.Store
	key   string
	fail  atomic.Bool
	dead  atomic.Bool
	crash bool
}

func (h *headFails) Put(c context.Context, k string, r io.Reader) (store.Info, error) {
	if k == h.key && h.fail.CompareAndSwap(true, false) {
		h.dead.Store(true)
		return store.Info{}, fmt.Errorf("simulated store error")
	}
	return h.Store.Put(c, k, r)
}

// Delete fails once after the head failure when crash is set: a store that has
// gone away cannot take a history entry back either, which is what leaves
// history ahead of the head as a real crash does.
func (h *headFails) Delete(c context.Context, k string) error {
	if h.crash && h.dead.CompareAndSwap(true, false) {
		return fmt.Errorf("simulated store error")
	}
	return h.Store.Delete(c, k)
}

func TestHealingAfterARestartDoesNotCountTheHistoryTwice(t *testing.T) {
	local, _ := store.OpenLocal(t.TempDir())
	hf := &headFails{Store: local, key: "users/alice/a.json", crash: true}
	c1 := open(t)
	w := newWorld(t, local, c1)
	w.write(t, "users/alice/a.json", "one", 0)
	hf.fail.Store(true)
	flaky := object.New(hf, object.Options{Recorder: c1})
	if _, err := flaky.Write(ctx, object.WriteRequest{Key: "users/alice/a.json", Doc: annotation("two"), BaseRev: 1, By: alice}); err == nil {
		t.Fatal("no failure")
	}
	// The process restarts: a new catalog scans a store whose history is ahead of its head.
	c2 := open(t)
	if _, err := c2.Reconcile(ctx, local, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	// The next access heals the head, and tells the catalog.
	if _, err := newWorld(t, local, c2).obj.Get(ctx, "users/alice/a.json"); err != nil {
		t.Fatal(err)
	}
	fresh := open(t)
	if _, err := fresh.Reconcile(ctx, local, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	got, _ := c2.Usage("users/alice/")
	want, _ := fresh.Usage("users/alice/")
	if got != want {
		t.Errorf("usage after healing is %d; a fresh scan of the same store says %d", got, want)
	}
}

func TestHealingAfterARestartWithTheSameCatalogFileDoesNotCountTwiceEither(t *testing.T) {
	// The catalog file survives the restart, so the head is unchanged to the scan
	// (same size and time) and only its history has moved on.
	local, _ := store.OpenLocal(t.TempDir())
	hf := &headFails{Store: local, key: "users/alice/a.json", crash: true}
	c := open(t)
	w := newWorld(t, local, c)
	w.write(t, "users/alice/a.json", "one", 0)
	hf.fail.Store(true)
	crashing := object.New(hf, object.Options{Recorder: c})
	if _, err := crashing.Write(ctx, object.WriteRequest{Key: "users/alice/a.json", Doc: annotation("two"), BaseRev: 1, By: alice}); err == nil {
		t.Fatal("no failure")
	}
	if _, err := c.Reconcile(ctx, local, ReconcileOptions{}); err != nil { // the restart's scan
		t.Fatal(err)
	}
	if _, err := newWorld(t, local, c).obj.Get(ctx, "users/alice/a.json"); err != nil { // heals, and reports
		t.Fatal(err)
	}
	fresh := open(t)
	fresh.Reconcile(ctx, local, ReconcileOptions{})
	got, _ := c.Usage("users/alice/")
	want, _ := fresh.Usage("users/alice/")
	if got != want {
		t.Errorf("usage %d, a fresh scan says %d", got, want)
	}
}

func TestTheFeedIsEmptyPastTheLastSequenceNumber(t *testing.T) {
	c := open(t)
	c.Record(ctx, obj("a.json", 1, 1))
	es, cur, more, err := c.Changes("", "", math.MaxUint64, 10)
	if err != nil || len(es) != 0 || more || cur != math.MaxUint64 {
		t.Errorf("%v %d %v %v", keys(es), cur, more, err)
	}
}

func TestADamagedEntryDoesNotStopAReconcile(t *testing.T) {
	w := newWorld(t, nil, nil)
	w.write(t, "users/alice/a.json", "one", 0)
	w.write(t, "users/alice/b.json", "two", 0)
	c := open(t)
	if _, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	// One entry for a name still in the store, one for a name that is not.
	if err := c.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bEntries).Put([]byte("users/alice/a.json"), []byte("{garbage")); err != nil {
			return err
		}
		return tx.Bucket(bEntries).Put([]byte("users/alice/ghost.json"), []byte("not json at all"))
	}); err != nil {
		t.Fatal(err)
	}
	// Reading around damage is not an error either.
	if _, _, err := c.List("", "", 100); err != nil {
		t.Errorf("List: %v", err)
	}
	if _, _, _, err := c.Changes("users/alice/", "", 0, 100); err != nil {
		t.Errorf("Changes: %v", err)
	}
	rep, err := c.Reconcile(ctx, w.st, ReconcileOptions{})
	if err != nil {
		t.Fatalf("a damaged entry stopped the scan: %v", err)
	}
	e, ok, err := c.Get("users/alice/a.json")
	if err != nil || !ok || e.Rev != 1 {
		t.Errorf("the entry for a name in the store was not repaired: %+v %v %v", e, ok, err)
	}
	if _, ok, err := c.Get("users/alice/ghost.json"); err != nil || ok {
		t.Errorf("the entry for a name that is not in the store was kept: %v %v", ok, err)
	}
	if rep.Damaged != 0 && rep.Added == 0 {
		t.Errorf("%+v", rep)
	}
	// And the feed lists the repaired name once.
	es, _, _, _ := c.Changes("users/alice/", "", 0, 100)
	seen := map[string]int{}
	for _, e := range es {
		seen[e.Key]++
	}
	if seen["users/alice/a.json"] != 1 || seen["users/alice/b.json"] != 1 || len(seen) != 2 {
		t.Errorf("%v", seen)
	}
	if rep2, _ := c.Reconcile(ctx, w.st, ReconcileOptions{}); rep2.Added+rep2.Updated+rep2.Removed != 0 {
		t.Errorf("not settled: %+v", rep2)
	}
}

func TestAStaleCatalogRepairsItselfWithoutARestart(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, nil)
	w.write(t, "users/alice/a.json", "one", 0)
	c.missed.Add(1) // a change was missed
	repaired := make(chan struct{})
	go func() {
		defer close(repaired)
		c.Repair(ctx2(t), w.st, 10*time.Millisecond)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok, _ := c.Get("users/alice/a.json"); ok && !c.Stale() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok, _ := c.Get("users/alice/a.json"); !ok || c.Stale() {
		t.Error("a stale catalog was not repaired")
	}
	cancelRepair()
	select {
	case <-repaired:
	case <-time.After(3 * time.Second):
		t.Error("Repair did not stop when its context ended")
	}
}

var cancelRepair func()

func ctx2(t *testing.T) context.Context {
	c, cancel := context.WithCancel(context.Background())
	cancelRepair = cancel
	t.Cleanup(cancel)
	return c
}

func TestRepairLeavesAHealthyCatalogAlone(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, c)
	w.write(t, "users/alice/a.json", "one", 0)
	spy := &getSpy{Store: w.st}
	cx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); c.Repair(cx, spy, 5*time.Millisecond) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	list := spy.lists.Load()
	if list != 0 {
		t.Errorf("a healthy catalog was scanned %d times", list)
	}
}

// Found by the Copilot review of PR #12.

func TestAScanDoesNotOverwriteUsageThatChangedWhileItRan(t *testing.T) {
	c := open(t)
	local, _ := store.OpenLocal(t.TempDir())
	w := newWorld(t, local, c)
	w.write(t, "users/alice/a.json", "one", 0)
	// A service writes and records after the scan has listed the store.
	hook := &listHook{Store: local, fn: func() { w.write(t, "users/alice/b.json", "two", 0) }}
	if _, err := c.Reconcile(ctx, hook, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	got, _ := c.Usage("users/alice/")
	fresh := open(t)
	fresh.Reconcile(ctx, local, ReconcileOptions{})
	want, _ := fresh.Usage("users/alice/")
	if got != want {
		t.Errorf("usage %d after a scan that a write overlapped; the store holds %d", got, want)
	}
	// The scan knows it was overlapped, so it will look again; once quiet it settles.
	if !c.Stale() {
		t.Error("an overlapped scan did not ask for another")
	}
	if _, err := c.Reconcile(ctx, local, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if c.Stale() {
		t.Error("a quiet scan did not settle")
	}
	if again, _ := c.Usage("users/alice/"); again != want {
		t.Errorf("%d, want %d", again, want)
	}
}

func TestAScanDoesNotEraseAMissedChangeThatArrivedWhileItRan(t *testing.T) {
	c := open(t)
	local, _ := store.OpenLocal(t.TempDir())
	w := newWorld(t, local, nil)
	w.write(t, "users/alice/a.json", "one", 0)
	// A Record fails (counted as missed) after the scan has listed the store.
	hook := &listHook{Store: local, fn: func() { c.missed.Add(1) }}
	if _, err := c.Reconcile(ctx, hook, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if !c.Stale() {
		t.Error("the scan cleared a missed change it had not seen")
	}
	if _, err := c.Reconcile(ctx, local, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if c.Stale() {
		t.Error("a later scan did not clear it")
	}
}

// failsDelete fails the Delete of one key once, and then the Delete that would
// take back the history entry too (a store that has gone away).
type failsDelete struct {
	store.Store
	key  string
	fail atomic.Bool
	dead atomic.Bool
}

func (f *failsDelete) Delete(c context.Context, k string) error {
	if k == f.key && f.fail.CompareAndSwap(true, false) {
		f.dead.Store(true)
		return fmt.Errorf("simulated store error")
	}
	if f.dead.CompareAndSwap(true, false) {
		return fmt.Errorf("simulated store error")
	}
	return f.Store.Delete(c, k)
}

func TestHealingADeletionKeepsUsageExactInTheSameProcess(t *testing.T) {
	local, _ := store.OpenLocal(t.TempDir())
	fd := &failsDelete{Store: local, key: "users/alice/a.json"}
	c := open(t)
	svc := object.New(fd, object.Options{Recorder: c})
	if _, err := svc.Write(ctx, object.WriteRequest{Key: "users/alice/a.json", Doc: annotation("one"), By: alice}); err != nil {
		t.Fatal(err)
	}
	fd.fail.Store(true)
	if _, err := svc.Delete(ctx, "users/alice/a.json", 1, alice, object.Client{}); err == nil {
		t.Fatal("no failure")
	}
	// The marker is in history, the head is still there, the catalog heard nothing.
	if _, err := svc.Get(ctx, "users/alice/a.json"); err == nil {
		t.Fatal("not healed")
	}
	got, _ := c.Usage("users/alice/")
	fresh := open(t)
	fresh.Reconcile(ctx, local, ReconcileOptions{})
	want, _ := fresh.Usage("users/alice/")
	if got != want {
		t.Errorf("usage %d after healing a deletion; the store holds %d", got, want)
	}
}

func TestATombstoneKeepsItsOwnTimeWhenTheCatalogIsRebuilt(t *testing.T) {
	live := open(t)
	w := newWorld(t, nil, live)
	w.write(t, "users/alice/a.json", "one", 0)
	res, err := w.obj.Delete(ctx, "users/alice/a.json", 1, alice, object.Client{})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := time.Parse(time.RFC3339, res.SavedAt)
	if err != nil {
		t.Fatal(err)
	}
	rebuilt := open(t)
	if _, err := rebuilt.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]*Catalog{"live": live, "rebuilt": rebuilt} {
		e, ok, _ := c.Get("users/alice/a.json")
		if !ok || !e.Deleted || !e.Modified.Equal(saved) {
			t.Errorf("%s: a deletion saved at %s is dated %s", name, saved, e.Modified)
		}
	}
}

func TestAFailedSaveLeavesTheTotalExact(t *testing.T) {
	// Copilot's scenario: the history entry is written, the head is not.
	local, _ := store.OpenLocal(t.TempDir())
	hf := &headFails{Store: local, key: "users/alice/a.json"}
	c := open(t)
	svc := object.New(hf, object.Options{Recorder: c})
	if _, err := svc.Write(ctx, object.WriteRequest{Key: "users/alice/a.json", Doc: annotation("one"), By: alice}); err != nil {
		t.Fatal(err)
	}
	hf.fail.Store(true)
	if _, err := svc.Write(ctx, object.WriteRequest{Key: "users/alice/a.json", Doc: annotation("two"), BaseRev: 1, By: alice}); err == nil {
		t.Fatal("no failure")
	}
	fresh := open(t)
	fresh.Reconcile(ctx, local, ReconcileOptions{})
	got, _ := c.Usage("users/alice/")
	want, _ := fresh.Usage("users/alice/")
	if got != want {
		t.Errorf("usage %d after a failed save; the store holds %d", got, want)
	}
}

func TestMissedMakesTheCatalogStaleUntilItIsRepaired(t *testing.T) {
	c := open(t)
	w := newWorld(t, nil, nil)
	w.write(t, "users/alice/a.json", "one", 0)
	c.Missed()
	if !c.Stale() {
		t.Fatal("not stale")
	}
	if _, err := c.Reconcile(ctx, w.st, ReconcileOptions{}); err != nil {
		t.Fatal(err)
	}
	if c.Stale() {
		t.Error("a scan did not settle it")
	}
}
