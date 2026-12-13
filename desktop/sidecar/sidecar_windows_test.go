//go:build windows

// The Windows counterparts of sidecar_test.go (which uses /proc and signals): the sidecar and
// what it starts end with Stop, and end when the shell is killed hard. The stand-ins are this
// test binary run again, told by an environment variable what to be.

package sidecar

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const (
	roleVar = "XKL_SIDECAR_TEST_ROLE"
	goVar   = "XKL_SIDECAR_TEST_GO" // a file the test creates once launch has returned
)

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestMain(m *testing.M) {
	switch os.Getenv(roleVar) {
	case "sleep": // a sidecar that does nothing
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	case "tree": // a sidecar that starts a process of its own, and says which
		// Not before the test says it may: the sidecar is put in its job object just after it
		// starts, and a process it started before that would not be in it.
		for !exists(os.Getenv(goVar)) {
			time.Sleep(10 * time.Millisecond)
		}
		c := exec.Command(self())
		c.Env = append(os.Environ(), roleVar+"=sleep")
		if err := c.Start(); err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString("grandchild " + strconv.Itoa(c.Process.Pid) + "\n")
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	case "shell": // the shell: starts a sidecar, says its pid, and waits to be killed
		_ = os.Setenv(roleVar, "sleep")
		s, err := launch("", self())
		if err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString(strconv.Itoa(s.cmd.Process.Pid) + "\n")
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// self is this test binary's full path: Go will not run a bare name found in the current folder.
func self() string {
	p, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return p
}

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

func waitGone(pid int, within time.Duration) bool {
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if !alive(pid) {
			return true
		}
	}
	return !alive(pid)
}

func TestStopEndsTheSidecarAndWhatItStarted(t *testing.T) {
	t.Setenv(roleVar, "tree")
	goFile := filepath.Join(t.TempDir(), "go")
	t.Setenv(goVar, goFile)
	s, err := launch("", self())
	if err != nil {
		t.Fatal(err)
	}
	// launch has returned, so the sidecar is in its job: now it may start its own process.
	if err := os.WriteFile(goFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var grandchild int
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && grandchild == 0; time.Sleep(50 * time.Millisecond) {
		if f := strings.Fields(s.Output()); len(f) == 2 && f[0] == "grandchild" {
			grandchild, _ = strconv.Atoi(f[1])
		}
	}
	if grandchild == 0 {
		t.Fatalf("the sidecar did not say which process it started; it said %q", s.Output())
	}
	defer func() { // whatever happens, leave nothing behind
		if p, err := os.FindProcess(grandchild); err == nil {
			_ = p.Kill()
		}
		s.Stop()
	}()
	if !alive(s.cmd.Process.Pid) || !alive(grandchild) {
		t.Fatal("the processes are not running before Stop: the test would prove nothing")
	}

	if !s.Stop() {
		t.Error("Stop says the sidecar is still running")
	}
	if !waitGone(s.cmd.Process.Pid, 5*time.Second) {
		t.Error("the sidecar is still running after Stop")
	}
	if !waitGone(grandchild, 5*time.Second) {
		t.Error("what the sidecar started is still running after Stop")
	}
}

func TestTheSidecarEndsWhenTheShellIsKilledHard(t *testing.T) {
	shell := exec.Command(self())
	shell.Env = append(os.Environ(), roleVar+"=shell")
	out, err := shell.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := shell.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = shell.Process.Kill(); _, _ = shell.Process.Wait() }()

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("the stand-in shell did not report its sidecar: %v", err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if p, err := os.FindProcess(child); err == nil {
			_ = p.Kill()
		}
	}()
	if !alive(child) {
		t.Fatal("the sidecar is not running before the kill: the test would prove nothing")
	}

	if err := shell.Process.Kill(); err != nil { // TerminateProcess: no deferred cleanup runs
		t.Fatal(err)
	}
	_, _ = shell.Process.Wait()
	if !waitGone(child, 5*time.Second) {
		t.Fatal("the sidecar is still running after the shell was killed")
	}
}
