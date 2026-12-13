//go:build unix

package sidecar

import "syscall"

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
