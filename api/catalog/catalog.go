// Package catalog is the gateway's record of what is in the store: a small
// bbolt file listing every object and recording with its revision, hash, size
// and time, and a change feed that says what changed since a point.
//
// Design 04 (G8), and the second leg of W35: the catalog is DERIVED. The store
// is the truth; this file can be deleted and rebuilt by Reconcile, which is also
// what closes any gap left by a change this file missed. Nothing here may be
// the only place something is written down.
//
// It exists for three reasons: a listing that does not read every object, a
// feed for sync (design 05) to ask "what changed since N" instead of comparing
// whole trees, and the total each user holds, which a quota needs.
package catalog

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/speech-coder/xkl-workshop/api/change"
)

var (
	// ErrEpochChanged: the caller's cursor belongs to an earlier life of this
	// catalog (the file was dropped and rebuilt), so its sequence numbers mean
	// nothing now. The caller must start again from the beginning.
	ErrEpochChanged = errors.New("the catalog was rebuilt; start again from the beginning")
)

// Entry is what the catalog knows of one name.
type Entry struct {
	Key      string      `json:"key"`
	Kind     change.Kind `json:"kind"`
	Rev      int64       `json:"rev,omitempty"` // objects only
	SHA256   string      `json:"sha256,omitempty"`
	Size     int64       `json:"size"`
	Modified time.Time   `json:"modified"`
	Deleted  bool        `json:"deleted,omitempty"` // a tombstone: the name no longer holds content
	Seq      uint64      `json:"seq"`               // of the change that made it so

	// HistRev is the newest revision whose history entry is in the owner's
	// total, so that an entry is counted once however often it is reported.
	HistRev int64 `json:"hist_rev,omitempty"`
}

// Options configure a Catalog.
type Options struct {
	// Owner says whose a key is: the prefix that is the root of the user who
	// holds it, with its trailing slash, or "" for a key that is nobody's in
	// particular (the desktop's single tree, the operator's own). It decides
	// which feed a change appears in and whose total it counts toward. Default
	// UserOwner.
	Owner func(key string) string

	// Limit says how many bytes the owner may hold, history included; 0 or less
	// means no limit. Nil means no limits at all. It is read at each write, so an
	// operator who lowers it stops growth at once, and deletions are never refused.
	Limit func(owner string) int64

	// Log receives what could not be recorded. Default slog.Default().
	Log *slog.Logger
}

// UserOwner is the layout of design 02: users/<id>/ is a user's root.
func UserOwner(key string) string {
	rest, ok := strings.CutPrefix(key, "users/")
	if !ok {
		return ""
	}
	id, _, ok := strings.Cut(rest, "/")
	if !ok || id == "" {
		return ""
	}
	return "users/" + id + "/"
}

// SingleOwner puts every key under one owner, "": the desktop, where the store
// is one person's tree and its root is the store itself.
func SingleOwner(string) string { return "" }

// Catalog is the open file. It is safe for concurrent use.
type Catalog struct {
	db    *bolt.DB
	owner func(string) string
	limit func(string) int64
	log   *slog.Logger
	epoch string
	q     quota

	// A change is missed when a Record cannot write. The catalog is stale while
	// more have been missed than a completed scan has accounted for; a scan
	// accounts for those missed before it began, so one that a failure overlaps
	// leaves the catalog stale rather than erasing the signal.
	missed   atomic.Int64
	repaired atomic.Int64

	scan sync.Mutex // one Reconcile at a time
}

var (
	bEntries = []byte("entries") // key -> Entry (JSON)
	bChanges = []byte("changes") // owner 0x00 seq(8) -> key; the latest change of each key only
	bUsage   = []byte("usage")   // owner -> bytes held (8)
	bMeta    = []byte("meta")    // "seq" -> last sequence number; "epoch" -> this file's identity
)

// Open opens the file at path, creating it if need be. bbolt takes an exclusive
// lock on it, so a second process opening the same file waits and then fails,
// which is the single-instance rule of W35 enforced mechanically.
func Open(path string, o Options) (*Catalog, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	c := &Catalog{db: db, owner: o.Owner, limit: o.Limit, log: o.Log}
	if c.owner == nil {
		c.owner = UserOwner
	}
	if c.log == nil {
		c.log = slog.Default()
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, b := range [][]byte{bEntries, bChanges, bUsage, bMeta} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return err
			}
		}
		m := tx.Bucket(bMeta)
		if e := m.Get([]byte("epoch")); e != nil {
			c.epoch = string(e)
			return nil
		}
		var id [8]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		c.epoch = hex.EncodeToString(id[:])
		return m.Put([]byte("epoch"), []byte(c.epoch))
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("catalog: %w", err)
	}
	return c, nil
}

// Close closes the file.
func (c *Catalog) Close() error { return c.db.Close() }

// Epoch identifies this life of the catalog. It is made when the file is
// created, so a dropped and rebuilt catalog has a new one, and a consumer of the
// feed that remembers the epoch alongside its cursor can tell.
func (c *Catalog) Epoch() string { return c.epoch }

// Stale reports whether a change has been missed since the last Reconcile.
func (c *Catalog) Stale() bool { return c.missed.Load() > c.repaired.Load() }

func u64(n uint64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], n)
	return b[:]
}

func i64(b []byte) int64 {
	if len(b) != 8 {
		return 0
	}
	return int64(binary.BigEndian.Uint64(b))
}

func changeKey(owner string, seq uint64) []byte {
	return append(append([]byte(owner), 0), u64(seq)...)
}

// Record is the change.Recorder: it notes a change made by a service. It never
// fails the change; if it cannot write, it says so in the log, marks itself
// stale, and leaves Reconcile to close the gap.
func (c *Catalog) Record(_ context.Context, e change.Event) {
	err := c.db.Update(func(tx *bolt.Tx) error {
		_, err := c.apply(tx, e, nil)
		return err
	})
	if err != nil {
		c.missed.Add(1)
		c.log.Error("catalog: could not record a change; it will be found by the next reconcile", "key", e.Key, "err", err)
	}
}

// apply writes one change inside tx. If expect is not nil it is the entry the
// caller saw before deciding to write (nil pointer inside means "none"): when
// the entry has changed since, a service recorded something newer and the
// caller's view is stale, so nothing is written and false is returned.
func (c *Catalog) apply(tx *bolt.Tx, e change.Event, expect *Entry) (bool, error) {
	entries, changes, meta := tx.Bucket(bEntries), tx.Bucket(bChanges), tx.Bucket(bMeta)
	owner := c.owner(e.Key)

	var old Entry
	var had bool
	if raw := entries.Get([]byte(e.Key)); raw != nil {
		// An entry that cannot be read is no entry: the catalog is derived, so it
		// is replaced rather than allowed to stop everything. Whatever feed
		// position it had is left behind and ignored (see Changes).
		if err := json.Unmarshal(raw, &old); err == nil {
			had = true
		} else {
			old = Entry{}
		}
	}
	if expect != nil && (had != (expect.Seq != 0) || old.Seq != expect.Seq) {
		return false, nil
	}

	seq := uint64(0)
	if raw := meta.Get([]byte("seq")); raw != nil {
		seq = binary.BigEndian.Uint64(raw)
	}
	seq++
	if err := meta.Put([]byte("seq"), u64(seq)); err != nil {
		return false, err
	}

	ent := Entry{Key: e.Key, Kind: e.Kind, Rev: e.Rev, SHA256: e.SHA256, Size: e.Size, Modified: e.Modified.UTC(), Deleted: e.Deleted, Seq: seq, HistRev: old.HistRev}
	histAdd := e.HistoryBytes
	if e.HistoryRev > 0 {
		if e.HistoryRev <= old.HistRev {
			histAdd = 0 // already in the total
		} else {
			ent.HistRev = e.HistoryRev
		}
	}
	if ent.Deleted {
		ent.Size = 0
	}
	raw, err := json.Marshal(ent)
	if err != nil {
		return false, err
	}
	if err := entries.Put([]byte(e.Key), raw); err != nil {
		return false, err
	}
	// The feed holds the latest change of each name, so it stays as small as the
	// tree and a consumer reads each name once, in its newest state.
	if had {
		if err := changes.Delete(changeKey(owner, old.Seq)); err != nil {
			return false, err
		}
	}
	if err := changes.Put(changeKey(owner, seq), []byte(e.Key)); err != nil {
		return false, err
	}

	held := int64(0)
	if had && !old.Deleted {
		held = old.Size
	}
	delta := ent.Size - held + histAdd
	if delta != 0 {
		if err := addUsage(tx, owner, delta); err != nil {
			return false, err
		}
	}
	return true, nil
}

// usageKey is the owner under a prefix, because bbolt will not hold an empty
// key and the single-tree owner is "".
func usageKey(owner string) []byte { return []byte("o:" + owner) }

func addUsage(tx *bolt.Tx, owner string, delta int64) error {
	b := tx.Bucket(bUsage)
	n := i64(b.Get(usageKey(owner))) + delta
	if n < 0 {
		n = 0 // never below nothing, whatever order things were noted in
	}
	return b.Put(usageKey(owner), u64(uint64(n)))
}

// Missed notes that a change was made to the store which this catalog was not
// told of and cannot be told of now. It is stale until a scan has looked.
func (c *Catalog) Missed() { c.missed.Add(1) }

// Get returns the entry for a key, deleted or not.
func (c *Catalog) Get(key string) (Entry, bool, error) {
	var e Entry
	var ok bool
	err := c.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bEntries).Get([]byte(key))
		if raw == nil {
			return nil
		}
		ok = true
		return json.Unmarshal(raw, &e)
	})
	return e, ok, err
}

// Usage is the bytes a user holds under root, history included. It is kept as
// changes arrive and reset to the truth by Reconcile, so it is exact when the
// catalog is idle and may drift by what was in flight when it is not.
func (c *Catalog) Usage(root string) (int64, error) {
	var n int64
	err := c.db.View(func(tx *bolt.Tx) error {
		n = i64(tx.Bucket(bUsage).Get(usageKey(root)))
		return nil
	})
	return n, err
}

// Seq is the sequence number of the latest change.
func (c *Catalog) Seq() (uint64, error) {
	var n uint64
	err := c.db.View(func(tx *bolt.Tx) error {
		if raw := tx.Bucket(bMeta).Get([]byte("seq")); raw != nil {
			n = binary.BigEndian.Uint64(raw)
		}
		return nil
	})
	return n, err
}

// List returns the live entries at or below prefix, in key order, up to limit,
// starting after the key after. A prefix is whole-segment ("corpora/a" matches
// "corpora/a/x" and not "corpora/ab/x"); empty means everything. next is the
// key to pass as after for the following page, or "" when there is none.
func (c *Catalog) List(prefix, after string, limit int) (out []Entry, next string, err error) {
	if limit <= 0 {
		limit = 1000
	}
	dir := ""
	if prefix != "" {
		dir = strings.TrimSuffix(prefix, "/") + "/"
	}
	err = c.db.View(func(tx *bolt.Tx) error {
		cur := tx.Bucket(bEntries).Cursor()
		// Start at the prefix, or just past the cursor if that is later; a cursor
		// before the prefix must not take the scan outside it.
		start := []byte(dir)
		if after != "" && after >= dir {
			start = append([]byte(after), 0)
		}
		for k, v := cur.Seek(start); k != nil && strings.HasPrefix(string(k), dir); k, v = cur.Next() {
			var e Entry
			if err := json.Unmarshal(v, &e); err != nil {
				continue // damaged; Reconcile repairs it
			}
			if e.Deleted {
				continue
			}
			if len(out) == limit {
				next = out[len(out)-1].Key
				return nil
			}
			out = append(out, e)
		}
		return nil
	})
	return out, next, err
}

// Changes returns the entries that changed after sequence number since, oldest
// first, up to limit, for the user whose root is root ("" for the single tree).
// Each name appears once, in its newest state, so a deletion arrives as an
// entry with Deleted set. cursor is the sequence number to pass as since next
// time; more says the page was full.
//
// epoch is the Epoch the caller's since belongs to, or "" if it has none (it is
// starting). A different epoch is ErrEpochChanged.
func (c *Catalog) Changes(root, epoch string, since uint64, limit int) (out []Entry, cursor uint64, more bool, err error) {
	if epoch != "" && epoch != c.epoch {
		return nil, 0, false, ErrEpochChanged
	}
	if limit <= 0 {
		limit = 1000
	}
	cursor = since
	if since == math.MaxUint64 {
		return nil, cursor, false, nil // nothing is after the last number (and since+1 would wrap)
	}
	err = c.db.View(func(tx *bolt.Tx) error {
		entries := tx.Bucket(bEntries)
		cur := tx.Bucket(bChanges).Cursor()
		prefix := append([]byte(root), 0)
		for k, v := cur.Seek(changeKey(root, since+1)); k != nil && strings.HasPrefix(string(k), string(prefix)); k, v = cur.Next() {
			if len(out) == limit {
				more = true
				return nil
			}
			raw := entries.Get(v)
			if raw == nil {
				continue // cannot happen: the two buckets change together
			}
			var e Entry
			if err := json.Unmarshal(raw, &e); err != nil {
				continue // damaged; Reconcile repairs it
			}
			// A position the entry has since left (it changed again, or it was
			// replaced after damage) is not a change: the entry appears once, at
			// its newest.
			if e.Seq != binary.BigEndian.Uint64(k[len(k)-8:]) {
				continue
			}
			out = append(out, e)
			cursor = e.Seq
		}
		return nil
	})
	return out, cursor, more, err
}
