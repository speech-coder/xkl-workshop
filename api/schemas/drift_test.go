package schemas

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// xklSchemas is where the xkl-schemas repository is checked out: $XKL_SCHEMAS, else beside this repository.
func xklSchemas() string {
	if v := os.Getenv("XKL_SCHEMAS"); v != "" {
		return v
	}
	return filepath.Join("..", "..", "..", "xkl-schemas")
}

// files is every file under dir whose name ends in suffix, by path relative to dir.
func files(t *testing.T, dir, suffix string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), suffix) {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = b
		return err
	})
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	return out
}

// The test that stops this program validating against yesterday's schema, or offering yesterday's schemas. The
// xkl-schemas repository is the source and what is here are copies (scripts/sync-schemas.sh); a change there that was not
// synced must be a red test here. It needs xkl-schemas beside this repository (or $XKL_SCHEMAS) and says so when it is
// not, so that a checkout without it still builds and tests; a run that skipped is not a run that passed.
func TestCopiesAreWhatXklSchemasHas(t *testing.T) {
	src := xklSchemas()
	// All three folders, not one: a partial checkout is not a source to compare with.
	missing := ""
	for _, d := range []string{"json", "fixtures", "annotation-schemas"} {
		if st, err := os.Stat(filepath.Join(src, d)); err != nil || !st.IsDir() {
			missing = d
			break
		}
	}
	if missing != "" {
		// Asked for by name (XKL_SCHEMAS, or XKL_SCHEMAS_REQUIRED=1), a missing source is a failure and not a skip: a check
		// that quietly did not run reads as a pass.
		if os.Getenv("XKL_SCHEMAS") != "" || os.Getenv("XKL_SCHEMAS_REQUIRED") != "" {
			t.Fatalf("xkl-schemas at %s has no %s/", src, missing)
		}
		t.Skipf("SKIPPED, NOT CHECKED: no xkl-schemas at %s with %s/ (set XKL_SCHEMAS, or XKL_SCHEMAS_REQUIRED=1 to fail instead), so the copies were not compared with the source", src, missing)
	}
	for _, c := range []struct{ from, to, suffix string }{
		{"json", "data", ".schema.json"},
		{"fixtures", "fixtures", ".json"},
		{"annotation-schemas", filepath.Join("..", "annotation", "shipped"), ".yaml"},
	} {
		want := files(t, filepath.Join(src, c.from), c.suffix)
		got := files(t, c.to, c.suffix)
		if len(want) == 0 {
			t.Errorf("nothing under %s/%s", src, c.from)
		}
		for name, w := range want {
			g, ok := got[name]
			switch {
			case !ok:
				t.Errorf("%s/%s is in xkl-schemas and not here: run scripts/sync-schemas.sh", c.to, name)
			case !bytes.Equal(g, w):
				t.Errorf("%s/%s differs from xkl-schemas: run scripts/sync-schemas.sh", c.to, name)
			}
		}
		for name := range got {
			if _, ok := want[name]; !ok {
				t.Errorf("%s/%s is here and no longer in xkl-schemas: run scripts/sync-schemas.sh", c.to, name)
			}
		}
	}
}
