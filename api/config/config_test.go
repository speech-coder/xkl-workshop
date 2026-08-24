package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadReadsTheRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(`
listen: ":9999"
corpus: "/tmp/corpus"
services:
  - name: xkl-ws
    base_url: "http://localhost:3000"
    health: "/health"
capabilities_refresh: 30s
`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != ":9999" || len(cfg.Services) != 1 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.CapabilitiesRefresh != 30*time.Second {
		t.Errorf("refresh = %v, want 30s", cfg.CapabilitiesRefresh)
	}
	// Unset values keep their defaults rather than becoming zero, which would
	// mean a zero timeout on every service call.
	if cfg.ServiceTimeout == 0 {
		t.Error("service_timeout defaulted to zero")
	}
}

// Report every problem, not the first: a half-corrected config file costs
// another restart to discover the next fault.
func TestValidateReportsEveryProblem(t *testing.T) {
	c := Config{
		Services: []Service{
			{Name: "", BaseURL: "http://x"},
			{Name: "dup", BaseURL: ""},
			{Name: "dup", BaseURL: "http://y"},
		},
	}
	err := c.Validate()
	if err == nil {
		t.Fatal("invalid config was accepted")
	}
	for _, want := range []string{"listen", "corpus", "name is empty", "base_url is empty", "duplicate"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
}

// A relative corpus path resolves against the CONFIG FILE's directory, not the
// working directory. Otherwise -config only appears to free the caller from
// where it stands: the flag would work from anywhere while the corpus silently
// would not.
func TestRelativeCorpusResolvesAgainstTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("listen: \":8080\"\ncorpus: \"data\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "data"); cfg.Corpus != want {
		t.Errorf("corpus = %q, want %q", cfg.Corpus, want)
	}
}

func TestAnAbsoluteCorpusPathIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("listen: \":8080\"\ncorpus: \"/srv/corpus\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Corpus != "/srv/corpus" {
		t.Errorf("corpus = %q, want it untouched", cfg.Corpus)
	}
}

func TestLoadRejectsAMissingFileClearly(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err == nil {
		t.Fatal("a missing config file was accepted")
	}
	if !strings.Contains(err.Error(), "absent.yaml") {
		t.Errorf("the error does not name the file: %v", err)
	}
}
