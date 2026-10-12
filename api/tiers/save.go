package tiers

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Mode says where an edited TextGrid goes.
type Mode string

const (
	// Replace writes over the file, after keeping the original beside it as <file>.bak. An existing .bak is
	// never overwritten: it is the first original, and a later save must not replace it with an edit.
	Replace Mode = "replace"
	// Copy writes <name>_edited.<ext> beside the file and leaves the original alone. A file that is already
	// an _edited copy is written in place, not copied to _edited_edited: it is the working copy.
	Copy Mode = "copy"
)

// EditedSuffix is what Copy adds to the name, before the extension.
const EditedSuffix = "_edited"

// Saved says what Save did.
type Saved struct {
	Path   string `json:"path"`             // the file written
	Backup string `json:"backup,omitempty"` // the .bak made, if one was
	Kept   string `json:"kept,omitempty"`   // an existing .bak that was left as it was
}

// CopyName is the file Copy writes for path.
func CopyName(path string) string {
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	if strings.HasSuffix(stem, EditedSuffix) {
		return path
	}
	return stem + EditedSuffix + ext
}

// Save applies edits to the TextGrid at path and writes the result as mode says. The file is changed only
// if Patch accepts the edits; it is written to a temporary file in the same folder, flushed, and renamed
// over the target, so a crash leaves the old file or the new one, never half of one. The new file has the
// original's permissions.
func Save(path string, edits []Edit, mode Mode) (Saved, error) {
	if mode != Replace && mode != Copy {
		return Saved{}, fmt.Errorf("mode %q: it is %q or %q", mode, Replace, Copy)
	}
	if len(edits) == 0 {
		return Saved{}, errors.New("there is nothing to save")
	}
	info, err := os.Stat(path)
	if err != nil {
		return Saved{}, err
	}
	if !info.Mode().IsRegular() {
		return Saved{}, fmt.Errorf("%s is not a regular file", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Saved{}, err
	}
	out, err := Patch(raw, edits)
	if err != nil {
		return Saved{}, err
	}

	var res Saved
	target := path
	switch mode {
	case Copy:
		target = CopyName(path)
	case Replace:
		bak := path + ".bak"
		switch err := writeNew(bak, raw, info.Mode().Perm()); {
		case err == nil:
			res.Backup = bak
		case errors.Is(err, fs.ErrExist):
			res.Kept = bak
		default:
			return Saved{}, fmt.Errorf("could not keep the original as %s, so nothing was changed: %w", bak, err)
		}
	}
	if err := writeAtomic(target, out, info.Mode().Perm()); err != nil {
		return Saved{}, err
	}
	res.Path = target
	return res, nil
}

// writeNew creates path and fails if it exists.
func writeNew(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// writeAtomic replaces path with data through a temporary file beside it.
func writeAtomic(path string, data []byte, perm os.FileMode) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = io.Copy(tmp, strings.NewReader(string(data))); err != nil {
		return err
	}
	if err = tmp.Chmod(perm); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
