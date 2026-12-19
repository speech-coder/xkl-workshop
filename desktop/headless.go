package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"
)

// The headless self-check is the self-check that needs no window, display or sound device, so it
// can run on a machine with none (a CI runner) against what was packaged: the shell finds and
// starts its xkl-ws, the orchestrator reaches it, and one real analysis comes back right. It does
// not look at the page (check.sh does, on Linux, in the real window).
//
// It makes its own recording in a folder of its own, never the person's corpus: a tone with a
// pitch it knows, so the answer can be judged.

const (
	headlessFile      = "selfcheck.wav" // in the corpus folder
	headlessRecording = "selfcheck"     // the corpus lists a recording without its extension
	headlessF0        = 120.0           // Hz, the pitch of the tone
)

// writeToneWAV writes a mono 16-bit WAVE of a voice-like tone: harmonics of f0, falling away
// with their number, so the DSP service has a pitch to find.
func writeToneWAV(path string, rate int, seconds, f0 float64) error {
	n := int(float64(rate) * seconds)
	var data bytes.Buffer
	for i := range n {
		t := float64(i) / float64(rate)
		var v float64
		for k := 1; float64(k)*f0 < float64(rate)/2*0.8; k++ {
			v += math.Sin(2*math.Pi*float64(k)*f0*t) / float64(k)
		}
		_ = binary.Write(&data, binary.LittleEndian, int16(v*0.25*math.MaxInt16/2))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+data.Len()))
	b.WriteString("WAVEfmt ")
	// the fmt chunk: its size, PCM, one channel, the rate, bytes per second, bytes per frame, bits
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(data.Len()))
	b.Write(data.Bytes())
	return os.WriteFile(path, b.Bytes(), 0o600)
}

// headlessCheck asks the orchestrator's handler, in this process (no port, no window), four
// things, and says on w what each answered. It reports whether all passed. wait is how long the
// service may take to show its analyzers: the shell has only just started it.
func headlessCheck(h http.Handler, w io.Writer, wait time.Duration) bool {
	ok := true
	report := func(pass bool, what, why string) {
		if pass {
			fmt.Fprintf(w, "ok    %s\n", what)
			return
		}
		ok = false
		fmt.Fprintf(w, "FAIL  %s: %s\n", what, why)
	}
	do := func(method, path string, body any) (*httptest.ResponseRecorder, error) {
		var rd io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				return nil, err
			}
			rd = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rd)
		req.Host = "127.0.0.1"
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec, nil
	}

	// 1. the orchestrator answers
	if rec, err := do("GET", "/api/health", nil); err != nil || rec.Code != 200 {
		report(false, "the orchestrator's health route", said(rec, err))
		return false
	}
	report(true, "the orchestrator's health route answers", "")

	// 2. xkl-ws is reachable and has analyzers (waited for: it was just started)
	var last string
	up := false
	for deadline := time.Now().Add(wait); ; {
		rec, err := do("GET", "/api/services", nil)
		last = said(rec, err) // what a failed poll says; replaced by what a good one found
		if err == nil && rec.Code == 200 {
			var body struct {
				Services []struct {
					Name      string `json:"name"`
					Reachable bool   `json:"reachable"`
					Error     string `json:"error"`
					Analyzers []any  `json:"analyzers"`
				} `json:"services"`
			}
			if jerr := json.Unmarshal(rec.Body.Bytes(), &body); jerr != nil {
				last = "the services reply is not what was expected: " + jerr.Error()
			} else {
				last = "no service is registered (is xkl-ws found?)"
				for _, s := range body.Services {
					if s.Reachable && len(s.Analyzers) > 0 {
						up = true
					}
					last = fmt.Sprintf("%s: reachable=%v, %d analyzers %s", s.Name, s.Reachable, len(s.Analyzers), s.Error)
				}
			}
		}
		if up || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !up {
		report(false, "xkl-ws is reachable and lists its analyzers", last)
		return false
	}
	report(true, "xkl-ws is reachable and lists its analyzers", "")

	// 3. the recording is in the corpus
	rec, err := do("GET", "/api/corpus", nil)
	found := false
	var listed []string
	if err == nil && rec.Code == 200 {
		var body struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &body) == nil {
			for _, it := range body.Items {
				listed = append(listed, it.ID)
				found = found || it.ID == headlessRecording
			}
		}
	}
	if !found {
		report(false, "the corpus lists the check's recording", fmt.Sprintf("%s is not in /api/corpus, which lists %q", headlessRecording, listed))
		return false
	}
	report(true, "the corpus lists the check's recording", "")

	// 4. one real analysis: the spectral slice at the middle of the tone, whose pitch is known
	rec, err = do("POST", "/api/spectral-slice", map[string]any{
		"item": headlessRecording, "t0_ms": 400, "window_ms": 25.6, "representation": "smoothed",
	})
	if err != nil || rec.Code != 200 {
		report(false, "a spectral slice comes back", said(rec, err))
		return false
	}
	report(true, "a spectral slice comes back", "")
	var slice struct {
		F0 float64 `json:"f0_hz"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &slice); err != nil {
		report(false, "the slice's f0", err.Error())
	} else if math.Abs(slice.F0-headlessF0) > headlessF0*0.1 {
		report(false, "the slice's f0 is the tone's pitch", fmt.Sprintf("%.1f Hz, the tone is %.0f Hz", slice.F0, headlessF0))
	} else {
		report(true, fmt.Sprintf("the slice's f0 is the tone's pitch (%.1f Hz for %.0f Hz)", slice.F0, headlessF0), "")
	}
	return ok
}

// said describes what came back for a failure message: the status, the error if there is one, and the start of the body.
func said(rec *httptest.ResponseRecorder, err error) string {
	var parts []string
	if rec != nil {
		parts = append(parts, fmt.Sprintf("status %d", rec.Code))
	}
	if err != nil {
		parts = append(parts, err.Error())
	}
	if b := strings.TrimSpace(trim(rec)); b != "" {
		parts = append(parts, b)
	}
	return strings.Join(parts, ", ")
}

func trim(rec *httptest.ResponseRecorder) string {
	if rec == nil {
		return ""
	}
	s := rec.Body.String()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
