//go:build linux && purego && !gtk3

package main

// Wails' default Linux backend: GTK 4 and WebKitGTK 6.0.
const gtkLibraryName = "libgtk-4.so.1"
