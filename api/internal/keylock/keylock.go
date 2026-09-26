// Package keylock serialises work per key, in process.
package keylock

import (
	"context"
	"sync"
)

// Lock serialises work per key. The orchestrator runs as one instance
// (design 04), so an in-process lock is the whole concurrency story; nothing
// here depends on conditional writes or versioning in the store.
//
// A waiter gives up when its context ends, so a stuck writer cannot pile up
// requests that can never succeed.
type Lock struct {
	mu sync.Mutex
	m  map[string]*slot
}

type slot struct {
	ch   chan struct{} // holds one token when free
	refs int
}

// New returns an empty Lock.
func New() *Lock { return &Lock{m: map[string]*slot{}} }

// Lock waits for key and returns the function that releases it.
func (k *Lock) Lock(ctx context.Context, key string) (func(), error) {
	k.mu.Lock()
	s := k.m[key]
	if s == nil {
		s = &slot{ch: make(chan struct{}, 1)}
		s.ch <- struct{}{}
		k.m[key] = s
	}
	s.refs++
	k.mu.Unlock()

	release := func() {
		k.mu.Lock()
		s.refs--
		if s.refs == 0 {
			delete(k.m, key) // an idle key costs nothing
		}
		k.mu.Unlock()
	}
	select {
	case <-s.ch:
		return func() { s.ch <- struct{}{}; release() }, nil
	case <-ctx.Done():
		release()
		return nil, ctx.Err()
	}
}

// TryLock takes key if it is free and says so; it never waits. It is for work
// that is long and that a second caller should be told about rather than queued
// behind, such as an upload of the same object.
func (k *Lock) TryLock(key string) (release func(), ok bool) {
	k.mu.Lock()
	s := k.m[key]
	if s == nil {
		s = &slot{ch: make(chan struct{}, 1)}
		s.ch <- struct{}{}
		k.m[key] = s
	}
	select {
	case <-s.ch:
		s.refs++
		k.mu.Unlock()
		return func() {
			s.ch <- struct{}{}
			k.mu.Lock()
			s.refs--
			if s.refs == 0 {
				delete(k.m, key)
			}
			k.mu.Unlock()
		}, true
	default:
		if s.refs == 0 {
			delete(k.m, key)
		}
		k.mu.Unlock()
		return nil, false
	}
}

// Idle reports how many keys are tracked; zero when nothing is held or waited
// for. For tests.
func (k *Lock) Idle() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.m)
}
