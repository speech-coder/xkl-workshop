package document

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/internal/uuid7"
	"github.com/speech-coder/xkl-workshop/api/object"
)

var (
	ctx   = context.Background()
	me    = object.Identity{UserID: "local"}
	v7re  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	noCli = object.Client{}
)

const rec = "003/MGDB_003_v1.wav"

// sample is a two-lane annotation of a 1 s recording at 16 kHz, with no ids: the page never sends them.
func sample() *Document {
	return &Document{
		Recording: Recording{Name: "MGDB_003_v1", SampleRate: 16000, TotalSamples: 16000},
		Variant:   &Variant{Label: "lamit", Primary: true},
		Annotator: "A. Rossi",
		Tiers: []Tier{
			{Name: "words", Kind: Interval, Intervals: []IntervalItem{
				{Start: 0, End: 4000, Label: "il"},
				{Start: 4000, End: 9000, Label: ""}, // unlabeled is a value (W75)
				{Start: 9000, End: 16000, Label: "gatto"},
			}},
			{Name: "LM", Kind: Point, Points: []PointItem{{Sample: 4000, Label: "V"}, {Sample: 9000, Label: "-g"}}},
		},
	}
}

func open(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "003"), 0o755); err != nil {
		t.Fatal(err)
	}
	// the audio and a TextGrid, which the store must leave exactly as they are
	for name, body := range map[string]string{"003/MGDB_003_v1.wav": "RIFF....", "003/MGDB_003_v1_LEXI.TextGrid": "File type = \"ooTextFile\"\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	s, err := Open(root, Options{Now: func() time.Time { now = now.Add(time.Second); return now }})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func key(t *testing.T, variant string) string {
	t.Helper()
	k, err := Key(rec, variant)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"003/MGDB_003_v1.wav": "003/MGDB_003_v1.lamit.annot.json",
		"clip.wav":            "clip.lamit.annot.json",
		"003/utt.take2.wav":   "003/utt.take2.lamit.annot.json", // a dot in the name is part of the name
	} {
		if got, err := Key(in, "lamit"); err != nil || got != want {
			t.Errorf("Key(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, v := range []string{"", "has space", "a/b", "dot.dot", strings.Repeat("x", 65), "é"} {
		if _, err := Key(rec, v); err == nil {
			t.Errorf("variant %q was accepted", v)
		}
	}
	for _, r := range []string{"", "003/", "noext", ".wav"} {
		if _, err := Key(r, "lamit"); err == nil {
			t.Errorf("recording %q was accepted: it has no audio extension", r)
		}
	}
	a, _ := Key("003/utt.take1.wav", "A")
	b, _ := Key("003/utt.take2.wav", "A")
	if a == b {
		t.Errorf("two recordings share the key %s", a)
	}
}

func TestWriteThenReadIsTheSameDocument(t *testing.T) {
	s, _ := open(t)
	k := key(t, "lamit")
	d := sample()
	res, err := s.Write(ctx, k, d, 0, me, noCli)
	if err != nil || res.Rev != 1 {
		t.Fatalf("write: %+v, %v", res, err)
	}
	if d.ID != "" || d.Tiers[0].ID != "" {
		t.Fatal("Write changed the document it was given")
	}
	got, err := s.Get(ctx, k)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rev != 1 || got.Prov.SavedBy != "local" {
		t.Fatalf("revision %d saved by %q", got.Rev, got.Prov.SavedBy)
	}
	g := got.Doc
	if !v7re.MatchString(g.ID) {
		t.Fatalf("document id %q is not a UUIDv7", g.ID)
	}
	for _, tr := range g.Tiers {
		if !v7re.MatchString(tr.ID) {
			t.Fatalf("tier id %q", tr.ID)
		}
	}
	// everything the page sent is there, in order, including the unlabeled stretch
	want := sample()
	if g.Annotator != want.Annotator || g.Variant.Label != "lamit" || !g.Variant.Primary {
		t.Fatalf("header: %+v", g)
	}
	if len(g.Tiers) != 2 || g.Tiers[0].Name != "words" || g.Tiers[1].Kind != Point {
		t.Fatalf("tiers: %+v", g.Tiers)
	}
	for i, iv := range g.Tiers[0].Intervals {
		w := want.Tiers[0].Intervals[i]
		if iv.Start != w.Start || iv.End != w.End || iv.Label != w.Label {
			t.Fatalf("interval %d: %+v, want %+v", i, iv, w)
		}
	}
	if g.Tiers[0].Intervals[1].Label != "" {
		t.Fatal("an unlabeled interval did not stay unlabeled")
	}
	if g.Tiers[1].Points[1].Sample != 9000 || g.Tiers[1].Points[1].Label != "-g" {
		t.Fatalf("points: %+v", g.Tiers[1].Points)
	}
	// written again, unchanged: no new revision, the same document
	res2, err := s.Write(ctx, k, g, 1, me, noCli)
	if err != nil || !res2.Unchanged || res2.Rev != 1 {
		t.Fatalf("writing the same document again: %+v, %v", res2, err)
	}
}

func TestAnEditKeepsTheIdsOfWhatItDidNotReplace(t *testing.T) {
	s, _ := open(t)
	k := key(t, "lamit")
	if _, err := s.Write(ctx, k, sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Get(ctx, k)
	before := r.Doc.Clone()
	// the page moves a boundary and relabels, and adds a landmark with no id
	d := r.Doc
	d.Tiers[0].Intervals[0].End, d.Tiers[0].Intervals[1].Start = 3500, 3500
	d.Tiers[0].Intervals[2].Label = "gatta"
	d.Tiers[1].Points = append(d.Tiers[1].Points, PointItem{Sample: 12000, Label: "+g"})
	if _, err := s.Write(ctx, k, d, r.Rev, me, noCli); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Get(ctx, k)
	if after.Rev != 2 {
		t.Fatalf("revision %d, want 2", after.Rev)
	}
	for i := range before.Tiers[0].Intervals {
		if after.Doc.Tiers[0].Intervals[i].ID != before.Tiers[0].Intervals[i].ID {
			t.Fatalf("interval %d lost its id", i)
		}
	}
	if after.Doc.ID != before.ID || after.Doc.Tiers[1].ID != before.Tiers[1].ID {
		t.Fatal("the document or a tier lost its id")
	}
	added := after.Doc.Tiers[1].Points[2]
	if !v7re.MatchString(added.ID) || added.ID == before.Tiers[1].Points[0].ID {
		t.Fatalf("the new landmark's id: %q", added.ID)
	}
}

func TestRevisionsConflictsAndHistory(t *testing.T) {
	s, root := open(t)
	k := key(t, "lamit")
	if _, err := s.Write(ctx, k, sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Get(ctx, k)
	d := r.Doc
	d.Tiers[0].Intervals[2].Label = "cane"
	if _, err := s.Write(ctx, k, d, 1, me, noCli); err != nil {
		t.Fatal(err)
	}
	// a stale base, and "create" over what exists: both are conflicts naming the current revision, and nothing changes
	for _, base := range []int64{1, 0} {
		d.Tiers[0].Intervals[2].Label = "stale"
		_, err := s.Write(ctx, k, d, base, me, noCli)
		var ce *object.ConflictError
		if !errors.Is(err, object.ErrConflict) || !errors.As(err, &ce) || ce.Current != 2 {
			t.Fatalf("base %d: %v", base, err)
		}
	}
	now, _ := s.Get(ctx, k)
	if now.Rev != 2 || now.Doc.Tiers[0].Intervals[2].Label != "cane" {
		t.Fatalf("a refused write changed the document: revision %d, %q", now.Rev, now.Doc.Tiers[0].Intervals[2].Label)
	}
	// the first revision is still there, and the history is in the corpus folder
	first, err := s.Revision(ctx, k, 1)
	if err != nil || first.Doc.Tiers[0].Intervals[2].Label != "gatto" {
		t.Fatalf("revision 1: %v", err)
	}
	if h, err := s.History(ctx, k, 10); err != nil || len(h) != 2 {
		t.Fatalf("history: %d, %v", len(h), err)
	}
	if st, err := os.Stat(filepath.Join(root, "003", ".xkl")); err != nil || !st.IsDir() {
		t.Fatalf("the history is not in the corpus folder beside the document: %v", err)
	}
}

func TestTheAudioAndTheTextGridAreNotTouched(t *testing.T) {
	s, root := open(t)
	names := []string{"003/MGDB_003_v1.wav", "003/MGDB_003_v1_LEXI.TextGrid"}
	type fp struct {
		body string
		mod  time.Time
	}
	was := map[string]fp{}
	for _, n := range names {
		b, _ := os.ReadFile(filepath.Join(root, n))
		st, _ := os.Stat(filepath.Join(root, n))
		was[n] = fp{string(b), st.ModTime()}
	}
	if _, err := s.Write(ctx, key(t, "lamit"), sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		b, _ := os.ReadFile(filepath.Join(root, n))
		st, _ := os.Stat(filepath.Join(root, n))
		if string(b) != was[n].body || !st.ModTime().Equal(was[n].mod) {
			t.Fatalf("%s was changed", n)
		}
	}
}

func TestSeveralVariantsOfOneRecordingCoexist(t *testing.T) {
	s, root := open(t)
	other := filepath.Join(root, "003", "MGDB_003_v10.wav") // a name that begins with the first's: it is another recording
	if err := os.WriteFile(other, []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"lamit", "timit", "lamit-anna"} {
		d := sample()
		d.Variant = &Variant{Label: v, Primary: v == "lamit"}
		if _, err := s.Write(ctx, key(t, v), d, 0, me, noCli); err != nil {
			t.Fatalf("%s: %v", v, err)
		}
	}
	ko, _ := Key("003/MGDB_003_v10.wav", "lamit")
	if _, err := s.Write(ctx, ko, sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	got, err := s.Variants(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"003/MGDB_003_v1.lamit-anna.annot.json", "003/MGDB_003_v1.lamit.annot.json", "003/MGDB_003_v1.timit.annot.json"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("variants of %s:\n got  %v\n want %v", rec, got, want)
	}
	// and the two never overwrite each other
	a, _ := s.Get(ctx, key(t, "timit"))
	b, _ := s.Get(ctx, key(t, "lamit"))
	if a.Doc.Variant.Label != "timit" || b.Doc.Variant.Label != "lamit" {
		t.Fatal("variants overwrote each other")
	}
}

func TestNoDocumentIsSaid(t *testing.T) {
	s, _ := open(t)
	if _, err := s.Get(ctx, key(t, "nothing")); !errors.Is(err, ErrNoDocument) {
		t.Fatalf("got %v", err)
	}
	if v, err := s.Variants(ctx, rec); err != nil || len(v) != 0 {
		t.Fatalf("variants of a recording with none: %v, %v", v, err)
	}
}

func TestPublishedSchemaIsTheJudgeOfStructure(t *testing.T) {
	s, _ := open(t)
	k := key(t, "lamit")
	for name, mutate := range map[string]func(*Document){
		"a v4 document id":      func(d *Document) { d.ID = "5b3f1c2e-1d4a-4f6b-9c8d-0123456789ab" },
		"an empty annotator":    nil, // set below
		"a variant label of 65": func(d *Document) { d.Variant.Label = strings.Repeat("x", 65) },
		"a tier with no name":   nil,
	} {
		d := sample()
		switch name {
		case "an empty annotator":
			// omitzero drops an empty annotator, so it is the absence the schema allows: written, not refused
			d.Annotator = ""
			if _, err := s.Write(ctx, key(t, "ok"), d, 0, me, noCli); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			continue
		case "a tier with no name":
			continue // Check says it first (TestCheck)
		}
		mutate(d)
		_, err := s.Write(ctx, k, d, 0, me, noCli)
		if !errors.Is(err, object.ErrInvalid) {
			t.Errorf("%s: %v, want a schema refusal", name, err)
		}
	}
	if _, err := s.Get(ctx, k); !errors.Is(err, ErrNoDocument) {
		t.Fatal("a refused document was stored")
	}
}

func TestParseRefusesAMemberNobodyKnows(t *testing.T) {
	good, _ := sample().Marshal()
	if _, err := Parse(good); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(good), `"annotator"`, `"anotator"`, 1)
	if _, err := Parse([]byte(bad)); err == nil {
		t.Fatal("a misspelt member was accepted")
	}
	badTier := strings.Replace(string(good), `"kind":"interval"`, `"kind":"span"`, 1)
	if _, err := Parse([]byte(badTier)); err == nil {
		t.Fatal("an unknown tier kind was accepted")
	}
}

func TestCheck(t *testing.T) {
	bad := map[string]func(*Document){
		"a gap":                       func(d *Document) { d.Tiers[0].Intervals[1].Start = 4100 },
		"an overlap":                  func(d *Document) { d.Tiers[0].Intervals[1].Start = 3900 },
		"the first not starting at 0": func(d *Document) { d.Tiers[0].Intervals[0].Start = 10 },
		"a zero-length interval":      func(d *Document) { d.Tiers[0].Intervals[0].End = 0; d.Tiers[0].Intervals[1].Start = 0 },
		"an interval after the end":   func(d *Document) { d.Tiers[0].Intervals[2].End = 16001 },
		"a point after the end":       func(d *Document) { d.Tiers[1].Points[1].Sample = 16001 },
		"a point before 0":            func(d *Document) { d.Tiers[1].Points[0].Sample = -1 },
		"points out of order":         func(d *Document) { d.Tiers[1].Points[0].Sample = 9500 },
		"a tier with no name":         func(d *Document) { d.Tiers[1].Name = " " },
		"an unknown kind":             func(d *Document) { d.Tiers[1].Kind = "span" },
		"points in an interval tier":  func(d *Document) { d.Tiers[0].Points = []PointItem{{Sample: 1}} },
		"no sample rate":              func(d *Document) { d.Recording.SampleRate = 0 },
		"a repeated id": func(d *Document) {
			d.Tiers[0].Intervals[0].ID, d.Tiers[0].Intervals[1].ID = "x", "x"
		},
		"a wrong schema": func(d *Document) { d.Schema = "xkl.annotation/2" },
	}
	for name, mutate := range bad {
		d := sample()
		d.Mint(nil)
		if err := d.Check(); err != nil {
			t.Fatalf("the good sample fails: %v", err)
		}
		mutate(d)
		err := d.Check()
		var ce *CheckError
		if !errors.As(err, &ce) || len(ce.Problems) == 0 {
			t.Errorf("%s: not refused", name)
		}
	}
	// what is allowed: two points at one instant, an interval tier that stops short of the end, a recording with nothing in it
	d := sample()
	d.Mint(nil)
	d.Tiers[1].Points = append(d.Tiers[1].Points, PointItem{Sample: 9000, Label: "x"})
	d.Tiers[0].Intervals[2].End = 15000
	if err := d.Check(); err != nil {
		t.Errorf("a tier that stops short, and two points at one instant: %v", err)
	}
	empty := &Document{Schema: SchemaID, Recording: Recording{Name: "x", SampleRate: 16000}}
	if err := empty.Check(); err != nil {
		t.Errorf("a recording with no tiers: %v", err)
	}
	// and Write refuses a gap before the object service is asked
	s, _ := open(t)
	g := sample()
	g.Tiers[0].Intervals[1].Start = 4100
	if _, err := s.Write(ctx, key(t, "gap"), g, 0, me, noCli); !errors.As(err, new(*CheckError)) {
		t.Fatalf("a gap was written: %v", err)
	}
}

func TestMint(t *testing.T) {
	src := &uuid7.Source{}
	d := sample()
	d.Tiers[0].Intervals[0].ID = "keep-me"
	d.Mint(src)
	if d.Tiers[0].Intervals[0].ID != "keep-me" {
		t.Fatal("an id that was there was replaced")
	}
	seen := map[string]bool{}
	var all []string
	all = append(all, d.ID, d.Tiers[0].ID, d.Tiers[1].ID, d.Tiers[0].Intervals[1].ID, d.Tiers[0].Intervals[2].ID, d.Tiers[1].Points[0].ID, d.Tiers[1].Points[1].ID)
	for _, id := range all {
		if !v7re.MatchString(id) || seen[id] {
			t.Fatalf("%q is repeated or not a UUIDv7", id)
		}
		seen[id] = true
	}
	if d.Schema != SchemaID {
		t.Fatal("Mint did not set the schema member")
	}
}

func TestAnUpdateIsTheSameDocument(t *testing.T) {
	s, _ := open(t)
	k := key(t, "lamit")
	if _, err := s.Write(ctx, k, sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Get(ctx, k)
	// built afresh by the page, with no id: it is given the stored one
	d := sample()
	d.Tiers[0].Intervals[2].Label = "cane"
	if _, err := s.Write(ctx, k, d, r.Rev, me, noCli); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Get(ctx, k)
	if after.Doc.ID != r.Doc.ID {
		t.Fatalf("an update with no id changed the document's identity: %s became %s", r.Doc.ID, after.Doc.ID)
	}
	// another document's id is refused, and nothing is written
	other := sample()
	other.ID = "0190a1c2-5b3e-7000-8000-00000000abcd"
	_, err := s.Write(ctx, k, other, after.Rev, me, noCli)
	if !errors.Is(err, ErrOtherDocument) {
		t.Fatalf("got %v", err)
	}
	if now, _ := s.Get(ctx, k); now.Rev != after.Rev {
		t.Fatal("a refused update was written")
	}
}

func TestADeletedRevisionIsNotADocument(t *testing.T) {
	s, _ := open(t)
	k := key(t, "lamit")
	if _, err := s.Write(ctx, k, sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Delete(ctx, k, 1, me, noCli); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Revision(ctx, k, 2); !errors.Is(err, ErrNoDocument) {
		t.Fatalf("the deletion marker was read as a document: %v", err)
	}
	if r, err := s.Revision(ctx, k, 1); err != nil || r.Doc.Tiers[0].Name != "words" {
		t.Fatalf("the revision before the deletion: %v", err)
	}
}

func TestCloneSharesNothing(t *testing.T) {
	d := sample()
	d.Tiers[0].Intervals[0].Attributes = []Attribute{{Key: "k", Value: "v"}}
	d.Tiers[1].Points[0].Attributes = []Attribute{{Key: "k", Value: "v"}}
	c := d.Clone()
	c.Tiers[0].Intervals[0].Attributes[0].Value = "z"
	c.Tiers[1].Points[0].Attributes[0].Value = "z"
	c.Tiers[0].Intervals[0].Label = "z"
	if d.Tiers[0].Intervals[0].Attributes[0].Value != "v" || d.Tiers[1].Points[0].Attributes[0].Value != "v" || d.Tiers[0].Intervals[0].Label != "il" {
		t.Fatal("the clone shares memory with the original")
	}
}

func TestParseSaysWhenItemsAreMissing(t *testing.T) {
	_, err := Parse([]byte(`{"schema":"xkl.annotation/1","id":"x","recording":{"name":"n","sample_rate":1,"total_samples":0},"tiers":[{"id":"t","name":"words","kind":"interval"}]}`))
	if err == nil || !strings.Contains(err.Error(), `no "items"`) {
		t.Fatalf("got %v", err)
	}
}

func TestOneBadIntervalIsSaidOnce(t *testing.T) {
	d := sample()
	d.Mint(nil)
	// [0,4000) [4000,4000) [4000,16000): one interval has no length, the one after it is fine
	d.Tiers[0].Intervals[1].End = 4000
	d.Tiers[0].Intervals[2].Start = 4000
	err := d.Check()
	var ce *CheckError
	if !errors.As(err, &ce) || len(ce.Problems) != 1 {
		t.Fatalf("want exactly one problem, got %v", err)
	}
	// [0,100) [150,120) [120,200): the second has no length; the third starts where the second says it ends
	d.Recording.TotalSamples = 200
	d.Tiers[1].Points = nil
	d.Tiers[0].Intervals = []IntervalItem{{Start: 0, End: 100}, {Start: 150, End: 120}, {Start: 120, End: 200}}
	if err := d.Check(); !errors.As(err, &ce) || len(ce.Problems) != 1 {
		t.Fatalf("a bad interval in the middle: %v", err)
	}
	d.Tiers[0].Intervals[0].Start = -5
	err = d.Check()
	if !errors.As(err, &ce) || !strings.Contains(ce.Problems[0].Message, "before the recording") {
		t.Fatalf("a negative start: %v", err)
	}
}

func TestCheckTheTiersFitTogether(t *testing.T) {
	bad := map[string]func(*Document){
		"an interval tier with no interval":      func(d *Document) { d.Tiers[0].Intervals = nil },
		"a parent that is not in the document":   func(d *Document) { d.Tiers[1].ParentTierID = "0190a1c2-5b3e-7000-8000-00000000dead" },
		"a tier that is its own parent":          func(d *Document) { d.Tiers[1].ParentTierID = d.Tiers[1].ID },
		"a modification of nothing":              func(d *Document) { d.Tiers[1].Role = "modification" },
		"a modifies that is not in the document": func(d *Document) { d.Tiers[1].ModifiesTierID = "0190a1c2-5b3e-7000-8000-00000000dead" },
	}
	for name, mutate := range bad {
		d := sample()
		d.Mint(nil)
		mutate(d)
		if d.Check() == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	d := sample()
	d.Mint(nil)
	d.Tiers[1].ParentTierID = d.Tiers[0].ID
	d.Tiers[1].Role, d.Tiers[1].ModifiesTierID = "modification", d.Tiers[0].ID
	if err := d.Check(); err != nil {
		t.Errorf("references to another tier of the document: %v", err)
	}
}

func TestVariantsStaysOutOfTheServersArea(t *testing.T) {
	s, root := open(t)
	if _, err := s.Write(ctx, key(t, "lamit"), sample(), 0, me, noCli); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "003", ".xkl")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Variants(ctx, "003/.xkl/history/foo.wav"); !errors.Is(err, object.ErrReservedKey) {
		t.Fatalf("a listing inside the server's area: %v", err)
	}
	if _, err := s.Variants(ctx, "003/MGDB_003_v1"); err == nil {
		t.Fatal("a recording without its extension was accepted")
	}
}

func TestWhichFilesBelongToWhichRecording(t *testing.T) {
	for _, c := range []struct {
		name, file string
		want       bool
	}{
		{"speaker", "speaker.lamit.annot.json", true},
		{"speaker", "speaker.1.default.annot.json", false}, // that is recording "speaker.1"'s
		{"speaker.1", "speaker.1.default.annot.json", true},
		{"speaker", "speaker2.lamit.annot.json", false},
		{"speaker", "speaker.lamit.json", false},
		{"speaker", "speaker.bad variant.annot.json", false},
		{"speaker", "speaker..annot.json", false},
	} {
		if got := IsVariantFile(c.name, c.file); got != c.want {
			t.Errorf("%s / %s: %v, want %v", c.name, c.file, got, c.want)
		}
	}
}
