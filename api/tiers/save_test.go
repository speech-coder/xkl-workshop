package tiers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, data string, perm os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(data), perm); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var hullo = []Edit{{Item: 1, Index: 2, Text: new("hullo")}}

func edited() string { return strings.Replace(gridSample, `text = "hello" `, `text = "hullo" `, 1) }

func TestCopyLeavesTheOriginalAndWritesEdited(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a_LEXI.TextGrid", gridSample, 0o640)
	res, err := Save(p, hullo, Copy)
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != filepath.Join(dir, "a_LEXI_edited.TextGrid") || res.Backup != "" {
		t.Errorf("%+v", res)
	}
	if read(t, p) != gridSample {
		t.Error("the original changed")
	}
	if read(t, res.Path) != edited() {
		t.Error("the copy is not the edited file")
	}
	if fi, _ := os.Stat(res.Path); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	// saving again overwrites the copy, and the next save of the copy goes to the copy
	res2, err := Save(res.Path, []Edit{{Item: 1, Index: 3, Text: new("earth")}}, Copy)
	if err != nil || res2.Path != res.Path {
		t.Fatalf("%+v %v", res2, err)
	}
	if !strings.Contains(read(t, res.Path), `"earth"`) || !strings.Contains(read(t, res.Path), `"hullo"`) {
		t.Error("the working copy did not keep the first edit")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("stray files: %v", entries)
	}
}

func TestReplaceKeepsTheFirstOriginalAsBak(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.TextGrid", gridSample, 0o644)
	res, err := Save(p, hullo, Replace)
	if err != nil || res.Path != p || res.Backup != p+".bak" || res.Kept != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if read(t, p) != edited() || read(t, p+".bak") != gridSample {
		t.Error("file or backup wrong")
	}
	// a second replace must not turn the .bak into the first edit
	res, err = Save(p, []Edit{{Item: 1, Index: 3, Text: new("earth")}}, Replace)
	if err != nil || res.Backup != "" || res.Kept != p+".bak" {
		t.Fatalf("%+v %v", res, err)
	}
	if read(t, p+".bak") != gridSample {
		t.Error("the first original was overwritten")
	}
	if !strings.Contains(read(t, p), `"earth"`) {
		t.Error("second edit not saved")
	}
}

func TestNothingIsWrittenWhenTheEditsAreRefused(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.TextGrid", gridSample, 0o644)
	for _, m := range []Mode{Replace, Copy} {
		if _, err := Save(p, []Edit{{Item: 1, Index: 2, T1: new(1.3)}}, m); err == nil {
			t.Errorf("%s: a half boundary was saved", m)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || read(t, p) != gridSample {
		t.Errorf("files after refusals: %v", entries)
	}
}

func TestSaveRefusesWhatIsNotASaveRequest(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.TextGrid", gridSample, 0o644)
	if _, err := Save(p, hullo, "overwrite"); err == nil {
		t.Error("unknown mode")
	}
	if _, err := Save(p, nil, Copy); err == nil {
		t.Error("no edits")
	}
	if _, err := Save(filepath.Join(dir, "none.TextGrid"), hullo, Copy); err == nil {
		t.Error("missing file")
	}
	if _, err := Save(dir, hullo, Copy); err == nil {
		t.Error("a directory")
	}
}

func TestCopyNameDoesNotStack(t *testing.T) {
	for in, want := range map[string]string{
		"/d/a.TextGrid":        "/d/a_edited.TextGrid",
		"/d/a_edited.TextGrid": "/d/a_edited.TextGrid",
		"/d/a_LEXI.TextGrid":   "/d/a_LEXI_edited.TextGrid",
		"/d/noext":             "/d/noext_edited",
	} {
		if got := CopyName(in); got != want {
			t.Errorf("CopyName(%s) = %s, want %s", in, got, want)
		}
	}
}
