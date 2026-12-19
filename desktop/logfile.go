package main

import (
	"log"
	"os"
	"path/filepath"
)

// logFileLimit is how large the log may be at the start of a run before it is kept as the old one and begun anew.
const logFileLimit = 1 << 20

// openLogFile opens path for appending, making its folder. A log already over max bytes is first renamed to path+".1" (replacing the
// one before it), so that two runs' worth is all there ever is.
func openLogFile(path string, max int64) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if st, err := os.Stat(path); err == nil && st.Size() > max {
		if err := os.Rename(path, path+".1"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}

// logFile is the file standard error and the log package write to, when a run has no terminal (see attachConsole).
var logFile *os.File

// startLogFile points standard error and the log package at mxklab.log in dir, or, if that cannot be done (no folder yet, read-only,
// held by another run), in the system's temporary folder: a program with no window, console or log is one nobody can ask what is wrong.
func startLogFile(dir string) {
	for _, d := range []string{dir, os.TempDir()} {
		if d == "" {
			continue
		}
		path := filepath.Join(d, "mxklab.log")
		f, err := openLogFile(path, logFileLimit)
		if err != nil {
			continue
		}
		logFile = f
		os.Stderr = f
		log.SetOutput(f)
		log.Printf("%s started, writing to %s", versionLine(), path)
		return
	}
}

// closeLogFile is called by main once the last line is written.
func closeLogFile() {
	if logFile != nil {
		_ = logFile.Close()
	}
}
