//go:build linux

// These tests rely on /proc, pgrep and the Linux parent-death signal; the other platforms'
// behaviour is not implemented yet (see ../README.md), so there is nothing here for them to run.

package sidecar

import (
	"bufio"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The shell, as a child process the test can kill: it launches a long sleep as the sidecar,
// prints its pid, and waits to be killed.
func TestMain(m *testing.M) {
	if os.Getenv("XKL_SIDECAR_TEST_SHELL") == "1" {
		s, err := launch("", "sleep", "300")
		if err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString(strconv.Itoa(s.cmd.Process.Pid) + "\n")
		select {}
	}
	os.Exit(m.Run())
}

func alive(pid int) bool {
	// Signal 0 succeeds for a zombie too, so read the state: Z is gone as far as we care.
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	st := string(b)
	st = st[strings.LastIndexByte(st, ')')+2:]
	return st[0] != 'Z'
}

func waitGone(pid int, within time.Duration) bool {
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if !alive(pid) {
			return true
		}
	}
	return !alive(pid)
}

func TestTheSidecarEndsWhenTheShellIsKilledHard(t *testing.T) {
	shell := exec.Command(os.Args[0])
	shell.Env = append(os.Environ(), "XKL_SIDECAR_TEST_SHELL=1")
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
	defer syscall.Kill(child, syscall.SIGKILL) // whatever happens, leave nothing behind
	if !alive(child) {
		t.Fatal("the sidecar is not running before the kill: the test would prove nothing")
	}

	if err := shell.Process.Kill(); err != nil { // SIGKILL: no deferred cleanup runs
		t.Fatal(err)
	}
	_, _ = shell.Process.Wait()
	if !waitGone(child, 5*time.Second) {
		t.Fatalf("the sidecar (pid %d) is still running 5 s after its shell was killed", child)
	}
}

// A launch that fails has no child to hold a thread for: it must give the thread back.
func TestFailedLaunchesDoNotPinThreads(t *testing.T) {
	threads := func() int {
		b, err := os.ReadFile("/proc/self/status")
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if n, ok := strings.CutPrefix(l, "Threads:"); ok {
				v, _ := strconv.Atoi(strings.TrimSpace(n))
				return v
			}
		}
		t.Fatal("no Threads line")
		return 0
	}
	before := threads()
	for i := 0; i < 40; i++ {
		if _, err := launch("", "/no/such/binary"); err == nil {
			t.Fatal("launching a binary that does not exist succeeded")
		}
	}
	if grew := threads() - before; grew > 10 {
		t.Fatalf("40 failed launches pinned %d threads", grew)
	}
}

func TestStopEndsTheSidecarAndItsProcessGroup(t *testing.T) {
	s, err := launch("", "sh", "-c", "sleep 300 & wait") // a grandchild too
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	pid := s.cmd.Process.Pid
	if !s.Stop() {
		t.Fatal("stop reported the process still there")
	}
	if !waitGone(pid, 2*time.Second) {
		t.Fatal("still running after stop")
	}
	if out, _ := exec.Command("pgrep", "-g", strconv.Itoa(pid)).Output(); len(out) > 0 {
		t.Fatalf("the group outlived stop: %s", out)
	}
}

// The parent-death signal follows the thread that started the child. A caller that locked
// its thread and then finished takes the thread with it; the sidecar must not go with it.
func TestTheSidecarOutlivesTheThreadThatAskedForIt(t *testing.T) {
	type res struct {
		s   *Sidecar
		err error
	}
	got := make(chan res)
	go func() {
		runtime.LockOSThread() // and return without unlocking: the thread ends with this goroutine
		s, err := launch("", "sleep", "300")
		got <- res{s, err}
	}()
	r := <-got
	if r.err != nil {
		t.Fatal(r.err)
	}
	defer r.s.Stop()
	time.Sleep(700 * time.Millisecond) // time for the thread to be gone and a wrongly-armed signal to land
	if !alive(r.s.cmd.Process.Pid) {
		t.Fatal("the sidecar ended when the thread that started it did")
	}
}
