//go:build !(linux && purego)

package main

// Only the Linux purego build has a GTK title bar whose buttons need asking for; macOS and Windows
// draw their own.
func requestWindowButtons() (before, after string, changed bool, err error) {
	return "", "", false, nil
}
