package server

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"path"
	"path/filepath"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/object"
)

// The lanes of an annotation are changed here (design 13 §7): added, moved, renamed, deleted. Each is stored at once as the
// annotation's next revision, so the lanes as they were are in its history. A save of what is IN the lanes names them by
// their place, so these changes are made with nothing unsaved in the annotation: the page asks to save or discard first.

type laneRequest struct {
	Source       string `json:"source"`
	BaseRevision int64  `json:"base_revision"`
	// Op is "add", "move", "rename" or "delete".
	Op   string `json:"op"`
	Name string `json:"name"`
	// add: Kind ("interval" or "point"), Before (the lane it goes before; none is the end), Role and Modifies.
	Kind     string `json:"kind"`
	Before   string `json:"before"`
	Role     string `json:"role"`
	Modifies string `json:"modifies"`
	// move: To is the place the lane is to have, 0 first.
	To *int `json:"to"`
	// rename: NewName.
	NewName string `json:"new_name"`
}

func (s *Server) changeLanes(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil {
		writeError(w, http.StatusForbidden, "lanes are not changed here",
			"lanes are changed by the desktop application; the hosted corpus is shared and read-only")
		return
	}
	wav, err := s.corpus.Resolve(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}
	var req laneRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxCreateBody), &req, json.RejectUnknownMembers(true)); err != nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON value with source, base_revision, op and what the op needs", err.Error())
		return
	}
	ds, err := s.docStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot open the annotations", err.Error())
		return
	}
	relPath, err := filepath.Rel(s.corpus.Root(), wav)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot place the recording", err.Error())
		return
	}
	keys, err := ds.Variants(r.Context(), filepath.ToSlash(relPath))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot list the annotations", err.Error())
		return
	}
	key := ""
	for _, k := range keys {
		if path.Base(k) == req.Source {
			key = k
		}
	}
	if key == "" {
		writeError(w, http.StatusNotFound, "no such annotation", "source must be one the item lists, and stored")
		return
	}
	head, err := ds.Get(r.Context(), key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot read the annotation", err.Error())
		return
	}
	if head.Rev != req.BaseRevision {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the annotation was changed since it was read",
			"detail": fmt.Sprintf("it is at revision %d, the change was made on %d", head.Rev, req.BaseRevision), "current_revision": head.Rev})
		return
	}
	next := head.Doc.Clone()
	var opErr error
	switch req.Op {
	case "add":
		opErr = next.AddLane(document.NewLane{Name: req.Name, Kind: req.Kind, Role: req.Role, Modifies: req.Modifies}, req.Before)
	case "move":
		if req.To == nil {
			opErr = errors.New("move needs the place to move the lane to (to)")
		} else {
			opErr = next.MoveLane(req.Name, *req.To)
		}
	case "rename":
		opErr = next.RenameLane(req.Name, req.NewName)
	case "delete":
		opErr = next.DeleteLane(req.Name)
	default:
		writeError(w, http.StatusBadRequest, "no such operation", fmt.Sprintf("op is add, move, rename or delete, not %q", req.Op))
		return
	}
	if opErr != nil {
		writeError(w, http.StatusUnprocessableEntity, "the lanes were not changed", opErr.Error())
		return
	}
	res, err := ds.Write(r.Context(), key, next, head.Rev, local, localClient)
	var ce *object.ConflictError
	var ck *document.CheckError
	switch {
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the annotation was changed since it was read", "detail": ce.Error(), "current_revision": ce.Current})
	case errors.As(err, &ck), errors.Is(err, object.ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, "the lanes were not changed", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "the lanes were not changed", err.Error())
	default:
		var lanes []string
		for _, t := range next.Tiers {
			lanes = append(lanes, t.Name)
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": req.Source, "revision": res.Rev, "lanes": lanes})
	}
}
