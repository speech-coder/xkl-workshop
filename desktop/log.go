package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// maxLogLine bounds what one line of the page's may take of the terminal.
const maxLogLine = 2000

// logHandler writes what the page reports (ui/src/lib/log.ts) to `out`, the terminal the shell was started from: the window has no
// console a person can open, and a warning about the audio devices is of no use to whoever has to dig if it is only there. Only a
// warning or an error is taken, as one line, so that the page cannot forge a line of the shell's own.
func logHandler(out io.Writer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Level   string `json:"level"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&m); err != nil || (m.Level != "warn" && m.Level != "error") {
			http.Error(w, "a level (warn or error) and a message are needed", http.StatusBadRequest)
			return
		}
		msg := strings.Join(strings.Fields(strings.NewReplacer("\r", " ", "\n", " ").Replace(m.Message)), " ")
		if len(msg) > maxLogLine {
			msg = strings.ToValidUTF8(msg[:maxLogLine], "") + "…"
		}
		_, _ = fmt.Fprintf(out, "page %s: %s\n", m.Level, msg)
		w.WriteHeader(http.StatusNoContent)
	}
}
