// Package config loads the orchestrator's YAML configuration.
//
// Zen of Go, item 11: configuration is a serializable object, not a pile of
// globals. Everything here is passed explicitly to whatever needs it, so a
// test can construct one without touching the filesystem.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Service is one registered DSP service. Per W22 it carries an endpoint and
// nothing else: what a service can DO is discovered by calling its
// /capabilities, never declared here. A registry that hardcodes schemas
// describes the service it was written against rather than the one running,
// and the two drift in silence.
type Service struct {
	Name    string `yaml:"name"`
	BaseURL string `yaml:"base_url"`
	Health  string `yaml:"health"`
}

type Config struct {
	Listen string `yaml:"listen"`

	// Corpus is the directory holding waveforms and their sidecars. W10: a
	// corpus is a folder of files, the way linguists already keep them.
	Corpus string `yaml:"corpus"`

	Services []Service `yaml:"services"`

	// How often to re-ask each service what it can do. A service that gains
	// an analyzer becomes usable without restarting this one.
	CapabilitiesRefresh time.Duration `yaml:"capabilities_refresh"`

	// Timeout for a single call to a DSP service.
	ServiceTimeout time.Duration `yaml:"service_timeout"`

	Log Log `yaml:"log"`

	// Objects configures the JSON object store behind /api/store (design 04).
	Objects Objects `yaml:"objects"`

	// Desktop configures the guard of design 02 (Q66): the launch token and the
	// Host and Origin checks that keep a loopback server private to the person
	// running it.
	Desktop Desktop `yaml:"desktop"`
}

// Desktop is the guard of a loopback server.
type Desktop struct {
	// Guard is "auto" (the default), "on" or "off". Auto turns the guard on when
	// the launcher supplies a token in XKL_LAUNCH_TOKEN, which is how the desktop
	// application starts this server. On makes it required, and makes a token
	// (written to TokenFile) if the launcher did not supply one. Off disables it
	// even if a token was supplied, for development only.
	Guard string `yaml:"guard"`

	// TokenFile is where a token this server makes is written, readable by this
	// user alone. Relative paths resolve against this file's directory. Default
	// .launch-token beside it, or on Windows launch-token in the user's profile
	// (see DefaultTokenFile for why).
	TokenFile string `yaml:"token_file"`

	// AllowedOrigins are the Origin values of pages that may call this server, as
	// scheme://host[:port], besides its own address: the webview's origin, or a
	// development server's. XKL_ALLOWED_ORIGINS (comma separated) adds to these.
	AllowedOrigins []string `yaml:"allowed_origins"`

	// AllowedHosts are Host header values this server answers to, needed only
	// when it does not listen on loopback.
	AllowedHosts []string `yaml:"allowed_hosts"`
}

// Objects is the object store and its limits. Empty Root means the object
// routes are not served.
type Objects struct {
	// Root is the folder holding the user's tree (~/.mxklab on the desktop). A
	// relative path resolves against the config file's directory.
	Root string `yaml:"root"`

	// DevUser serves every request as this one user, with no authentication.
	// It is required while Root is set, because the identity middleware does
	// not exist yet, and it is the development and desktop bypass of design 02
	// after that: it must never face a network with more than one person on it.
	DevUser string `yaml:"dev_user"`

	// MaxDocumentBytes is the largest JSON document accepted. 0 means 4 MiB.
	MaxDocumentBytes int `yaml:"max_document_bytes"`

	// Catalog is the bbolt file listing what is in the store, and the change
	// feed. It is derived and can be deleted: it is rebuilt from the store at
	// the next start. It must NOT be inside Root (it would be listed as an
	// object). Empty means beside Root, as <root>.catalog.db.
	Catalog string `yaml:"catalog"`

	// QuotaBytes is how much each user may store, history and recordings
	// included. 0 means no limit, which is right on the desktop. A save or an
	// upload that would pass it is refused (507); deleting is never refused, so a
	// user over the limit can always get back under it. Lowering it takes effect
	// at the next write.
	QuotaBytes int64 `yaml:"quota_bytes"`

	// MaxBlobBytes is the largest recording accepted. 0 means 512 MiB.
	MaxBlobBytes int64 `yaml:"max_blob_bytes"`
}

// Log configures per-request logging only. It does not gate startup messages:
// those are logged at every level, because a log whose first lines are missing
// cannot be interpreted at all. See package logging for the rule.
type Log struct {
	// info, warn or error. Empty means the default, and XKL_LOG_LEVEL
	// overrides whatever is here.
	Level string `yaml:"level"`

	// Zero means the package default. Both are here rather than hardcoded
	// because what counts as slow differs between a laptop and a deployment,
	// and a threshold you cannot move is one people stop trusting.
	Slow       time.Duration `yaml:"slow"`
	LargeBytes int64         `yaml:"large_bytes"`
}

func Default() Config {
	return Config{
		Listen:              ":8080",
		Corpus:              "corpus",
		CapabilitiesRefresh: 60 * time.Second,
		ServiceTimeout:      30 * time.Second,
	}
}

// Validate reports every problem it finds rather than the first, because a
// half-corrected config file costs another restart to discover the next fault.
func (c Config) Validate() error {
	var problems []string

	if c.Listen == "" {
		problems = append(problems, "listen is empty")
	}
	if c.Corpus == "" {
		problems = append(problems, "corpus is empty")
	}
	if c.Objects.Root != "" && c.Objects.DevUser == "" {
		problems = append(problems, "objects.dev_user is required when objects.root is set: there is no other way to say who is calling yet")
	}
	if c.Objects.Root != "" && !loopback(c.Listen) {
		problems = append(problems, fmt.Sprintf("listen %q is not a loopback address: objects.dev_user serves every request as one user with no authentication, so it may only listen on 127.0.0.1, [::1] or localhost", c.Listen))
	}
	if c.Objects.MaxDocumentBytes < 0 {
		problems = append(problems, "objects.max_document_bytes is negative")
	}
	if c.Objects.Root != "" && c.Objects.Catalog != "" && inside(c.Objects.Root, c.Objects.Catalog) {
		problems = append(problems, "objects.catalog is inside objects.root: it would be listed as one of the user's objects")
	}
	switch c.Desktop.Guard {
	case "", "auto", "on", "off":
	default:
		problems = append(problems, fmt.Sprintf("desktop.guard is %q, want auto, on or off", c.Desktop.Guard))
	}
	for i, o := range c.Desktop.AllowedOrigins {
		if err := CheckOrigin(o); err != nil {
			problems = append(problems, fmt.Sprintf("desktop.allowed_origins[%d] %v", i, err))
		}
	}
	for i, h := range c.Desktop.AllowedHosts {
		if strings.TrimSpace(h) == "" || strings.ContainsAny(h, "/ ") {
			problems = append(problems, fmt.Sprintf("desktop.allowed_hosts[%d] %q is not a host[:port]", i, h))
		}
	}
	if c.Objects.QuotaBytes < 0 {
		problems = append(problems, "objects.quota_bytes is negative")
	}
	if c.Objects.MaxBlobBytes < 0 {
		problems = append(problems, "objects.max_blob_bytes is negative")
	}
	seen := map[string]bool{}
	for i, s := range c.Services {
		switch {
		case s.Name == "":
			problems = append(problems, fmt.Sprintf("services[%d]: name is empty", i))
		case s.BaseURL == "":
			problems = append(problems, fmt.Sprintf("services[%d] %q: base_url is empty", i, s.Name))
		case seen[s.Name]:
			problems = append(problems, fmt.Sprintf("services[%d]: duplicate name %q", i, s.Name))
		}
		seen[s.Name] = true
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid configuration: %v", problems)
	}
	return nil
}

// inside reports whether path is root or lies under it, after resolving any
// symbolic links in the parts of either that exist. A catalog reached through a
// link into the root is as inside as one written inside it.
func inside(root, path string) bool {
	r, p := realPath(root), realPath(path)
	return p == r || strings.HasPrefix(p, r+string(filepath.Separator))
}

// realPath resolves links in the deepest part of p that exists and appends the
// rest, so it works for a file or folder that has not been made yet.
func realPath(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for cur := p; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// DefaultTokenFile is where a launch token this server makes is written when
// the configuration does not say: beside the configuration file, except on
// Windows, where it goes in the user's own profile (userConfigDir, %AppData%).
//
// The file is made with mode 0600, which on Windows only clears or sets the
// read-only attribute and creates no ACL, so a file in a shared or inherited
// folder can be read by other local accounts. A user's profile is closed to
// other accounts by Windows itself, which is the protection relied on there.
// A token_file the operator names is theirs to place.
func DefaultTokenFile(goos, configDir, userConfigDir string) string {
	if goos == "windows" && userConfigDir != "" {
		return filepath.Join(userConfigDir, "mxklab", "launch-token")
	}
	return filepath.Join(configDir, ".launch-token")
}

// CheckOrigin says whether o is an HTTP Origin as a browser sends it:
// scheme://host[:port] and nothing more. A path, query, fragment or user name
// is not part of an Origin, so one that has any would never match a request and
// would only fail later and silently. The guard and the configuration both use
// this, so they cannot disagree.
func CheckOrigin(o string) error {
	bad := fmt.Errorf("%q is not of the form scheme://host[:port]", o)
	// Look at the text as well as the parsed URL: "http://h#" and "http://h?" parse
	// to an empty fragment and an empty query and look clean.
	if strings.ContainsAny(o, "#?") {
		return bad
	}
	u, err := url.Parse(o)
	if err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" || u.User != nil {
		return bad
	}
	return nil
}

// expandHome turns a leading "~" or "~/" into the home folder. A shell would
// have done it for a command-line argument; nothing does it for a YAML string,
// and the desktop root is conventionally ~/.mxklab. Anything else beginning
// with ~ (a folder called ~x) is left alone.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, p[1:])
}

// loopback reports whether a listen address can only be reached from this
// machine. An empty host (":8080") listens on every interface.
func loopback(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil || host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Load reads a YAML file. The path is a parameter rather than a constant:
// xkl-ws hardcodes "config/config.yaml" relative to the working directory,
// which quietly makes the working directory part of the deployment contract.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	// A relative corpus path resolves against the CONFIG FILE's directory, not
	// the working directory. Otherwise `-config` only appears to free the
	// caller from where it stands: the flag would work from anywhere while the
	// corpus silently would not, which is the same trap in a less obvious
	// place.
	if !filepath.IsAbs(cfg.Corpus) {
		cfg.Corpus = filepath.Join(filepath.Dir(path), cfg.Corpus)
	}
	if cfg.Objects.Root != "" {
		cfg.Objects.Root = expandHome(cfg.Objects.Root)
		if !filepath.IsAbs(cfg.Objects.Root) {
			cfg.Objects.Root = filepath.Join(filepath.Dir(path), cfg.Objects.Root)
		}
		if cfg.Objects.Catalog == "" {
			cfg.Objects.Catalog = filepath.Clean(cfg.Objects.Root) + ".catalog.db"
		} else {
			cfg.Objects.Catalog = expandHome(cfg.Objects.Catalog)
			if !filepath.IsAbs(cfg.Objects.Catalog) {
				cfg.Objects.Catalog = filepath.Join(filepath.Dir(path), cfg.Objects.Catalog)
			}
		}
	}
	if cfg.Desktop.TokenFile == "" {
		userDir, _ := os.UserConfigDir()
		cfg.Desktop.TokenFile = DefaultTokenFile(runtime.GOOS, filepath.Dir(path), userDir)
	} else {
		cfg.Desktop.TokenFile = expandHome(cfg.Desktop.TokenFile)
		if !filepath.IsAbs(cfg.Desktop.TokenFile) {
			cfg.Desktop.TokenFile = filepath.Join(filepath.Dir(path), cfg.Desktop.TokenFile)
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, nil
}
