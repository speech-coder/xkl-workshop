//go:build linux

package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The wiring, not the check (that is tested in package sidecar): the built shell, given an
// xkl-ws that listens on every interface whatever it is told, must refuse to run and must leave
// nothing behind. The refusal comes before any window, so this needs no display. The stand-in
// answers /health on the port the shell passed with --listen, but on 0.0.0.0.
func TestTheShellRefusesASidecarTheNetworkCanReach(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 stands in for xkl-ws here")
	}
	if addrs, _ := net.InterfaceAddrs(); len(addrs) < 2 {
		t.Skip("no address besides loopback: nothing to be exposed on")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "shell")
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-tags", "desktop,purego", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	ws := filepath.Join(dir, "ws")
	if err := os.MkdirAll(filepath.Join(ws, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
PORT=""
while [ $# -gt 0 ]; do [ "$1" = "--listen" ] && PORT="${2##*:}"; shift; done
exec python3 - "$PORT" <<'PY'
import sys, http.server as h
port = int(sys.argv[1])
class H(h.BaseHTTPRequestHandler):
    def do_GET(s): s.send_response(200); s.end_headers(); s.wfile.write(b'ok')
    def log_message(*a): pass
h.ThreadingHTTPServer(('0.0.0.0', port), H).serve_forever()
PY
`
	if err := os.WriteFile(filepath.Join(ws, "build", "xkl-ws"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "-data", filepath.Join(dir, "data"), "-ui", dir)
	cmd.Env = append(os.Environ(), "WS_DIR="+ws, "DISPLAY=", "WAYLAND_DISPLAY=")
	done := make(chan struct{})
	var out []byte
	var err error
	go func() { out, err = cmd.CombinedOutput(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the shell did not refuse within 60 s: it started with an exposed sidecar")
	}
	if err == nil {
		t.Fatalf("the shell ran with a sidecar listening on every interface:\n%s", out)
	}
	if !strings.Contains(string(out), "listening beyond this machine") {
		t.Fatalf("it stopped, but not for that reason:\n%s", out)
	}
	time.Sleep(500 * time.Millisecond)
	if out, _ := exec.Command("pgrep", "-f", ws).Output(); len(out) > 0 {
		t.Fatalf("the stand-in sidecar is still running after the shell refused: %s", out)
	}
}
