package annotation

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// The annotation schemas that ship with the program: default, LaMIT, TIMIT and Buckeye. They are copied from the
// xkl-schemas repository (scripts/sync-schemas.sh; they are changed there, never here) and are the examples of how to
// write one as well as the schemas a person chooses from.
//
//go:embed shipped/*.yaml
var shippedFS embed.FS

// Shipped is one of the schemas that ship.
type Shipped struct {
	// File is its file name in xkl-schemas (annotation-schemas/<File>), `lamit.yaml`.
	File string
	// Text is the file as written, comments included: what a person who copies it to edit starts from.
	Text []byte
	// Schema is the file read, by the same code as any other (Parse).
	Schema *Schema
}

// ShippedSchemas lists the schemas that ship, in the order of their file names. A shipped file that does not parse is an
// error naming it: it is a fault in the program, never skipped.
func ShippedSchemas() ([]Shipped, error) {
	entries, err := fs.ReadDir(shippedFS, "shipped")
	if err != nil {
		return nil, err
	}
	var out []Shipped
	ids := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		text, err := shippedFS.ReadFile("shipped/" + e.Name())
		if err != nil {
			return nil, err
		}
		s, err := Parse(text, "shipped/"+e.Name())
		if err != nil {
			return nil, err
		}
		if s.ShortName == "" || len(s.Lanes) == 0 || s.ID == nil || s.Revision == nil {
			return nil, fmt.Errorf("shipped/%s: a shipped schema has a short_name, an id, a revision and lanes", e.Name())
		}
		if want := strings.TrimSuffix(e.Name(), ".yaml"); s.ShortName != want {
			return nil, fmt.Errorf("shipped/%s: its short_name is %q; it is the file's name, %q", e.Name(), s.ShortName, want)
		}
		if first, dup := ids[*s.ID]; dup {
			return nil, fmt.Errorf("shipped/%s: its id is also the id of %s", e.Name(), first)
		}
		ids[*s.ID] = e.Name()
		out = append(out, Shipped{File: e.Name(), Text: text, Schema: s})
	}
	// a schema is named by its short name or its id: neither may be another's
	for _, a := range out {
		for _, b := range out {
			if a.File != b.File && (a.Schema.ShortName == *b.Schema.ID || *a.Schema.ID == b.Schema.ShortName) {
				return nil, fmt.Errorf("shipped/%s: its short_name or id is the other's (%s), so a schema could not be named by either", a.File, b.File)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out, nil
}
