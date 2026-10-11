//go:build linux && purego

package main

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The title bar's buttons are drawn by GTK from one setting, gtk-decoration-layout, and Wails has no
// option for it (its minimize and maximize button states say "unsupported on Linux"). The setting is
// changed through GTK's own API, from the same libraries Wails has already loaded.

const (
	layoutProperty = "gtk-decoration-layout"
	gTypeString    = 16 << 2 // G_TYPE_STRING: fundamental type 16, shifted by G_TYPE_FUNDAMENTAL_SHIFT
)

type gtkSettings struct {
	initCheck      func(argc, argv uintptr) int32 // GTK 3 takes them, GTK 4 ignores them: pass nil
	settingsGet    func() uintptr
	valueInit      func(v *[24]byte, gtype uintptr) uintptr
	valueUnset     func(v *[24]byte)
	valueGetString func(v *[24]byte) unsafe.Pointer
	valueSetString func(v *[24]byte, s *byte)
	getProperty    func(obj uintptr, name *byte, v *[24]byte)
	setProperty    func(obj uintptr, name *byte, v *[24]byte)
	settings       uintptr
}

// loadGtk finds the libraries and the functions, and touches nothing in GTK.
func loadGtk() (*gtkSettings, error) {
	// The library of the backend this binary was built with (gtkLibraryName: -tags gtk3 or not),
	// never whichever one is installed: changing GTK 4's settings under a GTK 3 window does nothing.
	gtk, err := purego.Dlopen(gtkLibraryName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("no GTK library: %w", err)
	}
	gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("no GObject library: %w", err)
	}
	g := &gtkSettings{}
	purego.RegisterLibFunc(&g.initCheck, gtk, "gtk_init_check")
	purego.RegisterLibFunc(&g.settingsGet, gtk, "gtk_settings_get_default")
	purego.RegisterLibFunc(&g.valueInit, gobject, "g_value_init")
	purego.RegisterLibFunc(&g.valueUnset, gobject, "g_value_unset")
	purego.RegisterLibFunc(&g.valueGetString, gobject, "g_value_get_string")
	purego.RegisterLibFunc(&g.valueSetString, gobject, "g_value_set_string")
	purego.RegisterLibFunc(&g.getProperty, gobject, "g_object_get_property")
	purego.RegisterLibFunc(&g.setProperty, gobject, "g_object_set_property")
	return g, nil
}

// openGtkSettings is loadGtk and GTK's default settings, which exist only once GTK is up.
func openGtkSettings() (*gtkSettings, error) {
	g, err := loadGtk()
	if err != nil {
		return nil, err
	}
	if g.settings = g.settingsGet(); g.settings == 0 {
		return nil, fmt.Errorf("GTK has no default settings (not initialised, or no display)")
	}
	return g, nil
}

func cstring(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

func goString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

func (g *gtkSettings) get(name string) string {
	v := new([24]byte) // a GValue: a type and two words of data
	g.valueInit(v, gTypeString)
	defer g.valueUnset(v)
	g.getProperty(g.settings, cstring(name), v)
	return goString(g.valueGetString(v))
}

func (g *gtkSettings) set(name, value string) {
	v := new([24]byte)
	g.valueInit(v, gTypeString)
	defer g.valueUnset(v)
	g.valueSetString(v, cstring(value))
	g.setProperty(g.settings, cstring(name), v) // set at GTK's "application" priority, above the desktop's
}

// requestWindowButtons gives the window minimize and maximize buttons where its layout has only
// close (withMinMax). It runs on the thread that owns GTK, after GTK is up. It returns the layout
// before and after, and whether it changed it.
func requestWindowButtons() (before, after string, changed bool, err error) {
	g, err := openGtkSettings()
	if err != nil {
		return "", "", false, err
	}
	before = g.get(layoutProperty)
	after, changed = withMinMax(before)
	if changed {
		g.set(layoutProperty, after)
	}
	runtime.KeepAlive(g)
	return before, after, changed, nil
}
