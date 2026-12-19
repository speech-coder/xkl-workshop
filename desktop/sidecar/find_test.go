package sidecar

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// put makes an empty executable file (and the folders above it) and returns its path.
func put(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindTheSidecar(t *testing.T) {
	type env struct {
		ws, exe, home, goos string
	}
	cases := []struct {
		name string
		// setup makes the files and returns the environment to ask with.
		setup   func(root string) env
		wantDir string // relative to root; "" means none is expected
		wantBin string
	}{
		{"WS_DIR names a checkout: its build folder", func(r string) env {
			put(t, r, "ws", "build", "xkl-ws")
			return env{ws: filepath.Join(r, "ws"), goos: "linux"}
		}, "ws", filepath.Join("ws", "build", "xkl-ws")},

		{"WS_DIR names a release folder: the binary at its top", func(r string) env {
			put(t, r, "ws", "xkl-ws")
			return env{ws: filepath.Join(r, "ws"), goos: "linux"}
		}, "ws", filepath.Join("ws", "xkl-ws")},

		{"WS_DIR that holds nothing is not replaced by another place", func(r string) env {
			put(t, r, "app", "xkl-ws", "xkl-ws") // would be found if WS_DIR were not set
			return env{ws: filepath.Join(r, "empty"), exe: filepath.Join(r, "app", "mxklab"), goos: "linux"}
		}, "", ""},

		{"a folder next to the executable", func(r string) env {
			put(t, r, "app", "xkl-ws", "xkl-ws")
			return env{exe: filepath.Join(r, "app", "mxklab"), goos: "linux"}
		}, filepath.Join("app", "xkl-ws"), filepath.Join("app", "xkl-ws", "xkl-ws")},

		{"inside a macOS bundle: Resources, beside MacOS", func(r string) env {
			put(t, r, "mxklab.app", "Contents", "Resources", "xkl-ws", "xkl-ws")
			return env{exe: filepath.Join(r, "mxklab.app", "Contents", "MacOS", "mxklab"), goos: "darwin"}
		}, filepath.Join("mxklab.app", "Contents", "Resources", "xkl-ws"),
			filepath.Join("mxklab.app", "Contents", "Resources", "xkl-ws", "xkl-ws")},

		{"a Resources folder beside a plain executable's folder is not a bundle", func(r string) env {
			put(t, r, "tools", "Resources", "xkl-ws", "xkl-ws")
			return env{exe: filepath.Join(r, "tools", "mxklab", "mxklab"), goos: "darwin"}
		}, "", ""},

		{"on Windows the file is xkl-ws.exe", func(r string) env {
			put(t, r, "app", "xkl-ws", "xkl-ws.exe")
			return env{exe: filepath.Join(r, "app", "mxklab.exe"), goos: "windows"}
		}, filepath.Join("app", "xkl-ws"), filepath.Join("app", "xkl-ws", "xkl-ws.exe")},

		{"on Windows a file without .exe is not the sidecar", func(r string) env {
			put(t, r, "app", "xkl-ws", "xkl-ws")
			return env{exe: filepath.Join(r, "app", "mxklab.exe"), goos: "windows"}
		}, "", ""},

		{"a checkout in the home folder, last", func(r string) env {
			put(t, r, "home", "xkl-ws", "build", "xkl-ws")
			return env{exe: filepath.Join(r, "app", "mxklab"), home: filepath.Join(r, "home"), goos: "linux"}
		}, filepath.Join("home", "xkl-ws"), filepath.Join("home", "xkl-ws", "build", "xkl-ws")},

		{"what is next to the executable comes before the home checkout", func(r string) env {
			put(t, r, "home", "xkl-ws", "build", "xkl-ws")
			put(t, r, "app", "xkl-ws", "xkl-ws")
			return env{exe: filepath.Join(r, "app", "mxklab"), home: filepath.Join(r, "home"), goos: "linux"}
		}, filepath.Join("app", "xkl-ws"), filepath.Join("app", "xkl-ws", "xkl-ws")},

		{"a folder named like the binary is not the binary", func(r string) env {
			if err := os.MkdirAll(filepath.Join(r, "app", "xkl-ws", "xkl-ws"), 0o755); err != nil {
				t.Fatal(err)
			}
			return env{exe: filepath.Join(r, "app", "mxklab"), goos: "linux"}
		}, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			e := c.setup(root)
			dir, bin, tried, ok := Find(e.goos, e.ws, e.exe, e.home)
			if c.wantDir == "" {
				if ok {
					t.Fatalf("found %s, wanted nothing", bin)
				}
				if len(tried) == 0 {
					t.Error("it says nothing about where it looked")
				}
				return
			}
			if !ok {
				t.Fatalf("not found; looked in %v", tried)
			}
			if dir != filepath.Join(root, c.wantDir) || bin != filepath.Join(root, c.wantBin) {
				t.Errorf("dir %s, bin %s; want %s, %s", dir, bin, c.wantDir, c.wantBin)
			}
		})
	}
}

// With no home folder known (HOME unset, as on Windows) the old lookup joined "" and "xkl-ws"
// and looked in a folder relative to wherever the program happened to run.
func TestNoHomeFolderMeansNoRelativeGuess(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "xkl-ws", "build", "xkl-ws") // in the working directory, where a relative path would find it
	t.Chdir(dir)
	_, bin, tried, ok := Find("linux", "", filepath.Join(t.TempDir(), "mxklab"), "")
	if ok {
		t.Fatalf("found %s from the working directory", bin)
	}
	for _, p := range tried {
		if !filepath.IsAbs(p) {
			t.Errorf("looked at the relative path %q", p)
		}
	}
}

func TestTheFoundSidecarListsWhereItLooked(t *testing.T) {
	root := t.TempDir()
	_, _, tried, ok := Find("linux", "", filepath.Join(root, "app", "mxklab"), filepath.Join(root, "home"))
	if ok {
		t.Fatal("found something in an empty folder")
	}
	all := strings.Join(tried, "\n")
	for _, want := range []string{filepath.Join(root, "app", "xkl-ws", "xkl-ws"), filepath.Join(root, "home", "xkl-ws", "build", "xkl-ws")} {
		if !strings.Contains(all, want) {
			t.Errorf("did not say it looked at %s; said:\n%s", want, all)
		}
	}
}

// The launcher runs the sidecar with its working directory set to the folder Find returns, so a
// relative folder and binary would be resolved a second time, below themselves.
func TestFindReturnsAbsolutePathsForRelativeInput(t *testing.T) {
	root := t.TempDir()
	put(t, root, "release", "ws", "xkl-ws")
	put(t, root, "app", "xkl-ws", "xkl-ws")
	t.Chdir(root)
	for _, c := range []struct{ name, ws, exe string }{
		{"a relative WS_DIR", filepath.Join("release", "ws"), ""},
		{"a relative executable path", "", filepath.Join("app", "mxklab")},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, bin, _, ok := Find("linux", c.ws, c.exe, "")
			if !ok {
				t.Fatal("not found")
			}
			if !filepath.IsAbs(dir) || !filepath.IsAbs(bin) {
				t.Errorf("dir %q and bin %q must be absolute", dir, bin)
			}
			if !strings.HasPrefix(bin, dir) {
				t.Errorf("bin %q is not inside dir %q", bin, dir)
			}
		})
	}
}
