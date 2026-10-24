package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/brand"
	"github.com/speech-coder/xkl-workshop/api/settings"
)

// The window that opens is 1280x860 in whatever unit the display system counts in. On a big panel that
// does not scale (WSLg over a 3840x2400 monitor reports a scale of 1, so those are real pixels) it is a
// third of the screen's width, and the shell looked like a thumbnail. So the window is sized from the
// screen it is on: a fixed share of it, never smaller than a size the page is usable at, never larger
// than the screen.
const (
	defaultWidth  = 1280
	defaultHeight = 860
	// screenShare is how much of the screen's width and height the window takes.
	screenShare = 0.8
	// The page is laid out in two columns of lanes; below this it is cramped.
	minWidth  = 1100
	minHeight = 700
)

// fitWindow is the window's size for a screen of the given size. A screen that reports nothing sensible
// (zero or negative, which a display system that is not ready can answer) gets the default, because a
// guessed size is better than none.
func fitWindow(screenW, screenH int) (w, h int) {
	if screenW <= 0 || screenH <= 0 {
		return defaultWidth, defaultHeight
	}
	w = max(int(float64(screenW)*screenShare), minWidth)
	h = max(int(float64(screenH)*screenShare), minHeight)
	return min(w, screenW), min(h, screenH)
}

// parseSize reads a -size value: "auto" (from the screen), or WIDTHxHEIGHT in the display system's own
// units, such as 1600x1000. auto is reported as (0, 0, nil).
func parseSize(s string) (w, h int, err error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "auto" {
		return 0, 0, nil
	}
	a, b, ok := strings.Cut(s, "x")
	if !ok {
		return 0, 0, fmt.Errorf("size %q: write auto, or WIDTHxHEIGHT such as 1600x1000", s)
	}
	w, err1 := strconv.Atoi(a)
	h, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || w < 320 || h < 240 || w > 16384 || h > 16384 {
		return 0, 0, fmt.Errorf("size %q: write auto, or WIDTHxHEIGHT such as 1600x1000 (at least 320x240)", s)
	}
	return w, h, nil
}

// Zoom. A display system that does not scale (scale 1) over a panel of 3840 pixels draws the page in
// the size it would have on a 1920-pixel one, half the size a person at that panel expects, and the
// column of lanes is then a small block in the middle of a large window. The page is zoomed so that
// its text and lanes are about the size they are on a 1920x1080 screen, in steps of a quarter, as the
// screen is wider and taller than that: 3840x2400 is x2, 2560x1440 is x1.25, 1920x1080 and smaller x1.
//
// A display system that already scales (a scale of 1.5 or more) has done this, and is left alone.
const (
	referenceWidth  = 1920.0
	referenceHeight = 1080.0
	maxAutoZoom     = 2.5
	minZoom         = settings.MinZoom
	maxZoom         = settings.MaxZoom
)

// fitZoom is the page zoom for a screen of the given size and the display system's own scale.
func fitZoom(screenW, screenH int, scale float32) float64 {
	if screenW <= 0 || screenH <= 0 || scale >= 1.5 {
		return 1
	}
	z := min(float64(screenW)/referenceWidth, float64(screenH)/referenceHeight)
	z = float64(int(z*4)) / 4 // down to a quarter: a zoom that is not a round step blurs thin lines
	return min(max(z, 1), maxAutoZoom)
}

// parseZoom reads a -zoom value: "auto" (from the screen, 0 here), or a factor such as 1.5.
func parseZoom(s string) (float64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "auto" {
		return 0, nil
	}
	z, err := strconv.ParseFloat(s, 64)
	if err != nil || z < minZoom || z > maxZoom || z != z {
		return 0, fmt.Errorf("zoom %q: write auto, or a factor from %v to %v such as 1.5", s, minZoom, maxZoom)
	}
	return z, nil
}

// chooseZoom is the zoom asked for, 0 being "from the screen": the command line first (even when it says auto, which
// is then a choice), then the settings file, then automatic.
func chooseZoom(flagGiven bool, flagZoom, fileZoom float64) float64 {
	if flagGiven {
		return flagZoom
	}
	return fileZoom
}

// startupZoom is the zoom the window opens with: the command line's when it chose one, otherwise the settings file's
// `ui.zoom` (in the app's folder under userConfigDir), otherwise 0, automatic. A file that is missing or wrong is
// not fatal: the page reads the same file and says so, and meanwhile the zoom is automatic.
func startupZoom(flagGiven bool, flagZoom float64, userConfigDir string) float64 {
	var fileZoom float64
	if !flagGiven && userConfigDir != "" {
		if s, err := settings.Load(filepath.Join(userConfigDir, brand.AppName, settings.FileName)); err == nil {
			fileZoom = s.UI.Zoom
		}
	}
	return chooseZoom(flagGiven, flagZoom, fileZoom)
}
