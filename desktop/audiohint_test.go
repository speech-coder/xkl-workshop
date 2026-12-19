package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheAudioHintIsForWSLgOnly(t *testing.T) {
	env := func(name string) func(string) string {
		return func(k string) string {
			if k == "WSL_DISTRO_NAME" {
				return name
			}
			return ""
		}
	}
	socket := func(there bool) func(string) bool {
		return func(p string) bool { return there && p == "/mnt/wslg/PulseServer" }
	}
	for _, c := range []struct {
		why    string
		distro string
		socket bool
		want   bool
	}{
		{"WSL with WSLg's sound server", "Ubuntu", true, true},
		{"WSL without WSLg (WSLg turned off)", "Ubuntu", false, false},
		{"a Linux that is not WSL, even with a folder of that name", "", true, false},
		{"plain Linux", "", false, false},
	} {
		if got := underWSLg(env(c.distro), socket(c.socket)); got != c.want {
			t.Errorf("%s: %v, want %v", c.why, got, c.want)
		}
	}
}

func TestTheAudioHintRouteGivesTheTextOrNothing(t *testing.T) {
	rec := httptest.NewRecorder()
	audioHintHandler(wslgAudioHint)(rec, httptest.NewRequest(http.MethodGet, "/__shell/audio-hint", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != wslgAudioHint {
		t.Errorf("with a hint: %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	audioHintHandler("")(rec, httptest.NewRequest(http.MethodGet, "/__shell/audio-hint", nil))
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("without one: %d %q, want 204 and no body", rec.Code, rec.Body.String())
	}
}
