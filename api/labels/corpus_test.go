package labels_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/document"
	"github.com/speech-coder/xkl-workshop/api/labels"
	"github.com/speech-coder/xkl-workshop/api/praat"
	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

// Every TIMIT and Buckeye recording under XKL_TEST_CORPUS (a path list) must import. The repository carries none,
// so it skips without the variable.
func TestEveryLabelSetInTheLocalCorpora(t *testing.T) {
	roots := os.Getenv("XKL_TEST_CORPUS")
	if roots == "" || testing.Short() {
		t.Skip("set XKL_TEST_CORPUS to folders of real recordings")
	}
	found := map[string]int{}
	for _, root := range filepath.SplitList(roots) {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".wav") {
				return nil
			}
			entries, _ := os.ReadDir(filepath.Dir(p))
			var names []string
			for _, e := range entries {
				names = append(names, e.Name())
			}
			for _, set := range labels.Detect(p, names) {
				info, err := wavinfo.Read(p)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					continue
				}
				file, notes, err := set.Read(info.SampleRate, info.Frames)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					continue
				}
				rec := document.Recording{Name: "r", SampleRate: info.SampleRate, TotalSamples: info.Frames}
				_, rep, err := praat.Import(file, rec, set.Format)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					continue
				}
				found[set.Format]++
				t.Logf("%s %s: %d tiers, %d point tiers; %v %v", set.Format, filepath.Base(p), len(file.Tiers), len(file.PointTiers), notes, rep.Notes[:min(len(rep.Notes), 3)])
			}
			return nil
		})
	}
	t.Logf("imported: %v", found)
}
