//go:build linux && purego

package main

import (
	"runtime"
	"testing"
)

// This runs the real GTK: it needs a display and skips without one. It checks the part a table of
// layouts cannot, that the value really goes into GTK's setting and comes back out of it.
func TestRequestWindowButtonsChangesGtksLayout(t *testing.T) {
	runtime.LockOSThread() // GTK is single-threaded: one caller for the whole test
	defer runtime.UnlockOSThread()
	pre, err := loadGtk()
	if err != nil {
		t.Skipf("no GTK here: %v", err)
	}
	// GTK is not initialised in a test process: do it, and skip if there is no display.
	if pre.initCheck(0, 0) == 0 {
		t.Skip("no display for GTK")
	}
	g, err := openGtkSettings()
	if err != nil {
		t.Fatal(err)
	}
	orig := g.get(layoutProperty)
	defer g.set(layoutProperty, orig)

	g.set(layoutProperty, "appmenu:close")
	if got := g.get(layoutProperty); got != "appmenu:close" {
		t.Fatalf("a layout set was not read back: %q", got)
	}
	before, after, changed, err := requestWindowButtons()
	if err != nil {
		t.Fatal(err)
	}
	if before != "appmenu:close" || after != "appmenu:minimize,maximize,close" || !changed {
		t.Errorf("requestWindowButtons() = %q, %q, %v", before, after, changed)
	}
	if got := g.get(layoutProperty); got != "appmenu:minimize,maximize,close" {
		t.Errorf("GTK's layout is %q, want the buttons added", got)
	}

	// A layout that already names them is left exactly as it is.
	g.set(layoutProperty, "icon:minimize,close")
	if _, _, changed, err := requestWindowButtons(); err != nil || changed {
		t.Errorf("changed someone's own layout: changed=%v err=%v", changed, err)
	}
	if got := g.get(layoutProperty); got != "icon:minimize,close" {
		t.Errorf("their layout became %q", got)
	}
}
