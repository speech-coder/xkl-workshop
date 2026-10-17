package main

import (
	"strings"
	"testing"
)

func TestTitleBarCSSIsNothingAtZoomOne(t *testing.T) {
	for _, z := range []float64{1, 0.5, 0, -2} {
		if css := titleBarCSS(z); css != "" {
			t.Errorf("zoom %v gave CSS: %q", z, css)
		}
	}
}

func TestTitleBarCSSScalesEveryDefaultByTheZoom(t *testing.T) {
	css := titleBarCSS(2)
	for _, want := range []string{"min-height: 68px", "font-size: 200%", "min-width: 48px", "-gtk-icon-size: 32px"} {
		if !strings.Contains(css, want) {
			t.Errorf("zoom 2 CSS lacks %q:\n%s", want, css)
		}
	}
	if css := titleBarCSS(1.25); !strings.Contains(css, "min-height: 39px") || !strings.Contains(css, "font-size: 125%") {
		t.Errorf("zoom 1.25:\n%s", css)
	}
}
