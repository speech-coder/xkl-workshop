package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Findings from an independent review of this package (PR #5), each written as
// a test first so the defect is seen to exist before it is fixed.

// Finding 1: a raw *PathError names the file on disk, which the package says
// it never does.
func TestFailuresDoNotRevealThePathOnDisk(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: permission errors cannot be provoked")
	}
	s := newLocal(t)
	mustPut(t, s, "d/seed", "x")
	dir := filepath.Join(s.Root(), "d")
	if err := os.Chmod(dir, 0o500); err != nil { // readable, not writable
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	_, err := s.Put(context.Background(), "d/new", strings.NewReader("x"))
	if err == nil {
		t.Fatal("expected an error writing into a read-only folder")
	}
	if strings.Contains(err.Error(), s.Root()) {
		t.Errorf("error reveals the path on disk: %v", err)
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("the cause was lost: %v", err)
	}
}

// Finding 2: once the rename has happened the write has happened. A later
// concurrent Delete or Put must neither turn it into an error nor change what
// Put reports.
func TestPutReportsWhatItStoredEvenWhenOthersAreChangingTheKey(t *testing.T) {
	s := newLocal(t)
	const writers = 4
	payload := func(w int) []byte { return []byte(strings.Repeat(string(rune('a'+w)), 1000*(w+1))) }

	stop := make(chan struct{})
	var deleters sync.WaitGroup
	for i := 0; i < 4; i++ {
		deleters.Add(1)
		go func() {
			defer deleters.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = s.Delete(context.Background(), "k")
				}
			}
		}()
	}

	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			p := payload(w)
			for i := 0; i < 200; i++ {
				info, err := s.Put(context.Background(), "k", strings.NewReader(string(p)))
				if err != nil {
					t.Errorf("writer %d: Put failed after the data was stored: %v", w, err)
					return
				}
				if info.Size != int64(len(p)) || info.SHA256 != sha(p) {
					t.Errorf("writer %d: Info describes another write: size %d (want %d)", w, info.Size, len(p))
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(stop)
	deleters.Wait()
}

// Finding 3: deleting the last object in a folder must not leave the folder
// behind to block a legal key.
func TestDeletePrunesFoldersThatAreLeftEmpty(t *testing.T) {
	s := newLocal(t)
	ctx := context.Background()
	mustPut(t, s, "a/b/c", "x")
	if err := s.Delete(ctx, "a/b/c"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "a")); err == nil {
		t.Error("empty folders were left behind")
	}
	if _, err := s.Put(ctx, "a", strings.NewReader("now an object")); err != nil {
		t.Errorf("Put(a) after everything below it was deleted: %v", err)
	}
	if _, err := os.Stat(s.Root()); err != nil {
		t.Errorf("the root itself was pruned: %v", err)
	}
}

func TestDeleteKeepsFoldersThatStillHoldObjects(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "a/x", "keep")
	mustPut(t, s, "a/b/c", "go")
	if err := s.Delete(context.Background(), "a/b/c"); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, s, "a/x"); got != "keep" {
		t.Errorf("a/x = %q", got)
	}
}

// Finding 4: a listing that meets a file removed mid-walk must carry on, not
// fail as a whole.
func TestListSurvivesObjectsComingAndGoing(t *testing.T) {
	s := newLocal(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for g := 0; g < 3; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				key := fmt.Sprintf("d/g%d/k%d", g, i%20)
				_, _ = s.Put(context.Background(), key, strings.NewReader("x"))
				_ = s.Delete(context.Background(), key)
			}
		}(g)
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if _, err := s.List(context.Background(), ""); err != nil {
			t.Errorf("List failed while objects changed: %v", err)
			break
		}
	}
	close(stop)
	wg.Wait()
}

// Finding 5: a listing must never return a key that the store itself refuses.
func TestListReturnsOnlyKeysThatAreValid(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "good/one", "x")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(s.Root(), filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(tempPrefix+"dir/inside", "x") // a folder with the reserved prefix
	write(`odd\name`, "x")              // a backslash is not a legal key character
	infos, err := s.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range infos {
		if ValidKey(i.Key) != nil {
			t.Errorf("List returned %q, which ValidKey refuses", i.Key)
		}
		if _, err := s.Stat(context.Background(), i.Key); err != nil {
			t.Errorf("List returned %q but Stat on it says %v", i.Key, err)
		}
	}
}

// Finding 6: Get and Stat call a link to a folder "not an object", so Delete
// must not quietly succeed on it.
func TestDeleteOfALinkToAFolderIsNotAnObjectEither(t *testing.T) {
	s := newLocal(t)
	mustPut(t, s, "real/x", "x")
	if err := os.Symlink(filepath.Join(s.Root(), "real"), filepath.Join(s.Root(), "alias")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	if err := s.Delete(context.Background(), "alias"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete(link to a folder) = %v, want ErrNotFound", err)
	}
	if _, err := os.Lstat(filepath.Join(s.Root(), "alias")); err != nil {
		t.Errorf("the link was removed anyway: %v", err)
	}
}

// Not a finding but what the review noticed was untested: Put over a link
// replaces the link and never writes through it, even a link leading out.
func TestPutOverALinkReplacesTheLinkAndNeverWritesThroughIt(t *testing.T) {
	s := newLocal(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("not yours"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(s.Root(), "leak")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	mustPut(t, s, "leak", "mine")
	if b, _ := os.ReadFile(secret); string(b) != "not yours" {
		t.Errorf("a Put wrote through a link to a file outside: %q", b)
	}
	if got := mustRead(t, s, "leak"); got != "mine" {
		t.Errorf("leak = %q", got)
	}
}

// A permission failure on read must not name the path either.
func TestReadFailuresDoNotRevealThePathOnDisk(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: permission errors cannot be provoked")
	}
	s := newLocal(t)
	mustPut(t, s, "locked", "x")
	p := filepath.Join(s.Root(), "locked")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o600) })

	_, _, err := s.Get(context.Background(), "locked")
	if err == nil {
		t.Fatal("expected an error opening an unreadable object")
	}
	if strings.Contains(err.Error(), s.Root()) {
		t.Errorf("error reveals the path on disk: %v", err)
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("the cause was lost: %v", err)
	}
}

// Folders left empty by a crash are debris, not objects, and must not block a
// legal key.
func TestPutClearsEmptyFolderDebris(t *testing.T) {
	s := newLocal(t)
	if err := os.MkdirAll(filepath.Join(s.Root(), "e", "f", "g"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(context.Background(), "e", strings.NewReader("object")); err != nil {
		t.Fatalf("Put over empty folders: %v", err)
	}
	if got := mustRead(t, s, "e"); got != "object" {
		t.Errorf("e = %q", got)
	}
}

// Put makes the folders it needs and Delete prunes the ones it empties. Done
// together on one folder, neither may fail: a Put that finds its folder just
// pruned makes it again.
func TestPutAndDeleteInOneFolderRaceCleanly(t *testing.T) {
	s := newLocal(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for g := 0; g < 3; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = s.Delete(context.Background(), "deep/er/folder/k")
				}
			}
		}()
	}
	var puts sync.WaitGroup
	for g := 0; g < 3; g++ {
		puts.Add(1)
		go func(g int) {
			defer puts.Done()
			for i := 0; i < 300; i++ {
				if _, err := s.Put(context.Background(), "deep/er/folder/k", strings.NewReader(fmt.Sprint(g, i))); err != nil {
					t.Errorf("Put failed while a Delete was pruning its folder: %v", err)
					return
				}
			}
		}(g)
	}
	puts.Wait()
	close(stop)
	wg.Wait()
}
