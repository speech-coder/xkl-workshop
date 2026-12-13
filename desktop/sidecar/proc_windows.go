//go:build windows

package sidecar

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// osState is the job object the sidecar and everything it starts belong to. Closing the last
// handle to it ends them all (JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE), and the operating system closes
// this process's handles when it dies, however it dies: that is the Windows counterpart of the
// process group and of Linux's parent-death signal.
type osState struct{ job windows.Handle }

// procAttr starts the child with no console window of its own (a console program started by a
// program with no console would otherwise open one) and in a group of its own.
func procAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
}

// start starts the process and puts it in a new job object. There is a moment between the two in
// which the child could start a child of its own that is then not in the job; xkl-ws does not
// start any. If the child cannot be put in the job it is killed: a sidecar that outlives the
// shell is worse than one that does not start.
func (s *Sidecar) start() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("creating the job object for the sidecar: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return fmt.Errorf("setting up the job object for the sidecar: %w", err)
	}
	if err := s.cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		return err
	}
	// The process's own handle, not one reopened by its id: an id can be reused by another
	// process if the child has already gone.
	var aerr error
	if err := s.cmd.Process.WithHandle(func(h uintptr) {
		aerr = windows.AssignProcessToJobObject(job, windows.Handle(h))
	}); err != nil {
		aerr = err
	}
	if aerr != nil {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait() // the command's own clean-up: its output copying and pipe handles
		_ = windows.CloseHandle(job)
		return fmt.Errorf("putting the sidecar in its job object: %w", aerr)
	}
	s.os.job = job
	return nil
}

// terminate and kill are the same here: a console program has no polite request that works
// without a console (SIGTERM does not exist), so the tree is ended.
func (s *Sidecar) terminate() { _ = windows.TerminateJobObject(s.os.job, 1) }
func (s *Sidecar) kill()      { s.terminate() }

// release closes the job handle, which ends anything left in it.
func (s *Sidecar) release() {
	if s.os.job != 0 {
		_ = windows.CloseHandle(s.os.job)
		s.os.job = 0
	}
}

func (s *Sidecar) running() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}
