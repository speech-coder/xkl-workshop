package change

import (
	"errors"
	"fmt"
)

// ErrQuotaExceeded: the write would take the user past what they may store.
var ErrQuotaExceeded = errors.New("storage quota exceeded")

// QuotaError says by how much. It satisfies errors.Is(err, ErrQuotaExceeded).
type QuotaError struct {
	Limit  int64 // what the user may hold
	Used   int64 // what they hold, and what is being written for them right now
	Wanted int64 // what this write needed
}

func (e *QuotaError) Error() string {
	return fmt.Sprintf("%s: %d of %d bytes held, %d more wanted", ErrQuotaExceeded, e.Used, e.Limit, e.Wanted)
}

func (e *QuotaError) Is(target error) bool { return target == ErrQuotaExceeded }

// Quota hands out reservations against what a user may store.
//
// A check followed by a write is not enough: two uploads that each fit would
// both pass the check and together not fit. So a writer reserves the bytes it is
// about to add, before it writes them, and the reservation counts against every
// other writer for the same user until the change has been recorded and the
// reservation released.
type Quota interface {
	// Begin opens a reservation for whoever holds key. The caller must Release it.
	Begin(key string) Reservation
}

// Reservation is bytes held back for one write in progress.
type Reservation interface {
	// Add reserves n more bytes, or fails with a *QuotaError and reserves
	// nothing. A writer that streams adds as it goes, so an upload that will not
	// fit is stopped when it crosses the line, not after it has been stored.
	Add(n int64) error

	// Release gives back everything reserved. It is called after the change has
	// been recorded, so the bytes are never counted by neither the reservation
	// nor the total: for a moment they are counted by both, which errs toward
	// refusing, never toward overshooting.
	Release()
}
