// Package server is the orchestrator's HTTP surface.
//
// It owns identity, corpora and annotation tiers; it owns no DSP. Analysis
// requests are forwarded to whichever registered service offers the analyzer
// (W22), which keeps this process free of the legacy numerics entirely.
package server

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"github.com/speech-coder/xkl-workshop/api/settings"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/annotation"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/registry"
	"github.com/speech-coder/xkl-workshop/api/tiers"
)

type Server struct {
	cfg    config.Config
	corpus *corpus.Corpus
	reg    *registry.Registry
	log    *slog.Logger
	client *http.Client

	logPolicy logging.Policy
	objects   *ObjectAPI
	guard     *Guard
	identity  func(http.Handler) http.Handler
	// schemaFile is the user's own annotation schema, the layer under a corpus's schema.yaml files; empty
	// for none (annotation.Load).
	schemaFile string
	// settingsFile is the user's preferences (settings.Load); empty for the defaults.
	settingsFile string
}

// WithSettingsFile names the user's settings file.
func (s *Server) WithSettingsFile(path string) *Server {
	s.settingsFile = path
	return s
}

// WithSchemaFile names the user's annotation schema file (annotation.Load's userFile).
func (s *Server) WithSchemaFile(path string) *Server {
	s.schemaFile = path
	return s
}

// WithIdentity puts an identity check in front of every route: whatever it lets
// through has been verified (design 02). The cloud uses it, with every route but the
// health check behind it. The desktop has none, because there the one person is the
// only one there is.
//
// A refusal from it carries the same security headers as every answer under the
// object routes (nothing cached, nothing sniffed into another type), whatever the
// path: a 401 for /api/corpus is as private as one for /api/store. Only a 401 gets
// them, so what the older routes answer to a verified caller is not changed.
func (s *Server) WithIdentity(wrap func(http.Handler) http.Handler) *Server {
	s.identity = func(next http.Handler) http.Handler { return refusalHeaders(wrap(next)) }
	return s
}

// refusalHeaders puts the security headers on a 401 written by the handler it wraps.
func refusalHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(refusalWriter{w}, r)
	})
}

type refusalWriter struct{ http.ResponseWriter }

func (w refusalWriter) WriteHeader(code int) {
	if code == http.StatusUnauthorized {
		setSecurityHeaders(w.Header())
	}
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.NewResponseController reach the real writer (flushing, deadlines).
func (w refusalWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush keeps a streaming handler working through the wrapper.
func (w refusalWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// WithGuard puts the desktop guard in front of every route. Without it the
// server trusts whoever can reach it, which is right behind a proxy that has
// authenticated the request and wrong on a desktop.
func (s *Server) WithGuard(g *Guard) *Server {
	s.guard = g
	return s
}

// WithObjects adds the object routes (design 04). Without it the server has none.
func (s *Server) WithObjects(a *ObjectAPI) *Server {
	s.objects = a
	return s
}

// New takes its dependencies rather than building them, so a test can supply
// a corpus in a temp directory and a registry pointing at a stub.
func New(cfg config.Config, c *corpus.Corpus, r *registry.Registry, log *slog.Logger,
	policy logging.Policy) *Server {
	return &Server{
		cfg:       cfg,
		corpus:    c,
		reg:       r,
		log:       log,
		client:    &http.Client{Timeout: cfg.ServiceTimeout},
		logPolicy: policy,
	}
}

// Serving audio buffers it, so that Range requests can be answered. Speech
// recordings are far below this.
const maxAudioBytes = 256 << 20

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/services", s.services)
	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("GET /api/corpus", s.listCorpus)
	mux.HandleFunc("GET /api/audio/{id...}", s.audio)
	mux.HandleFunc("GET /api/tiers/{id...}", s.tiers)
	mux.HandleFunc("POST /api/tiers/{id...}", s.saveTiers)
	mux.HandleFunc("POST /api/analyze", s.analyze)
	mux.HandleFunc("POST /api/spectral-slice", s.spectralSlice)
	var h http.Handler = mux
	if s.identity != nil {
		h = s.identity(h) // inside the object API's wrap, so a refusal carries its security headers
	}
	if s.objects != nil {
		s.objects.Mount(mux)
		h = s.objects.Wrap(h)
	}
	if s.guard != nil {
		h = s.guard.Wrap(h) // inside the log, so a refusal is logged
	}
	return s.withLogging(h)
}

// withLogging logs what someone would act on, and nothing else.
//
// "What someone would act on" is the policy in package logging, not a level on
// the slog handler: the handler stays at Info so that startup messages survive
// at every level, and this decides per request. Which severity a request gets
// comes from the request - failed, slow, or big - so `warn` means the requests
// something could be wrong with rather than an arbitrary subset.
func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		facts := logging.Facts{
			Status:        rec.status,
			Elapsed:       time.Since(start),
			RequestBytes:  max(r.ContentLength, 0), // -1 when unknown
			ResponseBytes: rec.bytes,
		}
		if !s.logPolicy.ShouldLog(facts) {
			return
		}
		args := []any{
			"method", r.Method, "path", r.URL.Path,
			"status", facts.Status, "ms", facts.Elapsed.Milliseconds(),
			"bytes", facts.ResponseBytes,
		}
		if why := s.logPolicy.Reason(facts); why != "" {
			args = append(args, "why", why)
		}
		switch s.logPolicy.Classify(facts) {
		case logging.Error:
			s.log.Error("request", args...)
		case logging.Warn:
			s.log.Warn("request", args...)
		default:
			s.log.Info("request", args...)
		}
	})
}

// statusRecorder also counts bytes, because "the response was enormous" is one
// of the three things that make a request worth a line, and net/http offers no
// way to ask after the fact.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

// Unwrap lets http.ResponseController reach the connection through the
// recorder, for deadlines and flushing. Without it they fail silently.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Replies are the same bytes for the same value (map keys sorted: v2 leaves their order to chance by default), so a
// reply can be compared, cached and read in a log.
var replyOptions = json.Deterministic(true)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.MarshalWrite(w, v, replyOptions)
	_, _ = io.WriteString(w, "\n") // one value to a line, as the replies have always been
}

func writeError(w http.ResponseWriter, code int, msg, detail string) {
	body := map[string]string{"error": msg}
	if detail != "" {
		body["detail"] = detail
	}
	writeJSON(w, code, body)
}

// --- routes ---------------------------------------------------------------

// getSettings reads the file on each request, so a change is there at the next reload with no restart. A file
// that is wrong gives the defaults and says why, so the page can show it rather than quietly ignore it.
func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	st, err := settings.Load(s.settingsFile)
	out := map[string]any{"settings": st}
	if err != nil {
		out["error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	// Own health only. Whether a DSP service is up is /api/services - a
	// liveness probe that fails because a downstream is down turns one
	// service's outage into everyone's.
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"corpus": s.corpus.Root(),
	})
}

func (s *Server) services(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"services": s.reg.Statuses(),
	})
}

func (s *Server) listCorpus(w http.ResponseWriter, r *http.Request) {
	items, err := s.corpus.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot read corpus", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"root":  s.corpus.Root(),
		"items": items,
	})
}

// audio serves a corpus item as a RIFF WAV, by asking the DSP service for it.
//
// The orchestrator does NOT read the waveform's container. Three formats are
// in the corpus (C10) and the native Klatt header has no magic of its own;
// xkl-ws owns that knowledge because it owns the analysis, and a second
// implementation here could drift from the one the numbers come from - at
// which point the waveform on screen and the measurements under it would be
// different signals.
//
// What comes back is better than the file anyway: it is the canonical PCM the
// analysis ran on, after decoding and any resample, so a client draws exactly
// the array the DSP measured and never decodes a container itself.
func (s *Server) audio(w http.ResponseWriter, r *http.Request) {
	path, err := s.corpus.Resolve(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}
	svc, err := s.pickService(nil, "/audio")
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "no service can handle this", err.Error())
		return
	}

	body, err := json.Marshal(map[string]any{
		"source": map[string]any{"uri": "file://" + path},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot build request", err.Error())
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
		strings.TrimRight(svc.BaseURL, "/")+"/audio", bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot build request", err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "analysis service unreachable", err.Error())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Pass the service's own status and message through; it knows why it
		// refused far better than this layer can guess.
		for _, h := range []string{"Content-Type"} {
			if v := resp.Header.Get(h); v != "" {
				w.Header().Set(h, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
		return
	}

	// Buffered rather than streamed, so ServeContent can answer Range
	// requests - which is what lets the SPA seek without fetching whole files.
	wav, err := io.ReadAll(io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		writeError(w, http.StatusBadGateway, "reading audio failed", err.Error())
		return
	}
	if int64(len(wav)) > maxAudioBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "audio too large to serve",
			fmt.Sprintf("exceeds the %d-byte limit", maxAudioBytes))
		return
	}

	// The service's provenance headers, forwarded verbatim: which container it
	// came from, the rate it was decoded to, and the digest of those samples.
	for h, v := range resp.Header {
		if strings.HasPrefix(strings.ToLower(h), "x-xkl-") {
			w.Header()[h] = v
		}
	}
	w.Header().Set("Content-Type", "audio/wav")
	http.ServeContent(w, r, "audio.wav", time.Time{}, bytes.NewReader(wav))
}

// tiers returns the annotation tiers beside an item, read from its Praat
// TextGrid sidecars.
//
// PROVISIONAL. This is a reader for DISPLAY: it mints no identifiers and
// writes nothing back. The importer proper is O1 in docs/decisions.md, still
// open, because a round-trip has to reconcile Praat's model with W8's stable
// per-annotation ids - and W8 records that those cannot be retrofitted.
// Minting them here would settle that question by accident.
//
// Unlike a waveform container, an annotation format IS this layer's business:
// the tier module lives in the workshop, not in the DSP service.
func (s *Server) tiers(w http.ResponseWriter, r *http.Request) {
	path, err := s.corpus.Resolve(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}

	// Sidecars are <base>*.TextGrid: the corpus names annotation levels by
	// suffix - _LEXI, _LEXI_LM, _LEXI_LMm_VGm_C_N_G - so one waveform has
	// several, and which to show is the reader's choice rather than ours.
	matches, err := sidecars(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot scan for tiers", err.Error())
		return
	}

	type set struct {
		Source string       `json:"source"`
		Tiers  []tiers.Tier `json:"tiers"`
		// Was a COUNT of what had been skipped. These carry the Klatt/Stevens
		// landmark alphabet in this corpus, which is the layer the application
		// exists to look at, so they are read and drawn rather than tallied.
		PointTiers []tiers.PointTier `json:"point_tiers"`
		XMaxS      float64           `json:"xmax_s"`
	}
	out := struct {
		Sets []set `json:"sets"`
		// Rules are what the editor needs to link boundaries (annotation.Rules). When the schema files do
		// not load, Rules is null and RulesError says which file and why: boundaries then move one lane at
		// a time, and the person is told, rather than the rules being guessed.
		Rules      *linkRules `json:"rules"`
		RulesError string     `json:"rules_error,omitempty"`
	}{Sets: []set{}}

	for _, m := range matches {
		fh, err := os.Open(m)
		if err != nil {
			continue
		}
		parsed, perr := tiers.Parse(fh)
		fh.Close()
		if perr != nil {
			// One unreadable level must not deny the others: a corpus can
			// hold a file written by something else entirely.
			s.log.Warn("skipping unreadable TextGrid", "file", m, "err", perr)
			continue
		}
		rel, _ := filepath.Rel(filepath.Dir(path), m)
		out.Sets = append(out.Sets, set{
			Source:     filepath.ToSlash(rel),
			Tiers:      parsed.Tiers,
			PointTiers: parsed.PointTiers,
			XMaxS:      parsed.XMax,
		})
	}

	rules, _, rerr := annotation.Load(s.corpus.Root(), filepath.Dir(path), s.schemaFile)
	if rerr != nil {
		out.RulesError = rerr.Error()
	} else {
		lr := &linkRules{SameInstantMs: rules.SameInstantMs, Bases: map[string]string{}, Contain: []containRule{}, EmptyMeans: []emptyMean{}, NestingCheck: rules.NestingCheck, Nests: []nestRule{}, Siblings: [][]string{}}
		lr.Infer.Nesting, lr.Infer.MinShare = rules.InferNesting, rules.InferMinShare
		for _, n := range rules.Nests {
			lr.Nests = append(lr.Nests, nestRule{Parent: n.Parent, Child: n.Child})
		}
		for _, g := range rules.Siblings {
			lr.Siblings = append(lr.Siblings, append([]string(nil), g...))
		}
		for _, m := range rules.EmptyMeans {
			lr.EmptyMeans = append(lr.EmptyMeans, emptyMean{Lane: m.Lane, Means: m.Means})
		}
		for _, c := range rules.Contains {
			cr := containRule{Child: c.Child, Parent: c.Parent, ChildLabel: c.ChildLabel, ParentLabel: c.ParentLabel}
			if c.SlackMs != nil {
				cr.SlackMs = *c.SlackMs
			}
			lr.Contain = append(lr.Contain, cr)
		}
		for _, st := range out.Sets {
			for _, t := range st.Tiers {
				lr.Bases[t.Name] = rules.Base(t.Name)
			}
			// Point lanes too: a landmark lane "LM 2" is an overflow of "LM" for the containment patterns.
			for _, t := range st.PointTiers {
				lr.Bases[t.Name] = rules.Base(t.Name)
			}
		}
		out.Rules = lr
	}

	writeJSON(w, http.StatusOK, out)
}

// linkRules is what the client uses to decide which boundaries of other lanes move with a dragged one:
// those within SameInstantMs of it, in a lane that is not an overflow of the dragged lane's own base.
// Bases maps each lane name to the lane it overflows from (itself when it is not an overflow).
type linkRules struct {
	SameInstantMs float64           `json:"same_instant_ms"`
	Bases         map[string]string `json:"bases"`
	// Contain is what must be inside what (annotation.Contain), for the page to check as edits are made.
	Contain []containRule `json:"contain"`
	// EmptyMeans names what an empty interval is in a lane (annotation.EmptyMeans), the first match winning.
	EmptyMeans []emptyMean `json:"empty_means"`
	// NestingCheck is "advice" or "enforced" (annotation.Rules): how a place where nested lanes disagree is treated.
	NestingCheck string `json:"nesting_check"`
	// Nests and Siblings are the schema's declared relations between lanes (lane patterns); Infer says how one nobody
	// declared is found. The page checks that nested lanes agree.
	Nests    []nestRule `json:"nests"`
	Siblings [][]string `json:"siblings"`
	Infer    struct {
		Nesting  bool    `json:"nesting"`
		MinShare float64 `json:"min_share"`
	} `json:"infer"`
}

type nestRule struct {
	Parent string `json:"parent"`
	Child  string `json:"child"`
}

type emptyMean struct {
	Lane  string `json:"lane"`
	Means string `json:"means"`
}

type containRule struct {
	Child       string  `json:"child"`
	Parent      string  `json:"parent"`
	SlackMs     float64 `json:"slack_ms"`
	ChildLabel  *string `json:"child_label"`
	ParentLabel *string `json:"parent_label"`
}

// sidecars lists the TextGrids beside a waveform, sorted.
func sidecars(wav string) ([]string, error) {
	base := strings.TrimSuffix(wav, filepath.Ext(wav))
	matches, err := filepath.Glob(base + "*.TextGrid")
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	return matches, nil
}

// maxForwardBody bounds the envelope of an analysis request (an item, the analyses, a range, a few parameters).
// The body is read to its end (encoding/json/v2 refuses what follows the value), so without a bound a client could
// hold a handler and its connection on an upload of any length.
const maxForwardBody = 1 << 20

// maxSaveBody bounds a save request: edits are a few dozen bytes each.
const maxSaveBody = 8 << 20

// saveTiers applies edits to one of an item's TextGrids and writes the result, over the file (keeping the
// original as .bak) or as a _edited copy beside it (tiers.Save). The client names the file by the Source it
// was given by GET, and it must be one of the item's own sidecars: a path of the client's choosing is never
// opened.
//
// The hosted deployment has one corpus for everyone signed in, and this writes into it; there it is refused
// until who may edit what is decided.
func (s *Server) saveTiers(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil {
		writeError(w, http.StatusForbidden, "saving is not available here",
			"annotations are saved by the desktop application; the hosted corpus is shared and read-only")
		return
	}
	wav, err := s.corpus.Resolve(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}
	var req struct {
		Source string       `json:"source"`
		Mode   tiers.Mode   `json:"mode"`
		Edits  []tiers.Edit `json:"edits"`
	}
	// One value, read to the end: what follows it (a second value, junk, a megabyte of spaces) is an error, and
	// the size limit applies to all of it. A member nobody knows (a misspelt "edits") is an error too, not
	// silently dropped, and so is a repeated one.
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxSaveBody), &req, json.RejectUnknownMembers(true)); err != nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON value with source, mode and edits", err.Error())
		return
	}
	matches, err := sidecars(wav)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot scan for tiers", err.Error())
		return
	}
	var target string
	for _, m := range matches {
		if rel, err := filepath.Rel(filepath.Dir(wav), m); err == nil && filepath.ToSlash(rel) == req.Source {
			target = m
			break
		}
	}
	if target == "" {
		writeError(w, http.StatusNotFound, "no such annotation file", "source must be one the item lists")
		return
	}
	res, err := tiers.Save(target, req.Edits, req.Mode)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "the edits were not saved", err.Error())
		return
	}
	rel := func(p string) string {
		if p == "" {
			return ""
		}
		x, _ := filepath.Rel(filepath.Dir(wav), p)
		return filepath.ToSlash(x)
	}
	writeJSON(w, http.StatusOK, map[string]string{"saved": rel(res.Path), "backup": rel(res.Backup), "kept": rel(res.Kept)})
}

// analyze forwards to whichever service offers the requested analyzer, with
// the corpus item resolved to a file:// URI on the way.
func (s *Server) analyze(w http.ResponseWriter, r *http.Request) {
	s.forward(w, r, "/analyze")
}

func (s *Server) spectralSlice(w http.ResponseWriter, r *http.Request) {
	s.forward(w, r, "/spectral-slice")
}

// forward rewrites a workshop request into a DSP-service request.
//
// The client names a corpus ITEM; the service wants a URI. Doing that
// translation here is what keeps the corpus layout private to the orchestrator
// and keeps xkl-ws a pure function of (uri, analyses, params, range) - C8.
func (s *Server) forward(w http.ResponseWriter, r *http.Request, path string) {
	var body map[string]jsontext.Value
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxForwardBody), &body); err != nil {
		if tooBig := (*http.MaxBytesError)(nil); errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "request too large", fmt.Sprintf("an analysis request is at most %d bytes", maxForwardBody))
			return
		}
		writeError(w, http.StatusBadRequest, "body must be JSON", err.Error())
		return
	}

	itemRaw, ok := body["item"]
	if !ok {
		writeError(w, http.StatusBadRequest, "item is required",
			"name a corpus item; the orchestrator resolves it to a source URI")
		return
	}
	var item string
	if err := json.Unmarshal(itemRaw, &item); err != nil {
		writeError(w, http.StatusBadRequest, "item must be a string", err.Error())
		return
	}
	file, err := s.corpus.Resolve(item)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such item", err.Error())
		return
	}

	// Pick the service. For /analyze that is whoever offers the first
	// requested analyzer; for a slice preset there is no analyses array, so
	// fall back to any service offering the spectrum types.
	svc, err := s.pickService(body, path)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "no service can handle this", err.Error())
		return
	}

	// Rebuild the envelope with source.uri filled in, preserving everything
	// else the client sent.
	delete(body, "item")
	source := map[string]any{"uri": "file://" + filepath.ToSlash(file)}
	if raw, ok := body["source"]; ok {
		var existing map[string]any
		if err := json.Unmarshal(raw, &existing); err == nil {
			for k, v := range existing {
				if k != "uri" {
					source[k] = v
				}
			}
		}
	}
	srcJSON, _ := json.Marshal(source, replyOptions)
	body["source"] = srcJSON

	payload, err := json.Marshal(body, replyOptions)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot build request", err.Error())
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
		strings.TrimSuffix(svc.BaseURL, "/")+path, strings.NewReader(string(payload)))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot build request", err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if a := r.Header.Get("Accept"); a != "" {
		req.Header.Set("Accept", a)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "analysis service unreachable", err.Error())
		return
	}
	defer resp.Body.Close()

	// Pass the response through unchanged - including its status. A 400 from
	// the DSP service is a 400 here: rewriting it would hide which layer
	// rejected the request.
	for _, h := range []string{"Content-Type", "ETag", "Cache-Control", "Retry-After"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		s.log.Warn("truncated response from service", "service", svc.Name, "err", err)
	}
}

func (s *Server) pickService(body map[string]jsontext.Value, path string) (config.Service, error) {
	if raw, ok := body["analyses"]; ok {
		var analyses []struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &analyses); err == nil && len(analyses) > 0 {
			if svc, ok := s.reg.FindAnalyzer(analyses[0].Type); ok {
				return svc, nil
			}
			return config.Service{}, fmt.Errorf(
				"no reachable service offers %q; GET /api/services shows what is available",
				analyses[0].Type)
		}
	}
	// Presets like /spectral-slice carry no analyses array. Any reachable
	// service that does spectra will do.
	for _, st := range s.reg.Statuses() {
		if st.Reachable {
			return config.Service{Name: st.Name, BaseURL: st.BaseURL}, nil
		}
	}
	return config.Service{}, fmt.Errorf("no DSP service is reachable")
}
