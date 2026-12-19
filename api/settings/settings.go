// Package settings reads the user's own preferences, one YAML file (`~/.config/mxklab/config.yaml`).
//
// Like the annotation schema (W55) it is read into a struct with strict keys: a key nobody knows is an error that
// names the file and the line, never skipped, because a typo ("autosav") would otherwise be a preference silently
// not kept. A file that does not exist is not an error: every preference has a default, and the default is the
// behaviour before there was a file.
package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// FileName is the settings file in the user's config folder for the app.
const FileName = "config.yaml"

// Limits on the delay, so a typo is not a behaviour: 0 would save on every keystroke, a day would be no autosave.
const (
	MinAutosaveSeconds = 1
	MaxAutosaveSeconds = 3600
)

// Limits on the interface's size. Zoom is the desktop shell's page zoom (0 is automatic, from the screen); font size
// is the root font size in pixels (0 is the page's own, 16): the page's text is in rem, so it scales with it.
const (
	MinZoom     = 0.5
	MaxZoom     = 4.0
	MinFontSize = 8
	MaxFontSize = 32
)

// DefaultAutosaveSeconds is how long after the last change an autosave waits.
const DefaultAutosaveSeconds = 5

// Settings is what the page and the shell read. Add a preference here with its default in Defaults.
type Settings struct {
	Autosave Autosave `yaml:"autosave" json:"autosave"`
	UI       UI       `yaml:"ui" json:"ui"`
	// Annotator is who the person is, set once, and written into the header of every annotation they make (W84): a name
	// they chose, not a login. Empty is not set, and the annotation then says nobody.
	Annotator string `yaml:"annotator" json:"annotator"`
}

// MaxAnnotatorLen bounds the name (the annotation schema allows 200 characters in a name).
const MaxAnnotatorLen = 200

// UI is how big the interface is drawn, for a screen that does not scale it for the person at it. Both default to
// "not chosen": the zoom is then the shell's automatic one, the font size the page's own. The desktop's `-zoom`
// flag wins over Zoom. Zoom is read when the app starts; FontSize when focus next returns to the window.
//
// Tracks is which tracks a new view shows (design 15, §4): the page offers the same tracks in a menu, and this is where
// that menu starts. A file that leaves it out gets every track; `tracks: []` is the waveform alone, which every view
// has. The names are Tracks.
//
// Annotation is how the annotation lanes and the signal tracks beside them are drawn (design 19, §4).
type UI struct {
	Zoom       float64    `yaml:"zoom" json:"zoom"`
	FontSize   float64    `yaml:"font_size" json:"font_size"`
	Tracks     []string   `yaml:"tracks" json:"tracks"`
	Annotation Annotation `yaml:"annotation" json:"annotation"`
	Source     Source     `yaml:"source" json:"source"`
}

// Source is `ui.source`, the Source component (design 20). MaxRecordMinutes is how long a take may be before it stops by itself (§3.3a):
// 1 to 60, 30 if the file leaves it out.
type Source struct {
	MaxRecordMinutes int `yaml:"max_record_minutes" json:"max_record_minutes"`
}

// DefaultMaxRecordMinutes is the longest take when the file says nothing; MaxMaxRecordMinutes is the most it may be set to. The page holds the
// take as 16-bit samples: at 48 kHz, mono, 60 minutes is about 345 MB, and about twice that for a moment while the file's Blob is made
// (the page's own limit, ui/src/lib/tiers/recording.ts, is the same and a test keeps the two in step).
const (
	DefaultMaxRecordMinutes = 30
	MaxMaxRecordMinutes     = 60
)

func (s Source) validate() error {
	if s.MaxRecordMinutes < 1 || s.MaxRecordMinutes > MaxMaxRecordMinutes {
		return fmt.Errorf("ui.source.max_record_minutes is %d: give whole minutes from 1 to %d", s.MaxRecordMinutes, MaxMaxRecordMinutes)
	}
	return nil
}

// Annotation holds the keys of `ui.annotation`. Design 19 adds the boundary lines and the hover tip to it in
// later steps; the F0 lane is the first.
type Annotation struct {
	F0            F0            `yaml:"f0" json:"f0"`
	BoundaryLines BoundaryLines `yaml:"boundary_lines" json:"boundary_lines"`
	Hover         Hover         `yaml:"hover" json:"hover"`
}

// Hover is the label that shows under the pointer (design 19, §3). DurationUnit is how an interval's length is
// written in it: "auto" (milliseconds, then seconds from 1000 ms), "ms" or "s".
type Hover struct {
	DurationUnit string `yaml:"duration_unit" json:"duration_unit"`
	// OverSignal shows a tip while the pointer is over a signal track (the waveform, spectrogram, F0 or energy): the time,
	// what the track has there, and the item of the chosen lane under the pointer (W137); ShadeSpan shades that item's span
	// over them.
	OverSignal bool `yaml:"over_signal" json:"over_signal"`
	ShadeSpan  bool `yaml:"shade_span" json:"shade_span"`
}

func (h Hover) validate() error {
	switch h.DurationUnit {
	case "auto", "ms", "s":
		return nil
	}
	return fmt.Errorf("ui.annotation.hover.duration_unit is %q: use auto, ms or s", h.DurationUnit)
}

// BoundaryLines is the thin line drawn from each boundary of the chosen lane over the signal tracks (design 19, §1).
// Alpha is how opaque (0 to 1), AlphaNear the one nearest the cursor; MinSpacingPx the width of the cells of time the
// lines are thinned by (the first boundary in each cell is drawn, so two lines in neighbouring cells may be closer); ThicknessPx in CSS pixels. Enabled false chooses and highlights a lane without the lines.
type BoundaryLines struct {
	Enabled      bool    `yaml:"enabled" json:"enabled"`
	Alpha        float64 `yaml:"alpha" json:"alpha"`
	AlphaNear    float64 `yaml:"alpha_near" json:"alpha_near"`
	MinSpacingPx float64 `yaml:"min_spacing_px" json:"min_spacing_px"`
	ThicknessPx  float64 `yaml:"thickness_px" json:"thickness_px"`
}

func (b BoundaryLines) validate() error {
	if !(b.Alpha > 0 && b.Alpha <= 1) {
		return fmt.Errorf("ui.annotation.boundary_lines.alpha is %v: it must be above 0 and at most 1", b.Alpha)
	}
	if !(b.AlphaNear > 0 && b.AlphaNear <= 1) {
		return fmt.Errorf("ui.annotation.boundary_lines.alpha_near is %v: it must be above 0 and at most 1", b.AlphaNear)
	}
	if !(b.MinSpacingPx >= 1 && b.MinSpacingPx <= 50) {
		return fmt.Errorf("ui.annotation.boundary_lines.min_spacing_px is %v: it must be 1 to 50", b.MinSpacingPx)
	}
	if !(b.ThicknessPx >= 0.5 && b.ThicknessPx <= 4) {
		return fmt.Errorf("ui.annotation.boundary_lines.thickness_px is %v: it must be 0.5 to 4", b.ThicknessPx)
	}
	return nil
}

// F0 is the pitch lane (design 19, §2). HeightFactor is how many times the energy lane's height it is drawn
// (default 2, at most MaxHeightFactor). Range is what the y axis spans: "auto" is the voiced values of the whole
// recording limited to FloorHz..CeilingHz (which apply to auto only), "low", "mid" and "high" are 50-300,
// 75-500 and 100-800 Hz, and a pair [lo, hi] is that.
type F0 struct {
	HeightFactor    float64 `yaml:"height_factor" json:"height_factor"`
	MaxHeightFactor float64 `yaml:"max_height_factor" json:"max_height_factor"`
	Range           F0Range `yaml:"range" json:"range"`
	FloorHz         float64 `yaml:"floor_hz" json:"floor_hz"`
	CeilingHz       float64 `yaml:"ceiling_hz" json:"ceiling_hz"`
}

// Limits of the F0 lane's keys, so that a typo is not a lane of no height or an axis of no span.
const (
	DefaultF0HeightFactor    = 2.0
	DefaultF0MaxHeightFactor = 4.0
	AbsMaxF0HeightFactor     = 8.0
	DefaultF0FloorHz         = 50.0
	DefaultF0CeilingHz       = 500.0
	MaxF0Hz                  = 2000.0
)

// F0Presets are the speaker classes a range may name, in Hz.
var F0Presets = map[string][2]float64{"low": {50, 300}, "mid": {75, 500}, "high": {100, 800}}

// F0Range is "auto", a preset's name, or a pair of Hz. It is written to the page as the string or the pair.
type F0Range struct {
	Preset string     // "auto", "low", "mid", "high", or "" for a pair
	Hz     [2]float64 // the pair, when Preset is ""
}

// UnmarshalYAML reads a scalar (a name) or a sequence of two numbers.
func (r *F0Range) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		var name string
		if err := n.Decode(&name); err != nil {
			return err
		}
		if _, ok := F0Presets[name]; !ok && name != "auto" {
			return fmt.Errorf("line %d: ui.annotation.f0.range is %q: use auto, low, mid, high or a pair [lo, hi] in Hz", n.Line, name)
		}
		*r = F0Range{Preset: name}
	case yaml.SequenceNode:
		var hz []float64
		if err := n.Decode(&hz); err != nil {
			return err
		}
		if len(hz) != 2 {
			return fmt.Errorf("line %d: ui.annotation.f0.range has %d numbers: a pair [lo, hi] has two", n.Line, len(hz))
		}
		*r = F0Range{Hz: [2]float64{hz[0], hz[1]}}
	default:
		return fmt.Errorf("line %d: ui.annotation.f0.range is neither a name nor a pair [lo, hi]", n.Line)
	}
	return nil
}

// MarshalJSON writes the name, or the pair.
func (r F0Range) MarshalJSON() ([]byte, error) {
	if r.Preset != "" {
		return []byte(`"` + r.Preset + `"`), nil
	}
	return []byte(fmt.Sprintf("[%v,%v]", r.Hz[0], r.Hz[1])), nil
}

// Tracks are the names a view's tracks go by in the settings file, in the order the page draws them. The waveform is
// not among them because it cannot be hidden; "waveform" is still accepted in a list, and means nothing. The page's own
// list (ui/src/lib/tracks) is the same, and a test in each holds the two together.
var Tracks = []string{"spectrogram", "f0", "energy", "annotations", "formants", "slice", "detail"}

// Autosave is off unless the file turns it on. It saves only where the destination is already settled (the page
// decides: a copy that is already an `_edited` file, or the choice made earlier for the recording), and never opens
// a question the reader cannot see.
type Autosave struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
	// Seconds is how long after the last change it waits, so a run of edits is one save.
	Seconds int `yaml:"seconds" json:"seconds"`
}

// Defaults is what a person who has no file has.
func Defaults() Settings {
	return Settings{Autosave: Autosave{Seconds: DefaultAutosaveSeconds}, UI: UI{Tracks: slices.Clone(Tracks), Annotation: Annotation{F0: F0{
		HeightFactor: DefaultF0HeightFactor, MaxHeightFactor: DefaultF0MaxHeightFactor, Range: F0Range{Preset: "auto"},
		FloorHz: DefaultF0FloorHz, CeilingHz: DefaultF0CeilingHz},
		Hover:         Hover{DurationUnit: "auto", OverSignal: true, ShadeSpan: true},
		BoundaryLines: BoundaryLines{Enabled: true, Alpha: 0.45, AlphaNear: 0.8, MinSpacingPx: 4, ThicknessPx: 1}},
		Source: Source{MaxRecordMinutes: DefaultMaxRecordMinutes}}}
}

// Error names the file a problem is in.
type Error struct {
	Source string
	Err    error
}

func (e *Error) Error() string { return e.Source + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Parse reads one file's content over the defaults: a key left out keeps its default.
func Parse(data []byte, source string) (Settings, error) {
	s := Defaults()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return Defaults(), &Error{Source: source, Err: err}
	}
	// One document: a second would be read by nobody, and its settings silently not kept.
	var more yaml.Node
	switch err := dec.Decode(&more); {
	case errors.Is(err, io.EOF):
	case err != nil:
		return Defaults(), &Error{Source: source, Err: err}
	default:
		return Defaults(), &Error{Source: source, Err: errors.New("more than one YAML document; the settings file is one")}
	}
	if err := s.validate(); err != nil {
		return Defaults(), &Error{Source: source, Err: err}
	}
	return s, nil
}

func (s Settings) validate() error {
	if n := utf8.RuneCountInString(s.Annotator); n > MaxAnnotatorLen {
		return fmt.Errorf("annotator is %d characters: at most %d", n, MaxAnnotatorLen)
	}
	for _, r := range s.Annotator {
		if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return errors.New("annotator has a control character: it is a name on one line")
		}
	}
	if a := s.Autosave; a.Seconds < MinAutosaveSeconds || a.Seconds > MaxAutosaveSeconds {
		return fmt.Errorf("autosave.seconds is %d: it must be %d to %d", a.Seconds, MinAutosaveSeconds, MaxAutosaveSeconds)
	}
	if z := s.UI.Zoom; z != 0 && (z < MinZoom || z > MaxZoom || z != z) {
		return fmt.Errorf("ui.zoom is %v: leave it out for automatic, or give a factor from %v to %v", z, MinZoom, MaxZoom)
	}
	if f := s.UI.FontSize; f != 0 && (f < MinFontSize || f > MaxFontSize || f != f) {
		return fmt.Errorf("ui.font_size is %v: leave it out for the default, or give pixels from %d to %d", f, MinFontSize, MaxFontSize)
	}
	if err := s.UI.Annotation.F0.validate(); err != nil {
		return err
	}
	if err := s.UI.Annotation.BoundaryLines.validate(); err != nil {
		return err
	}
	if err := s.UI.Annotation.Hover.validate(); err != nil {
		return err
	}
	if err := s.UI.Source.validate(); err != nil {
		return err
	}
	for _, name := range s.UI.Tracks {
		if name != "waveform" && !slices.Contains(Tracks, name) {
			return fmt.Errorf("ui.tracks has %q: the tracks are %s (the waveform is always shown)", name, strings.Join(Tracks, ", "))
		}
	}
	return nil
}

// Load reads the file. No file (or an empty path) is the defaults; a file that is there and wrong is an error,
// and the defaults come back with it so that the caller can go on and say so.
func Load(file string) (Settings, error) {
	if file == "" {
		return Defaults(), nil
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), &Error{Source: file, Err: err}
	}
	return Parse(data, file)
}

func (f F0) validate() error {
	if m := f.MaxHeightFactor; !(m >= 1 && m <= AbsMaxF0HeightFactor) {
		return fmt.Errorf("ui.annotation.f0.max_height_factor is %v: it must be 1 to %v", m, AbsMaxF0HeightFactor)
	}
	if h := f.HeightFactor; !(h >= 1 && h <= f.MaxHeightFactor) {
		return fmt.Errorf("ui.annotation.f0.height_factor is %v (the default is %v if the file leaves it out): it must be 1 to max_height_factor (%v); lower it or raise the maximum", h, DefaultF0HeightFactor, f.MaxHeightFactor)
	}
	if !(f.FloorHz > 0 && f.CeilingHz <= MaxF0Hz && f.FloorHz < f.CeilingHz) {
		return fmt.Errorf("ui.annotation.f0.floor_hz and ceiling_hz are %v and %v: they must be 0 < floor < ceiling <= %v", f.FloorHz, f.CeilingHz, MaxF0Hz)
	}
	if f.Range.Preset == "" {
		lo, hi := f.Range.Hz[0], f.Range.Hz[1]
		if !(lo >= 0 && lo < hi && hi <= MaxF0Hz) {
			return fmt.Errorf("ui.annotation.f0.range is [%v, %v]: it must be 0 <= lo < hi <= %v Hz", lo, hi, MaxF0Hz)
		}
	}
	return nil
}
