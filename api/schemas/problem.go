package schemas

import (
	"sort"
	"strings"
)

// Problem is one thing wrong with a document, in a form the gateway can return
// to a client and a client can act on (design 04: a 422 lists every problem as
// a JSON Pointer, not just the first).
type Problem struct {
	// Pointer is the RFC 6901 JSON Pointer to where the document is wrong: ""
	// for the document as a whole, "/schema" for its type field, and for a
	// missing or unknown key the key's own location, so "/tiers/0/labell" and
	// not "/tiers/0".
	Pointer string `json:"pointer"`

	// Code says what kind of problem it is, in a form a program can switch on.
	// For a violation of the schema it is the JSON Schema keyword that failed
	// ("required", "additionalProperties", "enum", "const", "type", "minimum",
	// "pattern"...), or "false" where the schema forbids a location outright. The
	// rest are the Code* constants below.
	Code string `json:"code"`

	// Message is for a person, in English.
	Message string `json:"message"`
}

// Codes that are not a JSON Schema keyword.
const (
	CodeNotJSON          = "not_json"            // the bytes are not one JSON value
	CodeNotObject        = "not_object"          // valid JSON, but not an object
	CodeNoSchema         = "no_schema"           // no top-level "schema" field
	CodeBadSchemaField   = "bad_schema_field"    // "schema" is not a non-empty string
	CodeDuplicateSchema  = "duplicate_schema"    // "schema" appears twice
	CodeAmbiguousSchema  = "ambiguous_schema"    // a key that is "schema" but for letter case
	CodeUnknownSchema    = "unknown_schema"      // the id is not in the registry
	CodeDuplicateKey     = "duplicate_key"       // an object names a key twice
	CodeNumberOutOfRange = "number_out_of_range" // a number no reader could hold
	CodeTooDeep          = "too_deep"            // nested deeper than a reader should have to cope with
	CodeInvalidString    = "invalid_string"      // text that is not valid Unicode: invalid UTF-8 or a lone surrogate escape
	CodeTooLarge         = "too_large"           // the canonical form would be far larger than the document
	CodeTruncated        = "truncated"           // more problems than are listed
	CodeInternal         = "internal"            // the validator itself failed; a server fault, not the client's
)

// Bounds on what one answer can hold, so that a document cannot make the answer
// larger than the document: a message at most maxMessage characters, a key named
// in a message at most maxKeyInMessage, a pointer at most maxPointer bytes, and
// the whole list at most maxOutputBytes.
const (
	maxMessage      = 200
	maxKeyInMessage = 64
	maxPointer      = 4096
	maxOutputBytes  = 64 << 10
)

// shortened marks a message whose pointer had to be cut back.
const shortened = " (location shortened)"

// fitPointer cuts a pointer that is too long back to its nearest ancestor that
// fits. A pointer is a location and must stay exact, so it is never clipped
// mid-token; an ancestor is still a valid pointer, to a place that is wrong.
func fitPointer(p string) (string, bool) {
	if len(p) <= maxPointer {
		return p, false
	}
	cut := strings.LastIndexByte(p[:maxPointer+1], '/')
	if cut < 0 {
		return "", true
	}
	return p[:cut], true
}

// MaxProblems bounds how many problems Validate lists. A document with a
// hundred thousand bad values must not become a hundred thousand lines of
// response; the last entry says how many were left out.
const MaxProblems = 100

// escapeToken writes one JSON Pointer token (RFC 6901): "~" as "~0" and "/" as
// "~1", in that order. Without it a key named "a/b" and the nested field "a" ->
// "b" have the same location and a client cannot tell the wrong field from the
// right one.
func escapeToken(token string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(token)
}

// pointer joins already-unescaped tokens into a JSON Pointer.
func pointer(tokens ...string) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteByte('/')
		b.WriteString(escapeToken(t))
	}
	return b.String()
}

// tidy sorts problems (by where, then what), drops exact repeats, and caps the
// list. The same document always yields the same answer in the same order,
// which a client can compare and a test can pin.
func tidy(problems []Problem) []Problem {
	for i := range problems {
		if short, cut := fitPointer(problems[i].Pointer); cut {
			problems[i].Pointer = short
			problems[i].Message = clip(problems[i].Message, maxMessage-len(shortened)) + shortened
		}
	}
	sort.SliceStable(problems, func(i, j int) bool {
		a, b := problems[i], problems[j]
		if a.Pointer != b.Pointer {
			return a.Pointer < b.Pointer
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Message < b.Message
	})
	// Drop exact repeats, then stop at the count cap or the byte budget,
	// whichever comes first, and say how many were left out. The first problem
	// is always kept: its pointer fits and it is the one most worth reading.
	var (
		out  []Problem
		size int
		left int
	)
	for i, p := range problems {
		if i > 0 && p == problems[i-1] {
			continue
		}
		cost := len(p.Pointer) + len(p.Code) + len(p.Message) + 48 // the JSON around them
		if len(out) > 0 && (len(out) >= MaxProblems || size+cost > maxOutputBytes) {
			left++
			continue
		}
		size += cost
		out = append(out, p)
	}
	if left > 0 {
		out = append(out, Problem{
			Code:    CodeTruncated,
			Message: itoa(left) + " more problems are not listed",
		})
	}
	return out
}

// clip cuts s to at most n characters. A library's message can repeat a whole
// regular expression or a whole value, and a problem is meant to be read.
func clip(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j] + "…"
		}
		i++
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}
