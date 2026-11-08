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
type UI struct {
	Zoom     float64  `yaml:"zoom" json:"zoom"`
	FontSize float64  `yaml:"font_size" json:"font_size"`
	Tracks   []string `yaml:"tracks" json:"tracks"`
}

// Tracks are the names a view's tracks go by in the settings file, in the order the page draws them. The waveform is
// not among them because it cannot be hidden; "waveform" is still accepted in a list, and means nothing. The page's own
// list (ui/src/lib/tracks) is the same, and a test in each holds the two together.
var Tracks = []string{"spectrogram", "energy", "f0", "annotations", "formants", "slice", "detail"}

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
	return Settings{Autosave: Autosave{Seconds: DefaultAutosaveSeconds}, UI: UI{Tracks: slices.Clone(Tracks)}}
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
