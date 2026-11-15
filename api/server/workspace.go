package server

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/speech-coder/xkl-workshop/api/workspace"
)

// The page's workspace (design 15, §5.4): the views it had open, kept as a snapshot and given back at the next start. One reading and
// one replacement; the page decides what to put in it and when, and when a recording in it has gone. Kept only where the server was
// given a folder for it (the desktop's, and a development configuration's): elsewhere the reading says there is none and the
// replacement is refused, and the page then goes on without.

type workspaceReply struct {
	// Enabled says whether anything is kept here at all.
	Enabled   bool                `json:"enabled"`
	Workspace *workspace.Snapshot `json:"workspace"`
}

func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request) {
	if s.workspaces == nil {
		writeJSON(w, http.StatusOK, workspaceReply{})
		return
	}
	snap, err := s.workspaces.Current()
	if err != nil {
		// a workspace that cannot be read is not the page's to wait on: it starts without, and the next save replaces it
		writeError(w, http.StatusInternalServerError, "the workspace could not be read", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, workspaceReply{Enabled: true, Workspace: snap})
}

func (s *Server) putWorkspace(w http.ResponseWriter, r *http.Request) {
	if s.workspaces == nil {
		writeError(w, http.StatusNotImplemented, "no workspace is kept here", "the application was started without a folder for it")
		return
	}
	// a page of another site can send a text/plain body without being asked first; the desktop guard refuses it too
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "send application/json", "")
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, workspace.MaxBytes+1))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "the workspace is too large", "")
			return
		}
		writeError(w, http.StatusBadRequest, "the workspace could not be read", err.Error())
		return
	}
	snap, err := workspace.Decode(b)
	if err != nil {
		writeError(w, http.StatusBadRequest, "that is not a workspace", err.Error())
		return
	}
	if err := s.workspaces.Save(snap); err != nil {
		writeError(w, http.StatusInternalServerError, "the workspace could not be kept", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
