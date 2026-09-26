package catalog

import (
	"sync"

	"github.com/speech-coder/xkl-workshop/api/change"
)

// quota tracks bytes reserved by writes in progress, per owner. It is held in
// memory: a reservation lives only as long as one request.
type quota struct {
	mu       sync.Mutex
	inflight map[string]int64
}

// Begin opens a reservation for the owner of key. It is the change.Quota the
// object and blob services are given. With no limit configured for the owner
// every Add succeeds and nothing is held.
func (c *Catalog) Begin(key string) change.Reservation {
	return &reservation{c: c, owner: c.owner(key)}
}

type reservation struct {
	c     *Catalog
	owner string
	held  int64
}

func (r *reservation) Add(n int64) error {
	if n <= 0 {
		return nil
	}
	c := r.c
	limit := int64(0)
	if c.limit != nil {
		limit = c.limit(r.owner)
	}
	if limit <= 0 {
		return nil // unlimited
	}
	c.q.mu.Lock()
	defer c.q.mu.Unlock()
	used, err := c.Usage(r.owner)
	if err != nil {
		return err
	}
	used += c.q.inflight[r.owner]
	if used+n > limit {
		return &change.QuotaError{Limit: limit, Used: used, Wanted: n}
	}
	if c.q.inflight == nil {
		c.q.inflight = map[string]int64{}
	}
	c.q.inflight[r.owner] += n
	r.held += n
	return nil
}

func (r *reservation) Release() {
	if r.held == 0 {
		return
	}
	c := r.c
	c.q.mu.Lock()
	defer c.q.mu.Unlock()
	c.q.inflight[r.owner] -= r.held
	if c.q.inflight[r.owner] <= 0 {
		delete(c.q.inflight, r.owner)
	}
	r.held = 0
}
