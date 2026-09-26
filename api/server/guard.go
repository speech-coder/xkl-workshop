package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/config"
)

// The desktop guard (design 02, Q66).
//
// A server on loopback is not private. Any web page the user has open can send
// requests to localhost, and a page on another site can reach it by pointing its
// own name at 127.0.0.1 (DNS rebinding). Another program on the machine can talk
// to it too. So when the orchestrator is the desktop one, three things must all
// hold for a request to be served:
//
//   - the Host header names this server (so a rebound name is refused),
//   - an Origin header, if the browser sent one, is one of ours (so a page on
//     another site is refused, and Sec-Fetch-Site: cross-site always is),
//   - the request carries the launch token: a random secret made for this run
//     and given only to the application window.
//
// The token travels as a bearer header (the programmatic way) or as a cookie
// (the only way an <audio> element can send one). The window is opened on
// /?token=<token> once; the server sets the cookie, HttpOnly and SameSite=Strict
// so no script and no other site can read or send it, and redirects to the same
// address without the token so it does not stay in the address bar or history.

// guardCookie is the cookie the window's token lives in after the first visit.
const guardCookie = "xkl_token"

// MinTokenBytes is the shortest launch token accepted: a random 128 bits at the
// very least. NewLaunchToken makes 256.
const MinTokenBytes = 32

// NewLaunchToken returns a fresh random token (64 hex characters).
func NewLaunchToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// WriteTokenFile writes the token where the launcher can read it, readable by
// this user alone, and replaces any earlier one in one step.
func WriteTokenFile(path, token string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".launch-token-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(token + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// HostsFor says which Host header values name a server listening on listen: the
// three loopback spellings with its port. It refuses an address that is not
// loopback, because then the Host is whatever the network calls the machine and
// only the operator knows it; extra supplies those.
func HostsFor(listen string, extra []string) ([]string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return nil, fmt.Errorf("listen %q: %w", listen, err)
	}
	// A port the OS picks is not known until after the guard is built, and a guard
	// that does not know its own port refuses every request without saying why.
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return nil, fmt.Errorf("listen %q: the guard needs a fixed port (1-65535) to know the names it answers to", listen)
	}
	var hosts []string
	if host == "localhost" || net.ParseIP(host).IsLoopback() {
		for _, h := range []string{"127.0.0.1", "localhost", "[::1]"} {
			hosts = append(hosts, h+":"+port)
			if port == "80" {
				hosts = append(hosts, h) // a browser leaves the default port out
			}
		}
	} else if len(extra) == 0 {
		return nil, fmt.Errorf("listen %q is not a loopback address, so the names this server answers to are not known: list them in desktop.allowed_hosts", listen)
	}
	return append(hosts, extra...), nil
}

// GuardOptions say what a request must look like.
type GuardOptions struct {
	// Token is the launch token. At least MinTokenBytes long.
	Token string

	// Hosts are the Host header values that name this server.
	Hosts []string

	// Origins are the Origin values a page of ours has, as scheme://host[:port].
	// The server's own hosts over http are always included; add the others (the
	// webview's own origin, a development server's).
	Origins []string
}

// Guard is the check described above. Use Wrap.
type Guard struct {
	token   [sha256.Size]byte
	raw     string
	hosts   map[string]bool
	origins map[string]bool
}

// NewGuard checks the options and returns the guard.
func NewGuard(o GuardOptions) (*Guard, error) {
	if len(o.Token) < MinTokenBytes {
		return nil, fmt.Errorf("the launch token is %d characters; it must be at least %d and random", len(o.Token), MinTokenBytes)
	}
	for i := 0; i < len(o.Token); i++ {
		if !tokenChar(o.Token[i]) {
			return nil, fmt.Errorf("the launch token has a character that a header or cookie cannot carry (position %d); use letters, digits and - . _ ~ + / =", i)
		}
	}
	if len(o.Hosts) == 0 {
		return nil, fmt.Errorf("the guard needs at least one host name to accept")
	}
	g := &Guard{token: sha256.Sum256([]byte(o.Token)), raw: o.Token, hosts: map[string]bool{}, origins: map[string]bool{}}
	for _, h := range o.Hosts {
		h = strings.ToLower(h)
		g.hosts[h] = true
		g.origins["http://"+h] = true
	}
	for _, origin := range o.Origins {
		if err := config.CheckOrigin(origin); err != nil {
			return nil, fmt.Errorf("allowed origin %w", err)
		}
		u, _ := url.Parse(origin) // CheckOrigin has parsed it
		g.origins[strings.ToLower(u.Scheme+"://"+u.Host)] = true
	}
	return g, nil
}

func (g *Guard) valid(candidate string) bool {
	sum := sha256.Sum256([]byte(candidate))
	return subtle.ConstantTimeCompare(sum[:], g.token[:]) == 1
}

// authenticated says whether the request carries the token. A bearer header is
// decided on its own. Otherwise ANY cookie of our name that is right will do:
// cookies are scoped to a host and not to a port, so a server on another port of
// this machine can plant a cookie of the same name, and the browser then sends
// both. Taking only the first would let it lock the window out.
func (g *Guard) authenticated(r *http.Request) bool {
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return g.valid(strings.TrimSpace(h[7:]))
	}
	for _, c := range r.Cookies() {
		if c.Name == guardCookie && g.valid(c.Value) {
			return true
		}
	}
	return false
}

// launchToken finds a token= parameter in a raw query string, and returns the
// query without it. It works on the raw text, not on url.Values, so what else is
// in the query (a parameter with a semicolon, an odd encoding) survives intact.
func launchToken(raw string) (token, rest string, found bool) {
	if raw == "" {
		return "", "", false
	}
	var keep []string
	for _, part := range strings.Split(raw, "&") {
		name, value, _ := strings.Cut(part, "=")
		if name == "token" {
			if !found {
				token, _ = url.QueryUnescape(value)
			}
			found = true
			continue
		}
		keep = append(keep, part)
	}
	return token, strings.Join(keep, "&"), found
}

// tokenChar says whether a byte can be carried by a header or a cookie without
// being altered or dropped on the way.
func tokenChar(b byte) bool {
	return b > 0x20 && b < 0x7f && b != '"' && b != ',' && b != ';' && b != '\\'
}

func refuse(w http.ResponseWriter, code int, msg string) {
	writeError(w, code, msg, "")
}

// Wrap puts the guard in front of next.
func (g *Guard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never CORS: this server is not meant to be read by any page but its own.
		// With no Access-Control headers a browser will not hand a cross-origin
		// page the response, and the checks below stop the request first.
		if !g.hosts[strings.ToLower(r.Host)] {
			refuse(w, http.StatusForbidden, "forbidden host")
			return
		}
		origins := r.Header.Values("Origin")
		if len(origins) > 0 && (len(origins) != 1 || !g.origins[strings.ToLower(origins[0])]) {
			refuse(w, http.StatusForbidden, "forbidden origin")
			return
		}
		// What the browser says about where the request comes from, which a page
		// cannot forge. A request from another origin, or from another PORT of this
		// host (the same "site", so the SameSite cookie goes with it) is ours only
		// if it also carries an Origin we allow: a no-cors image or audio load from
		// a page elsewhere carries none.
		switch r.Header.Get("Sec-Fetch-Site") {
		case "cross-site", "same-site":
			if len(origins) == 0 {
				refuse(w, http.StatusForbidden, "forbidden origin")
				return
			}
		}

		// The first visit of the window: /?token=... sets the cookie and goes on
		// without the token in the address.
		if tok, rest, found := launchToken(r.URL.RawQuery); found && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if !g.valid(tok) {
				refuse(w, http.StatusUnauthorized, "unauthenticated")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: guardCookie, Value: g.raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			// Back to the same place on THIS server: a path that begins with // or
			// /\ would be read by a browser as another host's.
			dest := "/" + strings.TrimLeft(r.URL.EscapedPath(), `/\`)
			if rest != "" {
				dest += "?" + rest
			}
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, dest, http.StatusSeeOther)
			return
		}

		// The health check is how a launcher learns the server is up, before it has
		// opened the window; it says nothing worth guarding.
		if r.Method == http.MethodGet && r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		if !g.authenticated(r) {
			refuse(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GuardFromConfig builds the guard of design 02 from the configuration and the
// environment, or returns nil if there is none.
//
// The token comes from the launcher in XKL_LAUNCH_TOKEN, which is how the desktop
// application starts this server and keeps the token from ever being written
// down. If the guard is required and there is none, one is made and written to
// the token file for whoever launches the window to read. It is never logged.
func GuardFromConfig(cfg config.Config, getenv func(string) string, log *slog.Logger) (*Guard, error) {
	token := strings.TrimSpace(getenv("XKL_LAUNCH_TOKEN")) // an environment variable often ends in a newline
	switch cfg.Desktop.Guard {
	case "off":
		if token != "" {
			log.Warn("a launch token was supplied but desktop.guard is off: the guard is NOT active")
		}
		return nil, nil
	case "on":
	default:
		if token == "" {
			return nil, nil
		}
	}
	if token == "" {
		var err error
		if token, err = NewLaunchToken(); err != nil {
			return nil, err
		}
		if err := WriteTokenFile(cfg.Desktop.TokenFile, token); err != nil {
			return nil, fmt.Errorf("write the launch token: %w", err)
		}
		log.Info("desktop guard on; launch token written", "file", cfg.Desktop.TokenFile)
	} else {
		log.Info("desktop guard on; launch token supplied by the launcher")
	}
	hosts, err := HostsFor(cfg.Listen, cfg.Desktop.AllowedHosts)
	if err != nil {
		return nil, err
	}
	origins := append([]string(nil), cfg.Desktop.AllowedOrigins...)
	for _, o := range strings.Split(getenv("XKL_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	return NewGuard(GuardOptions{Token: token, Hosts: hosts, Origins: origins})
}
