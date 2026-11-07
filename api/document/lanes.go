package document

import (
	"fmt"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/internal/uuid7"
)

// Changes to the lanes (tiers) of a document, not to what is in them (design 13 §7). Each works on the document it is
// given and says why it cannot; the caller stores the result (the store checks it again) as a revision of the annotation,
// so the lane as it was is in the history.

func (d *Document) laneIndex(name string) int {
	for i, t := range d.Tiers {
		if t.Name == name {
			return i
		}
	}
	return -1
}

// AddLane puts a new lane before the lane called `before` ("" is at the end). An interval lane starts as one unlabeled
// interval over the whole recording, a point lane empty, as New does. The name must be a new one.
func (d *Document) AddLane(l NewLane, before string) error {
	if strings.TrimSpace(l.Name) == "" {
		return fmt.Errorf("a lane has a name")
	}
	if d.laneIndex(l.Name) >= 0 {
		return fmt.Errorf("there is a lane called %q already", l.Name)
	}
	at := len(d.Tiers)
	if before != "" {
		if at = d.laneIndex(before); at < 0 {
			return fmt.Errorf("there is no lane called %q to put it before", before)
		}
	}
	if d.Recording.TotalSamples <= 0 {
		return fmt.Errorf("the recording has no samples: there is nothing to annotate")
	}
	t := Tier{ID: uuid7.New(), Name: l.Name, Kind: l.Kind, Role: l.Role}
	switch l.Kind {
	case Interval:
		t.Intervals = []IntervalItem{{ID: uuid7.New(), Start: 0, End: d.Recording.TotalSamples}}
	case Point:
		t.Points = []PointItem{}
	default:
		return fmt.Errorf("lane %q is a %q: it is %q or %q", l.Name, l.Kind, Interval, Point)
	}
	if l.Modifies != "" {
		m := d.laneIndex(l.Modifies)
		if m < 0 {
			return fmt.Errorf("lane %q modifies %q, which is not a lane of this annotation", l.Name, l.Modifies)
		}
		t.ModifiesTierID = d.Tiers[m].ID
	}
	d.Tiers = append(d.Tiers[:at], append([]Tier{t}, d.Tiers[at:]...)...)
	return nil
}

// MoveLane puts the lane called `name` at place `to` (0 is first). Only the order changes: no time is touched.
func (d *Document) MoveLane(name string, to int) error {
	from := d.laneIndex(name)
	if from < 0 {
		return fmt.Errorf("there is no lane called %q", name)
	}
	if to < 0 || to >= len(d.Tiers) {
		return fmt.Errorf("place %d is outside the %d lanes", to, len(d.Tiers))
	}
	t := d.Tiers[from]
	rest := append(append([]Tier{}, d.Tiers[:from]...), d.Tiers[from+1:]...)
	d.Tiers = append(rest[:to], append([]Tier{t}, rest[to:]...)...)
	return nil
}

// RenameLane gives the lane called `name` another name, which must not be another lane's.
func (d *Document) RenameLane(name, to string) error {
	i := d.laneIndex(name)
	if i < 0 {
		return fmt.Errorf("there is no lane called %q", name)
	}
	if strings.TrimSpace(to) == "" {
		return fmt.Errorf("a lane has a name")
	}
	if j := d.laneIndex(to); j >= 0 && j != i {
		return fmt.Errorf("there is a lane called %q already", to)
	}
	d.Tiers[i].Name = to
	return nil
}

// DeleteLane takes the lane called `name` out, with everything in it. The last lane of an annotation cannot be deleted (an
// annotation with no lane is nothing to open), nor one that another lane modifies (that lane would be left pointing at
// nothing: delete or change it first). A lane that named this one as its parent has no parent after.
func (d *Document) DeleteLane(name string) error {
	i := d.laneIndex(name)
	if i < 0 {
		return fmt.Errorf("there is no lane called %q", name)
	}
	if len(d.Tiers) == 1 {
		return fmt.Errorf("%q is the last lane: an annotation keeps at least one", name)
	}
	gone := d.Tiers[i].ID
	for _, t := range d.Tiers {
		if t.ModifiesTierID == gone && t.ID != gone {
			return fmt.Errorf("%q modifies %q: delete %q first, or it would be left correcting nothing", t.Name, name, t.Name)
		}
	}
	d.Tiers = append(d.Tiers[:i:i], d.Tiers[i+1:]...)
	for k := range d.Tiers {
		if d.Tiers[k].ParentTierID == gone {
			d.Tiers[k].ParentTierID = ""
		}
	}
	return nil
}

// LaneItems says how many intervals or points a lane holds: what deleting it would take with it.
func (d *Document) LaneItems(name string) int {
	if i := d.laneIndex(name); i >= 0 {
		return len(d.Tiers[i].Intervals) + len(d.Tiers[i].Points)
	}
	return 0
}
