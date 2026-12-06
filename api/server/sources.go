package server

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/document"
)

// A source is a folder of recordings (design 20, §3.1a). The first is the corpus of the configuration; the others are folders the
// user added. Each card of the page opens its recordings from one. A recording's reference says which: the first source's are
// `timit/sa1`, another's are `@name/timit/sa1`, so every route that takes a recording takes the reference as it always did.
//
// Everything beside the audio stays in its source: the annotation documents, their history, the schema files.
type source struct {
	name   string         // "" for the first
	path   string         // where it is kept, so that a folder that is not there now (a drive not plugged in) is still a source
	corpus *corpus.Corpus // nil while the folder cannot be opened

	docsOnce sync.Once
	docs     *document.Store
	docsErr  error
}

// docStore is the source's annotation store, opened on first use.
func (src *source) docStore() (*document.Store, error) {
	src.docsOnce.Do(func() { src.docs, src.docsErr = document.Open(src.corpus.Root()) })
	return src.docs, src.docsErr
}

// rel is where the recording sits in the source, as the store names it.
func (src *source) rel(wav string) (string, error) { return filepath.Rel(src.corpus.Root(), wav) }

// reopen tries again to open a folder that was not there. The caller holds the set's lock.
func (src *source) reopen() {
	if src.corpus == nil {
		if c, err := corpus.Open(src.path); err == nil {
			src.corpus = c
		}
	}
}

// ref is the reference of a recording of this source, by its id there.
func (src *source) ref(id string) string {
	if src.name == "" {
		// a first-source id that begins with "@" is written "@@…", so that it is not read as a source's name
		if strings.HasPrefix(id, "@") {
			return "@" + id
		}
		return id
	}
	return "@" + src.name + "/" + id
}

type sourceSet struct {
	mu   sync.Mutex
	list []*source
	file string // where the added folders are kept; "" for none can be added
}

var errNoSuchSource = errors.New("no such source")

// newSources starts with the first source and adds the folders kept in file, those that can still be opened.
func newSources(first *corpus.Corpus, file string) *sourceSet {
	set := &sourceSet{list: []*source{{corpus: first, path: first.Root()}}, file: file}
	if file == "" {
		return set
	}
	// every folder kept is a source, whether it can be opened now or not: the names do not shift when a drive is missing, the file
	// is not rewritten without it, and the folder is a source again when it is back
	for _, p := range readSourceFile(file) {
		src := &source{name: set.nameFor(p), path: p}
		src.reopen()
		set.list = append(set.list, src)
	}
	return set
}

func readSourceFile(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var paths []string
	if json.Unmarshal(b, &paths) != nil {
		return nil
	}
	return paths
}

var notNameChar = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// nameFor is the name of a folder as a source: its own name, reduced to letters, digits, `.`, `_` and `-`, and made different from
// the names taken (a second `corpus` is `corpus-2`). The caller holds the lock, or has none yet.
func (set *sourceSet) nameFor(path string) string {
	base := strings.Trim(notNameChar.ReplaceAllString(filepath.Base(path), "-"), "-.")
	if base == "" {
		base = "source"
	}
	name := base
	for n := 2; set.has(name); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

func (set *sourceSet) has(name string) bool {
	for _, src := range set.list {
		if src.name == name {
			return true
		}
	}
	return false
}

// open is the source of a reference and the recording's id in it. A reference with no `@` is the first source's.
func (set *sourceSet) open(ref string) (*source, string, error) {
	set.mu.Lock()
	defer set.mu.Unlock()
	if !strings.HasPrefix(ref, "@") {
		return set.list[0], ref, nil
	}
	if strings.HasPrefix(ref, "@@") {
		return set.list[0], ref[1:], nil
	}
	name, id, ok := strings.Cut(ref[1:], "/")
	if !ok || id == "" {
		return nil, "", fmt.Errorf("%w: %q", errNoSuchSource, ref)
	}
	for _, src := range set.list[1:] {
		if src.name == name {
			if src.reopen(); src.corpus == nil {
				return nil, "", fmt.Errorf("%w: the folder of %q is not there now", errNoSuchSource, name)
			}
			return src, id, nil
		}
	}
	return nil, "", fmt.Errorf("%w: %q", errNoSuchSource, name)
}

// byName is the source called name ("" is the first).
func (set *sourceSet) byName(name string) (*source, bool) {
	set.mu.Lock()
	defer set.mu.Unlock()
	for _, src := range set.list {
		if src.name == name {
			src.reopen()
			return src, src.corpus != nil
		}
	}
	return nil, false
}

// add makes a folder a source, once: the same folder again is the source it already is. It is kept for the next start.
func (set *sourceSet) add(path string) (*source, error) {
	if set.file == "" {
		return nil, errors.New("sources cannot be added here")
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New("the folder must be an absolute path")
	}
	c, err := corpus.Open(path)
	if err != nil {
		return nil, err
	}
	set.mu.Lock()
	defer set.mu.Unlock()
	// the same folder by another way (a link, a different spelling) is the source it already is: two stores over one folder would
	// each save over the other's revisions
	real := realPath(c.Root())
	for _, src := range set.list {
		if realPath(src.path) == real {
			return src, nil
		}
	}
	src := &source{name: set.nameFor(c.Root()), path: c.Root(), corpus: c}
	set.list = append(set.list, src)
	var paths []string
	for _, x := range set.list[1:] {
		paths = append(paths, x.path)
	}
	b, err := json.Marshal(paths)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(set.file), 0o700)
	}
	if err == nil {
		err = os.WriteFile(set.file, b, 0o600)
	}
	if err != nil {
		set.list = set.list[:len(set.list)-1]
		return nil, fmt.Errorf("keep the source: %w", err)
	}
	return src, nil
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// resolveRef is the source, the recording's file and its place in the source, for a reference. It answers for a route as the
// corpus did: a reference that names no source or no recording is not found.
func (s *Server) resolveRef(ref string) (*source, string, error) {
	src, id, err := s.srcs.open(ref)
	if err != nil {
		return nil, "", err
	}
	wav, err := src.corpus.Resolve(id)
	if err != nil {
		return nil, "", err
	}
	return src, wav, nil
}

// --- routes ---

type sourceInfo struct {
	Name    string `json:"name"`    // the reference's prefix: "" for the first
	Path    string `json:"path"`    // the base folder
	Missing bool   `json:"missing"` // the folder is not there now
}

// listSources: GET /api/sources
func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	s.srcs.mu.Lock()
	out := make([]sourceInfo, 0, len(s.srcs.list))
	for _, src := range s.srcs.list {
		src.reopen()
		_, err := os.Stat(src.path)
		out = append(out, sourceInfo{Name: src.name, Path: src.path, Missing: err != nil})
	}
	canAdd := s.srcs.file != ""
	s.srcs.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"sources": out, "can_add": canAdd})
}

// addSource: POST /api/sources {"path": "/abs/folder"}
func (s *Server) addSource(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil || s.srcs.file == "" {
		writeError(w, http.StatusForbidden, "sources cannot be added here", "the sources of the hosted corpus are set by its operator")
		return
	}
	// JSON only: a page of another site can post a plain form, but not this, without a preflight the server does not answer
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "send JSON", "the body is {\"path\": \"/absolute/folder\"}, as application/json")
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<16), &req, json.RejectUnknownMembers(true)); err != nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON value with path", err.Error())
		return
	}
	src, err := s.srcs.add(req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot use this folder", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sourceInfo{Name: src.name, Path: src.path})
}
