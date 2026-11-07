package server

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/speech-coder/xkl-workshop/api/annotation"
)

// A schema is edited here, as the lane's properties are (W85, design 13 §7): the change is made to the schema's file. A shipped
// schema is part of the program and is never written: the first edit makes a copy of it in the user's schemas folder, which is
// then the schema (a file of the user's with the shipped one's id replaces it), and says so. The edit is made to the file's text
// and keeps its comments (annotation.ApplyEdit), is refused if the file is not as the page last read it (the hash), and is
// written whole or not at all.

type schemaEditRequest struct {
	annotation.Edit
	// BaseHash is the hash of the file the page read, which the edit is made on; none says "whatever it is now".
	BaseHash string `json:"base_hash"`
}

func (s *Server) editSchema(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil {
		writeError(w, http.StatusForbidden, "schemas are not edited here", "schemas are edited by the desktop application")
		return
	}
	if s.schemasDir == "" {
		writeError(w, http.StatusInternalServerError, "there is no folder for your schemas", "the application was started without one")
		return
	}
	var req schemaEditRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxCreateBody), &req, json.RejectUnknownMembers(true)); err != nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON value with op, lane and what the op needs", err.Error())
		return
	}
	// one edit at a time: the hash check, the change and the write are one step, so two that arrive together cannot both
	// pass the check and the second write over the first
	s.schemaEdit.Lock()
	defer s.schemaEdit.Unlock()
	list, _ := s.availableSchemas()
	var cur *annotation.Available
	for i := range list {
		if id := r.PathValue("id"); list[i].Schema.ShortName == id || *list[i].Schema.ID == id {
			cur = &list[i]
			break
		}
	}
	if cur == nil {
		writeError(w, http.StatusNotFound, "no such schema", "name one of GET /api/annotation-schemas by its short_name or id")
		return
	}
	if req.BaseHash != "" && req.BaseHash != cur.Hash {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the schema file was changed since it was read",
			"detail": "it was changed by another program, or by hand: reload it, and make the change again", "current_hash": cur.Hash})
		return
	}
	next, err := annotation.ApplyEdit(cur.Text, req.Edit)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "the schema was not changed", err.Error())
		return
	}
	target := cur.Path
	copied := cur.Source == "shipped"
	if copied {
		// a shipped schema is copied before it is changed: if that name is taken by another file of the user's, it is not
		// written over
		target = filepath.Join(s.schemasDir, cur.File)
		if _, err := os.Stat(target); err == nil {
			writeError(w, http.StatusConflict, "a file of that name is in your schemas folder", target+" cannot be used as this schema (it has another id, or it is not a valid schema file): move it, or fix it")
			return
		}
	}
	if err := writeFileAtomic(target, next); err != nil {
		writeError(w, http.StatusInternalServerError, "the schema was not written", err.Error())
		return
	}
	after, _ := s.availableSchemas()
	for _, a := range after {
		if *a.Schema.ID == *cur.Schema.ID {
			writeJSON(w, http.StatusOK, map[string]any{"schema": schemaOf(a), "copied": copied, "path": target})
			return
		}
	}
	writeError(w, http.StatusInternalServerError, "the schema was written but cannot be read back", fmt.Sprint(errors.New(target)))
}

// writeFileAtomic writes the file whole or not at all: to a temporary file beside it, flushed, then renamed over it.
func writeFileAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-schema-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
