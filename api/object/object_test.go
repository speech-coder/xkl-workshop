package object

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/internal/keylock"
	"github.com/speech-coder/xkl-workshop/api/schemas"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// bs builds backslashes, so no tool can turn an escape sequence in a test
// document into the character it stands for (it has silently done so before).
const bs = "\\"

var (
	ctx   = context.Background()
	alice = Identity{UserID: "user-alice", DeviceID: "laptop"}
	ui    = Client{Name: "mxklab-ui", Version: "0.0.1"}
)

// annotation returns a valid annotation whose notes say notes.
func annotation(notes string) []byte {
	return []byte(fmt.Sprintf(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",
"recording":{"name":"clip","sample_rate":16000,"total_samples":0},"notes":%q,"tiers":[]}`, notes))
}

const key = "corpora/c1/clip.annot.json"

type clock struct{ t atomic.Int64 }

func (c *clock) now() time.Time {
	return time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC).Add(time.Duration(c.t.Add(1)) * time.Minute)
}

func newService(t *testing.T, o Options) (*Service, *store.Local) {
	t.Helper()
	st, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if o.Now == nil {
		o.Now = (&clock{}).now
	}
	return New(st, o), st
}

func mustDo(err error) {
	if err != nil {
		panic(err)
	}
}

// must unwraps a (value, error) pair; a failure panics, which a test reports
// with the stack, so the call site stays one line.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func write(t *testing.T, s *Service, key string, doc []byte, base int64) Result {
	t.Helper()
	return must(mustWrite(s, key, doc, base))
}

func mustWrite(s *Service, key string, doc []byte, base int64) (Result, error) {
	return s.Write(ctx, WriteRequest{Key: key, Doc: doc, BaseRev: base, By: alice, Client: ui})
}

func raw(t *testing.T, st store.Store, key string) []byte {
	t.Helper()
	rc, _, err := st.Get(ctx, key)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer rc.Close()
	return must(io.ReadAll(rc))
}

func exists(st store.Store, key string) bool {
	_, err := st.Stat(ctx, key)
	return err == nil
}

func provenanceOf(t *testing.T, doc []byte) Provenance {
	t.Helper()
	p, _, err := readProvenance("x", doc)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// --- a write ---------------------------------------------------------------

func TestACreateIsRevisionOneWithServerProvenance(t *testing.T) {
	s, st := newService(t, Options{})
	res := write(t, s, key, annotation("first"), 0)
	if res.Rev != 1 || res.Unchanged {
		t.Fatalf("%+v", res)
	}
	stored := raw(t, st, key)
	p := provenanceOf(t, stored)
	want := Provenance{SavedBy: "user-alice", SavedAt: "2026-11-01T12:01:00Z", Rev: 1, BaseRev: 0,
		ContentSHA256: res.SHA256, DeviceID: "laptop", Client: &ui}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("provenance %+v\nwant       %+v", p, want)
	}
	// The hash is of the document WITHOUT the block, in canonical form.
	body, err := s.canonicalBody(stored)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != res.SHA256 {
		t.Error("the content hash is not the hash of the canonical document without provenance")
	}
	// History holds the same bytes as the head.
	if !bytes.Equal(raw(t, st, histKey(key, 1)), stored) {
		t.Error("history and head differ")
	}
	// What is stored satisfies its own schema, block and all.
	if _, problems := schemas.Builtin().Validate(stored); len(problems) > 0 {
		t.Errorf("stored form is invalid: %v", problems)
	}
	// And it is canonical: one more pass changes nothing.
	again := must(s.withProvenance(body, p))
	if !bytes.Equal(again, stored) {
		t.Error("the stored form is not canonical")
	}
}

// canonicalBody strips the provenance of a stored document, for the tests.
func (s *Service) canonicalBody(stored []byte) ([]byte, error) {
	p, err := s.prepare(key, stored, int(s.readLimit()))
	if err != nil {
		return nil, err
	}
	return p.body, nil
}

func TestAClientSuppliedProvenanceIsReplaced(t *testing.T) {
	s, st := newService(t, Options{})
	forged := []byte(strings.Replace(string(annotation("x")), `"tiers":[]`,
		`"tiers":[],"_provenance":{"saved_by":"someone-else","saved_at":"1999-01-01T00:00:00Z","rev":99,"base_rev":98,"content_sha256":"`+strings.Repeat("a", 64)+`"}`, 1))
	write(t, s, key, forged, 0)
	p := provenanceOf(t, raw(t, st, key))
	if p.SavedBy != "user-alice" || p.Rev != 1 || p.SavedAt != "2026-11-01T12:01:00Z" {
		t.Errorf("a forged provenance survived: %+v", p)
	}
	// Not even a forged block that is itself invalid is an error: it is dropped.
	bad := []byte(strings.Replace(string(annotation("x")), `"tiers":[]`, `"tiers":[],"_provenance":"nonsense"`, 1))
	if _, err := mustWrite(s, "corpora/c1/other.annot.json", bad, 0); err != nil {
		t.Errorf("a nonsense provenance block should be dropped, not refused: %v", err)
	}
}

func TestTheHashIgnoresLayoutOrderAndProvenance(t *testing.T) {
	s, _ := newService(t, Options{})
	r1 := write(t, s, key, annotation("same"), 0)
	reordered := []byte(`{ "tiers" : [ ], "notes":"same", "recording":{"total_samples":0,"sample_rate":16000.0,"name":"clip"},
"id":"0190a1c2-5b3e-7000-8000-000000000001","schema":"xkl.annotation/1","_provenance":{"anything":1}}`)
	r2 := write(t, s, key, reordered, 1)
	if !r2.Unchanged || r2.Rev != 1 || r2.SHA256 != r1.SHA256 {
		t.Errorf("a respelling of the same document made a revision: %+v", r2)
	}
	h, err := s.History(ctx, key, 0)
	if err != nil || len(h) != 1 {
		t.Errorf("history %v %v", h, err)
	}
}

func TestEachSaveIsANewRevisionAndHistoryKeepsThemAll(t *testing.T) {
	s, st := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	r2 := write(t, s, key, annotation("two"), 1)
	r3 := write(t, s, key, annotation("three"), 2)
	if r2.Rev != 2 || r3.Rev != 3 {
		t.Fatalf("%+v %+v", r2, r3)
	}
	o := must(s.Get(ctx, key))
	if o.Provenance.Rev != 3 || o.Provenance.BaseRev != 2 || !strings.Contains(string(o.Doc), "three") {
		t.Errorf("%+v", o.Provenance)
	}
	for rev, text := range map[int64]string{1: "one", 2: "two", 3: "three"} {
		got := must(s.Revision(ctx, key, rev))
		if !strings.Contains(string(got.Doc), `"`+text+`"`) || got.Provenance.Rev != rev || got.Provenance.BaseRev != rev-1 {
			t.Errorf("revision %d: %+v", rev, got.Provenance)
		}
	}
	h := must(s.History(ctx, key, 0))
	if len(h) != 3 || h[0].Provenance.Rev != 3 || h[2].Provenance.Rev != 1 {
		t.Errorf("history is not newest first: %+v", h)
	}
	if two := must(s.History(ctx, key, 2)); len(two) != 2 || two[0].Provenance.Rev != 3 {
		t.Errorf("limit: %+v", two)
	}
	if !exists(st, histKey(key, 3)) {
		t.Error("no history entry on disk")
	}
}

// --- what is refused -----------------------------------------------------------

func problemsOf(t *testing.T, err error) []schemas.Problem {
	t.Helper()
	var ie *InvalidError
	if !errors.Is(err, ErrInvalid) || !errors.As(err, &ie) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	return ie.Problems
}

func codes(ps []schemas.Problem) string {
	var c []string
	for _, p := range ps {
		c = append(c, p.Code+"@"+p.Pointer)
	}
	return strings.Join(c, " ")
}

func TestARefusedDocumentWritesNothingAndListsEveryProblem(t *testing.T) {
	s, st := newService(t, Options{})
	for name, c := range map[string]struct{ doc, want string }{
		"no schema":      {`{"id":"x"}`, "no_schema@"},
		"unknown schema": {`{"schema":"nope/1"}`, "unknown_schema@/schema"},
		"not json":       {`{"schema":`, "not_json@"},
		"not an object":  {`[1]`, "not_object@"},
		"empty":          {``, "not_json@"},
		"two problems": {`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",
"recording":{"name":"c","sample_rate":16000,"total_samples":0},"tiers":[],"extra":1,"extra2":2}`,
			"additionalProperties@/extra additionalProperties@/extra2"},
		"duplicate key": {`{"schema":"xkl.annotation/1","schema":"xkl.annotation/1"}`, "duplicate_schema"},
	} {
		_, err := mustWrite(s, key, []byte(c.doc), 0)
		got := codes(problemsOf(t, err))
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: %q does not contain %q", name, got, c.want)
		}
	}
	if infos, _ := st.List(ctx, ""); len(infos) != 0 {
		t.Errorf("a refused write left %d objects", len(infos))
	}
}

func TestACanonicalisationFailureIsLocatedLikeAValidationOne(t *testing.T) {
	s, _ := newService(t, Options{})
	dup := strings.Replace(string(annotation("x")), `"tiers":[]`, `"tiers":[],"recording":{}`, 1)
	ps := problemsOf(t, func() error { _, err := mustWrite(s, key, []byte(dup), 0); return err }())
	if !strings.Contains(codes(ps), "duplicate_key@/recording") {
		t.Errorf("%s", codes(ps))
	}
}

// The gap this slice closes: the validator accepts a lone surrogate escape (it
// is well-formed JSON), the canonical form refuses it. Canonicalising first
// means the service never stores what it could not canonicalise.
func TestCanonicaliseBeforeValidate(t *testing.T) {
	s, st := newService(t, Options{})
	doc := strings.Replace(string(annotation("x")), `"x"`, `"a`+bs+`ud800b"`, 1)
	if !strings.Contains(doc, bs+"ud800") {
		t.Fatal("the test document does not hold the escape")
	}
	if _, problems := schemas.Builtin().Validate([]byte(doc)); len(problems) != 0 {
		t.Fatalf("premise changed: Validate now refuses it (%v); the ordering argument needs rewriting", problems)
	}
	_, err := mustWrite(s, key, []byte(doc), 0)
	if ps := problemsOf(t, err); len(ps) != 1 || ps[0].Code != schemas.CodeInvalidString {
		t.Errorf("%s", codes(ps))
	}
	if exists(st, key) {
		t.Error("written")
	}
	// And the same bytes, as invalid UTF-8.
	_, err = mustWrite(s, key, bytes.Replace(annotation("x"), []byte(`"x"`), []byte("\"\xff\""), 1), 0)
	if ps := problemsOf(t, err); ps[0].Code != schemas.CodeInvalidString {
		t.Errorf("%s", codes(ps))
	}
}

func TestSizeLimitComesFirst(t *testing.T) {
	s, _ := newService(t, Options{MaxDocumentBytes: 1000})
	big := bytes.Repeat([]byte("x"), 1001) // not even JSON: size is decided before anything is read
	if _, err := mustWrite(s, key, big, 0); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v", err)
	}
	if err := s.Check(key, big); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v", err)
	}
	ok := annotation(strings.Repeat("n", 600))
	if len(ok) > 1000 {
		t.Fatal("test document too big")
	}
	write(t, s, key, ok, 0)
}

func TestCheckIsADryRun(t *testing.T) {
	s, st := newService(t, Options{})
	if err := s.Check(key, annotation("fine")); err != nil {
		t.Error(err)
	}
	err := s.Check(key, []byte(`{"schema":"xkl.annotation/1"}`))
	_, err2 := mustWrite(s, key, []byte(`{"schema":"xkl.annotation/1"}`), 0)
	if codes(problemsOf(t, err)) != codes(problemsOf(t, err2)) {
		t.Error("Check and Write disagree")
	}
	if infos, _ := st.List(ctx, ""); len(infos) != 0 {
		t.Error("a dry run wrote")
	}
}

func TestSchemaAllowedPerKey(t *testing.T) {
	s, st := newService(t, Options{Allow: func(k, id string) bool { return !strings.HasPrefix(k, "workspaces/") || id == "xkl.workspace/1" }})
	_, err := mustWrite(s, "workspaces/w1.json", annotation("x"), 0)
	if !errors.Is(err, ErrSchemaNotAllowed) {
		t.Errorf("%v", err)
	}
	if exists(st, "workspaces/w1.json") {
		t.Error("written")
	}
	write(t, s, key, annotation("x"), 0)
}

func TestTheCallersArgumentsAreChecked(t *testing.T) {
	s, _ := newService(t, Options{})
	for name, req := range map[string]WriteRequest{
		"no user":            {Key: key, Doc: annotation("x"), By: Identity{}},
		"control in user":    {Key: key, Doc: annotation("x"), By: Identity{UserID: "a\nb"}},
		"long user":          {Key: key, Doc: annotation("x"), By: Identity{UserID: strings.Repeat("u", 300)}},
		"bad utf8 device":    {Key: key, Doc: annotation("x"), By: Identity{UserID: "u", DeviceID: "\xff"}},
		"client without ver": {Key: key, Doc: annotation("x"), By: alice, Client: Client{Name: "n"}},
		"negative base":      {Key: key, Doc: annotation("x"), By: alice, BaseRev: -1},
		"huge base":          {Key: key, Doc: annotation("x"), By: alice, BaseRev: 1 << 60},
		"long source":        {Key: key, Doc: annotation("x"), By: alice, Source: strings.Repeat("s", 2000)},
	} {
		if _, err := s.Write(ctx, req); !errors.Is(err, ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// No client at all is fine, and so is a source.
	if _, err := s.Write(ctx, WriteRequest{Key: key, Doc: annotation("x"), By: Identity{UserID: "u"}, Source: "import.TextGrid"}); err != nil {
		t.Error(err)
	}
}

// --- revisions and concurrency ----------------------------------------------------------------

func TestABaseRevisionThatIsNotCurrentIsAConflict(t *testing.T) {
	s, _ := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	write(t, s, key, annotation("two"), 1)
	for _, base := range []int64{0, 1, 3, 9} {
		_, err := mustWrite(s, key, annotation("three"), base)
		var ce *ConflictError
		if !errors.Is(err, ErrConflict) || !errors.As(err, &ce) || ce.Current != 2 {
			t.Errorf("base %d: %v", base, err)
		}
	}
	// A key that was never written has revision 0, so base 1 is wrong too.
	if _, err := mustWrite(s, "corpora/c1/new.annot.json", annotation("x"), 1); !errors.Is(err, ErrConflict) {
		t.Errorf("%v", err)
	}
	if got := must(s.Get(ctx, key)); got.Provenance.Rev != 2 {
		t.Error("a conflict changed the object")
	}
}

func TestTwoWritersOnTheSameBaseYieldExactlyOneSuccess(t *testing.T) {
	s, _ := newService(t, Options{})
	write(t, s, key, annotation("base"), 0)
	var wins, conflicts atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := mustWrite(s, key, annotation(fmt.Sprint("writer ", i)), 1)
			switch {
			case err == nil:
				wins.Add(1)
			case errors.Is(err, ErrConflict):
				conflicts.Add(1)
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 || conflicts.Load() != 15 {
		t.Errorf("%d won, %d conflicted", wins.Load(), conflicts.Load())
	}
	if h := must(s.History(ctx, key, 0)); len(h) != 2 {
		t.Errorf("%d revisions", len(h))
	}
}

func TestRevisionsNeverSkipOrRepeatUnderLoad(t *testing.T) {
	s, _ := newService(t, Options{})
	const writers, each = 8, 10
	var done atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < each; {
				cur, err := s.Get(ctx, key)
				base := int64(0)
				if err == nil {
					base = cur.Provenance.Rev
				}
				_, err = mustWrite(s, key, annotation(fmt.Sprint(w, "-", n, "-", base)), base)
				if err == nil {
					n++
					done.Add(1)
				} else if !errors.Is(err, ErrConflict) {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	h := must(s.History(ctx, key, MaxHistory))
	if int64(len(h)) != done.Load() || h[0].Provenance.Rev != done.Load() {
		t.Fatalf("%d revisions for %d successful writes", len(h), done.Load())
	}
	for i, r := range h {
		if r.Provenance.Rev != done.Load()-int64(i) || r.Provenance.BaseRev != r.Provenance.Rev-1 {
			t.Fatalf("history is not a straight line at %d: %+v", i, r.Provenance)
		}
	}
}

func TestDifferentObjectsDoNotWaitForEachOther(t *testing.T) {
	l := keylock.New()
	un, err := l.Lock(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	other, err := l.Lock(ctx, "b")
	if err != nil {
		t.Fatal("a held lock on one key blocked another")
	}
	other()
	// A waiter gives up when its context ends.
	c, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := l.Lock(c, "a"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
	un()
	// The abandoned wait did not leak a hold: the key is free again.
	again, err := l.Lock(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	again()
	if l.Idle() != 0 {
		t.Errorf("%d idle keys are still tracked", l.Idle())
	}
}

// --- delete and restore ---------------------------------------------------------------------------

func TestDeleteIsASoftDelete(t *testing.T) {
	s, st := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	write(t, s, key, annotation("two"), 1)
	if _, err := s.Delete(ctx, key, 1, alice, ui); !errors.Is(err, ErrConflict) {
		t.Errorf("a delete on the wrong base: %v", err)
	}
	res := must(s.Delete(ctx, key, 2, alice, ui))
	if res.Rev != 3 || !res.Deleted {
		t.Fatalf("%+v", res)
	}
	if exists(st, key) {
		t.Error("the head is still there")
	}
	_, err := s.Get(ctx, key)
	if !errors.Is(err, ErrDeleted) || !errors.Is(err, ErrNotFound) {
		t.Errorf("%v", err)
	}
	if _, err := s.Delete(ctx, key, 3, alice, ui); !errors.Is(err, ErrDeleted) {
		t.Errorf("a second delete: %v", err)
	}
	if _, err := s.Delete(ctx, "corpora/c1/never.annot.json", 0, alice, ui); !errors.Is(err, ErrNotFound) || errors.Is(err, ErrDeleted) {
		t.Errorf("deleting what never existed: %v", err)
	}
	// The content is still in history, and the deletion is a revision of its own.
	h := must(s.History(ctx, key, 0))
	if len(h) != 3 || !h[0].Deleted || h[0].Provenance.Source != "deleted" || h[1].Deleted {
		t.Errorf("%+v", h)
	}
	if !strings.Contains(string(must(s.Revision(ctx, key, 2)).Doc), "two") {
		t.Error("the last content was lost")
	}
	if infos := must(s.List(ctx, "corpora")); len(infos) != 0 {
		t.Errorf("a deleted object is listed: %v", infos)
	}
}

func TestWritingOverADeletedObjectNeedsTheDeletionsRevision(t *testing.T) {
	s, _ := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	must(s.Delete(ctx, key, 1, alice, ui))
	_, err := mustWrite(s, key, annotation("again"), 0)
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.Current != 2 || !ce.Deleted {
		t.Errorf("%v", err)
	}
	res := write(t, s, key, annotation("again"), 2)
	if res.Rev != 3 {
		t.Errorf("revisions continue across a deletion: %+v", res)
	}
	got := must(s.Get(ctx, key))
	if got.Provenance.Rev != 3 || got.Provenance.BaseRev != 2 {
		t.Errorf("%+v", got.Provenance)
	}
}

func TestRestoreWritesANewRevisionAndNeverRewritesHistory(t *testing.T) {
	s, st := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	write(t, s, key, annotation("two"), 1)
	must(s.Delete(ctx, key, 2, alice, ui))
	before := map[int64][]byte{}
	for r := int64(1); r <= 3; r++ {
		before[r] = raw(t, st, histKey(key, r))
	}

	bob := Identity{UserID: "user-bob"}
	res := must(s.Restore(ctx, key, 1, 3, bob, Client{}))
	if res.Rev != 4 {
		t.Fatalf("%+v", res)
	}
	got := must(s.Get(ctx, key))
	if !strings.Contains(string(got.Doc), `"one"`) || got.Provenance.SavedBy != "user-bob" || got.Provenance.Source != "restored from revision 1" || got.Provenance.Rev != 4 {
		t.Errorf("%+v\n%s", got.Provenance, got.Doc)
	}
	for r, b := range before {
		if !bytes.Equal(raw(t, st, histKey(key, r)), b) {
			t.Errorf("revision %d was rewritten", r)
		}
	}
	// Restore is guarded like any write.
	if _, err := s.Restore(ctx, key, 2, 3, alice, ui); !errors.Is(err, ErrConflict) {
		t.Errorf("%v", err)
	}
	if _, err := s.Restore(ctx, key, 3, 4, alice, ui); !errors.Is(err, ErrNotRestorable) {
		t.Errorf("restoring a deletion marker: %v", err)
	}
	if _, err := s.Restore(ctx, key, 9, 4, alice, ui); !errors.Is(err, ErrNotFound) {
		t.Errorf("%v", err)
	}
	// Restoring what is already the head makes no revision.
	if r := must(s.Restore(ctx, key, 1, 4, alice, ui)); !r.Unchanged || r.Rev != 4 {
		t.Errorf("%+v", r)
	}
}

// --- crashes ------------------------------------------------------------------------------------------

// flaky fails chosen operations once, as a process that died between two steps
// would have: the first step happened and the second did not.
type flaky struct {
	store.Store
	failPut    func(key string) bool
	failDelete func(key string) bool
}

func (f *flaky) Put(c context.Context, k string, r io.Reader) (store.Info, error) {
	if f.failPut != nil && f.failPut(k) {
		return store.Info{}, errors.New("simulated crash")
	}
	return f.Store.Put(c, k, r)
}

func (f *flaky) Delete(c context.Context, k string) error {
	if f.failDelete != nil && f.failDelete(k) {
		return errors.New("simulated crash")
	}
	return f.Store.Delete(c, k)
}

func newFlaky(t *testing.T) (*Service, *flaky, *store.Local) {
	t.Helper()
	local, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &flaky{Store: local}
	return New(f, Options{Now: (&clock{}).now}), f, local
}

func TestACrashBetweenHistoryAndHeadIsHealed(t *testing.T) {
	s, f, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	f.failPut = func(k string) bool { return k == key }
	f.failDelete = func(k string) bool { return strings.Contains(k, ReservedDir) } // a store that has gone away cannot take the entry back
	if _, err := mustWrite(s, key, annotation("two"), 1); err == nil {
		t.Fatal("the simulated crash did not happen")
	}
	f.failPut, f.failDelete = nil, nil
	if !exists(local, histKey(key, 2)) || provenanceOf(t, raw(t, local, key)).Rev != 1 {
		t.Fatal("the crash did not leave history ahead of the head")
	}
	got := must(s.Get(ctx, key))
	if got.Provenance.Rev != 2 || !strings.Contains(string(got.Doc), "two") {
		t.Errorf("not healed: %+v", got.Provenance)
	}
	if !bytes.Equal(raw(t, local, key), raw(t, local, histKey(key, 2))) {
		t.Error("the head was not rewritten from history")
	}
	// The next write builds on the healed revision.
	if _, err := mustWrite(s, key, annotation("three"), 1); !errors.Is(err, ErrConflict) {
		t.Errorf("%v", err)
	}
	if r := write(t, s, key, annotation("three"), 2); r.Rev != 3 {
		t.Errorf("%+v", r)
	}
}

func TestACrashBeforeTheFirstHeadIsHealedOnWrite(t *testing.T) {
	s, f, local := newFlaky(t)
	f.failPut = func(k string) bool { return k == key }
	f.failDelete = func(k string) bool { return strings.Contains(k, ReservedDir) } // a store that has gone away cannot take the entry back
	if _, err := mustWrite(s, key, annotation("one"), 0); err == nil {
		t.Fatal("no crash")
	}
	f.failPut, f.failDelete = nil, nil
	if exists(local, key) {
		t.Fatal("a head without a first write")
	}
	// The writer was told it failed and retries with base 0: it finds the
	// object already at revision 1 and is told so.
	_, err := mustWrite(s, key, annotation("one"), 0)
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.Current != 1 {
		t.Fatalf("%v", err)
	}
	if !exists(local, key) {
		t.Error("not healed")
	}
}

func TestACrashBetweenTheMarkerAndTheDeleteIsHealed(t *testing.T) {
	s, f, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	f.failDelete = func(k string) bool { return k == key || strings.Contains(k, ReservedDir) } // and the marker cannot be taken back
	if _, err := s.Delete(ctx, key, 1, alice, ui); err == nil {
		t.Fatal("no crash")
	}
	f.failDelete = nil
	if !exists(local, key) {
		t.Fatal("the head went away in the crash")
	}
	if _, err := s.Get(ctx, key); !errors.Is(err, ErrDeleted) {
		t.Errorf("%v", err)
	}
	if exists(local, key) {
		t.Error("the head was not removed")
	}
}

func TestACrashBetweenARestoreAndItsHeadIsHealed(t *testing.T) {
	s, f, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	must(s.Delete(ctx, key, 1, alice, ui))
	f.failPut = func(k string) bool { return k == key }
	f.failDelete = func(k string) bool { return strings.Contains(k, ReservedDir) } // a store that has gone away cannot take the entry back
	if _, err := s.Restore(ctx, key, 1, 2, alice, ui); err == nil {
		t.Fatal("no crash")
	}
	f.failPut, f.failDelete = nil, nil
	if exists(local, key) {
		t.Fatal("setup")
	}
	if got := must(s.Get(ctx, key)); got.Provenance.Rev != 3 || !strings.Contains(string(got.Doc), "one") {
		t.Errorf("%+v", got.Provenance)
	}
}

func TestAHistoryWriteThatFailsLeavesTheHeadAlone(t *testing.T) {
	s, f, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	before := raw(t, local, key)
	f.failPut = func(k string) bool { return strings.Contains(k, ReservedDir) }
	if _, err := mustWrite(s, key, annotation("two"), 1); err == nil {
		t.Fatal("no failure")
	}
	f.failPut = nil
	if !bytes.Equal(raw(t, local, key), before) {
		t.Error("the head changed though history was not written")
	}
	if r := write(t, s, key, annotation("two"), 1); r.Rev != 2 {
		t.Errorf("%+v", r)
	}
}

func TestAHeadSomeoneEditedByHandIsReportedNotOverwritten(t *testing.T) {
	s, _, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	hand := []byte(`{"schema":"xkl.annotation/1"}`) // a valid-looking object with no provenance
	must(local.Put(ctx, key, bytes.NewReader(hand)))
	if _, err := mustWrite(s, key, annotation("two"), 1); !errors.Is(err, ErrCorrupt) {
		t.Errorf("%v", err)
	}
	if !bytes.Equal(raw(t, local, key), hand) {
		t.Error("the hand edit was overwritten")
	}
	if _, err := s.Get(ctx, key); !errors.Is(err, ErrCorrupt) {
		t.Errorf("%v", err)
	}
	must(local.Put(ctx, key, strings.NewReader(`not json`)))
	if _, err := s.Get(ctx, key); !errors.Is(err, ErrCorrupt) {
		t.Errorf("%v", err)
	}
}

// --- keys ---------------------------------------------------------------------------------------------------

func TestTheServersAreaCannotBeAddressed(t *testing.T) {
	s, st := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	for _, k := range []string{
		histKey(key, 1), ".xkl/x.json", "a/.xkl/b.json", "corpora/c1/.xkl", "corpora/.xkl/history/clip.annot.json/0000000000000009.json",
	} {
		for name, err := range map[string]error{
			"write":   func() error { _, e := mustWrite(s, k, annotation("forged"), 0); return e }(),
			"get":     func() error { _, e := s.Get(ctx, k); return e }(),
			"delete":  func() error { _, e := s.Delete(ctx, k, 1, alice, ui); return e }(),
			"history": func() error { _, e := s.History(ctx, k, 0); return e }(),
		} {
			if !errors.Is(err, ErrReservedKey) {
				t.Errorf("%s %s: %v", name, k, err)
			}
		}
	}
	if exists(st, "corpora/c1/.xkl/history/clip.annot.json/0000000000000009.json") {
		t.Error("history was forged")
	}
	// A name that merely resembles it is an ordinary name.
	write(t, s, "corpora/c1/.xklx.json", annotation("ok"), 0)
}

func TestKeysTheStoreRefusesAreRefusedHere(t *testing.T) {
	s, _ := newService(t, Options{})
	for _, k := range []string{"", "/abs", "a/../b", "a//b", "a\\b", "CON", "a/NUL.txt", "a:b", "a/b.", ".tmp-x"} {
		if _, err := mustWrite(s, k, annotation("x"), 0); !errors.Is(err, store.ErrInvalidKey) {
			t.Errorf("%q: %v", k, err)
		}
	}
}

func TestAKeyWhoseHistoryWouldBeTooLongIsRefusedUpFront(t *testing.T) {
	s, st := newService(t, Options{})
	long := "d/" + strings.Repeat("s/", 495) + "x.json" // legal itself, too long once history is added
	if err := store.ValidKey(long); err != nil {
		t.Fatal(err)
	}
	if store.ValidKey(histKey(long, maxRev)) == nil {
		t.Fatal("the premise failed: its history key is legal")
	}
	if _, err := mustWrite(s, long, annotation("x"), 0); !errors.Is(err, store.ErrInvalidKey) {
		t.Errorf("%v", err)
	}
	if infos, _ := st.List(ctx, ""); len(infos) != 0 {
		t.Error("something was written before the refusal")
	}
	// Refused up front means before the document is even looked at: a document
	// that is also invalid is reported for its key, not its content.
	if _, err := mustWrite(s, long, []byte(`{`), 0); !errors.Is(err, store.ErrInvalidKey) {
		t.Errorf("%v", err)
	}
}

func TestListHidesTheServersArea(t *testing.T) {
	s, _ := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	write(t, s, "corpora/c1/b.annot.json", annotation("two"), 0)
	got := must(s.List(ctx, ""))
	if len(got) != 2 || got[0].Key != "corpora/c1/b.annot.json" || got[1].Key != key {
		t.Errorf("%v", got)
	}
	if _, err := s.List(ctx, "corpora/.xkl"); !errors.Is(err, ErrReservedKey) {
		t.Errorf("%v", err)
	}
}

// --- every schema -------------------------------------------------------------------------------------------

func TestEveryValidFixtureCanBeSavedAndReadBack(t *testing.T) {
	paths, _ := filepath.Glob("../../packages/annotation-schema/fixtures/valid/*.json")
	if len(paths) < 9 {
		t.Fatalf("%d fixtures: the gate cannot run", len(paths))
	}
	s, st := newService(t, Options{})
	seen := map[string]bool{}
	for _, p := range paths {
		doc := must(os.ReadFile(p))
		k := "fx/" + filepath.Base(p)
		res := write(t, s, k, doc, 0)
		o := must(s.Get(ctx, k))
		var d struct{ Schema string }
		_ = json.Unmarshal(o.Doc, &d)
		seen[d.Schema] = true
		if o.Provenance.Rev != 1 || res.SHA256 != o.Provenance.ContentSHA256 {
			t.Errorf("%s: %+v", k, o.Provenance)
		}
		if _, problems := schemas.Builtin().Validate(raw(t, st, k)); len(problems) != 0 {
			t.Errorf("%s: stored form invalid: %v", k, problems)
		}
	}
	for _, id := range schemas.Builtin().IDs() {
		if !seen[id] {
			t.Errorf("no fixture exercised %s: a schema that rejects _provenance would go unnoticed", id)
		}
	}
}

// Found by the independent review of PR #9.

func TestAKeyThatIsAPrefixOfAnObjectLeavesNoTraceWhenRefused(t *testing.T) {
	s, st := newService(t, Options{})
	write(t, s, "d.json/b.json", annotation("one"), 0)
	before := mustList(t, st)
	if _, err := mustWrite(s, "d.json", annotation("two"), 0); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("%v", err)
	}
	if after := mustList(t, st); after != before {
		t.Errorf("the refused write left something behind:\nbefore %s\nafter  %s", before, after)
	}
	// "d.json" never existed, so it is not found, rather than conflicting forever.
	if _, err := s.Get(ctx, "d.json"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get: %v", err)
	}
	if _, err := s.Delete(ctx, "d.json", 0, alice, ui); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete: %v", err)
	}
	// Deleting what lies below is soft: its history stays under "a/", so "d.json"
	// stays unavailable. That is the price of keeping history, and it is a
	// clean refusal, not a corrupted object.
	must(s.Delete(ctx, "d.json/b.json", 1, alice, ui))
	if _, err := mustWrite(s, "d.json", annotation("later"), 0); !errors.Is(err, store.ErrConflict) {
		t.Errorf("%v", err)
	}
	if _, err := s.Get(ctx, "d.json"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get: %v", err)
	}
}

func mustList(t *testing.T, st store.Store) string {
	t.Helper()
	var keys []string
	for _, in := range must(st.List(ctx, "")) {
		keys = append(keys, in.Key)
	}
	return strings.Join(keys, "\n")
}

func TestARevisionSavedNearTheLimitCanStillBeRestored(t *testing.T) {
	doc := annotation("fits")
	s, _ := newService(t, Options{MaxDocumentBytes: len(doc)})
	write(t, s, key, doc, 0)
	write(t, s, key, annotation("fits"[:3]+"!"), 1) // a different document of the same size
	// The stored form carries the provenance block and is canonically indented,
	// so it is larger than the limit; it is the client's input the limit is for.
	if r, err := s.Restore(ctx, key, 1, 2, alice, ui); err != nil || r.Rev != 3 {
		t.Errorf("%+v %v", r, err)
	}
}

// Found by the Copilot review of PR #9.

func TestATombstoneAtTheHeadIsNotServed(t *testing.T) {
	s, _, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	must(s.Delete(ctx, key, 1, alice, ui))
	marker := raw(t, local, histKey(key, 2))
	must(local.Put(ctx, key, bytes.NewReader(marker))) // someone copies the marker over the head
	if o, err := s.Get(ctx, key); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a deletion marker was served as a document: %+v %v", o.Provenance, err)
	}
}

func TestAHeadThatDiffersFromItsHistoryIsReported(t *testing.T) {
	s, _, local := newFlaky(t)
	r := write(t, s, key, annotation("one"), 0)
	stored := raw(t, local, key)
	// Edit the content but leave the provenance block, hash included, alone.
	edited := bytes.Replace(stored, []byte(`"one"`), []byte(`"ONE"`), 1)
	if bytes.Equal(edited, stored) {
		t.Fatal("test setup")
	}
	must(local.Put(ctx, key, bytes.NewReader(edited)))
	if _, err := s.Get(ctx, key); !errors.Is(err, ErrCorrupt) {
		t.Errorf("Get served an edited head: %v", err)
	}
	// The forged hash must not make a write look like a no-op, either.
	if _, err := mustWrite(s, key, annotation("one"), 1); !errors.Is(err, ErrCorrupt) {
		t.Errorf("write on an edited head: %v (first result %+v)", err, r)
	}
	if !bytes.Equal(raw(t, local, key), edited) {
		t.Error("the edit was overwritten")
	}
}

func TestHistoryThatLacksRevisionOneIsReportedNotTreatedAsNew(t *testing.T) {
	s, _, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	write(t, s, key, annotation("two"), 1)
	mustDo(local.Delete(ctx, key))
	mustDo(local.Delete(ctx, histKey(key, 1)))
	if _, err := s.Get(ctx, key); !errors.Is(err, ErrCorrupt) {
		t.Errorf("Get: %v", err)
	}
	if _, err := mustWrite(s, key, annotation("fresh"), 0); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a write created revision 1 beside revisions 2 and up: %v", err)
	}
	// A gap in the middle is the same.
	write(t, s, "k2.json", annotation("a"), 0)
	write(t, s, "k2.json", annotation("b"), 1)
	write(t, s, "k2.json", annotation("c"), 2)
	mustDo(local.Delete(ctx, histKey("k2.json", 2)))
	mustDo(local.Delete(ctx, "k2.json"))
	if _, err := s.Get(ctx, "k2.json"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a gap: %v", err)
	}
}

func TestCheckRefusesTheKeysAWriteWould(t *testing.T) {
	s, _ := newService(t, Options{})
	for _, k := range []string{".xkl/x.json", "a/../b", "", "CON"} {
		if err := s.Check(k, annotation("fine")); err == nil {
			t.Errorf("Check accepted %q, which Write refuses", k)
		}
	}
	if err := s.Check(key, annotation("fine")); err != nil {
		t.Error(err)
	}
}

// Found by the independent review of PR #10.

func TestTheServersAreaIsReservedWhateverTheCase(t *testing.T) {
	// A Windows or macOS disk treats these as the same folder as ".xkl".
	s, st := newService(t, Options{})
	for _, k := range []string{".XKL/x.json", ".Xkl/x.json", "corpora/.xKl/history/a/0000000000000001.json", ".XKL"} {
		if _, err := mustWrite(s, k, annotation("forged"), 0); !errors.Is(err, ErrReservedKey) {
			t.Errorf("%q: %v", k, err)
		}
	}
	if infos, _ := st.List(ctx, ""); len(infos) != 0 {
		t.Error("something was written")
	}
	write(t, s, "corpora/c1/.xklx.json", annotation("ok"), 0) // still just a name
}

// Found by the Copilot review of PR #10.

func TestListHidesTheServersAreaWhateverTheCase(t *testing.T) {
	s, st := newService(t, Options{})
	write(t, s, key, annotation("one"), 0)
	for _, k := range []string{"corpora/c1/.XKL/history/x/0000000000000001.json", "corpora/.xKl/y.json", ".XKL/z.json"} {
		must(st.Put(ctx, k, strings.NewReader("{}"))) // as a Windows disk would hold them
	}
	got := must(s.List(ctx, ""))
	if len(got) != 1 || got[0].Key != key {
		t.Errorf("%v", got)
	}
}

// Added with the blob routes (G7): the two namespaces must not overlap.

func TestObjectsAreNamedDotJSON(t *testing.T) {
	// A waveform and a document are different things reached by different
	// routes; if the object service would store JSON at "x.wav", a client could
	// replace a recording with a document, and the blob routes could not tell.
	s, st := newService(t, Options{})
	for _, k := range []string{"x.wav", "corpora/c1/clip", "a/b.json.wav", "a.jsonx", "json", "a/.json/b"} {
		if _, err := mustWrite(s, k, annotation("x"), 0); !errors.Is(err, store.ErrInvalidKey) {
			t.Errorf("write %q: %v", k, err)
		}
		if _, err := s.Get(ctx, k); !errors.Is(err, store.ErrInvalidKey) {
			t.Errorf("get %q: %v", k, err)
		}
	}
	if err := s.Check("x.wav", annotation("x")); !errors.Is(err, store.ErrInvalidKey) {
		t.Errorf("check: %v", err)
	}
	if infos, _ := st.List(ctx, ""); len(infos) != 0 {
		t.Error("written")
	}
	// The suffix is checked after the reserved area, so that is still a 403.
	if _, err := mustWrite(s, "a/.xkl", annotation("x"), 0); !errors.Is(err, ErrReservedKey) {
		t.Errorf("%v", err)
	}
	// Any case: on a case-insensitive disk ".JSON" is the same name.
	write(t, s, "corpora/c1/UPPER.JSON", annotation("x"), 0)
	// A prefix for listing is not an object name.
	if _, err := s.List(ctx, "corpora/c1"); err != nil {
		t.Errorf("list prefix: %v", err)
	}
	if _, err := s.List(ctx, "corpora/.XKL"); !errors.Is(err, ErrReservedKey) {
		t.Errorf("%v", err)
	}
}

// blockingPut holds a Put of one key until released.
type blockingPut struct {
	store.Store
	key     string
	reached chan struct{}
	release chan struct{}
}

func (b *blockingPut) Put(c context.Context, k string, r io.Reader) (store.Info, error) {
	if k == b.key {
		close(b.reached)
		<-b.release
	}
	return b.Store.Put(c, k, r)
}

func TestNamesThatDifferOnlyByCaseShareALock(t *testing.T) {
	local, _ := store.OpenLocal(t.TempDir())
	b := &blockingPut{Store: local, key: histKey("Dir/Doc.json", 1), reached: make(chan struct{}), release: make(chan struct{})}
	s := New(b, Options{Now: (&clock{}).now})
	done := make(chan error, 1)
	go func() { _, err := mustWrite(s, "Dir/Doc.json", annotation("one"), 0); done <- err }()
	<-b.reached
	// On a Windows or macOS disk this is the same file, so it waits its turn.
	c, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_, err := s.Write(c, WriteRequest{Key: "dir/doc.json", Doc: annotation("two"), By: alice})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a case variant did not wait for the lock: %v", err)
	}
	close(b.release)
	if err := <-done; err != nil {
		t.Fatal(err)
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

func TestEveryChangeIsReportedOnceWithWhatItAddedToTheStore(t *testing.T) {
	rec := &events{}
	s, st := newService(t, Options{Recorder: rec})
	r1 := write(t, s, key, annotation("one"), 0)
	got := rec.take()
	head := raw(t, st, key)
	if len(got) == 1 && got[0].HistoryRev != 1 {
		t.Errorf("a create reports history revision %d", got[0].HistoryRev)
	}
	if len(got) != 1 || got[0].Key != key || got[0].Kind != change.Object || got[0].Rev != 1 || got[0].SHA256 != r1.SHA256 ||
		got[0].Size != int64(len(head)) || got[0].HistoryBytes != int64(len(head)) || got[0].Deleted || got[0].Modified.IsZero() {
		t.Fatalf("create: %+v (head is %d bytes)", got, len(head))
	}
	// Saving nothing new is not a change.
	write(t, s, key, annotation("one"), 1)
	if got := rec.take(); len(got) != 0 {
		t.Errorf("an unchanged save was reported: %+v", got)
	}
	// A refused write is not a change.
	_, _ = mustWrite(s, key, []byte(`{"schema":"nope/1"}`), 1)
	_, _ = mustWrite(s, key, annotation("stale"), 7)
	if got := rec.take(); len(got) != 0 {
		t.Errorf("a refused write was reported: %+v", got)
	}
	write(t, s, key, annotation("two"), 1)
	got = rec.take()
	if len(got) != 1 || got[0].Rev != 2 || got[0].SHA256 == r1.SHA256 {
		t.Errorf("update: %+v", got)
	}
	if _, err := s.Delete(ctx, key, 2, alice, ui); err != nil {
		t.Fatal(err)
	}
	got = rec.take()
	if len(got) != 1 || !got[0].Deleted || got[0].Rev != 3 || got[0].Size != 0 || got[0].HistoryBytes == 0 {
		t.Errorf("delete: %+v", got)
	}
	if _, err := s.Restore(ctx, key, 1, 3, alice, ui); err != nil {
		t.Fatal(err)
	}
	got = rec.take()
	if len(got) != 1 || got[0].Deleted || got[0].Rev != 4 || got[0].SHA256 != r1.SHA256 {
		t.Errorf("restore: %+v", got)
	}
}

func TestAHealedHeadIsReportedBecauseTheCrashNeverReportedIt(t *testing.T) {
	rec := &events{}
	local, _ := store.OpenLocal(t.TempDir())
	f := &flaky{Store: local}
	s := New(f, Options{Now: (&clock{}).now, Recorder: rec})
	write(t, s, key, annotation("one"), 0)
	rec.take()
	f.failPut = func(k string) bool { return k == key }
	f.failDelete = func(k string) bool { return strings.Contains(k, ReservedDir) } // a store that has gone away cannot take the entry back
	if _, err := mustWrite(s, key, annotation("two"), 1); err == nil {
		t.Fatal("no crash")
	}
	f.failPut, f.failDelete = nil, nil
	if got := rec.take(); len(got) != 0 {
		t.Fatalf("a failed write was reported: %+v", got)
	}
	must(s.Get(ctx, key)) // heals
	got := rec.take()
	if len(got) != 1 || got[0].Rev != 2 || got[0].HistoryBytes == 0 || got[0].HistoryRev != 2 || got[0].Size == 0 {
		t.Errorf("%+v", got)
	}
	// And a healed deletion.
	f.failDelete = func(k string) bool { return k == key || strings.Contains(k, ReservedDir) }
	if _, err := s.Delete(ctx, key, 2, alice, ui); err == nil {
		t.Fatal("no crash")
	}
	f.failDelete = nil
	if _, err := s.Get(ctx, key); !errors.Is(err, ErrDeleted) {
		t.Fatal(err)
	}
	got = rec.take()
	if len(got) != 1 || !got[0].Deleted || got[0].Rev != 3 || got[0].HistoryBytes == 0 || got[0].HistoryRev != 3 {
		t.Errorf("%+v", got)
	}
}

func TestChangesToOneObjectAreReportedInTheOrderTheyWereMade(t *testing.T) {
	rec := &events{}
	s, _ := newService(t, Options{Recorder: rec})
	var wg sync.WaitGroup
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 8; {
				cur, err := s.Get(ctx, key)
				base := int64(0)
				if err == nil {
					base = cur.Provenance.Rev
				}
				if _, err := mustWrite(s, key, annotation(fmt.Sprint(w, "-", n, "-", base)), base); err == nil {
					n++
				}
			}
		}()
	}
	wg.Wait()
	got := rec.take()
	if len(got) != 48 {
		t.Fatalf("%d events", len(got))
	}
	for i, e := range got {
		if e.Rev != int64(i+1) {
			t.Fatalf("event %d has revision %d: the order the catalog hears of changes is not the order they were made in", i, e.Rev)
		}
	}
}

// --- quota ----------------------------------------------------------------------------

// tiny is a Quota with one allowance and nothing else: enough to see what the
// service reserves and when.
type tiny struct {
	mu       sync.Mutex
	limit    int64
	used     int64
	inflight int64
	asked    []int64
	atRecord []int64 // what was reserved when each change was recorded
	begun    int
	released int
}

// Record keeps the total, as the catalog does, for creates (all these tests need).
func (q *tiny) Record(_ context.Context, e change.Event) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.used += e.Size + e.HistoryBytes
	q.atRecord = append(q.atRecord, q.inflight)
}

func (q *tiny) Begin(string) change.Reservation {
	q.mu.Lock()
	q.begun++
	q.mu.Unlock()
	return &tinyRes{q: q}
}

type tinyRes struct {
	q    *tiny
	held int64
}

func (r *tinyRes) Add(n int64) error {
	r.q.mu.Lock()
	defer r.q.mu.Unlock()
	r.q.asked = append(r.q.asked, n)
	if n > 0 && r.q.used+r.q.inflight+n > r.q.limit {
		return &change.QuotaError{Limit: r.q.limit, Used: r.q.used + r.q.inflight, Wanted: n}
	}
	if n > 0 {
		r.q.inflight += n
		r.held += n
	}
	return nil
}

func (r *tinyRes) Release() {
	r.q.mu.Lock()
	defer r.q.mu.Unlock()
	r.q.inflight -= r.held
	r.q.released++
}

func TestASaveThatWouldPassTheQuotaIsRefusedAndLeavesNothing(t *testing.T) {
	q := &tiny{limit: 100} // smaller than any document
	s, st := newService(t, Options{Quota: q})
	_, err := mustWrite(s, key, annotation("x"), 0)
	var qe *change.QuotaError
	if !errors.Is(err, change.ErrQuotaExceeded) || !errors.As(err, &qe) || qe.Limit != 100 {
		t.Fatalf("%v", err)
	}
	if infos, _ := st.List(ctx, ""); len(infos) != 0 {
		t.Errorf("a refused save left %v", infos)
	}
	if q.begun != q.released {
		t.Errorf("%d reservations opened, %d released", q.begun, q.released)
	}
	// The name is not stuck: with room, the same save goes through.
	q.limit = 1 << 20
	if r := write(t, s, key, annotation("x"), 0); r.Rev != 1 {
		t.Errorf("%+v", r)
	}
}

func TestTheReservationIsHeldUntilTheChangeIsRecorded(t *testing.T) {
	// If it were released first there would be a moment when the bytes are in
	// neither the reservation nor the total, and another save could use them.
	q := &tiny{limit: 1 << 20}
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	write(t, s, key, annotation("one"), 0)
	if len(q.atRecord) != 1 || q.atRecord[0] <= 0 {
		t.Errorf("reserved at the moment of recording: %v", q.atRecord)
	}
	if q.inflight != 0 {
		t.Errorf("%d still reserved afterwards", q.inflight)
	}
}

func TestASaveReservesTheHeadAndItsHistoryEntryLessWhatItReplaces(t *testing.T) {
	q := &tiny{limit: 1 << 20}
	s, st := newService(t, Options{Quota: q})
	write(t, s, key, annotation("one"), 0)
	first := int64(len(raw(t, st, key)))
	if len(q.asked) != 1 || q.asked[0] != 2*first {
		t.Fatalf("a create asked for %v, want head plus history = %d", q.asked, 2*first)
	}
	write(t, s, key, annotation("a longer second version, so the head grows"), 1)
	second := int64(len(raw(t, st, key)))
	if got := q.asked[1]; got != 2*second-first {
		t.Errorf("an update asked for %d, want the new head and its history less the old head = %d", got, 2*second-first)
	}
	// Nothing is asked for when nothing is written.
	n := len(q.asked)
	write(t, s, key, annotation("a longer second version, so the head grows"), 2)
	_, _ = mustWrite(s, key, []byte(`{"schema":"nope/1"}`), 2)
	if len(q.asked) != n {
		t.Errorf("an unchanged or refused save asked for %v", q.asked[n:])
	}
}

func TestDeletingIsNeverRefusedWhateverTheQuota(t *testing.T) {
	q := &tiny{limit: 1 << 20}
	s, _ := newService(t, Options{Quota: q})
	write(t, s, key, annotation("one"), 0)
	q.limit = 1 // the operator lowers it far below what is held
	q.used = 1 << 20
	if _, err := s.Delete(ctx, key, 1, alice, ui); err != nil {
		t.Errorf("a deletion was refused for quota: %v", err)
	}
	// A save is.
	if _, err := mustWrite(s, "corpora/c1/other.json", annotation("x"), 0); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
}

func TestARestoreCountsLikeASave(t *testing.T) {
	q := &tiny{limit: 1 << 20}
	s, _ := newService(t, Options{Quota: q})
	write(t, s, key, annotation("one"), 0)
	write(t, s, key, annotation("two"), 1)
	q.limit = 10
	if _, err := s.Restore(ctx, key, 1, 2, alice, ui); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
	if got := must(s.Get(ctx, key)); got.Provenance.Rev != 2 {
		t.Errorf("a refused restore changed the object: %+v", got.Provenance)
	}
}

func TestSavesThatEachFitButNotTogetherDoNotAllPass(t *testing.T) {
	probe, pst := newService(t, Options{})
	write(t, probe, key, annotation("probe"), 0)
	one := 2 * int64(len(raw(t, pst, key)))
	q := &tiny{limit: 3*one + one/2} // room for three documents, not four
	s, _ := newService(t, Options{Quota: q, Recorder: q})
	var wg sync.WaitGroup
	var ok atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := mustWrite(s, fmt.Sprintf("corpora/c1/d%02d.json", i), annotation("probe"), 0); err == nil {
				ok.Add(1)
			} else if !errors.Is(err, change.ErrQuotaExceeded) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 3 {
		t.Errorf("%d saves passed a quota with room for 3", ok.Load())
	}
}

// Found by the Copilot review of PR #13.

func TestAFailedSaveTakesBackItsHistoryEntry(t *testing.T) {
	rec := &events{}
	s, f, local := func() (*Service, *flaky, *store.Local) {
		local, _ := store.OpenLocal(t.TempDir())
		f := &flaky{Store: local}
		return New(f, Options{Now: (&clock{}).now, Recorder: rec}), f, local
	}()
	write(t, s, key, annotation("one"), 0)
	rec.take()
	before := raw(t, local, key)
	f.failPut = func(k string) bool { return k == key }
	if _, err := mustWrite(s, key, annotation("two"), 1); err == nil {
		t.Fatal("no failure")
	}
	f.failPut = nil
	if exists(local, histKey(key, 2)) {
		t.Error("the history entry of a save that failed is still there, uncounted by anything")
	}
	if !bytes.Equal(raw(t, local, key), before) {
		t.Error("the head changed")
	}
	if got := rec.take(); len(got) != 0 {
		t.Errorf("a failed save was reported: %+v", got)
	}
	// Because it did not happen, the same save works again from the same base.
	if r := write(t, s, key, annotation("two"), 1); r.Rev != 2 {
		t.Errorf("%+v", r)
	}
}

// missable is a Recorder that also hears that something could not be accounted for.
type missable struct {
	events
	missed int
}

func (m *missable) Missed() { m.mu.Lock(); m.missed++; m.mu.Unlock() }

func TestIfTheStoreIsGoneAltogetherTheCatalogIsToldToScan(t *testing.T) {
	rec := &missable{}
	local, _ := store.OpenLocal(t.TempDir())
	f := &flaky{Store: local}
	s := New(f, Options{Now: (&clock{}).now, Recorder: rec})
	write(t, s, key, annotation("one"), 0)
	// The head cannot be written and the history entry cannot be taken back: the
	// store is, for the moment, not there. That is a crash as far as the files go.
	f.failPut = func(k string) bool { return k == key }
	f.failDelete = func(k string) bool { return k == histKey(key, 2) }
	if _, err := mustWrite(s, key, annotation("two"), 1); err == nil {
		t.Fatal("no failure")
	}
	if !exists(local, histKey(key, 2)) {
		t.Fatal("setup: the entry was removed")
	}
	if rec.missed == 0 {
		t.Error("an entry that could not be taken back was not flagged for the scan")
	}
	// And it is healed as before.
	f.failPut, f.failDelete = nil, nil
	if got := must(s.Get(ctx, key)); got.Provenance.Rev != 2 {
		t.Errorf("%+v", got.Provenance)
	}
}

func TestAFailedDeletionTakesBackItsMarker(t *testing.T) {
	local, _ := store.OpenLocal(t.TempDir())
	f := &flaky{Store: local}
	s := New(f, Options{Now: (&clock{}).now})
	write(t, s, key, annotation("one"), 0)
	f.failDelete = func(k string) bool { return k == key }
	if _, err := s.Delete(ctx, key, 1, alice, ui); err == nil {
		t.Fatal("no failure")
	}
	f.failDelete = nil
	if exists(local, histKey(key, 2)) {
		t.Error("the marker of a deletion that failed is still there")
	}
	if got := must(s.Get(ctx, key)); got.Provenance.Rev != 1 {
		t.Errorf("the object is no longer at revision 1: %+v", got.Provenance)
	}
	if _, err := s.Delete(ctx, key, 1, alice, ui); err != nil {
		t.Errorf("the same deletion does not work again: %v", err)
	}
}

// cancelsOnPut cancels the request's context when the head is written, and fails
// the write, as a client that hangs up mid-save does.
type cancelsOnPut struct {
	store.Store
	key    string
	cancel context.CancelFunc
}

func (c *cancelsOnPut) Put(cx context.Context, k string, r io.Reader) (store.Info, error) {
	if k == c.key {
		c.cancel()
		return store.Info{}, cx.Err()
	}
	return c.Store.Put(cx, k, r)
}

func TestAHungUpSaveStillTakesBackItsHistoryEntry(t *testing.T) {
	local, _ := store.OpenLocal(t.TempDir())
	cx, cancel := context.WithCancel(ctx)
	s := New(&cancelsOnPut{Store: local, key: key, cancel: cancel}, Options{Now: (&clock{}).now})
	if _, err := s.Write(cx, WriteRequest{Key: key, Doc: annotation("x"), By: alice}); err == nil {
		t.Fatal("no failure")
	}
	if exists(local, histKey(key, 1)) {
		t.Error("the cleanup was stopped by the cancellation that caused the failure")
	}
}

// --- an outcome the store could not settle (Copilot review of PR #15) ------------------------------

// lostAnswer makes a Put of a chosen key report store.ErrUncertain, after carrying
// it out or not, as an object store does when its answer to the publishing request
// is lost.
type lostAnswer struct {
	store.Store
	on     func(key string) bool
	commit bool
}

func (l *lostAnswer) Put(c context.Context, k string, r io.Reader) (store.Info, error) {
	if l.on != nil && l.on(k) {
		if l.commit {
			if _, err := l.Store.Put(c, k, r); err != nil {
				return store.Info{}, err
			}
		}
		return store.Info{}, fmt.Errorf("the answer was lost: %w", store.ErrUncertain)
	}
	return l.Store.Put(c, k, r)
}

func newLostAnswer(t *testing.T) (*Service, *lostAnswer, *store.Local) {
	t.Helper()
	local, err := store.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l := &lostAnswer{Store: local}
	return New(l, Options{Now: (&clock{}).now}), l, local
}

// If the head was written and only the answer lost, taking the history entry back
// would leave a head at a revision that has no history: not a state a crash makes,
// and not one that anything repairs. The entry must stay.
func TestAHeadWhoseAnswerWasLostAfterItWasWrittenKeepsItsHistory(t *testing.T) {
	s, l, local := newLostAnswer(t)
	write(t, s, key, annotation("one"), 0)
	l.on, l.commit = func(k string) bool { return k == key }, true
	if _, err := mustWrite(s, key, annotation("two"), 1); !errors.Is(err, store.ErrUncertain) {
		t.Fatalf("%v", err)
	}
	l.on = nil
	if !exists(local, histKey(key, 2)) {
		t.Fatal("the history entry of a revision that is the head was taken back")
	}
	got := must(s.Get(ctx, key))
	if got.Provenance.Rev != 2 || !strings.Contains(string(got.Doc), "two") {
		t.Errorf("%+v", got.Provenance)
	}
	if h := must(s.History(ctx, key, 0)); len(h) != 2 || h[0].Provenance.Rev != 2 {
		t.Errorf("history: %+v", h)
	}
	// The writer was told the outcome was unknown, looks, and builds on what is there.
	if r := write(t, s, key, annotation("three"), 2); r.Rev != 3 {
		t.Errorf("%+v", r)
	}
}

// If it was not written after all, the entry left behind is what a crash leaves,
// and is healed on the next access: the outcome the writer was told was unknown
// settles one way, and the state is whole.
func TestAHeadWhoseAnswerWasLostBeforeItWasWrittenIsHealedFromHistory(t *testing.T) {
	s, l, local := newLostAnswer(t)
	write(t, s, key, annotation("one"), 0)
	l.on = func(k string) bool { return k == key } // not committed
	if _, err := mustWrite(s, key, annotation("two"), 1); !errors.Is(err, store.ErrUncertain) {
		t.Fatalf("%v", err)
	}
	l.on = nil
	if !exists(local, histKey(key, 2)) || provenanceOf(t, raw(t, local, key)).Rev != 1 {
		t.Fatal("history should be ahead of the head")
	}
	got := must(s.Get(ctx, key))
	if got.Provenance.Rev != 2 || !bytes.Equal(raw(t, local, key), raw(t, local, histKey(key, 2))) {
		t.Errorf("not healed: %+v", got.Provenance)
	}
}

// A plain failure still takes the entry back, as before.
func TestAPlainHeadFailureStillTakesTheHistoryEntryBack(t *testing.T) {
	s, f, local := newFlaky(t)
	write(t, s, key, annotation("one"), 0)
	f.failPut = func(k string) bool { return k == key }
	if _, err := mustWrite(s, key, annotation("two"), 1); err == nil || errors.Is(err, store.ErrUncertain) {
		t.Fatalf("%v", err)
	}
	f.failPut = nil
	if exists(local, histKey(key, 2)) {
		t.Error("the entry of a revision that did not happen was left")
	}
}
