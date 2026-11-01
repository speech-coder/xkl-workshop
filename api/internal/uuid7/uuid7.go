// Package uuid7 makes UUIDv7 identifiers (RFC 9562): 48 bits of Unix time in milliseconds, so ids sort by creation
// time (W8), then random bits. A Source is monotonic: two ids made in the same millisecond, or after the clock
// stepped back, still sort in the order they were made, which a bare timestamp-and-random id does not guarantee.
package uuid7

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"sync"
	"time"
)

// Source makes ids. The zero value is usable and uses the real clock and crypto/rand.
type Source struct {
	// Now is the clock; nil is time.Now. A test sets it.
	Now func() time.Time
	// Rand fills b with random bytes; nil is crypto/rand. A test sets it.
	Rand func(b []byte)

	mu      sync.Mutex
	lastMs  int64
	counter uint16 // the 12 bits after the version, counting up inside one millisecond
}

// New is an id from a shared Source.
func New() string { return shared.New() }

var shared Source

// New returns the next id.
func (s *Source) New() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	ms := now().UnixMilli()
	switch {
	case ms > s.lastMs:
		s.lastMs = ms
		s.counter = s.random12()
	default:
		// the same millisecond, or the clock went back: stay on the last one and count up, so order holds
		s.counter++
		if s.counter > 0xfff {
			s.lastMs++
			s.counter = 0
		}
	}
	var b [16]byte
	binary.BigEndian.PutUint64(b[0:8], uint64(s.lastMs)<<16) // 48 bits of time in the top, version below
	binary.BigEndian.PutUint16(b[6:8], 0x7000|s.counter)
	s.fill(b[8:])
	b[8] = b[8]&0x3f | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (s *Source) fill(b []byte) {
	if s.Rand != nil {
		s.Rand(b)
		return
	}
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on a working system; an id made of nothing would be worse than a stop
	}
}

// random12 is a starting counter with the top bit clear, so there is room to count up in one millisecond.
func (s *Source) random12() uint16 {
	var b [2]byte
	s.fill(b[:])
	return (binary.BigEndian.Uint16(b[:])) & 0x7ff
}
