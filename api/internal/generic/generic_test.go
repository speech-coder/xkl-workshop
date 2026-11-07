// Package generic holds one test: that no code of this program assumes one corpus's annotation or one file format
// (design 13 §6 Part B, W84). What an annotation can be is said by the schemas, which are data; a lane name of LaMIT's in
// a Go string or a TypeScript string would be the program deciding for everyone, and so would a TextGrid file name
// outside the places that read and write TextGrids. Comments and tests may say what they like.
package generic

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// corpusSpecific are names that belong to one corpus's annotation: the lanes of LaMIT's richest file, and its tags.
var corpusSpecific = []string{"LEXI", "LmMods", "LMMods", "VGMods", "VG Place", "pred_cplace", "pred_nasal", "pred_glottal", "predLM", "pred_vgplace"}

// textGridPlaces are the only places that may name the TextGrid format in code: the reader, the importer and exporter, and
// where a recording's TextGrids are found (the corpus listing, and the server that imports them).
var textGridPlaces = []string{"api/tiers/", "api/praat/", "api/corpus/corpus.go", "api/server/annotations.go", "api/server/annotations_create.go", "api/server/server.go"}

type finding struct{ file, what string }

func root(t *testing.T) string {
	t.Helper()
	r, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// goLiterals is every string literal in the non-test Go files under dir (not comments, not tests).
func goLiterals(t *testing.T, repo string) (map[string][]string, int) {
	t.Helper()
	out := map[string][]string{}
	n := 0
	err := filepath.WalkDir(filepath.Join(repo, "api"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == "generic" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		n++
		rel, _ := filepath.Rel(repo, p)
		ast.Inspect(f, func(x ast.Node) bool {
			if lit, ok := x.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				out[filepath.ToSlash(rel)] = append(out[filepath.ToSlash(rel)], lit.Value)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out, n
}

var (
	lineComment  = regexp.MustCompile(`(^|[^:'"` + "`" + `])//.*$`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	htmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// tsCode is a TypeScript or Svelte file with its comments taken out.
func tsCode(src string) string {
	src = blockComment.ReplaceAllString(src, "")
	src = htmlComment.ReplaceAllString(src, "")
	var out []string
	for l := range strings.SplitSeq(src, "\n") {
		out = append(out, lineComment.ReplaceAllString(l, "$1"))
	}
	return strings.Join(out, "\n")
}

func tsFiles(t *testing.T, repo string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(filepath.Join(repo, "ui", "src"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !(strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".svelte")) || strings.Contains(name, ".test.") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repo, p)
		out[filepath.ToSlash(rel)] = tsCode(string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func inPlaces(file string, places []string) bool {
	for _, p := range places {
		if strings.HasPrefix(file, p) {
			return true
		}
	}
	return false
}

// scan is the whole check, over what it is given, so that a test can show it fails on code that breaks the rule.
func scan(goLits map[string][]string, ts map[string]string) []finding {
	var found []finding
	for file, lits := range goLits {
		for _, lit := range lits {
			for _, tok := range corpusSpecific {
				if strings.Contains(lit, tok) {
					found = append(found, finding{file, "the corpus-specific name " + tok + " in the string " + lit})
				}
			}
			if strings.Contains(lit, "TextGrid") && !inPlaces(file, textGridPlaces) {
				found = append(found, finding{file, "TextGrid named outside the places that read and write it, in " + lit})
			}
		}
	}
	for file, code := range ts {
		for _, tok := range corpusSpecific {
			if strings.Contains(code, tok) {
				found = append(found, finding{file, "the corpus-specific name " + tok})
			}
		}
		if strings.Contains(code, "TextGrid") {
			found = append(found, finding{file, "TextGrid named in the page's code"})
		}
	}
	return found
}

func TestNoCodeAssumesOneCorporaOrOneFileFormat(t *testing.T) {
	repo := root(t)
	goLits, nGo := goLiterals(t, repo)
	ts := tsFiles(t, repo)
	if nGo < 50 || len(ts) < 20 {
		t.Fatalf("looked at %d Go files and %d TypeScript files: the scan did not find the code", nGo, len(ts))
	}
	for _, f := range scan(goLits, ts) {
		t.Errorf("%s: %s", f.file, f.what)
	}
}

// The check is shown to fail on code that breaks the rule: a test that cannot fail proves nothing.
func TestTheScanFailsOnCodeThatBreaksTheRule(t *testing.T) {
	bad := map[string][]string{
		"api/x/a.go":          {`"LEXI phoneme"`},
		"api/server/other.go": {`"a.TextGrid"`},
	}
	found := scan(bad, map[string]string{"ui/src/a.ts": `const lanes = ['words', 'LmMods'];`, "ui/src/b.svelte": `<p>{'x.TextGrid'}</p>`})
	if len(found) != 4 {
		t.Fatalf("%d findings: %+v", len(found), found)
	}
	// comments are not code, and the places that read TextGrids may name them
	ok := map[string][]string{"api/praat/x.go": {`"a.TextGrid"`}, "api/tiers/y.go": {`"TextGrid"`}, "api/server/annotations.go": {`"*.TextGrid"`}}
	if f := scan(ok, map[string]string{"ui/src/a.ts": tsCode("// LEXI and TextGrid, in a comment\n/* LmMods */\nconst a = 1; // VGMods\n")}); len(f) != 0 {
		t.Fatalf("%+v", f)
	}
}
