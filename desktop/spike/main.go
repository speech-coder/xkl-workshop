// A spike, not the desktop application (W51, L5): it shows whether the orchestrator's
// handler can be mounted in-process as a Wails asset handler, whether the page can call Go
// over Wails' IPC, and whether an <audio> element can play and seek through that handler
// with Range requests. It runs one page that checks each and reports as JSON, then exits.
//
//	go build -tags desktop,purego -o spike . && SPIKE_OUT=/tmp/spike.json ./spike
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/speech-coder/xkl-workshop/api/app"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/desktop/sidecar"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Spike is the Go side the page calls over IPC.
type Spike struct {
	app *application.App
	out string

	mu       sync.Mutex
	requests []seen
}

type seen struct {
	Method, Path, Range string
	Status              int
}

// Ping proves a call from the page reaches Go and comes back with a value.
func (s *Spike) Ping(name string) string { return "pong:" + name }

// Report receives the page's results, adds what the handler saw, writes them and quits.
func (s *Spike) Report(page string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res map[string]any
	if err := json.Unmarshal([]byte(page), &res); err != nil {
		res = map[string]any{"unparsable": page}
	}
	res["handler_saw"] = s.requests
	b, _ := json.Marshal(res, jsontext.WithIndent("  "))
	if err := os.WriteFile(s.out, b, 0o600); err != nil {
		log.Println("write report:", err)
	}
	go s.app.Quit()
}

// recorder notes every request the in-process handler answers, with its status.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(c int) { r.status = c; r.ResponseWriter.WriteHeader(c) }
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Spike) note(r *http.Request, what string) {
	s.mu.Lock()
	s.requests = append(s.requests, seen{r.Method, r.URL.Path + " (" + what + ")", r.Header.Get("Range"), 0})
	s.mu.Unlock()
}

// toneWAV is secs seconds of a 440 Hz sine, 16-bit mono.
func toneWAV(secs, rate int) []byte {
	n := secs * rate
	b := make([]byte, 44+n*2)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n*2))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n*2))
	for i := range n {
		binary.LittleEndian.PutUint16(b[44+i*2:], uint16(int16(math.Sin(2*math.Pi*440*float64(i)/float64(rate))*12000)))
	}
	return b
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err) // after run's deferred cleanup has run: nothing is left behind
	}
}

func run() error {
	out := os.Getenv("SPIKE_OUT")
	if out == "" {
		out = filepath.Join(os.TempDir(), "spike.json")
	}
	dir, err := os.MkdirTemp("", "xkl-spike-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	// The desktop's shape: a folder, one fixed user, no port, no guard (nothing listens).
	cfg := config.Default()
	cfg.Corpus = dir
	cfg.Objects.Root = filepath.Join(dir, "objects")
	cfg.Objects.Catalog = filepath.Join(dir, "catalog.db")
	cfg.Objects.DevUser = "me"
	cfg.Desktop.Guard = "off"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// xkl-ws, if it is built where the other tools expect it: started here, registered with
	// the orchestrator as dev.sh does, and stopped when the window closes.
	var side *sidecar.Sidecar
	wsDir := os.Getenv("WS_DIR")
	if wsDir == "" {
		wsDir = filepath.Join(os.Getenv("HOME"), "xkl-ws")
	}
	if bin := filepath.Join(wsDir, "build", "xkl-ws"); sidecar.Exists(bin) {
		side, err = sidecar.Start(ctx, wsDir, bin, "http://127.0.0.1:3000/health")
		if err != nil {
			return err
		}
		defer side.Stop() // from here every way out of run ends the sidecar
		cfg.Services = []config.Service{{Name: "xkl-ws", BaseURL: "http://127.0.0.1:3000", Health: "/health"}}
		cfg.CapabilitiesRefresh = time.Second
	}
	orch, err := app.New(ctx, cfg, app.Options{Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))})
	if err != nil {
		return err
	}
	defer orch.Close()

	spike := &Spike{out: out}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	// The same tone served by plain handlers, to tell what in the path matters: one that
	// answers Range requests (206) and one that ignores them (always 200, whole body).
	tone := toneWAV(5, 16000)
	mux.HandleFunc("GET /spike/ranged.wav", func(w http.ResponseWriter, r *http.Request) {
		spike.note(r, "ranged")
		http.ServeContent(w, r, "tone.wav", time.Time{}, bytes.NewReader(tone))
	})
	mux.HandleFunc("GET /spike/whole.wav", func(w http.ResponseWriter, r *http.Request) {
		spike.note(r, "whole")
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Content-Length", strconv.Itoa(len(tone)))
		_, _ = w.Write(tone)
	})
	// The alternative to test: a loopback server for audio only, on a random port, answering
	// nothing without this run's token. (It is a port; the point of the spike's first half is
	// that the application needs none, so this is only worth it if nothing else plays.)
	token := "spike-token"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	go func() {
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("t") != token {
				http.Error(w, "no", http.StatusForbidden)
				return
			}
			spike.note(r, "loopback")
			http.ServeContent(w, r, "tone.wav", time.Time{}, bytes.NewReader(tone))
		}))
	}()
	mux.HandleFunc("GET /spike/loopback", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("http://" + ln.Addr().String() + "/tone.wav?t=" + token))
	})
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w, status: 200}
		orch.Handler.ServeHTTP(rec, r)
		spike.mu.Lock()
		spike.requests = append(spike.requests, seen{r.Method, r.URL.Path, r.Header.Get("Range"), rec.status})
		spike.mu.Unlock()
	}))

	wails := application.New(application.Options{
		Name:     "xkl-workshop spike",
		Services: []application.Service{application.NewService(spike)},
		Assets:   application.AssetOptions{Handler: mux},
	})
	spike.app = wails
	wails.Window.NewWithOptions(application.WebviewWindowOptions{Title: "spike", Width: 640, Height: 480, URL: "/"})

	// A spike that hangs is no answer: say so and stop.
	go func() {
		time.Sleep(90 * time.Second)
		_ = os.WriteFile(out, []byte(`{"error":"the page never reported within 90 s"}`), 0o600)
		wails.Quit()
	}()
	runErr := wails.Run()
	if side != nil {
		gone := side.Stop()
		_, portErr := http.Get("http://127.0.0.1:3000/health")
		if b, err := os.ReadFile(out); err == nil {
			var res map[string]any
			if json.Unmarshal(b, &res) == nil {
				res["sidecar_stopped_with_the_window"] = map[string]any{"process_gone": gone, "port_closed": portErr != nil}
				b, _ = json.Marshal(res, jsontext.WithIndent("  "))
				_ = os.WriteFile(out, b, 0o600)
			}
		}
	}
	return runErr
}
