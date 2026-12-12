package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// maxSave is the largest file the page may hand over: an export of every view is some megabytes, a take (design 20) is at most 60 minutes of
// 16-bit audio, which at 96 kHz is about 690 MB. It is a variable so that a test can lower it.
var maxSave int64 = 1 << 30

// saveHandler takes a file from the page and puts it where the person says. The window's web view starts no download from a link, so the
// page (ui/src/lib/export/save.ts) posts the bytes here instead: `choose` is the operating system's own Save dialog (in a check, a fixed
// folder), given the suggested name and folder ("" for the system's choice), and answers the path chosen, or "" if the person cancelled.
//
// The page may also name a folder (`dir`) for the dialog to start in: it is used only if it is a folder that is there.
//
// What the page names is a suggestion and nothing more: only its last path element is used, so it cannot name a place.
func saveHandler(choose func(name, dir string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-XKL-Shell", "1") // the page tells a failure of the shell's from a server that has no shell (ui/src/lib/export/save.ts)
		name := filepath.Base(strings.ReplaceAll(r.URL.Query().Get("name"), "\\", "/"))
		if name == "." || name == ".." || name == "/" || name == "" {
			http.Error(w, "a file name is needed", http.StatusBadRequest)
			return
		}
		// the file arrives into a temporary file, not into memory: a take is hundreds of megabytes
		tmp, err := os.CreateTemp("", "xkl-save-*")
		if err != nil {
			http.Error(w, "the file could not be received: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()
		readErr, writeErr := receive(tmp, http.MaxBytesReader(w, r.Body, maxSave))
		if writeErr != nil {
			http.Error(w, "the file could not be stored: "+writeErr.Error(), http.StatusInternalServerError)
			return
		}
		if readErr != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](readErr); ok {
				http.Error(w, "the file is too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "the file could not be read", http.StatusBadRequest)
			return
		}
		dir := r.URL.Query().Get("dir")
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			dir = ""
		}
		path, err := choose(name, dir)
		if err != nil {
			http.Error(w, "the Save dialog failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if path == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := copyTo(tmp, path); err != nil {
			http.Error(w, "the file could not be written: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"saved": path})
	}
}

// folderHandler lets the person choose a folder in the operating system's own dialog, for a source (design 20, §3.1a): `choose` is that
// dialog (in a check, a fixed folder) and answers the path chosen, or "" if the person cancelled. The page then hands the path to the API
// (POST /api/sources), which is what checks that it is a folder.
func folderHandler(choose func() (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		path, err := choose()
		if err != nil {
			http.Error(w, "the folder dialog failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if path == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"folder": path})
	}
}

// receive copies the page's body into dst and says which side failed: the body (the page's: it broke off, or was too large) or dst (ours: the
// temporary folder is full).
func receive(dst io.Writer, body io.Reader) (readErr, writeErr error) {
	w := &writeWatch{w: dst}
	_, err := io.Copy(w, body)
	if w.err != nil {
		return nil, w.err
	}
	return err, nil
}

type writeWatch struct {
	w   io.Writer
	err error
}

func (c *writeWatch) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if err != nil {
		c.err = err
	}
	return n, err
}

// copyTo writes all of src to path. It goes to a file beside it first and takes the place of the old one only when it is whole, so a copy that
// fails half way (the disk is full, a drive is pulled) leaves what was there.
func copyTo(src io.ReadSeeker, path string) error {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-save-*")
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := io.Copy(tmp, src); err != nil {
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	done = true
	return nil
}
