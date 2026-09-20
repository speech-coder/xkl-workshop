package schemas

import (
	"errors"
	"strings"
	"testing"
)

func TestResolveFindsTheSchemaADocumentNames(t *testing.T) {
	r := Builtin()
	for id, doc := range map[string]string{
		"xkl.annotation/1":        `{"schema":"xkl.annotation/1","id":"x","tiers":[]}`,
		"xkl.annotation-schema/1": `{"tiers":[],"schema":"xkl.annotation-schema/1"}`, // not first
		"xkl.recording-meta/1":    ` {"schema" : "xkl.recording-meta/1"} `,           // whitespace
	} {
		s, err := r.Resolve([]byte(doc))
		if err != nil {
			t.Errorf("Resolve(%s) = %v", doc, err)
			continue
		}
		if s.ID != id {
			t.Errorf("Resolve(%s) found %s, want %s", doc, s.ID, id)
		}
	}
}

// Every way a document can fail to name a usable schema, and which sentinel the
// gateway will see. The cases at the bottom are the ones that matter: a reader
// that is lenient about them lets a document choose its own validator.
func TestResolveRefusesADocumentThatNamesNoUsableSchema(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want error
	}{
		{"empty input", ``, ErrNotJSON},
		{"only whitespace", "  \n", ErrNotJSON},
		{"truncated", `{"schema":"xkl.annotation/1"`, ErrNotJSON},
		{"garbage", `not json`, ErrNotJSON},
		{"a BOM before the object", "\ufeff{\"schema\":\"xkl.annotation/1\"}", ErrNotJSON},
		{"trailing data", `{"schema":"xkl.annotation/1"} {"x":1}`, ErrNotJSON},
		{"trailing garbage", `{"schema":"xkl.annotation/1"} x`, ErrNotJSON},
		{"bad JSON after the schema field", `{"schema":"xkl.annotation/1","x":}`, ErrNotJSON},
		{"an array", `["xkl.annotation/1"]`, ErrNotAnObject},
		{"a string", `"xkl.annotation/1"`, ErrNotAnObject},
		{"a number", `1`, ErrNotAnObject},
		{"null", `null`, ErrNotAnObject},
		{"no schema field", `{"id":"x"}`, ErrNoSchema},
		{"an empty object", `{}`, ErrNoSchema},
		{"the field spelt with a capital", `{"Schema":"xkl.annotation/1"}`, ErrAmbiguousSchema},
		{"the field spelt with a trailing space", `{"schema ":"xkl.annotation/1"}`, ErrNoSchema},
		{"schema is a number", `{"schema":1}`, ErrBadSchemaField},
		{"schema is null", `{"schema":null}`, ErrBadSchemaField},
		{"schema is an object", `{"schema":{"id":"xkl.annotation/1"}}`, ErrBadSchemaField},
		{"schema is an array", `{"schema":["xkl.annotation/1"]}`, ErrBadSchemaField},
		{"schema is empty", `{"schema":""}`, ErrBadSchemaField},
		{"schema is a boolean", `{"schema":true}`, ErrBadSchemaField},
		{"a version that does not exist", `{"schema":"xkl.annotation/9"}`, ErrUnknownSchema},
		{"a type that does not exist", `{"schema":"xkl.nothing/1"}`, ErrUnknownSchema},
		{"the right id in another case", `{"schema":"XKL.annotation/1"}`, ErrUnknownSchema},
		{"the right id with a space", `{"schema":" xkl.annotation/1"}`, ErrUnknownSchema},
		{"the right id with a trailing newline", "{\"schema\":\"xkl.annotation/1\\n\"}", ErrUnknownSchema},
		{"an id with a path in it", `{"schema":"../xkl.annotation/1"}`, ErrUnknownSchema},

		// A "schema" key that is not the document's own type.
		{"only a nested schema key", `{"meta":{"schema":"xkl.annotation/1"}}`, ErrNoSchema},
		{"only a schema key in an array", `{"list":[{"schema":"xkl.annotation/1"}]}`, ErrNoSchema},

		// Two types at once.
		{"two schema fields, same value", `{"schema":"xkl.annotation/1","schema":"xkl.annotation/1"}`, ErrDuplicateSchema},
		{"two schema fields, different values", `{"schema":"xkl.annotation/1","schema":"xkl.recording-meta/1"}`, ErrDuplicateSchema},
		{"one escaped and one plain", `{"schema":"xkl.annotation/1","schema":"xkl.recording-meta/1"}`, ErrDuplicateSchema},
	}
	r := Builtin()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := r.Resolve([]byte(c.doc))
			if !errors.Is(err, c.want) {
				t.Errorf("Resolve(%q) = %v, want %v", c.doc, err, c.want)
			}
			if s.ID != "" {
				t.Errorf("Resolve(%q) returned the schema %s alongside an error", c.doc, s.ID)
			}
		})
	}
}

// Only the top level counts, and a nested "schema" key beside the real one is
// just data.
func TestANestedSchemaKeyIsDataNotTheType(t *testing.T) {
	s, err := Builtin().Resolve([]byte(
		`{"schema":"xkl.annotation/1","notes":{"schema":"xkl.recording-meta/1"},"more":[{"schema":"x"}]}`))
	if err != nil || s.ID != "xkl.annotation/1" {
		t.Errorf("Resolve = %v, %v", s.ID, err)
	}
}

// The key is compared after JSON unescaping, as every JSON reader does it, so
// there is one document and one meaning.
func TestAnEscapedKeyIsTheSameKey(t *testing.T) {
	s, err := Builtin().Resolve([]byte(`{"schema":"xkl.annotation/1"}`))
	if err != nil || s.ID != "xkl.annotation/1" {
		t.Errorf("Resolve = %v, %v", s.ID, err)
	}
	// And the value, escaped, resolves to the same id.
	s, err = Builtin().Resolve([]byte(`{"schema":"xkl.annotation\/1"}`))
	if err != nil || s.ID != "xkl.annotation/1" {
		t.Errorf("an escaped slash: %v, %v", s.ID, err)
	}
}

func TestAnUnknownSchemaErrorSaysWhichID(t *testing.T) {
	_, err := Builtin().Resolve([]byte(`{"schema":"xkl.annotation/9"}`))
	if err == nil || !strings.Contains(err.Error(), "xkl.annotation/9") {
		t.Errorf("err = %v, want it to name the id", err)
	}
}

func TestResolveHandlesALargeDocumentWithoutTrouble(t *testing.T) {
	// A long annotation: thousands of items, the type declared last.
	var b strings.Builder
	b.WriteString(`{"tiers":[`)
	for i := 0; i < 20000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"id":"x","start_sample":1,"end_sample":2,"label":"a"}`)
	}
	b.WriteString(`],"schema":"xkl.annotation/1"}`)
	s, err := Builtin().Resolve([]byte(b.String()))
	if err != nil || s.ID != "xkl.annotation/1" {
		t.Errorf("Resolve = %v, %v", s.ID, err)
	}
}

func TestDeeplyNestedInputIsRefusedNotCrashed(t *testing.T) {
	// Far deeper than the JSON decoder allows. The answer is an error; a
	// panic or a stack exhaustion would take the server with it.
	deep := strings.Repeat("[", 20000) + strings.Repeat("]", 20000)
	_, err := Builtin().Resolve([]byte(`{"x":` + deep + `,"schema":"xkl.annotation/1"}`))
	if err == nil {
		t.Error("accepted input nested deeper than the decoder allows")
	}
}
