//go:build !unix

package main

import "os/exec"

// inGroup: the reset script is for WSLg, which only a Linux reaches; elsewhere the route answers 404 and nothing is run.
func inGroup(*exec.Cmd) {}
