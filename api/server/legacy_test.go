package server

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/registry"
	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

func TestImportLegacyReadsTIMITBesideARecording(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "sa1.wav")
	for name, text := range map[string]string{"sa1.wav": "", "sa1.PHN": "0 8000 h#\n8000 16000 ax\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, err := legacyAnnotations(wav)
	if err != nil || len(found) != 1 || found[0].label != "timit" {
		t.Fatalf("found %+v, %v", found, err)
	}
	d, why := importLegacy(found[0], "sub/sa1", wavinfo.Info{SampleRate: 16000, Frames: 16000}, nil)
	if why != "" {
		t.Fatal(why)
	}
	if d.Recording.Name != "sa1" || d.Variant.Label != "timit" || len(d.Tiers) != 1 || d.Tiers[0].Name != "phones" {
		t.Errorf("document %+v", d)
	}
	if !strings.Contains(d.Notes, "Imported from sa1.PHN") {
		t.Errorf("notes %q", d.Notes)
	}
}

func TestOpeningARecordingImportsItsTIMITLabels(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"a.wav": string(wavOf(32000, 16000)),
		"a.phn": "0 16000 h#\n16000 32000 ax\n",
		"a.wrd": "16000 32000 a\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := corpus.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.List()
	if err != nil || len(items) != 1 || !items[0].HasTiers {
		t.Fatalf("list: %+v, %v", items, err)
	}
	h := New(config.Default(), c, registry.New(nil, 0), slog.New(slog.DiscardHandler), logging.Default()).Routes()
	for range 2 { // the second open reads the document, and imports nothing again
		got := get(t, h)
		if len(got.Sets) != 1 || got.Sets[0].Source != "a.timit.annot.json" || got.Sets[0].Revision != 1 || len(got.Skipped) != 0 {
			t.Fatalf("%+v", got)
		}
		tiers := got.Sets[0].Tiers
		if len(tiers) != 2 || tiers[0].Name != "words" || tiers[1].Name != "phones" || tiers[1].Intervals[1].Text != "ax" {
			t.Fatalf("tiers: %+v", tiers)
		}
	}
}
