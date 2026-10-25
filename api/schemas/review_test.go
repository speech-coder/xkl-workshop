package schemas

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// Findings from an independent review of this package (PR #6), each written as
// a test first so the defect is seen to exist before it is fixed. Escapes are
// built with a variable, not typed as a backslash-u sequence, so no tool can
// turn them into the character they stand for before the test runs.
const bs = "\\"

func esc(hex string) string { return bs + "u" + hex }

// Finding 1: a case-insensitive reader (a Go struct tag, for one) takes
// SCHEMA for schema, and with both present the later key wins. SchemaField
// compared exactly, so one document had two types depending on who read it.
func TestAKeyThatDiffersOnlyInCaseIsAmbiguousNotIgnored(t *testing.T) {
	for _, doc := range []string{
		`{"schema":"xkl.annotation/1","SCHEMA":"xkl.recording-meta/1"}`,
		`{"Schema":"xkl.recording-meta/1","schema":"xkl.annotation/1"}`,
		`{"SCHEMA":"xkl.annotation/1"}`,
		"{\"\u017fchema\":\"xkl.annotation/1\"}",              // long s folds to s
		"{\"" + esc("0053") + "chema\":\"xkl.annotation/1\"}", // escaped capital S
	} {
		if _, err := Builtin().Resolve([]byte(doc)); !errors.Is(err, ErrAmbiguousSchema) {
			t.Errorf("Resolve(%s) = %v, want ErrAmbiguousSchema", doc, err)
		}
	}
}

// The hazard that makes that worth refusing: Go's own struct decoding reads
// this document as the OTHER type. Shown here so the reason is on record.
func TestTheHazardIsReal(t *testing.T) {
	doc := []byte(`{"schema":"xkl.annotation/1","SCHEMA":"xkl.recording-meta/1"}`)
	var v struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(doc, &v); err != nil {
		t.Fatal(err)
	}
	if v.Schema != "xkl.recording-meta/1" {
		t.Skipf("this Go version no longer folds case here: %q", v.Schema)
	}
}

// Whatever Resolve accepts, a Go struct decode must read the same type. This
// is the property the refusal above exists to keep.
func TestEveryAcceptedDocumentIsReadTheSameWayByAStructDecode(t *testing.T) {
	for _, doc := range []string{
		`{"schema":"xkl.annotation/1"}`,
		`{"a":1,"schema":"xkl.annotation/1","b":[{"schema":"x"}]}`,
		"{\"" + esc("0073") + "chema\":\"xkl.annotation/1\"}",
		"{\"schema\":\"xkl.annotation" + esc("002f") + "1\"}",
		`{"nested":{"SCHEMA":"x"},"schema":"xkl.recording-meta/1"}`,
	} {
		id, err := SchemaField([]byte(doc))
		if err != nil {
			t.Errorf("SchemaField(%s) = %v", doc, err)
			continue
		}
		var v struct {
			Schema string `json:"schema"`
		}
		if err := json.Unmarshal([]byte(doc), &v); err != nil {
			t.Fatal(err)
		}
		if v.Schema != id {
			t.Errorf("%s: SchemaField says %q but a struct decode says %q", doc, id, v.Schema)
		}
	}
}

// Finding 3: the escape tests had no escapes in them. These do.
func TestRealEscapesInTheKeyAndTheValue(t *testing.T) {
	r := Builtin()
	ok := map[string]string{
		"an escaped key alone":          "{\"" + esc("0073") + "chema\":\"xkl.annotation/1\"}",
		"every letter of the key":       "{\"" + esc("0073") + esc("0063") + esc("0068") + esc("0065") + esc("006d") + esc("0061") + "\":\"xkl.annotation/1\"}",
		"an escaped slash in the value": "{\"schema\":\"xkl.annotation" + esc("002f") + "1\"}",
		"an escaped dot in the value":   "{\"schema\":\"xkl" + esc("002e") + "annotation/1\"}",
	}
	// A guard against the weakness itself: a document in this test that has no
	// backslash in it has lost its escape (a tool, an editor or a refactor can
	// quietly turn one into the character it stands for), and would then test
	// the plain case while claiming to test the escaped one.
	for name, doc := range ok {
		if !strings.Contains(doc, bs) {
			t.Errorf("%s: the document contains no escape, so it tests nothing about escapes: %s", name, doc)
		}
	}
	for name, doc := range ok {
		if s, err := r.Resolve([]byte(doc)); err != nil || s.ID != "xkl.annotation/1" {
			t.Errorf("%s: Resolve(%s) = %v, %v", name, doc, s.ID, err)
		}
	}
	refused := map[string]struct {
		doc  string
		want error
	}{
		"escaped first copy, then plain": {"{\"" + esc("0073") + "chema\":\"xkl.annotation/1\",\"schema\":\"xkl.recording-meta/1\"}", ErrDuplicateSchema},
		"plain first copy, then escaped": {"{\"schema\":\"xkl.annotation/1\",\"" + esc("0073") + "chema\":\"xkl.recording-meta/1\"}", ErrDuplicateSchema},
		"a bad escape in a key":          {"{\"sch" + esc("00ZZ") + "ma\":\"xkl.annotation/1\"}", ErrNotJSON},
		"a short escape":                 {"{\"sch" + esc("00") + "\":\"xkl.annotation/1\"}", ErrNotJSON},
		"a value with a NUL escape":      {"{\"schema\":\"xkl.annotation/1" + esc("0000") + "\"}", ErrUnknownSchema},
		"a lone surrogate in a value":    {"{\"schema\":\"" + esc("d800") + "\"}", ErrUnknownSchema},
	}
	for name, c := range refused {
		if !strings.Contains(c.doc, bs) {
			t.Errorf("%s: the document contains no escape, so it tests nothing about escapes: %s", name, c.doc)
		}
		if _, err := r.Resolve([]byte(c.doc)); !errors.Is(err, c.want) {
			t.Errorf("%s: Resolve(%s) = %v, want %v", name, c.doc, err, c.want)
		}
	}
}

// Finding 4: the error repeated an id of any length, quoted, so a few MB of
// escapes became a few MB of error that a caller might log or return.
func TestAnUnknownIDIsTruncatedInTheError(t *testing.T) {
	huge := strings.Repeat(esc("0001"), 300000) // 1.8 MB of JSON, 300000 control characters
	_, err := Builtin().Resolve([]byte(`{"schema":"` + huge + `"}`))
	if !errors.Is(err, ErrUnknownSchema) {
		t.Fatalf("err = %v", err)
	}
	if n := len(err.Error()); n > 300 {
		t.Errorf("the error is %d bytes long; it must stay short whatever the id", n)
	}
	short := Builtin()
	_, err = short.Resolve([]byte(`{"schema":"xkl.annotation/9"}`))
	if err == nil || !strings.Contains(err.Error(), "xkl.annotation/9") {
		t.Errorf("a normal id must still be named in full: %v", err)
	}
}

// Finding 2: the loader decoded into a struct, which matches field names
// without regard to case and lets the last duplicate win, so a file could load
// as one thing and be compiled by the validator as another.
func TestTheLoaderReadsKeysExactlyAndRefusesDuplicates(t *testing.T) {
	const good = `"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","type":"object",` +
		`"properties":{"schema":{"const":"xkl.a/1"}},"required":["schema"]`
	if _, err := New(fstest.MapFS{"a.schema.json": {Data: []byte("{" + good + "}")}}); err != nil {
		t.Fatalf("the control schema must load: %v", err)
	}
	cases := map[string]string{
		"duplicate $id":         `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.b/1","$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.a/1"}},"required":["schema"]}`,
		"duplicate properties":  `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.b/1"}},"properties":{"schema":{"const":"xkl.a/1"}},"required":["schema"]}`,
		"duplicate const":       `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.b/1","const":"xkl.a/1"}},"required":["schema"]}`,
		"schema not required":   `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.a/1"}}}`,
		"required lacks schema": `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","properties":{"schema":{"const":"xkl.a/1"}},"required":["id"]}`,
		"properties not object": `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","properties":[1],"required":["schema"]}`,
		"const not a string":    `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","properties":{"schema":{"const":1}},"required":["schema"]}`,
	}
	for name, body := range cases {
		if _, err := New(fstest.MapFS{"x.schema.json": {Data: []byte(body)}}); err == nil {
			t.Errorf("accepted a schema with %s", name)
		}
	}

	// A key in the wrong case. Each differs from the schema that loads in
	// exactly ONE key, so the refusal can only be about case; a schema that
	// were also missing something else would be refused for that, and the test
	// would pass for a loader that ignored case entirely.
	for _, swap := range [][2]string{
		{`"$schema"`, `"$SCHEMA"`}, {`"$id"`, `"$ID"`}, {`"properties"`, `"Properties"`},
		{`"required"`, `"REQUIRED"`}, {`"const"`, `"CONST"`}, {`"schema":{"const"`, `"SCHEMA":{"const"`},
	} {
		body := "{" + strings.Replace(good, swap[0], swap[1], 1) + "}"
		if body == "{"+good+"}" {
			t.Fatalf("the swap %v changed nothing", swap)
		}
		if _, err := New(fstest.MapFS{"x.schema.json": {Data: []byte(body)}}); err == nil {
			t.Errorf("accepted a schema whose only fault is %s for %s", swap[1], swap[0])
		}
	}
}

// The real schemas come from the Zod package with one base for every $id.
func TestTheBuiltinSchemasShareTheOfficialBase(t *testing.T) {
	for _, id := range Builtin().IDs() {
		s, _ := Builtin().Lookup(id)
		if want := "https://schemas.officinavoce.it/" + id; s.URI != want {
			t.Errorf("%s: $id = %q, want %q", id, s.URI, want)
		}
	}
}
