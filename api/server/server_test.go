package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/registry"
)

// A stand-in for xkl-ws that records what it was asked, so the tests can
// assert on the TRANSLATION the orchestrator performs rather than on the DSP.
type stubDSP struct {
	*httptest.Server
	lastPath string
	lastBody map[string]any
	status   int
	response string
}

func newStubDSP(t *testing.T) *stubDSP {
	t.Helper()
	s := &stubDSP{status: http.StatusOK, response: `{"ok":true}`}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/capabilities" {
			_, _ = w.Write([]byte(`{"analyzers":[{"type":"energy","deps":["wave.pcm"],"param_schema":{}}]}`))
			return
		}
		s.lastPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		s.lastBody = nil
		_ = json.Unmarshal(body, &s.lastBody)
		if r.URL.Path == "/audio" && s.status == http.StatusOK {
			// The service returns canonical PCM as a WAV, with provenance.
			w.Header().Set("Content-Type", "audio/wav")
			w.Header().Set("X-Xkl-Container", "klatt-native")
			w.Header().Set("X-Xkl-Pcm-Rate", "10000")
			w.Header().Set("X-Xkl-Pcm-Sha256", "deadbeef")
			_, _ = w.Write(append([]byte("RIFF....WAVE"), make([]byte, 80)...))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(s.response))
	}))
	t.Cleanup(s.Close)
	return s
}

func newServer(t *testing.T, dsp *stubDSP) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	// Contents do not matter here: the orchestrator never opens the file. It
	// resolves the item to a path and asks the DSP service, which owns what a
	// waveform container is.
	if err := os.WriteFile(filepath.Join(root, "utt001.wav"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := corpus.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	services := []config.Service{}
	if dsp != nil {
		services = append(services, config.Service{Name: "dsp", BaseURL: dsp.URL})
	}
	reg := registry.New(services, 2*time.Second)
	reg.Refresh(context.Background())

	cfg := config.Default()
	cfg.Corpus = root
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(cfg, c, reg, log, logging.Default()).Routes(), root
}

func post(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The orchestrator's job on this route: turn a corpus ITEM into a source URI.
// That is what keeps the corpus layout private to this process and keeps
// xkl-ws a pure function of (uri, analyses, params, range) - C8.
func TestAnalyzeResolvesTheItemToASourceURI(t *testing.T) {
	dsp := newStubDSP(t)
	h, root := newServer(t, dsp)

	rec := post(t, h, "/api/analyze",
		`{"item":"utt001","analyses":[{"type":"energy"}],"range":{"t0_ms":0,"t1_ms":100}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if dsp.lastPath != "/analyze" {
		t.Errorf("forwarded to %q, want /analyze", dsp.lastPath)
	}

	source, _ := dsp.lastBody["source"].(map[string]any)
	wantURI := "file://" + filepath.ToSlash(filepath.Join(root, "utt001.wav"))
	if got := source["uri"]; got != wantURI {
		t.Errorf("source.uri = %v, want %v", got, wantURI)
	}
	if _, leaked := dsp.lastBody["item"]; leaked {
		t.Error("the corpus item name was passed through to the DSP service")
	}
	// Everything else the client sent must survive untouched.
	if _, ok := dsp.lastBody["range"]; !ok {
		t.Error("range was dropped in translation")
	}
}

func TestAnalyzePreservesOtherSourceFields(t *testing.T) {
	dsp := newStubDSP(t)
	h, _ := newServer(t, dsp)

	post(t, h, "/api/analyze",
		`{"item":"utt001","source":{"resample_to":16000},"analyses":[{"type":"energy"}]}`)

	source, _ := dsp.lastBody["source"].(map[string]any)
	if source["resample_to"] != float64(16000) {
		t.Errorf("resample_to was lost: %+v", source)
	}
	if !strings.HasPrefix(source["uri"].(string), "file://") {
		t.Error("uri was not filled in")
	}
}

// A 400 from the DSP service must arrive as a 400. Rewriting it would hide
// which layer rejected the request.
func TestServiceErrorsArePassedThroughUnchanged(t *testing.T) {
	dsp := newStubDSP(t)
	dsp.status = http.StatusBadRequest
	dsp.response = `{"error":"invalid params for energy"}`
	h, _ := newServer(t, dsp)

	rec := post(t, h, "/api/analyze", `{"item":"utt001","analyses":[{"type":"energy"}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400 passed through", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid params") {
		t.Errorf("the service's message was replaced: %s", rec.Body.String())
	}
}

func TestAnalyzeRefusesAnItemOutsideTheCorpus(t *testing.T) {
	dsp := newStubDSP(t)
	h, _ := newServer(t, dsp)

	for _, item := range []string{"../../etc/passwd", "/etc/passwd", ""} {
		rec := post(t, h, "/api/analyze",
			`{"item":`+jsonQuote(item)+`,"analyses":[{"type":"energy"}]}`)
		if rec.Code == http.StatusOK {
			t.Errorf("item %q was accepted", item)
		}
		if dsp.lastPath != "" && strings.Contains(dsp.lastPath, "passwd") {
			t.Fatal("a traversal reached the DSP service")
		}
	}
}

func TestAnUnofferedAnalyzerIsRefusedBeforeForwarding(t *testing.T) {
	dsp := newStubDSP(t)
	h, _ := newServer(t, dsp)
	dsp.lastPath = ""

	rec := post(t, h, "/api/analyze", `{"item":"utt001","analyses":[{"type":"formants"}]}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
	if dsp.lastPath != "" {
		t.Error("forwarded an analysis no service offers")
	}
}

// A liveness probe must not fail because a downstream is down - that turns one
// service's outage into everyone's.
func TestHealthDoesNotDependOnDownstreamServices(t *testing.T) {
	h, _ := newServer(t, nil) // no DSP service at all
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("health returned %d with no DSP service registered", rec.Code)
	}
}

func TestAudioAsksTheServiceAndForwardsProvenance(t *testing.T) {
	dsp := newStubDSP(t)
	h, root := newServer(t, dsp)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio/utt001", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if dsp.lastPath != "/audio" {
		t.Errorf("called %q, want /audio", dsp.lastPath)
	}
	// The item is resolved to a file:// URI here, so the service stays a pure
	// function of the URI and the corpus layout stays private (C8).
	src, _ := dsp.lastBody["source"].(map[string]any)
	if got, want := src["uri"], "file://"+filepath.Join(root, "utt001.wav"); got != want {
		t.Errorf("uri = %v, want %v", got, want)
	}
	// Provenance travels to the client: which container it came from and the
	// digest of the samples that were served.
	if got := rec.Header().Get("X-Xkl-Container"); got != "klatt-native" {
		t.Errorf("X-Xkl-Container = %q, want klatt-native", got)
	}
	if got := rec.Header().Get("X-Xkl-Pcm-Sha256"); got != "deadbeef" {
		t.Errorf("X-Xkl-Pcm-Sha256 = %q, want deadbeef", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "audio/wav" {
		t.Errorf("Content-Type = %q, want audio/wav", got)
	}
}

func TestAudioSupportsRangesAndRefusesEscapes(t *testing.T) {
	dsp := newStubDSP(t)
	h, _ := newServer(t, dsp)

	req := httptest.NewRequest(http.MethodGet, "/api/audio/utt001", nil)
	req.Header.Set("Range", "bytes=0-9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	// Range support is what lets the SPA seek without fetching whole files,
	// and it has to survive the extra hop through the DSP service.
	if rec.Code != http.StatusPartialContent {
		t.Errorf("range request returned %d, want 206", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio/../../etc/passwd", nil))
	if rec.Code == http.StatusOK {
		t.Error("served a file outside the corpus")
	}
}

func TestAudioPassesTheServiceRefusalThrough(t *testing.T) {
	// The service knows why it will not decode something; this layer would
	// only be guessing, and a 502 would blame the wrong component.
	dsp := newStubDSP(t)
	dsp.status = http.StatusUnsupportedMediaType
	dsp.response = `{"error":"unrecognised container"}`
	h, _ := newServer(t, dsp)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio/utt001", nil))
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("status %d, want 415", rec.Code)
	}
}

func TestAudioWithNoServiceIsUnavailable(t *testing.T) {
	h, _ := newServer(t, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio/utt001", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
