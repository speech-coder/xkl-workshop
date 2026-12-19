//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// inGroup puts the reset script in a process group of its own, and makes a cancel (the time limit) kill the whole group: the script's
// wsl.exe, python3 and sleep go with it, and none is left running to overlap the next reset (the sidecar does the same,
// sidecar/proc_unix.go). What a wsl.exe had already asked of WSLg's own distribution runs there, out of reach; the script's single
// kill -9 is such a step, and is harmless twice.
func inGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
