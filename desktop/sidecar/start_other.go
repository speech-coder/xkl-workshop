//go:build unix && !linux

package sidecar

// start is cmd.Start. Nothing ties the child to this process here: a hard kill of the shell
// leaves it running (macOS has no parent-death signal; it needs the child to watch its parent,
// or a launcher). Not done.
func (s *Sidecar) start() error { return s.cmd.Start() }
