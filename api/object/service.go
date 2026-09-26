package object

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/canonical"
	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/internal/keylock"
	"github.com/speech-coder/xkl-workshop/api/schemas"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// Options configure a Service. The zero value is usable.
type Options struct {
	// Registry holds the schemas a document may name. Default: the built-in set.
	Registry *schemas.Registry

	// MaxDocumentBytes is the largest document accepted. Default 4 MiB. It is
	// checked first, before anything is parsed.
	MaxDocumentBytes int

	// Now is the clock. Default time.Now. A test sets it.
	Now func() time.Time

	// Allow says whether a schema may be written at a key. Nil allows all. A
	// workspace schema is not allowed under a corpus; that rule is the
	// operator's, and lives here as a hook, not as knowledge of any schema.
	Allow func(key, schemaID string) bool

	// Recorder is told of every change to an object, after it is made and with
	// the object's lock held. Nil records nothing.
	Recorder change.Recorder

	// Quota, if set, is asked before a save adds bytes to what the user holds. A
	// save that would take them past their limit is refused with
	// change.ErrQuotaExceeded; a deletion is never refused.
	Quota change.Quota
}

// Service is the object service over one store. It is safe for concurrent use.
type Service struct {
	st     store.Store
	reg    *schemas.Registry
	maxDoc int
	now    func() time.Time
	allow  func(key, schemaID string) bool
	locks  *keylock.Lock
	rec    change.Recorder
	quota  change.Quota
}

// New returns a Service over st.
func New(st store.Store, opts Options) *Service {
	s := &Service{st: st, reg: opts.Registry, maxDoc: opts.MaxDocumentBytes, now: opts.Now, allow: opts.Allow, locks: keylock.New(), rec: opts.Recorder, quota: opts.Quota}
	if s.reg == nil {
		s.reg = schemas.Builtin()
	}
	if s.maxDoc <= 0 {
		s.maxDoc = 4 << 20
	}
	if s.now == nil {
		s.now = time.Now
	}
	return s
}

// MaxDocumentBytes is the largest document Write accepts. The HTTP layer
// applies it to the request body before reading it, so a huge upload is cut off
// rather than buffered and then refused.
func (s *Service) MaxDocumentBytes() int { return s.maxDoc }

// Registry is the schema registry documents are validated against.
func (s *Service) Registry() *schemas.Registry { return s.reg }

// Object is a stored document with what the server knows about it.
type Object struct {
	Key        string
	Doc        []byte // as stored: canonical, with its provenance block
	Provenance Provenance
	Deleted    bool // true only for a history entry that records a deletion
}

// Result describes a change that was made, or, if Unchanged, one that was not
// needed.
type Result struct {
	Key     string
	Rev     int64
	SHA256  string
	SavedAt string

	// Unchanged: the document is byte-for-byte what is already the head (after
	// canonicalisation), so no revision was made. An autosave that saves nothing
	// must not bury real history.
	Unchanged bool
	Deleted   bool
}

// WriteRequest is one save.
type WriteRequest struct {
	Key     string
	Doc     []byte
	BaseRev int64 // the revision the change is based on; 0 to create
	By      Identity
	Client  Client
	Source  string // for imports: where the content came from
}

// --- keys ------------------------------------------------------------------

// checkPrefix refuses a prefix the store would refuse, and any in the server's
// area. History is addressed by revision, never by key, so a client that wrote
// ".xkl/history/..." directly could forge a past.
func checkPrefix(prefix string) error {
	if err := store.ValidKey(prefix); err != nil {
		return err
	}
	// Folded: on a case-insensitive disk (the Windows and macOS desktop)
	// ".XKL" is the same folder as ".xkl".
	if InReservedArea(prefix) {
		return fmt.Errorf("%w: %q holds %q", ErrReservedKey, prefix, ReservedDir)
	}
	return nil
}

// checkKey is checkPrefix plus what an object's name must be. Objects are named
// *.json, and the blob routes refuse that suffix, so the two never share a name:
// otherwise a client could store a document at "x.wav" over a recording, or a
// recording where a document is expected.
func checkKey(key string) error {
	if err := checkPrefix(key); err != nil {
		return err
	}
	if !strings.HasSuffix(strings.ToLower(key), ".json") {
		return fmt.Errorf("%w: an object is named *.json", store.ErrInvalidKey)
	}
	// The history key is longer than the object's. If it would be illegal the
	// object is refused now, not at its first revision.
	return store.ValidKey(histKey(key, maxRev))
}

// CheckPrefix is the check a listing prefix passes: a legal key prefix, and not
// in the server's area. The catalog-backed listing in the routes uses it.
func CheckPrefix(prefix string) error { return checkPrefix(prefix) }

// InReservedArea reports whether any segment of key is the server's, whatever
// its case. The blob routes use it too: both kinds of file share the tree.
func InReservedArea(key string) bool {
	for _, seg := range strings.Split(key, "/") {
		if strings.EqualFold(seg, ReservedDir) {
			return true
		}
	}
	return false
}

func split(key string) (dir, name string) {
	if i := strings.LastIndexByte(key, '/'); i >= 0 {
		return key[:i+1], key[i+1:]
	}
	return "", key
}

// histDir is where an object's revisions live: beside it, under ".xkl".
func histDir(key string) string {
	dir, name := split(key)
	return dir + ReservedDir + "/history/" + name
}

// histKey zero-pads the revision so a listing sorts by revision.
func histKey(key string, rev int64) string {
	return histDir(key) + "/" + fmt.Sprintf("%016d", rev) + ".json"
}

func revOf(histKey string) (int64, bool) {
	name := histKey[strings.LastIndexByte(histKey, '/')+1:]
	num, ok := strings.CutSuffix(name, ".json")
	if !ok || len(num) != 16 {
		return 0, false
	}
	n, err := strconv.ParseInt(num, 10, 64)
	return n, err == nil && n >= 1 && n <= maxRev
}

// --- reading from the store --------------------------------------------------

// readLimit bounds what is read back: a stored document is at most the size
// limit times the expansion allowance, plus the provenance block and slack.
func (s *Service) readLimit() int64 { return int64(s.maxDoc)*maxExpansion + 1<<20 }

func (s *Service) read(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := s.st.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, s.readLimit()+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > s.readLimit() {
		return nil, fmt.Errorf("%w: %s is larger than any document this service writes", ErrCorrupt, key)
	}
	return b, nil
}

// ReadProvenance extracts the provenance block and the schema id from a stored
// document: what the catalog needs to describe an object it did not see written.
func ReadProvenance(doc []byte) (Provenance, string, error) { return readProvenance("object", doc) }

// readProvenance extracts the provenance block and schema id from a stored
// document. It decodes the whole document and keeps two fields.
func readProvenance(key string, doc []byte) (Provenance, string, error) {
	var d struct {
		Schema     string      `json:"schema"`
		Provenance *Provenance `json:"_provenance"`
	}
	if err := json.Unmarshal(doc, &d); err != nil {
		return Provenance{}, "", fmt.Errorf("%w: %s: %v", ErrCorrupt, key, err)
	}
	p := d.Provenance
	if p == nil || p.Rev < 1 || p.Rev > maxRev {
		return Provenance{}, "", fmt.Errorf("%w: %s has no usable provenance", ErrCorrupt, key)
	}
	return *p, d.Schema, nil
}

// state is what is true of an object at the moment the lock is held.
type state struct {
	rev     int64 // 0: never existed
	deleted bool
	doc     []byte // the head, when there is one
	prov    Provenance
}

// current reads the state of an object and, if a crash left history ahead of
// the head, repairs it first. The caller holds the lock.
//
// History is the truth; the head is a copy of its newest content. A write puts
// the history entry down first, so the only state a crash can leave is the
// newest history entry with no matching head.
func (s *Service) current(ctx context.Context, key string) (state, error) {
	for attempt := 0; attempt < 2; attempt++ {
		head, err := s.read(ctx, key)
		switch {
		case err == nil:
			p, schema, err := readProvenance(key, head)
			if err != nil {
				return state{}, err
			}
			if schema == TombstoneSchema {
				return state{}, fmt.Errorf("%w: %s holds a deletion marker as its head", ErrCorrupt, key)
			}
			// The head must be exactly its history entry. Provenance alone
			// proves nothing: an edit that leaves the block (hash included) in
			// place would be served, and a later save of the old content would
			// pass for "unchanged". An edited head is reported, never served
			// and never overwritten.
			want, err := s.read(ctx, histKey(key, p.Rev))
			if errors.Is(err, store.ErrNotFound) {
				return state{}, fmt.Errorf("%w: %s is at revision %d and history has no such revision", ErrCorrupt, key, p.Rev)
			} else if err != nil {
				return state{}, err
			}
			if !bytes.Equal(head, want) {
				return state{}, fmt.Errorf("%w: %s differs from revision %d in history", ErrCorrupt, key, p.Rev)
			}
			if _, err := s.st.Stat(ctx, histKey(key, p.Rev+1)); err == nil {
				if err := s.heal(ctx, key, p.Rev+1); err != nil {
					return state{}, err
				}
				continue
			} else if !errors.Is(err, store.ErrNotFound) {
				return state{}, err
			}
			return state{rev: p.Rev, doc: head, prov: p}, nil

		case errors.Is(err, store.ErrNotFound):
			// No head: never written, deleted, or a crash before the first head.
			rev, err := s.latest(ctx, key)
			if err != nil {
				return state{}, err
			}
			if rev == 0 {
				return state{}, nil
			}
			entry, err := s.read(ctx, histKey(key, rev))
			if err != nil {
				return state{}, err
			}
			p, schema, err := readProvenance(histKey(key, rev), entry)
			if err != nil {
				return state{}, err
			}
			if schema == TombstoneSchema {
				return state{rev: rev, deleted: true, prov: p}, nil
			}
			if err := s.heal(ctx, key, rev); err != nil {
				return state{}, err
			}
		default:
			return state{}, err
		}
	}
	return state{}, fmt.Errorf("%w: %s could not be repaired", ErrCorrupt, key)
}

// latest is the newest revision in history, or 0 if there is none. It lists the
// object's history, so it is used only when there is no head to read the
// revision from. History must be an unbroken run from 1: revisions 2 and up with
// no 1, or a hole in the middle, are damage, not a new object.
func (s *Service) latest(ctx context.Context, key string) (int64, error) {
	infos, err := s.st.List(ctx, histDir(key))
	if err != nil {
		return 0, err
	}
	var best, n int64
	for _, in := range infos {
		if r, ok := revOf(in.Key); ok {
			n++
			best = max(best, r)
		}
	}
	if n != best { // distinct keys in 1..best, so n == best means no hole
		return 0, fmt.Errorf("%w: the history of %s has %d revisions up to %d", ErrCorrupt, key, n, best)
	}
	return best, nil
}

// heal makes the head match history entry rev.
func (s *Service) heal(ctx context.Context, key string, rev int64) error {
	entry, err := s.read(ctx, histKey(key, rev))
	if err != nil {
		return err
	}
	p, schema, err := readProvenance(histKey(key, rev), entry)
	if err != nil {
		return err
	}
	if schema == TombstoneSchema {
		if err := s.st.Delete(ctx, key); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		// The change the crash interrupted never reached the catalog; say so now,
		// with the history entry it made. The catalog adds that entry's bytes only
		// if it has not counted that revision already (a scan after a restart has).
		s.record(ctx, change.Event{Key: key, Kind: change.Object, Rev: rev, SHA256: p.ContentSHA256, Deleted: true,
			Modified: stampTime(p.SavedAt, s.now()), HistoryBytes: int64(len(entry)), HistoryRev: rev})
		return nil
	}
	info, err := s.st.Put(ctx, key, bytes.NewReader(entry))
	if err != nil {
		return err
	}
	s.record(ctx, change.Event{Key: key, Kind: change.Object, Rev: rev, SHA256: p.ContentSHA256,
		Size: info.Size, Modified: info.ModTime, HistoryBytes: int64(len(entry)), HistoryRev: rev})
	return nil
}

// stampTime reads a provenance saved_at back, so a deletion is dated the same by
// the service that made it and by a catalog rebuilt from the store later.
func stampTime(saved string, fallback time.Time) time.Time {
	if t, err := time.Parse(time.RFC3339, saved); err == nil {
		return t
	}
	return fallback
}

// abandon takes back a history entry written for a change that then failed. It
// must not be stopped by a cancelled request: that is often why the change failed.
// If it cannot be taken back, the entry is a crash's leftover and the Recorder is
// told it is behind.
func (s *Service) abandon(ctx context.Context, histKey string) {
	err := s.st.Delete(context.WithoutCancel(ctx), histKey)
	if err == nil || errors.Is(err, store.ErrNotFound) {
		return
	}
	if m, ok := s.rec.(change.Missable); ok {
		m.Missed()
	}
}

// record tells the Recorder, if there is one. The change is already made, so a
// request that has since been cancelled must not stop it being noted.
func (s *Service) record(ctx context.Context, e change.Event) {
	if s.rec != nil {
		s.rec.Record(context.WithoutCancel(ctx), e)
	}
}

// --- the operations ----------------------------------------------------------

// Get returns the head of an object.
func (s *Service) Get(ctx context.Context, key string) (Object, error) {
	if err := checkKey(key); err != nil {
		return Object{}, err
	}
	unlock, err := s.locks.Lock(ctx, strings.ToLower(key))
	if err != nil {
		return Object{}, err
	}
	defer unlock()
	st, err := s.current(ctx, key)
	if err != nil {
		return Object{}, err
	}
	switch {
	case st.deleted:
		return Object{}, fmt.Errorf("%w: %w: %s", ErrNotFound, ErrDeleted, key)
	case st.rev == 0:
		return Object{}, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	return Object{Key: key, Doc: st.doc, Provenance: st.prov}, nil
}

// Revision returns one revision from history, including a deletion marker (its
// Deleted is true and its Doc is the marker).
func (s *Service) Revision(ctx context.Context, key string, rev int64) (Object, error) {
	if err := checkKey(key); err != nil {
		return Object{}, err
	}
	if rev < 1 || rev > maxRev {
		return Object{}, fmt.Errorf("%w: revision %d", ErrBadRequest, rev)
	}
	b, err := s.read(ctx, histKey(key, rev))
	if errors.Is(err, store.ErrNotFound) {
		return Object{}, fmt.Errorf("%w: %s at revision %d", ErrNotFound, key, rev)
	} else if err != nil {
		return Object{}, err
	}
	p, schema, err := readProvenance(histKey(key, rev), b)
	if err != nil {
		return Object{}, err
	}
	return Object{Key: key, Doc: b, Provenance: p, Deleted: schema == TombstoneSchema}, nil
}

// Write saves a document as a new revision.
func (s *Service) Write(ctx context.Context, req WriteRequest) (Result, error) {
	if err := s.checkWrite(req.Key, req.BaseRev, req.By, req.Client, req.Source); err != nil {
		return Result{}, err
	}
	p, err := s.prepare(req.Key, req.Doc, s.maxDoc)
	if err != nil {
		return Result{}, err
	}
	return s.commit(ctx, req.Key, p, req.BaseRev, req.By, req.Client, req.Source)
}

func (s *Service) checkWrite(key string, base int64, by Identity, c Client, source string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if base < 0 || base > maxRev {
		return fmt.Errorf("%w: base revision %d", ErrBadRequest, base)
	}
	if err := by.check(); err != nil {
		return err
	}
	if err := c.check(); err != nil {
		return err
	}
	return checkText("source", source, maxSourceBytes, false)
}

// Restore writes the content of an earlier revision as a NEW revision. History
// is never rewritten: the old revision stays where it was, and the restore is
// one more line in it, saying so in its source.
func (s *Service) Restore(ctx context.Context, key string, rev, base int64, by Identity, c Client) (Result, error) {
	source := fmt.Sprintf("restored from revision %d", rev)
	if err := s.checkWrite(key, base, by, c, source); err != nil {
		return Result{}, err
	}
	old, err := s.Revision(ctx, key, rev)
	if err != nil {
		return Result{}, err
	}
	if old.Deleted {
		return Result{}, fmt.Errorf("%w: revision %d of %s is a deletion", ErrNotRestorable, rev, key)
	}
	// A stored revision is larger than the client input it came from (the
	// provenance block, canonical indentation); the client limit does not apply.
	p, err := s.prepare(key, old.Doc, int(s.readLimit()))
	if err != nil {
		return Result{}, err
	}
	return s.commit(ctx, key, p, base, by, c, source)
}

// commit is the part that needs the lock.
func (s *Service) commit(ctx context.Context, key string, p *prepared, base int64, by Identity, c Client, source string) (Result, error) {
	unlock, err := s.locks.Lock(ctx, strings.ToLower(key))
	if err != nil {
		return Result{}, err
	}
	defer unlock()

	st, err := s.current(ctx, key)
	if err != nil {
		return Result{}, err
	}
	if base != st.rev {
		return Result{}, &ConflictError{Current: st.rev, Deleted: st.deleted}
	}
	if st.rev > 0 && !st.deleted && st.prov.ContentSHA256 == p.sha256 {
		return Result{Key: key, Rev: st.rev, SHA256: p.sha256, SavedAt: st.prov.SavedAt, Unchanged: true}, nil
	}
	if st.rev >= maxRev {
		return Result{}, fmt.Errorf("%w: %s has used every revision number", ErrBadRequest, key)
	}

	prov := Provenance{
		SavedBy: by.UserID, SavedAt: stamp(s.now()), Rev: st.rev + 1, BaseRev: st.rev,
		ContentSHA256: p.sha256, DeviceID: by.DeviceID, Source: source,
	}
	if c.Name != "" {
		prov.Client = &c
	}
	stored, err := s.withProvenance(p.body, prov)
	if err != nil {
		return Result{}, err
	}
	// A stored document must satisfy its own schema, provenance block included.
	// If it does not, the bug is ours, not the client's, and nothing is written.
	if _, problems := s.reg.Validate(stored); len(problems) > 0 {
		return Result{}, fmt.Errorf("%w: the stored form of %s is invalid: %s", ErrCorrupt, key, problems[0].Message)
	}
	// What this save adds to the user's total: a new head in place of the old one,
	// and a history entry. Reserved before anything is written and held until the
	// change is recorded (the deferred Release runs after the record below), so
	// two saves that each fit cannot together overshoot.
	if s.quota != nil {
		res := s.quota.Begin(key)
		defer res.Release()
		if err := res.Add(2*int64(len(stored)) - int64(len(st.doc))); err != nil {
			return Result{}, err
		}
	}
	// History first, head second: see the package comment.
	if _, err := s.st.Put(ctx, histKey(key, prov.Rev), bytes.NewReader(stored)); err != nil {
		return Result{}, err
	}
	head, err := s.st.Put(ctx, key, bytes.NewReader(stored))
	if errors.Is(err, store.ErrUncertain) {
		// The store sent the write and lost the answer, and could not tell whether it
		// took effect. If it did, the head is this revision and its history entry
		// must stay, or the head would have no history, which is not a state a crash
		// makes and nothing repairs. If it did not, the entry left behind is exactly
		// what a crash leaves (history ahead of the head), healed on the next access.
		// The writer is told the outcome is unknown, so either settles it honestly.
		// The catalog is told to scan, because what it holds may now be wrong.
		if m, ok := s.rec.(change.Missable); ok {
			m.Missed()
		}
		return Result{}, err
	}
	if err != nil {
		// The save failed, so the history entry just made belongs to a revision
		// that did not happen: nothing counts it, and left alone it would be
		// healed into a revision the client was told did not happen. Take it
		// back. If the store cannot even do that, it is as good as gone, and what
		// is left is what a crash leaves: history ahead of the head, healed on the
		// next access, and the catalog told to scan so the total is right meanwhile.
		s.abandon(ctx, histKey(key, prov.Rev))
		return Result{}, err
	}
	s.record(ctx, change.Event{Key: key, Kind: change.Object, Rev: prov.Rev, SHA256: p.sha256,
		Size: head.Size, Modified: head.ModTime, HistoryBytes: int64(len(stored)), HistoryRev: prov.Rev})
	return Result{Key: key, Rev: prov.Rev, SHA256: p.sha256, SavedAt: prov.SavedAt}, nil
}

func (s *Service) withProvenance(body []byte, prov Provenance) ([]byte, error) {
	pj, err := json.Marshal(prov)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(body, canonical.Options{
		Set:          []canonical.Member{{Key: ProvenanceKey, Value: pj}},
		MaxExpansion: maxExpansion,
	})
}

// Delete soft-deletes an object: the head is removed and a deletion marker is
// written to history as the next revision. The last content stays in history,
// so Restore can bring it back.
func (s *Service) Delete(ctx context.Context, key string, base int64, by Identity, c Client) (Result, error) {
	if err := s.checkWrite(key, base, by, c, ""); err != nil {
		return Result{}, err
	}
	unlock, err := s.locks.Lock(ctx, strings.ToLower(key))
	if err != nil {
		return Result{}, err
	}
	defer unlock()

	st, err := s.current(ctx, key)
	if err != nil {
		return Result{}, err
	}
	if st.rev == 0 {
		return Result{}, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	if st.deleted {
		return Result{}, fmt.Errorf("%w: %w: %s", ErrNotFound, ErrDeleted, key)
	}
	if base != st.rev {
		return Result{}, &ConflictError{Current: st.rev}
	}
	if st.rev >= maxRev {
		return Result{}, fmt.Errorf("%w: %s has used every revision number", ErrBadRequest, key)
	}
	prov := Provenance{
		SavedBy: by.UserID, SavedAt: stamp(s.now()), Rev: st.rev + 1, BaseRev: st.rev,
		ContentSHA256: st.prov.ContentSHA256, DeviceID: by.DeviceID, Source: "deleted",
	}
	if c.Name != "" {
		prov.Client = &c
	}
	marker, err := s.withProvenance([]byte(`{"schema":"`+TombstoneSchema+`"}`), prov)
	if err != nil {
		return Result{}, err
	}
	if _, err := s.st.Put(ctx, histKey(key, prov.Rev), bytes.NewReader(marker)); err != nil {
		return Result{}, err
	}
	if err := s.st.Delete(ctx, key); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.abandon(ctx, histKey(key, prov.Rev)) // the deletion did not happen; neither did its marker
		return Result{}, err
	}
	s.record(ctx, change.Event{Key: key, Kind: change.Object, Rev: prov.Rev, SHA256: prov.ContentSHA256, Deleted: true,
		Modified: stampTime(prov.SavedAt, s.now()), HistoryBytes: int64(len(marker)), HistoryRev: prov.Rev})
	return Result{Key: key, Rev: prov.Rev, SHA256: prov.ContentSHA256, SavedAt: prov.SavedAt, Deleted: true}, nil
}

// Revision summaries in History: provenance, without the document.
type RevisionInfo struct {
	Provenance Provenance
	Deleted    bool
}

// MaxHistory is the most revisions one History call returns.
const MaxHistory = 1000

// History lists the newest revisions of an object, newest first. limit is
// capped at MaxHistory; 0 means 100. It lists the whole history directory but
// reads only the entries it returns.
func (s *Service) History(ctx context.Context, key string, limit int) ([]RevisionInfo, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, MaxHistory)
	infos, err := s.st.List(ctx, histDir(key))
	if err != nil {
		return nil, err
	}
	var revs []int64
	for _, in := range infos {
		if r, ok := revOf(in.Key); ok {
			revs = append(revs, r)
		}
	}
	if len(revs) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	sort.Slice(revs, func(i, j int) bool { return revs[i] > revs[j] })
	revs = revs[:min(limit, len(revs))]
	out := make([]RevisionInfo, 0, len(revs))
	for _, r := range revs {
		o, err := s.Revision(ctx, key, r)
		if err != nil {
			return nil, err
		}
		out = append(out, RevisionInfo{Provenance: o.Provenance, Deleted: o.Deleted})
	}
	return out, nil
}

// List returns the objects at or below prefix, without the server's own area.
func (s *Service) List(ctx context.Context, prefix string) ([]store.Info, error) {
	if prefix != "" {
		if err := checkPrefix(prefix); err != nil {
			return nil, err
		}
	}
	infos, err := s.st.List(ctx, prefix)
	if err != nil {
		return nil, err
	}
	out := infos[:0]
	for _, in := range infos {
		if !InReservedArea(in.Key) {
			out = append(out, in)
		}
	}
	return out, nil
}
