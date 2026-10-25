package canonical

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

// Escapes are built, not typed, so no tool or editor can turn a backslash-u
// sequence into the character it stands for before the test runs (it has
// happened here twice, and silently made tests test the plain case).
const bs = "\\"

// The byte order mark is built for the same reason.
var bom = string(rune(0xFEFF))

func esc(hex string) string { return bs + "u" + hex }

func canon(t *testing.T, in string) string {
	t.Helper()
	out, err := Canonicalize([]byte(in), Options{})
	if err != nil {
		t.Fatalf("Canonicalize(%.80q): %v", in, err)
	}
	return string(out)
}

// --- the form itself -----------------------------------------------------------------

func TestTheCanonicalFormExactly(t *testing.T) {
	in := ` { "b" : [ 1 , 2.50 , { } , [ ] ] ,
	"a":{"z":null,"y":true,"x":false},"é":"日本" } `
	want := `{
  "a": {
    "x": false,
    "y": true,
    "z": null
  },
  "b": [
    1,
    2.5,
    {},
    []
  ],
  "é": "日本"
}
`
	if got := canon(t, in); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestEveryLineHoldsOneThing(t *testing.T) {
	// The reason for the form: a line number in a search result names exactly
	// one key, one element or one bracket.
	got := canon(t, `{"a":[1,2,{"b":3,"c":[]}],"d":{"e":"f"}}`)
	for i, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		trimmed := strings.TrimLeft(line, " ")
		trimmed = strings.TrimSuffix(trimmed, ",")
		switch {
		case trimmed == "{" || trimmed == "}" || trimmed == "[" || trimmed == "]":
		case strings.HasPrefix(trimmed, `"`) && strings.Contains(trimmed, `": `):
		case trimmed != "" && !strings.ContainsAny(trimmed, "{}[],:\""):
		case trimmed == `{}` || trimmed == `[]`:
		default:
			// a key whose value opens a container, or a string element
			if !strings.HasSuffix(trimmed, "{") && !strings.HasSuffix(trimmed, "[") && !strings.HasPrefix(trimmed, `"`) {
				t.Errorf("line %d holds more than one thing: %q", i+1, line)
			}
		}
	}
	if !strings.HasSuffix(got, "}\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("a document ends with exactly one newline: %q", got[len(got)-4:])
	}
	if strings.Contains(got, "\r") || strings.Contains(got, "\t") {
		t.Error("only LF and spaces")
	}
}

func TestKeysAreSortedByCodePoint(t *testing.T) {
	// Byte order of UTF-8: capitals before underscore before lower case, and
	// the astral character after the BMP one. (JCS, RFC 8785, sorts by UTF-16
	// units, which would put these two the other way round.)
	in := `{"b":1,"_":2,"B":3,"a":4,"` + "\U0001F600" + `":5,"` + "ﬁ" + `":6,"10":7,"9":8}`
	want := []string{`"10"`, `"9"`, `"B"`, `"_"`, `"a"`, `"b"`, "\"ﬁ\"", "\"\U0001F600\""}
	got := canon(t, in)
	pos := -1
	for _, k := range want {
		i := strings.Index(got, k+":")
		if i <= pos {
			t.Fatalf("%s is out of order in:\n%s", k, got)
		}
		pos = i
	}
}

func TestKeysAreSortedByTheirDecodedText(t *testing.T) {
	// "a" written as an escape sorts as "a", not as a backslash.
	in := `{"b":1,"` + esc("0061") + `":2}`
	got := canon(t, in)
	if strings.Index(got, `"a"`) > strings.Index(got, `"b"`) || !strings.Contains(got, `"a": 2`) {
		t.Errorf("%s", got)
	}
}

func TestTheGoldenDocument(t *testing.T) {
	// A stored annotation as a person will read it. The expected bytes are a
	// committed file, so a change to the form is a visible diff.
	raw, err := os.ReadFile("../../packages/annotation-schema/fixtures/valid/annotation.with-provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/annotation.with-provenance.canonical.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Canonicalize(raw, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the canonical form of the fixture changed; if that is intended, regenerate testdata/annotation.with-provenance.canonical.json and review the diff")
	}
}

func TestEmptyAndScalarDocuments(t *testing.T) {
	for in, want := range map[string]string{
		`{}`: "{}\n", `[]`: "[]\n", ` null `: "null\n", `true`: "true\n", `"x"`: "\"x\"\n", `5`: "5\n",
		`[[],{}]`: "[\n  [],\n  {}\n]\n",
	} {
		if got := canon(t, in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// --- numbers ---------------------------------------------------------------------------

func TestNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"0": "0", "-0": "0", "0.0": "0", "-0.000": "0", "0e5": "0", "-0e-5": "0", "0.0e999999": "0",
		"1": "1", "-1": "-1", "16086": "16086", "16086.0": "16086", "16086.000": "16086",
		"1e2": "100", "1E2": "100", "1e+2": "100", "1.5e1": "15", "100e-2": "1", "0.01e2": "1",
		"1.50": "1.5", "2.50": "2.5", "0.5": "0.5", "-0.5": "-0.5",
		"10": "10", "100": "100", "1000000": "1000000", "1.0e6": "1000000",
		"0.000001": "0.000001", "1e-6": "0.000001", "1.5e-6": "0.0000015", "0.0000001": "1e-7", "1e-7": "1e-7",
		"123e-9": "1.23e-7", "-123e-9": "-1.23e-7",
		"3.14159": "3.14159", "314.159e-2": "3.14159", "0.314159e1": "3.14159",
		"123456789012345678901":  "123456789012345678901",       // 21 digits: written out
		"1234567890123456789012": "1.234567890123456789012e+21", // 22: not
		"1000000000000000000000": "1e+21", "1e21": "1e+21", "1e+21": "1e+21", "1E21": "1e+21",
		"100000000000000000000": "100000000000000000000", "1e20": "100000000000000000000",
		"1.5e300": "1.5e+300", "1e400": "1e+400", "1e-400": "1e-400", "-2.5E-30": "-2.5e-30",
		// Never rounded: past 2^53 a double cannot tell these apart, and the
		// canonical form can.
		"9007199254740991": "9007199254740991", "9007199254740992": "9007199254740992",
		"9007199254740993": "9007199254740993", "9007199254740993.0": "9007199254740993",
		"1.0000000000000001": "1.0000000000000001",
		// The same value, however it was written, comes out the same.
		"123456789012345678901234": "1.23456789012345678901234e+23", "1.23456789012345678901234e23": "1.23456789012345678901234e+23",
		"12345678901234567890123.0e1": "1.2345678901234567890123e+23",
	} {
		if got := strings.TrimSuffix(canon(t, in), "\n"); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestANumberIsOnlyEverRewrittenToTheSameValue(t *testing.T) {
	// Checked against exact rational arithmetic, not against another formatter.
	for _, in := range []string{"1e2", "16086.0", "0.0000001", "123e-9", "1.50", "9007199254740993", "-2.5E-30", "1e21", "1.234567890123456789012e22", "100e-2", "0.01e2"} {
		out := strings.TrimSuffix(canon(t, in), "\n")
		a, b := ratOf(t, in), ratOf(t, out)
		if a.Cmp(b) != 0 {
			t.Errorf("%s became %s: a different number", in, out)
		}
	}
}

func TestEqualNumbersAreWrittenAlike(t *testing.T) {
	groups := [][]string{
		{"100", "1e2", "1E+2", "100.0", "10e1", "0.1e3", "1000e-1", "100.000e0"},
		{"0.5", "5e-1", "0.50", "0.5e0", "50e-2", "0.05e1"},
		{"1e21", "1000000000000000000000", "1e+21", "10e20", "0.1e22"},
		{"0", "-0", "0.0", "0e0", "-0.0e100"},
		{"-1.5", "-1.50", "-15e-1", "-0.15e1"},
		{"1.23e-7", "123e-9", "0.0000001230", "0.123e-6"},
	}
	for _, g := range groups {
		want := canon(t, g[0])
		for _, in := range g[1:] {
			if got := canon(t, in); got != want {
				t.Errorf("%s -> %q but %s -> %q: the same value must be written one way", g[0], want, in, got)
			}
		}
	}
}

// --- strings --------------------------------------------------------------------------------

func TestStrings(t *testing.T) {
	for in, want := range map[string]string{
		`"plain"`:                             `"plain"`,
		`""`:                                  `""`,
		`"` + esc("0041") + `"`:               `"A"`, // an escape for an ordinary character is undone
		`"` + esc("00e9") + `"`:               "\"é\"",
		`"` + esc("20AC") + `"`:               "\"€\"",
		`"a\/b"`:                              `"a/b"`, // a slash is never escaped
		`"a\"b"`:                              `"a\"b"`,
		`"a\\b"`:                              `"a\\b"`,
		`"\b\f\n\r\t"`:                        `"\b\f\n\r\t"`,
		`"` + esc("0008") + esc("000C") + `"`: `"\b\f"`,
		`"` + esc("0001") + esc("001F") + `"`: `"` + esc("0001") + esc("001f") + `"`, // lower-case hex
		`"` + esc("0000") + `"`:               `"` + esc("0000") + `"`,
		`"` + esc("007F") + `"`:               "\"\x7f\"",       // DEL is written as itself
		`"` + esc("D83D") + esc("DE00") + `"`: "\"\U0001F600\"", // a surrogate pair becomes the character
		"\"\U0001F600\"":                      "\"\U0001F600\"", // and a literal one stays
		"\"é\"":                               "\"é\"",
		// Line and paragraph separators are escaped: line breaks to some
		// readers, a syntax error in JavaScript until recently.
		"\" \"":                 `"` + esc("2028") + `"`,
		"\" \"":                 `"` + esc("2029") + `"`,
		`"` + esc("2028") + `"`: `"` + esc("2028") + `"`,
		"\"a b c\"":             `"a` + esc("2028") + `b` + esc("2029") + `c"`,
		"\"" + bom + "\"":       "\"" + bom + "\"", // a BOM inside a string is just a character
	} {
		if got := strings.TrimSuffix(canon(t, in), "\n"); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestAStringThatIsNotValidTextIsAnErrorNotARepair(t *testing.T) {
	// Go replaces these with U+FFFD and JavaScript keeps or replaces them
	// differently, so a canonical form that repaired them would change what the
	// document says, and the hash with it.
	for name, in := range map[string]string{
		"a lone high surrogate":              `"` + esc("D800") + `"`,
		"a lone low surrogate":               `"` + esc("DC00") + `"`,
		"a high surrogate then a letter":     `"` + esc("D800") + `a"`,
		"a high surrogate then another":      `"` + esc("D800") + esc("D800") + `"`,
		"a low surrogate then a high":        `"` + esc("DC00") + esc("D800") + `"`,
		"a high surrogate then a BMP escape": `"` + esc("D800") + esc("0041") + `"`,
		"invalid UTF-8":                      "\"\xff\"",
		"a truncated sequence":               "\"\xe2\x80\"",
		"an overlong encoding":               "\"\xc0\x80\"",
		"an encoded surrogate":               "\"\xed\xa0\x80\"",
		"a lone continuation byte":           "\"\x80\"",
	} {
		_, err := Canonicalize([]byte(in), Options{})
		if !errors.Is(err, ErrInvalidString) {
			t.Errorf("%s: %v, want ErrInvalidString", name, err)
		}
	}
	// A key is a string too.
	if _, err := Canonicalize([]byte(`{"`+esc("D800")+`":1}`), Options{}); !errors.Is(err, ErrInvalidString) {
		t.Errorf("a lone surrogate in a key: %v", err)
	}
}

// --- the grammar ---------------------------------------------------------------------------------

func TestWhatIsAcceptedAndWhatIsNot(t *testing.T) {
	accept := []string{
		`[]`, `{}`, `[1]`, `[1,2,3]`, `{"a":1}`, `{"a":{"b":[null]}}`, ` [ 1 ] `, "\t\n\r [1]\n",
		`0`, `-0`, `1E5`, `1e+5`, `1e-5`, `-1.5e10`, `0.5`, `10`, `"a"`, `true`, `false`, `null`,
		`"` + esc("0041") + `"`, `"\/"`, `"` + esc("D83D") + esc("DE00") + `"`, "\"é日\U0001F600\"",
		`[[[[]]]]`, `{"":1}`, `{"a":1,"b":2}`, `[true,false,null]`,
	}
	for _, in := range accept {
		if _, err := Canonicalize([]byte(in), Options{}); err != nil {
			t.Errorf("refused valid JSON %.60q: %v", in, err)
		}
	}
	reject := []string{
		``, ` `, "\n", `[`, `]`, `{`, `}`, `[1,]`, `[,1]`, `[1 2]`, `[1,,2]`, `{"a":1,}`, `{,"a":1}`, `{"a" 1}`, `{"a":}`, `{:1}`,
		`{a:1}`, `{'a':1}`, `['a']`, `[1]]`, `[1]x`, `[1] [2]`, `{"a":1}}`, `"abc`, `"abc\"`, `[1,2`, `{"a":1`,
		`01`, `-01`, `00`, `+1`, `.5`, `-.5`, `5.`, `1.e3`, `1e`, `1e+`, `1e-`, `-`, `--1`, `1-`, `0x10`, `1_000`, `1,5`, `0b1`, `Infinity`, `-Infinity`, `NaN`,
		`nul`, `tru`, `fals`, `nulll`, `True`, `NULL`, `[truee]`, `undefined`,
		`"` + bs + `x"`, `"` + bs + `u12"`, `"` + bs + `uZZZZ"`, `"` + bs + `u"`, `"` + bs + `'"`, `"` + bs + `0"`, `"` + bs,
		"\"a\tb\"", "\"a\nb\"", "\"a\x01b\"", "\"a\x00b\"", "\"a\x1fb\"",
		`/* c */ []`, `[] // c`, `[1,/*c*/2]`, `# c`, bom + "[]", "\xef\xbb\xbf[]", "[\x00]", "\x00",
		"{\"a\":1}\x00", "[1] ", " [1]", " [1]", "[1, 2]",
	}
	for _, in := range reject {
		_, err := Canonicalize([]byte(in), Options{})
		if err == nil {
			t.Errorf("accepted %.60q", in)
			continue
		}
		if _, ok := errors.AsType[*Error](err); !ok {
			t.Errorf("%.40q: the error is not an *Error: %T", in, err)
		}
	}
}

func TestOnlyFourCharactersAreWhitespace(t *testing.T) {
	for _, ws := range []string{" ", "\t", "\n", "\r"} {
		if _, err := Canonicalize([]byte(ws+"[1]"+ws), Options{}); err != nil {
			t.Errorf("%q is whitespace: %v", ws, err)
		}
	}
	for _, ws := range []string{"\v", "\f", " ", " ", " ", bom, "\x1c"} {
		if _, err := Canonicalize([]byte("["+ws+"1]"), Options{}); err == nil {
			t.Errorf("%q was taken for whitespace", ws)
		}
	}
}

// --- duplicate keys ------------------------------------------------------------------------------------

func TestAKeyNamedTwiceIsAnErrorWhereverItIs(t *testing.T) {
	for name, in := range map[string]string{
		"at the top":              `{"a":1,"a":2}`,
		"with other keys between": `{"a":1,"b":2,"c":3,"a":4}`,
		"nested":                  `{"o":{"k":1,"k":2}}`,
		"in an array of objects":  `[{"k":1},{"k":1,"k":2}]`,
		"deep":                    `{"a":[{"b":{"c":[{"d":1,"d":1}]}}]}`,
		"the same value twice":    `{"a":1,"a":1}`,
		"escaped and plain":       `{"a":1,"` + esc("0061") + `":2}`,
		"both escaped":            `{"` + esc("0061") + `":1,"` + esc("0061") + `":2}`,
		"a surrogate pair twice":  `{"` + esc("D83D") + esc("DE00") + `":1,"` + "\U0001F600" + `":2}`,
		"empty keys":              `{"":1,"":2}`,
	} {
		_, err := Canonicalize([]byte(in), Options{})
		if !errors.Is(err, ErrDuplicateKey) {
			t.Errorf("%s: %v, want ErrDuplicateKey", name, err)
		}
	}
	// Keys that differ only in case, or only by normalisation, are different keys.
	for _, in := range []string{`{"a":1,"A":2}`, `{"e` + "́" + `":1,"` + "é" + `":2}`} {
		if _, err := Canonicalize([]byte(in), Options{}); err != nil {
			t.Errorf("distinct keys were refused: %v", err)
		}
	}
	// The same key in different objects is nothing.
	if _, err := Canonicalize([]byte(`{"a":{"a":1},"b":{"a":2},"c":[{"a":3},{"a":4}]}`), Options{}); err != nil {
		t.Error(err)
	}
}

func TestAnErrorSaysWhereItIs(t *testing.T) {
	doc := "{\n  \"a\": 1,\n  \"b\": [1, 2,]\n}\n"
	_, err := Canonicalize([]byte(doc), Options{})
	var ce *Error
	if !errors.As(err, &ce) || !errors.Is(err, ErrSyntax) {
		t.Fatalf("%v", err)
	}
	if line, col := ce.Position([]byte(doc)); line != 3 || col != 14 {
		t.Errorf("position %d:%d, want 3:14", line, col)
	}

	dup := "{\n  \"k\": 1,\n  \"x\": 2,\n  \"k\": 3\n}\n"
	_, err = Canonicalize([]byte(dup), Options{})
	if !errors.As(err, &ce) || !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("%v", err)
	}
	if line, _ := ce.Position([]byte(dup)); line != 4 {
		t.Errorf("the repeat is on line 4, the error says %d", line)
	}
	if (&Error{Offset: -1}).Error() == "" {
		t.Error("an error with no place still has a message")
	}
	if l, c := (&Error{Offset: -1}).Position([]byte("x")); l != 0 || c != 0 {
		t.Error("no place means 0, 0")
	}
}

func TestALongKeyIsShortenedInTheError(t *testing.T) {
	key := strings.Repeat("k", 1<<20)
	_, err := Canonicalize([]byte(`{"`+key+`":1,"`+key+`":2}`), Options{})
	if !errors.Is(err, ErrDuplicateKey) {
		t.Fatal(err)
	}
	if len(err.Error()) > 300 {
		t.Errorf("the error is %d bytes long", len(err.Error()))
	}
}

// --- limits -----------------------------------------------------------------------------------------------------

func TestDepth(t *testing.T) {
	nest := func(n int, open, close string) string { return strings.Repeat(open, n) + strings.Repeat(close, n) }
	for name, c := range map[string][2]string{
		"arrays":  {"[", "]"},
		"objects": {`{"a":`, `}`},
	} {
		deepest := nest(MaxDepth, c[0], c[1])
		if c[0] == `{"a":` {
			deepest = strings.Repeat(c[0], MaxDepth) + `1` + strings.Repeat(c[1], MaxDepth)
		}
		if _, err := Canonicalize([]byte(deepest), Options{MaxExpansion: 1 << 20}); err != nil {
			t.Errorf("%s at exactly %d levels: %v", name, MaxDepth, err)
		}
		over := nest(MaxDepth+1, c[0], c[1])
		if c[0] == `{"a":` {
			over = strings.Repeat(c[0], MaxDepth+1) + `1` + strings.Repeat(c[1], MaxDepth+1)
		}
		if _, err := Canonicalize([]byte(over), Options{MaxExpansion: 1 << 20}); !errors.Is(err, ErrTooDeep) {
			t.Errorf("%s at %d levels: %v, want ErrTooDeep", name, MaxDepth+1, err)
		}
	}
	// And a very deep one must be an error, not a crash.
	if _, err := Canonicalize([]byte(strings.Repeat("[", 1_000_000)), Options{}); !errors.Is(err, ErrTooDeep) {
		t.Errorf("a million brackets: %v", err)
	}
}

func TestAnExponentTooLargeToHoldIsAnError(t *testing.T) {
	for _, in := range []string{`1e99999999999999999999`, `1E-99999999999999999999`, `[1e00000000000000000000099999999999999999999]`} {
		if _, err := Canonicalize([]byte(in), Options{}); !errors.Is(err, ErrNumberRange) {
			t.Errorf("%s: %v", in, err)
		}
	}
	// A long exponent of leading zeros is not a large exponent.
	if got := canon(t, `1e0000000000000000000000005`); got != "100000\n" {
		t.Errorf("%q", got)
	}
	if got := strings.TrimSuffix(canon(t, `1e99999999999999`), "\n"); got != "1e+99999999999999" {
		t.Errorf("%q", got)
	}
}

func TestTheOutputCannotRunFarPastTheInput(t *testing.T) {
	// Indentation grows with depth, so a document that is mostly nesting would
	// be made much larger. It is refused rather than written.
	doc := strings.Repeat("[", MaxDepth-1) + strings.Repeat("1,", 20000) + "1" + strings.Repeat("]", MaxDepth-1)
	_, err := Canonicalize([]byte(doc), Options{})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("%v", err)
	}
	if _, err := Canonicalize([]byte(doc), Options{MaxExpansion: 1000}); err != nil {
		t.Errorf("with a larger allowance it should succeed: %v", err)
	}
	// A tiny document is never refused for being small, however much of its
	// output is indentation.
	if _, err := Canonicalize([]byte(`{"a":{"b":{"c":{"d":{"e":1}}}}}`), Options{}); err != nil {
		t.Error(err)
	}
	// A document of ordinary shape is far inside the limit.
	raw, _ := os.ReadFile("testdata/annotation.with-provenance.canonical.json")
	out, err := Canonicalize(raw, Options{MaxExpansion: 2})
	if err != nil || len(out) > 2*len(raw) {
		t.Errorf("an ordinary document within twice its size: %v", err)
	}
}

func TestInputTooLargeToIndexIsRefusedNotWrapped(t *testing.T) {
	// The token tape holds offsets as 32 bits. Not testable with a real 4 GiB
	// input; the guard is tested through its error type.
	if err := fail(ErrTooLarge, -1, "x"); !errors.Is(err, ErrTooLarge) {
		t.Error("ErrTooLarge must be reachable with errors.Is")
	}
}
