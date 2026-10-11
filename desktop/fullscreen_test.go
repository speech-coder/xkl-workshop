//go:build linux

package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// fakeWindow stands in for the window: only the call under test is real.
type fakeWindow struct {
	application.Window
	toggled int
}

func (f *fakeWindow) ToggleFullscreen() { f.toggled++ }

func TestF11TogglesFullScreen(t *testing.T) {
	b := keyBindings()
	f, ok := b["F11"]
	if !ok {
		t.Fatalf("no F11 binding; have %v", b)
	}
	w := &fakeWindow{}
	f(w)
	if w.toggled != 1 {
		t.Errorf("F11 toggled the window %d times, want 1", w.toggled)
	}
	f(w)
	if w.toggled != 2 {
		t.Errorf("a second F11 must toggle again (back to the normal window): %d", w.toggled)
	}
}

// Wails reads "F11" as the accelerator its key handler also builds from the GDK key code 0xffc8;
// a binding spelled any other way is silently never matched, so F11 is the only key and the
// only spelling.
func TestOnlyF11IsBound(t *testing.T) {
	if b := keyBindings(); len(b) != 1 {
		t.Errorf("the window owns %d keys, want just F11: %v", len(b), b)
	}
}
