//go:build !linux

package sidecar

import "os/exec"

// start is cmd.Start. Nothing ties the child to this process here: a hard kill of the shell
// leaves it running (macOS has no parent-death signal; Windows wants a job object). Not done.
func start(cmd *exec.Cmd) error { return cmd.Start() }
