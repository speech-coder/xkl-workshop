package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestTheVersionLineSaysWhatItIsAndWhatItRunsOn(t *testing.T) {
	old := version
	defer func() { version = old }()
	version = "v0.1.0-alpha.1"
	line := versionLine()
	for _, want := range []string{"mxklab", "v0.1.0-alpha.1", runtime.GOOS + "/" + runtime.GOARCH} {
		if !strings.Contains(line, want) {
			t.Errorf("%q does not say %q", line, want)
		}
	}
	if strings.Contains(line, "\n") {
		t.Errorf("%q is more than one line", line)
	}
}

func TestAnUnstampedBuildSaysDev(t *testing.T) {
	if version != "dev" {
		t.Skipf("built with -X main.version=%s", version)
	}
	if !strings.Contains(versionLine(), "dev") {
		t.Errorf("%q", versionLine())
	}
}
