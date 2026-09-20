package canonical

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// spaces is the longest indentation there can be.
var spaces = strings.Repeat(" ", 2*(MaxDepth+2))

// member is one object member waiting to be written: its decoded key, and where
// its value is.
type member struct {
	key    string
	p      *parsed
	val    int    // the value's index on p's tape
	keyOff uint32 // where the key starts in p.src, for an error
}

type emitter struct {
	out     []byte
	limit   int
	err     *Error
	main    *parsed // the document; offsets in any other source are not its offsets
	scratch []byte  // the digits of a number, reused
}

// ok reports whether to go on: no error yet, and the output still within its
// limit. It is checked once per member and element, so a document cannot make
// the output run far past the limit before it is noticed.
func (e *emitter) ok() bool {
	if e.err != nil {
		return false
	}
	if len(e.out) > e.limit {
		e.err = fail(ErrTooLarge, -1, "the canonical form would be more than %d bytes", e.limit)
		return false
	}
	return true
}

// newline starts a line at the given depth.
func (e *emitter) newline(depth int) {
	e.out = append(e.out, '\n')
	e.out = append(e.out, spaces[:2*depth]...)
}

func (e *emitter) value(p *parsed, i, depth int) {
	t := p.toks[i]
	switch t.kind {
	case kString:
		e.rawString(p.src[t.lo:t.hi], t.flags&fSpecial != 0)
	case kNumber:
		e.out = appendNumber(e.out, &e.scratch, p.src[t.lo:t.hi])
	case kTrue:
		e.out = append(e.out, "true"...)
	case kFalse:
		e.out = append(e.out, "false"...)
	case kNull:
		e.out = append(e.out, "null"...)
	case kArray:
		e.array(p, i, depth)
	case kObject:
		e.object(p, i, depth)
	}
}

// rawString writes a string as it appears in the input. Nearly all of them are
// already canonical and are copied; only one with an escape or a line separator
// is decoded and written again.
func (e *emitter) rawString(raw string, special bool) {
	if !special {
		e.out = append(e.out, '"')
		e.out = append(e.out, raw...)
		e.out = append(e.out, '"')
		return
	}
	e.out = appendEncoded(e.out, decode(raw))
}

func (e *emitter) array(p *parsed, i, depth int) {
	t := p.toks[i]
	if t.n == 0 {
		e.out = append(e.out, "[]"...)
		return
	}
	e.out = append(e.out, '[')
	j := i + 1
	for k := uint32(0); k < t.n; k++ {
		if k > 0 {
			e.out = append(e.out, ',')
		}
		e.newline(depth + 1)
		e.value(p, j, depth+1)
		if !e.ok() {
			return
		}
		j = int(p.toks[j].end)
	}
	e.newline(depth)
	e.out = append(e.out, ']')
}

func (e *emitter) object(p *parsed, i, depth int) {
	t := p.toks[i]
	members := make([]member, 0, t.n)
	j := i + 1
	for k := uint32(0); k < t.n; k++ {
		kt := p.toks[j]
		raw := p.src[kt.lo:kt.hi]
		if kt.flags&fSpecial != 0 {
			raw = decode(raw)
		}
		members = append(members, member{key: raw, p: p, val: j + 1, keyOff: kt.lo})
		j = int(p.toks[j+1].end)
	}
	e.members(members, depth)
}

// members writes object members in key order. It is where a key named twice is
// found, because sorting puts the two next to each other.
func (e *emitter) members(ms []member, depth int) {
	if len(ms) == 0 {
		e.out = append(e.out, "{}"...)
		return
	}
	slices.SortFunc(ms, func(a, b member) int { return strings.Compare(a.key, b.key) })
	for i := 1; i < len(ms); i++ {
		if ms[i].key == ms[i-1].key {
			// Report the later of the two, which is the repeat.
			off := int(max(ms[i].keyOff, ms[i-1].keyOff)) - 1
			if ms[i].p != e.main {
				off = -1 // inside a Set value, not the document
			}
			e.err = fail(ErrDuplicateKey, off, "the key %q appears more than once", shorten(ms[i].key))
			return
		}
	}
	e.out = append(e.out, '{')
	for i, m := range ms {
		if i > 0 {
			e.out = append(e.out, ',')
		}
		e.newline(depth + 1)
		e.out = appendEncoded(e.out, m.key)
		e.out = append(e.out, ':', ' ')
		e.value(m.p, m.val, depth+1)
		if !e.ok() {
			return
		}
	}
	e.newline(depth)
	e.out = append(e.out, '}')
}

// top writes the top-level object of p with Options applied.
func (e *emitter) top(p *parsed, opts Options) *Error {
	root := p.toks[0]
	if root.kind != kObject {
		off := 0
		for off < len(p.src) && strings.IndexByte(" \t\n\r", p.src[off]) >= 0 {
			off++
		}
		return fail(ErrNotObject, off, "Omit and Set need an object")
	}
	omit := make(map[string]bool, len(opts.Omit)+len(opts.Set))
	for _, k := range opts.Omit {
		omit[k] = true
	}
	for _, m := range opts.Set {
		omit[m.Key] = true // replaced
	}
	var ms []member
	j := 1
	for k := uint32(0); k < root.n; k++ {
		kt := p.toks[j]
		key := p.src[kt.lo:kt.hi]
		if kt.flags&fSpecial != 0 {
			key = decode(key)
		}
		if !omit[key] {
			ms = append(ms, member{key: key, p: p, val: j + 1, keyOff: kt.lo})
		} else {
			// A value left out is still part of the document: a duplicate key
			// or an oversized number inside it must not be a way to hide it.
			// It is written into a scratch buffer and thrown away.
			probe := &emitter{main: p, limit: e.limit}
			probe.value(p, j+1, 1)
			if probe.err != nil {
				return probe.err
			}
		}
		j = int(p.toks[j+1].end)
	}
	// An omitted key that appears twice is still a duplicate: leaving it out
	// must not be a way to hide it.
	seen := map[string]bool{}
	j = 1
	for k := uint32(0); k < root.n; k++ {
		kt := p.toks[j]
		key := p.src[kt.lo:kt.hi]
		if kt.flags&fSpecial != 0 {
			key = decode(key)
		}
		if seen[key] {
			return fail(ErrDuplicateKey, int(kt.lo)-1, "the key %q appears more than once", shorten(key))
		}
		seen[key] = true
		j = int(p.toks[j+1].end)
	}
	set := map[string]bool{}
	for _, m := range opts.Set {
		if !utf8.ValidString(m.Key) {
			return fail(ErrInvalidString, -1, "a key to set is not valid UTF-8")
		}
		if set[m.Key] {
			return fail(ErrDuplicateKey, -1, "the key %q is set twice", shorten(m.Key))
		}
		set[m.Key] = true
		sp, err := parseAt(string(m.Value), 1)
		if err != nil {
			return &Error{Err: err.Err, Offset: -1, Detail: "the value for " + shorten(m.Key) + ": " + err.Detail}
		}
		ms = append(ms, member{key: m.Key, p: sp, val: 0})
	}
	e.members(ms, 0)
	return nil
}

// shorten cuts a key quoted in an error to a length a person can read.
func shorten(s string) string {
	const max = 64
	n := 0
	for i := range s {
		if n == max {
			return s[:i] + "..."
		}
		n++
	}
	return s
}
