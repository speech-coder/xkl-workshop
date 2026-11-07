package document

import (
	"fmt"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/internal/uuid7"
)

// NewLane is a lane an annotation starts with: what a schema says of it (design 13, specs/annotation-schema-file.md in
// xkl-schemas). Kind is Interval or Point; Role and Modifies are optional (a modification lane names the lane it corrects).
type NewLane struct {
	Name, Kind, Role, Modifies string
}

// NewOptions is the rest of a new annotation's header.
type NewOptions struct {
	// Schema is the annotation schema it is made under; nil for none.
	Schema *SchemaRef
	// Variant tells it from the recording's other annotations; Primary marks the one shown and searched first.
	Variant string
	Primary bool
	// Annotator and Language are written as given when they are set.
	Annotator, Language string
}

// New is the annotation of a recording that has none yet: the lanes, in order, over the whole recording. An interval lane
// is ONE unlabeled interval from sample 0 to the end (what Praat starts an empty tier as, and what Split needs: there must
// be an interval to cut), a point lane has no points. Tiers are given ids (a modification lane refers to the lane it
// modifies by id); the document and its items get theirs when it is stored.
//
// It refuses what could not be a valid document: a recording with no samples or no rate, no lanes, a lane with no name
// or a name used twice, a kind that is neither, and a modification of a lane that is not there.
func New(rec Recording, lanes []NewLane, o NewOptions) (*Document, error) {
	if rec.SampleRate <= 0 {
		return nil, fmt.Errorf("the recording has no sample rate")
	}
	if rec.TotalSamples <= 0 {
		return nil, fmt.Errorf("the recording has no samples: there is nothing to annotate")
	}
	if len(lanes) == 0 {
		return nil, fmt.Errorf("an annotation has at least one lane")
	}
	d := &Document{Schema: SchemaID, Recording: rec, Annotator: o.Annotator, Language: o.Language, AnnotationSchema: o.Schema, Tiers: make([]Tier, 0, len(lanes))}
	if o.Variant != "" {
		d.Variant = &Variant{Label: o.Variant, Primary: o.Primary}
	}
	byName := map[string]int{}
	for i, l := range lanes {
		if strings.TrimSpace(l.Name) == "" {
			return nil, fmt.Errorf("lane %d has no name", i+1)
		}
		if _, dup := byName[l.Name]; dup {
			return nil, fmt.Errorf("two lanes are called %q", l.Name)
		}
		byName[l.Name] = i
		t := Tier{ID: uuid7.New(), Name: l.Name, Kind: l.Kind, Role: l.Role}
		switch l.Kind {
		case Interval:
			t.Intervals = []IntervalItem{{Start: 0, End: rec.TotalSamples}}
		case Point:
			t.Points = []PointItem{}
		default:
			return nil, fmt.Errorf("lane %q is a %q: it is %q or %q", l.Name, l.Kind, Interval, Point)
		}
		d.Tiers = append(d.Tiers, t)
	}
	for i, l := range lanes {
		if l.Modifies == "" {
			continue
		}
		at, ok := byName[l.Modifies]
		if !ok || at == i {
			return nil, fmt.Errorf("lane %q modifies %q, which is not another lane of this annotation", l.Name, l.Modifies)
		}
		d.Tiers[i].ModifiesTierID = d.Tiers[at].ID
	}
	d.Mint(nil) // the document and the one interval of each interval lane; stored ids are the store's (see Store.Write)
	if err := d.Check(); err != nil {
		return nil, err
	}
	return d, nil
}
