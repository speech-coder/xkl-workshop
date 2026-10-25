package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/config"
)

func capabilitiesServer(t *testing.T, body string, code int) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/capabilities" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

const twoAnalyzers = `{"analyzers":[
  {"type":"energy","deps":["wave.pcm"],"salient_params":["window_ms"],
   "salient_short":["w"],"param_schema":{"type":"object"}},
  {"type":"zcr","deps":["wave.pcm"],"salient_params":["window_ms"],
   "salient_short":["w"],"param_schema":{"type":"object"}}]}`

// W22: what a service can do is discovered, not declared.
func TestRefreshDiscoversAnalyzers(t *testing.T) {
	srv := capabilitiesServer(t, twoAnalyzers, http.StatusOK)
	r := New([]config.Service{{Name: "dsp", BaseURL: srv.URL}}, time.Second)
	r.Refresh(context.Background())

	got := r.Statuses()
	if len(got) != 1 || !got[0].Reachable {
		t.Fatalf("expected one reachable service, got %+v", got)
	}
	if len(got[0].Analyzers) != 2 {
		t.Fatalf("expected 2 analyzers, got %d", len(got[0].Analyzers))
	}
	// The schema is passed through verbatim - this package does not need to
	// understand JSON Schema for a client to build a form from it.
	if len(got[0].Analyzers[0].ParamSchema) == 0 {
		t.Error("param_schema was dropped")
	}
}

// A service being down is a service with no analyzers, never a fatal
// condition: one outage must not deny the others.
func TestAnUnreachableServiceIsRecordedNotFatal(t *testing.T) {
	up := capabilitiesServer(t, twoAnalyzers, http.StatusOK)
	r := New([]config.Service{
		{Name: "down", BaseURL: "http://127.0.0.1:1"}, // nothing listening
		{Name: "up", BaseURL: up.URL},
	}, 200*time.Millisecond)
	r.Refresh(context.Background())

	byName := map[string]Status{}
	for _, s := range r.Statuses() {
		byName[s.Name] = s
	}
	if byName["down"].Reachable {
		t.Error("a service with nothing listening was reported reachable")
	}
	if byName["down"].Error == "" {
		t.Error("an unreachable service must record why")
	}
	if !byName["up"].Reachable {
		t.Error("a healthy service was denied by an unhealthy one")
	}
	if _, ok := r.FindAnalyzer("energy"); !ok {
		t.Error("analyzers on the healthy service became unusable")
	}
}

func TestFindAnalyzerIgnoresUnreachableServices(t *testing.T) {
	r := New([]config.Service{{Name: "down", BaseURL: "http://127.0.0.1:1"}},
		200*time.Millisecond)
	r.Refresh(context.Background())
	if _, ok := r.FindAnalyzer("energy"); ok {
		t.Error("routed an analysis to a service known to be down")
	}
}

func TestABrokenCapabilitiesResponseIsNotAReachableService(t *testing.T) {
	// 200 with a body that is not what the contract says. Treating this as
	// reachable would route work to a service that cannot describe itself.
	srv := capabilitiesServer(t, `not json at all`, http.StatusOK)
	r := New([]config.Service{{Name: "broken", BaseURL: srv.URL}}, time.Second)
	r.Refresh(context.Background())

	got := r.Statuses()
	if got[0].Reachable {
		t.Error("a service returning unparseable capabilities was called reachable")
	}
	if got[0].Error == "" {
		t.Error("the decode failure was not recorded")
	}
}

// Capabilities are refreshed, not cached forever: a service that gains an
// analyzer becomes usable without restarting the orchestrator.
func TestRefreshPicksUpNewAnalyzers(t *testing.T) {
	body := `{"analyzers":[{"type":"energy","deps":[],"param_schema":{}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	r := New([]config.Service{{Name: "dsp", BaseURL: srv.URL}}, time.Second)
	r.Refresh(context.Background())
	if _, ok := r.FindAnalyzer("formants"); ok {
		t.Fatal("found an analyzer the service does not offer")
	}

	body = `{"analyzers":[{"type":"energy","deps":[],"param_schema":{}},
	                      {"type":"formants","deps":[],"param_schema":{}}]}`
	r.Refresh(context.Background())
	if _, ok := r.FindAnalyzer("formants"); !ok {
		t.Error("a newly offered analyzer did not become usable after a refresh")
	}
}

// encoding/json/v2 reads a body to its end, so the body is bounded: a service that answers /capabilities with a valid
// document and then goes on writing is not a reachable one, and does not hold the refresh.
func TestAnEndlessCapabilitiesAnswerIsNotAReachableService(t *testing.T) {
	valid := `{"analyzers":[{"type":"energy"}]}`
	for name, body := range map[string]string{
		"spaces after it": valid + strings.Repeat(" ", 4<<20),
		"a huge string":   `{"analyzers":[],"pad":"` + strings.Repeat("x", 4<<20) + `"}`,
	} {
		srv := capabilitiesServer(t, body, http.StatusOK)
		r := New([]config.Service{{Name: "big", BaseURL: srv.URL}}, 5*time.Second)
		r.Refresh(context.Background())
		got := r.Statuses()[0]
		if got.Reachable || !strings.Contains(got.Error, "larger than") {
			t.Errorf("%s: reachable=%v error=%q", name, got.Reachable, got.Error)
		}
	}
	// one just at the limit still reads
	pad := maxCapabilitiesBody - len(`{"analyzers":[{"type":"energy"}],"pad":""}`)
	srv := capabilitiesServer(t, `{"analyzers":[{"type":"energy"}],"pad":"`+strings.Repeat("x", pad)+`"}`, http.StatusOK)
	r := New([]config.Service{{Name: "edge", BaseURL: srv.URL}}, 5*time.Second)
	r.Refresh(context.Background())
	if got := r.Statuses()[0]; !got.Reachable || len(got.Analyzers) != 1 {
		t.Errorf("at the limit: %+v", got)
	}
}

// A service that really never stops: the refresh does not wait for the client's timeout, it stops at the bound.
func TestACapabilitiesAnswerThatNeverEndsStopsAtTheBound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"analyzers":[]}`))
		chunk := []byte(strings.Repeat(" ", 64<<10))
		for r.Context().Err() == nil {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	r := New([]config.Service{{Name: "endless", BaseURL: srv.URL}}, 20*time.Second)
	start := time.Now()
	r.Refresh(context.Background())
	got := r.Statuses()[0]
	if got.Reachable || !strings.Contains(got.Error, "larger than") || time.Since(start) > 10*time.Second {
		t.Errorf("reachable=%v error=%q after %v", got.Reachable, got.Error, time.Since(start))
	}
}
