//go:build linux

package sidecar

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A stand-in for xkl-ws: takes --listen 127.0.0.1:N like the real one (listening there) and serves
// /health. FAKE_ARGS names a file it writes its arguments to; FAKE_FAIL_FIRST names a file that,
// if absent, it creates and then dies (the port-was-taken case); FAKE_ALWAYS_FAIL makes it
// always die; FAKE_IGNORE_ARGS makes it an old build that ignores them and listens on
// FAKE_IGNORE_ARGS's port instead.
const fakeSidecar = `#!/bin/sh
[ -n "$FAKE_ARGS" ] && echo "$@" > "$FAKE_ARGS"
[ -n "$FAKE_ALWAYS_FAIL" ] && { echo "bind: Address already in use" >&2; exit 1; }
if [ -n "$FAKE_FAIL_FIRST" ] && [ ! -e "$FAKE_FAIL_FIRST" ]; then : > "$FAKE_FAIL_FIRST"; exit 1; fi
PORT=""
if [ -n "$FAKE_IGNORE_ARGS" ]; then PORT="$FAKE_IGNORE_ARGS"; else
  while [ $# -gt 0 ]; do [ "$1" = "--listen" ] && PORT="${2##*:}"; shift; done
fi
exec python3 - "$PORT" <<'PY'
import sys, http.server as h
class H(h.BaseHTTPRequestHandler):
    def do_GET(s): s.send_response(200); s.end_headers(); s.wfile.write(b'ok')
    def log_message(*a): pass
h.ThreadingHTTPServer(('127.0.0.1', int(sys.argv[1])), H).serve_forever()
PY
`

func fakeBin(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "xkl-ws")
	if err := os.WriteFile(p, []byte(fakeSidecar), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func checkout(t *testing.T) string { return t.TempDir() }

func up(port int) bool {
	c := &http.Client{Timeout: time.Second}
	r, err := c.Get("http://127.0.0.1:" + itoa(port) + "/health")
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

func TestStartLoopbackPassesLoopbackAndThePortAndTheConfigOnTheCommandLine(t *testing.T) {
	args := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKE_ARGS", args)
	src := checkout(t)
	s, port, err := StartLoopback(context.Background(), src, fakeBin(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	got, _ := os.ReadFile(args)
	want := "--listen 127.0.0.1:" + itoa(port) + " --config " + filepath.Join(src, "config", "config.yaml")
	if strings.TrimSpace(string(got)) != want {
		t.Errorf("the sidecar was started with %q, want %q", strings.TrimSpace(string(got)), want)
	}
	if port == 3000 || port == 0 {
		t.Errorf("port %d is not one it chose", port)
	}
	if !up(port) {
		t.Fatalf("nothing answers on the port %d it reported", port)
	}
	if err := RequireLoopbackOnly(port); err != nil {
		t.Errorf("not loopback only: %v", err)
	}
	s.Stop()
	if up(port) {
		t.Error("still answering after Stop")
	}
}

func TestTwoSidecarsGetTwoPorts(t *testing.T) {
	a, pa, err := StartLoopback(context.Background(), checkout(t), fakeBin(t))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	b, pb, err := StartLoopback(context.Background(), checkout(t), fakeBin(t))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	if pa == pb || !up(pa) || !up(pb) {
		t.Fatalf("ports %d and %d; up: %v %v", pa, pb, up(pa), up(pb))
	}
}

func TestStartLoopbackTriesAnotherPortWhenTheFirstAttemptDies(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "first-attempt-made")
	t.Setenv("FAKE_FAIL_FIRST", marker)
	s, port, err := StartLoopback(context.Background(), checkout(t), fakeBin(t))
	if err != nil {
		t.Fatalf("one failed attempt was fatal: %v", err)
	}
	defer s.Stop()
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the first attempt never happened: the test would prove nothing")
	}
	if !up(port) {
		t.Fatal("the second attempt is not answering")
	}
}

func TestStartLoopbackGivesUpAfterThreeAttempts(t *testing.T) {
	t.Setenv("FAKE_ALWAYS_FAIL", "1")
	start := time.Now()
	_, _, err := StartLoopback(context.Background(), checkout(t), fakeBin(t))
	if err == nil || !strings.Contains(err.Error(), "did not start") {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("it kept trying for too long")
	}
}

// The sidecar's own words are what a person needs when it will not start (a port in use, a bad
// config), and the shell used to throw them away.
func TestWhenTheSidecarWillNotStartTheErrorSaysWhatItPrintedAndWhatToCheck(t *testing.T) {
	t.Setenv("FAKE_ALWAYS_FAIL", "1")
	_, _, err := StartLoopback(context.Background(), checkout(t), fakeBin(t))
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"bind: Address already in use", "--listen", "rebuild"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not mention %q: %v", want, err)
		}
	}
}

// An xkl-ws from before --listen: it stays up, on the port its config names, and never answers where
// it was told to. That must end in an error that says what is wrong, not a bare timeout.
func TestAnOldSidecarThatIgnoresTheArgumentIsNamedForWhatItIs(t *testing.T) {
	old := startTimeout
	startTimeout = 1500 * time.Millisecond
	defer func() { startTimeout = old }()
	other, err := FreePort()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_IGNORE_ARGS", itoa(other))
	_, _, err = StartLoopback(context.Background(), checkout(t), fakeBin(t))
	if err == nil {
		t.Fatal("a sidecar that ignored --listen was accepted")
	}
	if !strings.Contains(err.Error(), "--listen") || !strings.Contains(err.Error(), "rebuild") {
		t.Errorf("the error does not say what to do: %v", err)
	}
	if up(other) {
		t.Error("the old sidecar was left running")
	}
}

func TestStartLoopbackStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := StartLoopback(ctx, checkout(t), fakeBin(t)); err == nil {
		t.Fatal("a cancelled context started a sidecar")
	}
}
