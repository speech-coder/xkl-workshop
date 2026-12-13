package sidecar

import (
	"os/exec"
	"strings"
	"testing"
)

// The package has no cgo, so it can be compiled for every platform the desktop app ships on from
// whichever one runs the tests. A Linux-only call (Kill, Setpgid, Pdeathsig) in a file that has
// no build constraint breaks the Windows and macOS builds and nothing on Linux notices.
func TestThePackageBuildsOnEveryPlatformTheAppShipsOn(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the package four times")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command to compile with")
	}
	for _, target := range []struct{ goos, goarch string }{
		{"windows", "amd64"}, {"darwin", "arm64"}, {"darwin", "amd64"}, {"linux", "amd64"},
	} {
		t.Run(target.goos+"_"+target.goarch, func(t *testing.T) {
			cmd := exec.Command("go", "build", ".")
			cmd.Env = append(cmd.Environ(), "GOOS="+target.goos, "GOARCH="+target.goarch, "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("does not build for %s/%s: %v\n%s", target.goos, target.goarch, err, strings.TrimSpace(string(out)))
			}
		})
	}
}
