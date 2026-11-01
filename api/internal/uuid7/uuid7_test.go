package uuid7

import (
	"regexp"
	"sort"
	"testing"
	"time"
)

var v7 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func fixed(t time.Time) *Source {
	return &Source{Now: func() time.Time { return t }, Rand: func(b []byte) {
		for i := range b {
			b[i] = byte(i*37 + 11)
		}
	}}
}

func TestShape(t *testing.T) {
	id := New()
	if !v7.MatchString(id) {
		t.Fatalf("%q is not a UUIDv7", id)
	}
}

func TestTimeIsInTheFirst48Bits(t *testing.T) {
	at := time.UnixMilli(0x0190a1c25b3e)
	id := fixed(at).New()
	if id[:13] != "0190a1c2-5b3e" {
		t.Fatalf("%s: the first 48 bits are not the millisecond %x", id, at.UnixMilli())
	}
}

func TestSortsInTheOrderMade(t *testing.T) {
	// the same millisecond, 5000 times (more than the 12 bits can count), and then the clock stepping back
	now := time.UnixMilli(1_700_000_000_000)
	s := fixed(now)
	var ids []string
	for range 5000 {
		ids = append(ids, s.New())
	}
	s.Now = func() time.Time { return now.Add(-time.Hour) }
	for range 10 {
		ids = append(ids, s.New())
	}
	if !sort.StringsAreSorted(ids) {
		t.Fatal("ids made later sort before ids made earlier")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || !v7.MatchString(id) {
			t.Fatalf("%q repeated or not a UUIDv7", id)
		}
		seen[id] = true
	}
}

func TestLaterMillisecondsSortLater(t *testing.T) {
	s := fixed(time.UnixMilli(1000))
	a := s.New()
	s.Now = func() time.Time { return time.UnixMilli(1001) }
	b := s.New()
	if a >= b {
		t.Fatalf("%s should sort before %s", a, b)
	}
}
