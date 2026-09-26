package keylock

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTryLockTakesAFreeKeyAndRefusesAHeldOne(t *testing.T) {
	l := New()
	rel, ok := l.TryLock("a")
	if !ok {
		t.Fatal("a free key was refused")
	}
	if _, ok := l.TryLock("a"); ok {
		t.Fatal("a held key was given out twice")
	}
	if other, ok := l.TryLock("b"); !ok {
		t.Fatal("another key was blocked")
	} else {
		other()
	}
	rel()
	again, ok := l.TryLock("a")
	if !ok {
		t.Fatal("a released key was refused")
	}
	again()
	if l.Idle() != 0 {
		t.Errorf("%d idle keys still tracked", l.Idle())
	}
}

func TestARefusedTryLockLeavesNothingBehind(t *testing.T) {
	l := New()
	rel, _ := l.TryLock("a")
	for i := 0; i < 100; i++ {
		l.TryLock("a")
	}
	rel()
	if l.Idle() != 0 {
		t.Errorf("%d keys tracked after the only holder left", l.Idle())
	}
}

func TestLockAndTryLockExcludeEachOther(t *testing.T) {
	l := New()
	un, err := l.Lock(context.Background(), "k")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.TryLock("k"); ok {
		t.Error("TryLock got a key Lock holds")
	}
	un()
	rel, ok := l.TryLock("k")
	if !ok {
		t.Fatal("not free after Lock released")
	}
	c, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := l.Lock(c, "k"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Lock waited out a TryLock holder: %v", err)
	}
	rel()
	if l.Idle() != 0 {
		t.Errorf("%d idle", l.Idle())
	}
}

func TestOnlyOneTryLockWinsAtATime(t *testing.T) {
	l := New()
	var inside, max, wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rel, ok := l.TryLock("k")
			if !ok {
				return
			}
			wins.Add(1)
			n := inside.Add(1)
			for {
				m := max.Load()
				if n <= m || max.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			inside.Add(-1)
			rel()
		}()
	}
	wg.Wait()
	if max.Load() != 1 || wins.Load() == 0 {
		t.Errorf("%d inside at once, %d wins", max.Load(), wins.Load())
	}
}
