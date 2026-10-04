package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func site() http.Handler {
	return spa(fstest.MapFS{
		"index.html":          {Data: []byte("<html>the app</html>")},
		"_app/immutable/a.js": {Data: []byte("console.log(1)")},
		"robots.txt":          {Data: []byte("User-agent: *")},
	})
}

func fetch(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestAFileThatExistsIsServedAsItself(t *testing.T) {
	r := fetch(site(), "GET", "/_app/immutable/a.js")
	if r.Code != 200 || r.Body.String() != "console.log(1)" {
		t.Fatalf("%d %q", r.Code, r.Body.String())
	}
	if ct := r.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("content type %q", ct)
	}
}

func TestTheRootAndAnyUnknownRouteGetTheApp(t *testing.T) {
	for _, p := range []string{"/", "/index.html", "/some/client/route", "/_app", "/../../etc/passwd"} {
		r := fetch(site(), "GET", p)
		if r.Code != 200 || !strings.Contains(r.Body.String(), "the app") {
			t.Errorf("%s: %d %q", p, r.Code, r.Body.String())
		}
	}
}

func TestOnlyReadingIsAllowed(t *testing.T) {
	if r := fetch(site(), "POST", "/"); r.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", r.Code)
	}
	if r := fetch(site(), "HEAD", "/"); r.Code != 200 || r.Body.Len() != 0 {
		t.Errorf("HEAD: %d %q", r.Code, r.Body.String())
	}
}

func TestAnEmptyBuildSaysSo(t *testing.T) {
	r := fetch(spa(fstest.MapFS{}), "GET", "/")
	if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), "build.sh") {
		t.Errorf("%d %q", r.Code, r.Body.String())
	}
}
