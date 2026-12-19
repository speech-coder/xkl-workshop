package brand

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The SPA shows BRAND_NAME and the shell names its folders AppName; they are one name.
func TestAppNameIsTheNameTheSPAShows(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "ui", "src", "lib", "brand.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`export const BRAND_NAME = '([^']*)'`).FindSubmatch(src)
	if m == nil {
		t.Fatal("BRAND_NAME not found in ui/src/lib/brand.ts")
	}
	if string(m[1]) != AppName {
		t.Errorf("the SPA says %q, the shell says %q", m[1], AppName)
	}
}

func TestDataDirFollowsEachSystemsConvention(t *testing.T) {
	cases := []struct{ name, goos, xdg, home, ucd, want string }{
		{"linux, XDG set", "linux", "/x/share", "/h", "/h/.config", "/x/share/mxklab"},
		{"linux, XDG unset", "linux", "", "/h", "/h/.config", "/h/.local/share/mxklab"},
		{"macOS", "darwin", "", "/Users/u", "/Users/u/Library/Application Support", "/Users/u/Library/Application Support/mxklab"},
		{"windows", "windows", "", `C:\Users\u`, `C:\Users\u\AppData\Roaming`, filepath.Join(`C:\Users\u\AppData\Roaming`, "mxklab")},
		{"no config dir known", "darwin", "", "", "", ""},
		// No home folder (a launcher or service without HOME): not a path relative to wherever it started.
		{"linux, no XDG and no home", "linux", "", "", "/c", "/c/mxklab"},
		{"linux, no XDG, no home, no config dir", "linux", "", "", "", ""},
	}
	for _, c := range cases {
		if got := DataDir(c.goos, c.xdg, c.home, c.ucd); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// "mxklab" contains "xklab", so the old names are looked for as whole path segments.
	for seg := range strings.SplitSeq(DataDir("linux", "", "/h", ""), "/") {
		if seg == "xkl-workshop" || seg == "xklab" {
			t.Errorf("the folder still carries the old name %q", seg)
		}
	}
}
