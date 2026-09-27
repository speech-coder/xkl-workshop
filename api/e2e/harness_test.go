package e2e

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	tinyauth "github.com/speech-coder/tiny-auth-lib"

	"github.com/speech-coder/xkl-workshop/api/internal/s3fake"
	"github.com/speech-coder/xkl-workshop/api/store"
)

var binary string // the compiled orchestrator

func TestMain(m *testing.M) {
	code := func() int {
		if runtime.GOOS == "windows" {
			fmt.Println("e2e: skipped on Windows (the tests stop the server with SIGTERM)")
			return 0
		}
		if b := os.Getenv("XKL_BIN"); b != "" {
			binary = b
			return m.Run()
		}
		dir, err := os.MkdirTemp("", "xkl-e2e-bin-")
		if err != nil {
			fmt.Println("e2e:", err)
			return 1
		}
		defer os.RemoveAll(dir)
		binary = filepath.Join(dir, "xkl-workshop")
		goBin, err := exec.LookPath("go")
		if err != nil {
			goBin = filepath.Join(runtime.GOROOT(), "bin", "go")
		}
		build := exec.Command(goBin, "build", "-o", binary, ".")
		build.Dir = ".." // the module root, api/
		if out, err := build.CombinedOutput(); err != nil {
			fmt.Printf("e2e: building the binary: %v\n%s", err, out)
			return 1
		}
		return m.Run()
	}()
	os.Exit(code)
}

// --- a running server -------------------------------------------------------------------------

type buf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buf) Write(p []byte) (int, error) { b.mu.Lock(); defer b.mu.Unlock(); return b.b.Write(p) }
func (b *buf) String() string              { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

type server struct {
	auth *dirAuth // who may sign tokens for this server's directory
	user string   // the identity requests are made as, unless a test says otherwise
	auto bool     // add a fresh token to every request

	t    *testing.T
	cmd  *exec.Cmd
	out  *buf
	done chan error
	base string
	host string // host:port
	exit error
	over bool
}

// freePort finds a port nothing is listening on. Another process could take it
// before the server does; for a test on one machine that is rare enough.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// launch starts the binary with a configuration file and exactly these environment
// variables (the developer's own XKL_* must not leak in).
func launch(t *testing.T, dir, config string, env map[string]string) *server {
	t.Helper()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-config", cfgPath)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	s := &server{t: t, cmd: cmd, out: &buf{}, done: make(chan error, 1)}
	cmd.Stdout, cmd.Stderr = s.out, s.out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { s.done <- cmd.Wait() }()
	t.Cleanup(func() {
		if !s.over {
			_ = cmd.Process.Kill()
			<-s.done
		}
	})
	return s
}

// start launches the server and waits until it answers.
func start(t *testing.T, dir, config string, port int, env map[string]string) *server {
	t.Helper()
	s := launch(t, dir, config, env)
	s.host = fmt.Sprintf("127.0.0.1:%d", port)
	s.base = "http://" + s.host
	if a, ok := authDirs.Load(dir); ok {
		s.auth = a.(*dirAuth)
		s.user = s.auth.user
	}
	s.auto = s.auth != nil && strings.Contains(config, "keys_file:")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-s.done:
			s.over, s.exit = true, err
			t.Fatalf("the server exited before it was ready (%v):\n%s", err, s.out.String())
		default:
		}
		resp, err := http.Get(s.base + "/api/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return s
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the server was not ready in 30 s:\n%s", s.out.String())
	return nil
}

// stop asks the server to stop as a terminal's Ctrl-C or a service manager does,
// and checks that it does so cleanly.
func (s *server) stop() {
	s.t.Helper()
	if s.over {
		return
	}
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-s.done:
		s.over, s.exit = true, err
		if err != nil {
			s.t.Errorf("the server did not stop cleanly: %v\n%s", err, s.out.String())
		}
		if !strings.Contains(s.out.String(), "stopped cleanly") {
			s.t.Errorf("no \"stopped cleanly\" in the log:\n%s", s.out.String())
		}
	case <-time.After(30 * time.Second):
		_ = s.cmd.Process.Kill()
		<-s.done
		s.over = true
		s.t.Errorf("the server did not stop in 30 s after SIGTERM:\n%s", s.out.String())
	}
}

// fails runs the binary expecting it to refuse to start, and returns its exit
// status and output.
func fails(t *testing.T, dir, config string, env map[string]string) (int, string) {
	t.Helper()
	s := launch(t, dir, config, env)
	select {
	case err := <-s.done:
		s.over, s.exit = true, err
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), s.out.String()
		}
		if err == nil {
			return 0, s.out.String()
		}
		t.Fatalf("%v", err)
	case <-time.After(90 * time.Second):
		t.Fatalf("the server neither started nor failed in 90 s:\n%s", s.out.String())
	}
	return -1, ""
}

// --- HTTP ---------------------------------------------------------------------------------------

type reply struct {
	status int
	body   []byte
	h      http.Header
}

// as is the same server, called as another user.
func (s *server) as(user string) *server { c := *s; c.user = user; return &c }

// raw is the same server, with no token added: the test says exactly what it sends.
func (s *server) raw() *server { c := *s; c.auto = false; return &c }

// token is a token for user, signed by key kid and valid now.
func (s *server) token(user string) string { return s.auth.token(s.t, "k1", user) }

func (r reply) String() string { return fmt.Sprintf("%d %s", r.status, r.body) }

func (s *server) do(method, path string, body io.Reader, kv ...string) reply {
	s.t.Helper()
	req, err := http.NewRequest(method, s.base+path, body)
	if err != nil {
		s.t.Fatal(err)
	}
	for i := 0; i+1 < len(kv); i += 2 {
		switch {
		case kv[i] == "Host":
			req.Host = kv[i+1]
		case req.Header.Get(kv[i]) != "":
			req.Header.Add(kv[i], kv[i+1]) // the same name twice is two headers, which a test may want
		default:
			req.Header.Set(kv[i], kv[i+1])
		}
	}
	// A token for the user this server value stands for, fresh each time (they last a
	// minute), unless the test set one itself.
	if s.auto && req.Header.Get(tinyauth.DefaultHeader) == "" {
		req.Header.Set(tinyauth.DefaultHeader, s.auth.token(s.t, "k1", s.user))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		s.t.Fatalf("%s %s: %v\nserver log:\n%s", method, path, err, s.out.String())
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatalf("%s %s: reading the body: %v", method, path, err)
	}
	return reply{resp.StatusCode, b, resp.Header}
}

func want(t *testing.T, r reply, status int) reply {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d, want %d: %s", r.status, status, r.body)
	}
	return r
}

// --- where the objects are -------------------------------------------------------------------------

// backend is a bucket the server can be pointed at, and a way to look in it.
type backend struct {
	name                             string
	endpoint, bucket, access, secret string
	user                             string         // the one user, unique per run so that a shared bucket is safe
	fake                             *s3fake.Server // nil for a real server
	raw                              store.Store    // the whole bucket, unfenced, for looking
}

func (b backend) env() map[string]string {
	return map[string]string{"XKL_S3_ACCESS_KEY": b.access, "XKL_S3_SECRET_KEY": b.secret}
}

func uniqueUser() string {
	var r [5]byte
	_, _ = rand.Read(r[:])
	return "e2e" + hex.EncodeToString(r[:])
}

func openRaw(t *testing.T, endpoint, bucket, access, secret string) store.Store {
	t.Helper()
	s, err := store.OpenS3(store.S3Options{Endpoint: endpoint, Bucket: bucket, AccessKey: access, SecretKey: secret})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func fakeBackend(t *testing.T) backend {
	t.Helper()
	f := s3fake.New(t)
	access, secret := f.Credentials()
	return backend{name: "in-memory fake", endpoint: f.URL(), bucket: f.Bucket, access: access, secret: secret,
		user: uniqueUser(), fake: f, raw: openRaw(t, f.URL(), f.Bucket, access, secret)}
}

// backends are the stores the cloud scenarios run on: the fake always, and a real
// server if one is named in the environment.
func backends(t *testing.T) []backend {
	t.Helper()
	bs := []backend{fakeBackend(t)}
	if ep := os.Getenv("XKL_S3_TEST_ENDPOINT"); ep != "" {
		b := backend{name: "real server", endpoint: ep, bucket: os.Getenv("XKL_S3_TEST_BUCKET"),
			access: os.Getenv("XKL_S3_TEST_ACCESS_KEY"), secret: os.Getenv("XKL_S3_TEST_SECRET_KEY"), user: uniqueUser()}
		b.raw = openRaw(t, b.endpoint, b.bucket, b.access, b.secret)
		t.Cleanup(func() { // leave a shared bucket as found
			ctx := context.Background()
			l, _ := b.raw.List(ctx, "users/"+b.user)
			for _, i := range l {
				_ = b.raw.Delete(ctx, i.Key)
			}
		})
		bs = append(bs, b)
	}
	return bs
}

func (b backend) keys(t *testing.T, prefix string) []string {
	t.Helper()
	l, err := b.raw.List(context.Background(), prefix)
	if err != nil {
		t.Fatal(err)
	}
	var ks []string
	for _, i := range l {
		ks = append(ks, i.Key)
	}
	return ks
}

// --- configuration files --------------------------------------------------------------------------

// cloudConfig is a configuration for cloud mode. objects and s3 are extra lines
// for the objects block and for the s3 block, each indented as it goes in.
func cloudConfig(b backend, dir string, port int, objects, s3 string) string {
	return cloudConfigWith(b, dir, port, objects, s3, "  reload: 1s\n")
}

// cloudConfigWith is cloudConfig with extra lines for the auth block.
func cloudConfigWith(b backend, dir string, port int, objects, s3, auth string) string {
	if a, ok := authDirs.Load(dir); ok {
		a.(*dirAuth).user = b.user
	}
	return fmt.Sprintf(`listen: "127.0.0.1:%d"
corpus: %q
auth:
  issuer: tiny-auth-ws
  keys_file: %q
%sobjects:
  catalog: %q
%s  s3:
    endpoint: %q
    region: garage
    bucket: %q
%s`, port, filepath.Join(dir, "corpus"), filepath.Join(dir, "auth-keys.json"), auth, filepath.Join(dir, "catalog.db"), objects, b.endpoint, b.bucket, s3)
}

func desktopConfig(dir string, port int) string {
	return fmt.Sprintf(`listen: "127.0.0.1:%d"
corpus: %q
objects:
  root: %q
  dev_user: me
`, port, filepath.Join(dir, "corpus"), filepath.Join(dir, "mxklab"))
}

func workdir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "corpus"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &dirAuth{file: filepath.Join(dir, "auth-keys.json")}
	a.setKeys(t, "k1")
	authDirs.Store(dir, a)
	return dir
}

// --- identity ----------------------------------------------------------------------------------------------

var authDirs sync.Map // directory -> *dirAuth

// dirAuth is the keys file a server in one directory trusts, and the means to be
// tiny-auth-ws: to sign for any key in it.
type dirAuth struct {
	file string
	user string // set when a config is written for the directory
}

func base64RawURL(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// keyPair is a key by name, the same every run.
func keyPair(name string) (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := sha256.Sum256([]byte("xkl-workshop e2e key " + name))
	priv := ed25519.NewKeyFromSeed(seed[:])
	return priv.Public().(ed25519.PublicKey), priv
}

// setKeys writes the keys file to hold exactly the named keys.
func (a *dirAuth) setKeys(t *testing.T, names ...string) {
	t.Helper()
	keys := map[string]ed25519.PublicKey{}
	for _, n := range names {
		keys[n], _ = keyPair(n)
	}
	data, err := tinyauth.MarshalKeySet(keys)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.file, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// tokenWith signs for kid, as issuer, at now, for user on a device.
func (a *dirAuth) tokenWith(t *testing.T, kid, issuer string, now time.Time, user string) string {
	t.Helper()
	_, priv := keyPair(kid)
	s, err := tinyauth.NewSigner(tinyauth.SignerOptions{KeyID: kid, Issuer: issuer, Key: priv, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.Sign(user, "e2e-laptop")
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (a *dirAuth) token(t *testing.T, kid, user string) string {
	t.Helper()
	return a.tokenWith(t, kid, "tiny-auth-ws", time.Now(), user)
}
