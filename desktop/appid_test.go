package main

import (
	"os"
	"strings"
	"testing"
)

// The task bar finds the icon by the app id: the .desktop file must be named for it and say so, and name an icon
// the installer puts in place.
func TestTheDesktopFileMatchesTheAppID(t *testing.T) {
	data, err := os.ReadFile("packaging/" + appID + ".desktop")
	if err != nil {
		t.Fatalf("no .desktop file named for the app id %q: %v", appID, err)
	}
	body := string(data)
	for _, want := range []string{"StartupWMClass=" + appID + "\n", "Icon=mxklab\n", "Exec=@EXEC@\n", "Name=mxklab\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("the .desktop file lacks %q", strings.TrimSpace(want))
		}
	}
	for _, f := range []string{"packaging/mxklab.png", "packaging/mxklab.svg"} {
		if st, err := os.Stat(f); err != nil || st.Size() == 0 {
			t.Errorf("%s is missing or empty", f)
		}
	}
}

func TestTheAppIDIsOneGTKAccepts(t *testing.T) {
	parts := strings.Split(appID, ".")
	if len(parts) < 2 {
		t.Fatalf("%q: an application id has two or more elements", appID)
	}
	for _, p := range parts {
		if p == "" || (p[0] >= '0' && p[0] <= '9') || strings.Trim(p, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
			t.Errorf("element %q of %q is not valid", p, appID)
		}
	}
}
