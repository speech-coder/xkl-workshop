package store

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/internal/s3fake"
)

// spy records every call that reaches the store behind a fence.
type spy struct {
	Store
	mu    sync.Mutex
	calls []string
}

func (s *spy) note(c string) { s.mu.Lock(); s.calls = append(s.calls, c); s.mu.Unlock() }
func (s *spy) Get(ctx context.Context, k string) (io.ReadCloser, Info, error) {
	s.note("Get " + k)
	return s.Store.Get(ctx, k)
}
func (s *spy) GetRange(ctx context.Context, k string, o, n int64) (io.ReadCloser, Info, error) {
	s.note("GetRange " + k)
	return s.Store.GetRange(ctx, k, o, n)
}
func (s *spy) Stat(ctx context.Context, k string) (Info, error) {
	s.note("Stat " + k)
	return s.Store.Stat(ctx, k)
}
func (s *spy) Put(ctx context.Context, k string, r io.Reader) (Info, error) {
	s.note("Put " + k)
	return s.Store.Put(ctx, k, r)
}
func (s *spy) Delete(ctx context.Context, k string) error {
	s.note("Delete " + k)
	return s.Store.Delete(ctx, k)
}
func (s *spy) List(ctx context.Context, p string) ([]Info, error) {
	s.note("List " + p)
	return s.Store.List(ctx, p)
}

func fencedWithOperatorObjects(t *testing.T, prefix string) (Store, *spy, Store) {
	t.Helper()
	local := newLocal(t)
	for _, k := range []string{"lamit/SPEAKER_1/a.wav", "lamit/SPEAKER_1/b.wav", "other/x.json", "usersish/x.json", "top.json"} {
		mustPut(t, local, k, "operator's")
	}
	sp := &spy{Store: local}
	f, err := Fence(sp, prefix)
	if err != nil {
		t.Fatal(err)
	}
	return f, sp, local
}

func TestAFenceHidesWhatIsOutsideItAndNeverTouchesIt(t *testing.T) {
	f, sp, local := fencedWithOperatorObjects(t, "users")
	ctx := context.Background()
	mustPut(t, f, "users/u1/a.json", "inside")
	sp.calls = nil

	for _, k := range []string{"lamit/SPEAKER_1/a.wav", "other/x.json", "usersish/x.json", "top.json", "users", "users/", "usersx"} {
		if _, _, err := f.Get(ctx, k); !isErr(err, ErrInvalidKey) {
			t.Errorf("Get(%q): %v", k, err)
		}
		if _, _, err := f.GetRange(ctx, k, 0, 1); !isErr(err, ErrInvalidKey) {
			t.Errorf("GetRange(%q): %v", k, err)
		}
		if _, err := f.Stat(ctx, k); !isErr(err, ErrInvalidKey) {
			t.Errorf("Stat(%q): %v", k, err)
		}
		if _, err := f.Put(ctx, k, strings.NewReader("x")); !isErr(err, ErrInvalidKey) {
			t.Errorf("Put(%q): %v", k, err)
		}
		if err := f.Delete(ctx, k); !isErr(err, ErrInvalidKey) {
			t.Errorf("Delete(%q): %v", k, err)
		}
	}
	for _, p := range []string{"lamit", "lamit/SPEAKER_1", "other", "usersish", "usersx"} {
		if _, err := f.List(ctx, p); !isErr(err, ErrInvalidKey) {
			t.Errorf("List(%q): %v", p, err)
		}
	}
	if len(sp.calls) != 0 {
		t.Errorf("the store behind the fence was reached for keys outside it: %v", sp.calls)
	}
	// And the operator's objects are as they were.
	for _, k := range []string{"lamit/SPEAKER_1/a.wav", "other/x.json", "top.json"} {
		if got := mustRead(t, local, k); got != "operator's" {
			t.Errorf("%s: %q", k, got)
		}
	}
}

func TestAFenceListsOnlyWhatIsInsideAndNeverWalksTheRest(t *testing.T) {
	f, sp, _ := fencedWithOperatorObjects(t, "users")
	ctx := context.Background()
	for _, k := range []string{"users/u1/a.json", "users/u1/b.wav", "users/u2/c.json"} {
		mustPut(t, f, k, "x")
	}
	sp.calls = nil
	keys := func(p string) string {
		l, err := f.List(ctx, p)
		if err != nil {
			t.Fatalf("List(%q): %v", p, err)
		}
		var ks []string
		for _, i := range l {
			ks = append(ks, i.Key)
		}
		return strings.Join(ks, " ")
	}
	all := "users/u1/a.json users/u1/b.wav users/u2/c.json"
	for p, want := range map[string]string{"": all, "users": all, "users/u1": "users/u1/a.json users/u1/b.wav", "users/u2/c.json": "users/u2/c.json", "users/none": ""} {
		if got := keys(p); got != want {
			t.Errorf("List(%q) = %q, want %q", p, got, want)
		}
	}
	for _, c := range sp.calls {
		if c == "List " {
			t.Error("a listing reached the whole store, operator's objects included")
		}
	}
}

func TestAFenceInAFolderBelowTheRootStillListsFromAbove(t *testing.T) {
	f, _, _ := fencedWithOperatorObjects(t, "a/b")
	mustPut(t, f, "a/b/x", "x")
	for _, p := range []string{"", "a", "a/b"} {
		l, err := f.List(context.Background(), p)
		if err != nil || len(l) != 1 || l[0].Key != "a/b/x" {
			t.Errorf("List(%q) = %v %v", p, l, err)
		}
	}
	if _, err := f.List(context.Background(), "a/c"); !isErr(err, ErrInvalidKey) {
		t.Errorf("%v", err)
	}
}

func TestFenceRefusesAPrefixThatIsNotAFolder(t *testing.T) {
	for _, p := range []string{"", "/", "a//b", "../x", "a/../b", `a\b`, "x\x00"} {
		if _, err := Fence(newLocal(t), p); err == nil {
			t.Errorf("Fence(%q) was accepted", p)
		}
	}
	if _, err := Fence(newLocal(t), "users/"); err != nil {
		t.Errorf("a trailing slash is fine: %v", err)
	}
}

// Inside the fence it is the store it fences: the shared contract holds.
func TestConformanceThroughAFence(t *testing.T) {
	runConformance(t, func(t *testing.T) Store {
		f, _, _ := fencedWithOperatorObjects(t, "users")
		return &prefixed{Store: f, prefix: "users/u1/"}
	}, 1<<20)
}

// --- Copilot review of PR #17 ---------------------------------------------------------------------------

// listStub answers every List with a fixed set, as a store would that returns a bare
// object named like the fence next to what is below it.
type listStub struct {
	Store
	rows []Info
	last string
}

func (l *listStub) List(_ context.Context, p string) ([]Info, error) { l.last = p; return l.rows, nil }

// A store that lists "at or below" a prefix returns an object named exactly "users"
// along with what is under users/. The fence's contents are what is below, and the
// bare name is not a key it can read, so it must not be listed (the catalog would
// try to read it).
func TestAFenceNeverListsAnObjectNamedLikeItself(t *testing.T) {
	stub := &listStub{rows: []Info{{Key: "users"}, {Key: "users/u1/a.json"}, {Key: "users/u2/b.json"}}}
	f, err := Fence(stub, "users")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", "users"} {
		l, err := f.List(context.Background(), p)
		if err != nil || len(l) != 2 || l[0].Key != "users/u1/a.json" || l[1].Key != "users/u2/b.json" {
			t.Errorf("List(%q) = %+v %v", p, l, err)
		}
	}
}

// On S3 a prefix is plain text: "users" also matches "usersish/private.wav", whose
// names and sizes would be fetched only to be thrown away. The fence asks the bucket
// for "users/", which matches nothing outside it.
func TestAFenceOnS3AsksTheBucketOnlyForWhatIsBelowIt(t *testing.T) {
	f := s3fake.New(t)
	f.Put("users", "an object named like the fence")
	f.Put("usersish/private.wav", "the operator's")
	f.Put("users-backup/x.json", "the operator's")
	f.Put("users/u1/a.json", "mine")
	f.Put("users/u2/b.json", "theirs")
	f.ResetLog()
	fenced, err := Fence(storeFor(t, f, 0), "users")
	if err != nil {
		t.Fatal(err)
	}
	l, err := fenced.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, i := range l {
		keys = append(keys, i.Key)
	}
	if strings.Join(keys, " ") != "users/u1/a.json users/u2/b.json" {
		t.Errorf("listed %v", keys)
	}
	var lists int
	for _, line := range f.Log() {
		if !strings.Contains(line, "list-type=2") {
			continue
		}
		lists++
		if !strings.Contains(line, "prefix=users%2F") {
			t.Errorf("the bucket was asked for more than what is below users/: %s", line)
		}
	}
	if lists == 0 {
		t.Error("no listing was made")
	}
}
