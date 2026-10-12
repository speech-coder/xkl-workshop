package annotation

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Schema {
	t.Helper()
	s, err := Parse([]byte(src), "t.yaml")
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, src)
	}
	return s
}

func TestDefaultsAreTheDocumentedOnes(t *testing.T) {
	r, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if r.SameInstantMs != 2 || r.MinIntervalSamps != 1 || !r.InferNesting || r.InferMinShare != 0.8 {
		t.Errorf("defaults: %+v", r)
	}
	if r.overflow == nil {
		t.Error("the overflow pattern is not set")
	}
}

// A default left out of defaults.yaml would be a zero that nothing noticed: every field must be set there.
func TestDefaultsFileSetsEveryKey(t *testing.T) {
	s := mustParse(t, string(defaultsYAML))
	if s.SameInstantMs == nil || s.MinIntervalSamps == nil || s.OverflowLanes == nil ||
		s.Infer == nil || s.Infer.Nesting == nil || s.Infer.MinShare == nil || s.Nests == nil || s.Siblings == nil {
		t.Errorf("defaults.yaml leaves a key out: %+v", s)
	}
}

func TestUnknownKeyIsAnErrorWithItsLine(t *testing.T) {
	_, err := Parse([]byte("schema: 1\nsame_instant_ms: 2\ntolernace: 3\n"), "x.yaml")
	if err == nil {
		t.Fatal("a misspelt key was accepted")
	}
	for _, want := range []string{"x.yaml", "tolernace", "line 3"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestVersionIsRequiredAndChecked(t *testing.T) {
	for src, want := range map[string]string{
		"name: x\n":                       "schema",
		"schema: 2\n":                     "this version reads 1",
		"":                                "empty",
		"schema: 1\n---\nschema: 1\n":     "one",
		"schema: 1\nsame_instant_ms: x\n": "line 2",
	} {
		_, err := Parse([]byte(src), "f")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want mention of %q", src, err, want)
		}
	}
}

func TestANullIsNotTheSameAsLeavingItOut(t *testing.T) {
	for _, tc := range []struct{ src, key string }{
		{"nests:", "nests"},
		{"nests: null", "nests"},
		{"siblings: ~", "siblings"},
		{"same_instant_ms: null", "same_instant_ms"},
		{"min_interval_samples:", "min_interval_samples"},
		{"infer:", "infer"},
		{"infer: {nesting: null}", "infer.nesting"},
		{"nests: [{parent: words, child: null}]", "nests[0].child"},
		{"siblings: [[words, ~]]", "siblings[0][1]"},
	} {
		_, err := Parse([]byte("schema: 1\n"+tc.src+"\n"), "f.yaml")
		var e *Error
		if !errors.As(err, &e) || e.Key != tc.key || !strings.Contains(e.Error(), "line 2") {
			t.Errorf("%s: got %v, want an error on key %s at line 2", tc.src, err, tc.key)
		}
	}
	mustParse(t, "schema: 1\nnests: []\nsiblings: []\n") // empty is not null
}

func TestASecondDocumentSaysWhatIsWrongWithIt(t *testing.T) {
	_, err := Parse([]byte("schema: 1\n---\nschema: 1\n"), "f")
	if err == nil || !strings.Contains(err.Error(), "more than one") || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("a second good document: %v", err)
	}
	_, err = Parse([]byte("schema: 1\n---\nsame_instant_ms: [\n"), "f")
	if err == nil || strings.Contains(err.Error(), "more than one") || !strings.Contains(err.Error(), "line") {
		t.Errorf("a second malformed document must report the parser's own error: %v", err)
	}
}

func TestValuesAreBounded(t *testing.T) {
	for _, tc := range []struct{ src, key string }{
		{"same_instant_ms: -1", "same_instant_ms"},
		{"same_instant_ms: 51", "same_instant_ms"},
		{"same_instant_ms: .nan", "same_instant_ms"},
		{"min_interval_samples: 0", "min_interval_samples"},
		{"overflow_lanes: '('", "overflow_lanes"},
		{"overflow_lanes: 'x'", "overflow_lanes"},
		{"infer: {min_share: 0}", "infer.min_share"},
		{"infer: {min_share: 1.5}", "infer.min_share"},
		{"nests: [{parent: words}]", "nests[0].child"},
		{"nests: [{parent: 'a[', child: b}]", "nests[0].parent"},
		{"siblings: [[words]]", "siblings[0]"},
		{"siblings: [[words, '']]", "siblings[0][1]"},
	} {
		_, err := Parse([]byte("schema: 1\n"+tc.src+"\n"), "f.yaml")
		var e *Error
		if !errors.As(err, &e) || e.Key != tc.key {
			t.Errorf("%s: got %v, want an error on key %s", tc.src, err, tc.key)
		}
	}
	// the edges are fine
	mustParse(t, "schema: 1\nsame_instant_ms: 0\n")
	mustParse(t, "schema: 1\nsame_instant_ms: 50\nmin_interval_samples: 1\ninfer: {min_share: 1}\n")
}

func TestAFileSaysOnlyWhatItChanges(t *testing.T) {
	base, _ := Defaults()
	r, err := base.With(mustParse(t, "schema: 1\nsame_instant_ms: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := base
	want.SameInstantMs = 1
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got %+v, want only the tolerance changed: %+v", r, want)
	}
	// zero is a value, not "absent"
	r, _ = base.With(mustParse(t, "schema: 1\nsame_instant_ms: 0\ninfer: {nesting: false}\n"))
	if r.SameInstantMs != 0 || r.InferNesting || r.InferMinShare != 0.8 {
		t.Errorf("zero and false must be applied: %+v", r)
	}
}

func TestAListThatIsPresentReplaces_EvenWhenEmpty(t *testing.T) {
	base, _ := Defaults()
	r, _ := base.With(mustParse(t, "schema: 1\nnests: [{parent: words, child: phones}]\nsiblings: [[a, b]]\n"))
	if len(r.Nests) != 1 || len(r.Siblings) != 1 {
		t.Fatalf("%+v", r)
	}
	r2, _ := r.With(mustParse(t, "schema: 1\nnests: []\n"))
	if len(r2.Nests) != 0 || len(r2.Siblings) != 1 {
		t.Errorf("an empty list clears it and an absent one keeps it: %+v", r2)
	}
	r3, _ := r.With(mustParse(t, "schema: 1\n"))
	if len(r3.Nests) != 1 {
		t.Errorf("an absent list kept: %+v", r3)
	}
	// a layer's list is its own copy
	r.Nests[0].Parent = "changed"
	if r2s, _ := base.With(mustParse(t, "schema: 1\nnests: [{parent: words, child: phones}]\n")); r2s.Nests[0].Parent != "words" {
		t.Error("layers share a slice")
	}
}

func TestOverflowLanesAreOfTheirBase(t *testing.T) {
	r, _ := Defaults()
	r, _ = r.With(mustParse(t, "schema: 1\nnests: [{parent: words, child: 'LEXI*'}]\nsiblings: [[words, canonical, realized]]\n"))
	for lane, want := range map[string]string{"words": "words", "words 2": "words", "words 12": "words", "phones 2": "phones", "words2": "words2", "my tier 3": "my tier"} {
		if got := r.Base(lane); got != want {
			t.Errorf("Base(%q) = %q, want %q", lane, got, want)
		}
	}
	if !r.Declared("words", "LEXI phoneme") || !r.Declared("words 2", "LEXI phoneme") {
		t.Error("an overflow lane nests what its base nests")
	}
	r2, _ := r.With(mustParse(t, "schema: 1\nnests: [{parent: words, child: phones}]\n"))
	if !r2.Declared("words", "phones 2") {
		t.Error("an overflow lane of the child nests too")
	}
	if r.Declared("LEXI phoneme", "words") || r.Declared("words", "phones") {
		t.Error("nesting runs one way, and only for declared pairs")
	}
	if !r.AreSiblings("words", "realized") || !r.AreSiblings("realized", "words") || r.AreSiblings("words", "words") || r.AreSiblings("words", "pos") {
		t.Error("siblings are symmetric, need two different listed lanes")
	}
}

// real resolves symbolic links, as Load does (a temporary folder is itself one on some systems).
func real(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMoreSpecificFilesWin(t *testing.T) {
	root := t.TempDir()
	user := filepath.Join(t.TempDir(), "schema.yaml")
	write(t, user, "schema: 1\nsame_instant_ms: 3\nmin_interval_samples: 4\n")
	write(t, filepath.Join(root, FileName), "schema: 1\nsame_instant_ms: 5\n")
	write(t, filepath.Join(root, "spk", "rec", FileName), "schema: 1\nsame_instant_ms: 1\n")
	rec := filepath.Join(root, "spk", "rec")

	r, used, err := Load(root, rec, user)
	if err != nil {
		t.Fatal(err)
	}
	if r.SameInstantMs != 1 || r.MinIntervalSamps != 4 {
		t.Errorf("the recording's folder wins the tolerance, the user's file the rest: %+v", r)
	}
	if len(used) != 3 || used[0] != real(t, user) || used[2] != filepath.Join(real(t, rec), FileName) {
		t.Errorf("used = %v", used)
	}

	r, used, err = Load(root, filepath.Join(root, "spk"), user) // a folder with no file of its own
	if err != nil || r.SameInstantMs != 5 || len(used) != 2 {
		t.Errorf("%+v %v %v", r, used, err)
	}
	r, used, _ = Load(root, root, "")
	if r.SameInstantMs != 5 || len(used) != 1 {
		t.Errorf("%+v %v", r, used)
	}
}

func TestNoFilesIsTheDefaults(t *testing.T) {
	root := t.TempDir()
	r, used, err := Load(root, root, filepath.Join(root, "nope.yaml"))
	d, _ := Defaults()
	if err != nil || len(used) != 0 || r.SameInstantMs != d.SameInstantMs {
		t.Errorf("%+v %v %v", r, used, err)
	}
}

func TestABrokenFileIsAnErrorNotSkipped(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, FileName), "schema: 1\nsame_instant_ms: 999\n")
	_, _, err := Load(root, root, "")
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Source, FileName) || e.Key != "same_instant_ms" {
		t.Errorf("err = %v", err)
	}
	user := filepath.Join(t.TempDir(), "u.yaml")
	write(t, user, "not: [valid")
	clean := t.TempDir()
	if _, _, err := Load(clean, clean, user); err == nil {
		t.Error("a broken user file was skipped")
	}
}

// A link inside the corpus that leads out of it must not bring the outside folder's schema.yaml in.
func TestASymlinkOutOfTheCorpusIsRefused(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, FileName), "schema: 1\nsame_instant_ms: 7\n")
	write(t, filepath.Join(outside, "rec", "x"), "")
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if r, used, err := Load(root, filepath.Join(root, "link", "rec"), ""); err == nil {
		t.Errorf("accepted: %+v %v", r, used)
	}
	// a link that stays inside is fine, and is walked as the folder it points to
	write(t, filepath.Join(root, "real", "rec", "x"), "")
	write(t, filepath.Join(root, "real", FileName), "schema: 1\nsame_instant_ms: 4\n")
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "inside")); err != nil {
		t.Fatal(err)
	}
	r, used, err := Load(root, filepath.Join(root, "inside", "rec"), "")
	if err != nil || r.SameInstantMs != 4 || len(used) != 1 {
		t.Errorf("%+v %v %v", r, used, err)
	}
}

// The corpus itself may be reached through a link (a symlinked data folder, /tmp on macOS).
func TestACorpusReachedThroughASymlinkWorks(t *testing.T) {
	real := t.TempDir()
	write(t, filepath.Join(real, FileName), "schema: 1\nsame_instant_ms: 6\n")
	write(t, filepath.Join(real, "rec", "x"), "")
	link := filepath.Join(t.TempDir(), "corpus")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	for _, dir := range []string{filepath.Join(link, "rec"), filepath.Join(real, "rec")} {
		r, used, err := Load(link, dir, "")
		if err != nil || r.SameInstantMs != 6 || len(used) != 1 {
			t.Errorf("%s: %+v %v %v", dir, r, used, err)
		}
	}
}

func TestARecordingOutsideTheCorpusIsRefused(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{filepath.Dir(root), filepath.Join(root, "..", "x"), root + "-sibling"} {
		if _, _, err := Load(root, dir, ""); err == nil {
			t.Errorf("%s accepted as inside %s", dir, root)
		}
	}
}
