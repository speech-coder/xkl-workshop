package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A 401 from the identity layer carries the security headers on any path; nothing else
// is given them, so the older routes' answers to a verified caller are unchanged.
func TestRefusalsCarrySecurityHeadersOnAnyPathAndNothingElseDoes(t *testing.T) {
	var s Server
	s.WithIdentity(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Test-Refuse") != "" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"unauthenticated"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	h := s.identity(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60") // an older route that may be cached
		_, _ = w.Write([]byte("audio"))
	}))
	for _, path := range []string{"/api/corpus", "/api/audio/x.wav", "/api/analyze", "/api/store/list", "/", "/nothing"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("X-Test-Refuse", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s refused: %d, Cache-Control %q, nosniff %q", path, w.Code, w.Header().Get("Cache-Control"), w.Header().Get("X-Content-Type-Options"))
		}
	}
	// A request that gets through is answered as it always was: no header added.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/audio/x.wav", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "max-age=60" || w.Header().Get("X-Content-Type-Options") != "" {
		t.Errorf("an answer to a verified caller was changed: %d, Cache-Control %q, nosniff %q", w.Code, w.Header().Get("Cache-Control"), w.Header().Get("X-Content-Type-Options"))
	}
}

// The wrapper must not take streaming or deadlines away from a handler.
func TestTheRefusalWrapperStillFlushesAndUnwraps(t *testing.T) {
	h := refusalHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f, ok := w.(http.Flusher); !ok {
			t.Error("the wrapped writer is not a Flusher")
		} else {
			_, _ = w.Write([]byte("a"))
			f.Flush()
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("ResponseController cannot reach the real writer: %v", err)
		}
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !w.Flushed {
		t.Error("nothing was flushed through the wrapper")
	}
}

// Handlers that send their status explicitly are the common case, and what they answer
// to a verified caller must stay as it was whatever the status.
func TestAnExplicitStatusThatIsNotARefusalIsNotGivenTheHeaders(t *testing.T) {
	for _, code := range []int{200, 201, 204, 206, 301, 304, 400, 403, 404, 409, 500} {
		h := refusalHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "max-age=60")
			w.WriteHeader(code)
		}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/audio/x.wav", nil))
		if w.Code != code || w.Header().Get("Cache-Control") != "max-age=60" || w.Header().Get("X-Content-Type-Options") != "" {
			t.Errorf("status %d was changed: Cache-Control %q, nosniff %q", code, w.Header().Get("Cache-Control"), w.Header().Get("X-Content-Type-Options"))
		}
	}
	h := refusalHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("a bare 401 lacks them: %v", w.Header())
	}
}

// deadlineRecorder is a writer with a capability the wrapper does not have itself.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines int
}

func (d *deadlineRecorder) SetWriteDeadline(time.Time) error { d.deadlines++; return nil }

// A streaming handler sets its own write deadline through http.NewResponseController,
// which finds the real writer only if the wrapper says where it is.
func TestTheRefusalWrapperLetsAHandlerReachTheRealWriter(t *testing.T) {
	under := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	h := refusalHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute)); err != nil {
			t.Errorf("a write deadline cannot be set through the wrapper: %v", err)
		}
	}))
	h.ServeHTTP(under, httptest.NewRequest("GET", "/", nil))
	if under.deadlines != 1 {
		t.Errorf("the real writer was told of %d deadlines, want 1", under.deadlines)
	}
}
