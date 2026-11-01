// Package document is the annotation of one recording as the program holds it: the Go form of `xkl.annotation/1`
// (design 07, W34; W87 makes it what the editor saves).
//
// It is plain data and checks. The published JSON Schema says what is *structurally* a document; Check says what
// a document must also be (no gap and no overlap in an interval lane, everything inside the recording), which W87
// asks the Go side to refuse as a last defence against a page bug. Storing goes through `api/object` (store.go):
// revisions, history, provenance and the schema check are that service's, not this package's.
package document

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/internal/uuid7"
)

// SchemaID is the `schema` member every annotation document carries.
const SchemaID = "xkl.annotation/1"

// Kinds of tier.
const (
	Interval = "interval"
	Point    = "point"
)

// Document is one annotation of one recording. Times are integer samples at the recording's own rate (W7).
type Document struct {
	Schema           string         `json:"schema"`
	ID               string         `json:"id"`
	Recording        Recording      `json:"recording"`
	AnnotationSchema *SchemaRef     `json:"annotation_schema,omitzero"`
	Variant          *Variant       `json:"variant,omitzero"`
	Annotator        string         `json:"annotator,omitzero"`
	Language         string         `json:"language,omitzero"`
	Notes            string         `json:"notes,omitzero"`
	Tiers            []Tier         `json:"tiers"`
	Provenance       jsontext.Value `json:"_provenance,omitzero"` // the server's: written by the object service, never by a client
}

// Recording says which audio this annotates and the grid every time in the document is counted on.
type Recording struct {
	Name         string `json:"name"`
	SHA256       string `json:"sha256,omitzero"`
	SampleRate   int64  `json:"sample_rate"`
	TotalSamples int64  `json:"total_samples"`
}

// SchemaRef names the annotation schema (the lanes and rules, W55, W85) this was last checked against.
type SchemaRef struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}

// Variant tells one annotation of a recording from another (design 07, Q79).
type Variant struct {
	Label   string `json:"label"`
	Primary bool   `json:"primary"`
}

// Tier is one lane. An interval tier holds Intervals and a point tier Points; the other is nil.
type Tier struct {
	ID             string
	Name           string
	Kind           string
	ParentTierID   string
	AlphabetID     string
	Role           string
	ModifiesTierID string
	Intervals      []IntervalItem
	Points         []PointItem
}

// IntervalItem is a span: [Start, End) in samples.
type IntervalItem struct {
	ID         string      `json:"id"`
	Start      int64       `json:"start_sample"`
	End        int64       `json:"end_sample"`
	Label      string      `json:"label"` // always written, empty included: an unlabeled stretch is a value (W75)
	Attributes []Attribute `json:"attributes,omitzero"`
}

// PointItem is an instant: a landmark, a tick and not a zero-length span (W33).
type PointItem struct {
	ID         string      `json:"id"`
	Sample     int64       `json:"sample"`
	Label      string      `json:"label"`
	Attributes []Attribute `json:"attributes,omitzero"`
}

// Attribute is one free key/value pair (a list, not a map, so a search path stays valid, design 06).
type Attribute struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// tierJSON is Tier as written: the kind decides what `items` holds.
type tierJSON struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Kind           string         `json:"kind"`
	ParentTierID   string         `json:"parent_tier_id,omitzero"`
	AlphabetID     string         `json:"alphabet_id,omitzero"`
	Role           string         `json:"role,omitzero"`
	ModifiesTierID string         `json:"modifies_tier_id,omitzero"`
	Items          jsontext.Value `json:"items"`
}

// MarshalJSON writes a tier with its items under `items`. A tier with no items writes `[]`, never null.
func (t Tier) MarshalJSON() ([]byte, error) {
	var items []byte
	var err error
	switch t.Kind {
	case Interval:
		items, err = json.Marshal(nonNil(t.Intervals))
	case Point:
		items, err = json.Marshal(nonNil(t.Points))
	default:
		return nil, fmt.Errorf("tier %q: kind %q is neither %q nor %q", t.Name, t.Kind, Interval, Point)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(tierJSON{t.ID, t.Name, t.Kind, t.ParentTierID, t.AlphabetID, t.Role, t.ModifiesTierID, items})
}

// UnmarshalJSON reads a tier, its items as the kind says. A kind that is not one of the two is an error.
func (t *Tier) UnmarshalJSON(b []byte) error {
	var j tierJSON
	if err := json.Unmarshal(b, &j, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if len(j.Items) == 0 {
		return fmt.Errorf("tier %q: it has no \"items\" member (an empty tier says \"items\": [])", j.Name)
	}
	*t = Tier{ID: j.ID, Name: j.Name, Kind: j.Kind, ParentTierID: j.ParentTierID, AlphabetID: j.AlphabetID, Role: j.Role, ModifiesTierID: j.ModifiesTierID}
	opts := json.RejectUnknownMembers(true)
	switch j.Kind {
	case Interval:
		return json.Unmarshal(j.Items, &t.Intervals, opts)
	case Point:
		return json.Unmarshal(j.Items, &t.Points, opts)
	}
	return fmt.Errorf("tier %q: kind %q is neither %q nor %q", j.Name, j.Kind, Interval, Point)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Parse reads a document. A member nobody knows is an error (a hand edit with a typo is told, not kept).
func Parse(data []byte) (*Document, error) {
	var d Document
	if err := json.Unmarshal(data, &d, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return &d, nil
}

// Marshal writes the document. The object service writes it again in canonical form; this is the form it is given.
func (d *Document) Marshal() ([]byte, error) { return json.Marshal(d) }

// Mint gives an id to everything that has none: the document, each tier, each item. Ids that are there are kept,
// so a boundary that moved and a label that was edited stay the item they were (W8). The server is the one that
// mints (W87): the page never sends an id for something new.
func (d *Document) Mint(src *uuid7.Source) {
	next := uuid7.New
	if src != nil {
		next = src.New
	}
	if d.Schema == "" {
		d.Schema = SchemaID
	}
	if d.ID == "" {
		d.ID = next()
	}
	for i := range d.Tiers {
		t := &d.Tiers[i]
		if t.ID == "" {
			t.ID = next()
		}
		for j := range t.Intervals {
			if t.Intervals[j].ID == "" {
				t.Intervals[j].ID = next()
			}
		}
		for j := range t.Points {
			if t.Points[j].ID == "" {
				t.Points[j].ID = next()
			}
		}
	}
}

// Problem is one thing wrong with a document, at a path a person can find ("tiers[2].items[5]").
type Problem struct{ Path, Message string }

func (p Problem) String() string { return p.Path + ": " + p.Message }

// CheckError carries every problem Check found.
type CheckError struct{ Problems []Problem }

func (e *CheckError) Error() string {
	if len(e.Problems) == 0 {
		return "invalid annotation"
	}
	more := ""
	if n := len(e.Problems) - 1; n > 0 {
		more = fmt.Sprintf(" (and %d more)", n)
	}
	return "invalid annotation: " + e.Problems[0].String() + more
}

// maxProblems keeps the answer to a hopelessly broken document short.
const maxProblems = 50

// Check says what is wrong with the document beyond its structure, or returns nil. The rules:
//
//   - the recording has a sample rate, and a length of at least zero;
//   - in an interval tier each interval has Start < End, the first starts at sample 0, and each starts where the
//     one before ended: no gap and no overlap (07: tiling is always on). The last may end before the end of the
//     recording (a TextGrid's own length can differ from the audio's, and what is annotated is what is kept) but
//     never after it;
//   - in a point tier each point is inside the recording, and they are in time order (two at one instant are
//     allowed: the order they are in is kept);
//   - a tier has a name and a kind, and every id that is set is set once in the document.
//
// It does not require ids: Mint gives them, and Check is run after.
func (d *Document) Check() error {
	var ps []Problem
	add := func(path, format string, a ...any) {
		if len(ps) < maxProblems {
			ps = append(ps, Problem{path, fmt.Sprintf(format, a...)})
		}
	}
	if d.Schema != SchemaID {
		add("schema", "is %q, not %q", d.Schema, SchemaID)
	}
	if d.Recording.SampleRate <= 0 {
		add("recording.sample_rate", "must be above zero")
	}
	total := d.Recording.TotalSamples
	if total < 0 {
		add("recording.total_samples", "must not be below zero")
	}
	ids := map[string]string{}
	see := func(path, id string) {
		if id == "" {
			return
		}
		if first, dup := ids[id]; dup {
			add(path+".id", "%s is also the id of %s", id, first)
			return
		}
		ids[id] = path
	}
	see("id", d.ID)
	for i, t := range d.Tiers {
		tp := fmt.Sprintf("tiers[%d]", i)
		see(tp, t.ID)
		if strings.TrimSpace(t.Name) == "" {
			add(tp+".name", "a tier has a name")
		}
		switch t.Kind {
		case Interval:
			if len(t.Points) > 0 {
				add(tp, "an interval tier holds intervals, not points")
			}
			if len(t.Intervals) == 0 && total > 0 {
				add(tp, "an interval tier covers the recording: it has no interval")
			}
			prevEnd := int64(0)
			for j, iv := range t.Intervals {
				ip := fmt.Sprintf("%s.items[%d]", tp, j)
				see(ip, iv.ID)
				switch {
				case iv.Start < 0:
					add(ip, "starts at %d, before the recording", iv.Start)
				case iv.Start >= iv.End:
					add(ip, "starts at %d and ends at %d: it must have length", iv.Start, iv.End)
				case iv.Start < prevEnd:
					add(ip, "starts at %d, before the one before it ends (%d): an overlap", iv.Start, prevEnd)
				case iv.Start > prevEnd:
					add(ip, "starts at %d, after the one before it ends (%d): a gap", iv.Start, prevEnd)
				}
				if iv.End > total {
					add(ip, "ends at %d, after the recording (%d samples)", iv.End, total)
				}
				prevEnd = iv.End // the next is compared with where this one says it ends, so one bad interval is said once
			}
		case Point:
			if len(t.Intervals) > 0 {
				add(tp, "a point tier holds points, not intervals")
			}
			for j, p := range t.Points {
				pp := fmt.Sprintf("%s.items[%d]", tp, j)
				see(pp, p.ID)
				if p.Sample < 0 || p.Sample > total {
					add(pp, "is at sample %d, outside the recording (0 to %d)", p.Sample, total)
				}
				if j > 0 && p.Sample < t.Points[j-1].Sample {
					add(pp, "is at sample %d, before the one before it (%d): points are in time order", p.Sample, t.Points[j-1].Sample)
				}
			}
		default:
			add(tp+".kind", "is %q, neither %q nor %q", t.Kind, Interval, Point)
		}
	}
	// references between tiers name a tier of this document, and not the tier itself
	byID := map[string]bool{}
	for _, t := range d.Tiers {
		if t.ID != "" {
			byID[t.ID] = true
		}
	}
	for i, t := range d.Tiers {
		tp := fmt.Sprintf("tiers[%d]", i)
		for _, ref := range []struct{ field, id string }{{"parent_tier_id", t.ParentTierID}, {"modifies_tier_id", t.ModifiesTierID}} {
			if ref.id != "" && (!byID[ref.id] || ref.id == t.ID) {
				add(tp+"."+ref.field, "%s names no other tier of this document", ref.id)
			}
		}
		if t.Role == "modification" && t.ModifiesTierID == "" {
			add(tp+".modifies_tier_id", "a modification tier says which tier it modifies")
		}
	}
	if len(ps) == 0 {
		return nil
	}
	return &CheckError{ps}
}

// ErrNoDocument says there is no annotation document under that key.
var ErrNoDocument = errors.New("no annotation document")

// Clone is a copy that shares nothing with d.
func (d *Document) Clone() *Document {
	c := *d
	c.Tiers = make([]Tier, len(d.Tiers))
	for i, t := range d.Tiers {
		t.Intervals = slices.Clone(t.Intervals)
		for j := range t.Intervals {
			t.Intervals[j].Attributes = slices.Clone(t.Intervals[j].Attributes)
		}
		t.Points = slices.Clone(t.Points)
		for j := range t.Points {
			t.Points[j].Attributes = slices.Clone(t.Points[j].Attributes)
		}
		c.Tiers[i] = t
	}
	if d.AnnotationSchema != nil {
		v := *d.AnnotationSchema
		c.AnnotationSchema = &v
	}
	if d.Variant != nil {
		v := *d.Variant
		c.Variant = &v
	}
	c.Provenance = slices.Clone(d.Provenance)
	return &c
}
