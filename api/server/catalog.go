package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/object"
)

// The catalog routes (design 04, G8).
//
//	GET /api/store/list?prefix=&after=&limit=      objects, in key order, paged by a cursor
//	GET /api/store/changes?since=&epoch=&limit=    what changed after a point, for sync
//	GET /api/store/usage                           the bytes the caller holds, history included
//
// They read the catalog, a derived index of the store (W35), so a listing does
// not touch the store at all.

// item is one name as a client sees it. The key is relative to the caller's root.
type item struct {
	Key      string    `json:"key"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Rev      int64     `json:"rev,omitempty"`
	SHA256   string    `json:"sha256,omitempty"`
}

func (c call) rel(key string) string { return strings.TrimPrefix(key, c.root) }

func (c call) limit(max int) (int, bool) {
	v := c.r.URL.Query().Get("limit")
	if v == "" {
		return max, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		bad(c, "limit must be a positive number")
		return 0, false
	}
	return min(n, max), true
}

func (a *ObjectAPI) listCatalog(c call) {
	q := c.r.URL.Query()
	prefix := q.Get("prefix")
	if prefix != "" {
		if err := object.CheckPrefix(c.root + strings.TrimSuffix(prefix, "/")); err != nil {
			a.fail(c, err)
			return
		}
	}
	limit, ok := c.limit(a.max)
	if !ok {
		return
	}
	after := q.Get("after")
	if after != "" {
		after = c.root + after
	}
	es, next, err := a.cat.List(c.root+strings.TrimSuffix(prefix, "/"), after, limit)
	if err != nil {
		a.fail(c, err)
		return
	}
	out := make([]item, 0, len(es))
	for _, e := range es {
		out = append(out, item{Key: c.rel(e.Key), Kind: string(e.Kind), Size: e.Size, Modified: e.Modified, Rev: e.Rev, SHA256: e.SHA256})
	}
	if next != "" {
		next = c.rel(next)
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"objects": out, "next": next, "truncated": next != ""})
}

func (a *ObjectAPI) changes(c call) {
	q := c.r.URL.Query()
	var since uint64
	if v := q.Get("since"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			bad(c, "since must be a sequence number")
			return
		}
		since = n
	}
	limit, ok := c.limit(a.max)
	if !ok {
		return
	}
	es, cursor, more, err := a.cat.Changes(c.root, q.Get("epoch"), since, limit)
	if err != nil {
		a.fail(c, err)
		return
	}
	type change struct {
		Seq     uint64 `json:"seq"`
		Deleted bool   `json:"deleted"`
		item
	}
	out := make([]change, 0, len(es))
	for _, e := range es {
		out = append(out, change{Seq: e.Seq, Deleted: e.Deleted, item: item{Key: c.rel(e.Key), Kind: string(e.Kind), Size: e.Size, Modified: e.Modified, Rev: e.Rev, SHA256: e.SHA256}})
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"epoch": a.cat.Epoch(), "changes": out, "cursor": cursor, "more": more})
}

func (a *ObjectAPI) usage(c call) {
	n, err := a.cat.Usage(c.root)
	if err != nil {
		a.fail(c, err)
		return
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"bytes": n})
}
