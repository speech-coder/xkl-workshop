package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func logPost(h http.Handler, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/__shell/log", strings.NewReader(body)))
	return rec
}

func TestALogLineFromThePageIsWrittenToTheTerminalWithItsLevel(t *testing.T) {
	var out bytes.Buffer
	rec := logPost(logHandler(&out), `{"level":"warn","message":"No audio output was found."}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	if got := out.String(); got != "page warn: No audio output was found.\n" {
		t.Fatalf("got %q", got)
	}
}

func TestALogLineIsOneLineAndNotLongerThanTheLimit(t *testing.T) {
	var out bytes.Buffer
	logPost(logHandler(&out), `{"level":"error","message":"a\nfake: line\r\nb"}`)
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("not one line: %q", out.String())
	}
	out.Reset()
	logPost(logHandler(&out), `{"level":"error","message":"`+strings.Repeat("x", 10000)+`"}`)
	if len(out.String()) > 2100 {
		t.Fatalf("%d bytes", len(out.String()))
	}
}

func TestOnlyWarnAndErrorAreWrittenAndABadBodyIsRefused(t *testing.T) {
	var out bytes.Buffer
	h := logHandler(&out)
	if rec := logPost(h, `{"level":"debug","message":"x"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("level: status %d", rec.Code)
	}
	if rec := logPost(h, `not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("body: status %d", rec.Code)
	}
	if out.Len() != 0 {
		t.Fatalf("wrote %q", out.String())
	}
}
