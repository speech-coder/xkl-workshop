package config

import (
	"fmt"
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

// --- cloud mode: objects in an S3 bucket -------------------------------------------------------------

const goodCloud = `
listen: "127.0.0.1:8080"
auth:
  issuer: tiny-auth-ws
  keys_file: /etc/xkl/auth-keys.json
objects:
  catalog: "/var/lib/xkl/catalog.db"
  s3:
    endpoint: "https://garage.example.org"
    region: garage
    bucket: xkl
`

func TestACloudConfigurationLoads(t *testing.T) {
	cfg, err := loadYAML(t, goodCloud)
	if err != nil {
		t.Fatal(err)
	}
	o := cfg.Objects
	if !o.Enabled() || !o.Cloud() || o.S3.Endpoint != "https://garage.example.org" || o.S3.Bucket != "xkl" || o.S3.Region != "garage" || o.Catalog != "/var/lib/xkl/catalog.db" {
		t.Errorf("%+v", o)
	}
	// And the desktop's is not a cloud one.
	d, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n")
	if err != nil || !d.Objects.Enabled() || d.Objects.Cloud() {
		t.Errorf("%+v %v", d.Objects, err)
	}
	if n, _ := loadYAML(t, "listen: \":1\"\n"); n.Objects.Enabled() {
		t.Error("objects are enabled with nothing configured")
	}
}

func TestACloudConfigurationIsCheckedLikeTheDesktopsAndMore(t *testing.T) {
	for name, c := range map[string]struct{ yaml, want string }{
		"no endpoint":       {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    bucket: b\n", "objects.s3.endpoint"},
		"no bucket":         {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: https://h\n", "objects.s3.bucket"},
		"no catalog":        {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  s3:\n    endpoint: https://h\n    bucket: b\n", "objects.catalog"},
		"root and s3":       {"listen: \"127.0.0.1:1\"\nobjects:\n  root: /r\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: https://h\n    bucket: b\n", "alternatives"},
		"endpoint no host":  {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: garage\n    bucket: b\n", "objects.s3.endpoint"},
		"endpoint not http": {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: ftp://h\n    bucket: b\n", "objects.s3.endpoint"},
		"endpoint has path": {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: https://h/bucket\n    bucket: b\n", "objects.s3.endpoint"},
		"part too small":    {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: https://h\n    bucket: b\n    part_size: 1048576\n", "part_size"},
		"part negative":     {"listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n  s3:\n    endpoint: https://h\n    bucket: b\n    part_size: -1\n", "part_size"},
	} {
		if _, err := loadYAML(t, c.yaml); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want something about %q)", name, err, c.want)
		}
	}
	// A part of exactly 5 MiB, and none (the default), are fine.
	for _, extra := range []string{"", "    part_size: 5242880\n"} {
		if _, err := loadYAML(t, goodCloud+extra); err != nil {
			t.Errorf("%q: %v", extra, err)
		}
	}
}

// W18: no secret in a tracked file. A key in the configuration is refused outright
// rather than quietly used or quietly ignored, and the message does not repeat it.
func TestCredentialsInTheConfigurationFileAreRefused(t *testing.T) {
	for _, field := range []string{"access_key", "secret_key"} {
		_, err := loadYAML(t, goodCloud+"    "+field+": \"hunter2-should-not-be-here\"\n")
		if err == nil || !strings.Contains(err.Error(), "XKL_S3_ACCESS_KEY") || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: %v", field, err)
		}
	}
}

func TestCloudPathsResolveAgainstTheConfigurationFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	y := "listen: \"127.0.0.1:1\"\nobjects:\n  catalog: state/catalog.db\n  s3:\n    endpoint: https://h\n    bucket: b\n    access_key_file: keys/access\n    secret_key_file: ~/secret\nauth:\n  issuer: i\n  keys_file: auth/keys.json\n"
	if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if cfg.Objects.Catalog != filepath.Join(dir, "state", "catalog.db") ||
		cfg.Objects.S3.AccessKeyFile != filepath.Join(dir, "keys", "access") ||
		cfg.Objects.S3.SecretKeyFile != filepath.Join(home, "secret") {
		t.Errorf("%+v", cfg.Objects)
	}
}

func TestS3CredentialsComeFromTheEnvironmentOrFilesAndNeverAreShown(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	s := S3{AccessKeyFile: write("a", "FILEKEY\n"), SecretKeyFile: write("s", "  filesecret \n")}

	// Files, trimmed.
	a, k, err := s.Credentials(env(nil))
	if err != nil || a != "FILEKEY" || k != "filesecret" {
		t.Errorf("%q %q %v", a, k, err)
	}
	// The environment wins over a file, each on its own.
	a, k, err = s.Credentials(env(map[string]string{"XKL_S3_ACCESS_KEY": " ENVKEY ", "XKL_S3_SECRET_KEY": "envsecret"}))
	if err != nil || a != "ENVKEY" || k != "envsecret" {
		t.Errorf("%q %q %v", a, k, err)
	}
	a, k, err = s.Credentials(env(map[string]string{"XKL_S3_ACCESS_KEY": "ENVKEY"}))
	if err != nil || a != "ENVKEY" || k != "filesecret" {
		t.Errorf("%q %q %v", a, k, err)
	}
	// Nothing anywhere: the message says where to put them.
	_, _, err = S3{}.Credentials(env(nil))
	if err == nil || !strings.Contains(err.Error(), "XKL_S3_ACCESS_KEY") || !strings.Contains(err.Error(), "access_key_file") {
		t.Errorf("%v", err)
	}
	_, _, err = S3{}.Credentials(env(map[string]string{"XKL_S3_ACCESS_KEY": "k"}))
	if err == nil || !strings.Contains(err.Error(), "XKL_S3_SECRET_KEY") || strings.Contains(err.Error(), "XKL_S3_ACCESS_KEY") {
		t.Errorf("only the missing half is named: %v", err)
	}
	// An unreadable or empty file is an error that names the file and not what is in it.
	_, _, err = S3{AccessKeyFile: filepath.Join(dir, "missing"), SecretKeyFile: s.SecretKeyFile}.Credentials(env(nil))
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("%v", err)
	}
	_, _, err = S3{AccessKeyFile: write("empty", " \n"), SecretKeyFile: s.SecretKeyFile}.Credentials(env(nil))
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("an empty key file: %v", err)
	}
	for _, e := range []error{err} {
		if strings.Contains(e.Error(), "filesecret") {
			t.Errorf("a secret in an error: %v", e)
		}
	}
}

// --- Copilot review of PR #17 ----------------------------------------------------------------------------

// An endpoint can carry a credential (user:password@host, or a token in the query).
// A rejected one must not be repeated back, because the error is logged.
func TestARejectedEndpointIsNeverEchoedBack(t *testing.T) {
	for _, ep := range []string{
		"https://ACCESSKEYID:SECRETVALUE@garage.example.org",
		"https://garage.example.org/?token=SECRETVALUE",
		"https://garage.example.org/bucket#SECRETVALUE",
		"ftp://SECRETVALUE@garage.example.org",
		"SECRETVALUE",
		"https://garage.example.org/SECRETVALUE/path",
	} {
		_, err := loadYAML(t, strings.Replace(goodCloud, "https://garage.example.org", ep, 1))
		if err == nil {
			t.Errorf("%q was accepted", ep)
			continue
		}
		if !strings.Contains(err.Error(), "objects.s3.endpoint") {
			t.Errorf("%q: the error does not say which field: %v", ep, err)
		}
		for _, leak := range []string{"SECRETVALUE", "ACCESSKEYID", "garage.example.org"} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("%q: the error repeats %q: %v", ep, leak, err)
			}
		}
	}
}

// A section that is there but empty is still a section: it must be checked for what
// it lacks, not taken for no section at all.
func TestAnEmptyS3SectionIsStillCloudMode(t *testing.T) {
	base := "listen: \"127.0.0.1:1\"\nobjects:\n  dev_user: me\n  catalog: /c.db\n"
	for name, c := range map[string]struct{ yaml, want string }{
		"s3: {}":                 {base + "  s3: {}\n", "objects.s3.endpoint"},
		"s3: with nothing":       {base + "  s3:\n", "objects.s3.endpoint"},
		"s3 with empty fields":   {base + "  s3:\n    endpoint: \"\"\n    bucket: \"\"\n", "objects.s3.endpoint"},
		"s3: {} and a root":      {base + "  root: /r\n  s3: {}\n", "alternatives"},
		"s3: with nothing, root": {base + "  root: /r\n  s3:\n", "alternatives"},
	} {
		cfg, err := loadYAML(t, c.yaml)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want something about %q); objects enabled: %v", name, err, c.want, cfg.Objects.Enabled())
		}
	}
	// Not mentioning s3 at all is still the desktop's or no store.
	if cfg, err := loadYAML(t, "listen: \"127.0.0.1:1\"\nobjects:\n  root: /r\n  dev_user: me\n"); err != nil || cfg.Objects.Cloud() {
		t.Errorf("%v %v", cfg.Objects.Cloud(), err)
	}
}

// Copilot review of PR #17: a part is held in memory, so the setting needs a ceiling.
func TestS3PartSizeHasACeiling(t *testing.T) {
	over := func(n int64) string {
		return fmt.Sprintf("%s    part_size: %d\n", goodCloud, n)
	}
	for _, n := range []int64{MaxS3PartSize + 1, 1 << 30, 5 << 30, 1 << 62} {
		if _, err := loadYAML(t, over(n)); err == nil || !strings.Contains(err.Error(), "part_size") {
			t.Errorf("part_size %d: %v", n, err)
		}
	}
	for _, n := range []int64{MinS3PartSize, 8 << 20, MaxS3PartSize} {
		if _, err := loadYAML(t, over(n)); err != nil {
			t.Errorf("part_size %d was refused: %v", n, err)
		}
	}
}

// --- identity: who is calling (design 02, 03) -----------------------------------------------------------

const goodVerify = `
listen: ":8080"
objects:
  catalog: /var/lib/xkl/catalog.db
  s3:
    endpoint: https://garage.example.org
    bucket: xkl
auth:
  mode: verify
  issuer: tiny-auth-ws
  keys_file: /etc/xkl/auth-keys.json
`

func TestAVerifyingConfigurationLoadsAndMayListenAnywhere(t *testing.T) {
	cfg, err := loadYAML(t, goodVerify) // not loopback: nothing here is a fixed user
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthMode() != "verify" || cfg.Auth.Issuer != "tiny-auth-ws" || cfg.Auth.KeysFile != "/etc/xkl/auth-keys.json" {
		t.Errorf("%+v", cfg.Auth)
	}
	if cfg.Auth.Header != DefaultAuthHeader || cfg.Auth.Reload != DefaultAuthReload {
		t.Errorf("defaults: %q %v", cfg.Auth.Header, cfg.Auth.Reload)
	}
	// Without saying the mode, a bucket means verify.
	cfg, err = loadYAML(t, strings.Replace(goodVerify, "  mode: verify\n", "", 1))
	if err != nil || cfg.AuthMode() != "verify" {
		t.Errorf("%v %v", cfg.AuthMode(), err)
	}
	// And the desktop's folder means a fixed user, with or without saying so.
	for _, y := range []string{
		"listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\n",
		"listen: \"127.0.0.1:1\"\nobjects:\n  root: /tmp/x\n  dev_user: me\nauth:\n  mode: dev\n",
	} {
		if cfg, err := loadYAML(t, y); err != nil || cfg.AuthMode() != "dev" {
			t.Errorf("%q: %v %v", y, cfg.AuthMode(), err)
		}
	}
	if cfg, _ := loadYAML(t, "listen: \":1\"\n"); cfg.AuthMode() != "" {
		t.Errorf("no objects, no auth mode: %q", cfg.AuthMode())
	}
}

// The bypass lives in tiny-auth-ws, which hands out a SIGNED dev token (design 03):
// a bypass in each service would leave the real path untested. The orchestrator's own
// fixed user is the desktop's, a folder on loopback; the cloud always verifies.
func TestTheCloudAlwaysVerifiesAndTheFolderHasAFixedUser(t *testing.T) {
	cloud := func(extraObjects, auth string) string {
		return "listen: \"127.0.0.1:1\"\nobjects:\n  catalog: /c.db\n" + extraObjects + "  s3:\n    endpoint: https://h\n    bucket: b\n" + auth
	}
	const okAuth = "auth:\n  issuer: i\n  keys_file: /k.json\n"
	for name, c := range map[string]struct{ yaml, want string }{
		"a bucket with a fixed user":  {cloud("  dev_user: me\n", okAuth), "dev_user"},
		"a bucket and mode dev":       {cloud("", "auth:\n  mode: dev\n  issuer: i\n  keys_file: /k.json\n"), "mode"},
		"a bucket and no auth at all": {cloud("", ""), "auth.issuer"},
		"no issuer":                   {cloud("", "auth:\n  keys_file: /k.json\n"), "auth.issuer"},
		"no keys file":                {cloud("", "auth:\n  issuer: i\n"), "auth.keys_file"},
		"an unknown mode":             {cloud("", "auth:\n  mode: bypass\n  issuer: i\n  keys_file: /k.json\n"), "auth.mode"},
		"a header name with a space":  {cloud("", okAuth+"  header: \"X Bad\"\n"), "auth.header"},
		"a header name with a colon":  {cloud("", okAuth+"  header: \"X-Bad:\"\n"), "auth.header"},
		"a reload under a second":     {cloud("", okAuth+"  reload: 10ms\n"), "auth.reload"},
		"a reload of a day":           {cloud("", okAuth+"  reload: 24h\n"), "auth.reload"},
		"a negative reload":           {cloud("", okAuth+"  reload: -1s\n"), "auth.reload"},
		"a folder and verify":         {"listen: \"127.0.0.1:1\"\nobjects:\n  root: /r\n  dev_user: me\nauth:\n  mode: verify\n  issuer: i\n  keys_file: /k.json\n", "auth.mode"},
		"a folder with an issuer":     {"listen: \"127.0.0.1:1\"\nobjects:\n  root: /r\n  dev_user: me\nauth:\n  issuer: i\n", "auth.issuer"},
		"a folder with a keys file":   {"listen: \"127.0.0.1:1\"\nobjects:\n  root: /r\n  dev_user: me\nauth:\n  keys_file: /k.json\n", "auth.keys_file"},
		"a folder and no user":        {"listen: \"127.0.0.1:1\"\nobjects:\n  root: /r\n", "dev_user"},
		"a folder on every interface": {"listen: \":8080\"\nobjects:\n  root: /r\n  dev_user: me\n", "loopback"},
		"auth with no store":          {"listen: \"127.0.0.1:1\"\nauth:\n  issuer: i\n  keys_file: /k.json\n", "auth"},
	} {
		if _, err := loadYAML(t, c.yaml); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want something about %q)", name, err, c.want)
		}
	}
	// A valid header and reload are taken.
	cfg, err := loadYAML(t, cloud("", okAuth+"  header: X-Identity\n  reload: 5s\n"))
	if err != nil || cfg.Auth.Header != "X-Identity" || cfg.Auth.Reload != 5*time.Second {
		t.Errorf("%+v %v", cfg.Auth, err)
	}
}

func TestTheKeysFileResolvesAgainstTheConfigurationFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	y := "listen: \"127.0.0.1:1\"\nobjects:\n  catalog: c.db\n  s3:\n    endpoint: https://h\n    bucket: b\nauth:\n  issuer: i\n  keys_file: keys/auth.json\n"
	if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Auth.KeysFile != filepath.Join(dir, "keys", "auth.json") {
		t.Errorf("%+v %v", cfg.Auth, err)
	}
	home, _ := os.UserHomeDir()
	y = strings.Replace(y, "keys/auth.json", "~/auth.json", 1)
	if err := os.WriteFile(path, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(path); err != nil || cfg.Auth.KeysFile != filepath.Join(home, "auth.json") {
		t.Errorf("%+v %v", cfg.Auth, err)
	}
}
