//go:build unix

package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// When the time is up, what the script started goes with it (Copilot on #203): a child left running could overlap the next reset.
func TestRunScriptTimeoutKillsTheChildren(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	script := "sleep 60 & echo $! > " + pidFile + "; wait"
	start := time.Now()
	_, ok, err := runScript(ctx, script)
	if ok || err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("ok=%v err=%v after %v: want a failure, soon after the limit", ok, err, time.Since(start))
	}
	b, rerr := os.ReadFile(pidFile)
	if rerr != nil {
		t.Fatal(rerr)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for range 50 { // the child, orphaned and killed, is reaped by init
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("the script's child (pid %d) outlived the reset", pid)
}
