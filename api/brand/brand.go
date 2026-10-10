// Package brand holds the product's name as the user knows it, in one place.
//
// The name is for what a person sees or finds: the window title, and the folders the
// desktop keeps their files and settings in. It is not the name of the repository, the
// Go modules, or the binaries (W47): those stay "xkl". The SPA has its own copy,
// BRAND_NAME in ui/src/lib/brand.ts; brand_test.go fails if the two differ, so a rename
// is those two lines and forgetting one is a red test.
package brand

import (
	"path/filepath"
)

// AppName is the product's name.
const AppName = "mxklab"

// DataDir is where the user's own files go (corpus, objects, catalog): the folder under
// the platform's per-user data location.
//
//	linux    $XDG_DATA_HOME/mxklab, else ~/.local/share/mxklab
//	other    <user config dir>/mxklab   (macOS: ~/Library/Application Support, Windows: %AppData%)
//
// The arguments are what the caller found in the environment, so the rule can be tested
// for every system from one.
func DataDir(goos, xdgDataHome, home, userConfigDir string) string {
	if goos == "linux" {
		if xdgDataHome != "" {
			return filepath.Join(xdgDataHome, AppName)
		}
		return filepath.Join(home, ".local", "share", AppName)
	}
	if userConfigDir == "" {
		userConfigDir = "."
	}
	return filepath.Join(userConfigDir, AppName)
}
