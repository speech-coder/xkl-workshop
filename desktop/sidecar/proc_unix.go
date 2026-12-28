//go:build unix

package sidecar

import (
	"os/exec"
	"syscall"
)

// osState is nothing here: the process group is named by the child's pid.
type osState struct{}

// procAttr puts the child in a process group of its own, so that stopping it stops anything it
// started.
func procAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func (s *Sidecar) terminate() { _ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM) }
func (s *Sidecar) kill()      { _ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL) }
func (s *Sidecar) release()   {}

// running is whether the process itself still exists (signal 0 only asks).
func (s *Sidecar) running() bool { return syscall.Kill(s.cmd.Process.Pid, 0) == nil }

// watcher is what /bin/sh runs before becoming the command. It leaves behind, in the same process
// group, a subshell that reads a pipe nothing is ever written to: the read ends only when the other
// end closes, which the operating system does when this process dies, however it dies. The subshell
// then ends the group. The command keeps the shell's process id, and the subshell holds none of its
// output pipes, so waiting for the command is as it was.
const watcher = `exec 3<&0 </dev/null
( trap '' TERM; read -r _ <&3; kill -TERM 0; sleep 5; kill -KILL 0 ) >/dev/null 2>&1 &
exec 3<&-
exec "$0" "$@"`

// tieToParent rewrites cmd, not yet started, so that its process group ends when this process does.
// It is for systems with no parent-death signal (start_other.go). cmd needs a group of its own
// (procAttr) and must be waited for, which closes the pipe.
func tieToParent(cmd *exec.Cmd) error {
	if _, err := cmd.StdinPipe(); err != nil {
		return err
	}
	cmd.Args = append([]string{"/bin/sh", "-c", watcher, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = "/bin/sh"
	return nil
}
