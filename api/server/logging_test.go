package server

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/registry"
)

// The policy arithmetic is tested in package logging. What is tested here is
// the wiring: that the middleware feeds it real facts and acts on the answer.
//
// Worth separating because the two fail differently. A wrong policy logs the
// wrong requests; wrong wiring logs the right decision about the wrong request
// - a status that was never recorded, a byte count that stayed zero because
// nothing counted the writes - and that looks correct in the log right up to
// the moment it matters.

func loggedServer(t *testing.T, level logging.Level) (http.Handler, *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "utt001.wav"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := corpus.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(nil, time.Second)
	reg.Refresh(context.Background())

	cfg := config.Default()
	cfg.Corpus = root

	var out bytes.Buffer
	// Info on the handler, deliberately: the filter under test is the policy,
	// not the handler level. If this were set to Warn the test would pass for
	// the wrong reason.
	log := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelInfo}))

	policy := logging.Default()
	policy.Level = level
	return New(cfg, c, reg, log, policy).Routes(), &out
}

func TestRequestLogRespectsLevel(t *testing.T) {
	// GET /api/health is the routine case - fast, small, 200. It stands in for
	// the /capabilities poll that motivated the whole feature.
	for _, c := range []struct {
		level     logging.Level
		wantRoute bool
	}{
		{logging.Info, true},
		{logging.Warn, false},
		{logging.Error, false},
	} {
		h, out := loggedServer(t, c.level)
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/health", nil))
		got := strings.Contains(out.String(), "/api/health")
		if got != c.wantRoute {
			t.Errorf("level %v: health logged = %v, want %v (log was %q)",
				c.level, got, c.wantRoute, out.String())
		}
	}
}

func TestRequestLogKeepsFailuresAtEveryLevel(t *testing.T) {
	for _, level := range []logging.Level{logging.Info, logging.Warn, logging.Error} {
		h, out := loggedServer(t, level)
		// No such corpus item: a 404 from a real route.
		h.ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequest(http.MethodGet, "/api/audio/nosuchfile.wav", nil))
		line := out.String()
		if !strings.Contains(line, "nosuchfile.wav") {
			t.Errorf("level %v: a failed request was not logged (log was %q)", level, line)
		}
		if !strings.Contains(line, "level=ERROR") {
			t.Errorf("level %v: a failure was not logged at ERROR (log was %q)", level, line)
		}
		if !strings.Contains(line, "why=status") {
			t.Errorf("level %v: the reason is missing (log was %q)", level, line)
		}
	}
}

func TestRequestLogCountsResponseBytes(t *testing.T) {
	// The byte count has to come from counting actual writes. Nothing else in
	// the response knows it: /api/corpus sets no Content-Length of its own.
	h, out := loggedServer(t, logging.Info)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/corpus", nil))

	want := rec.Body.Len()
	if want == 0 {
		t.Fatal("the route returned no body; this test cannot say anything")
	}
	if !strings.Contains(out.String(), "bytes="+strconv.Itoa(want)) {
		t.Errorf("log did not report %d bytes: %q", want, out.String())
	}
}
