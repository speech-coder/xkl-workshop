package document

import (
	"strings"
	"testing"
)

var rec16k = Recording{Name: "clip", SampleRate: 16000, TotalSamples: 32000}

func TestNewIsTheLanesInOrderOverTheWholeRecording(t *testing.T) {
	d, err := New(rec16k, []NewLane{{Name: "words", Kind: Interval}, {Name: "LM", Kind: Point}, {Name: "LmMods", Kind: Point, Role: "modification", Modifies: "LM"}},
		NewOptions{Schema: &SchemaRef{ID: "0190a1c2-5b3e-7000-8000-0000000000d2", Revision: 3}, Variant: "x", Primary: true, Annotator: "A. Rossi", Language: "it"})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Tiers) != 3 || d.Tiers[0].Name != "words" || d.Tiers[1].Kind != Point || d.Tiers[2].Name != "LmMods" {
		t.Fatalf("tiers: %+v", d.Tiers)
	}
	// an interval lane is one unlabeled interval, from the start to the very end; a point lane has no points
	iv := d.Tiers[0].Intervals
	if len(iv) != 1 || iv[0].Start != 0 || iv[0].End != 32000 || iv[0].Label != "" {
		t.Fatalf("the interval lane: %+v", iv)
	}
	if d.Tiers[1].Points == nil || len(d.Tiers[1].Points) != 0 {
		t.Fatalf("the point lane: %+v", d.Tiers[1].Points)
	}
	// a modification lane refers to the lane it modifies by id
	if d.Tiers[2].Role != "modification" || d.Tiers[2].ModifiesTierID != d.Tiers[1].ID || d.Tiers[1].ID == "" {
		t.Fatalf("modifies: %+v", d.Tiers[2])
	}
	if d.AnnotationSchema.Revision != 3 || d.Variant.Label != "x" || !d.Variant.Primary || d.Annotator != "A. Rossi" || d.Language != "it" || d.Recording != rec16k {
		t.Fatalf("header: %+v", d)
	}
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	// and it is storable: the ids that are missing are the store's to give
	if !v7re.MatchString(d.ID) || !v7re.MatchString(d.Tiers[0].Intervals[0].ID) {
		t.Fatalf("ids: %q %q", d.ID, d.Tiers[0].Intervals[0].ID)
	}
}

func TestNewRefusesWhatCouldNotBeADocument(t *testing.T) {
	ok := []NewLane{{Name: "a", Kind: Interval}}
	for name, c := range map[string]struct {
		rec   Recording
		lanes []NewLane
		want  string
	}{
		"no sample rate":      {Recording{Name: "x", TotalSamples: 10}, ok, "sample rate"},
		"no samples":          {Recording{Name: "x", SampleRate: 16000}, ok, "no samples"},
		"no lanes":            {rec16k, nil, "at least one lane"},
		"a lane with no name": {rec16k, []NewLane{{Name: " ", Kind: Point}}, "no name"},
		"a name twice":        {rec16k, []NewLane{{Name: "a", Kind: Point}, {Name: "a", Kind: Interval}}, `two lanes are called "a"`},
		"a kind of its own":   {rec16k, []NewLane{{Name: "a", Kind: "span"}}, "span"},
		"modifies nothing":    {rec16k, []NewLane{{Name: "a", Kind: Point, Modifies: "b"}}, "not another lane"},
		"modifies itself":     {rec16k, []NewLane{{Name: "a", Kind: Point, Modifies: "a"}}, "not another lane"},
	} {
		if _, err := New(c.rec, c.lanes, NewOptions{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to say %q", name, err, c.want)
		}
	}
}

func TestANewAnnotationIsStoredAndReadBack(t *testing.T) {
	s, _ := open(t)
	d, err := New(Recording{Name: "MGDB_003_v1", SampleRate: 16000, TotalSamples: 16000}, []NewLane{{Name: "words", Kind: Interval}, {Name: "LM", Kind: Point}}, NewOptions{Variant: "lamit", Primary: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(ctx, key(t, "lamit"), d, 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, key(t, "lamit"))
	if err != nil || got.Doc.Tiers[0].Intervals[0].End != 16000 || len(got.Doc.Tiers[1].Points) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	// stored again unchanged: the same bytes, no new revision
	res, err := s.Write(ctx, key(t, "lamit"), got.Doc, 1, me, noCli)
	if err != nil || !res.Unchanged {
		t.Fatalf("%+v %v", res, err)
	}
}
