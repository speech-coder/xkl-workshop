package schemas

import (
	"bytes"
	"encoding/json/jsontext"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// schema returns the text of a minimal well-formed schema.
func schema(id string) string {
	return `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
		`"$id":"https://schemas.example/` + id + `","title":"t",` +
		`"type":"object","properties":{"schema":{"type":"string","const":"` + id + `"}},"required":["schema"]}`
}

func TestBuiltinHasTheStartingSet(t *testing.T) {
	r := Builtin()
	want := []string{"xkl.annotation-schema/1", "xkl.annotation/1", "xkl.recording-meta/1"}
	if got := r.IDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("IDs = %v, want %v", got, want)
	}
	for _, id := range want {
		s, ok := r.Lookup(id)
		if !ok {
			t.Fatalf("Lookup(%q) failed", id)
		}
		if s.ID != id || s.Title == "" || !strings.HasSuffix(s.URI, "/"+id) {
			t.Errorf("%s: %+v", id, Schema{ID: s.ID, URI: s.URI, Title: s.Title})
		}
		if !jsontext.Value(s.JSON).IsValid() {
			t.Errorf("%s: JSON is not valid", id)
		}
	}
	if _, ok := r.Lookup("xkl.annotation/2"); ok {
		t.Error("looked up a version that does not exist")
	}
	if _, ok := r.Lookup(""); ok {
		t.Error("looked up the empty id")
	}
}

func TestIDsIsACopy(t *testing.T) {
	r := Builtin()
	ids := r.IDs()
	ids[0] = "tampered"
	if r.IDs()[0] == "tampered" {
		t.Error("IDs returned the registry's own slice")
	}
}

// The test that stops the gateway validating against yesterday's schema. The
// Zod package is the source and these are copies, so a change there without
// `go generate ./schemas` must be a red test here.
func TestEmbeddedSchemasAreTheGeneratedOnes(t *testing.T) {
	src := filepath.Join("..", "..", "packages", "annotation-schema", "schemas")
	entries, err := os.ReadDir(src)
	if err != nil {
		// Failing, not skipping: a drift check that quietly does not run is
		// worse than none, because it reads as a pass.
		t.Fatalf("cannot read the generated schemas at %s: %v", src, err)
	}
	var names []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".schema.json") {
			continue
		}
		names = append(names, e.Name())
		original, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		copied, err := builtinFS.ReadFile("data/" + e.Name())
		if err != nil {
			t.Errorf("%s is generated but not embedded: run `go generate ./schemas` from api/", e.Name())
			continue
		}
		if !bytes.Equal(original, copied) {
			t.Errorf("%s differs from packages/annotation-schema/schemas: run `bun run generate` there, then `go generate ./schemas` from api/", e.Name())
		}
	}
	if len(names) == 0 {
		t.Fatalf("no generated schemas found in %s", src)
	}
	embedded, err := builtinFS.ReadDir("data")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range embedded {
		found := false
		for _, n := range names {
			found = found || n == e.Name()
		}
		if !found {
			t.Errorf("%s is embedded but no longer generated: run `go generate ./schemas` from api/", e.Name())
		}
	}
}

func TestNewRefusesAMalformedSchema(t *testing.T) {
	const ok = "https://json-schema.org/draft/2020-12/schema"
	cases := map[string]string{
		"not JSON":         `{"$schema":`,
		"wrong draft":      `{"$schema":"http://json-schema.org/draft-07/schema#","$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.a/1"}}}`,
		"no draft":         `{"$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.a/1"}}}`,
		"no $id":           `{"$schema":"` + ok + `","properties":{"schema":{"const":"xkl.a/1"}}}`,
		"no schema field":  `{"$schema":"` + ok + `","$id":"https://x/xkl.a/1","properties":{}}`,
		"id without slash": `{"$schema":"` + ok + `","$id":"https://x/xkl.a","properties":{"schema":{"const":"xkl.a"}}}`,
		"version zero":     `{"$schema":"` + ok + `","$id":"https://x/xkl.a/0","properties":{"schema":{"const":"xkl.a/0"}}}`,
		"upper case id":    `{"$schema":"` + ok + `","$id":"https://x/Xkl.a/1","properties":{"schema":{"const":"Xkl.a/1"}}}`,
		"$id of another":   `{"$schema":"` + ok + `","$id":"https://x/xkl.b/1","properties":{"schema":{"const":"xkl.a/1"}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := New(fstest.MapFS{"x.schema.json": {Data: []byte(body)}})
			if err == nil {
				t.Errorf("accepted a schema that is %s", name)
			}
		})
	}
}

func TestNewRefusesTwoSchemasClaimingOneID(t *testing.T) {
	_, err := New(fstest.MapFS{
		"a.schema.json": {Data: []byte(schema("xkl.thing/1"))},
		"b.schema.json": {Data: []byte(schema("xkl.thing/1"))},
	})
	if err == nil || !strings.Contains(err.Error(), "already taken") {
		t.Errorf("err = %v, want a duplicate-id error", err)
	}
}

func TestNewReadsOnlySchemaFilesAtTheTop(t *testing.T) {
	r, err := New(fstest.MapFS{
		"good.schema.json":     {Data: []byte(schema("xkl.good/1"))},
		"README.md":            {Data: []byte("not a schema")},
		"notes.json":           {Data: []byte("{")}, // JSON, but not a .schema.json
		"sub/deep.schema.json": {Data: []byte("{")}, // below the top: not read
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.IDs(); !reflect.DeepEqual(got, []string{"xkl.good/1"}) {
		t.Errorf("IDs = %v", got)
	}
}

func TestAnEmptyRegistryIsValidAndFindsNothing(t *testing.T) {
	r, err := New(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.IDs()) != 0 {
		t.Errorf("IDs = %v", r.IDs())
	}
	if _, err := r.Resolve([]byte(`{"schema":"xkl.annotation/1"}`)); err == nil {
		t.Error("resolved against an empty registry")
	}
}

func TestOtherSchemasCanBePublishedAlongsideTheBuiltinSet(t *testing.T) {
	// The operator can publish more (design 04); New is how, and it takes any
	// file system. A registry of only the operator's set resolves its own.
	r, err := New(fstest.MapFS{"x.schema.json": {Data: []byte(schema("acme.thing/3"))}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := r.Resolve([]byte(`{"schema":"acme.thing/3"}`))
	if err != nil || s.ID != "acme.thing/3" {
		t.Errorf("Resolve = %+v, %v", s, err)
	}
}
