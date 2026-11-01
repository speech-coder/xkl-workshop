// Package schemas is the registry of the JSON Schemas that stored documents
// are validated against, and the validator that applies them.
//
// Design 04: a JSON object names its type in a top-level "schema" field
// ("xkl.annotation/1"), and the gateway rejects an object that names none, or
// an unknown one, before looking at anything else. Resolve finds the schema a
// document names and says why not when it cannot. Validate then checks the
// document against it and returns every problem, each as a JSON Pointer to
// where the document is wrong, never just the first.
//
// Validation is of STRUCTURE only. A rule that relates two fields (an interval
// starts before it ends, a child lies inside its parent) cannot be said in JSON
// Schema and runs in the client (design 07); the server enforces what the
// schema says and nothing else.
//
// The starting set is built into the binary (Builtin). The schemas live in the xkl-schemas repository, apart from
// this program (W85), where they are generated from their Zod definitions; scripts/sync-schemas.sh copies them into
// data/ because a Go embed cannot reach outside its own module, and drift_test.go fails if the copies ever differ
// from xkl-schemas, so the gateway cannot quietly validate against yesterday's schema. The same fixtures that test the
// TypeScript side (copied to fixtures/) are run through this validator: the Go half of the equivalence gate.
package schemas

import (
	"embed"
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed data/*.schema.json
var builtinFS embed.FS

// draft is the dialect every schema must declare. The validator (next slice)
// is configured for it, and a schema that says otherwise would be read in a
// way its author did not intend.
const draft = "https://json-schema.org/draft/2020-12/schema"

// idPattern is the form of a schema id: a name, a slash and a version, as W8
// already wrote them (xkl.tiers/1). The same pattern is tested in the Zod
// package, so the two cannot disagree about what an id looks like.
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]*/[1-9][0-9]*$`)

// Schema is one published JSON Schema.
type Schema struct {
	// ID is what a document's "schema" field says: "xkl.annotation/1".
	ID string

	// URI is the schema's $id, which other schemas would refer to it by.
	URI string

	Title string

	// JSON is the text of the JSON Schema, for the validator to compile. It is
	// shared; do not modify it.
	JSON []byte
}

// Registry is a set of schemas, looked up by id. It is immutable once built,
// so it is safe to share between goroutines.
type Registry struct {
	byID     map[string]Schema
	compiled map[string]*jsonschema.Schema
	ids      []string
}

// New builds a registry from every *.schema.json at the top of fsys.
//
// It is strict, because a schema that loads wrongly fails later and far away,
// as a document refused or accepted for no visible reason: each file must be
// JSON, declare draft 2020-12, have an $id, and require a "schema" field equal
// to a well-formed id that ends the $id; and no two files may claim one id.
func New(fsys fs.FS) (*Registry, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read schemas: %w", err)
	}
	r := &Registry{byID: make(map[string]Schema), compiled: make(map[string]*jsonschema.Schema)}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".schema.json") {
			continue
		}
		raw, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("read schema %s: %w", e.Name(), err)
		}
		s, err := parse(raw)
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", e.Name(), err)
		}
		if prev, dup := r.byID[s.ID]; dup {
			return nil, fmt.Errorf("schema %s: id %q is already taken by %s", e.Name(), s.ID, prev.URI)
		}
		compiled, err := compile(s)
		if err != nil {
			return nil, fmt.Errorf("schema %s does not compile: %w", e.Name(), err)
		}
		r.byID[s.ID] = s
		r.compiled[s.ID] = compiled
		r.ids = append(r.ids, s.ID)
	}
	sort.Strings(r.ids)
	return r, nil
}

// parse reads the few fields the registry needs and checks them.
//
// Keys are read EXACTLY, and a key named twice is refused. Decoding into a
// struct would match "$ID" to "$id" and let the last duplicate win, so a file
// could load here as one thing and be compiled by the validator, which reads
// keys exactly, as another.
func parse(raw []byte) (Schema, error) {
	top, err := fieldsOf(raw)
	if err != nil {
		return Schema{}, fmt.Errorf("not a JSON object with distinct keys: %w", err)
	}
	str := func(key string) string {
		var v string
		if r, ok := top[key]; ok {
			_ = json.Unmarshal(r, &v, lenient) // not a string reads as empty, and is refused below
		}
		return v
	}
	props, err := fieldsOf(top["properties"])
	if err != nil {
		return Schema{}, fmt.Errorf(`"properties" is missing or not an object with distinct keys: %w`, err)
	}
	field, err := fieldsOf(props["schema"])
	if err != nil {
		return Schema{}, fmt.Errorf(`"properties.schema" is missing or not an object with distinct keys: %w`, err)
	}
	var id string
	if r, ok := field["const"]; ok {
		_ = json.Unmarshal(r, &id, lenient)
	}
	var required []string
	_ = json.Unmarshal(top["required"], &required, lenient)
	requiresSchema := false
	for _, name := range required {
		requiresSchema = requiresSchema || name == "schema"
	}

	uri := str("$id")
	switch {
	case str("$schema") != draft:
		return Schema{}, fmt.Errorf("declares %q, want %q", str("$schema"), draft)
	case uri == "":
		return Schema{}, fmt.Errorf("has no $id")
	case id == "":
		return Schema{}, fmt.Errorf(`does not require a "schema" field with a fixed value`)
	case !idPattern.MatchString(id):
		return Schema{}, fmt.Errorf("id %q is not of the form name/version", id)
	case !strings.HasSuffix(uri, "/"+id):
		// A copy-and-paste slip between two schemas shows up here.
		return Schema{}, fmt.Errorf("$id %q does not end in its id %q", uri, id)
	case !requiresSchema:
		return Schema{}, fmt.Errorf(`does not list "schema" as required`)
	}
	return Schema{ID: id, URI: uri, Title: str("title"), JSON: raw}, nil
}

// Lookup returns the schema with the given id.
func (r *Registry) Lookup(id string) (Schema, bool) {
	s, ok := r.byID[id]
	return s, ok
}

// IDs lists every id, sorted.
func (r *Registry) IDs() []string {
	return append([]string(nil), r.ids...)
}

var (
	builtinOnce sync.Once
	builtin     *Registry
	builtinErr  error
)

// Builtin is the registry of the schemas built into the binary.
//
// It panics if the embedded set is malformed. That cannot happen at run time:
// the files are fixed when the binary is built, and a test loads them, so a
// panic here means a schema was committed that the loader rejects, and the
// right place to learn that is the first test run, not a request.
func Builtin() *Registry {
	builtinOnce.Do(func() {
		sub, err := fs.Sub(builtinFS, "data")
		if err != nil {
			builtinErr = err
			return
		}
		builtin, builtinErr = New(sub)
	})
	if builtinErr != nil {
		panic(fmt.Sprintf("the built-in schemas are malformed: %v", builtinErr))
	}
	return builtin
}
