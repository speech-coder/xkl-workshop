package server

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/annotation"
	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/praat"
	"github.com/speech-coder/xkl-workshop/api/tiers"
	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

// The annotation of a recording is a JSON document per variant, `<recording>.<variant>.annot.json` beside the audio
// (W84, W87, design 14). A TextGrid beside a recording is the legacy form: it is imported once, the first time the
// recording is opened, and never written again.

// docStore is the corpus folder's annotation store, opened on first use.
func (s *Server) docStore() (*document.Store, error) {
	s.docsOnce.Do(func() { s.docs, s.docsErr = document.Open(s.corpus.Root()) })
	return s.docs, s.docsErr
}

// local is who saves on the desktop: the one person there is. The hosted deployment does not save here at all.
var (
	local       = object.Identity{UserID: "local"}
	localClient = object.Client{Name: "mxklab", Version: "1"}
)

// The reply of GET /api/tiers/{id}: each annotation of the recording in the shape the page has always been given
// (tiers numbered by their place in the file, times in seconds), with what a document adds: ids, the variant, the
// revision, the sample rate its times are counted on, and whether it can be saved.
type tierSet struct {
	Source   string `json:"source"`
	Variant  string `json:"variant"`
	Revision int64  `json:"revision"`
	DocID    string `json:"doc_id,omitzero"`
	// SchemaID and SchemaRevision name the annotation schema it was made under (so the page can offer that schema's other lanes).
	SchemaID       string      `json:"schema_id,omitzero"`
	SchemaRevision int64       `json:"schema_revision,omitzero"`
	SampleRate     int64       `json:"sample_rate"`
	Tiers          []tierOut   `json:"tiers"`
	PointTiers     []pointTier `json:"point_tiers"`
	XMaxS          float64     `json:"xmax_s"`
	Notes          string      `json:"notes,omitzero"`
	// ReadOnly is why the page may not edit it, or "" when it may.
	ReadOnly string `json:"read_only,omitzero"`
	// Rules are what the editor follows for this annotation (annotation.LoadUnder): the schema it was made under, then the user's
	// file and the corpus's. When they do not load, Rules is null and RulesError says which file and why: boundaries then move one
	// lane at a time, and the person is told, rather than the rules being guessed.
	Rules      *linkRules `json:"rules"`
	RulesError string     `json:"rules_error,omitempty"`
}

type tierOut struct {
	ID        string        `json:"id,omitzero"`
	Item      int           `json:"item"`
	Name      string        `json:"name"`
	Role      string        `json:"role,omitzero"`
	Modifies  string        `json:"modifies,omitzero"` // the name of the lane it corrects, for a modification lane
	Intervals []intervalOut `json:"intervals"`
}

type intervalOut struct {
	ID   string  `json:"id,omitzero"`
	T0   float64 `json:"t0_s"`
	T1   float64 `json:"t1_s"`
	Text string  `json:"text"`
}

type pointTier struct {
	ID       string     `json:"id,omitzero"`
	Item     int        `json:"item"`
	Name     string     `json:"name"`
	Role     string     `json:"role,omitzero"`
	Modifies string     `json:"modifies,omitzero"`
	Points   []pointOut `json:"points"`
}

type pointOut struct {
	ID   string  `json:"id,omitzero"`
	T    float64 `json:"t_s"`
	Text string  `json:"text"`
}

// setOf is a document as the page gets it. Item is the tier's 1-based place among all the tiers.
func setOf(source string, d *document.Document, rev int64, readOnly string) tierSet {
	rate := float64(d.Recording.SampleRate)
	out := tierSet{Source: source, Revision: rev, DocID: d.ID, SampleRate: d.Recording.SampleRate, Notes: d.Notes, ReadOnly: readOnly,
		Tiers: []tierOut{}, PointTiers: []pointTier{}}
	if d.Variant != nil {
		out.Variant = d.Variant.Label
	}
	if d.AnnotationSchema != nil {
		out.SchemaID, out.SchemaRevision = d.AnnotationSchema.ID, d.AnnotationSchema.Revision
	}
	end := int64(0)
	for i, t := range d.Tiers {
		switch t.Kind {
		case document.Interval:
			o := tierOut{ID: t.ID, Item: i + 1, Name: t.Name, Role: t.Role, Modifies: modifiedName(d, t), Intervals: []intervalOut{}}
			for _, iv := range t.Intervals {
				o.Intervals = append(o.Intervals, intervalOut{ID: iv.ID, T0: float64(iv.Start) / rate, T1: float64(iv.End) / rate, Text: iv.Label})
				end = max(end, iv.End)
			}
			out.Tiers = append(out.Tiers, o)
		case document.Point:
			o := pointTier{ID: t.ID, Item: i + 1, Name: t.Name, Role: t.Role, Modifies: modifiedName(d, t), Points: []pointOut{}}
			for _, p := range t.Points {
				o.Points = append(o.Points, pointOut{ID: p.ID, T: float64(p.Sample) / rate, Text: p.Label})
				end = max(end, p.Sample)
			}
			out.PointTiers = append(out.PointTiers, o)
		}
	}
	if end == 0 {
		end = d.Recording.TotalSamples
	}
	out.XMaxS = float64(end) / rate
	return out
}

// modifiedName is the name of the lane a modification lane corrects, or "".
func modifiedName(d *document.Document, t document.Tier) string {
	if t.ModifiesTierID == "" {
		return ""
	}
	for _, o := range d.Tiers {
		if o.ID == t.ModifiesTierID {
			return o.Name
		}
	}
	return ""
}

// skipped says a TextGrid was not made into an annotation, and why.
type skipped struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}

// tiers returns the annotations of a recording, importing its TextGrids the first time (design 14 §4).
func (s *Server) tiers(w http.ResponseWriter, r *http.Request) {
	wav, err := s.corpus.Resolve(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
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
	rel := filepath.ToSlash(relPath)

	sets, skips, err := s.annotationsOf(r.Context(), ds, wav, rel)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot read the annotations", err.Error())
		return
	}
	out := struct {
		Sets    []tierSet `json:"sets"`
		Skipped []skipped `json:"skipped,omitzero"`
	}{Sets: sets, Skipped: skips}
	if out.Sets == nil {
		out.Sets = []tierSet{}
	}
	avail, _ := s.availableSchemas()
	for i := range out.Sets {
		out.Sets[i].Rules, out.Sets[i].RulesError = s.rulesFor(wav, out.Sets[i], avail)
	}
	writeJSON(w, http.StatusOK, out)
}

// annotationsOf is every annotation of the recording at corpus path `rel`: the documents that exist, and one more for
// each TextGrid that has not been imported yet. Importing writes the document (so the ids minted are the ones kept)
// unless the folder cannot be written, or this is the hosted deployment, in which case it is read in memory and
// offered read-only: ids that differed at every read would be worse than none.
func (s *Server) annotationsOf(ctx context.Context, ds *document.Store, wav, rel string) ([]tierSet, []skipped, error) {
	keys, err := ds.Variants(ctx, rel)
	if err != nil {
		return nil, nil, err
	}
	taken := map[string]bool{}
	for _, k := range keys {
		taken[k] = true
	}
	var skips []skipped
	var memory []tierSet // read-only annotations that are not stored

	tgs, err := sidecars(wav)
	if err != nil {
		return nil, nil, err
	}
	var info wavinfo.Info
	var infoErr error
	if len(tgs) > 0 {
		info, infoErr = wavinfo.Read(wav)
	}
	imported := false
	claimed := map[string]string{} // the key a TextGrid of this pass took, and which: two can have the same variant name
	for _, tg := range tgs {
		name := filepath.Base(tg)
		label := praat.VariantLabel(wav, tg)
		key, err := document.Key(rel, label)
		if err != nil {
			skips = append(skips, skipped{name, err.Error()})
			continue
		}
		if _, clash := claimed[key]; clash {
			// another TextGrid of this pass has the same variant name (rec_B and rec.B): this one takes a number, so
			// neither is lost, and the next time the first two names are taken and nothing is imported twice
			for n := 2; claimed[key] != "" || taken[key]; n++ {
				if key, err = document.Key(rel, fmt.Sprintf("%s_%d", label, n)); err != nil {
					break
				}
			}
			if err != nil {
				skips = append(skips, skipped{name, err.Error()})
				continue
			}
		}
		if taken[key] {
			continue // imported before, or a variant of that name made since: the document is the annotation, not the TextGrid
		}
		taken[key] = true
		claimed[key] = name
		d, why := importTextGrid(wav, tg, rel, label, info, infoErr)
		if why != "" {
			skips = append(skips, skipped{name, why})
			continue
		}
		readOnly := ""
		if s.identity != nil {
			readOnly = "the hosted corpus is shared and read-only"
		} else if _, err := ds.Import(ctx, key, d, local, localClient, name); err == nil || errors.Is(err, object.ErrConflict) {
			imported = true // stored (or stored a moment ago by another request): read back below
			continue
		} else {
			s.log.Warn("cannot store an imported TextGrid; showing it read-only", "file", name, "err", err)
			readOnly = "this folder cannot be written to, so the annotation is shown and not stored"
		}
		d.Mint(nil) // ids for the page's sake; they are not kept, and the set cannot be saved
		memory = append(memory, setOf(path.Base(key), d, 0, readOnly))
	}
	if imported {
		if keys, err = ds.Variants(ctx, rel); err != nil {
			return nil, nil, err
		}
	}
	var sets []tierSet
	for _, k := range keys {
		rd, err := ds.Get(ctx, k)
		if err != nil {
			skips = append(skips, skipped{path.Base(k), err.Error()})
			continue
		}
		ro := ""
		if s.identity != nil {
			ro = "the hosted corpus is shared and read-only"
		}
		sets = append(sets, setOf(path.Base(k), rd.Doc, rd.Rev, ro))
	}
	sets = append(sets, memory...)
	sort.SliceStable(sets, func(i, j int) bool { return sets[i].Source < sets[j].Source })
	return sets, skips, nil
}

// importTextGrid makes the document of one TextGrid beside the recording, or says why it cannot: the audio's rate and
// length are needed, and the TextGrid must be one Import accepts.
func importTextGrid(wav, tg, rel, label string, info wavinfo.Info, infoErr error) (*document.Document, string) {
	if infoErr != nil {
		return nil, "the recording's sample rate is not known here (" + infoErr.Error() + ")"
	}
	f, err := os.Open(tg)
	if err != nil {
		return nil, err.Error()
	}
	parsed, err := tiers.Parse(f)
	f.Close()
	if err != nil {
		return nil, err.Error()
	}
	rec := document.Recording{Name: strings.TrimSuffix(path.Base(rel), path.Ext(rel)), SampleRate: info.SampleRate, TotalSamples: info.Frames}
	d, _, err := praat.Import(parsed, rec, label)
	if err != nil {
		return nil, err.Error()
	}
	return d, ""
}

// rulesFor is the schema's rules for the recording's lanes, or why they did not load (annotation.Load).
func (s *Server) rulesFor(wav string, set tierSet, avail []annotation.Available) (*linkRules, string) {
	var under *annotation.Schema // the schema the annotation was made under, when it is one we have
	for _, a := range avail {
		if set.SchemaID != "" && *a.Schema.ID == set.SchemaID {
			under = a.Schema
		}
	}
	rules, _, err := annotation.LoadUnder(s.corpus.Root(), filepath.Dir(wav), s.schemaFile, under)
	if err != nil {
		return nil, err.Error()
	}
	lr := &linkRules{SameInstantMs: rules.SameInstantMs, Bases: map[string]string{}, Contain: []containRule{}, EmptyMeans: []emptyMean{}, NestingCheck: rules.NestingCheck, Nests: []nestRule{}, Siblings: [][]string{}}
	lr.Infer.Nesting, lr.Infer.MinShare = rules.InferNesting, rules.InferMinShare
	for _, n := range rules.Nests {
		lr.Nests = append(lr.Nests, nestRule{Parent: n.Parent, Child: n.Child})
	}
	for _, g := range rules.Siblings {
		lr.Siblings = append(lr.Siblings, append([]string(nil), g...))
	}
	for _, m := range rules.EmptyMeans {
		lr.EmptyMeans = append(lr.EmptyMeans, emptyMean{Lane: m.Lane, Means: m.Means})
	}
	for _, c := range rules.Contains {
		cr := containRule{Child: c.Child, Parent: c.Parent, ChildLabel: c.ChildLabel, ParentLabel: c.ParentLabel}
		if c.SlackMs != nil {
			cr.SlackMs = *c.SlackMs
		}
		lr.Contain = append(lr.Contain, cr)
	}
	for _, t := range set.Tiers {
		lr.Bases[t.Name] = rules.Base(t.Name)
	}
	// Point lanes too: a landmark lane "LM 2" is an overflow of "LM" for the containment patterns.
	for _, t := range set.PointTiers {
		lr.Bases[t.Name] = rules.Base(t.Name)
	}
	return lr, ""
}

// maxSaveBody bounds a save request: a whole tier is a few hundred kilobytes at most.
const maxSaveBody = 32 << 20

// saveRequest is a save: the tiers that changed, each whole, on top of a revision (design 14 §3). `item` is the
// tier's place among all the tiers, as the page was given it. An item without an id is new, and the server mints it.
type saveRequest struct {
	Source       string     `json:"source"`
	BaseRevision int64      `json:"base_revision"`
	Tiers        []saveTier `json:"tiers"`
}

type saveTier struct {
	Item      int            `json:"item"`
	Intervals []saveInterval `json:"intervals"`
	Points    []savePoint    `json:"points"`
}

type saveInterval struct {
	ID    string `json:"id,omitzero"`
	Start int64  `json:"start_sample"`
	End   int64  `json:"end_sample"`
	Label string `json:"label"`
}

type savePoint struct {
	ID     string `json:"id,omitzero"`
	Sample int64  `json:"sample"`
	Label  string `json:"label"`
}

// saveTiers stores the changed tiers of one of the recording's annotations as the next revision. The page names the
// annotation by the `source` it was given, which must be one of the recording's own: a path of the client's choosing
// is never opened. A save on top of a revision that is no longer the current one is refused (409) with the current
// revision, and changes nothing. The hosted deployment has one corpus for everyone signed in and does not save here
// until who may edit what is decided.
func (s *Server) saveTiers(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil {
		writeError(w, http.StatusForbidden, "saving is not available here",
			"annotations are saved by the desktop application; the hosted corpus is shared and read-only")
		return
	}
	wav, err := s.corpus.Resolve(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}
	var req saveRequest
	// One value, read to the end: what follows it (a second value, junk, a megabyte of spaces) is an error, and the
	// size limit applies to all of it. A member nobody knows (a misspelt "tiers") is an error too, and so is a repeated one.
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxSaveBody), &req, json.RejectUnknownMembers(true)); err != nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON value with source, base_revision and tiers", err.Error())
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
			"detail": fmt.Sprintf("it is at revision %d, the save was made on %d", head.Rev, req.BaseRevision), "current_revision": head.Rev})
		return
	}
	next := head.Doc.Clone()
	seen := map[int]bool{}
	for _, t := range req.Tiers {
		if t.Item < 1 || t.Item > len(next.Tiers) || seen[t.Item] {
			writeError(w, http.StatusBadRequest, "no such tier", fmt.Sprintf("tier %d is not one of this annotation's %d, or is named twice", t.Item, len(next.Tiers)))
			return
		}
		seen[t.Item] = true
		tr := &next.Tiers[t.Item-1]
		switch tr.Kind {
		case document.Interval:
			if len(t.Points) > 0 {
				writeError(w, http.StatusBadRequest, "wrong kind of item", fmt.Sprintf("tier %d (%q) is an interval tier", t.Item, tr.Name))
				return
			}
			// what the page does not edit (the free attributes) stays with the item that has the same id; one with no id, or one the
			// annotation does not have, is new and has none. An id is used once: a second item that claims it gets none (and the
			// document check then refuses the repeated id).
			had := make(map[string][]document.Attribute, len(tr.Intervals))
			for _, old := range tr.Intervals {
				if old.ID != "" {
					had[old.ID] = old.Attributes
				}
			}
			tr.Intervals = make([]document.IntervalItem, len(t.Intervals))
			for i, iv := range t.Intervals {
				tr.Intervals[i] = document.IntervalItem{ID: iv.ID, Start: iv.Start, End: iv.End, Label: iv.Label}
				if iv.ID != "" {
					tr.Intervals[i].Attributes = had[iv.ID]
					delete(had, iv.ID)
				}
			}
		case document.Point:
			if len(t.Intervals) > 0 {
				writeError(w, http.StatusBadRequest, "wrong kind of item", fmt.Sprintf("tier %d (%q) is a point tier", t.Item, tr.Name))
				return
			}
			had := make(map[string][]document.Attribute, len(tr.Points))
			for _, old := range tr.Points {
				if old.ID != "" {
					had[old.ID] = old.Attributes
				}
			}
			tr.Points = make([]document.PointItem, len(t.Points))
			for i, p := range t.Points {
				tr.Points[i] = document.PointItem{ID: p.ID, Sample: p.Sample, Label: p.Label}
				if p.ID != "" {
					tr.Points[i].Attributes = had[p.ID]
					delete(had, p.ID)
				}
			}
		}
	}
	if len(seen) == 0 {
		writeError(w, http.StatusBadRequest, "there is nothing to save", "name at least one tier")
		return
	}
	res, err := ds.Write(r.Context(), key, next, head.Rev, local, localClient)
	var ce *object.ConflictError
	var ck *document.CheckError
	switch {
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the annotation was changed since it was read", "detail": ce.Error(), "current_revision": ce.Current})
	case errors.As(err, &ck), errors.Is(err, object.ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, "the edits were not saved", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "the edits were not saved", err.Error())
	default:
		writeJSON(w, http.StatusOK, map[string]any{"saved": req.Source, "revision": res.Rev})
	}
}
