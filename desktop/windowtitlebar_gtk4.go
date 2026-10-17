//go:build linux && purego && !gtk3

package main

import (
	"fmt"

	"github.com/ebitengine/purego"
)

// GTK_STYLE_PROVIDER_PRIORITY_APPLICATION: above the theme and the user's own settings, below nothing the page
// could set (the page is not GTK).
const priorityApplication = 600

// applyTitleBarCSS adds css to GTK's styles for every window of this application. It runs on the thread that
// owns GTK, after GTK is up.
func applyTitleBarCSS(css string) error {
	if css == "" {
		return nil
	}
	gtk, err := purego.Dlopen(gtkLibraryName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("no GTK library: %w", err)
	}
	var (
		providerNew    func() uintptr
		loadFromString func(p uintptr, s *byte)
		displayGet     func() uintptr
		addForDisplay  func(display, provider uintptr, priority uint32)
	)
	purego.RegisterLibFunc(&providerNew, gtk, "gtk_css_provider_new")
	purego.RegisterLibFunc(&displayGet, gtk, "gdk_display_get_default")
	purego.RegisterLibFunc(&addForDisplay, gtk, "gtk_style_context_add_provider_for_display")
	purego.RegisterLibFunc(&loadFromString, gtk, "gtk_css_provider_load_from_string") // GTK 4.12 and later
	display := displayGet()
	if display == 0 {
		return fmt.Errorf("GTK has no default display")
	}
	p := providerNew()
	loadFromString(p, cstring(css))
	addForDisplay(display, p, priorityApplication)
	return nil
}
