//go:build unix

package sidecar

import (
	"bufio"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The tie is used on macOS only, but is plain Unix, so it is tested on any Unix.
func tied(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.SysProcAttr = procAttr()
	if err := tieToParent(cmd); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func gone(pid int) bool {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
	}
	return false
}

// TestTieParent is not a test: run by TestTiedChildEndsWithAKilledParent, it is the app that dies.
func TestTieParent(t *testing.T) {
	if os.Getenv("TIE_PARENT") == "" {
		t.Skip("a helper process")
	}
	cmd := tied(t, "echo $$; exec sleep 60")
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

func TestTiedChildEndsWithAKilledParent(t *testing.T) {
	parent := exec.Command(os.Args[0], "-test.run=^TestTieParent$")
	parent.Env = append(os.Environ(), "TIE_PARENT=1")
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = parent.Process.Kill(); _ = parent.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("the child is not running: %v", err)
	}
	_ = parent.Process.Kill()
	if !gone(pid) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("the child outlived its killed parent")
	}
}

// A command that ends by itself is waited for as before, with its output, and leaves no group behind.
func TestTiedChildThatEndsLeavesNothing(t *testing.T) {
	cmd := tied(t, `echo said`)
	var out strings.Builder
	cmd.Stdout = &out
	began := time.Now()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if out.String() != "said\n" || time.Since(began) > 3*time.Second {
		t.Fatalf("output %q after %s", out.String(), time.Since(began))
	}
	if !gone(-cmd.Process.Pid) {
		t.Fatal("something is left in the child's process group")
	}
}
