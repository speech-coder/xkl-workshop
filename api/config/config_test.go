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

func loadYAML(t *testing.T, y string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestObjectsAreOffByDefault(t *testing.T) {
	cfg, err := loadYAML(t, "listen: \":1\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Objects.Root != "" {
		t.Errorf("%+v", cfg.Objects)
	}
}

func TestObjectsNeedAnIdentityUntilTheMiddlewareExists(t *testing.T) {
	if _, err := loadYAML(t, "objects:\n  root: /tmp/x\n"); err == nil || !strings.Contains(err.Error(), "dev_user") {
		t.Errorf("serving objects with no way to say who is calling: %v", err)
	}
	if _, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n  max_document_bytes: -1\n"); err == nil || !strings.Contains(err.Error(), "max_document_bytes") {
		t.Errorf("%v", err)
	}
	cfg, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n  max_document_bytes: 1000\n")
	if err != nil || cfg.Objects.DevUser != "me" || cfg.Objects.MaxDocumentBytes != 1000 {
		t.Errorf("%+v %v", cfg.Objects, err)
	}
}

func TestBlobLimit(t *testing.T) {
	cfg, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n  max_blob_bytes: 1048576\n")
	if err != nil || cfg.Objects.MaxBlobBytes != 1<<20 {
		t.Errorf("%+v %v", cfg.Objects, err)
	}
	if _, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n  max_blob_bytes: -5\n"); err == nil || !strings.Contains(err.Error(), "max_blob_bytes") {
		t.Errorf("%v", err)
	}
}

func TestARelativeObjectsRootResolvesAgainstTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("listen: \"127.0.0.1:1\"\nobjects:\n  root: data\n  dev_user: me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Objects.Root != filepath.Join(dir, "data") {
		t.Errorf("%q %v", cfg.Objects.Root, err)
	}
}

func TestATildeInTheObjectsRootIsTheHomeFolder(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder on this machine")
	}
	cfg, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: ~/.mxklab\n  dev_user: me\n")
	if err != nil || cfg.Objects.Root != filepath.Join(home, ".mxklab") {
		t.Errorf("%q %v", cfg.Objects.Root, err)
	}
	// Only a leading "~/" (or a lone "~"): a folder that is merely called ~x is itself.
	cfg, err = loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: ~x\n  dev_user: me\n")
	if err != nil || strings.Contains(cfg.Objects.Root, home) {
		t.Errorf("%q %v", cfg.Objects.Root, err)
	}
}

func TestTheDevUserOnlyListensOnLoopback(t *testing.T) {
	for listen, ok := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:8080": true, "[::1]:8080": true, "127.1.2.3:80": true,
		":8080": false, "0.0.0.0:8080": false, "[::]:8080": false, "192.168.1.5:8080": false, "example.org:80": false, "8080": false,
	} {
		_, err := loadYAML(t, "listen: \""+listen+"\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n")
		if ok && err != nil || !ok && (err == nil || !strings.Contains(err.Error(), "loopback")) {
			t.Errorf("listen %s: %v", listen, err)
		}
	}
	// Without objects the listen address is nobody's business here.
	if _, err := loadYAML(t, "listen: \":8080\"\n"); err != nil {
		t.Error(err)
	}
}

func TestTheCatalogLivesBesideTheRootAndNeverInsideIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	write := func(y string) (Config, error) {
		if err := os.WriteFile(path, []byte("listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n"+y), 0o644); err != nil {
			t.Fatal(err)
		}
		return Load(path)
	}
	cfg, err := write("  root: data\n")
	if err != nil || cfg.Objects.Catalog != filepath.Join(dir, "data.catalog.db") {
		t.Errorf("%q %v", cfg.Objects.Catalog, err)
	}
	cfg, err = write("  root: data\n  catalog: other/c.db\n")
	if err != nil || cfg.Objects.Catalog != filepath.Join(dir, "other", "c.db") {
		t.Errorf("%q %v", cfg.Objects.Catalog, err)
	}
	for _, y := range []string{"  root: data\n  catalog: data/c.db\n", "  root: data\n  catalog: data\n", "  root: data\n  catalog: ./data/sub/c.db\n"} {
		if _, err := write(y); err == nil || !strings.Contains(err.Error(), "inside objects.root") {
			t.Errorf("%q: %v", y, err)
		}
	}
	// A lookalike sibling is fine.
	if _, err := write("  root: data\n  catalog: data2/c.db\n"); err != nil {
		t.Errorf("%v", err)
	}
}

// Found by the independent review of PR #12.

func TestTheCatalogCannotHideInsideTheRootBehindASymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "data", "sub"), filepath.Join(dir, "elsewhere")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	path := filepath.Join(dir, "config.yaml")
	y := "listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  root: data\n  catalog: elsewhere/c.db\n"
	if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "inside objects.root") {
		t.Errorf("a catalog reached through a link into the root was accepted: %v", err)
	}
	// And the root itself behind a link, catalog written lexically outside it.
	if err := os.Symlink(filepath.Join(dir, "data"), filepath.Join(dir, "rootlink")); err != nil {
		t.Fatal(err)
	}
	y = "listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  root: rootlink\n  catalog: data/c.db\n"
	os.WriteFile(path, []byte(y), 0o644)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "inside objects.root") {
		t.Errorf("a root reached through a link: %v", err)
	}
	// Beside the root is fine, even when neither exists yet.
	y = "listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  root: newdir/data\n  catalog: newdir/data.catalog.db\n"
	os.WriteFile(path, []byte(y), 0o644)
	if _, err := Load(path); err != nil {
		t.Errorf("%v", err)
	}
}

func TestTheQuota(t *testing.T) {
	cfg, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n  quota_bytes: 1073741824\n")
	if err != nil || cfg.Objects.QuotaBytes != 1<<30 {
		t.Errorf("%+v %v", cfg.Objects, err)
	}
	if cfg, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n"); err != nil || cfg.Objects.QuotaBytes != 0 {
		t.Errorf("no quota is the default: %+v %v", cfg.Objects, err)
	}
	if _, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n  quota_bytes: -1\n"); err == nil || !strings.Contains(err.Error(), "quota_bytes") {
		t.Errorf("%v", err)
	}
}

func TestTheDesktopBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	load := func(y string) (Config, error) {
		if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
		return Load(path)
	}
	cfg, err := load("listen: \":1\"\n")
	if err != nil || cfg.Desktop.Guard != "" || cfg.Desktop.TokenFile != filepath.Join(dir, ".launch-token") {
		t.Errorf("defaults: %+v %v", cfg.Desktop, err)
	}
	cfg, err = load("desktop:\n  guard: on\n  token_file: secrets/tok\n  allowed_origins: [\"http://localhost:5173\", \"tauri://localhost\"]\n  allowed_hosts: [\"xkl.example:443\"]\n")
	if err != nil || cfg.Desktop.Guard != "on" || cfg.Desktop.TokenFile != filepath.Join(dir, "secrets", "tok") || len(cfg.Desktop.AllowedOrigins) != 2 {
		t.Errorf("%+v %v", cfg.Desktop, err)
	}
	for _, g := range []string{"auto", "on", "off"} {
		if _, err := load("desktop:\n  guard: " + g + "\n"); err != nil {
			t.Errorf("%s: %v", g, err)
		}
	}
	for name, y := range map[string]string{
		"a mode that does not exist": "desktop:\n  guard: maybe\n",
		"an origin without a scheme": "desktop:\n  allowed_origins: [\"localhost:5173\"]\n",
		"an origin with a path":      "desktop:\n  allowed_origins: [\"http://localhost:5173/app\"]\n",
		"an empty host":              "desktop:\n  allowed_hosts: [\"\"]\n",
		"a host with a path":         "desktop:\n  allowed_hosts: [\"xkl.example/x\"]\n",
	} {
		if _, err := load(y); err == nil || !strings.Contains(err.Error(), "desktop.") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Copilot review of PR #14: a fragment is not part of an Origin, so an origin
// that has one can never match a browser's and would only fail silently later.
func TestAnAllowedOriginWithAFragmentOrAQueryIsRefused(t *testing.T) {
	for _, o := range []string{
		"http://localhost:5173#x", "http://localhost:5173#", "http://localhost:5173?", "http://localhost:5173?a=b",
		"http://localhost:5173/", "http://u@localhost:5173", "localhost:5173", "",
	} {
		_, err := loadYAML(t, "desktop:\n  allowed_origins: [\""+o+"\"]\n")
		if err == nil || !strings.Contains(err.Error(), "allowed_origins") {
			t.Errorf("origin %q: %v", o, err)
		}
	}
	for _, o := range []string{"http://localhost:5173", "tauri://localhost", "HTTP://LOCALHOST:5173", "http://[::1]:5173"} {
		if _, err := loadYAML(t, "desktop:\n  allowed_origins: [\""+o+"\"]\n"); err != nil {
			t.Errorf("origin %q was refused: %v", o, err)
		}
	}
}

// Copilot review of PR #14: Chmod(0600) is not an ACL on Windows, so a token
// file beside the config can be readable by other local accounts. On Windows
// the default goes in the user's own profile instead.
func TestOnWindowsTheDefaultTokenFileIsInTheUsersProfileNotBesideTheConfig(t *testing.T) {
	for _, c := range []struct{ goos, cfgDir, user, want string }{
		{"windows", "/prog/mxklab", "/users/me/appdata", "/users/me/appdata/mxklab/launch-token"},
		{"linux", "/srv/api", "/home/me/.config", "/srv/api/.launch-token"},
		{"darwin", "/srv/api", "/Users/me/Library", "/srv/api/.launch-token"},
		{"windows", "/prog/mxklab", "", "/prog/mxklab/.launch-token"}, // no profile known: nothing better
	} {
		if got := DefaultTokenFile(c.goos, c.cfgDir, c.user); got != c.want {
			t.Errorf("%s: %q, want %q", c.goos, got, c.want)
		}
	}
}
