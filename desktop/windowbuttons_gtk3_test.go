//go:build linux && purego && gtk3

package main

import "testing"

// A GTK 3 build (-tags purego,gtk3) changes GTK 3's settings, even where GTK 4 is installed too.
func TestAGtk3BuildUsesGtk3(t *testing.T) {
	if gtkLibraryName != "libgtk-3.so.0" {
		t.Errorf("a GTK 3 build loads %q", gtkLibraryName)
	}
}
