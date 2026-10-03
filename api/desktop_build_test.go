package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const verifierLib = "github.com/speech-coder/tiny-auth-lib"

func goTool(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// Only package cloudauth may import the library that verifies the cloud's tokens (W51):
// that is what lets a desktop build leave it out.
func TestOnlyCloudauthImportsTheVerifierLibrary(t *testing.T) {
	out := goTool(t, "list", "-f", `{{.ImportPath}} {{join .Imports ","}}`, "./...")
	var importers []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		path, imports, _ := strings.Cut(line, " ")
		for _, imp := range strings.Split(imports, ",") {
			if imp == verifierLib {
				importers = append(importers, path)
			}
		}
	}
	want := "github.com/speech-coder/xkl-workshop/api/cloudauth"
	if len(importers) != 1 || importers[0] != want {
		t.Fatalf("%s is imported by %v, want only %s", verifierLib, importers, want)
	}
}

// A desktop build (-tags desktop) does not contain the library at all, and refuses the
// cloud's configuration with a message that says why; the cloud build does contain it
// (the control: without it the first half would prove nothing).
func TestADesktopBuildDoesNotContainTheVerifierAndRefusesTheCloudsConfiguration(t *testing.T) {
	if !strings.Contains(goTool(t, "list", "-deps", "."), verifierLib) {
		t.Fatal("the cloud build does not contain the verifier library: this test would prove nothing")
	}
	if deps := goTool(t, "list", "-deps", "-tags", "desktop", "."); strings.Contains(deps, verifierLib) {
		t.Fatalf("a desktop build contains %s", verifierLib)
	}

	// A bucket that cannot be reached, no credentials, and a corpus folder that does not exist:
	// the refusal has to come before anything is opened, so that is what it says whatever the
	// state of any of them.
	dir := t.TempDir()
	bin := filepath.Join(dir, "xkl-workshop-desktop")
	goTool(t, "build", "-tags", "desktop", "-o", bin, ".")
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte(`listen: "127.0.0.1:0"
corpus: "`+filepath.Join(dir, "no-such-corpus")+`"
objects:
  catalog: "`+filepath.Join(dir, "catalog.db")+`"
  s3:
    endpoint: "http://127.0.0.1:1"
    region: eu-west
    bucket: nowhere
auth:
  issuer: tiny-auth-ws
  keys_file: "`+filepath.Join(dir, "keys.json")+`"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-config", cfg)
	cmd.Env = append(os.Environ(), "XKL_S3_ACCESS_KEY=", "XKL_S3_SECRET_KEY=")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "this build is for the desktop and has no cloud identity") {
		t.Fatalf("the desktop build did not refuse the cloud configuration for the right reason: %v\n%s", err, out)
	}
}
