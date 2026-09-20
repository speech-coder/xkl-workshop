// Package canonical rewrites a JSON document into ONE canonical form: the same
// document, however it was written, comes out as the same bytes.
//
// Design 04 (Q50): the gateway stores every JSON object in this form, for three
// reasons that all come to one.
//
//   - A line number means something. The search service reports "line 1187"
//     of a stored object and shows the lines around it (design 06), so what is
//     on a line has to be fixed: one key, or one array element, or one bracket.
//   - A content hash means something. Two clients that write the same
//     annotation with different spacing, key order or number spelling must not
//     look like two different documents, or sync would find a conflict where
//     there is none (design 05).
//   - A diff means something. Revisions are compared line by line.
//
// The form is: two-space indentation; one object member or array element per
// line; object members sorted by key (by code point, which is the byte order of
// UTF-8); `"key": value`; `{}` and `[]` for empty containers; LF line endings
// and one newline at the end. Strings are written with the fewest escapes;
// numbers as their exact decimal value in the shortest plain form.
//
// What it will NOT do is change what a document says. A document that cannot be
// written canonically without changing its meaning is an error, not a rewrite:
// an object naming a key twice (which copy would win?), a string with a lone
// surrogate or invalid UTF-8 (Go and JavaScript each repair these differently),
// a number whose exponent cannot be held. A number's value is never rounded:
// 9007199254740993 stays 9007199254740993.
package canonical

import (
	"errors"
	"fmt"
)

// MaxDepth is how deep a document may nest. Canonical output indents by depth,
// so the output of a deep document grows with the SQUARE of the depth; real
// documents here nest about ten levels (document, tiers, tier, items, item,
// attributes, attribute), and 256 is generous.
const MaxDepth = 256

// DefaultMaxExpansion bounds the output to this many times the input, plus
// slack. Pretty-printing makes a document longer, but not by much: this is a
// limit on what a hostile document can cost, not a target.
const DefaultMaxExpansion = 8

// slack is added to the expansion limit so that a tiny document, whose
// indentation is most of its output, is never refused for being small.
const slack = 64 << 10

// Why a document could not be canonicalised. Test with errors.Is; the *Error
// returned carries where.
var (
	// ErrSyntax: not valid JSON, by RFC 8259 and no more leniently: no trailing
	// commas, comments, leading zeros, NaN, or raw control characters.
	ErrSyntax = errors.New("not valid JSON")

	// ErrDuplicateKey: an object names a key more than once.
	ErrDuplicateKey = errors.New("an object names a key more than once")

	// ErrInvalidString: a string that is valid JSON syntax but not valid text: a
	// lone surrogate escape, or bytes that are not UTF-8.
	ErrInvalidString = errors.New("a string is not valid Unicode text")

	// ErrNumberRange: a number whose exponent is beyond what can be held.
	ErrNumberRange = errors.New("a number's exponent is too large")

	// ErrTooDeep: nested deeper than MaxDepth.
	ErrTooDeep = errors.New("nested too deeply")

	// ErrTooLarge: the input is too big to index, or its canonical form would
	// be more than the allowed multiple of it.
	ErrTooLarge = errors.New("too large")

	// ErrNotObject: Options need an object at the top level and there is not
	// one.
	ErrNotObject = errors.New("the top level is not an object")
)

// Error is a canonicalisation failure and where it happened.
type Error struct {
	Err    error  // one of the Err* values above
	Offset int    // byte offset into the input; -1 if not tied to one
	Detail string // for a person
}

func (e *Error) Error() string {
	if e.Offset < 0 {
		return fmt.Sprintf("%v: %s", e.Err, e.Detail)
	}
	return fmt.Sprintf("%v at byte %d: %s", e.Err, e.Offset, e.Detail)
}

func (e *Error) Unwrap() error { return e.Err }

// Position is the line and column (both from 1; the column counts bytes) of the
// error in the document it came from, or 0, 0 if it is not tied to a place.
func (e *Error) Position(doc []byte) (line, column int) {
	if e.Offset < 0 || e.Offset > len(doc) {
		return 0, 0
	}
	line, column = 1, 1
	for _, b := range doc[:e.Offset] {
		if b == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return line, column
}

func fail(err error, offset int, format string, args ...any) *Error {
	return &Error{Err: err, Offset: offset, Detail: fmt.Sprintf(format, args...)}
}

// Member is a top-level member to put into a document.
type Member struct {
	Key   string
	Value []byte // any JSON value
}

// Options change the top level of a document on the way through. They exist for
// the one thing the gateway does to a document it did not write: it takes out
// the reserved provenance block a client may have sent, hashes what is left,
// and puts the server's own block in (design 04).
type Options struct {
	// Omit lists top-level keys to leave out.
	Omit []string

	// Set lists top-level members to put in. A member replaces any with the
	// same key. Each Value is parsed and canonicalised like the document.
	Set []Member

	// MaxExpansion bounds the output to this many times the input (plus 64
	// KiB). Zero means DefaultMaxExpansion.
	MaxExpansion int
}

// Canonicalize returns the canonical form of doc.
//
// With no Options it accepts any JSON value. With Omit or Set the top level
// must be an object.
func Canonicalize(doc []byte, opts Options) ([]byte, error) {
	p, err := parse(string(doc))
	if err != nil {
		return nil, err
	}
	expansion := opts.MaxExpansion
	if expansion <= 0 {
		expansion = DefaultMaxExpansion
	}
	e := &emitter{main: p, limit: len(doc)*expansion + slack}
	e.out = make([]byte, 0, len(doc)+len(doc)/2+64)

	if len(opts.Omit) == 0 && len(opts.Set) == 0 {
		e.value(p, 0, 0)
	} else if err := e.top(p, opts); err != nil {
		return nil, err
	}
	if e.err != nil {
		return nil, e.err
	}
	e.out = append(e.out, '\n')
	if len(e.out) > e.limit { // the last line is not checked as it is written
		return nil, fail(ErrTooLarge, -1, "the canonical form would be more than %d bytes", e.limit)
	}
	return e.out, nil
}
