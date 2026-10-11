package main

import "testing"

func TestWithMinMax(t *testing.T) {
	for _, c := range []struct {
		name, in, want string
		changed        bool
	}{
		{"GNOME's default, close only", "appmenu:close", "appmenu:minimize,maximize,close", true},
		{"GTK's own default", "menu:close", "menu:minimize,maximize,close", true},
		{"no left side", ":close", ":minimize,maximize,close", true},
		{"close on the left, as macOS has it", "close:", "close,minimize,maximize:", true},
		{"close on the left with an app menu right", "close:appmenu", "close,minimize,maximize:appmenu", true},
		{"no colon is the right-hand side", "close", "minimize,maximize,close", true},
		{"already has both: someone's choice", "appmenu:minimize,maximize,close", "appmenu:minimize,maximize,close", false},
		{"already has minimize only", "icon:minimize,close", "icon:minimize,close", false},
		{"already has maximize only", "icon:maximize,close", "icon:maximize,close", false},
		{"already on the left", "close,minimize,maximize:", "close,minimize,maximize:", false},
		{"no buttons at all is deliberate", ":", ":", false},
		{"nothing but an app menu", "appmenu:", "appmenu:", false},
		{"empty", "", "", false},
	} {
		got, changed := withMinMax(c.in)
		if got != c.want || changed != c.changed {
			t.Errorf("%s: withMinMax(%q) = %q, %v; want %q, %v", c.name, c.in, got, changed, c.want, c.changed)
		}
	}
}

// What it returns, it returns unchanged the second time: the shell may be asked twice.
func TestWithMinMaxIsIdempotent(t *testing.T) {
	once, _ := withMinMax("appmenu:close")
	twice, changed := withMinMax(once)
	if twice != once || changed {
		t.Errorf("second pass changed %q to %q", once, twice)
	}
}
