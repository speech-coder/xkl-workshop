//go:build !windows

package main

// attachConsole: every other system starts a program with its standard streams, so there is nothing to join.
func attachConsole() bool { return true }
