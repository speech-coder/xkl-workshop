//go:build linux && purego && !gtk3

package main

import "testing"

// A GTK 4 build changes GTK 4's settings, whichever other GTK is installed.
func TestAGtk4BuildUsesGtk4(t *testing.T) {
	if gtkLibraryName != "libgtk-4.so.1" {
		t.Errorf("a GTK 4 build loads %q", gtkLibraryName)
	}
}
