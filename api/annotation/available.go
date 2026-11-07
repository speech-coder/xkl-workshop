package annotation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Available is a schema a new annotation can be made from, and the file it is.
type Available struct {
	Shipped
	// Source is "shipped" (embedded in the program, never written) or "user" (a file in the user's schemas folder: a copy of a
	// shipped one that was edited, or one of the person's own).
	Source string
	// Path is the user's file, "" for a shipped one.
	Path string
	// Hash is the SHA-256 of Text, in hex: what an edit says it was made on.
	Hash string
}

// TextHash is the hash an Available has.
func TextHash(text []byte) string {
	h := sha256.Sum256(text)
	return hex.EncodeToString(h[:])
}

// AvailableSchemas lists the shipped schemas and those in the user's schemas folder (userDir; "" for none), by file name. A
// file of the user's that has the id of a shipped one replaces it (it is that schema, edited). A file that cannot be used
// is not left out in silence: it is in the second result, with what is wrong and where, and the others are listed.
func AvailableSchemas(userDir string) ([]Available, []error) {
	shipped, err := ShippedSchemas()
	if err != nil {
		return nil, []error{err}
	}
	var problems []error
	byID := map[string]Available{}
	var order []string
	add := func(a Available) {
		id := *a.Schema.ID
		if _, ok := byID[id]; !ok {
			order = append(order, id)
		}
		byID[id] = a
	}
	for _, sh := range shipped {
		add(Available{Shipped: sh, Source: "shipped", Hash: TextHash(sh.Text)})
	}
	if userDir != "" {
		entries, err := os.ReadDir(userDir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
				continue
			}
			p := filepath.Join(userDir, e.Name())
			text, err := os.ReadFile(p)
			if err != nil {
				problems = append(problems, &Error{Source: p, Err: err})
				continue
			}
			s, err := Parse(text, p)
			if err != nil {
				problems = append(problems, err)
				continue
			}
			if s.ID == nil || s.ShortName == "" || len(s.Lanes) == 0 {
				problems = append(problems, &Error{Source: p, Err: fmt.Errorf("a schema to make annotations from has an id, a short_name and lanes")})
				continue
			}
			if prev, dup := byID[*s.ID]; dup && prev.Source == "user" {
				problems = append(problems, &Error{Source: p, Err: fmt.Errorf("it has the same id as %s: one of them is a copy of the other; remove or change one (this one is not used)", prev.File)})
				continue
			}
			add(Available{File: e.Name(), Text: text, Schema: s, Source: "user", Path: p, Hash: TextHash(text)})
		}
	}
	out := make([]Available, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out, problems
}
