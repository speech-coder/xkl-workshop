package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestValidKey(t *testing.T) {
	valid := []string{
		"a",
		"a/b",
		"users/0190a1c2/corpora/lamit/MGDB_001_v1.annot.json",
		"ünï/çode", // UTF-8 names are fine
		"a.b",
		".hidden",
		".xkl/history/MGDB_001_v1/0004.json", // the store itself does not reserve .xkl
		"..a",                                // only a segment that IS ".." is a problem
		"a..b",
		"tmp-x", // only the dotted prefix is reserved
		// Names that merely resemble what Windows reserves.
		"console", "CONFIG", "com10", "a.nul", "nulled.txt", "lpt", "COM",
		"a b", "end.x", "ünï.json",
		strings.Repeat("s", 255),                               // a segment at the limit
		strings.Repeat(strings.Repeat("k", 100)+"/", 10) + "z", // 1011 bytes, under the key limit
	}
	for _, key := range valid {
		if err := ValidKey(key); err != nil {
			t.Errorf("ValidKey(%q) = %v, want nil", key, err)
		}
	}

	invalid := map[string]string{
		"":                                "empty",
		"/a":                              "absolute",
		"/":                               "absolute",
		"a/":                              "trailing slash leaves an empty segment",
		"a//b":                            "empty segment",
		".":                               "dot segment",
		"..":                              "dotdot segment",
		"a/./b":                           "dot segment",
		"a/../b":                          "dotdot segment",
		"../a":                            "escapes",
		"a/..":                            "dotdot at the end",
		`a\b`:                             "backslash",
		`..\a`:                            "backslash with dotdot",
		"a\x00b":                          "NUL",
		"a\nb":                            "control character",
		"a\tb":                            "control character",
		"a\x7fb":                          "DEL",
		"\xff\xfe":                        "not UTF-8",
		".tmp-x":                          "reserved temporary prefix",
		"a/.tmp-123/b":                    "reserved prefix in a middle segment",
		strings.Repeat("a/", 3) + ".tmp-": "reserved prefix",

		// Portable keys: the desktop and cloud trees are one tree (W39).
		"a:b": "colon", `a<b`: "less-than", `a>b`: "greater-than", `a"b`: "quote",
		"a|b": "pipe", "a?b": "question mark", "a*b": "asterisk",
		"trailing.": "ends in a dot", "trailing ": "ends in a space", "a/b./c": "dot-ended middle segment",
		"CON": "device name", "con": "device name, lower case", "con.txt": "device name with extension",
		"a/NUL": "device name", "aux.tar.gz": "device name", "COM1": "device name", "lpt9.log": "device name",
		strings.Repeat("s", 256):                         "segment over 255 bytes",
		strings.Repeat(strings.Repeat("k", 100)+"/", 11): "over 1024 bytes",
	}
	for key, why := range invalid {
		err := ValidKey(key)
		if !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ValidKey(%q) = %v, want ErrInvalidKey (%s)", key, err, why)
		}
	}
}

// Every method must refuse a bad key, not only the ones a developer thought to
// test. A table over the whole interface is how a method added later that
// forgets to validate gets caught.
func TestEveryMethodRefusesAnInvalidKey(t *testing.T) {
	s := newLocal(t)
	ctx := context.Background()
	for _, key := range []string{"", "/abs", "../x", "a/../../x", "a//b", `a\b`, ".tmp-x", "a:b", "NUL"} {
		if _, _, err := s.Get(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Get(%q) = %v, want ErrInvalidKey", key, err)
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Stat(%q) = %v, want ErrInvalidKey", key, err)
		}
		if _, err := s.Put(ctx, key, strings.NewReader("x")); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Put(%q) = %v, want ErrInvalidKey", key, err)
		}
		if err := s.Delete(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Delete(%q) = %v, want ErrInvalidKey", key, err)
		}
		// An empty prefix means "everything"; every other bad one is refused.
		if key == "" {
			continue
		}
		if _, err := s.List(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("List(%q) = %v, want ErrInvalidKey", key, err)
		}
	}
}
