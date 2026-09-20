package canonical

import (
	"errors"
	"strings"
	"testing"
)

// Found by the independent review of PR #8.

func TestSetKeysAreHeldToTheRulesOfInputKeys(t *testing.T) {
	for name, keys := range map[string][]string{
		"one invalid key": {"\xff"},
		"two invalid keys that would both become U+FFFD": {"\xff", "\xfe"},
		"an invalid key and U+FFFD":                      {"\xff", "�"},
		"an encoded surrogate":                           {"\xed\xa0\x80"},
	} {
		var set []Member
		for _, k := range keys {
			set = append(set, Member{Key: k, Value: []byte("1")})
		}
		_, err := Canonicalize([]byte(`{}`), Options{Set: set})
		if !errors.Is(err, ErrInvalidString) {
			t.Errorf("%s: %v, want ErrInvalidString", name, err)
		}
	}
}

func TestAnErrorInASetValueDoesNotPointIntoTheDocument(t *testing.T) {
	doc := "{" + strings.Repeat("\n", 10) + `"a":1}`
	_, err := Canonicalize([]byte(doc), Options{Set: []Member{{Key: "x", Value: []byte(`{"k":1,"k":2}`)}}})
	var ce *Error
	if !errors.As(err, &ce) || !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("%v", err)
	}
	if ce.Offset != -1 {
		t.Errorf("offset %d is into the Set value, not the document", ce.Offset)
	}
	if l, _ := ce.Position([]byte(doc)); l != 0 {
		t.Errorf("Position says line %d", l)
	}
}

func TestNotObjectPointsAtTheValue(t *testing.T) {
	_, err := Canonicalize([]byte("   [1]"), Options{Omit: []string{"a"}})
	var ce *Error
	if !errors.As(err, &ce) || !errors.Is(err, ErrNotObject) || ce.Offset != 3 {
		t.Errorf("%v", err)
	}
}

// Found by the Copilot review of PR #8.

func TestTheLimitHoldsForAScalarRoot(t *testing.T) {
	// Each U+2028 is 3 bytes in and a 6-byte escape out.
	doc := `"` + strings.Repeat(" ", 100000) + `"`
	_, err := Canonicalize([]byte(doc), Options{MaxExpansion: 1})
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v, want ErrTooLarge", err)
	}
	// The trailing newline counts: a limit of exactly the body is too small.
	in := `"` + strings.Repeat("a", 70000) + `"`
	if _, err := Canonicalize([]byte(in), Options{MaxExpansion: 1}); err != nil {
		t.Errorf("output as large as the input is within a factor of 1: %v", err)
	}
}

func TestADuplicateInsideAnOmittedOrReplacedValueIsStillADuplicate(t *testing.T) {
	_, err := Canonicalize([]byte(`{"_provenance":{"k":1,"k":2},"a":1}`), Options{Omit: []string{"_provenance"}})
	if !errors.Is(err, ErrDuplicateKey) {
		t.Errorf("omitted: %v", err)
	}
	_, err = Canonicalize([]byte(`{"a":[{"k":1,"k":2}]}`), Options{Set: []Member{{Key: "a", Value: []byte(`1`)}}})
	if !errors.Is(err, ErrDuplicateKey) {
		t.Errorf("replaced: %v", err)
	}
	// And one that is fine stays fine.
	if _, err := Canonicalize([]byte(`{"_provenance":{"k":1},"a":1}`), Options{Omit: []string{"_provenance"}}); err != nil {
		t.Error(err)
	}
}

func TestASetValueCountsTowardTheDepthLimit(t *testing.T) {
	pad := `{"p":"` + strings.Repeat("x", 2000) + `"}`                    // room for the output
	deep := strings.Repeat("[", MaxDepth) + strings.Repeat("]", MaxDepth) // fine alone
	_, err := Canonicalize([]byte(pad), Options{Set: []Member{{Key: "a", Value: []byte(deep)}}, MaxExpansion: 1000})
	if !errors.Is(err, ErrTooDeep) {
		t.Errorf("%v, want ErrTooDeep: it sits one level down", err)
	}
	ok := strings.Repeat("[", MaxDepth-1) + strings.Repeat("]", MaxDepth-1)
	if _, err := Canonicalize([]byte(pad), Options{Set: []Member{{Key: "a", Value: []byte(ok)}}, MaxExpansion: 1000}); err != nil {
		t.Errorf("one level less is allowed: %v", err)
	}
}
