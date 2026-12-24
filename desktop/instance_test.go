package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func claim(t *testing.T, dir string) *instance {
	t.Helper()
	i, err := claimInstance(dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func asked(i *instance) bool {
	select {
	case <-i.show:
		return true
	default:
		return false
	}
}

func TestASecondStartAsksTheFirstToShow(t *testing.T) {
	dir := t.TempDir()
	first := claim(t, dir)
	defer first.Close()
	if asked(first) {
		t.Fatal("asked before there was a second start")
	}
	for range 2 {
		if second := claim(t, dir); second != nil {
			t.Fatal("a second start became the app too")
		}
	}
	if !asked(first) || asked(first) {
		t.Fatal("two starts before the window looked must be one request")
	}
}

func TestAnotherFolderIsAnotherApp(t *testing.T) {
	first := claim(t, t.TempDir())
	defer first.Close()
	other := claim(t, t.TempDir())
	if other == nil {
		t.Fatal("another data folder was taken for the same app")
	}
	other.Close()
}

func TestAfterTheFirstEndsTheNextStartIsTheApp(t *testing.T) {
	dir := t.TempDir()
	claim(t, dir).Close()
	// what a killed process leaves: its socket and where it was, with nobody behind them
	sock := filepath.Join(dir, "instance.sock")
	for path, text := range map[string]string{sock: "", filepath.Join(dir, instanceAddrFile): sock} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	next := claim(t, dir)
	if next == nil {
		t.Fatal("not taken over")
	}
	defer next.Close()
	if second := claim(t, dir); second != nil || !asked(next) {
		t.Fatal("the stale socket was not replaced")
	}
}

func TestAStartWaitsForOneThatIsEnding(t *testing.T) {
	dir := t.TempDir()
	first := claim(t, dir)
	first.stopAnswering() // its window has gone
	time.AfterFunc(300*time.Millisecond, first.Close)
	next, err := claimInstance(dir, 5*time.Second)
	if err != nil || next == nil {
		t.Fatalf("instance %v, err %v", next, err)
	}
	next.Close()
}

func TestAFirstThatDoesNotAnswerIsSaid(t *testing.T) {
	dir := t.TempDir()
	first := claim(t, dir)
	defer first.Close()
	first.stopAnswering()
	i, err := claimInstance(dir, 300*time.Millisecond)
	if i != nil || !errors.Is(err, errNotAnswering) || !strings.Contains(err.Error(), dir) {
		t.Fatalf("instance %v, err %v", i, err)
	}
}

func TestOnlyTheQuestionIsAnswered(t *testing.T) {
	dir := t.TempDir()
	first := claim(t, dir)
	defer first.Close()
	c, err := net.Dial("unix", filepath.Join(dir, "instance.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte("quit\n"))
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, _ := c.Read(make([]byte, 8)); n != 0 || asked(first) {
		t.Fatal("something else than the question was answered")
	}
}

func TestALongFolderHasItsSocketElsewhere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("d", 120))
	first := claim(t, dir)
	private := first.private
	if private == "" || first.problem != nil {
		t.Fatalf("socket folder %q, problem %v", private, first.problem)
	}
	if info, err := os.Stat(private); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the socket's folder is not ours alone: %v %v", info, err)
	}
	// reached by another name of the folder, and by a start whose temporary folder is another
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", t.TempDir())
	if second := claim(t, link); second != nil || !asked(first) {
		t.Fatal("a second start did not reach the first")
	}
	first.Close()
	if _, err := os.Stat(private); !os.IsNotExist(err) {
		t.Fatalf("the socket's folder was left: %v", err)
	}
}
