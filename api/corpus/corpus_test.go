package corpus

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newCorpus(t *testing.T) (*Corpus, string) {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "utt001.wav"), "fake audio")
	mustWrite(t, filepath.Join(root, "utt001.tiers.json"), "{}")
	mustWrite(t, filepath.Join(root, "utt002.wav"), "fake audio")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "sub", "utt003.wav"), "fake audio")

	// Derived data must be skipped: .xkl is a cache, not content.
	if err := os.MkdirAll(filepath.Join(root, ".xkl", "blobs"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, ".xkl", "blobs", "cached.wav"), "not content")

	c, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return c, root
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListFindsWaveformsAndSidecars(t *testing.T) {
	c, _ := newCorpus(t)
	items, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]Item, len(items))
	for _, it := range items {
		got[it.ID] = it
	}

	for _, want := range []string{"utt001", "utt002", "sub/utt003"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing item %q; got %v", want, keys(got))
		}
	}
	if _, ok := got[".xkl/blobs/cached"]; ok {
		t.Error("derived data under .xkl was listed as corpus content")
	}
	// W10: the sidecar sits beside the waveform, same basename.
	if !got["utt001"].HasTiers {
		t.Error("utt001.tiers.json was not noticed")
	}
	if got["utt002"].HasTiers {
		t.Error("utt002 reported tiers it does not have")
	}
}

// The security-relevant one. The check is on the RESOLVED path rather than on
// the id, because rejecting ".." in the input catches the obvious attempt and
// misses symlinks, encodings and absolute paths.
func TestResolveRefusesEscapes(t *testing.T) {
	c, root := newCorpus(t)

	outside := filepath.Join(filepath.Dir(root), "outside.wav")
	mustWrite(t, outside, "not in the corpus")
	t.Cleanup(func() { _ = os.Remove(outside) })

	for _, id := range []string{
		"../outside",
		"../../etc/passwd",
		"sub/../../outside",
		"/etc/passwd",
		"",
	} {
		t.Run(id, func(t *testing.T) {
			if got, err := c.Resolve(id); err == nil {
				t.Errorf("resolved %q to %q; want refusal", id, got)
			}
		})
	}
}

func TestResolveRefusesASymlinkOutOfTheCorpus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privilege on Windows")
	}
	c, root := newCorpus(t)

	secret := filepath.Join(filepath.Dir(root), "secret.wav")
	mustWrite(t, secret, "not in the corpus")
	t.Cleanup(func() { _ = os.Remove(secret) })

	// A name that is entirely innocent, pointing somewhere it should not.
	// This is why the check follows symlinks before comparing.
	if err := os.Symlink(secret, filepath.Join(root, "innocent.wav")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	if got, err := c.Resolve("innocent"); err == nil {
		t.Errorf("followed a symlink out of the corpus to %q", got)
	}
}

func TestResolveAcceptsRealItems(t *testing.T) {
	c, root := newCorpus(t)
	for _, id := range []string{"utt001", "sub/utt003"} {
		got, err := c.Resolve(id)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", id, err)
		}
		if !strings.HasPrefix(got, root) {
			t.Errorf("Resolve(%q) = %q, outside root %q", id, got, root)
		}
	}
}

func keys(m map[string]Item) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestAnAnnotationIsADocumentOfAnyVariantOrATextGridThatIsTheRecordings(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"doc.wav", "doc.lamit.annot.json", "grid.wav", "grid_LEXI.TextGrid", "bare.wav", "v1.wav", "v10_LEXI.TextGrid", "other.wav", "other.x.json"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, it := range items {
		got[it.ID] = it.HasTiers
	}
	want := map[string]bool{"doc": true, "grid": true, "bare": false, "v1": false, "other": false}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: has_tiers %v, want %v", id, got[id], w)
		}
	}
}

func TestADottedRecordingsDocumentIsNotItsNeighbours(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"speaker.wav", "speaker.1.wav", "speaker.1.default.annot.json", "we[ird.wav", "we[ird.lamit.annot.json"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := Open(root)
	items, _ := c.List()
	got := map[string]bool{}
	for _, it := range items {
		got[it.ID] = it.HasTiers
	}
	if got["speaker"] || !got["speaker.1"] || !got["we[ird"] {
		t.Errorf("has_tiers: %v", got)
	}
}

// A corpus is often reached through a link: macOS puts temporary folders under /var, a link to
// /private/var. What Resolve gives back stays under the root as it was named.
func TestResolveWorksWhenTheRootIsReachedThroughASymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privilege on Windows")
	}
	_, root := newCorpus(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(root), link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	named := filepath.Join(link, filepath.Base(root))
	c, err := Open(named)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"utt001", "sub/utt003"} {
		got, err := c.Resolve(id)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", id, err)
		}
		if want := filepath.Join(named, filepath.FromSlash(id)+".wav"); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", id, got, want)
		}
	}
}
