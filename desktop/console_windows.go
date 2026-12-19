package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// attachParentProcess is ATTACH_PARENT_PROCESS: join the console of the process that started this one.
const attachParentProcess = ^uintptr(0)

var procAttachConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")

// attachConsole gives a windowed (-H windowsgui) build somewhere to write when it was started from a terminal: Windows starts such
// a program with no standard handles unless they were redirected, so --version and the log would go nowhere. It joins the
// terminal that started the program, if any, and points each missing standard stream at it. It reports whether standard error
// leads anywhere now; when it does not (started from the Start menu or Explorer), the caller writes a file instead.
func attachConsole() bool {
	missing := func(std uint32) bool {
		h, err := windows.GetStdHandle(std)
		if err != nil || h == 0 || h == windows.InvalidHandle {
			return true
		}
		_, err = windows.GetFileType(h)
		return err != nil
	}
	noOut, noErr := missing(windows.STD_OUTPUT_HANDLE), missing(windows.STD_ERROR_HANDLE) // before attaching: it may fill the Win32 handles in, but not Go's os.Stdout and os.Stderr
	if !noOut && !noErr {
		return true
	}
	if r, _, _ := procAttachConsole.Call(attachParentProcess); r == 0 { // no terminal to join
		return !noErr
	}
	con, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return !noErr
	}
	if noOut {
		os.Stdout = con
	}
	if noErr {
		os.Stderr = con
	}
	return true
}
