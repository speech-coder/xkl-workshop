package praat

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/tiers"
	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

// corpora are the folders the round-trip test reads: XKL_TEST_CORPUS (a path list), else the ones a developer has.
func corpora() []string {
	if v := os.Getenv("XKL_TEST_CORPUS"); v != "" {
		return filepath.SplitList(v)
	}
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".local", "share", "mxklab", "corpus"), filepath.Join("..", "..", "corpus")}
}

// TestEveryTextGridInTheLocalCorpora imports each TextGrid beside a RIFF recording, exports it, and imports the export:
// the document must be valid, every time must equal the original's to the nearest sample, and the second import
// must be the first. It skips, and says so, when there is no corpus (the repository does not carry one).
func TestEveryTextGridInTheLocalCorpora(t *testing.T) {
	if testing.Short() {
		t.Skip("reads whole corpora")
	}
	var files, notes, skippedNoWAV, skippedKlatt, refused int
	var maxSnap float64
	for _, root := range corpora() {
		var wavs []string
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".wav") {
				wavs = append(wavs, p)
			}
			return nil
		})
		for _, wav := range wavs {
			info, err := wavinfo.Read(wav)
			if err != nil {
				skippedKlatt++
				continue
			}
			base := strings.TrimSuffix(wav, filepath.Ext(wav))
			tgs, _ := filepath.Glob(base + "*.TextGrid")
			for _, tg := range tgs {
				if !IsSidecar(wav, tg) {
					continue // a longer name that only begins like this one (v10 beside v1) is another recording's
				}
				f, err := os.Open(tg)
				if err != nil {
					t.Fatal(err)
				}
				parsed, err := tiers.Parse(f)
				f.Close()
				if err != nil {
					t.Errorf("%s: cannot be parsed: %v", tg, err)
					continue
				}
				rec := document.Recording{Name: strings.TrimSuffix(filepath.Base(wav), ".wav"), SampleRate: info.SampleRate, TotalSamples: info.Frames}
				d, rep, err := Import(parsed, rec, VariantLabel(wav, tg))
				if err != nil {
					refused++
					t.Logf("REFUSED %s: %v", tg, err)
					continue
				}
				files++
				maxSnap = max(maxSnap, rep.MaxSnap)
				if len(rep.Notes) > 0 {
					notes++
					t.Logf("NOTE %s: %s", filepath.Base(tg), strings.Join(rep.Notes, " | "))
				}
				d.Mint(nil)
				if err := d.Check(); err != nil {
					t.Errorf("%s: the imported document fails Check: %v", tg, err)
					continue
				}
				equalToSource(t, tg, parsed, d)
				out, err := Export(d)
				if err != nil {
					t.Errorf("%s: export: %v", tg, err)
					continue
				}
				again, err := tiers.Parse(strings.NewReader(string(out)))
				if err != nil {
					t.Errorf("%s: the export cannot be parsed: %v", tg, err)
					continue
				}
				d2, _, err := Import(again, rec, VariantLabel(wav, tg))
				if err != nil {
					t.Errorf("%s: the export cannot be imported: %v", tg, err)
					continue
				}
				d2.Mint(nil)
				sameContent(t, tg, d, d2)
			}
			if len(tgs) == 0 {
				skippedNoWAV++
			}
		}
	}
	t.Logf("%d TextGrids imported (%d with notes, %d refused), largest snap %.3f sample; %d recordings without a TextGrid, %d audio files not RIFF", files, notes, refused, maxSnap, skippedNoWAV, skippedKlatt)
	if files == 0 {
		t.Skip("no TextGrid beside a RIFF recording in " + strings.Join(corpora(), ", ") + " (XKL_TEST_CORPUS names others)")
	}
}
