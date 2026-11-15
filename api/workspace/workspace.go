// Package workspace keeps the desktop's workspace: the views the page had open, as a snapshot (design 15, §5.4).
//
// A workspace is one JSON file in a folder of its own in the user's data folder, `<name>.json`, separate from any corpus: nothing of
// it is written beside a recording. It has no history and no revision. Each save replaces the file with the last state of the
// application, by writing a temporary file and renaming it, so a crash cannot leave half a workspace. `.current` names the workspace
// the application opens at its start.
//
// The store reads a snapshot to judge it and says what is wrong; it does not look inside a recording's name (a recording that has
// gone is the page's to say). W76: encoding/json/v2.
package workspace

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Format names the document, so a reader can tell what it is looking at.
const Format = "xkl.workspace/1"

// Limits, so a typo or a runaway page is not a file: the page offers twelve views, and a snapshot is a few hundred bytes each.
const (
	MaxCards     = 12
	MaxNameRunes = 80
	MaxNameBytes = 200
	MaxText      = 1024
	MaxBytes     = 256 << 10
	currentFile  = ".current"
)

// Card is one view: the recording it shows (the name relative to the corpus folder, with no content hash), the annotation level
// that is looked at (its file), its display state, and its tracks (the choice belongs to the view, not the recording).
type Card struct {
	Recording string `json:"recording"`
	// Level is the annotation's file name; empty for the one the page would choose.
	Level string `json:"level,omitempty"`
	// Cursor is the cursor's sample, none when there is no cursor yet.
	Cursor *int64 `json:"cursor,omitzero"`
	// ViewStart is the sample at the left edge, and SamplesPerPixel the zoom (0: the whole recording).
	ViewStart       int64   `json:"view_start"`
	SamplesPerPixel float64 `json:"samples_per_pixel"`
	// Tracks are the names of the tracks shown (the page knows them).
	Tracks []string `json:"tracks"`
}

// Snapshot is a workspace.
type Snapshot struct {
	Format string `json:"format"`
	Name   string `json:"name"`
	// Columns is the layout: "auto", or "1" to "4".
	Columns string `json:"columns"`
	// Active is the card the keyboard acts on.
	Active int    `json:"active"`
	Cards  []Card `json:"cards"`
}

// ValidName says why a name cannot be a workspace's, or "" when it can: it is the file's name.
func ValidName(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "a workspace needs a name"
	case name != strings.TrimSpace(name):
		return "a name does not begin or end with a space"
	case utf8.RuneCountInString(name) > MaxNameRunes:
		return fmt.Sprintf("a name is at most %d characters", MaxNameRunes)
	case len(name) > MaxNameBytes:
		return fmt.Sprintf("a name is at most %d bytes (the file name is that, and a file system takes about 255)", MaxNameBytes)
	case strings.HasSuffix(name, "."):
		return "a name does not end with a dot"
	case windowsReserved(name):
		return fmt.Sprintf("%q is a name Windows keeps for a device", name)
	case !utf8.ValidString(name):
		return "a name is text"
	case strings.HasPrefix(name, "."):
		return "a name does not begin with a dot"
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return fmt.Sprintf("a name has no %q in it", r)
		}
	}
	return ""
}

// windowsReserved: CON, PRN, AUX, NUL, COM1-9 and LPT1-9, with or without an extension, in any case: names Windows opens as
// devices, so that a file made of one is not a file there. The desktop is Linux so far; a name that is kept is kept for the next system.
func windowsReserved(name string) bool {
	stem := strings.ToUpper(strings.TrimRight(strings.SplitN(name, ".", 2)[0], " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9'
}

// Check says why a snapshot cannot be kept, or "" when it can.
func (s Snapshot) Check() string {
	if s.Format != Format {
		return fmt.Sprintf("the format is %q, not %q", s.Format, Format)
	}
	if why := ValidName(s.Name); why != "" {
		return why
	}
	switch s.Columns {
	case "auto", "1", "2", "3", "4":
	default:
		return fmt.Sprintf("columns is %q, not auto or 1 to 4", s.Columns)
	}
	if len(s.Cards) > MaxCards {
		return fmt.Sprintf("%d views: at most %d", len(s.Cards), MaxCards)
	}
	if len(s.Cards) > 0 && (s.Active < 0 || s.Active >= len(s.Cards)) {
		return fmt.Sprintf("the active view is %d of %d", s.Active, len(s.Cards))
	}
	for i, c := range s.Cards {
		if len(c.Recording) > MaxText || len(c.Level) > MaxText {
			return fmt.Sprintf("view %d: a name is longer than %d bytes", i+1, MaxText)
		}
		if !utf8.ValidString(c.Recording) || !utf8.ValidString(c.Level) {
			return fmt.Sprintf("view %d: a name is not text", i+1)
		}
		if c.Cursor != nil && *c.Cursor < 0 || c.ViewStart < 0 || c.SamplesPerPixel < 0 || c.SamplesPerPixel != c.SamplesPerPixel {
			return fmt.Sprintf("view %d: a negative position or zoom", i+1)
		}
		if len(c.Tracks) > 32 {
			return fmt.Sprintf("view %d: %d tracks", i+1, len(c.Tracks))
		}
		for _, t := range c.Tracks {
			if t == "" || len(t) > 64 || !utf8.ValidString(t) {
				return fmt.Sprintf("view %d: a track name that is not one", i+1)
			}
		}
	}
	return ""
}

// Store is the folder.
type Store struct{ dir string }

// Open names the folder; it is made when the first workspace is written.
func Open(dir string) *Store { return &Store{dir: dir} }

// Dir is the folder.
func (st *Store) Dir() string { return st.dir }

func (st *Store) path(name string) string { return filepath.Join(st.dir, name+".json") }

// Decode reads a snapshot from a request or a file: strict (a member nobody knows is an error, as in the settings file), and the
// whole of the input is the value.
func Decode(b []byte) (Snapshot, error) {
	var s Snapshot
	if err := json.UnmarshalRead(bytes.NewReader(b), &s, json.RejectUnknownMembers(true)); err != nil {
		return Snapshot{}, err
	}
	if why := s.Check(); why != "" {
		return Snapshot{}, errors.New(why)
	}
	return s, nil
}

// Current is the workspace the application opens: the one `.current` names. None (no folder yet, no pointer, a pointer to a file
// that is gone) is nil with no error; a file that is there and cannot be read is an error that says which.
func (st *Store) Current() (*Snapshot, error) {
	b, err := os.ReadFile(filepath.Join(st.dir, currentFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(string(b))
	if why := ValidName(name); why != "" {
		return nil, fmt.Errorf("%s names a workspace that cannot be one: %s", currentFile, why)
	}
	return st.Load(name)
}

// Load reads one workspace; nil with no error when there is none of that name.
func (st *Store) Load(name string) (*Snapshot, error) {
	if why := ValidName(name); why != "" {
		return nil, errors.New(why)
	}
	b, err := os.ReadFile(st.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := Decode(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", st.path(name), err)
	}
	return &s, nil
}

// Save replaces the workspace of that snapshot's name with it, and makes it the current one. The file is written whole to a
// temporary file in the same folder and renamed over the old, and is the person's alone (mode 0600).
func (st *Store) Save(s Snapshot) error {
	if why := s.Check(); why != "" {
		return errors.New(why)
	}
	b, err := json.Marshal(s, json.Deterministic(true))
	if err != nil {
		return err
	}
	if len(b) > MaxBytes {
		return fmt.Errorf("the workspace is %d bytes: at most %d", len(b), MaxBytes)
	}
	if err := os.MkdirAll(st.dir, 0o700); err != nil {
		return err
	}
	if err := writeAtomic(st.path(s.Name), append(b, '\n')); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(st.dir, currentFile), []byte(s.Name+"\n"))
}

func writeAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-workspace-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(b)
	if werr == nil {
		werr = tmp.Sync()
	}
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(name)
		return errors.Join(werr, cerr)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
