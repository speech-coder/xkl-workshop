package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func one() Snapshot {
	c := int64(4800)
	return Snapshot{Format: Format, Name: "Workspace", Columns: "auto", Active: 1, Cards: []Card{
		{Recording: "a.wav", ViewStart: 0, SamplesPerPixel: 12.5, Tracks: []string{"spectrogram", "f0"}},
		{Recording: "sub/b.wav", Level: "b.lamit.annot.json", Cursor: &c, ViewStart: 1000, SamplesPerPixel: 3, Tracks: []string{}},
	}}
}

func TestASnapshotIsKeptAndReadBackAsItWas(t *testing.T) {
	st := Open(filepath.Join(t.TempDir(), "workspaces"))
	if err := st.Save(one()); err != nil {
		t.Fatal(err)
	}
	got, err := st.Current()
	if err != nil || got == nil {
		t.Fatalf("current: %v %v", got, err)
	}
	if got.Name != "Workspace" || len(got.Cards) != 2 || got.Active != 1 || got.Cards[1].Level != "b.lamit.annot.json" || *got.Cards[1].Cursor != 4800 || got.Cards[0].Cursor != nil || got.Cards[0].SamplesPerPixel != 12.5 || got.Cards[0].Tracks[1] != "f0" {
		t.Fatalf("read back %+v", got)
	}
}

func TestNothingKeptIsNotAnError(t *testing.T) {
	st := Open(filepath.Join(t.TempDir(), "none"))
	if got, err := st.Current(); got != nil || err != nil {
		t.Fatalf("no folder: %v %v", got, err)
	}
	if got, err := st.Load("Nothing"); got != nil || err != nil {
		t.Fatalf("no file: %v %v", got, err)
	}
}

func TestTheFileIsTheirsAloneAndLeavesNoTemporaryFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "workspaces")
	st := Open(dir)
	for range 3 {
		if err := st.Save(one()); err != nil {
			t.Fatal(err)
		}
	}
	es, _ := os.ReadDir(dir)
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
		if info, _ := e.Info(); info.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v", e.Name(), info.Mode().Perm())
		}
	}
	if strings.Join(names, ",") != ".current,Workspace.json" {
		t.Fatalf("the folder holds %v", names)
	}
}

func TestASaveReplacesTheOldOneWhole(t *testing.T) {
	st := Open(t.TempDir())
	s := one()
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	s.Cards = s.Cards[:1]
	s.Active = 0
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	got, _ := st.Current()
	if len(got.Cards) != 1 {
		t.Fatalf("%d cards", len(got.Cards))
	}
}

func TestWhatCannotBeKeptIsRefusedAndSaysWhy(t *testing.T) {
	bad := map[string]func(*Snapshot){
		"format":                     func(s *Snapshot) { s.Format = "other/1" },
		"a name":                     func(s *Snapshot) { s.Name = "" },
		"a slash":                    func(s *Snapshot) { s.Name = "a/b" },
		"a dot":                      func(s *Snapshot) { s.Name = ".current" },
		"a long name":                func(s *Snapshot) { s.Name = strings.Repeat("x", 81) },
		"a long name in bytes":       func(s *Snapshot) { s.Name = strings.Repeat("\U0001F600", 60) },
		"a trailing dot":             func(s *Snapshot) { s.Name = "work." },
		"a device":                   func(s *Snapshot) { s.Name = "nul" },
		"a device with an extension": func(s *Snapshot) { s.Name = "Com3.backup" },
		"a printer":                  func(s *Snapshot) { s.Name = "LPT9" },
		"columns":                    func(s *Snapshot) { s.Columns = "5" },
		"too many views":             func(s *Snapshot) { s.Cards = make([]Card, MaxCards+1); s.Active = 0 },
		"active":                     func(s *Snapshot) { s.Active = 2 },
		"a negative":                 func(s *Snapshot) { s.Cards[0].ViewStart = -1 },
		"a long name of a recording": func(s *Snapshot) { s.Cards[0].Recording = strings.Repeat("r", MaxText+1) },
		"a track":                    func(s *Snapshot) { s.Cards[0].Tracks = []string{""} },
	}
	for what, change := range bad {
		s := one()
		change(&s)
		if why := s.Check(); why == "" {
			t.Errorf("%s was accepted", what)
		}
		if err := Open(t.TempDir()).Save(s); err == nil {
			t.Errorf("%s was saved", what)
		}
	}
	if why := one().Check(); why != "" {
		t.Fatalf("the good one is refused: %s", why)
	}
}

func TestDecodeIsStrict(t *testing.T) {
	good := `{"format":"xkl.workspace/1","name":"W","columns":"auto","active":0,"cards":[]}`
	if _, err := Decode([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for what, doc := range map[string]string{
		"an unknown member": `{"format":"xkl.workspace/1","name":"W","columns":"auto","active":0,"cards":[],"extra":1}`,
		"a repeated member": `{"format":"xkl.workspace/1","name":"W","name":"X","columns":"auto","active":0,"cards":[]}`,
		"trailing text":     good + ` {}`,
		"not json":          `workspace`,
	} {
		if _, err := Decode([]byte(doc)); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
}

func TestAFileThatIsDamagedIsAnErrorThatSaysWhich(t *testing.T) {
	dir := t.TempDir()
	st := Open(dir)
	if err := st.Save(one()); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "Workspace.json"), []byte("{broken"), 0o600)
	if _, err := st.Current(); err == nil || !strings.Contains(err.Error(), "Workspace.json") {
		t.Fatalf("got %v", err)
	}
	_ = os.WriteFile(filepath.Join(dir, ".current"), []byte("../x\n"), 0o600)
	if _, err := st.Current(); err == nil {
		t.Fatal("a pointer out of the folder was followed")
	}
}

func TestNamesThatLookLikeDevicesButAreNotAreKept(t *testing.T) {
	for _, name := range []string{"Workspace", "console", "nulls", "COM10", "COM", "LPT0", "com0", "my.workspace", "Lecture 1", "Tønsberg ☂"} {
		if why := ValidName(name); why != "" {
			t.Errorf("%q: %s", name, why)
		}
	}
}
