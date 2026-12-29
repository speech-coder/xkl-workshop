//go:build unix && !linux

package sidecar

// start is cmd.Start with a watcher that ends the child when this process dies: macOS has no
// parent-death signal (proc_unix.go, tieToParent).
func (s *Sidecar) start() error {
	if err := tieToParent(s.cmd); err != nil {
		return err
	}
	return s.cmd.Start()
}
