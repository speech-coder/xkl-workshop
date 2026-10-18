package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoFileIsTheDefaultsAndAutosaveIsOff(t *testing.T) {
	for _, file := range []string{"", filepath.Join(t.TempDir(), "none.yaml")} {
		s, err := Load(file)
		if err != nil {
			t.Fatal(err)
		}
		if s.Autosave.Enabled || s.Autosave.Seconds != DefaultAutosaveSeconds {
			t.Fatalf("%q: %+v", file, s)
		}
	}
}

func TestAKeyLeftOutKeepsItsDefault(t *testing.T) {
	s, err := Parse([]byte("autosave:\n  enabled: true\n"), "c.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Autosave.Enabled || s.Autosave.Seconds != DefaultAutosaveSeconds {
		t.Fatalf("%+v", s)
	}
	s, err = Parse([]byte("autosave:\n  seconds: 12\n"), "c.yaml")
	if err != nil || s.Autosave.Enabled || s.Autosave.Seconds != 12 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestAnEmptyFileIsTheDefaults(t *testing.T) {
	s, err := Parse(nil, "c.yaml")
	if err != nil || s != Defaults() {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestWhatIsWrongIsAnErrorNamingTheFileWithTheDefaultsBack(t *testing.T) {
	for name, body := range map[string]string{
		"unknown key":    "autosav:\n  enabled: true\n",
		"unknown nested": "autosave:\n  enable: true\n",
		"wrong type":     "autosave:\n  enabled: maybe\n",
		"zero delay":     "autosave:\n  seconds: 0\n",
		"huge delay":     "autosave:\n  seconds: 99999\n",
		"not yaml":       "autosave: [",
		"two documents":  "autosave: {enabled: true}\n---\nautosave: {enabled: false}\n",
		"bad second":     "autosave: {enabled: true}\n---\n: [",
	} {
		s, err := Parse([]byte(body), "my.yaml")
		if err == nil || !strings.Contains(err.Error(), "my.yaml") {
			t.Errorf("%s: err = %v", name, err)
		}
		if s != Defaults() {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestLoadReadsTheFileAndReportsOneThatIsWrong(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	if err := os.WriteFile(good, []byte("autosave: {enabled: true, seconds: 2}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(good); err != nil || !s.Autosave.Enabled || s.Autosave.Seconds != 2 {
		t.Fatalf("%+v %v", s, err)
	}
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("zoom: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "bad.yaml") {
		t.Fatalf("%v", err)
	}
	if _, err := Load(dir); err == nil { // a folder, not a file: not "no file"
		t.Fatal("a folder read as settings")
	}
}
