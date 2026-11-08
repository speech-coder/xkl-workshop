package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestNoFileIsTheDefaultsAndAutosaveIsOff(t *testing.T) {
	for _, file := range []string{"", filepath.Join(t.TempDir(), "none.yaml")} {
		s, err := Load(file)
		if err != nil {
			t.Fatal(err)
		}
		if s.Autosave.Enabled || s.Autosave.Seconds != DefaultAutosaveSeconds {
			t.Fatalf("%q: %+v", file, s)
		}
	}
}

func TestAKeyLeftOutKeepsItsDefault(t *testing.T) {
	s, err := Parse([]byte("autosave:\n  enabled: true\n"), "c.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Autosave.Enabled || s.Autosave.Seconds != DefaultAutosaveSeconds {
		t.Fatalf("%+v", s)
	}
	s, err = Parse([]byte("autosave:\n  seconds: 12\n"), "c.yaml")
	if err != nil || s.Autosave.Enabled || s.Autosave.Seconds != 12 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestAnEmptyFileIsTheDefaults(t *testing.T) {
	s, err := Parse(nil, "c.yaml")
	if err != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestWhatIsWrongIsAnErrorNamingTheFileWithTheDefaultsBack(t *testing.T) {
	for name, body := range map[string]string{
		"unknown key":    "autosav:\n  enabled: true\n",
		"unknown nested": "autosave:\n  enable: true\n",
		"wrong type":     "autosave:\n  enabled: maybe\n",
		"zero delay":     "autosave:\n  seconds: 0\n",
		"huge delay":     "autosave:\n  seconds: 99999\n",
		"not yaml":       "autosave: [",
		"two documents":  "autosave: {enabled: true}\n---\nautosave: {enabled: false}\n",
		"bad second":     "autosave: {enabled: true}\n---\n: [",
	} {
		s, err := Parse([]byte(body), "my.yaml")
		if err == nil || !strings.Contains(err.Error(), "my.yaml") {
			t.Errorf("%s: err = %v", name, err)
		}
		if !reflect.DeepEqual(s, Defaults()) {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestLoadReadsTheFileAndReportsOneThatIsWrong(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	if err := os.WriteFile(good, []byte("autosave: {enabled: true, seconds: 2}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(good); err != nil || !s.Autosave.Enabled || s.Autosave.Seconds != 2 {
		t.Fatalf("%+v %v", s, err)
	}
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("zoom: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "bad.yaml") {
		t.Fatalf("%v", err)
	}
	if _, err := Load(dir); err == nil { // a folder, not a file: not "no file"
		t.Fatal("a folder read as settings")
	}
}

func TestUISizeIsNotChosenUntilTheFileSaysSo(t *testing.T) {
	s, err := Parse(nil, "c.yaml")
	if err != nil || s.UI.Zoom != 0 || s.UI.FontSize != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	s, err = Parse([]byte("ui:\n  zoom: 1.5\n  font_size: 18\n"), "c.yaml")
	if err != nil || s.UI.Zoom != 1.5 || s.UI.FontSize != 18 {
		t.Fatalf("%+v %v", s, err)
	}
	// each alone leaves the other not chosen
	s, err = Parse([]byte("ui:\n  zoom: 2\n"), "c.yaml")
	if err != nil || s.UI.Zoom != 2 || s.UI.FontSize != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	s, err = Parse([]byte("ui:\n  font_size: 20\n"), "c.yaml")
	if err != nil || s.UI.Zoom != 0 || s.UI.FontSize != 20 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestUISizeOutOfRangeOrMisspeltIsAnError(t *testing.T) {
	for in, want := range map[string]string{
		"ui:\n  zoom: 0.4\n":      "ui.zoom",
		"ui:\n  zoom: 4.5\n":      "ui.zoom",
		"ui:\n  zoom: -1\n":       "ui.zoom",
		"ui:\n  font_size: 7\n":   "ui.font_size",
		"ui:\n  font_size: 33\n":  "ui.font_size",
		"ui:\n  font_size: -12\n": "ui.font_size",
		"ui:\n  fontsize: 12\n":   "fontsize",
	} {
		s, err := Parse([]byte(in), "c.yaml")
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "c.yaml") || !reflect.DeepEqual(s, Defaults()) {
			t.Errorf("%q: %+v %v", in, s, err)
		}
	}
	// the limits themselves are allowed
	for _, in := range []string{"ui:\n  zoom: 0.5\n", "ui:\n  zoom: 4\n", "ui:\n  font_size: 8\n", "ui:\n  font_size: 32\n"} {
		if _, err := Parse([]byte(in), "c.yaml"); err != nil {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestTheAnnotatorIsANameSetOnce(t *testing.T) {
	s, err := Parse([]byte("annotator: A. Rossi\n"), "c.yaml")
	if err != nil || s.Annotator != "A. Rossi" {
		t.Fatalf("%+v %v", s, err)
	}
	if d, _ := Parse(nil, "c.yaml"); d.Annotator != "" {
		t.Fatalf("not set is %q", d.Annotator)
	}
	for name, src := range map[string]string{
		"a name of 201":         "annotator: " + strings.Repeat("x", 201) + "\n",
		"a name on two lines":   "annotator: \"a\\nb\"\n",
		"a name that is a list": "annotator: [a]\n",
	} {
		if _, err := Parse([]byte(src), "c.yaml"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := Parse([]byte("annotator: "+strings.Repeat("é", 200)+"\n"), "c.yaml"); err != nil {
		t.Errorf("200 characters: %v", err)
	}
}

func TestTracksAreAllUntilTheFileChoosesSome(t *testing.T) {
	// No file, and a file that does not mention them: every track, as the page was before the menu.
	if s := Defaults(); !slices.Equal(s.UI.Tracks, Tracks) {
		t.Fatalf("defaults: %v", s.UI.Tracks)
	}
	s, err := Parse([]byte("ui:\n  zoom: 1.5\n"), "c.yaml")
	if err != nil || !slices.Equal(s.UI.Tracks, Tracks) {
		t.Fatalf("a file without ui.tracks: %v %v", s.UI.Tracks, err)
	}
	// A list replaces the default whole, it is not added to it.
	s, err = Parse([]byte("ui:\n  tracks: [spectrogram, f0]\n"), "c.yaml")
	if err != nil || !slices.Equal(s.UI.Tracks, []string{"spectrogram", "f0"}) {
		t.Fatalf("a list: %v %v", s.UI.Tracks, err)
	}
	// An empty list is a choice too: the waveform alone, not "nothing said".
	s, err = Parse([]byte("ui:\n  tracks: []\n"), "c.yaml")
	if err != nil || s.UI.Tracks == nil || len(s.UI.Tracks) != 0 {
		t.Fatalf("an empty list: %#v %v", s.UI.Tracks, err)
	}
	// The waveform may be named; it means nothing.
	if _, err := Parse([]byte("ui:\n  tracks: [waveform, energy]\n"), "c.yaml"); err != nil {
		t.Fatalf("waveform: %v", err)
	}
}

func TestATrackNobodyKnowsIsAnErrorNamingIt(t *testing.T) {
	for in, want := range map[string]string{
		"ui:\n  tracks: [pitch]\n":               `"pitch"`,
		"ui:\n  tracks: [energy, Spectrogram]\n": `"Spectrogram"`,
		"ui:\n  tracks: spectrogram\n":           "line 2",
	} {
		s, err := Parse([]byte(in), "c.yaml")
		if err == nil || !strings.Contains(err.Error(), want) || !slices.Equal(s.UI.Tracks, Tracks) {
			t.Errorf("%q: %v (%v)", in, err, s.UI.Tracks)
		}
	}
	// The message says what the names are.
	_, err := Parse([]byte("ui:\n  tracks: [pitch]\n"), "c.yaml")
	if err == nil || !strings.Contains(err.Error(), "annotations") {
		t.Errorf("it should list the tracks: %v", err)
	}
}
