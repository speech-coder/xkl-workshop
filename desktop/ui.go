package main

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// spa serves the built single-page app from fsys: a file that exists is served as itself,
// and any other path gets index.html, which is how the app's client-side routes work
// (the build's `fallback`, W21). Requests under /api/ never come here: the mux sends them to
// the orchestrator, so a mistyped API path is the orchestrator's 404, not a page.
func spa(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if st, err := fs.Stat(fsys, name); err != nil || st.IsDir() {
			name = "index.html"
		}
		f, err := fsys.Open(name)
		if err != nil {
			http.Error(w, "the app is not built into this binary: run desktop/build.sh", http.StatusServiceUnavailable)
			return
		}
		defer f.Close()
		rs, ok := f.(readSeeker)
		if !ok {
			http.Error(w, "cannot serve "+name, http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, name, time.Time{}, rs)
	})
}

type readSeeker interface {
	Read([]byte) (int, error)
	Seek(int64, int) (int64, error)
}
