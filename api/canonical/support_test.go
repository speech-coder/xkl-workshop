package canonical

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"runtime"
	"strings"
	"testing"
)

func ratOf(t *testing.T, lit string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(lit)
	if !ok {
		t.Fatalf("not a number: %s", lit)
	}
	return r
}

// semanticallyEqual reports whether two JSON documents say the same thing,
// using the standard library to read them and exact rational arithmetic to
// compare numbers. It is how the canonical form is held to "never changes what
// a document says" without trusting the code under test to judge it.
func semanticallyEqual(a, b []byte) error {
	va, err := decodeExact(a)
	if err != nil {
		return fmt.Errorf("first document: %w", err)
	}
	vb, err := decodeExact(b)
	if err != nil {
		return fmt.Errorf("second document: %w", err)
	}
	return same("", va, vb)
}

func decodeExact(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("data after the value")
	}
	return v, nil
}

func same(path string, a, b any) error {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return fmt.Errorf("%s: different objects", path)
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok {
				return fmt.Errorf("%s: the key %q is missing", path, k)
			}
			if err := same(path+"/"+k, v, w); err != nil {
				return err
			}
		}
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return fmt.Errorf("%s: different arrays", path)
		}
		for i := range x {
			if err := same(fmt.Sprintf("%s/%d", path, i), x[i], y[i]); err != nil {
				return err
			}
		}
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return fmt.Errorf("%s: a number against something else", path)
		}
		if !sameNumber(string(x), string(y)) {
			return fmt.Errorf("%s: %s is not %s", path, x, y)
		}
	default:
		if a != b {
			return fmt.Errorf("%s: %v is not %v", path, a, b)
		}
	}
	return nil
}

type testingMem struct{ total uint64 }

func (m *testingMem) read() {
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	m.total = s.TotalAlloc
}

// sameNumber compares two JSON number literals exactly by reducing each to
// sign, significant digits and a power of ten. big.Rat would do for ordinary
// numbers but gives up on huge exponents, and the fuzzer found those.
func sameNumber(a, b string) bool {
	norm := func(s string) (neg bool, digits string, exp *big.Int) {
		if strings.HasPrefix(s, "-") {
			neg, s = true, s[1:]
		}
		mant, e := s, "0"
		if i := strings.IndexAny(s, "eE"); i >= 0 {
			mant, e = s[:i], s[i+1:]
		}
		exp, _ = new(big.Int).SetString(strings.TrimPrefix(e, "+"), 10)
		frac := ""
		if i := strings.Index(mant, "."); i >= 0 {
			mant, frac = mant[:i], mant[i+1:]
		}
		exp.Sub(exp, big.NewInt(int64(len(frac))))
		digits = strings.TrimLeft(mant+frac, "0")
		trimmed := strings.TrimRight(digits, "0")
		exp.Add(exp, big.NewInt(int64(len(digits)-len(trimmed))))
		if trimmed == "" {
			return false, "", new(big.Int) // zero, however signed or scaled
		}
		return neg, trimmed, exp
	}
	na, da, ea := norm(a)
	nb, db, eb := norm(b)
	return na == nb && da == db && ea.Cmp(eb) == 0
}
