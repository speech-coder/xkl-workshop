package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAndClose(t *testing.T, path string, max int64, text string) {
	t.Helper()
	f, err := openLogFile(path, max)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTheLogFileIsCreatedWithItsFolderAndAppendedTo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "mxklab.log")
	writeAndClose(t, path, 1<<20, "first\n")
	writeAndClose(t, path, 1<<20, "second\n")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first\nsecond\n" {
		t.Errorf("the log holds %q, want both runs one after the other", got)
	}
}

func TestAnOversizedLogIsKeptAsTheOldOneAndStartedAnew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mxklab.log")
	writeAndClose(t, path, 10, strings.Repeat("a", 11))
	writeAndClose(t, path, 10, "new\n")
	if got, _ := os.ReadFile(path); string(got) != "new\n" {
		t.Errorf("the log holds %q, want only the new run", got)
	}
	if got, _ := os.ReadFile(path + ".1"); string(got) != strings.Repeat("a", 11) {
		t.Errorf("the old log holds %q, want the previous run kept", got)
	}
	// a third run over the limit replaces the old one: the folder cannot grow without end
	writeAndClose(t, path, 3, "newer\n")
	writeAndClose(t, path, 3, "x")
	if got, _ := os.ReadFile(path + ".1"); string(got) != "newer\n" {
		t.Errorf("the old log holds %q, want the latest full one", got)
	}
}

func TestALogFileThatCannotBeOpenedSaysSo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state"), nil, 0o600); err != nil { // a file where the folder should be
		t.Fatal(err)
	}
	if _, err := openLogFile(filepath.Join(dir, "state", "mxklab.log"), 1<<20); err == nil {
		t.Error("no error for a folder that cannot be made")
	}
}

func TestTheLogFileIsPrivateToTheUser(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mxklab.log")
	writeAndClose(t, path, 1<<20, "x")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o077 != 0 && filepath.Separator == '/' {
		t.Errorf("mode %v: others may read it", st.Mode().Perm())
	}
}
