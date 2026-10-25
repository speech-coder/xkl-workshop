package schemas

import (
	"bytes"
	"encoding/json/jsontext"
	"slices"
	"strconv"
	"strings"
)

// Limits on a number literal. Nothing a schema asks for needs more: samples are
// integers within 2^53, and a literal with an exponent beyond 400 is not a
// finite IEEE-754 double (JavaScript reads it as Infinity or 0). The validator
// compares numbers EXACTLY, which is how 9007199254740993 is told from
// 9007199254740992, and an exact parse of 1e999999 costs tens of milliseconds
// and megabytes for a nine-byte literal; a document of a hundred thousand of
// them would be a lever on the server. They are refused before the schema sees
// them.
const (
	maxNumberChars = 400
	maxExponent    = 400
)

// numberTooWild reports whether a number literal is beyond what any reader
// could hold, and so is refused.
func numberTooWild(lit string) bool {
	if len(lit) > maxNumberChars {
		return true
	}
	i := strings.IndexAny(lit, "eE")
	if i < 0 {
		return false
	}
	exp := strings.TrimLeft(lit[i+1:], "+-")
	exp = strings.TrimLeft(exp, "0")
	if len(exp) > 3 { // 1000 or more
		return true
	}
	n, err := strconv.Atoi(exp)
	return err == nil && n > maxExponent
}

// maxDepth is how deep a document may nest before the scan gives up. It is the
// depth encoding/json itself allows, so a document the rest of the pipeline can
// read is never refused here, and one it cannot is not walked.
const maxDepth = 10000

// setThreshold is how many keys an object may have before its keys are also
// held in a set. Below it a linear look over a few strings is cheaper than a
// map, and most objects are small; above it a lookup must not be quadratic.
const setThreshold = 32

// scan reports what is wrong with a document that no schema keyword can see:
// an object that names a key more than once, a number no reader could hold, and
// nesting deeper than a reader should have to cope with. Each is reported at
// its own location.
//
// A duplicate key: JSON permits it and says nothing about which copy counts.
// Go and JavaScript take the last, some readers the first, some refuse; so a
// document with two "tiers" could be validated as one and indexed or displayed
// as the other. Refusing it makes one document mean one thing to every reader.
//
// refuse is true if the document holds a number no reader could hold, or nests
// too deep: the caller must not hand such a document to the validator, which is
// the very work being refused. It is set wherever in the document the cause is,
// however many other problems were found first.
//
// The cost is linear in the document and the memory in its nesting depth:
// one small frame per open container and one string per open key. A frame does
// not hold the pointer to itself. That was the first version, and at depth d it
// held O(d squared) bytes, so a 20 KB document of nested arrays cost 100 MB;
// the pointer is now built from the open frames, only when a problem is
// emitted, and at most MaxProblems+1 of each kind are.
//
// doc must already be known to be well-formed JSON; on anything else the scan
// stops and reports what it found so far.
func scan(doc []byte) (problems []Problem, refuse bool) {
	type frame struct {
		object   bool
		keyStart int                 // where this object's keys begin in keys
		index    int                 // an array: the element being read
		key      string              // an object: the member being read
		wantKey  bool                // an object: the next token is a key
		set      map[string]struct{} // built once there are many keys
	}
	var (
		// Duplicate names are what this function REPORTS, so the decoder must not stop at the first one.
		dec   = jsontext.NewDecoder(bytes.NewReader(doc), jsontext.AllowDuplicateNames(true), lenient)
		stack []frame
		keys  []string // the keys of every OPEN object, one segment each
		dups  int
		wild  int
	)

	// pathOf is the pointer to the value being read, or with last set, to the
	// member named last of the container being read.
	pathOf := func(last string, useLast bool) string {
		var b strings.Builder
		for i, f := range stack {
			b.WriteByte('/')
			switch {
			case useLast && i == len(stack)-1:
				b.WriteString(escapeToken(last))
			case f.object:
				b.WriteString(escapeToken(f.key))
			default:
				b.WriteString(strconv.Itoa(f.index))
			}
		}
		return b.String()
	}
	valueDone := func() {
		if len(stack) == 0 {
			return
		}
		top := &stack[len(stack)-1]
		if top.object {
			top.wantKey = true
		} else {
			top.index++
		}
	}
	closeContainer := func() {
		top := stack[len(stack)-1]
		if top.object {
			keys = keys[:top.keyStart]
		}
		stack = stack[:len(stack)-1]
		valueDone()
	}

	for {
		// A number token's text is the literal as written, so it can be judged before it is parsed.
		tok, err := dec.ReadToken()
		if err != nil {
			return problems, refuse // not well-formed: not this function's to report
		}
		if n := len(stack); n > 0 && stack[n-1].object && stack[n-1].wantKey {
			top := &stack[n-1]
			if tok.Kind() == '}' {
				closeContainer()
				continue
			}
			key := tok.String()
			seen := false
			if top.set != nil {
				_, seen = top.set[key]
			} else {
				if slices.Contains(keys[top.keyStart:], key) {
					seen = true
				}
			}
			if seen {
				if dups++; dups <= MaxProblems+1 {
					problems = append(problems, Problem{
						Pointer: pathOf(key, true),
						Code:    CodeDuplicateKey,
						Message: "the key " + strconv.Quote(clip(key, maxKeyInMessage)) + " appears more than once in this object",
					})
				}
			}
			keys = append(keys, key)
			if top.set != nil {
				top.set[key] = struct{}{}
			} else if len(keys)-top.keyStart > setThreshold {
				top.set = make(map[string]struct{}, 2*setThreshold)
				for _, k := range keys[top.keyStart:] {
					top.set[k] = struct{}{}
				}
			}
			top.key = key
			top.wantKey = false
			continue
		}
		switch kind := tok.Kind(); kind {
		case '{', '[':
			if len(stack) >= maxDepth {
				return append(problems, Problem{Code: CodeTooDeep, Message: "the document is nested too deeply"}), true
			}
			stack = append(stack, frame{object: kind == '{', keyStart: len(keys), wantKey: kind == '{'})
		case '}', ']':
			closeContainer()
		case '0':
			if numberTooWild(tok.String()) {
				refuse = true
				if wild++; wild <= MaxProblems+1 {
					problems = append(problems, Problem{
						Pointer: pathOf("", false),
						Code:    CodeNumberOutOfRange,
						Message: "this number is outside what any reader can hold",
					})
				}
			}
			valueDone()
		default:
			valueDone()
		}
	}
}
