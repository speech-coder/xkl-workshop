package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// Report says what a Reconcile found.
type Report struct {
	Seen       int // names in the store (the server's own area excluded)
	Added      int // in the store, not in the catalog
	Updated    int // in both, but the store's copy had changed
	Removed    int // in the catalog, gone from the store
	Tombstones int // deleted objects found only through their history
	Skipped    int // left alone because a service recorded something newer meanwhile

	// Interrupted: a change was recorded while the scan ran, so the totals were
	// left as they were kept and the catalog asks for another scan.
	Interrupted bool
	Damaged     int // objects whose provenance could not be read; listed with revision 0
	Bytes       int64
	Elapsed     time.Duration
}

// ReconcileOptions tune a Reconcile.
type ReconcileOptions struct {
	// SkipBlobHashes leaves the hash of a new or changed recording unknown
	// instead of reading it. Hashing costs one read of each such file, which is
	// nothing when the catalog is already right and the size of the tree when it
	// is being rebuilt; sync identifies a recording by its hash, so the default
	// is to know it.
	SkipBlobHashes bool
}

// maxHead bounds how much of a document is read to learn its provenance.
const maxHead = 64 << 20

const batch = 500

// Reconcile makes the catalog agree with the store. It is how a dropped file is
// rebuilt (an empty catalog finds everything new) and how a change the catalog
// missed is found.
//
// It lists the store, which costs a stat per name, and reads a document only
// when its size or time differs from what the catalog has, so a catalog that is
// already right costs little. Each difference becomes a change in the feed, so
// consumers see what reconciliation fixed. A write that a service records while
// this runs wins: the scan only replaces an entry it found unchanged since it
// looked.
//
// Total usage is recomputed from the listing, history included.
func (c *Catalog) Reconcile(ctx context.Context, st store.Store, o ReconcileOptions) (Report, error) {
	c.scan.Lock()
	defer c.scan.Unlock()
	start := time.Now()
	var rep Report
	// How many missed changes this scan will account for, and where the sequence
	// stood: anything recorded after this point makes the scan's view of the
	// totals out of date (see the end).
	missed0 := c.missed.Load()

	// What the catalog held BEFORE the store is listed. A service that records a
	// change after this point makes the entry differ from this snapshot, which is
	// how the scan knows its own view of that name is out of date and yields.
	held := map[string]Entry{}
	damaged := map[string]bool{} // entries that cannot be read: treated as absent, repaired or dropped below
	var seq0 uint64
	if err := c.db.View(func(tx *bolt.Tx) error {
		if raw := tx.Bucket(bMeta).Get([]byte("seq")); raw != nil {
			seq0 = binary.BigEndian.Uint64(raw)
		}
		return tx.Bucket(bEntries).ForEach(func(k, v []byte) error {
			var e Entry
			if err := json.Unmarshal(v, &e); err != nil {
				damaged[string(k)] = true
				return nil
			}
			held[string(k)] = e
			return nil
		})
	}); err != nil {
		return rep, err
	}

	infos, err := st.List(ctx, "")
	if err != nil {
		return rep, err
	}

	usage := map[string]int64{}
	present := map[string]bool{}
	newestHistory := map[string]int64{} // object key -> newest revision in its history
	var todo []change.Event
	expect := map[string]Entry{}
	histFix := map[string]int64{} // entries whose history is further on than the catalog has counted

	// First, what the listing says about totals and history; the listing is
	// sorted by name, so a history entry may come before or after its object.
	var heads []store.Info
	for _, in := range infos {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		owner := c.owner(in.Key)
		usage[owner] += in.Size
		rep.Bytes += in.Size

		if obj, rev, ok := historyOf(in.Key); ok {
			newestHistory[obj] = max(newestHistory[obj], rev)
			continue
		}
		if object.InReservedArea(in.Key) {
			continue
		}
		heads = append(heads, in)
	}

	for _, in := range heads {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		rep.Seen++
		present[in.Key] = true
		old, had := held[in.Key]
		if had && !old.Deleted && old.Size == in.Size && old.Modified.Equal(in.ModTime.UTC()) {
			if h := newestHistory[in.Key]; h > old.HistRev {
				histFix[in.Key] = h
			}
			continue
		}
		ev := change.Event{Key: in.Key, Size: in.Size, Modified: in.ModTime, Kind: change.Blob}
		if strings.HasSuffix(strings.ToLower(in.Key), ".json") {
			ev.Kind = change.Object
			ev.HistoryRev = newestHistory[in.Key]
			p, _, err := readHead(ctx, st, in.Key)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return rep, err
				}
				rep.Damaged++ // listed, with no revision, rather than hidden
			} else {
				ev.Rev, ev.SHA256 = p.Rev, p.ContentSHA256
			}
		} else if !o.SkipBlobHashes {
			sum, err := hashOf(ctx, st, in.Key)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return rep, err
				}
				// Gone or unreadable since the listing: leave it unknown.
			}
			ev.SHA256 = sum
		}
		if had {
			rep.Updated++
		} else {
			rep.Added++
		}
		todo = append(todo, ev)
		expect[in.Key] = old
	}

	// Deleted objects have no head: they are known only by their history.
	for obj, rev := range newestHistory {
		if present[obj] {
			continue
		}
		old, had := held[obj]
		if had && old.Deleted && old.Rev >= rev {
			if rev > old.HistRev {
				histFix[obj] = rev
			}
			continue
		}
		p, schema, err := readHistory(ctx, st, obj, rev)
		if err != nil || schema != object.TombstoneSchema {
			continue // a crash left history ahead of a head; the object service heals it on access
		}
		rep.Tombstones++
		todo = append(todo, change.Event{Key: obj, Kind: change.Object, Rev: p.Rev, SHA256: p.ContentSHA256, Deleted: true,
			Modified: tombstoneTime(p.SavedAt), HistoryRev: rev})
		expect[obj] = old
	}

	// In the catalog, gone from the store, and not a tombstone: removed behind
	// our back.
	for k, e := range held {
		if present[k] || e.Deleted {
			continue
		}
		if _, tomb := newestHistory[k]; tomb && e.Kind == change.Object {
			// An object with history and no head is deleted (found above) or has
			// history ahead of its head after a crash, which the object service
			// restores the next time it is touched; either way not removed here.
			continue
		}
		rep.Removed++
		todo = append(todo, change.Event{Key: k, Kind: e.Kind, Rev: e.Rev, SHA256: e.SHA256, Deleted: true, Modified: time.Now()})
		expect[k] = e
	}

	applied := uint64(0)
	for i := 0; i < len(todo); i += batch {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		end := min(i+batch, len(todo))
		if err := c.db.Update(func(tx *bolt.Tx) error {
			for _, ev := range todo[i:end] {
				old := expect[ev.Key]
				ok, err := c.apply(tx, ev, &old)
				if err != nil {
					return err
				}
				if !ok {
					rep.Skipped++
				} else {
					applied++
				}
			}
			return nil
		}); err != nil {
			return rep, err
		}
	}

	// Entries the scan left alone whose history has moved on: record how far the
	// total counts, without calling it a change.
	if len(histFix) > 0 {
		if err := c.db.Update(func(tx *bolt.Tx) error {
			b := tx.Bucket(bEntries)
			for k, h := range histFix {
				raw := b.Get([]byte(k))
				var e Entry
				if raw == nil || json.Unmarshal(raw, &e) != nil || e.HistRev >= h {
					continue
				}
				e.HistRev = h
				out, err := json.Marshal(e)
				if err != nil {
					return err
				}
				if err := b.Put([]byte(k), out); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return rep, err
		}
	}

	// A damaged entry for a name that is no longer in the store has nothing to be
	// repaired from; drop it.
	if len(damaged) > 0 {
		if err := c.db.Update(func(tx *bolt.Tx) error {
			for k := range damaged {
				if !present[k] {
					if err := tx.Bucket(bEntries).Delete([]byte(k)); err != nil {
						return err
					}
				}
			}
			return nil
		}); err != nil {
			return rep, err
		}
	}

	// Usage is replaced by what the listing says it is, but only if nothing was
	// recorded since the scan began: a write that landed after the listing is in
	// the running total and not in the listing, and replacing the total would
	// lose it. If something was, leave the total (it is right: it has been kept
	// as changes arrived) and ask for another scan, which will find it quiet.
	quiet := false
	if err := c.db.Update(func(tx *bolt.Tx) error {
		var now uint64
		if raw := tx.Bucket(bMeta).Get([]byte("seq")); raw != nil {
			now = binary.BigEndian.Uint64(raw)
		}
		if now != seq0+applied {
			return nil
		}
		quiet = true
		b := tx.Bucket(bUsage)
		var stale [][]byte
		if err := b.ForEach(func(k, _ []byte) error {
			if _, ok := usage[strings.TrimPrefix(string(k), "o:")]; !ok {
				stale = append(stale, append([]byte(nil), k...))
			}
			return nil
		}); err != nil {
			return err
		}
		for _, k := range stale {
			if err := b.Delete(k); err != nil {
				return err
			}
		}
		for owner, n := range usage {
			if err := b.Put(usageKey(owner), u64(uint64(n))); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return rep, err
	}
	if quiet {
		// Accounts for the failures there were when the scan began, not for any
		// that arrived while it ran.
		c.repaired.Store(max(c.repaired.Load(), missed0))
	} else {
		rep.Interrupted = true
		c.missed.Add(1) // asks for another scan
	}
	rep.Elapsed = time.Since(start)
	return rep, nil
}

// tombstoneTime is when an object was deleted, from the marker's own record, so
// a rebuilt catalog dates the deletion as the service that made it did.
func tombstoneTime(saved string) time.Time {
	if t, err := time.Parse(time.RFC3339, saved); err == nil {
		return t
	}
	return time.Now()
}

// historyOf recognises a history entry's key, <dir>/.xkl/history/<name>/<rev>.json,
// and returns the key of the object it belongs to and its revision.
func historyOf(key string) (obj string, rev int64, ok bool) {
	i := strings.LastIndex(key, "/"+object.ReservedDir+"/history/")
	if i < 0 && !strings.HasPrefix(key, object.ReservedDir+"/history/") {
		return "", 0, false
	}
	dir, rest := "", key
	if i >= 0 {
		dir, rest = key[:i+1], key[i+1:]
	}
	rest = strings.TrimPrefix(rest, object.ReservedDir+"/history/")
	name, file, found := strings.Cut(rest, "/")
	if !found || name == "" || strings.Contains(file, "/") {
		return "", 0, false
	}
	var n int64
	if _, err := fmt.Sscanf(strings.TrimSuffix(file, ".json"), "%016d", &n); err != nil || n < 1 || !strings.HasSuffix(file, ".json") {
		return "", 0, false
	}
	return dir + name, n, true
}

func hashOf(ctx context.Context, st store.Store, key string) (string, error) {
	rc, _, err := st.Get(ctx, key)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	h := sha256.New()
	if _, err := io.Copy(h, &ctxReader{ctx, rc}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func readHead(ctx context.Context, st store.Store, key string) (object.Provenance, string, error) {
	rc, _, err := st.Get(ctx, key)
	if err != nil {
		return object.Provenance{}, "", err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxHead+1))
	if err != nil {
		return object.Provenance{}, "", err
	}
	if len(b) > maxHead {
		return object.Provenance{}, "", fmt.Errorf("%s is larger than any document", key)
	}
	return object.ReadProvenance(b)
}

func readHistory(ctx context.Context, st store.Store, obj string, rev int64) (object.Provenance, string, error) {
	dir, name := "", obj
	if i := strings.LastIndexByte(obj, '/'); i >= 0 {
		dir, name = obj[:i+1], obj[i+1:]
	}
	return readHead(ctx, st, fmt.Sprintf("%s%s/history/%s/%016d.json", dir, object.ReservedDir, name, rev))
}

// Repair is the catalog looking after itself: every interval it checks whether a
// change was missed (a Record that could not write) and, if so, reconciles. A
// healthy catalog costs nothing, not even a listing. It runs until ctx ends.
func (c *Catalog) Repair(ctx context.Context, st store.Store, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !c.Stale() {
				continue
			}
			rep, err := c.Reconcile(ctx, st, ReconcileOptions{})
			if err != nil {
				if ctx.Err() == nil {
					c.log.Error("catalog: repair failed", "err", err)
				}
				continue
			}
			c.log.Warn("catalog: repaired after a missed change", "added", rep.Added, "updated", rep.Updated, "removed", rep.Removed, "tombstones", rep.Tombstones)
		}
	}
}
