package server

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/annotation"
	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/settings"
	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

// A recording with no annotation gets one from a schema: the lanes the person picks, in the schema's order, over the whole
// recording (design 13). The program names no schema and no corpus here: what an annotation can be is what the schemas
// that ship say.

type schemaLane struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Role        string `json:"role,omitzero"`
	Modifies    string `json:"modifies,omitzero"`
	Description string `json:"description,omitzero"`
}

type schemaNest struct {
	Parent string `json:"parent"`
	Child  string `json:"child"`
}

type schemaContain struct {
	Child  string `json:"child"`
	Parent string `json:"parent"`
}

type schemaOut struct {
	// Source is "shipped" or "user"; Path is the user's file; Hash is what an edit says it was made on.
	Source string `json:"source"`
	Path   string `json:"path,omitzero"`
	Hash   string `json:"hash"`
	// Nests, Siblings and Contain are what the schema's own file says of how its lanes relate (the plain forms: a rule that goes
	// by labels is not here), for the lane's properties.
	Nests       []schemaNest    `json:"nests"`
	Siblings    [][]string      `json:"siblings"`
	Contain     []schemaContain `json:"contain"`
	ID          string          `json:"id"`
	Revision    int             `json:"revision"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitzero"`
	ShortName   string          `json:"short_name"`
	ExportTag   string          `json:"export_tag,omitzero"`
	Lanes       []schemaLane    `json:"lanes"`
	// Mentioned is every name the file gives a lane exactly, in its lanes or any rule (the places a rename is followed into).
	Mentioned []string `json:"mentioned"`
}

func schemaOf(a annotation.Available) schemaOut {
	s := a.Schema
	o := schemaOut{Source: a.Source, Path: a.Path, Hash: a.Hash, Nests: []schemaNest{}, Siblings: [][]string{}, Contain: []schemaContain{},
		ID: *s.ID, Name: s.Name, Description: s.Description, ShortName: s.ShortName, ExportTag: s.ExportTag, Lanes: []schemaLane{}}
	for _, n := range s.Nests {
		o.Nests = append(o.Nests, schemaNest{n.Parent, n.Child})
	}
	for _, g := range s.Siblings {
		o.Siblings = append(o.Siblings, append([]string(nil), g...))
	}
	for _, c := range s.Contain {
		if c.ChildLabel == nil && c.SlackMs == nil { // the plain "lies inside"; a rule with a slack or a label pattern is the person's own
			o.Contain = append(o.Contain, schemaContain{c.Child, c.Parent})
		}
	}
	if s.Revision != nil {
		o.Revision = *s.Revision
	}
	seen := map[string]bool{}
	name := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			o.Mentioned = append(o.Mentioned, n)
		}
	}
	o.Mentioned = []string{}
	for _, l := range s.Lanes {
		name(l.Name)
		name(l.Modifies)
	}
	for _, n := range s.Nests {
		name(n.Parent)
		name(n.Child)
	}
	for _, g := range s.Siblings {
		for _, n := range g {
			name(n)
		}
	}
	for _, c := range s.Contain {
		name(c.Parent)
		name(c.Child)
	}
	for _, e := range s.EmptyMeans {
		name(e.Lane)
	}
	for _, l := range s.Lanes {
		o.Lanes = append(o.Lanes, schemaLane{l.Name, l.Kind, l.Role, l.Modifies, l.Description})
	}
	return o
}

// annotationSchemas lists the annotation schemas a new annotation can be made from.
func (s *Server) annotationSchemas(w http.ResponseWriter, r *http.Request) {
	list, problems := s.availableSchemas()
	if len(list) == 0 && len(problems) > 0 {
		writeError(w, http.StatusInternalServerError, "the schemas cannot be read", problems[0].Error())
		return
	}
	out := struct {
		Schemas []schemaOut `json:"schemas"`
		// Problems are the files of the user's schemas folder that could not be used, and why: said, not skipped in silence.
		Problems []string `json:"problems,omitzero"`
		// CanCreate says whether this server makes annotations: the desktop does, the hosted corpus (shared, read-only) does not.
		CanCreate bool `json:"can_create"`
	}{Schemas: []schemaOut{}, CanCreate: s.identity == nil}
	for _, a := range list {
		out.Schemas = append(out.Schemas, schemaOf(a))
	}
	for _, p := range problems {
		out.Problems = append(out.Problems, p.Error())
	}
	writeJSON(w, http.StatusOK, out)
}

// createRequest: which schema (its short name, or its id), which of its lanes (none named is all of them), and the
// variant it is saved as (the schema's short name if none is given). The annotator is the settings file's unless given.
type createRequest struct {
	Schema    string   `json:"schema"`
	Lanes     []string `json:"lanes"`
	Variant   string   `json:"variant"`
	Annotator string   `json:"annotator"`
	Language  string   `json:"language"`
}

const maxCreateBody = 1 << 20

// createAnnotation makes the annotation of a recording from a schema and stores it as `<recording>.<variant>.annot.json`.
// It never replaces one: a variant that exists is a conflict (409). Desktop only, as saving is: the hosted corpus is shared
// and read-only until who may edit what is decided.
func (s *Server) createAnnotation(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil {
		writeError(w, http.StatusForbidden, "annotations are not made here",
			"annotations are made by the desktop application; the hosted corpus is shared and read-only")
		return
	}
	src, wav, err := s.resolveRef(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}
	var req createRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxCreateBody), &req, json.RejectUnknownMembers(true)); err != nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON value with schema and, optionally, lanes, variant, annotator and language", err.Error())
		return
	}
	list, _ := s.availableSchemas()
	var sh *annotation.Available
	for i := range list {
		if sc := list[i].Schema; sc.ShortName == req.Schema || *sc.ID == req.Schema {
			sh = &list[i]
			break // ShippedSchemas refuses a list in which a name could mean two
		}
	}
	if sh == nil {
		writeError(w, http.StatusNotFound, "no such schema", "name one of GET /api/annotation-schemas by its short_name or id")
		return
	}
	lanes, err := sh.Schema.Pick(req.Lanes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "no such lane", err.Error())
		return
	}
	info, err := wavinfo.Read(wav)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "the recording's length is not known here",
			"its sample rate and length are read from a RIFF or RF64 header: "+err.Error())
		return
	}
	relPath, err := src.rel(wav)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot place the recording", err.Error())
		return
	}
	rel := filepath.ToSlash(relPath)
	variant := req.Variant
	if variant == "" {
		variant = sh.Schema.ShortName
	}
	key, err := document.Key(rel, variant)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad variant", err.Error())
		return
	}
	ds, err := src.docStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot open the annotations", err.Error())
		return
	}
	existing, err := ds.Variants(r.Context(), rel)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot list the annotations", err.Error())
		return
	}
	if slices.ContainsFunc(existing, func(k string) bool { return strings.EqualFold(k, key) }) { // on Windows and macOS a file called Lamit is the file called lamit
		writeError(w, http.StatusConflict, "that variant exists", path.Base(key)+" is already an annotation of this recording: give another variant")
		return
	}
	// A TextGrid of this recording that has not been imported yet would take this variant's name when it is: the
	// document made now would hide it, and nothing would say so. Open the recording first, or give another variant.
	found, err := legacyAnnotations(wav)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot scan for annotations", err.Error())
		return
	}
	for _, l := range found {
		if k, _ := document.Key(rel, l.label); k == key {
			what := "a TextGrid would be that variant"
			if l.set != nil {
				what = "label files would be that variant"
			}
			writeError(w, http.StatusConflict, what,
				l.name+" has not been opened yet and would be imported as that variant: open the recording first, or give another variant")
			return
		}
	}
	annotator := req.Annotator
	if annotator == "" {
		st, _ := settings.Load(s.settingsFile) // a settings file that is wrong gives the defaults; the page says why elsewhere
		annotator = st.Annotator
	}
	nl := make([]document.NewLane, len(lanes))
	for i, l := range lanes {
		nl[i] = document.NewLane{Name: l.Name, Kind: l.Kind, Role: l.Role, Modifies: l.Modifies}
	}
	doc, err := document.New(
		document.Recording{Name: strings.TrimSuffix(path.Base(rel), path.Ext(rel)), SampleRate: info.SampleRate, TotalSamples: info.Frames},
		nl,
		document.NewOptions{
			Schema:    &document.SchemaRef{ID: *sh.Schema.ID, Revision: int64(*sh.Schema.Revision)},
			Variant:   variant,
			Primary:   len(existing) == 0, // the first annotation of a recording is the one shown first
			Annotator: annotator,
			Language:  req.Language,
		})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "the annotation cannot be made", err.Error())
		return
	}
	res, err := ds.Write(r.Context(), key, doc, 0, local, localClient)
	var ck *document.CheckError
	switch {
	case errors.Is(err, object.ErrConflict):
		writeError(w, http.StatusConflict, "that variant exists", err.Error())
	case errors.As(err, &ck), errors.Is(err, object.ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, "the annotation was not stored", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "the annotation was not stored", err.Error())
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"source": path.Base(key), "variant": variant, "revision": res.Rev, "schema": sh.Schema.ShortName, "lanes": len(lanes)})
	}
}

// availableSchemas is the schemas a new annotation can be made from: the shipped ones, and the user's folder.
func (s *Server) availableSchemas() ([]annotation.Available, []error) {
	return annotation.AvailableSchemas(s.schemasDir)
}
