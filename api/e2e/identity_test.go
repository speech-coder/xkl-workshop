package e2e

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	tinyauth "github.com/speech-coder/tiny-auth-lib"
)

// --- who is calling ----------------------------------------------------------------------------------------
//
// In the cloud every route but the health check needs a signed identity token, made by
// tiny-auth-ws and passed by the proxy (design 02, 03). These tests are tiny-auth-ws:
// they sign with tiny-auth-lib's Signer, which is what the real service will use.

func startCloud(t *testing.T, b backend) (*server, string) {
	t.Helper()
	dir, port := workdir(t), freePort(t)
	return start(t, dir, cloudConfig(b, dir, port, "", ""), port, b.env()), dir
}

func TestTwoUsersAreStrangersToEachOther(t *testing.T) {
	for _, b := range backends(t) {
		t.Run(b.name, func(t *testing.T) {
			srv, _ := startCloud(t, b)
			defer srv.stop()
			alice, bob := "alice"+b.user[3:], "bob"+b.user[3:]
			a, bb := srv.as(alice), srv.as(bob)

			// The same relative key, a different document each: nothing of one is the other's.
			want(t, put(a, objKey, annot("alice's"), "If-None-Match", "*"), 201)
			want(t, put(bb, objKey, annot("bob's"), "If-None-Match", "*"), 201) // would be 412 if it were one tree
			if got := string(want(t, a.do("GET", "/api/store/objects/"+objKey, nil), 200).body); !strings.Contains(got, "alice's") || strings.Contains(got, "bob's") {
				t.Errorf("alice read: %s", got)
			}
			if got := string(want(t, bb.do("GET", "/api/store/objects/"+objKey, nil), 200).body); !strings.Contains(got, "bob's") || strings.Contains(got, "alice's") {
				t.Errorf("bob read: %s", got)
			}
			want(t, a.do("PUT", "/api/store/blobs/"+wavKey, bytes.NewReader(wav(3000)), "Content-Type", "audio/wav", "If-None-Match", "*"), 201)
			want(t, bb.do("GET", "/api/store/blobs/"+wavKey, nil), 404) // bob has no such recording

			// What each sees: only their own.
			listed := func(c *server) []string {
				var ks []string
				for _, o := range decode(t, want(t, c.do("GET", "/api/store/list", nil), 200).body)["objects"].([]any) {
					ks = append(ks, o.(map[string]any)["key"].(string))
				}
				return ks
			}
			if got := strings.Join(listed(a), " "); got != objKey+" "+wavKey && got != wavKey+" "+objKey {
				t.Errorf("alice lists %q", got)
			}
			if got := listed(bb); len(got) != 1 || got[0] != objKey {
				t.Errorf("bob lists %v: he sees alice's recording", got)
			}
			// What each is charged: only their own bytes.
			usage := func(c *server) float64 {
				return decode(t, want(t, c.do("GET", "/api/store/usage", nil), 200).body)["bytes"].(float64)
			}
			if ua, ub := usage(a), usage(bb); ua <= ub || ub == 0 {
				t.Errorf("alice is charged %v and bob %v: the recording is alice's alone", ua, ub)
			}
			// Bob deleting his own does nothing to hers.
			want(t, bb.do("DELETE", "/api/store/objects/"+objKey, nil, "If-Match", `"1"`), 200)
			want(t, a.do("GET", "/api/store/objects/"+objKey, nil), 200)

			// Alice cannot name Bob's tree: a path into it is a path into her own, or nothing.
			for _, p := range []string{
				"/api/store/objects/../" + bob + "/" + objKey,
				"/api/store/objects/..%2f" + bob + "%2f" + objKey,
				"/api/store/objects/users/" + bob + "/" + objKey,
				"/api/store/blobs/../" + bob + "/" + wavKey,
			} {
				if got := a.do("GET", p, nil); got.status == 200 && strings.Contains(string(got.body), "bob's") {
					t.Errorf("GET %s gave alice bob's document: %s", p, got)
				}
			}

			// In the bucket: two trees, each under its own user, and the device each came from.
			ctx := context.Background()
			for _, u := range []string{alice, bob} {
				if len(b.keys(t, "users/"+u)) == 0 {
					t.Errorf("nothing stored for %s", u)
				}
			}
			rc, _, err := b.raw.Get(ctx, "users/"+alice+"/"+objKey)
			if err != nil {
				t.Fatal(err)
			}
			doc := new(bytes.Buffer)
			_, _ = doc.ReadFrom(rc)
			rc.Close()
			hasAll(t, "alice's stored document", doc.String(), `"alice's"`, alice, "e2e-laptop") // who saved it, and from which device
			if b.fake != nil {
				for _, k := range b.fake.Keys() {
					if !strings.HasPrefix(k, "users/"+alice+"/") && !strings.HasPrefix(k, "users/"+bob+"/") {
						t.Errorf("the bucket holds %s", k)
					}
				}
			}
		})
	}
}

func TestNothingIsReachableWithoutAVerifiedToken(t *testing.T) {
	b := fakeBackend(t)
	srv, dir := startCloud(t, b)
	defer srv.stop()
	a := authDirsFor(dir)
	raw := srv.raw()
	good := srv.token(b.user)
	now := time.Now()

	// The health check is how a proxy learns the server is up, and the only public route.
	want(t, raw.do("GET", "/api/health", nil), 200)

	forged := a.tokenWith(t, "k9", "tiny-auth-ws", now, b.user) // a key nobody here trusts
	_, otherPriv := keyPair("k1-impostor")
	imp, _ := tinyauth.NewSigner(tinyauth.SignerOptions{KeyID: "k1", Issuer: "tiny-auth-ws", Key: otherPriv})
	impostor, _ := imp.Sign(b.user, "d")
	bad := map[string][]string{
		"no token":                    nil,
		"a token that is junk":        {tinyauth.DefaultHeader, "junk"},
		"a key nobody trusts":         {tinyauth.DefaultHeader, forged},
		"the right key id, wrong key": {tinyauth.DefaultHeader, impostor},
		"expired":                     {tinyauth.DefaultHeader, a.tokenWith(t, "k1", "tiny-auth-ws", now.Add(-10*time.Minute), b.user)},
		"from the future":             {tinyauth.DefaultHeader, a.tokenWith(t, "k1", "tiny-auth-ws", now.Add(10*time.Minute), b.user)},
		"another issuer":              {tinyauth.DefaultHeader, a.tokenWith(t, "k1", "someone-else", now, b.user)},
		"a bare user id header":       {"X-User-Id", b.user},
		"the token as a bearer":       {"Authorization", "Bearer " + good},
		"two tokens":                  {tinyauth.DefaultHeader, good, tinyauth.DefaultHeader, good},
	}
	routes := []struct{ method, path string }{
		{"GET", "/api/store/list"}, {"GET", "/api/store/objects/" + objKey}, {"PUT", "/api/store/objects/" + objKey},
		{"GET", "/api/store/blobs/" + wavKey}, {"GET", "/api/store/usage"}, {"GET", "/api/store/changes"}, {"GET", "/api/schemas"},
		{"GET", "/api/corpus"}, {"GET", "/api/audio/x.wav"}, {"GET", "/api/tiers/x"}, {"GET", "/api/services"},
		{"POST", "/api/analyze"}, {"POST", "/api/spectral-slice"}, {"GET", "/"}, {"GET", "/anything/at/all"},
		// Look-alikes of the one public route: only GET (and HEAD) of exactly /api/health is the health check.
		{"POST", "/api/health"}, {"DELETE", "/api/health"}, {"GET", "/api/healthz"}, {"GET", "/api/health/"}, {"GET", "/api/health/x"}, {"GET", "/api/healthcheck"},
	}
	for name, hdr := range bad {
		for _, r := range routes {
			var body *bytes.Reader
			if r.method == "PUT" || r.method == "POST" {
				body = bytes.NewReader([]byte(annot("x")))
			} else {
				body = bytes.NewReader(nil)
			}
			got := raw.do(r.method, r.path, body, hdr...)
			if got.status != 401 {
				t.Errorf("%s: %s %s gave %d, want 401: %s", name, r.method, r.path, got.status, got.body)
				continue
			}
			if strings.TrimSpace(string(got.body)) != `{"error":"unauthenticated"}` {
				t.Errorf("%s: %s %s says more than it should: %s", name, r.method, r.path, got.body)
			}
			// Whichever route it was: a refusal is not cached and not sniffed into another type.
			if got.h.Get("Cache-Control") != "no-store" || got.h.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: the refusal of %s %s lacks its security headers: Cache-Control %q, X-Content-Type-Options %q",
					name, r.method, r.path, got.h.Get("Cache-Control"), got.h.Get("X-Content-Type-Options"))
			}
		}
	}
	// Nothing was written by any of them.
	if keys := b.fake.Keys(); len(keys) != 0 {
		t.Errorf("refused requests left %v in the bucket", keys)
	}
	// The same routes work for the user the token names.
	want(t, srv.do("GET", "/api/store/list", nil), 200)
	// The log says why, with no token in it; the client was told nothing.
	log := srv.out.String()
	hasAll(t, "the log", log, "identity token refused", "reason=", "expired", "signature", "no token")
	hasNone(t, "the log", log, good, forged, impostor)
}

// The token says who is calling and nothing else does: a header that names a user, sent
// next to a valid token, changes nothing.
func TestOnlyTheTokenSaysWhoIsCalling(t *testing.T) {
	b := fakeBackend(t)
	srv, _ := startCloud(t, b)
	defer srv.stop()
	alice, mallory := "alice"+b.user[3:], "mallory"+b.user[3:]
	a := srv.as(alice)
	want(t, put(a, objKey, annot("written as alice"), "If-None-Match", "*",
		"X-User-Id", mallory, "X-Forwarded-User", mallory, "X-Auth-User", mallory, "X-Remote-User", mallory, "X-User", mallory), 201)
	got := b.keys(t, "users")
	if len(got) == 0 {
		t.Fatal("nothing stored")
	}
	for _, k := range got {
		if !strings.HasPrefix(k, "users/"+alice+"/") {
			t.Errorf("a header made the write land at %s", k)
		}
	}
	// And a token for one user is not a token for another: Mallory's own token reads Mallory's tree.
	m := srv.as(mallory)
	want(t, m.do("GET", "/api/store/objects/"+objKey, nil), 404)
}

// The issuer is the one in the configuration, whatever the usual name is.
func TestTheConfiguredIssuerIsTheOneBelieved(t *testing.T) {
	b := fakeBackend(t)
	dir, port := workdir(t), freePort(t)
	cfg := strings.Replace(cloudConfig(b, dir, port, "", ""), "issuer: tiny-auth-ws", "issuer: our-auth", 1)
	srv := start(t, dir, cfg, port, b.env())
	defer srv.stop()
	a := authDirsFor(dir)
	status := func(issuer string) int {
		return srv.raw().do("GET", "/api/store/list", nil, tinyauth.DefaultHeader, a.tokenWith(t, "k1", issuer, time.Now(), b.user)).status
	}
	if status("our-auth") != 200 || status("tiny-auth-ws") != 401 {
		t.Errorf("our-auth %d, tiny-auth-ws %d", status("our-auth"), status("tiny-auth-ws"))
	}
	hasAll(t, "the log", srv.out.String(), "issuer=our-auth")
}

func TestKeysAreRotatedWhileTheServerRuns(t *testing.T) {
	b := fakeBackend(t)
	srv, dir := startCloud(t, b) // trusts k1, looks at the file every second
	defer srv.stop()
	a := authDirsFor(dir)
	user := b.user
	as := func(kid string) reply { // a request with a token signed by key kid
		return srv.raw().do("GET", "/api/store/list", nil, tinyauth.DefaultHeader, a.token(t, kid, user))
	}
	eventually := func(what string, f func() bool) {
		t.Helper()
		for i := 0; i < 80; i++ {
			if f() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("%s did not happen within 8 s:\n%s", what, srv.out.String())
	}
	if as("k1").status != 200 || as("k2").status != 401 {
		t.Fatalf("at the start: k1 %d, k2 %d", as("k1").status, as("k2").status)
	}
	// The new key is added: both work, so a token signed a second ago survives.
	a.setKeys(t, "k1", "k2")
	eventually("k2 being taken up", func() bool { return as("k2").status == 200 })
	if as("k1").status != 200 {
		t.Error("k1 stopped working when k2 was added")
	}
	// The old key is removed: its tokens stop, no restart.
	a.setKeys(t, "k2")
	eventually("k1 being dropped", func() bool { return as("k1").status == 401 })
	if as("k2").status != 200 {
		t.Error("k2 stopped working")
	}
	// The file is damaged: the keys in force stay, and it is said.
	if err := os.WriteFile(a.file, []byte("this is not a key set"), 0o600); err != nil {
		t.Fatal(err)
	}
	eventually("the damage being reported", func() bool { return strings.Contains(srv.out.String(), "not usable") })
	time.Sleep(1500 * time.Millisecond)
	if as("k2").status != 200 || as("k1").status != 401 {
		t.Errorf("a damaged keys file changed who is believed: k1 %d, k2 %d", as("k1").status, as("k2").status)
	}
	if n := strings.Count(srv.out.String(), "not usable"); n != 1 {
		t.Errorf("a damaged file was reported %d times, want once", n)
	}
	// Repaired, with a third key in place of the second: taken up again.
	a.setKeys(t, "k3")
	eventually("k3 being taken up", func() bool { return as("k3").status == 200 })
	if as("k2").status != 401 {
		t.Error("k2 still works after the file moved on to k3")
	}
	hasAll(t, "the log", srv.out.String(), "auth keys reloaded", "keys=k1,k2", "keys=k3")
}

func TestTheServerRefusesToStartWithIdentityItCannotTrust(t *testing.T) {
	b := fakeBackend(t)
	small := `{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"AQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}]}` // the identity point: any signature verifies
	pub, _ := keyPair("k1")
	private := fmt.Sprintf(`{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"%s","d":"nWGxne_9WmC6hEr0kuwsxERJxWl7MmkZcDusAxyuf2A"}]}`, b64(pub))
	keysFile := func(content string) func(d string, p int) string {
		return func(d string, p int) string {
			if err := os.WriteFile(d+"/auth-keys.json", []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			return cloudConfig(b, d, p, "", "")
		}
	}
	for _, c := range []struct {
		name   string
		config func(dir string, port int) string
		expect []string
	}{
		{"no keys file", func(d string, p int) string {
			_ = os.Remove(d + "/auth-keys.json")
			return cloudConfig(b, d, p, "", "")
		}, []string{"auth.keys_file"}},
		{"an empty keys file", keysFile(""), []string{"auth.keys_file"}},
		{"keys that are not keys", keysFile("this is not a key set"), []string{"auth.keys_file"}},
		{"a key set with no keys", keysFile(`{"keys":[]}`), []string{"auth.keys_file"}},
		{"a key of small order", keysFile(small), []string{"auth.keys_file", "small order"}},
		{"private key material in the key set", keysFile(private), []string{"auth.keys_file", "private key material"}},
		{"a fixed user in the cloud", func(d string, p int) string {
			return strings.Replace(cloudConfig(b, d, p, "", ""), "objects:\n", "objects:\n  dev_user: me\n", 1)
		}, []string{"dev_user"}},
		{"the development mode in the cloud", func(d string, p int) string {
			return cloudConfigWith(b, d, p, "", "", "  mode: dev\n")
		}, []string{"auth.mode", "tiny-auth-ws"}},
		{"no issuer", func(d string, p int) string {
			return strings.Replace(cloudConfig(b, d, p, "", ""), "  issuer: tiny-auth-ws\n", "", 1)
		}, []string{"auth.issuer"}},
		{"no auth section", func(d string, p int) string {
			c := cloudConfig(b, d, p, "", "")
			i, j := strings.Index(c, "auth:\n"), strings.Index(c, "objects:\n")
			return c[:i] + c[j:]
		}, []string{"auth.issuer", "auth.keys_file"}},
		{"a reload under a second", func(d string, p int) string { return cloudConfigWith(b, d, p, "", "", "  reload: 10ms\n") }, []string{"auth.reload"}},
		{"a header that is not a header name", func(d string, p int) string { return cloudConfigWith(b, d, p, "", "", "  header: \"X Bad\"\n") }, []string{"auth.header"}},
		{"a folder with the cloud's identity", func(d string, p int) string {
			return fmt.Sprintf("listen: \"127.0.0.1:%d\"\nauth:\n  mode: verify\n  issuer: i\n  keys_file: %s/auth-keys.json\nobjects:\n  root: %s/r\n  dev_user: me\n", p, d, d)
		}, []string{"auth.mode"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, port := workdir(t), freePort(t)
			code, out := fails(t, dir, c.config(dir, port), b.env())
			if code != 1 {
				t.Errorf("exit status %d, want 1:\n%s", code, out)
			}
			hasAll(t, "the output", out, c.expect...)
			hasNone(t, "the output", out, "nWGxne", b64(pub), b.secret)
			if strings.Contains(out, "xkl-workshop listening") {
				t.Errorf("it started:\n%s", out)
			}
		})
	}
}

// A verifying server may listen on any interface: nothing in it is a fixed user, and it
// sits behind a proxy, so the loopback rule of the desktop does not apply.
func TestAVerifyingServerNeedNotListenOnLoopback(t *testing.T) {
	b := fakeBackend(t)
	dir, port := workdir(t), freePort(t)
	cfg := strings.Replace(cloudConfig(b, dir, port, "", ""), fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("0.0.0.0:%d", port), 1)
	srv := start(t, dir, cfg, port, b.env()) // reached over loopback, which an all-interfaces listener also answers
	defer srv.stop()
	want(t, srv.do("GET", "/api/store/list", nil), 200)
	hasAll(t, "the log", srv.out.String(), "auth=verify", "addr=0.0.0.0:")
}

func b64(b []byte) string { return base64RawURL(b) }

// authDirsFor is the identity of the directory a server runs in.
func authDirsFor(dir string) *dirAuth {
	a, _ := authDirs.Load(dir)
	return a.(*dirAuth)
}

var _ = ed25519.PublicKeySize
var _ = url.QueryEscape
