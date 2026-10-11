package main

import "strings"

// withMinMax adds the minimize and maximize buttons to a GTK decoration layout that has a close
// button and neither of them, and says whether it changed anything.
//
// GNOME's own default is "appmenu:close", which is what a window gets where nothing says otherwise
// (WSLg, a bare compositor): a title bar with only a x. A window of this size, which people keep open
// next to other work, wants to be minimized and maximized, so the shell asks GTK for the buttons.
// It asks only when the layout is the close-only kind: a layout that already names minimize or
// maximize is someone's choice and is left alone, and so is one with no close button at all.
//
// The layout is "left:right", each side a comma-separated list (appmenu, icon, minimize, maximize,
// close). The buttons go on the side that has close: before it on the right, where close is the
// outermost, after it on the left, as a layout like "close,minimize,maximize:" has them.
func withMinMax(layout string) (string, bool) {
	if strings.Contains(layout, "minimize") || strings.Contains(layout, "maximize") {
		return layout, false
	}
	left, right, hasColon := strings.Cut(layout, ":")
	if !hasColon {
		left, right = "", layout // GTK reads a layout with no colon as the right-hand side
	}
	if out, ok := addTo(right, true); ok {
		if !hasColon {
			return out, true
		}
		return left + ":" + out, true
	}
	if out, ok := addTo(left, false); ok {
		return out + ":" + right, true
	}
	return layout, false
}

// addTo puts "minimize,maximize" next to "close" in one side's list: before it, or after.
func addTo(side string, before bool) (string, bool) {
	items := strings.Split(side, ",")
	for i, it := range items {
		if strings.TrimSpace(it) != "close" {
			continue
		}
		add := []string{"minimize", "maximize"}
		var out []string
		if before {
			out = append(append(append(out, items[:i]...), add...), items[i:]...)
		} else {
			out = append(append(append(out, items[:i+1]...), add...), items[i+1:]...)
		}
		return strings.Join(out, ","), true
	}
	return side, false
}
