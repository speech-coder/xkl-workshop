package main

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/wavinfo"
)

func TestTheToneIsAWaveFileOfTheRateAndLengthAsked(t *testing.T) {
	p := filepath.Join(t.TempDir(), "tone.wav")
	if err := writeToneWAV(p, 16000, 1.0, 120); err != nil {
		t.Fatal(err)
	}
	info, err := wavinfo.Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.SampleRate != 16000 || info.Frames != 16000 || info.Channels != 1 || info.Bits != 16 || info.Format != 1 {
		t.Errorf("%+v", info)
	}
}

// fake is a stand-in for the orchestrator's /api: each route answers with what a healthy one does,
// and a test breaks one thing at a time.
type fake struct {
	health         int
	reachable      bool
	items          []string
	f0             float64
	sliceStatus    int
	servicesAfter  time.Duration // how long before a service shows as reachable
	servicesStatus int           // when not 0, /api/services answers with this status and no body
	started        time.Time
	sawSliceBody   map[string]any
}

func (f *fake) handler() http.Handler {
	f.started = time.Now()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(f.health) })
	mux.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) {
		if f.servicesStatus != 0 {
			w.WriteHeader(f.servicesStatus)
			return
		}
		up := f.reachable && time.Since(f.started) >= f.servicesAfter
		an := []map[string]any{}
		if up {
			an = append(an, map[string]any{"type": "xkl.f0.v1"})
		}
		_ = json.MarshalWrite(w, map[string]any{"services": []map[string]any{{"name": "xkl-ws", "reachable": up, "analyzers": an}}})
	})
	mux.HandleFunc("GET /api/corpus", func(w http.ResponseWriter, r *http.Request) {
		items := []map[string]any{}
		for _, id := range f.items {
			items = append(items, map[string]any{"id": id})
		}
		_ = json.MarshalWrite(w, map[string]any{"items": items})
	})
	mux.HandleFunc("POST /api/spectral-slice", func(w http.ResponseWriter, r *http.Request) {
		_ = json.UnmarshalRead(r.Body, &f.sawSliceBody)
		if f.sliceStatus != 0 {
			w.WriteHeader(f.sliceStatus)
			return
		}
		_ = json.MarshalWrite(w, map[string]any{"f0_hz": f.f0})
	})
	return mux
}

func healthy() *fake {
	return &fake{health: 200, reachable: true, items: []string{headlessRecording}, f0: 121.3}
}

func runCheck(t *testing.T, f *fake, wait time.Duration) (bool, string) {
	t.Helper()
	var out bytes.Buffer
	ok := headlessCheck(f.handler(), &out, wait)
	return ok, out.String()
}

func TestTheHeadlessCheckPassesAHealthyService(t *testing.T) {
	f := healthy()
	ok, out := runCheck(t, f, 2*time.Second)
	if !ok {
		t.Fatalf("failed:\n%s", out)
	}
	if n := strings.Count(out, "ok  "); n < 4 {
		t.Errorf("%d checks said ok, want at least 4:\n%s", n, out)
	}
	if strings.Contains(out, "FAIL") {
		t.Errorf("a pass that says FAIL:\n%s", out)
	}
	if f.sawSliceBody["item"] != headlessRecording {
		t.Errorf("the slice was asked of %v, not of the recording the check made", f.sawSliceBody["item"])
	}
}

func TestTheHeadlessCheckFailsWhenOneThingIsWrong(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*fake)
		want string // what the report says is wrong
	}{
		{"the orchestrator is not healthy", func(f *fake) { f.health = 500 }, "health"},
		{"no analyzer ever shows up", func(f *fake) { f.reachable = false }, "xkl-ws"},
		{"the recording is not in the corpus", func(f *fake) { f.items = nil }, "corpus"},
		{"the slice is refused", func(f *fake) { f.sliceStatus = 502 }, "slice"},
		{"the services route fails, and the report says how", func(f *fake) { f.servicesStatus = 500 }, "status 500"},
		{"the slice finds the wrong pitch", func(f *fake) { f.f0 = 300 }, "f0"},
		{"the slice finds none", func(f *fake) { f.f0 = 0 }, "f0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := healthy()
			c.mod(f)
			ok, out := runCheck(t, f, 300*time.Millisecond)
			if ok {
				t.Fatalf("passed:\n%s", out)
			}
			if !strings.Contains(out, "FAIL") || !strings.Contains(strings.ToLower(out), c.want) {
				t.Errorf("the report does not say what is wrong (%q):\n%s", c.want, out)
			}
			if strings.Contains(out, "<nil>") {
				t.Errorf("the report prints a nil error:\n%s", out)
			}
		})
	}
}

// A service that takes a moment to show its analyzers (the shell has just started it) is waited for.
func TestTheHeadlessCheckWaitsForTheServiceToShowUp(t *testing.T) {
	f := healthy()
	f.servicesAfter = 400 * time.Millisecond
	if ok, out := runCheck(t, f, 3*time.Second); !ok {
		t.Fatalf("gave up too early:\n%s", out)
	}
}
