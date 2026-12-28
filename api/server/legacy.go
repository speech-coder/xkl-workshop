package server

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/labels"
	"github.com/speech-coder/xkl-workshop/api/praat"
	"github.com/speech-coder/xkl-workshop/api/tiers"
	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

// legacy is annotation in another program's files beside a recording, imported as one variant: a Praat TextGrid, or a
// corpus's own label files (TIMIT, Buckeye).
type legacy struct {
	name  string // the file or files, for a message
	label string // the variant it becomes
	tg    string // the TextGrid's path
	set   *labels.Set
}

// legacyAnnotations lists what is beside the waveform: its TextGrids, then its label sets.
func legacyAnnotations(wav string) ([]legacy, error) {
	tgs, err := sidecars(wav)
	if err != nil {
		return nil, err
	}
	var out []legacy
	for _, tg := range tgs {
		out = append(out, legacy{name: filepath.Base(tg), label: praat.VariantLabel(wav, tg), tg: tg})
	}
	entries, err := os.ReadDir(filepath.Dir(wav))
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	for _, set := range labels.Detect(wav, names) {
		out = append(out, legacy{name: set.Name(), label: set.Format, set: &set})
	}
	return out, nil
}

// importLegacy makes the document of one of them, or says why it cannot: the audio's rate and length are needed, and
// the tiers must be ones Import accepts.
func importLegacy(l legacy, rel string, info wavinfo.Info, infoErr error) (*document.Document, string) {
	if infoErr != nil {
		return nil, "the recording's sample rate is not known here (" + infoErr.Error() + ")"
	}
	var parsed *tiers.File
	var notes []string
	if l.set != nil {
		var err error
		if parsed, notes, err = l.set.Read(info.SampleRate, info.Frames); err != nil {
			return nil, err.Error()
		}
	} else {
		f, err := os.Open(l.tg)
		if err != nil {
			return nil, err.Error()
		}
		parsed, err = tiers.Parse(f)
		f.Close()
		if err != nil {
			return nil, err.Error()
		}
	}
	base := filepath.Base(filepath.FromSlash(rel))
	rec := document.Recording{Name: strings.TrimSuffix(base, filepath.Ext(base)), SampleRate: info.SampleRate, TotalSamples: info.Frames}
	d, _, err := praat.Import(parsed, rec, l.label)
	if err != nil {
		return nil, err.Error()
	}
	if l.set != nil && (len(notes) > 0 || d.Notes != "") {
		// Import words its own remarks as a TextGrid's: keep them, under the files they came from.
		notes = append(notes, strings.TrimPrefix(d.Notes, "Imported from a TextGrid. "))
		d.Notes = strings.TrimSpace("Imported from " + l.name + ". " + strings.Join(notes, " "))
	}
	return d, ""
}
