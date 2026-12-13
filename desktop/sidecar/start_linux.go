package sidecar

import (
	"runtime"
	"syscall"
)

// start is cmd.Start with the child set to receive SIGTERM when its parent dies.
//
// PR_SET_PDEATHSIG is tied to the parent THREAD, not the process: the signal comes when the
// thread that forked the child exits. Go moves goroutines between threads and retires
// threads, so starting the child from an arbitrary goroutine could end it early. The start
// is done on a goroutine that locks its OS thread and, once the child exists, never returns,
// which keeps that thread, and so the signal's trigger, for as long as the process lives. If
// the start fails there is no child and the thread is released.
func (s *Sidecar) start() error {
	cmd := s.cmd
	cmd.SysProcAttr.Pdeathsig = syscall.SIGTERM
	res := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		err := cmd.Start()
		res <- err
		if err != nil {
			// No child exists, so there is nothing for a held thread to be the parent of:
			// give the thread back (a failed launch must not cost a thread).
			runtime.UnlockOSThread()
			return
		}
		// Never unlocked: the thread is held, not returned to the pool.
		select {}
	}()
	return <-res
}
