package canonical

import (
	"math"
	"unicode/utf8"
)

type kind uint8

const (
	kObject kind = iota + 1
	kArray
	kString
	kNumber
	kTrue
	kFalse
	kNull
)

// fSpecial marks a string that is not already canonical as written: it has an
// escape, or a line or paragraph separator. Every other string is copied as it
// is, which is nearly all of them.
const fSpecial = 1

// tok is one value or object key on the tape.
//
// A document is held as a flat tape of these, in document order, not as a tree
// of pointers: 20 bytes a token, with strings and numbers kept as offsets into
// the input, not copied. A tree costs five or more times that, and this runs on
// every save.
//
// An object is its own token followed by, for each member, a string token (the
// key) and the member's value. An array is its token followed by its elements.
// end is the index one past the last token of the value, so the next sibling is
// at end, whatever the value is.
type tok struct {
	kind  kind
	flags uint8
	lo    uint32 // a string: its contents, inside the quotes. A number: its literal
	hi    uint32
	n     uint32 // an object: members. An array: elements
	end   uint32
}

type parsed struct {
	src  string
	toks []tok
}

type parser struct {
	src  string
	pos  int
	toks []tok
}

// parse reads a whole document, strictly: RFC 8259 and nothing looser.
func parse(src string) (*parsed, *Error) { return parseAt(src, 0) }

// parseAt is parse for a fragment that will sit depth levels down in a larger
// document, so the depth limit counts the levels above it.
func parseAt(src string, depth int) (*parsed, *Error) {
	if uint64(len(src)) >= math.MaxUint32 {
		return nil, fail(ErrTooLarge, -1, "%d bytes is more than can be indexed", len(src))
	}
	p := &parser{src: src, toks: make([]tok, 0, len(src)/8+4)}
	p.skipSpace()
	if p.pos >= len(src) {
		return nil, fail(ErrSyntax, p.pos, "empty input")
	}
	if err := p.value(depth); err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.pos != len(src) {
		return nil, fail(ErrSyntax, p.pos, "data after the value")
	}
	return &parsed{src: src, toks: p.toks}, nil
}

func (p *parser) skipSpace() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) value(depth int) *Error {
	if p.pos >= len(p.src) {
		return fail(ErrSyntax, p.pos, "a value was expected")
	}
	switch c := p.src[p.pos]; {
	case c == '{':
		return p.object(depth)
	case c == '[':
		return p.array(depth)
	case c == '"':
		return p.str()
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	case c == 't':
		return p.literal("true", kTrue)
	case c == 'f':
		return p.literal("false", kFalse)
	case c == 'n':
		return p.literal("null", kNull)
	default:
		return fail(ErrSyntax, p.pos, "unexpected character %q where a value was expected", c)
	}
}

func (p *parser) literal(word string, k kind) *Error {
	if len(p.src)-p.pos < len(word) || p.src[p.pos:p.pos+len(word)] != word {
		return fail(ErrSyntax, p.pos, "expected %s", word)
	}
	p.toks = append(p.toks, tok{kind: k, end: uint32(len(p.toks) + 1)})
	p.pos += len(word)
	return nil
}

func (p *parser) object(depth int) *Error {
	if depth >= MaxDepth {
		return fail(ErrTooDeep, p.pos, "more than %d levels", MaxDepth)
	}
	idx := len(p.toks)
	p.toks = append(p.toks, tok{kind: kObject})
	p.pos++ // {
	p.skipSpace()
	n := 0
	if p.pos < len(p.src) && p.src[p.pos] == '}' {
		p.pos++
	} else {
		for {
			p.skipSpace()
			if p.pos >= len(p.src) || p.src[p.pos] != '"' {
				return fail(ErrSyntax, p.pos, "an object key was expected")
			}
			if err := p.str(); err != nil {
				return err
			}
			p.skipSpace()
			if p.pos >= len(p.src) || p.src[p.pos] != ':' {
				return fail(ErrSyntax, p.pos, "a colon was expected after the key")
			}
			p.pos++
			p.skipSpace()
			if err := p.value(depth + 1); err != nil {
				return err
			}
			n++
			p.skipSpace()
			if p.pos >= len(p.src) {
				return fail(ErrSyntax, p.pos, "the object is not closed")
			}
			if c := p.src[p.pos]; c == ',' {
				p.pos++
				continue
			} else if c == '}' {
				p.pos++
				break
			}
			return fail(ErrSyntax, p.pos, "a comma or a closing brace was expected")
		}
	}
	p.toks[idx].n = uint32(n)
	p.toks[idx].end = uint32(len(p.toks))
	return nil
}

func (p *parser) array(depth int) *Error {
	if depth >= MaxDepth {
		return fail(ErrTooDeep, p.pos, "more than %d levels", MaxDepth)
	}
	idx := len(p.toks)
	p.toks = append(p.toks, tok{kind: kArray})
	p.pos++ // [
	p.skipSpace()
	n := 0
	if p.pos < len(p.src) && p.src[p.pos] == ']' {
		p.pos++
	} else {
		for {
			p.skipSpace()
			if err := p.value(depth + 1); err != nil {
				return err
			}
			n++
			p.skipSpace()
			if p.pos >= len(p.src) {
				return fail(ErrSyntax, p.pos, "the array is not closed")
			}
			if c := p.src[p.pos]; c == ',' {
				p.pos++
				continue
			} else if c == ']' {
				p.pos++
				break
			}
			return fail(ErrSyntax, p.pos, "a comma or a closing bracket was expected")
		}
	}
	p.toks[idx].n = uint32(n)
	p.toks[idx].end = uint32(len(p.toks))
	return nil
}

// str reads a string, checking it is text as well as syntax: every escape well
// formed, surrogate escapes in pairs, the bytes UTF-8, no raw control character.
func (p *parser) str() *Error {
	start := p.pos
	p.pos++ // opening quote
	lo := p.pos
	var flags uint8
	for {
		if p.pos >= len(p.src) {
			return fail(ErrSyntax, start, "the string is not closed")
		}
		c := p.src[p.pos]
		switch {
		case c == '"':
			p.toks = append(p.toks, tok{kind: kString, flags: flags, lo: uint32(lo), hi: uint32(p.pos), end: uint32(len(p.toks) + 1)})
			p.pos++
			return nil
		case c < 0x20:
			return fail(ErrSyntax, p.pos, "a raw control character in a string must be escaped")
		case c == '\\':
			flags = fSpecial
			if err := p.escape(); err != nil {
				return err
			}
		case c < 0x80:
			p.pos++
		default:
			r, size := utf8.DecodeRuneInString(p.src[p.pos:])
			if r == utf8.RuneError && size <= 1 {
				return fail(ErrInvalidString, p.pos, "the bytes are not valid UTF-8")
			}
			if r == 0x2028 || r == 0x2029 {
				flags = fSpecial
			}
			p.pos += size
		}
	}
}

// escape reads one backslash escape, at p.pos, and checks it.
func (p *parser) escape() *Error {
	at := p.pos
	p.pos++ // backslash
	if p.pos >= len(p.src) {
		return fail(ErrSyntax, at, "the string is not closed")
	}
	switch p.src[p.pos] {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		p.pos++
		return nil
	case 'u':
		p.pos++
		unit, ok := hex4(p.src, p.pos)
		if !ok {
			return fail(ErrSyntax, at, "an escape needs four hex digits")
		}
		p.pos += 4
		switch {
		case unit >= 0xD800 && unit <= 0xDBFF: // a high surrogate: a low one must follow
			if p.pos+1 < len(p.src) && p.src[p.pos] == '\\' && p.src[p.pos+1] == 'u' {
				if low, ok := hex4(p.src, p.pos+2); ok && low >= 0xDC00 && low <= 0xDFFF {
					p.pos += 6
					return nil
				}
			}
			return fail(ErrInvalidString, at, "a high surrogate escape is not followed by a low one")
		case unit >= 0xDC00 && unit <= 0xDFFF:
			return fail(ErrInvalidString, at, "a low surrogate escape has no high one before it")
		}
		return nil
	default:
		return fail(ErrSyntax, at, "unknown escape %q", p.src[p.pos])
	}
}

func hex4(s string, at int) (rune, bool) {
	if at+4 > len(s) {
		return 0, false
	}
	var r rune
	for i := 0; i < 4; i++ {
		c := s[at+i]
		switch {
		case c >= '0' && c <= '9':
			r = r<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			r = r<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			r = r<<4 | rune(c-'A'+10)
		default:
			return 0, false
		}
	}
	return r, true
}

// maxExponentDigits keeps the exponent inside an int64 with room for the
// digits of the mantissa to be added to it.
const maxExponentDigits = 17

// number reads a number by the JSON grammar, which allows no leading zero, no
// plus sign, no bare dot, and needs a digit after a dot and after an exponent.
func (p *parser) number() *Error {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	if p.pos >= len(p.src) {
		return fail(ErrSyntax, start, "a number needs a digit")
	}
	switch c := p.src[p.pos]; {
	case c == '0':
		p.pos++
	case c >= '1' && c <= '9':
		for p.pos < len(p.src) && isDigit(p.src[p.pos]) {
			p.pos++
		}
	default:
		return fail(ErrSyntax, start, "a number needs a digit")
	}
	if p.pos < len(p.src) && p.src[p.pos] == '.' {
		p.pos++
		d := p.pos
		for p.pos < len(p.src) && isDigit(p.src[p.pos]) {
			p.pos++
		}
		if p.pos == d {
			return fail(ErrSyntax, start, "a digit is needed after the decimal point")
		}
	}
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}
		d := p.pos
		for p.pos < len(p.src) && isDigit(p.src[p.pos]) {
			p.pos++
		}
		if p.pos == d {
			return fail(ErrSyntax, start, "a digit is needed after the exponent")
		}
		digits := p.src[d:p.pos]
		for len(digits) > 1 && digits[0] == '0' {
			digits = digits[1:]
		}
		if len(digits) > maxExponentDigits {
			return fail(ErrNumberRange, start, "the exponent has %d digits", len(digits))
		}
	}
	p.toks = append(p.toks, tok{kind: kNumber, lo: uint32(start), hi: uint32(p.pos), end: uint32(len(p.toks) + 1)})
	return nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
