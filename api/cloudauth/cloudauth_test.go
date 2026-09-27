package cloudauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tinyauth "github.com/speech-coder/tiny-auth-lib"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/object"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func keyPair(name string) (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := sha256.Sum256([]byte("xkl-workshop auth test key " + name))
	priv := ed25519.NewKeyFromSeed(seed[:])
	return priv.Public().(ed25519.PublicKey), priv
}

func writeKeySet(t *testing.T, path string, keys map[string]ed25519.PublicKey) {
	t.Helper()
	data, err := tinyauth.MarshalKeySet(keys)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func signerFor(t *testing.T, kid string, priv ed25519.PrivateKey) *tinyauth.Signer {
	t.Helper()
	s, err := tinyauth.NewSigner(tinyauth.SignerOptions{KeyID: kid, Issuer: "tiny-auth-ws", Key: priv})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func verifyConfig(keysFile string) config.Config {
	c := config.Default()
	c.Objects.S3 = config.S3{Endpoint: "https://x", Bucket: "b"}
	c.Auth = config.Auth{Issuer: "tiny-auth-ws", KeysFile: keysFile, Header: config.DefaultAuthHeader, Reload: 20 * time.Millisecond}
	return c
}

func TestTheHeaderTheConfigurationDefaultsToIsTheLibrarys(t *testing.T) {
	if config.DefaultAuthHeader != tinyauth.DefaultHeader {
		t.Errorf("config %q, library %q", config.DefaultAuthHeader, tinyauth.DefaultHeader)
	}
}

func TestEveryRouteButTheHealthCheckNeedsAVerifiedTokenAndTheObjectRoutesGetWhoItIs(t *testing.T) {
	dir := t.TempDir()
	pub, priv := keyPair("one")
	keys := filepath.Join(dir, "keys.json")
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k1": pub})
	idn, err := Open(context.Background(), verifyConfig(keys), quiet())
	if err != nil || idn.Protect == nil {
		t.Fatal(err)
	}
	var got object.Identity
	var gotErr error
	reached := 0
	h := idn.Protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached++
		got, gotErr = idn.Auth.Authenticate(r)
	}))
	do := func(method, path string, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Add(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	good, err := signerFor(t, "k1", priv).Sign("alice", "laptop")
	if err != nil {
		t.Fatal(err)
	}
	// With a token: through, and the object routes are told who.
	if w := do("GET", "/api/store/list", config.DefaultAuthHeader, good); w.Code != 200 || got.UserID != "alice" || got.DeviceID != "laptop" || gotErr != nil {
		t.Errorf("%d %+v %v", w.Code, got, gotErr)
	}
	// Without one, or with a bad one: refused and never reached, on every kind of route.
	before := reached
	_, otherPriv := keyPair("other")
	forged, _ := signerFor(t, "k1", otherPriv).Sign("alice", "laptop")
	for _, p := range []string{"/api/store/list", "/api/corpus", "/api/audio/x.wav", "/api/analyze", "/api/spectral-slice", "/api/services", "/nothing", "/"} {
		for name, hdr := range map[string][]string{"no token": nil, "forged": {config.DefaultAuthHeader, forged}, "junk": {config.DefaultAuthHeader, "junk"},
			"a bare user id": {"X-User-Id", "alice"}, "a bearer": {"Authorization", "Bearer " + good}, "two tokens": {config.DefaultAuthHeader, good, config.DefaultAuthHeader, good}} {
			if w := do("GET", p, hdr...); w.Code != 401 || strings.Contains(w.Body.String(), "forged") {
				t.Errorf("%s on %s: %d %s", name, p, w.Code, w.Body.String())
			}
		}
	}
	if reached != before {
		t.Errorf("a route was reached %d times by requests with no valid token", reached-before)
	}
	// The health check alone is public.
	if w := do("GET", "/api/health"); w.Code != 200 {
		t.Errorf("health: %d", w.Code)
	}
	if w := do("HEAD", "/api/health"); w.Code != 200 {
		t.Errorf("health HEAD: %d", w.Code)
	}
	if w := do("POST", "/api/health"); w.Code != 401 {
		t.Errorf("a POST to the health path is not the health check: %d", w.Code)
	}
	// The object routes' own check refuses a request the middleware did not verify.
	if _, err := idn.Auth.Authenticate(httptest.NewRequest("GET", "/", nil)); err == nil {
		t.Error("an unverified request was given an identity")
	}
}

func TestADifferentHeaderNameIsHonoured(t *testing.T) {
	dir := t.TempDir()
	pub, priv := keyPair("one")
	keys := filepath.Join(dir, "keys.json")
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k1": pub})
	cfg := verifyConfig(keys)
	cfg.Auth.Header = "X-Identity"
	idn, err := Open(context.Background(), cfg, quiet())
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := signerFor(t, "k1", priv).Sign("alice", "laptop")
	h := idn.Protect(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for hdr, want := range map[string]int{"X-Identity": 200, config.DefaultAuthHeader: 401} {
		r := httptest.NewRequest("GET", "/api/store/list", nil)
		r.Header.Set(hdr, tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("token in %s: %d, want %d", hdr, w.Code, want)
		}
	}
}

func TestTheServerWillNotStartOnKeysItCannotUse(t *testing.T) {
	dir := t.TempDir()
	good, _ := keyPair("one")
	ctx := context.Background()
	b64 := base64.RawURLEncoding.EncodeToString
	identityKey := make([]byte, 32)
	identityKey[0] = 1 // the point of order 1: any signature verifies for it
	file := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	set := func(kid string, x []byte) string {
		return `{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"` + kid + `","x":"` + b64(x) + `"}]}`
	}
	for name, path := range map[string]string{
		"a missing file":    filepath.Join(dir, "nope.json"),
		"an empty file":     file("empty", ""),
		"not JSON":          file("junk", "this is not a key set"),
		"no keys":           file("nokeys", `{"keys":[]}`),
		"a small-order key": file("small", set("k1", identityKey)),
		"an all-zero key":   file("zero", set("k1", make([]byte, 32))),
		"a private key":     file("private", `{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"`+b64(good)+`","d":"nWGxne_9WmC6hEr0kuwsxERJxWl7MmkZcDusAxyuf2A"}]}`),
		"a repeated key id": file("dup", `{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"`+b64(good)+`"},{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"`+b64(good)+`"}]}`),
	} {
		_, err := Open(ctx, verifyConfig(path), quiet())
		if err == nil || !strings.Contains(err.Error(), "auth.keys_file") {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if strings.Contains(err.Error(), "nWGxne") || strings.Contains(err.Error(), b64(good)) {
			t.Errorf("%s: the error holds key material: %v", name, err)
		}
	}
	// A key set with one usable key is fine.
	if _, err := Open(ctx, verifyConfig(file("ok", set("k1", good))), quiet()); err != nil {
		t.Errorf("a good key set: %v", err)
	}
}

// Key rotation with no restart: add the new key, the signer switches, the old key goes.
func TestKeysAreRotatedWhileTheServerRuns(t *testing.T) {
	dir := t.TempDir()
	pub1, priv1 := keyPair("one")
	pub2, priv2 := keyPair("two")
	keys := filepath.Join(dir, "keys.json")
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k1": pub1})
	buf := &syncBuf{}
	log := slog.New(slog.NewTextHandler(buf, nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idn, err := Open(ctx, verifyConfig(keys), log)
	if err != nil {
		t.Fatal(err)
	}
	h := idn.Protect(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	status := func(tok string) int {
		r := httptest.NewRequest("GET", "/api/store/list", nil)
		r.Header.Set(config.DefaultAuthHeader, tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	tok1, _ := signerFor(t, "k1", priv1).Sign("alice", "laptop")
	tok2, _ := signerFor(t, "k2", priv2).Sign("alice", "laptop")
	eventually := func(what string, f func() bool) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if f() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s did not happen:\n%s", what, buf.String())
	}
	if status(tok1) != 200 || status(tok2) != 401 {
		t.Fatalf("at the start: %d %d", status(tok1), status(tok2))
	}
	// 1. the new key is added: both work, so tokens in flight survive
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k1": pub1, "k2": pub2})
	eventually("the new key being taken up", func() bool { return status(tok2) == 200 })
	if status(tok1) != 200 {
		t.Error("the old key stopped working when the new one was added")
	}
	// 2. the old key is removed: its tokens stop
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k2": pub2})
	eventually("the old key being dropped", func() bool { return status(tok1) == 401 })
	if status(tok2) != 200 {
		t.Error("the new key stopped working")
	}
	if !strings.Contains(buf.String(), "auth keys reloaded") || strings.Contains(buf.String(), base64.RawURLEncoding.EncodeToString(pub2)) {
		t.Errorf("the log:\n%s", buf.String())
	}
}

// A file that has changed into something unusable must not be used, and must be said so,
// once, loudly: the operator thinks the keys were rotated and they were not.
func TestAKeysFileThatBecomesUnusableChangesNothingAndIsReportedOnce(t *testing.T) {
	dir := t.TempDir()
	pub1, priv1 := keyPair("one")
	pub2, priv2 := keyPair("two")
	keys := filepath.Join(dir, "keys.json")
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k1": pub1})
	buf := &syncBuf{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idn, err := Open(ctx, verifyConfig(keys), slog.New(slog.NewTextHandler(buf, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := idn.Protect(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	status := func(tok string) int {
		r := httptest.NewRequest("GET", "/api/store/list", nil)
		r.Header.Set(config.DefaultAuthHeader, tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	tok1, _ := signerFor(t, "k1", priv1).Sign("alice", "laptop")
	tok2, _ := signerFor(t, "k2", priv2).Sign("alice", "laptop")
	count := func(s string) int { return strings.Count(buf.String(), s) }
	waitFor := func(what string, f func() bool) {
		t.Helper()
		for i := 0; i < 300; i++ {
			if f() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s did not happen:\n%s", what, buf.String())
	}
	for name, bad := range map[string]string{"junk": "not a key set", "no keys": `{"keys":[]}`, "a small-order key": `{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k2","x":"` + base64.RawURLEncoding.EncodeToString(append([]byte{1}, make([]byte, 31)...)) + `"}]}`} {
		before := count("not usable")
		if err := os.WriteFile(keys, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		waitFor(name+" being reported", func() bool { return count("not usable") > before })
		time.Sleep(120 * time.Millisecond) // many more polls of the same bad file
		if count("not usable") != before+1 {
			t.Errorf("%s was reported %d times, want once", name, count("not usable")-before)
		}
		if status(tok1) != 200 || status(tok2) != 401 {
			t.Errorf("after %s the keys in force changed: %d %d", name, status(tok1), status(tok2))
		}
	}
	// A file that cannot be read is said once too, and fixing it takes effect.
	if err := os.Remove(keys); err != nil {
		t.Fatal(err)
	}
	waitFor("the missing file being reported", func() bool { return count("cannot be read") >= 1 })
	time.Sleep(120 * time.Millisecond)
	if count("cannot be read") != 1 || status(tok1) != 200 {
		t.Errorf("reported %d times; token 1 is now %d", count("cannot be read"), status(tok1))
	}
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k2": pub2})
	waitFor("the repaired file being taken up", func() bool { return status(tok2) == 200 })
	if status(tok1) != 401 {
		t.Error("the repaired file did not replace the old keys")
	}
}

// The issuer is configured, not assumed: a token is believed only if it names the issuer
// the configuration says, whatever the usual one is.
func TestOnlyTheConfiguredIssuerIsBelieved(t *testing.T) {
	dir := t.TempDir()
	pub, priv := keyPair("one")
	keys := filepath.Join(dir, "keys.json")
	writeKeySet(t, keys, map[string]ed25519.PublicKey{"k1": pub})
	cfg := verifyConfig(keys)
	cfg.Auth.Issuer = "our-own-issuer"
	idn, err := Open(context.Background(), cfg, quiet())
	if err != nil {
		t.Fatal(err)
	}
	h := idn.Protect(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	status := func(issuer string) int {
		s, err := tinyauth.NewSigner(tinyauth.SignerOptions{KeyID: "k1", Issuer: issuer, Key: priv})
		if err != nil {
			t.Fatal(err)
		}
		tok, _ := s.Sign("alice", "laptop")
		r := httptest.NewRequest("GET", "/api/store/list", nil)
		r.Header.Set(config.DefaultAuthHeader, tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got, other := status("our-own-issuer"), status("tiny-auth-ws"); got != 200 || other != 401 {
		t.Errorf("the configured issuer gave %d (want 200), the usual one %d (want 401)", got, other)
	}
}
