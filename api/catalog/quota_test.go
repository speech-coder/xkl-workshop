package catalog

import (
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/change"
)

func openLimited(t *testing.T, limit func(string) int64) *Catalog {
	t.Helper()
	c, err := Open(filepath.Join(t.TempDir(), "c.db"), Options{Limit: limit, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func fixed(n int64) func(string) int64 { return func(string) int64 { return n } }

func TestAReservationFitsOrIsRefusedWithTheNumbers(t *testing.T) {
	c := openLimited(t, fixed(1000))
	r := c.Begin("users/a/x.json")
	defer r.Release()
	if err := r.Add(600); err != nil {
		t.Fatal(err)
	}
	if err := r.Add(400); err != nil {
		t.Errorf("exactly the limit: %v", err)
	}
	err := r.Add(1)
	var qe *change.QuotaError
	if !errors.Is(err, change.ErrQuotaExceeded) || !errors.As(err, &qe) || qe.Limit != 1000 || qe.Used != 1000 || qe.Wanted != 1 {
		t.Errorf("%v", err)
	}
	if err := r.Add(0); err != nil {
		t.Errorf("nothing is always allowed: %v", err)
	}
}

func TestReservationsOfOneOwnerCountAgainstEachOther(t *testing.T) {
	c := openLimited(t, fixed(1000))
	a, b := c.Begin("users/a/x"), c.Begin("users/a/y")
	defer a.Release()
	defer b.Release()
	if err := a.Add(700); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(400); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("two writers each within the limit and not together: %v", err)
	}
	if err := b.Add(300); err != nil {
		t.Errorf("%v", err)
	}
	// A refusal reserves nothing.
	a.Release()
	if err := b.Add(701); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
	if err := b.Add(700); err != nil {
		t.Errorf("released bytes were not given back: %v", err)
	}
}

func TestReservationsCountWithWhatIsAlreadyStored(t *testing.T) {
	c := openLimited(t, fixed(1000))
	c.Record(ctx, change.Event{Key: "users/a/x.wav", Kind: change.Blob, Size: 800, Modified: t0})
	r := c.Begin("users/a/y.wav")
	defer r.Release()
	if err := r.Add(201); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
	if err := r.Add(200); err != nil {
		t.Errorf("%v", err)
	}
	// Deleting gives it back.
	c.Record(ctx, change.Event{Key: "users/a/x.wav", Kind: change.Blob, Deleted: true})
	if err := r.Add(800); err != nil {
		t.Errorf("space freed by a deletion was not available: %v", err)
	}
}

func TestOwnersHaveSeparateAllowances(t *testing.T) {
	c := openLimited(t, func(owner string) int64 {
		if owner == "users/small/" {
			return 100
		}
		return 1000
	})
	small, big, other := c.Begin("users/small/x"), c.Begin("users/big/x"), c.Begin("users/small/y")
	defer small.Release()
	defer big.Release()
	defer other.Release()
	if err := small.Add(101); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
	if err := big.Add(900); err != nil {
		t.Errorf("another user's limit applied: %v", err)
	}
	if err := other.Add(100); err != nil {
		t.Errorf("%v", err)
	}
	if err := big.Add(101); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
}

func TestNoLimitMeansNoLimit(t *testing.T) {
	for name, limit := range map[string]func(string) int64{"nil": nil, "zero": fixed(0), "negative": fixed(-5)} {
		c := openLimited(t, limit)
		r := c.Begin("users/a/x")
		if err := r.Add(1 << 50); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		r.Release()
	}
}

func TestExactlyAsManyFitAsTheLimitAllows(t *testing.T) {
	c := openLimited(t, fixed(500))
	var ok, refused atomic.Int32
	var wg sync.WaitGroup
	held := make(chan change.Reservation, 200)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := c.Begin("users/a/x")
			if err := r.Add(10); err != nil {
				refused.Add(1)
				r.Release()
				return
			}
			ok.Add(1)
			held <- r
		}()
	}
	wg.Wait()
	close(held)
	if ok.Load() != 50 || refused.Load() != 50 {
		t.Errorf("%d reserved and %d refused; a limit of 500 holds exactly 50 of 10", ok.Load(), refused.Load())
	}
	for r := range held {
		r.Release()
	}
	// All given back.
	r := c.Begin("users/a/x")
	defer r.Release()
	if err := r.Add(500); err != nil {
		t.Errorf("reservations leaked: %v", err)
	}
}

func TestReleasingTwiceOrNeverUsingIsHarmless(t *testing.T) {
	c := openLimited(t, fixed(100))
	r := c.Begin("users/a/x")
	r.Release() // nothing held
	if err := r.Add(60); err != nil {
		t.Fatal(err)
	}
	r.Release()
	r.Release()
	other := c.Begin("users/a/y")
	defer other.Release()
	if err := other.Add(100); err != nil {
		t.Errorf("a double release gave back more than was held: %v", err)
	}
	if err := other.Add(1); !errors.Is(err, change.ErrQuotaExceeded) {
		t.Errorf("%v", err)
	}
}
