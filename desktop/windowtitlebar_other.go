//go:build !(linux && purego && !gtk3)

package main

// Only the GTK 4 build has a header bar of GTK's own to size; the GTK 3 build, macOS and Windows keep
// theirs as they are.
func applyTitleBarCSS(css string) error { return nil }
