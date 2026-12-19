package sidecar

import (
	"os"
	"path/filepath"
)

// Find looks for xkl-ws and returns the folder it should run in (it reads config/config.yaml
// from there) and the binary. tried lists every path it looked at, for saying so when nothing
// is found. The places, in order:
//
//   - wsDir (WS_DIR), if it is set: a checkout (build/xkl-ws) or a release folder (xkl-ws at its
//     top). It is a choice, so when it holds nothing nothing else is looked at.
//   - xkl-ws/ beside the executable, which is how a release is laid out (Windows and Linux);
//     inside a macOS bundle (the executable is in a folder named MacOS), Resources/xkl-ws beside it.
//   - xkl-ws/build/ in the home folder, the developer's checkout. Not at all when the home
//     folder is not known: a path built on "" would be relative to wherever the program runs.
//
// The paths it returns are absolute: the launcher runs the sidecar with its working directory set
// to dir, and a relative binary or config path would be resolved a second time below it.
//
// goos only chooses the binary's name (xkl-ws.exe on Windows) and the bundle layout, so the
// rules can be tested on any system.
func Find(goos, wsDir, exe, home string) (dir, bin string, tried []string, ok bool) {
	wsDir, exe = absolute(wsDir), absolute(exe)
	name := "xkl-ws"
	if goos == "windows" {
		name += ".exe"
	}
	type place struct{ dir, bin string }
	var places []place
	if wsDir != "" {
		places = append(places, place{wsDir, filepath.Join(wsDir, "build", name)}, place{wsDir, filepath.Join(wsDir, name)})
	} else {
		if exe != "" {
			beside := filepath.Join(filepath.Dir(exe), "xkl-ws")
			places = append(places, place{beside, filepath.Join(beside, name)})
			if goos == "darwin" && filepath.Base(filepath.Dir(exe)) == "MacOS" { // only inside a bundle
				res := filepath.Join(filepath.Dir(exe), "..", "Resources", "xkl-ws")
				places = append(places, place{res, filepath.Join(res, name)})
			}
		}
		if home != "" {
			checkout := filepath.Join(home, "xkl-ws")
			places = append(places, place{checkout, filepath.Join(checkout, "build", name)})
		}
	}
	for _, p := range places {
		tried = append(tried, p.bin)
		if isFile(p.bin) {
			return p.dir, p.bin, tried, true
		}
	}
	return "", "", tried, false
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// absolute is p made absolute against the current directory ("" stays ""; if the current
// directory cannot be read, p is returned as it is).
func absolute(p string) string {
	if p == "" {
		return p
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
