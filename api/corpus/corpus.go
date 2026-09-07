// Package corpus reads a corpus directory.
//
// W10: a corpus is a folder of files, following the convention every
// linguistic corpus already uses - same basename, different extension.
// Authored files sit beside the waveform; derived analysis is content-addressed
// under .xkl/ and is disposable.
//
//	corpus/italian-vowels/
//	  utt001.wav          audio                       authored
//	  utt001.tiers.json   annotation tiers (W8)       authored
//	  utt001.meta.yaml    speaker, licence, consent   authored
//	  .xkl/blobs/<hash>.arrow                         derived
package corpus

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Item is one waveform and whatever sits beside it.
type Item struct {
	ID        string `json:"id"`   // path relative to the root, without extension
	Path      string `json:"path"` // absolute, for the DSP service
	SizeBytes int64  `json:"size_bytes"`
	HasTiers  bool   `json:"has_tiers"`
	HasMeta   bool   `json:"has_meta"`
}

type Corpus struct {
	root string
}

func Open(root string) (*Corpus, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve corpus root: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("corpus root %s: %w", abs, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("corpus root %s is not a directory", abs)
	}
	return &Corpus{root: abs}, nil
}

func (c *Corpus) Root() string { return c.root }

// List walks the corpus. Derived data under .xkl/ is skipped: it is a cache,
// not content.
func (c *Corpus) List() ([]Item, error) {
	var items []Item
	err := filepath.WalkDir(c.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".xkl" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".wav") {
			return nil
		}
		rel, err := filepath.Rel(c.root, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		id := strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel))
		base := strings.TrimSuffix(path, filepath.Ext(path))
		items = append(items, Item{
			ID:        id,
			Path:      path,
			SizeBytes: info.Size(),
			// Either the native sidecar or a Praat TextGrid. A corpus of
			// real material arrives with TextGrids and no tiers.json, and
			// reporting has_tiers false for it would be answering a question
			// about our file naming rather than about the annotations.
			HasTiers: exists(base+".tiers.json") || hasTextGrid(base),
			HasMeta:  exists(base + ".meta.yaml"),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk corpus: %w", err)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func hasTextGrid(base string) bool {
	// <base>*.TextGrid: the corpus names annotation levels by suffix, so one
	// waveform commonly has several.
	matches, err := filepath.Glob(base + "*.TextGrid")
	return err == nil && len(matches) > 0
}

// Resolve turns an item id back into a path, refusing anything that escapes
// the corpus root.
//
// The check is on the RESOLVED path, not on the id. Rejecting ".." in the
// input catches the obvious attempt and misses symlinks, encodings and
// absolute paths; comparing the cleaned result against the root catches all of
// them, because it asks the question that actually matters - where does this
// end up?
func (c *Corpus) Resolve(id string) (string, error) {
	if id == "" {
		return "", fmt.Errorf("empty id")
	}
	candidate := filepath.Join(c.root, filepath.FromSlash(id)+".wav")
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("no such item %q: %w", id, err)
	}
	rel, err := filepath.Rel(c.root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("item %q resolves outside the corpus", id)
	}
	return resolved, nil
}

// Sha256 of a file, for cache keys and provenance.
func Sha256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
