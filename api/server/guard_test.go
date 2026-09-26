package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/registry"
)

const secret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func newGuard(t *testing.T, origins ...string) *Guard {
	t.Helper()
	hosts, err := HostsFor("127.0.0.1:8080", nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewGuard(GuardOptions{Token: secret, Hosts: hosts, Origins: origins})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// ok is a handler that says it was reached.
var ok = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "reached") })

func hit(h http.Handler, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Host = "127.0.0.1:8080"
	for k, v := range hdr {
		if k == "Host" {
			r.Host = v
		} else {
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var bearer = map[string]string{"Authorization": "Bearer " + secret}

func with(base map[string]string, kv ...string) map[string]string {
	m := map[string]string{}
	for k, v := range base {
		m[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func TestTheTokenIsRequired(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	for name, c := range map[string]struct {
		hdr  map[string]string
		want int
	}{
		"none":                           {nil, 401},
		"a wrong token":                  {map[string]string{"Authorization": "Bearer nope"}, 401},
		"the token cut short":            {map[string]string{"Authorization": "Bearer " + secret[:63]}, 401},
		"the token with extra":           {map[string]string{"Authorization": "Bearer " + secret + "x"}, 401},
		"basic auth":                     {map[string]string{"Authorization": "Basic " + secret}, 401},
		"bearer, no token":               {map[string]string{"Authorization": "Bearer "}, 401},
		"the token as a bare header":     {map[string]string{"Authorization": secret}, 401},
		"the bearer":                     {bearer, 200},
		"bearer in any case":             {map[string]string{"Authorization": "bearer " + secret}, 200},
		"the cookie":                     {map[string]string{"Cookie": guardCookie + "=" + secret}, 200},
		"a wrong cookie":                 {map[string]string{"Cookie": guardCookie + "=nope"}, 401},
		"a bad bearer and a good cookie": {map[string]string{"Authorization": "Bearer nope", "Cookie": guardCookie + "=" + secret}, 401},
	} {
		if w := hit(h, "GET", "/api/corpus", c.hdr); w.Code != c.want {
			t.Errorf("%s: %d, want %d", name, w.Code, c.want)
		}
	}
	// Every method needs it.
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
		if w := hit(h, m, "/api/store/objects/x.json", nil); w.Code != 401 {
			t.Errorf("%s: %d", m, w.Code)
		}
	}
}

func TestTheQueryStringIsNotAWayIn(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	// A token in the address is exchanged for the cookie on a GET; it never
	// authenticates a request itself, and never on a method that changes things.
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		if w := hit(h, m, "/api/store/objects/x.json?token="+secret, nil); w.Code != 401 {
			t.Errorf("%s with the token in the address: %d", m, w.Code)
		}
	}
	if w := hit(h, "GET", "/api/corpus?token="+secret, nil); w.Code != 303 {
		t.Errorf("GET: %d", w.Code)
	}
}

func TestTheWindowOpensOnTheTokenAndKeepsACookie(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	w := hit(h, "GET", "/index.html?token="+secret+"&view=wave&x=%C3%A9", nil)
	if w.Code != 303 {
		t.Fatalf("%d", w.Code)
	}
	loc := w.Header().Get("Location")
	if strings.Contains(loc, "token") || loc != "/index.html?view=wave&x=%C3%A9" {
		t.Errorf("redirected to %q: the token must be gone and the rest kept", loc)
	}
	var c *http.Cookie
	for _, k := range w.Result().Cookies() {
		if k.Name == guardCookie {
			c = k
		}
	}
	if c == nil || c.Value != secret || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Fatalf("%+v", c)
	}
	if w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%v", w.Header())
	}
	// HEAD works the same; a wrong token gets no cookie.
	if hit(h, "HEAD", "/?token="+secret, nil).Code != 303 {
		t.Error("HEAD")
	}
	bad := hit(h, "GET", "/?token=nope", nil)
	if bad.Code != 401 || len(bad.Result().Cookies()) != 0 {
		t.Errorf("%d %v", bad.Code, bad.Result().Cookies())
	}
	// The cookie then opens the door.
	if w := hit(h, "GET", "/api/corpus", map[string]string{"Cookie": guardCookie + "=" + c.Value}); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
}

func TestAnotherSitesNameForThisServerIsRefused(t *testing.T) {
	// DNS rebinding: a page at evil.example points its name at 127.0.0.1, so the
	// request arrives here carrying that name. Even with the token.
	h := newGuard(t).Wrap(ok)
	for _, host := range []string{"evil.example", "evil.example:8080", "127.0.0.1", "127.0.0.1:9999", "localhost:8080.evil.example", "", "127.0.0.1:8080.evil.example", "[::2]:8080", "0.0.0.0:8080"} {
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Host", host)); w.Code != 403 {
			t.Errorf("Host %q: %d", host, w.Code)
		}
	}
	for _, host := range []string{"127.0.0.1:8080", "localhost:8080", "[::1]:8080", "LOCALHOST:8080"} {
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Host", host)); w.Code != 200 {
			t.Errorf("Host %q: %d", host, w.Code)
		}
	}
	// The health check is not exempt from this.
	if w := hit(h, "GET", "/api/health", map[string]string{"Host": "evil.example"}); w.Code != 403 {
		t.Errorf("health with a rebound name: %d", w.Code)
	}
}

func TestAPageOnAnotherSiteIsRefusedEvenWithTheToken(t *testing.T) {
	h := newGuard(t, "http://localhost:5173", "tauri://localhost").Wrap(ok)
	for name, origin := range map[string]string{
		"another site": "http://evil.example", "https": "https://localhost:8080", "another port": "http://localhost:9999",
		"null": "null", "a lookalike": "http://localhost:8080.evil.example", "a path": "http://localhost:8080/x",
	} {
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Origin", origin)); w.Code != 403 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	for _, origin := range []string{"http://127.0.0.1:8080", "http://localhost:8080", "http://[::1]:8080", "http://localhost:5173", "tauri://localhost", "HTTP://LOCALHOST:8080"} {
		if w := hit(h, "POST", "/api/analyze", with(bearer, "Origin", origin)); w.Code != 200 {
			t.Errorf("Origin %s: %d", origin, w.Code)
		}
	}
	// No Origin at all is a program, not a page: allowed with the token.
	if w := hit(h, "GET", "/api/corpus", bearer); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
	// Two Origin headers are never ours.
	r := httptest.NewRequest("GET", "/api/corpus", nil)
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Add("Origin", "http://localhost:8080")
	r.Header.Add("Origin", "http://evil.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Errorf("two Origins: %d", w.Code)
	}
	// And a request that merely carries a foreign Origin without the token is refused first for the origin.
	if w := hit(h, "GET", "/api/health", map[string]string{"Origin": "http://evil.example"}); w.Code != 403 {
		t.Errorf("health from another site: %d", w.Code)
	}
}

func TestACrossSiteRequestIsRefusedUnlessItsOriginIsAllowed(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	if w := hit(h, "GET", "/api/corpus", with(bearer, "Sec-Fetch-Site", "cross-site")); w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
	// Sec-Fetch-Site: cross-site carries no Origin for a plain <img>; the cookie is
	// SameSite=Strict so none is sent, but the header settles it first.
	if w := hit(h, "GET", "/api/health", map[string]string{"Sec-Fetch-Site": "cross-site"}); w.Code != 403 {
		t.Errorf("health: %d", w.Code)
	}
	for _, v := range []string{"same-origin", "none", ""} {
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Sec-Fetch-Site", v)); w.Code != 200 {
			t.Errorf("Sec-Fetch-Site %q: %d", v, w.Code)
		}
	}
}

func TestOnlyTheHealthCheckNeedsNoToken(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	if w := hit(h, "GET", "/api/health", nil); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
	for _, c := range [][2]string{{"POST", "/api/health"}, {"GET", "/api/health/x"}, {"GET", "/api/healthz"}, {"GET", "/api/store/list"}, {"GET", "/api/health/../corpus"}, {"GET", "/"}} {
		if w := hit(h, c[0], c[1], nil); w.Code != 401 {
			t.Errorf("%s %s: %d", c[0], c[1], w.Code)
		}
	}
}

func TestThereAreNoCORSHeadersAndAPreflightGetsNothing(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	for _, hdr := range []map[string]string{
		nil, bearer, {"Origin": "http://evil.example"}, with(bearer, "Origin", "http://localhost:8080"),
		{"Origin": "http://evil.example", "Access-Control-Request-Method": "PUT"},
	} {
		for _, m := range []string{"GET", "OPTIONS", "PUT"} {
			w := hit(h, m, "/api/store/objects/x.json", hdr)
			for k := range w.Header() {
				if strings.HasPrefix(strings.ToLower(k), "access-control-") {
					t.Errorf("%s %v: %s", m, hdr, k)
				}
			}
		}
	}
	if w := hit(h, "OPTIONS", "/api/store/objects/x.json", map[string]string{"Origin": "http://evil.example", "Access-Control-Request-Method": "PUT"}); w.Code != 403 {
		t.Errorf("a cross-site preflight: %d", w.Code)
	}
}

func TestTheGuardNeedsARealTokenAndAHost(t *testing.T) {
	hosts, _ := HostsFor("127.0.0.1:8080", nil)
	for _, tok := range []string{"", "short", strings.Repeat("a", MinTokenBytes-1)} {
		if _, err := NewGuard(GuardOptions{Token: tok, Hosts: hosts}); err == nil {
			t.Errorf("token %q accepted", tok)
		}
	}
	if _, err := NewGuard(GuardOptions{Token: secret}); err == nil {
		t.Error("no hosts accepted")
	}
	for _, o := range []string{"localhost:5173", "http://", "http://x/path", "http://x?q=1", "http://u:p@x", "not a url", "/rel"} {
		if _, err := NewGuard(GuardOptions{Token: secret, Hosts: hosts, Origins: []string{o}}); err == nil {
			t.Errorf("origin %q accepted", o)
		}
	}
}

func TestHostsForAListenAddress(t *testing.T) {
	for listen, want := range map[string]string{
		"127.0.0.1:8080": "127.0.0.1:8080 localhost:8080 [::1]:8080",
		"localhost:9000": "127.0.0.1:9000 localhost:9000 [::1]:9000",
		"[::1]:8080":     "127.0.0.1:8080 localhost:8080 [::1]:8080",
		"127.0.0.1:80":   "127.0.0.1:80 127.0.0.1 localhost:80 localhost [::1]:80 [::1]",
	} {
		got, err := HostsFor(listen, nil)
		if err != nil || strings.Join(got, " ") != want {
			t.Errorf("%s: %v %v", listen, got, err)
		}
	}
	for _, listen := range []string{":8080", "0.0.0.0:8080", "192.168.1.5:8080", "example.org:80", "8080", ""} {
		if _, err := HostsFor(listen, nil); err == nil {
			t.Errorf("%q: a server that is not on loopback was given loopback names", listen)
		}
	}
	// A server behind a name the operator gives.
	got, err := HostsFor(":8080", []string{"xkl.example"})
	if err != nil || strings.Join(got, " ") != "xkl.example" {
		t.Errorf("%v %v", got, err)
	}
}

func TestTheTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", ".launch-token")
	a, err := NewLaunchToken()
	if err != nil || len(a) != 64 {
		t.Fatalf("%q %v", a, err)
	}
	b, _ := NewLaunchToken()
	if a == b {
		t.Error("two tokens are the same")
	}
	if err := WriteTokenFile(path, a); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", fi, err)
	}
	got, _ := os.ReadFile(path)
	if strings.TrimSpace(string(got)) != a {
		t.Errorf("%q", got)
	}
	if err := WriteTokenFile(path, b); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if strings.TrimSpace(string(got)) != b {
		t.Error("the old token was not replaced")
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

// --- the whole server --------------------------------------------------------------------

func TestTheWholeServerIsBehindTheGuard(t *testing.T) {
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	c, _ := corpus.Open(t.TempDir())
	guard := newGuard(t)
	srv := New(config.Default(), c, registry.New(nil, 0), log, logging.Default()).WithGuard(guard)
	h := srv.Routes()
	for _, path := range []string{"/api/corpus", "/api/services", "/api/audio/x.wav", "/api/tiers/x", "/no/such/route"} {
		if w := hit(h, "GET", path, nil); w.Code != 401 {
			t.Errorf("%s answered %d to a request with no token", path, w.Code)
		}
		if w := hit(h, "GET", path, bearer); w.Code == 401 || w.Code == 403 {
			t.Errorf("%s refused a request with the token: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/api/analyze", "/api/spectral-slice"} {
		if w := hit(h, "POST", path, nil); w.Code != 401 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := hit(h, "GET", "/api/health", nil); w.Code != 200 {
		t.Errorf("health: %d", w.Code)
	}
	// A refusal is logged, and the token is not in the log however it arrived.
	hit(h, "GET", "/api/corpus?token=wrong-"+secret, nil)
	hit(h, "POST", "/api/analyze?token="+secret, nil)
	if strings.Contains(logs.String(), secret) {
		t.Errorf("the token is in the log:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "status=401") {
		t.Errorf("a refusal was not logged: %q", logs.String())
	}
}

func TestTheObjectRoutesBehindTheGuardEndToEnd(t *testing.T) {
	// A real server, the way the window reaches it: open on the token, keep the cookie.
	g := newGuardedRig(t)
	defer g.srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Before anything: refused.
	resp := mustDo(t, client, "PUT", g.srv.URL+"/api/store/objects/a.json", annot("x"), map[string]string{"Content-Type": "application/json", "If-None-Match": "*"})
	if resp.StatusCode != 401 {
		t.Fatalf("no token: %d", resp.StatusCode)
	}
	// The window's first visit.
	resp = mustDo(t, client, "GET", g.srv.URL+"/api/store/list?token="+secret, "", nil)
	if resp.StatusCode != 303 {
		t.Fatalf("%d", resp.StatusCode)
	}
	u, _ := url.Parse(g.srv.URL)
	if len(jar.Cookies(u)) != 1 {
		t.Fatal("no cookie kept")
	}
	// Now it works, with only the cookie.
	resp = mustDo(t, client, "PUT", g.srv.URL+"/api/store/objects/a.json", annot("x"), map[string]string{"Content-Type": "application/json", "If-None-Match": "*"})
	if resp.StatusCode != 201 {
		t.Fatalf("with the cookie: %d", resp.StatusCode)
	}
	// A page on another site that somehow had the cookie's value still cannot use it.
	resp = mustDo(t, client, "GET", g.srv.URL+"/api/store/objects/a.json", "", map[string]string{"Origin": "http://evil.example"})
	if resp.StatusCode != 403 {
		t.Errorf("cross-origin with the token: %d", resp.StatusCode)
	}
	// Nor a rebound name.
	req, _ := http.NewRequest("GET", g.srv.URL+"/api/store/objects/a.json", nil)
	req.Host = "evil.example"
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 403 {
		t.Errorf("rebound name: %v %v", resp, err)
	}
	// And the data came back for the window.
	resp = mustDo(t, client, "GET", g.srv.URL+"/api/store/objects/a.json", "", nil)
	if resp.StatusCode != 200 {
		t.Errorf("%d", resp.StatusCode)
	}
}

type guardedRig struct{ srv *httptest.Server }

func newGuardedRig(t *testing.T) *guardedRig {
	t.Helper()
	rg := newRig(t, object.Options{}, ObjectOptions{})
	// A test server's address is dynamic, so the guard is built for it.
	srv := httptest.NewUnstartedServer(nil)
	srv.Start()
	addr := strings.TrimPrefix(srv.URL, "http://")
	guard, err := NewGuard(GuardOptions{Token: secret, Hosts: []string{addr}})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = guard.Wrap(rg.h)
	return &guardedRig{srv: srv}
}

func mustDo(t *testing.T, c *http.Client, method, u, body string, hdr map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, u, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Test-User", "alice")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

// --- from the configuration ----------------------------------------------------------------

func cfgFor(listen, guard string) config.Config {
	c := config.Default()
	c.Listen = listen
	c.Desktop.Guard = guard
	return c
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestTheGuardIsOnWhenTheLauncherSuppliesATokenOrWhenAsked(t *testing.T) {
	tok := map[string]string{"XKL_LAUNCH_TOKEN": secret}
	for name, c := range map[string]struct {
		guard string
		env   map[string]string
		on    bool
	}{
		"auto, no token": {"", nil, false},
		"auto, token":    {"auto", tok, true},
		"default, token": {"", tok, true},
		"on, no token":   {"on", nil, true},
		"on, token":      {"on", tok, true},
		"off, token":     {"off", tok, false},
		"off, no token":  {"off", nil, false},
	} {
		cfg := cfgFor("127.0.0.1:8080", c.guard)
		cfg.Desktop.TokenFile = filepath.Join(t.TempDir(), "tok")
		g, err := GuardFromConfig(cfg, env(c.env), quiet())
		if err != nil || (g != nil) != c.on {
			t.Errorf("%s: %v %v", name, g != nil, err)
		}
	}
}

func TestAGuardNobodyWasToldTheTokenOfWritesItToTheFileAndNotTheLog(t *testing.T) {
	logs := &syncBuffer{}
	cfg := cfgFor("127.0.0.1:8080", "on")
	cfg.Desktop.TokenFile = filepath.Join(t.TempDir(), "sub", "tok")
	g, err := GuardFromConfig(cfg, env(nil), slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil || g == nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(cfg.Desktop.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimSpace(string(written))
	if len(tok) != 64 {
		t.Fatalf("%q", tok)
	}
	if strings.Contains(logs.String(), tok) || !strings.Contains(logs.String(), cfg.Desktop.TokenFile) {
		t.Errorf("the log: %q", logs.String())
	}
	// And it is the token the guard wants.
	if w := hit(g.Wrap(ok), "GET", "/api/corpus", map[string]string{"Authorization": "Bearer " + tok}); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
	// A supplied token is not written anywhere.
	cfg2 := cfgFor("127.0.0.1:8080", "auto")
	cfg2.Desktop.TokenFile = filepath.Join(t.TempDir(), "never")
	if _, err := GuardFromConfig(cfg2, env(map[string]string{"XKL_LAUNCH_TOKEN": secret}), quiet()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg2.Desktop.TokenFile); err == nil {
		t.Error("a token the launcher supplied was written to a file")
	}
}

func TestTheSuppliedTokenAndOriginsAreChecked(t *testing.T) {
	cfg := cfgFor("127.0.0.1:8080", "auto")
	if _, err := GuardFromConfig(cfg, env(map[string]string{"XKL_LAUNCH_TOKEN": "tooshort"}), quiet()); err == nil {
		t.Error("a short token was accepted")
	}
	// Origins from the environment add to the configured ones.
	cfg.Desktop.AllowedOrigins = []string{"http://localhost:5173"}
	g, err := GuardFromConfig(cfg, env(map[string]string{"XKL_LAUNCH_TOKEN": secret, "XKL_ALLOWED_ORIGINS": " tauri://localhost , http://127.0.0.1:5173,,"}), quiet())
	if err != nil {
		t.Fatal(err)
	}
	h := g.Wrap(ok)
	for _, o := range []string{"http://localhost:5173", "tauri://localhost", "http://127.0.0.1:5173"} {
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Origin", o)); w.Code != 200 {
			t.Errorf("%s: %d", o, w.Code)
		}
	}
	if w := hit(h, "GET", "/api/corpus", with(bearer, "Origin", "http://evil.example")); w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
	if _, err := GuardFromConfig(cfg, env(map[string]string{"XKL_LAUNCH_TOKEN": secret, "XKL_ALLOWED_ORIGINS": "not-an-origin"}), quiet()); err == nil {
		t.Error("a bad origin from the environment was accepted")
	}
}

func TestAGuardOnAServerThatIsNotOnLoopbackNeedsItsNames(t *testing.T) {
	cfg := cfgFor(":8080", "on")
	cfg.Desktop.TokenFile = filepath.Join(t.TempDir(), "tok")
	if _, err := GuardFromConfig(cfg, env(nil), quiet()); err == nil || !strings.Contains(err.Error(), "allowed_hosts") {
		t.Errorf("%v", err)
	}
	cfg.Desktop.AllowedHosts = []string{"xkl.example"}
	if _, err := GuardFromConfig(cfg, env(nil), quiet()); err != nil {
		t.Errorf("%v", err)
	}
}

// Found by the independent review of PR #14.

func TestASameSitePageOnAnotherPortIsNotOurs(t *testing.T) {
	// localhost:9999 is the same SITE as localhost:8080 (cookies ignore ports), so
	// a no-cors request from a page there carries the SameSite=Strict cookie and no
	// Origin. Only the browser's own Sec-Fetch-Site gives it away.
	h := newGuard(t, "tauri://localhost").Wrap(ok)
	cookie := map[string]string{"Cookie": guardCookie + "=" + secret}
	for _, site := range []string{"same-site", "cross-site"} {
		if w := hit(h, "GET", "/api/corpus", with(cookie, "Sec-Fetch-Site", site)); w.Code != 403 {
			t.Errorf("%s with the cookie and no Origin: %d", site, w.Code)
		}
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Sec-Fetch-Site", site)); w.Code != 403 {
			t.Errorf("%s with the bearer and no Origin: %d", site, w.Code)
		}
		// A page that is ours but of another origin (the webview's) says so with an Origin.
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Sec-Fetch-Site", site, "Origin", "tauri://localhost")); w.Code != 200 {
			t.Errorf("%s from an allowed origin: %d", site, w.Code)
		}
		if w := hit(h, "GET", "/api/corpus", with(bearer, "Sec-Fetch-Site", site, "Origin", "http://localhost:9999")); w.Code != 403 {
			t.Errorf("%s from another port: %d", site, w.Code)
		}
	}
	for _, site := range []string{"same-origin", "none", ""} {
		if w := hit(h, "GET", "/api/corpus", with(cookie, "Sec-Fetch-Site", site)); w.Code != 200 {
			t.Errorf("%q: %d", site, w.Code)
		}
	}
}

func TestAPlantedCookieCannotLockTheWindowOut(t *testing.T) {
	// A server on another port of this host can set a cookie for it (cookies are
	// not port-scoped). The browser then sends both; the right one must be enough.
	h := newGuard(t).Wrap(ok)
	both := "Cookie"
	for name, val := range map[string]string{
		"planted first": guardCookie + "=planted; " + guardCookie + "=" + secret,
		"planted last":  guardCookie + "=" + secret + "; " + guardCookie + "=planted",
	} {
		if w := hit(h, "GET", "/api/corpus", map[string]string{both: val}); w.Code != 200 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := hit(h, "GET", "/api/corpus", map[string]string{"Cookie": guardCookie + "=planted; " + guardCookie + "=also-wrong"}); w.Code != 401 {
		t.Errorf("two wrong cookies: %d", w.Code)
	}
}

func TestATokenThatCannotTravelIsRefusedAtStart(t *testing.T) {
	hosts, _ := HostsFor("127.0.0.1:8080", nil)
	for name, tok := range map[string]string{
		"spaces":           strings.Repeat(" ", 40),
		"a space inside":   strings.Repeat("a", 20) + " " + strings.Repeat("b", 20),
		"a newline inside": strings.Repeat("a", 20) + "\n" + strings.Repeat("b", 20),
		"a semicolon":      strings.Repeat("a", 20) + ";" + strings.Repeat("b", 20),
		"a quote":          strings.Repeat("a", 20) + `"` + strings.Repeat("b", 20),
		"a comma":          strings.Repeat("a", 20) + "," + strings.Repeat("b", 20),
		"a backslash":      strings.Repeat("a", 20) + `\` + strings.Repeat("b", 20),
		"non-ASCII":        strings.Repeat("a", 20) + "é" + strings.Repeat("b", 20),
	} {
		if _, err := NewGuard(GuardOptions{Token: tok, Hosts: hosts}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The launcher's environment variable often ends in a newline: that is trimmed.
	cfg := cfgFor("127.0.0.1:8080", "auto")
	g, err := GuardFromConfig(cfg, env(map[string]string{"XKL_LAUNCH_TOKEN": secret + "\n"}), quiet())
	if err != nil || g == nil {
		t.Fatalf("%v", err)
	}
	if w := hit(g.Wrap(ok), "GET", "/api/corpus", bearer); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
	// And the window opened on it keeps a cookie that works.
	h := g.Wrap(ok)
	w := hit(h, "GET", "/?token="+secret, nil)
	var c *http.Cookie
	for _, k := range w.Result().Cookies() {
		c = k
	}
	if c == nil || hit(h, "GET", "/api/corpus", map[string]string{"Cookie": c.Name + "=" + c.Value}).Code != 200 {
		t.Errorf("%+v", c)
	}
}

func TestAServerOnAnOSChosenPortCannotBeGuarded(t *testing.T) {
	for _, listen := range []string{"127.0.0.1:0", ":0", "localhost:0", "127.0.0.1:", "127.0.0.1:http", "127.0.0.1:99999", "127.0.0.1:-1"} {
		if _, err := HostsFor(listen, nil); err == nil {
			t.Errorf("%q: the guard would refuse every request without saying why", listen)
		}
	}
	if _, err := HostsFor("127.0.0.1:8080", nil); err != nil {
		t.Error(err)
	}
}

func TestTheRedirectNeverLeavesThisServer(t *testing.T) {
	h := newGuard(t).Wrap(ok)
	for path, want := range map[string]string{
		"//evil.example/x?token=" + secret + "&q=1":     "/evil.example/x?q=1",
		"/%5Cevil.example?token=" + secret:              "/%5Cevil.example",
		"/\\evil.example?token=" + secret:               "/%5Cevil.example",
		"///evil.example/y?token=" + secret:             "/evil.example/y",
		"/a/b?token=" + secret + "&x=1":                 "/a/b?x=1",
		"/?a=1;b=2&token=" + secret + "&c=%C3%A9":       "/?a=1;b=2&c=%C3%A9",
		"/?token=" + secret + "&token=" + secret + "&z": "/?z",
	} {
		w := hit(h, "GET", path, nil)
		if w.Code != 303 || w.Header().Get("Location") != want {
			t.Errorf("%s\n  -> %d %q, want %q", path, w.Code, w.Header().Get("Location"), want)
		}
		if strings.Contains(w.Header().Get("Location"), "token") {
			t.Errorf("%s: the token is still in the address", path)
		}
	}
}

// --- Copilot review of PR #14 ------------------------------------------------------------

// The advertised guarded dev stack (GUARD=1 ./dev.sh) starts api/xkl-workshop with
// the checked-in api/config.yaml and the environment dev.sh sets. If that file
// listens on every interface the guard cannot know its own names and refuses to
// start, so the documented stack could never come up.
func TestTheShippedConfigStartsTheGuardedDevStack(t *testing.T) {
	cfg, err := config.Load("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Desktop.TokenFile = filepath.Join(t.TempDir(), "never")
	g, err := GuardFromConfig(cfg, env(map[string]string{
		"XKL_LAUNCH_TOKEN":    secret,
		"XKL_ALLOWED_ORIGINS": "http://localhost:5173,http://127.0.0.1:5173",
	}), quiet())
	if err != nil || g == nil {
		t.Fatalf("the shipped config cannot run guarded: %v", err)
	}
	// And a request through the dev server's proxy (Host rewritten to the API's own).
	h := g.Wrap(ok)
	for _, host := range []string{"localhost:8080", "127.0.0.1:8080"} {
		r := httptest.NewRequest("GET", "/api/corpus", nil)
		r.Host = host
		r.Header.Set("Authorization", "Bearer "+secret)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Errorf("Host %s: %d", host, w.Code)
		}
	}
	// The wildcard refusal itself stays: a guarded server on every interface is not loopback.
	wild := cfg
	wild.Listen = ":8080"
	if _, err := GuardFromConfig(wild, env(map[string]string{"XKL_LAUNCH_TOKEN": secret}), quiet()); err == nil {
		t.Error("a wildcard listen address was treated as loopback")
	}
}

func TestAnOriginWithAFragmentOrAQueryIsRefusedByTheGuardToo(t *testing.T) {
	for _, o := range []string{"http://localhost:5173#x", "http://localhost:5173#", "http://localhost:5173?", "http://localhost:5173?a=b"} {
		if _, err := NewGuard(GuardOptions{Token: secret, Hosts: []string{"localhost:8080"}, Origins: []string{o}}); err == nil {
			t.Errorf("NewGuard accepted %q", o)
		}
		cfg := cfgFor("127.0.0.1:8080", "auto")
		_, err := GuardFromConfig(cfg, env(map[string]string{"XKL_LAUNCH_TOKEN": secret, "XKL_ALLOWED_ORIGINS": o}), quiet())
		if err == nil {
			t.Errorf("XKL_ALLOWED_ORIGINS=%q was accepted", o)
		}
	}
}
