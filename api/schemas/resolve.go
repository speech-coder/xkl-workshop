package schemas

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
)

// lenient is how this package reads JSON it has not judged yet. A lone surrogate escape ("\ud800") is well-formed JSON
// but not a string anyone can store; encoding/json/v2 refuses it outright by default, as invalid JSON. Here it is read
// (as U+FFFD, as encoding/json always did) and left to the canonical form to refuse, with its own code and its own
// place in the document (invalid_string, 422), which is a better answer than "not JSON".
var lenient = jsontext.AllowInvalidUTF8(true)

// Why a document names no usable schema. The gateway turns each into a 422
// that points at the "schema" field (or at the document, for the first two);
// callers test with errors.Is.
var (
	// ErrNotJSON: the bytes are not one JSON value.
	ErrNotJSON = errors.New("not valid JSON")

	// ErrNotAnObject: valid JSON, but not an object, so it has no fields.
	ErrNotAnObject = errors.New("a document must be a JSON object")

	// ErrNoSchema: no top-level "schema" field.
	ErrNoSchema = errors.New(`no "schema" field`)

	// ErrBadSchemaField: "schema" is there but is not a non-empty string.
	ErrBadSchemaField = errors.New(`the "schema" field must be a non-empty string`)

	// ErrDuplicateSchema: "schema" appears twice at the top level. JSON allows
	// it and libraries disagree on which wins; a document that names two types
	// could be validated as one and indexed as the other.
	ErrDuplicateSchema = errors.New(`the "schema" field appears more than once`)

	// ErrAmbiguousSchema: a top-level key that is "schema" in every respect but
	// letter case ("SCHEMA", "Schema"). A case-insensitive reader, which a Go
	// struct tag is, takes it for the type field, and with both present the
	// later one wins; so one document would have two types depending on who
	// read it. It is refused rather than ignored.
	ErrAmbiguousSchema = errors.New(`a key that differs from "schema" only in letter case`)

	// ErrUnknownSchema: the id is well-formed but not in the registry.
	ErrUnknownSchema = errors.New("unknown schema")
)

// maxIDInError bounds how much of a document's id an error repeats. The id is
// whatever the document says, and an error may be logged or sent back, so a few
// megabytes of escapes must not become a few megabytes of message.
const maxIDInError = 64

// shorten cuts s to at most maxIDInError characters.
func shorten(s string) string {
	n := 0
	for i := range s {
		if n == maxIDInError {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

// Resolve finds the schema a document names.
func (r *Registry) Resolve(doc []byte) (Schema, error) {
	id, err := SchemaField(doc)
	if err != nil {
		return Schema{}, err
	}
	s, ok := r.byID[id]
	if !ok {
		return Schema{}, fmt.Errorf("%w: %q", ErrUnknownSchema, shorten(id))
	}
	return s, nil
}

// SchemaField returns the value of the top-level "schema" field.
//
// It reads the TOP LEVEL only. A "schema" key inside a nested object is data,
// not the document's type, and a reader that found it there would let a
// document smuggle in a type it was never meant to have. It reads the whole
// object to the end, so the document must be one well-formed JSON value, and
// nothing may follow it.
//
// Cost: each member's value is copied while it is read, so memory is a few
// times the size of the document. The gateway's size limit applies before this
// is called (design 04), and is what bounds it.
func SchemaField(doc []byte) (string, error) {
	var (
		id    string
		found bool
	)
	err := scanObject(doc, func(key string, raw jsontext.Value) error {
		// The key has been unescaped by the decoder, so "sch\u0065ma" is
		// "schema", as it is to every JSON reader.
		if key != "schema" {
			if strings.EqualFold(key, "schema") {
				return ErrAmbiguousSchema
			}
			return nil
		}
		if found {
			return ErrDuplicateSchema
		}
		found = true
		if err := json.Unmarshal(raw, &id, lenient); err != nil {
			return ErrBadSchemaField // a number, an object, null...
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNoSchema
	}
	if id == "" {
		return "", ErrBadSchemaField // "" or null
	}
	return id, nil
}

// scanObject walks the members of the JSON object doc, in order, calling visit
// with each key (unescaped) and its raw value, and checks that doc is exactly
// one object with nothing after it. visit may stop the walk by returning an
// error, which is returned as it is.
func scanObject(doc []byte, visit func(key string, raw jsontext.Value) error) error {
	// Duplicate names are the callers' to judge (a repeated "schema" is ErrDuplicateSchema, a repeated field is
	// refused by fieldsOf), so the decoder does not stop at them.
	dec := jsontext.NewDecoder(bytes.NewReader(doc), jsontext.AllowDuplicateNames(true), lenient)

	tok, err := dec.ReadToken()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotJSON, err)
	}
	if tok.Kind() != '{' {
		return ErrNotAnObject
	}
	for dec.PeekKind() != '}' {
		keyTok, err := dec.ReadToken()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrNotJSON, err)
		}
		key := keyTok.String() // an object key is always a string, unescaped
		raw, err := dec.ReadValue()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrNotJSON, err)
		}
		// the value is valid only until the next read: it is kept
		if err := visit(key, raw.Clone()); err != nil {
			return err
		}
	}
	if _, err := dec.ReadToken(); err != nil { // the closing brace
		return fmt.Errorf("%w: %v", ErrNotJSON, err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: data after the object", ErrNotJSON)
	}
	return nil
}

// fieldsOf returns the members of a JSON object by key, and refuses one that
// names a key twice: which copy a reader takes is up to the reader, and a
// schema read one way by this registry and another by the validator would
// check documents against something nobody wrote.
func fieldsOf(raw jsontext.Value) (map[string]jsontext.Value, error) {
	fields := make(map[string]jsontext.Value)
	err := scanObject(raw, func(key string, v jsontext.Value) error {
		if _, dup := fields[key]; dup {
			return fmt.Errorf("the key %q appears more than once", key)
		}
		fields[key] = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return fields, nil
}
