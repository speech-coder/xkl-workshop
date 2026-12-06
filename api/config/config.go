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

	"github.com/speech-coder/xkl-workshop/api/brand"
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

	// Workspaces is the folder the page's workspace is kept in (design 15, §5.4): separate from the corpus, in the user's data folder on
	// the desktop. Empty keeps none, and the page then starts as it always did. A relative path resolves against the config file's
	// directory.
	Workspaces string `yaml:"workspaces"`

	// Sources is the file the folders a user added as sources are kept in (design 20, §3.1a): a JSON list of absolute paths. Empty
	// means none can be added (the hosted deployment: its sources are set by the operator). A relative path resolves against the
	// config file's directory.
	Sources string `yaml:"sources"`

	Services []Service `yaml:"services"`

	// Auth says who is calling the object routes.
	Auth Auth `yaml:"auth"`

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

// S3 says where the cloud's object store is: one bucket of an S3-compatible
// server (Garage in production). It is the alternative to Objects.Root, which is
// the desktop's folder. The credentials are not here (W18): they come from the
// environment, or from files named here, see Credentials.
type S3 struct {
	// Endpoint is the base URL of the S3 API: scheme and host, no path. Plain http
	// is accepted (a local server for development) and is warned about at start-up
	// when it is not on this machine.
	Endpoint string `yaml:"endpoint"`

	// Region the bucket is in. Garage accepts any name; it is part of the
	// request signature. Empty means us-east-1.
	Region string `yaml:"region"`

	// Bucket holds the tree. Users' trees are under users/<id>/ in it, and the
	// server touches nothing outside users/ (the operator's own objects there
	// are none of its business).
	Bucket string `yaml:"bucket"`

	// AccessKeyFile and SecretKeyFile name files that hold the credentials, for
	// where an environment variable is the wrong tool (a mounted secret). A
	// leading ~/ is the home folder and a relative path resolves against this
	// file's directory. The environment, if set, wins.
	AccessKeyFile string `yaml:"access_key_file"`
	SecretKeyFile string `yaml:"secret_key_file"`

	// PartSize is the size of one part of a multipart upload, and so the most
	// memory an upload holds. 0 means 8 MiB; S3 refuses parts under 5 MiB, and
	// this server accepts at most 256 MiB.
	PartSize int64 `yaml:"part_size"`

	// AccessKey and SecretKey exist only to be refused: a credential in a
	// configuration file ends up in version control (W18).
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
}

// Auth says who is calling (design 02, 03).
//
// There are two ways, and the store decides which: the desktop's folder is one
// person's tree and every request is that one person (mode dev, a fixed user, on
// loopback), while the cloud's bucket holds many people's and every request must carry
// a signed identity token (mode verify) that tiny-auth-ws made and the proxy passed on.
//
// The orchestrator has no bypass of its own in the cloud. Design 03 puts it in
// tiny-auth-ws, which hands out a properly SIGNED dev token, so that the service
// behind it still verifies a signature, reads a user from claims and scopes by owner:
// a bypass in each service would leave the real identity path untested, and the first
// sign of that would be in production.
type Auth struct {
	// Mode is "dev" (the folder's fixed user, objects.dev_user) or "verify" (signed
	// tokens). Empty means dev with a folder and verify with a bucket; the other
	// pairings are refused.
	Mode string `yaml:"mode"`

	// Issuer is the issuer a token must name. Required with verify.
	Issuer string `yaml:"issuer"`

	// KeysFile is a JWK Set (RFC 8037, Ed25519) of the public keys whose tokens are
	// believed. Required with verify. A relative path resolves against this file's
	// directory and a leading ~/ is the home folder. It is read again while the
	// server runs (see Reload), so keys can be rotated without a restart.
	KeysFile string `yaml:"keys_file"`

	// Header carries the token, set by the proxy after tiny-auth-ws has validated
	// the session. Default DefaultAuthHeader.
	Header string `yaml:"header"`

	// Reload is how often the keys file is looked at for a change. Default
	// DefaultAuthReload; at least a second and at most an hour.
	Reload time.Duration `yaml:"reload"`
}

// DefaultAuthHeader and DefaultAuthReload are what Auth.Header and Auth.Reload are when
// not set. The header is the same as tiny-auth-lib's DefaultHeader, which a test keeps so.
const (
	DefaultAuthHeader = "X-Tiny-Auth-Token"
	DefaultAuthReload = 30 * time.Second
)

// Environment variables that carry the S3 credentials (W18).
const (
	EnvS3AccessKey = "XKL_S3_ACCESS_KEY"
	EnvS3SecretKey = "XKL_S3_SECRET_KEY"
)

// MinS3PartSize is what S3 accepts for every part of an upload but the last.
const MinS3PartSize = 5 << 20

// MaxS3PartSize is the largest part_size accepted. S3 itself takes 5 GiB, but an
// upload holds a part in memory, so the setting is the most one upload costs and
// the number is a bound on the server and not on the protocol. It is the same
// number as store.MaxS3PartSize, which a test keeps so.
const MaxS3PartSize = 256 << 20

// Credentials finds the access key and the secret key: each from its environment
// variable if that is set, otherwise from its file. A failure names what is
// missing and where to put it, never a value.
func (s S3) Credentials(getenv func(string) string) (access, secret string, err error) {
	if access, err = credential(getenv, EnvS3AccessKey, s.AccessKeyFile, "access key", "access_key_file"); err != nil {
		return "", "", err
	}
	if secret, err = credential(getenv, EnvS3SecretKey, s.SecretKeyFile, "secret key", "secret_key_file"); err != nil {
		return "", "", err
	}
	return access, secret, nil
}

func credential(getenv func(string) string, env, file, what, option string) (string, error) {
	if v := strings.TrimSpace(getenv(env)); v != "" {
		return v, nil
	}
	if file == "" {
		return "", fmt.Errorf("no S3 %s: set %s, or name a file in objects.s3.%s", what, env, option)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("read the S3 %s file: %w", what, err)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("the S3 %s file %s is empty", what, file)
	}
	return v, nil
}

// Objects is the object store and its limits. With neither Root nor S3 the
// object routes are not served.
type Objects struct {
	// Root is the folder holding the user's tree (the data folder (brand.DataDir) on the desktop). A
	// relative path resolves against the config file's directory. It is the
	// alternative to S3.
	Root string `yaml:"root"`

	// S3 is the cloud's store: a bucket, with each user's tree under
	// users/<id>/. It is the alternative to Root.
	S3 S3 `yaml:"s3"`

	// S3Present says the configuration file has an s3 section, empty or not. Load
	// sets it. Without it "s3: {}" would equal "no section", the missing endpoint
	// and bucket would go unreported, and the server would start with no store, or
	// with the folder if root were set too.
	S3Present bool `yaml:"-"`

	// DevUser serves every request as this one user, with no authentication. It is
	// the desktop's: required with Root (the folder is one person's tree) and
	// refused with S3, whose users are verified (see Auth). It must never face a
	// network with more than one person on it, which is why only loopback may reach
	// it.
	DevUser string `yaml:"dev_user"`

	// MaxDocumentBytes is the largest JSON document accepted. 0 means 4 MiB.
	MaxDocumentBytes int `yaml:"max_document_bytes"`

	// Catalog is the bbolt file listing what is in the store, and the change
	// feed. It is derived and can be deleted: it is rebuilt from the store at
	// the next start. It must NOT be inside Root (it would be listed as an
	// object). Empty means beside Root, as <root>.catalog.db. With S3 there is no
	// folder to be beside, so it is required: a local file, on the server.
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

// AuthMode is "dev" or "verify" for a server that serves objects, and "" for one
// that does not. Said as nothing, a bucket means verify and a folder means dev.
func (c Config) AuthMode() string {
	switch {
	case !c.Objects.Enabled():
		return ""
	case c.Auth.Mode != "":
		return c.Auth.Mode
	case c.Objects.Cloud():
		return "verify"
	}
	return "dev"
}

// Enabled says whether the object routes are served: there is a store.
func (o Objects) Enabled() bool { return o.Root != "" || o.Cloud() }

// Cloud says whether the store is a bucket and not a folder.
func (o Objects) Cloud() bool { return o.S3Present || o.S3 != S3{} }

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
	if c.Objects.Root != "" && c.Objects.Cloud() {
		problems = append(problems, "objects.root and objects.s3 are alternatives (the desktop's folder or the cloud's bucket): set one")
	}
	if c.Objects.Root != "" && c.Objects.DevUser == "" {
		problems = append(problems, "objects.dev_user is required with objects.root: the folder is one person's tree, and this is who")
	}
	if c.Objects.Cloud() && c.Objects.DevUser != "" {
		problems = append(problems, "objects.dev_user must not be set with objects.s3: a bucket holds many people's trees and identity is verified (see auth)")
	}
	problems = append(problems, c.authProblems()...)
	if c.Objects.Cloud() {
		problems = append(problems, c.Objects.S3.problems()...)
		if c.Objects.Catalog == "" {
			problems = append(problems, "objects.catalog is required with objects.s3: there is no folder to put it beside, so say where on this server it lives")
		}
	}
	// A fixed user answers every request as one person with no authentication, so only
	// loopback may reach it. Verified identity has no such need: it can sit behind a
	// proxy on any interface.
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

// authProblems lists what is wrong with the auth section for the store there is.
func (c Config) authProblems() []string {
	a := c.Auth
	var p []string
	switch a.Mode {
	case "", "dev", "verify":
	default:
		p = append(p, fmt.Sprintf("auth.mode is %q, want dev or verify", a.Mode))
		return p
	}
	if !c.Objects.Enabled() {
		if a != (Auth{}) {
			p = append(p, "auth is for the object routes: set objects.root or objects.s3")
		}
		return p
	}
	switch {
	case c.Objects.Cloud() && a.Mode == "dev":
		return append(p, "auth.mode dev is the desktop's, for a folder (objects.root): a bucket always verifies identity, because the development bypass lives in tiny-auth-ws, which issues a signed token (design 03)")
	case c.Objects.Root != "" && a.Mode == "verify":
		return append(p, "auth.mode verify needs a bucket (objects.s3): a folder is one person's tree")
	}
	if c.AuthMode() == "dev" {
		for name, set := range map[string]bool{"issuer": a.Issuer != "", "keys_file": a.KeysFile != "", "header": a.Header != "", "reload": a.Reload != 0} {
			if set {
				p = append(p, "auth."+name+" is for mode verify, and a folder has a fixed user")
			}
		}
		return p
	}
	if a.Issuer == "" {
		p = append(p, "auth.issuer is required with a bucket: the issuer a token must name (tiny-auth-ws)")
	}
	if a.KeysFile == "" {
		p = append(p, "auth.keys_file is required with a bucket: a JWK Set of the public keys whose tokens are believed")
	}
	if a.Header != "" && !headerName(a.Header) {
		p = append(p, "auth.header is not a header name (letters, digits and - only)")
	}
	if a.Reload != 0 && (a.Reload < time.Second || a.Reload > time.Hour) {
		p = append(p, "auth.reload must be between 1s and 1h")
	}
	return p
}

func headerName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// problems lists what is wrong with an S3 section.
func (s S3) problems() []string {
	var p []string
	if u, err := url.Parse(s.Endpoint); s.Endpoint == "" {
		p = append(p, "objects.s3.endpoint is empty")
	} else if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		// The value is not repeated: an endpoint can carry a credential (user:password@host,
		// a token in the query), and this message is logged.
		p = append(p, "objects.s3.endpoint is not of the form http(s)://host[:port], with no user name, path, query or fragment")
	}
	if s.Bucket == "" {
		p = append(p, "objects.s3.bucket is empty")
	}
	if s.PartSize < 0 || (s.PartSize > 0 && s.PartSize < MinS3PartSize) {
		p = append(p, fmt.Sprintf("objects.s3.part_size is %d: S3 refuses parts under %d bytes (5 MiB); 0 means the default", s.PartSize, MinS3PartSize))
	}
	if s.PartSize > MaxS3PartSize {
		p = append(p, fmt.Sprintf("objects.s3.part_size is %d: an upload holds a part in memory, so it may be at most %d bytes (256 MiB)", s.PartSize, MaxS3PartSize))
	}
	if s.AccessKey != "" || s.SecretKey != "" {
		p = append(p, "objects.s3 holds a credential in the configuration file, which would end up in version control (W18): set "+EnvS3AccessKey+" and "+EnvS3SecretKey+" in the environment, or name files with access_key_file and secret_key_file")
	}
	return p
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
		return filepath.Join(userConfigDir, brand.AppName, "launch-token")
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
// and the desktop root is conventionally the data folder (brand.DataDir). Anything else beginning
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
	// Whether an s3 section is there at all, which its fields cannot say if it is
	// empty. Read as a map of nodes, so that even "s3:" (a null) is a key that is there.
	var probe struct {
		Objects map[string]yaml.Node `yaml:"objects"`
	}
	if err := yaml.Unmarshal(raw, &probe); err == nil {
		if _, ok := probe.Objects["s3"]; ok {
			cfg.Objects.S3Present = true
		}
	}

	// A relative corpus path resolves against the CONFIG FILE's directory, not
	// the working directory. Otherwise `-config` only appears to free the
	// caller from where it stands: the flag would work from anywhere while the
	// corpus silently would not, which is the same trap in a less obvious
	// place.
	if !filepath.IsAbs(cfg.Corpus) {
		cfg.Corpus = filepath.Join(filepath.Dir(path), cfg.Corpus)
	}
	if cfg.Sources != "" {
		cfg.Sources = expandHome(cfg.Sources)
		if !filepath.IsAbs(cfg.Sources) {
			cfg.Sources = filepath.Join(filepath.Dir(path), cfg.Sources)
		}
	}
	if cfg.Workspaces != "" {
		cfg.Workspaces = expandHome(cfg.Workspaces)
		if !filepath.IsAbs(cfg.Workspaces) {
			cfg.Workspaces = filepath.Join(filepath.Dir(path), cfg.Workspaces)
		}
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
	if cfg.AuthMode() == "verify" {
		if cfg.Auth.Header == "" {
			cfg.Auth.Header = DefaultAuthHeader
		}
		if cfg.Auth.Reload == 0 {
			cfg.Auth.Reload = DefaultAuthReload
		}
		if cfg.Auth.KeysFile != "" {
			cfg.Auth.KeysFile = expandHome(cfg.Auth.KeysFile)
			if !filepath.IsAbs(cfg.Auth.KeysFile) {
				cfg.Auth.KeysFile = filepath.Join(filepath.Dir(path), cfg.Auth.KeysFile)
			}
		}
	}
	if cfg.Objects.Cloud() {
		here := func(p string) string {
			if p = expandHome(p); p != "" && !filepath.IsAbs(p) {
				p = filepath.Join(filepath.Dir(path), p)
			}
			return p
		}
		cfg.Objects.Catalog = here(cfg.Objects.Catalog)
		cfg.Objects.S3.AccessKeyFile = here(cfg.Objects.S3.AccessKeyFile)
		cfg.Objects.S3.SecretKeyFile = here(cfg.Objects.S3.SecretKeyFile)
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
