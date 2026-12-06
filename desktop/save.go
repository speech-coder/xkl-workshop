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

// maxSave is the largest file the page may hand over: an export of every view is some megabytes at most.
const maxSave = 64 << 20

// saveHandler takes a file from the page and puts it where the person says. The window's web view starts no download from a link, so the
// page (ui/src/lib/export/save.ts) posts the bytes here instead: `choose` is the operating system's own Save dialog (in a check, a fixed
// folder), given the suggested name, and answers the path chosen, or "" if the person cancelled.
//
// What the page names is a suggestion and nothing more: only its last path element is used, so it cannot name a place.
func saveHandler(choose func(name string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(strings.ReplaceAll(r.URL.Query().Get("name"), "\\", "/"))
		if name == "." || name == ".." || name == "/" || name == "" {
			http.Error(w, "a file name is needed", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSave))
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				http.Error(w, "the file is too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "the file could not be read", http.StatusBadRequest)
			return
		}
		path, err := choose(name)
		if err != nil {
			http.Error(w, "the Save dialog failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if path == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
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
