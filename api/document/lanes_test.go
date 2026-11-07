package document

import (
	"strings"
	"testing"
)

func names(d *Document) string {
	var out []string
	for _, t := range d.Tiers {
		out = append(out, t.Name)
	}
	return strings.Join(out, ",")
}

func base(t *testing.T) *Document {
	t.Helper()
	d, err := New(rec16k, []NewLane{{Name: "words", Kind: Interval}, {Name: "phones", Kind: Interval}, {Name: "LM", Kind: Point}, {Name: "LmMods", Kind: Point, Role: "modification", Modifies: "LM"}}, NewOptions{Variant: "x"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestAddALane(t *testing.T) {
	d := base(t)
	if err := d.AddLane(NewLane{Name: "notes", Kind: Point}, ""); err != nil || names(d) != "words,phones,LM,LmMods,notes" {
		t.Fatalf("%s %v", names(d), err)
	}
	if err := d.AddLane(NewLane{Name: "syll", Kind: Interval}, "phones"); err != nil || names(d) != "words,syll,phones,LM,LmMods,notes" {
		t.Fatalf("%s %v", names(d), err)
	}
	// an interval lane is one unlabeled interval over the whole recording, a point lane has nothing; both get ids
	s := d.Tiers[1]
	if len(s.Intervals) != 1 || s.Intervals[0].Start != 0 || s.Intervals[0].End != 32000 || s.Intervals[0].Label != "" || s.ID == "" || s.Intervals[0].ID == "" {
		t.Fatalf("%+v", s)
	}
	if len(d.Tiers[5].Points) != 0 || d.Tiers[5].Points == nil {
		t.Fatalf("%+v", d.Tiers[5])
	}
	if err := d.AddLane(NewLane{Name: "cm", Kind: Point, Role: "modification", Modifies: "notes"}, ""); err != nil || d.Tiers[6].ModifiesTierID != d.Tiers[5].ID {
		t.Fatalf("modifies: %v", err)
	}
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestAddALaneRefusesWhatItCannotMake(t *testing.T) {
	for name, c := range map[string]struct {
		l      NewLane
		before string
		want   string
	}{
		"a name that is taken":    {NewLane{Name: "words", Kind: Point}, "", "already"},
		"no name":                 {NewLane{Name: " ", Kind: Point}, "", "a name"},
		"a kind of its own":       {NewLane{Name: "x", Kind: "span"}, "", "span"},
		"no such lane to precede": {NewLane{Name: "x", Kind: Point}, "nope", "no lane called"},
		"modifies nothing":        {NewLane{Name: "x", Kind: Point, Modifies: "nope"}, "", "not a lane"},
	} {
		d := base(t)
		before := names(d)
		if err := d.AddLane(c.l, c.before); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to say %q", name, err, c.want)
		}
		if names(d) != before {
			t.Errorf("%s: a refused AddLane changed the lanes", name)
		}
	}
}

func TestMoveALane(t *testing.T) {
	d := base(t)
	ids := map[string]string{}
	for _, tr := range d.Tiers {
		ids[tr.Name] = tr.ID
	}
	for to, want := range map[int]string{0: "LM,words,phones,LmMods", 3: "words,phones,LmMods,LM", 2: "words,phones,LM,LmMods"} {
		d2 := base(t)
		if err := d2.MoveLane("LM", to); err != nil || names(d2) != want {
			t.Errorf("to %d: %s %v, want %s", to, names(d2), err, want)
		}
	}
	if err := d.MoveLane("LM", 0); err != nil {
		t.Fatal(err)
	}
	for _, tr := range d.Tiers {
		if tr.ID != ids[tr.Name] {
			t.Errorf("%s: moving a lane changed an id", tr.Name)
		}
	}
	if d.Check() != nil || d.Tiers[3].ModifiesTierID != ids["LM"] {
		t.Error("moving a lane broke a reference")
	}
	if err := d.MoveLane("nope", 0); err == nil {
		t.Error("a lane that is not there")
	}
	if err := d.MoveLane("LM", 4); err == nil || d.MoveLane("LM", -1) == nil {
		t.Error("a place outside the lanes")
	}
}

func TestRenameALane(t *testing.T) {
	d := base(t)
	id := d.Tiers[2].ID
	if err := d.RenameLane("LM", "landmarks"); err != nil || d.Tiers[2].Name != "landmarks" || d.Tiers[2].ID != id {
		t.Fatalf("%v %+v", err, d.Tiers[2])
	}
	if d.Check() != nil {
		t.Fatal(d.Check())
	}
	if err := d.RenameLane("landmarks", "landmarks"); err != nil {
		t.Errorf("to its own name: %v", err)
	}
	for name, c := range map[string][2]string{"to another lane's name": {"landmarks", "words"}, "to nothing": {"landmarks", " "}, "a lane that is not there": {"nope", "x"}} {
		if err := d.RenameLane(c[0], c[1]); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestDeleteALane(t *testing.T) {
	d := base(t)
	if n := d.LaneItems("words"); n != 1 {
		t.Fatalf("a new interval lane has %d items", n)
	}
	if err := d.DeleteLane("phones"); err != nil || names(d) != "words,LM,LmMods" {
		t.Fatalf("%s %v", names(d), err)
	}
	// a lane that another modifies is not deleted from under it
	if err := d.DeleteLane("LM"); err == nil || !strings.Contains(err.Error(), `"LmMods" modifies`) {
		t.Fatalf("%v", err)
	}
	if names(d) != "words,LM,LmMods" {
		t.Fatal("a refused DeleteLane changed the lanes")
	}
	if err := d.DeleteLane("LmMods"); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteLane("LM"); err != nil {
		t.Fatal(err)
	}
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	// the last one stays
	if err := d.DeleteLane("words"); err == nil || !strings.Contains(err.Error(), "last lane") {
		t.Fatalf("%v", err)
	}
	if err := d.DeleteLane("nope"); err == nil {
		t.Error("a lane that is not there")
	}
}

func TestDeletingAParentLaneLeavesItsChildrenWithNoParent(t *testing.T) {
	d := base(t)
	d.Tiers[1].ParentTierID = d.Tiers[0].ID
	if err := d.DeleteLane("words"); err != nil {
		t.Fatal(err)
	}
	if d.Tiers[0].ParentTierID != "" {
		t.Fatalf("%+v", d.Tiers[0])
	}
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
}
