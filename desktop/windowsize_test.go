package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/brand"
	"github.com/speech-coder/xkl-workshop/api/settings"
)

func TestFitWindow(t *testing.T) {
	for _, tc := range []struct {
		name         string
		sw, sh       int
		wantW, wantH int
	}{
		{"a 4K panel with no scaling (WSLg over a 3840x2400 monitor)", 3840, 2400, 3072, 1920},
		{"a 1080p laptop", 1920, 1080, 1536, 864 + 0},
		{"a small laptop: the minimum, within the screen", 1366, 768, 1100, 700},
		{"a screen smaller than the minimum: the screen", 1024, 600, 1024, 600},
		{"a 1440p monitor", 2560, 1440, 2048, 1152},
	} {
		w, h := fitWindow(tc.sw, tc.sh)
		if w != tc.wantW || h != tc.wantH {
			t.Errorf("%s: %dx%d gives %dx%d, want %dx%d", tc.name, tc.sw, tc.sh, w, h, tc.wantW, tc.wantH)
		}
		if w > tc.sw || h > tc.sh {
			t.Errorf("%s: %dx%d is larger than the screen", tc.name, w, h)
		}
	}
}

func TestFitWindowFallsBackWhenTheScreenAnswersNothing(t *testing.T) {
	for _, s := range [][2]int{{0, 0}, {-1, 1080}, {1920, 0}} {
		if w, h := fitWindow(s[0], s[1]); w != defaultWidth || h != defaultHeight {
			t.Errorf("%v gave %dx%d", s, w, h)
		}
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string][2]int{"auto": {0, 0}, "": {0, 0}, " AUTO ": {0, 0}, "1600x1000": {1600, 1000}, "1600X1000": {1600, 1000}} {
		w, h, err := parseSize(in)
		if err != nil || w != want[0] || h != want[1] {
			t.Errorf("%q: %d %d %v", in, w, h, err)
		}
	}
	for _, in := range []string{"big", "1600", "1600x", "x1000", "axb", "100x100", "1600x-5", "99999x1000", "1600*1000"} {
		if _, _, err := parseSize(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestFitZoom(t *testing.T) {
	for _, tc := range []struct {
		name   string
		w, h   int
		scale  float32
		expect float64
	}{
		{"a 4K panel with no scaling", 3840, 2400, 1, 2},
		{"a 4K panel the display system already scales", 3840, 2160, 2, 1},
		{"1440p", 2560, 1440, 1, 1.25},
		{"1080p", 1920, 1080, 1, 1},
		{"a small laptop", 1366, 768, 1, 1},
		{"an ultrawide that is wide but not tall", 3440, 1440, 1, 1.25},
		{"a very large panel is held to the limit", 7680, 4320, 1, 2.5},
		{"the screen answers nothing", 0, 0, 1, 1},
		{"a scale of 1.5 is the display system's own", 2880, 1620, 1.5, 1},
	} {
		if got := fitZoom(tc.w, tc.h, tc.scale); got != tc.expect {
			t.Errorf("%s: %dx%d at %v gave %v, want %v", tc.name, tc.w, tc.h, tc.scale, got, tc.expect)
		}
	}
}

func TestParseZoom(t *testing.T) {
	for in, want := range map[string]float64{"auto": 0, "": 0, "1.5": 1.5, " 2 ": 2, "0.5": 0.5, "4": 4} {
		if z, err := parseZoom(in); err != nil || z != want {
			t.Errorf("%q: %v %v", in, z, err)
		}
	}
	for _, in := range []string{"big", "0.4", "4.1", "-1", "nan", "1,5", "x2"} {
		if _, err := parseZoom(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestChooseZoomCommandLineThenFileThenAutomatic(t *testing.T) {
	for _, c := range []struct {
		given      bool
		flag, file float64
		want       float64
	}{
		{false, 0, 0, 0},     // nothing chosen: automatic
		{false, 0, 1.5, 1.5}, // the file
		{true, 2, 1.5, 2},    // the command line wins
		{true, 0, 1.5, 0},    // "-zoom auto" is a choice too
		{true, 2, 0, 2},
	} {
		if got := chooseZoom(c.given, c.flag, c.file); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestStartupZoomReadsTheSettingsFileInTheAppFolder(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		d := filepath.Join(dir, brand.AppName)
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, settings.FileName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := startupZoom(false, 0, dir); got != 0 {
		t.Errorf("no file: %v", got)
	}
	write("ui:\n  zoom: 1.75\n")
	if got := startupZoom(false, 0, dir); got != 1.75 {
		t.Errorf("file: %v", got)
	}
	if got := startupZoom(true, 2, dir); got != 2 {
		t.Errorf("the flag wins: %v", got)
	}
	if got := startupZoom(true, 0, dir); got != 0 {
		t.Errorf("-zoom auto wins: %v", got)
	}
	write("ui:\n  zoom: 9\n") // out of range: not used, and not fatal
	if got := startupZoom(false, 0, dir); got != 0 {
		t.Errorf("a wrong file: %v", got)
	}
	write("ui:\n  zoom: 1.5\n  zoon: 2\n")
	if got := startupZoom(false, 0, dir); got != 0 {
		t.Errorf("a misspelt key: %v", got)
	}
	if got := startupZoom(false, 0, ""); got != 0 {
		t.Errorf("no config folder: %v", got)
	}
}
