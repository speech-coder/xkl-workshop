package main

import (
	"net/http"
	"os"
)

// wslgAudioHint is what the page adds to a sound that would not play when the app runs under WSLg. WSLg carries Linux sound to
// Windows through its Remote Desktop client, and when that client stops reading, WSLg's PulseAudio blocks writing to it and hangs:
// every Linux app goes silent, and the web view's audio can hold the window until focus moves (docs/troubleshooting-linux.md). The
// page cannot tell WSLg from any other Linux; the shell can.
const wslgAudioHint = "Under WSL, WSLg's sound server may have hung: Reset sound restarts it if so."

// underWSLg says whether this is a Linux under WSL with WSLg's sound server: WSL names the distribution in WSL_DISTRO_NAME, and
// WSLg's PulseAudio listens on /mnt/wslg/PulseServer.
func underWSLg(getenv func(string) string, exists func(string) bool) bool {
	return getenv("WSL_DISTRO_NAME") != "" && exists("/mnt/wslg/PulseServer")
}

// audioHintHandler answers GET /__shell/audio-hint: the hint as text when there is one, 204 when there is none.
func audioHintHandler(hint string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if hint == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(hint))
	}
}

// audioHint is the hint for this machine, or "" when there is none.
func audioHint() string {
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if underWSLg(os.Getenv, exists) {
		return wslgAudioHint
	}
	return ""
}
