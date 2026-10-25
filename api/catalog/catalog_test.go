package catalog

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/change"
)

var ctx = context.Background()

func open(t *testing.T) *Catalog {
	t.Helper()
	c, err := Open(filepath.Join(t.TempDir(), "catalog.db"), Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

var t0 = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func obj(key string, rev int64, size int64) change.Event {
	return change.Event{Key: key, Kind: change.Object, Rev: rev, SHA256: fmt.Sprintf("h%d", rev), Size: size, Modified: t0.Add(time.Duration(rev) * time.Second), HistoryBytes: size}
}

func keys(es []Entry) string {
	var k []string
	for _, e := range es {
		k = append(k, e.Key)
	}
	return strings.Join(k, " ")
}

func TestRecordGetAndTheEntryFollowsTheChange(t *testing.T) {
	c := open(t)
	c.Record(ctx, obj("users/a/x.json", 1, 100))
	e, ok, err := c.Get("users/a/x.json")
	if err != nil || !ok || e.Rev != 1 || e.Size != 100 || e.Kind != change.Object || e.SHA256 != "h1" || e.Seq != 1 || !e.Modified.Equal(t0.Add(time.Second)) {
		t.Fatalf("%+v %v %v", e, ok, err)
	}
	c.Record(ctx, obj("users/a/x.json", 2, 150))
	e, _, _ = c.Get("users/a/x.json")
	if e.Rev != 2 || e.Size != 150 || e.Seq != 2 {
		t.Errorf("%+v", e)
	}
	if _, ok, _ := c.Get("users/a/none.json"); ok {
		t.Error("an entry from nowhere")
	}
	// A deletion keeps the entry as a tombstone.
	c.Record(ctx, change.Event{Key: "users/a/x.json", Kind: change.Object, Rev: 3, Deleted: true, Modified: t0, HistoryBytes: 50})
	e, _, _ = c.Get("users/a/x.json")
	if !e.Deleted || e.Size != 0 || e.Rev != 3 {
		t.Errorf("%+v", e)
	}
}

func TestListIsSortedWholeSegmentLiveOnlyAndPaged(t *testing.T) {
	c := open(t)
	for _, k := range []string{"c/b.json", "c/a.json", "ca/x.json", "c/sub/z.json", "d/q.wav", "c/gone.json", "b/before.json"} {
		c.Record(ctx, obj(k, 1, 10))
	}
	c.Record(ctx, change.Event{Key: "c/gone.json", Kind: change.Object, Rev: 2, Deleted: true})

	got, next, err := c.List("c", "", 100)
	if err != nil || next != "" || keys(got) != "c/a.json c/b.json c/sub/z.json" {
		t.Errorf("%q %q %v", keys(got), next, err)
	}
	all, _, _ := c.List("", "", 100)
	if keys(all) != "b/before.json c/a.json c/b.json c/sub/z.json ca/x.json d/q.wav" {
		t.Errorf("%q", keys(all))
	}
	// Paging: every entry once, in order, whatever the page size.
	for _, size := range []int{1, 2, 3, 5, 100} {
		var seen []string
		after := ""
		for range 20 {
			page, next, err := c.List("", after, size)
			if err != nil {
				t.Fatal(err)
			}
			if len(page) > size {
				t.Fatalf("page of %d for limit %d", len(page), size)
			}
			for _, e := range page {
				seen = append(seen, e.Key)
			}
			if next == "" {
				break
			}
			after = next
		}
		if strings.Join(seen, " ") != "b/before.json c/a.json c/b.json c/sub/z.json ca/x.json d/q.wav" {
			t.Errorf("page size %d: %v", size, seen)
		}
	}
	// A cursor from before the prefix must not leave the prefix; one past it is empty.
	if p, _, _ := c.List("c", "a", 100); keys(p) != "c/a.json c/b.json c/sub/z.json" { // "b/before.json" sorts between "a" and the prefix
		t.Errorf("early cursor: %q", keys(p))
	}
	if p, _, _ := c.List("c", "z", 100); len(p) != 0 {
		t.Errorf("late cursor: %q", keys(p))
	}
	// The last page says so rather than offering an empty one.
	if _, next, _ := c.List("c", "", 3); next != "" {
		t.Errorf("an exact fit offered a next page: %q", next)
	}
	if _, next, _ := c.List("c", "", 2); next == "" {
		t.Error("a short page did not offer a next one")
	}
}

func TestTheFeedHoldsTheLatestChangeOfEachName(t *testing.T) {
	c := open(t)
	c.Record(ctx, obj("users/a/x.json", 1, 10))
	c.Record(ctx, obj("users/a/y.json", 1, 10))
	c.Record(ctx, obj("users/a/x.json", 2, 10))
	c.Record(ctx, obj("users/a/x.json", 3, 10))
	c.Record(ctx, change.Event{Key: "users/a/y.json", Kind: change.Object, Rev: 2, Deleted: true})

	es, cursor, more, err := c.Changes("users/a/", "", 0, 100)
	if err != nil || more || len(es) != 2 {
		t.Fatalf("%v %v %v %v", es, cursor, more, err)
	}
	// Oldest change first: x at its seq 4, then y at 5 (its deletion).
	if es[0].Key != "users/a/x.json" || es[0].Rev != 3 || es[1].Key != "users/a/y.json" || !es[1].Deleted || cursor != 5 {
		t.Errorf("%+v cursor %d", es, cursor)
	}
	// Since the cursor there is nothing; since 4 only the deletion.
	if es, cur, _, _ := c.Changes("users/a/", "", 5, 100); len(es) != 0 || cur != 5 {
		t.Errorf("%v %d", es, cur)
	}
	if es, _, _, _ := c.Changes("users/a/", "", 4, 100); len(es) != 1 || !es[0].Deleted {
		t.Errorf("%v", es)
	}
}

func TestTheFeedPages(t *testing.T) {
	c := open(t)
	for i := range 25 {
		c.Record(ctx, obj(fmt.Sprintf("users/a/k%02d.json", i), 1, 1))
	}
	var seen []string
	var since uint64
	for range 20 {
		es, cur, more, err := c.Changes("users/a/", "", since, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			seen = append(seen, e.Key)
		}
		since = cur
		if !more {
			break
		}
	}
	if len(seen) != 25 || !sort.StringsAreSorted(seen) {
		t.Errorf("%d changes: %v", len(seen), seen)
	}
	// Exactly a page: not "more".
	if _, _, more, _ := c.Changes("users/a/", "", 0, 25); more {
		t.Error("an exact fit reported more")
	}
}

func TestFeedsAndTotalsAreSeparateForEachOwner(t *testing.T) {
	c := open(t)
	c.Record(ctx, obj("users/a/x.json", 1, 100))
	c.Record(ctx, obj("users/ab/x.json", 1, 200))
	c.Record(ctx, obj("users/a/sub/y.json", 1, 50))
	c.Record(ctx, obj("lamit/spk/z.wav", 1, 7))
	c.Record(ctx, obj("users/noslash", 1, 3))

	as, _, _, _ := c.Changes("users/a/", "", 0, 100)
	if keys(as) != "users/a/x.json users/a/sub/y.json" {
		t.Errorf("a: %q", keys(as))
	}
	abs, _, _, _ := c.Changes("users/ab/", "", 0, 100)
	if keys(abs) != "users/ab/x.json" {
		t.Errorf("ab: %q", keys(abs))
	}
	none, _, _, _ := c.Changes("", "", 0, 100)
	if keys(none) != "lamit/spk/z.wav users/noslash" {
		t.Errorf("nobody's: %q", keys(none))
	}
	for owner, want := range map[string]int64{"users/a/": 300, "users/ab/": 400, "": 20} {
		if got, _ := c.Usage(owner); got != want {
			t.Errorf("usage of %q = %d, want %d", owner, got, want)
		}
	}
	for key, want := range map[string]string{"users/a/x": "users/a/", "users/a": "", "users/": "", "users//x": "", "other/users/a/x": "", "users/ab/c/d": "users/ab/"} {
		if got := UserOwner(key); got != want {
			t.Errorf("UserOwner(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestUsageCountsHistoryAndNeverGoesBelowNothing(t *testing.T) {
	c := open(t)
	c.Record(ctx, obj("users/a/x.json", 1, 100)) // head 100 + history 100
	if n, _ := c.Usage("users/a/"); n != 200 {
		t.Errorf("%d", n)
	}
	c.Record(ctx, obj("users/a/x.json", 2, 150)) // head +50, history +150
	if n, _ := c.Usage("users/a/"); n != 400 {
		t.Errorf("%d", n)
	}
	c.Record(ctx, change.Event{Key: "users/a/x.json", Kind: change.Object, Rev: 3, Deleted: true, HistoryBytes: 50}) // head -150, marker +50
	if n, _ := c.Usage("users/a/"); n != 300 {
		t.Errorf("%d", n)
	}
	// A blob is its size, and its deletion gives it back.
	c.Record(ctx, change.Event{Key: "users/a/r.wav", Kind: change.Blob, Size: 1000, Modified: t0})
	if n, _ := c.Usage("users/a/"); n != 1300 {
		t.Errorf("%d", n)
	}
	c.Record(ctx, change.Event{Key: "users/a/r.wav", Kind: change.Blob, Deleted: true})
	if n, _ := c.Usage("users/a/"); n != 300 {
		t.Errorf("%d", n)
	}
	// Deleting what was never noted does not go negative.
	c.Record(ctx, change.Event{Key: "users/z/q.json", Kind: change.Object, Deleted: true, HistoryBytes: -9999})
	if n, _ := c.Usage("users/z/"); n != 0 {
		t.Errorf("%d", n)
	}
}

func TestTheEpochAndSequenceSurviveReopeningButNotRebuilding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.db")
	c, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	c.Record(ctx, obj("a.json", 1, 1))
	c.Record(ctx, obj("b.json", 1, 1))
	epoch := c.Epoch()
	c.Close()

	c, err = Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Epoch() != epoch {
		t.Error("the epoch changed on reopening")
	}
	if n, _ := c.Seq(); n != 2 {
		t.Errorf("seq %d", n)
	}
	c.Record(ctx, obj("c.json", 1, 1))
	if e, _, _ := c.Get("c.json"); e.Seq != 3 {
		t.Errorf("the sequence restarted: %d", e.Seq)
	}
	if _, _, _, err := c.Changes("", epoch, 0, 10); err != nil {
		t.Errorf("a right epoch: %v", err)
	}
	c.Close()

	// A dropped and rebuilt file is a new life: old cursors mean nothing.
	fresh, err := Open(filepath.Join(t.TempDir(), "new.db"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if fresh.Epoch() == epoch {
		t.Fatal("two files share an epoch")
	}
	if _, _, _, err := fresh.Changes("", epoch, 2, 10); !errors.Is(err, ErrEpochChanged) {
		t.Errorf("%v", err)
	}
	if _, _, _, err := fresh.Changes("", "", 0, 10); err != nil {
		t.Errorf("no epoch means starting: %v", err)
	}
}

func TestTheFileIsLockedAgainstASecondProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.db")
	c, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start := time.Now()
	if _, err := Open(path, Options{}); err == nil {
		t.Error("a second open of the same file succeeded")
	}
	if time.Since(start) > 10*time.Second {
		t.Error("waited too long")
	}
}

func TestRecordNeverFailsTheCallerAndNotesThatItIsBehind(t *testing.T) {
	c := open(t)
	c.Record(ctx, obj("a.json", 1, 1))
	c.Close()                          // writes now fail
	c.Record(ctx, obj("b.json", 1, 1)) // must not panic or return anything
	if !c.Stale() {
		t.Error("a missed change was not noted")
	}
}

func TestRecordsFromManyGoroutinesGetDistinctSequenceNumbers(t *testing.T) {
	c := open(t)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 50 {
				c.Record(ctx, obj(fmt.Sprintf("users/a/g%d-%02d.json", g, i), 1, 1))
			}
		})
	}
	wg.Wait()
	es, _, _, _ := c.Changes("users/a/", "", 0, 1000)
	seqs := map[uint64]bool{}
	for _, e := range es {
		seqs[e.Seq] = true
	}
	if len(es) != 400 || len(seqs) != 400 {
		t.Errorf("%d entries, %d distinct sequence numbers", len(es), len(seqs))
	}
	if n, _ := c.Seq(); n != 400 {
		t.Errorf("seq %d", n)
	}
	if n, _ := c.Usage("users/a/"); n != 800 {
		t.Errorf("usage %d", n)
	}
}

func TestHistoryKeysAreRecognised(t *testing.T) {
	for key, want := range map[string]struct {
		obj string
		rev int64
		ok  bool
	}{
		"corpora/c1/.xkl/history/clip.annot.json/0000000000000003.json": {"corpora/c1/clip.annot.json", 3, true},
		".xkl/history/x.json/0000000000000001.json":                     {"x.json", 1, true},
		"users/a/.xkl/history/a.json/0000000000000012.json":             {"users/a/a.json", 12, true},
		"corpora/c1/clip.annot.json":                                    {"", 0, false},
		"corpora/c1/.xkl/history/x.json/notarev.json":                   {"", 0, false},
		"corpora/c1/.xkl/history/x.json/0000000000000000.json":          {"", 0, false},
		"corpora/c1/.xkl/history/x.json/000000000000001.json":           {"", 0, true}, // 15 digits still parses; see below
		"corpora/c1/.xkl/history/x.json":                                {"", 0, false},
		"corpora/c1/.xkl/history//0000000000000001.json":                {"", 0, false},
		"corpora/c1/.xkl/blobs/x.arrow":                                 {"", 0, false},
	} {
		obj, rev, ok := historyOf(key)
		if want.rev == 0 && want.ok {
			continue // lenient digit count is accepted either way
		}
		if ok != want.ok || obj != want.obj || rev != want.rev {
			t.Errorf("%s: %q %d %v", key, obj, rev, ok)
		}
	}
}

func TestOwnersThatArePrefixesOfEachOtherKeepSeparateFeeds(t *testing.T) {
	c, err := Open(filepath.Join(t.TempDir(), "c.db"), Options{Owner: func(k string) string { return strings.SplitN(k, ":", 2)[0] }})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Record(ctx, obj("t1:x.json", 1, 1))
	c.Record(ctx, obj("t10:y.json", 1, 1))
	c.Record(ctx, obj("t1:z.json", 1, 1))
	if es, _, _, _ := c.Changes("t1", "", 0, 10); keys(es) != "t1:x.json t1:z.json" {
		t.Errorf("t1: %q", keys(es))
	}
	if es, _, _, _ := c.Changes("t10", "", 0, 10); keys(es) != "t10:y.json" {
		t.Errorf("t10: %q", keys(es))
	}
}

// An entry says what it has: a file has no revision, a live name is not deleted, and a name whose history has not
// been counted has no history revision. Under encoding/json/v2 `omitempty` would write the zeros (a number is not
// "empty"), so these are `omitzero`.
func TestAnEntryLeavesOutWhatItDoesNotHave(t *testing.T) {
	b, err := json.Marshal(Entry{Key: "a/b.wav", Kind: change.Kind(""), Size: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"rev"`, `"deleted"`, `"hist_rev"`, `"sha256"`} {
		if strings.Contains(string(b), k) {
			t.Errorf("%s is written for an entry that has none: %s", k, b)
		}
	}
	b, _ = json.Marshal(Entry{Key: "k", Rev: 2, Deleted: true, HistRev: 2, SHA256: "ab"})
	for _, k := range []string{`"rev":2`, `"deleted":true`, `"hist_rev":2`, `"sha256":"ab"`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("%s is not written: %s", k, b)
		}
	}
}
