package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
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

func TestTheF0LaneDefaultsAndKeys(t *testing.T) {
	d := Defaults().UI.Annotation.F0
	if d.HeightFactor != 2 || d.Range.Preset != "auto" || d.FloorHz != 50 || d.CeilingHz != 500 {
		t.Fatalf("%+v", d)
	}
	s, err := Parse([]byte("ui:\n  annotation:\n    f0:\n      height_factor: 3\n      range: [60, 400]\n"), "c.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f := s.UI.Annotation.F0
	if f.HeightFactor != 3 || f.Range.Preset != "" || f.Range.Hz != [2]float64{60, 400} || f.FloorHz != 50 {
		t.Fatalf("%+v", f)
	}
	s, err = Parse([]byte("ui:\n  annotation:\n    f0:\n      range: high\n"), "c.yaml")
	if err != nil || s.UI.Annotation.F0.Range.Preset != "high" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestABadF0KeyIsNamedNotClamped(t *testing.T) {
	for in, want := range map[string]string{
		"height_factor: 0.5":           "height_factor",
		"height_factor: 5":             "height_factor", // above the default maximum of 4
		"max_height_factor: 9":         "max_height_factor",
		"range: wide":                  "range",
		"range: [300, 100]":            "range",
		"range: [1, 2, 3]":             "two",
		"floor_hz: 600":                "floor_hz",
		"ceiling_hz: 5000":             "ceiling_hz",
		"height_factor: 2\n      x: 1": "x",
	} {
		_, err := Parse([]byte("ui:\n  annotation:\n    f0:\n      "+in+"\n"), "c.yaml")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v (want it to name %q)", in, err, want)
		}
	}
}

func TestTheF0RangeIsWrittenAsANameOrAPair(t *testing.T) {
	a, _ := F0Range{Preset: "mid"}.MarshalJSON()
	b, _ := F0Range{Hz: [2]float64{60, 400}}.MarshalJSON()
	if string(a) != `"mid"` || string(b) != `[60,400]` {
		t.Fatalf("%s %s", a, b)
	}
}

func TestTheBoundaryLinesDefaultsKeysAndBadValues(t *testing.T) {
	d := Defaults().UI.Annotation.BoundaryLines
	if !d.Enabled || d.Alpha != 0.45 || d.AlphaNear != 0.8 || d.MinSpacingPx != 4 || d.ThicknessPx != 1 {
		t.Fatalf("%+v", d)
	}
	s, err := Parse([]byte("ui:\n  annotation:\n    boundary_lines:\n      enabled: false\n      alpha: 0.3\n"), "c.yaml")
	if err != nil || s.UI.Annotation.BoundaryLines.Enabled || s.UI.Annotation.BoundaryLines.Alpha != 0.3 || s.UI.Annotation.BoundaryLines.MinSpacingPx != 4 {
		t.Fatalf("%+v %v", s.UI.Annotation.BoundaryLines, err)
	}
	for in, want := range map[string]string{"alpha: 0": "alpha", "alpha: 1.5": "alpha", "alpha_near: -1": "alpha_near", "min_spacing_px: 0": "min_spacing_px", "thickness_px: 9": "thickness_px", "enabled: maybe": "maybe"} {
		_, err := Parse([]byte("ui:\n  annotation:\n    boundary_lines:\n      "+in+"\n"), "c.yaml")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestTheHoverDurationUnit(t *testing.T) {
	if Defaults().UI.Annotation.Hover.DurationUnit != "auto" {
		t.Fatal("default")
	}
	for _, ok := range []string{"auto", "ms", "s"} {
		s, err := Parse([]byte("ui:\n  annotation:\n    hover:\n      duration_unit: "+ok+"\n"), "c.yaml")
		if err != nil || s.UI.Annotation.Hover.DurationUnit != ok {
			t.Errorf("%s: %+v %v", ok, s, err)
		}
	}
	for _, bad := range []string{"minutes", `""`, "MS", "Auto"} {
		s, err := Parse([]byte("ui:\n  annotation:\n    hover:\n      duration_unit: "+bad+"\n"), "c.yaml")
		if err == nil || !strings.Contains(err.Error(), "duration_unit") {
			t.Errorf("%s: %v", bad, err)
		}
		if !reflect.DeepEqual(s, Defaults()) {
			t.Errorf("%s: the defaults come back with the error, got %+v", bad, s)
		}
	}
}

func TestTheHoverTipOverTheSignalIsOnAndCanBeTurnedOff(t *testing.T) {
	h := Defaults().UI.Annotation.Hover
	if !h.OverSignal || !h.ShadeSpan {
		t.Fatalf("%+v", h)
	}
	s, err := Parse([]byte("ui:\n  annotation:\n    hover:\n      over_signal: false\n"), "c.yaml")
	if err != nil || s.UI.Annotation.Hover.OverSignal || !s.UI.Annotation.Hover.ShadeSpan || s.UI.Annotation.Hover.DurationUnit != "auto" {
		t.Fatalf("%+v %v", s.UI.Annotation.Hover, err)
	}
}

func TestTheLongestRecordingDefaultsToThirtyMinutesAndBadValuesAreNamed(t *testing.T) {
	if Defaults().UI.Source.MaxRecordMinutes != 30 {
		t.Fatalf("default %d, want 30 (design 20, §3.3a)", Defaults().UI.Source.MaxRecordMinutes)
	}
	s, err := Parse([]byte("ui:\n  zoom: 1.2\n"), "c.yaml")
	if err != nil || s.UI.Source.MaxRecordMinutes != 30 {
		t.Errorf("a file that leaves it out has %d, %v", s.UI.Source.MaxRecordMinutes, err)
	}
	for _, ok := range []string{"1", "10", "60"} {
		s, err := Parse([]byte("ui:\n  source:\n    max_record_minutes: "+ok+"\n"), "c.yaml")
		if err != nil || strconv.Itoa(s.UI.Source.MaxRecordMinutes) != ok {
			t.Errorf("%s: %+v %v", ok, s.UI.Source, err)
		}
	}
	for _, bad := range []string{"0", "-5", "61", "soon"} {
		s, err := Parse([]byte("ui:\n  source:\n    max_record_minutes: "+bad+"\n"), "c.yaml")
		// a word is the YAML reader's own complaint (with the line); a number out of range is named
		if err == nil || (bad != "soon" && !strings.Contains(err.Error(), "max_record_minutes")) {
			t.Errorf("%s: %v", bad, err)
		}
		if !reflect.DeepEqual(s, Defaults()) {
			t.Errorf("%s: the defaults come back with the error, got %+v", bad, s)
		}
	}
}
