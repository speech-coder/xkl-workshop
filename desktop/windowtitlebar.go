package main

import (
	"fmt"
	"math"
)

// The title bar is GTK's own header bar, drawn in GTK's pixels: where the display system does not scale (WSLg
// over a 3840x2400 monitor), that is a bar 39 pixels high with a 16-pixel title, between the page zoomed
// to twice its size and every other window on the desktop. The page is zoomed to suit the screen (fitZoom);
// the bar is sized by the same factor, from the sizes GTK gives it, so the two stay in proportion.
//
// The numbers are measured here, not guessed larger: a zoom of 1 changes nothing. The bar is 39 pixels high
// (the window's 1920 less the page's 1881) and 10 of those are GTK's own padding and border, which a
// min-height does not include: a min-height of 78 gave a bar of 88, and of 59 one of 69, at zooms 2 and 1.5.
const (
	barHeightPx = 39
	barChromePx = 10
	barIconPx   = 16
	barButtonPx = 24
	barFontPct  = 100
)

// titleBarCSS is the GTK CSS that makes the header bar zoom times its default size, or "" at a zoom of 1 (the
// bar is then left exactly as GTK and the user's theme draw it).
func titleBarCSS(zoom float64) string {
	if zoom <= 1 || math.IsNaN(zoom) {
		return ""
	}
	px := func(v int) int { return int(math.Round(float64(v) * zoom)) }
	return fmt.Sprintf(`headerbar { min-height: %dpx; }
headerbar label.title, headerbar .title { font-size: %d%%; }
headerbar windowcontrols button { min-height: %dpx; min-width: %dpx; }
headerbar windowcontrols button image { -gtk-icon-size: %dpx; }
`, px(barHeightPx)-barChromePx, int(math.Round(barFontPct*zoom)), px(barButtonPx), px(barButtonPx), px(barIconPx))
}
