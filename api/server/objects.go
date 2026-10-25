package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/catalog"
	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/schemas"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// The object routes (design 04, G6): the HTTP face of the object service.
//
//	GET    /api/store/objects/{key...}           the document (?rev=N for an old one)
//	PUT    /api/store/objects/{key...}           save; If-Match: "N", or If-None-Match: * to create
//	DELETE /api/store/objects/{key...}           soft delete; If-Match required
//	POST   /api/store/restore/{key...}?rev=N     restore a revision as a new one; If-Match required
//	POST   /api/store/validate/{key...}          dry run of a PUT: every problem, nothing written
//	GET    /api/store/history/{key...}           revisions, newest first (?limit=N)
//	GET    /api/store/list?prefix=               objects under a prefix
//	GET    /api/schemas, /api/schemas/{id...}    the published schemas
//
// A key is always relative to the caller's own root. The root is prepended
// here, from the verified identity and nothing the client sends, so a client
// cannot even express another user's prefix.

// Authenticator says who is calling. It is the whole of what these routes ask of
// identity, so that the signed-header verification (design 02) can arrive later
// as one more implementation, and tests and the development bypass can fill it
// today. A non-nil error is a 401.
type Authenticator interface {
	Authenticate(r *http.Request) (object.Identity, error)
}

// AuthFunc adapts a function to an Authenticator.
type AuthFunc func(r *http.Request) (object.Identity, error)

func (f AuthFunc) Authenticate(r *http.Request) (object.Identity, error) { return f(r) }

// ErrUnauthenticated is what an Authenticator returns for a request with no
// valid identity.
var ErrUnauthenticated = errors.New("unauthenticated")

// StaticUser authenticates every request as one fixed user. It is for tests and
// for the development bypass of design 02; it must never face a network that
// holds more than one person.
func StaticUser(id object.Identity) Authenticator {
	return AuthFunc(func(*http.Request) (object.Identity, error) { return id, nil })
}

// UserRoot is the root of a user in the shared store: users/<id>/. The id must
// be one ordinary path segment; an id holding a slash would name a place inside
// another user's tree.
func UserRoot(id object.Identity) (string, error) {
	if id.UserID == "" || strings.Contains(id.UserID, "/") {
		return "", fmt.Errorf("user id %q cannot be a path segment", id.UserID)
	}
	root := "users/" + id.UserID + "/"
	if err := store.ValidKey(root + "x"); err != nil {
		return "", err
	}
	return root, nil
}

// LocalRoot is the root on the desktop: the store itself is the one user's.
func LocalRoot(object.Identity) (string, error) { return "", nil }

// ObjectOptions configure the object routes.
type ObjectOptions struct {
	Auth Authenticator // required

	// Root maps an identity to the prefix its keys live under. Default UserRoot.
	Root func(object.Identity) (string, error)

	// MaxListed caps one listing. Default 1000; a catalog with a cursor replaces
	// this later (G8).
	MaxListed int

	// Blobs serves recordings under /api/store/blobs. Nil means no blob routes.
	Blobs *blob.Service

	// Catalog backs the listing (with a cursor) and serves the change feed and
	// the usage total. Nil keeps the capped listing and has no feed. Its Owner
	// function must agree with Root: the feed of a user is the changes under the
	// prefix Root gives them.
	Catalog *catalog.Catalog

	Log *slog.Logger
}

// ObjectAPI serves the object routes.
type ObjectAPI struct {
	svc  *object.Service
	auth Authenticator
	root func(object.Identity) (string, error)
	max  int
	log  *slog.Logger

	blobs *blob.Service
	cat   *catalog.Catalog
}

// NewObjectAPI returns the routes for svc. It panics without an Authenticator:
// serving objects with no idea who is asking is not a default worth having.
func NewObjectAPI(svc *object.Service, opts ObjectOptions) *ObjectAPI {
	if opts.Auth == nil {
		panic("server: NewObjectAPI needs an Authenticator")
	}
	a := &ObjectAPI{svc: svc, auth: opts.Auth, root: opts.Root, max: opts.MaxListed, log: opts.Log, blobs: opts.Blobs, cat: opts.Catalog}
	if a.root == nil {
		a.root = UserRoot
	}
	if a.max <= 0 {
		a.max = 1000
	}
	if a.log == nil {
		a.log = slog.Default()
	}
	return a
}

// Mount registers the routes.
func (a *ObjectAPI) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/store/objects/{key...}", a.guard(a.get))
	mux.HandleFunc("PUT /api/store/objects/{key...}", a.guard(a.put))
	mux.HandleFunc("DELETE /api/store/objects/{key...}", a.guard(a.del))
	mux.HandleFunc("POST /api/store/restore/{key...}", a.guard(a.restore))
	mux.HandleFunc("POST /api/store/validate/{key...}", a.guard(a.validate))
	mux.HandleFunc("GET /api/store/history/{key...}", a.guard(a.history))
	mux.HandleFunc("GET /api/store/list", a.guard(a.list))
	if a.blobs != nil {
		mux.HandleFunc("GET /api/store/blobs/{key...}", a.guard(a.getBlob))
		mux.HandleFunc("PUT /api/store/blobs/{key...}", a.guard(a.putBlob))
		mux.HandleFunc("DELETE /api/store/blobs/{key...}", a.guard(a.deleteBlob))
	}
	if a.cat != nil {
		mux.HandleFunc("GET /api/store/changes", a.guard(a.changes))
		mux.HandleFunc("GET /api/store/usage", a.guard(a.usage))
	}
	mux.HandleFunc("GET /api/schemas", a.guard(a.schemaList))
	mux.HandleFunc("GET /api/schemas/{id...}", a.guard(a.schemaGet))
}

// setSecurityHeaders: a document is private to its owner, so nothing is cached
// by anyone, and nothing is sniffed into another type.
func setSecurityHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
}

// Wrap puts the security headers on every answer under the object API's paths,
// including the ones the mux makes itself (405, 404, redirects) before any
// handler runs. Put it around the mux that Mount registered on.
func (a *ObjectAPI) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := r.URL.Path; strings.HasPrefix(p, "/api/store/") || p == "/api/store" || p == "/api/schemas" || strings.HasPrefix(p, "/api/schemas/") {
			setSecurityHeaders(w.Header())
		}
		next.ServeHTTP(w, r)
	})
}

// call is one authenticated request.
type call struct {
	w    http.ResponseWriter
	r    *http.Request
	id   object.Identity
	root string
}

// full turns a client's relative key into the store's.
func (c call) full(rel string) string { return c.root + rel }

// guard authenticates, resolves the caller's root, and sets the headers every
// answer here carries. A document is private to its owner, so nothing is cached
// by anyone, and nothing is sniffed into another type.
func (a *ObjectAPI) guard(h func(call)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w.Header())
		id, err := a.auth.Authenticate(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "")
			return
		}
		root, err := a.root(id)
		if err != nil {
			// An identity the store cannot hold is the identity provider's
			// fault, not something to tell the caller about.
			a.log.Error("object routes: no root for identity", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error", "")
			return
		}
		h(call{w: w, r: r, id: id, root: root})
	}
}

// --- errors --------------------------------------------------------------------

// fail maps an error from the object service to a status. The text of a
// server-side fault is logged and never sent; a client is told what it did, not
// how the server is built.
func (a *ObjectAPI) fail(c call, err error) {
	w := c.w
	var ie *object.InvalidError
	var ce *object.ConflictError
	var qe *change.QuotaError
	switch {
	case errors.As(err, &ie):
		// A body that is not JSON, or not an object, is a malformed request (400).
		// A well-formed one that breaks the rules is unprocessable (422).
		code := http.StatusUnprocessableEntity
		for _, p := range ie.Problems {
			if p.Code == schemas.CodeNotJSON || p.Code == schemas.CodeNotObject {
				code = http.StatusBadRequest
				break
			}
		}
		writeJSON(w, code, map[string]any{"error": "invalid document", "problems": ie.Problems})
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "revision conflict", "current": ce.Current, "deleted": ce.Deleted})
	case errors.As(err, &qe):
		// 507, not 413: the document is a fine size, the user's store is full.
		writeJSON(w, http.StatusInsufficientStorage, map[string]any{"error": "storage quota exceeded", "limit": qe.Limit, "used": qe.Used})
	case errors.Is(err, object.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "document too large", "")
	case errors.Is(err, blob.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "file too large", "")
	case errors.Is(err, blob.ErrType):
		writeError(w, http.StatusUnsupportedMediaType, "file type not allowed", "")
	case errors.Is(err, blob.ErrExists):
		writeError(w, http.StatusPreconditionFailed, "already exists", "delete it first to replace it")
	case errors.Is(err, blob.ErrBusy):
		writeError(w, http.StatusConflict, "another change to this file is in progress", "")
	case errors.Is(err, catalog.ErrEpochChanged):
		writeJSON(w, http.StatusGone, map[string]any{"error": "the catalog was rebuilt; start again from the beginning", "epoch": a.cat.Epoch()})
	case errors.Is(err, object.ErrNotFound), errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found", "deleted": errors.Is(err, object.ErrDeleted)})
	case errors.Is(err, object.ErrNotRestorable):
		writeError(w, http.StatusUnprocessableEntity, "that revision holds no content", "")
	case errors.Is(err, object.ErrSchemaNotAllowed):
		writeError(w, http.StatusForbidden, "schema not allowed here", "")
	case errors.Is(err, object.ErrReservedKey):
		writeError(w, http.StatusForbidden, "reserved key", "")
	case errors.Is(err, store.ErrInvalidKey):
		writeError(w, http.StatusBadRequest, "invalid key", "")
	case errors.Is(err, store.ErrConflict):
		// A name that cannot be used because of another object's name: a
		// folder cannot also be a file.
		writeError(w, http.StatusConflict, "name conflicts with another object", "")
	case errors.Is(err, object.ErrBadRequest):
		writeError(w, http.StatusBadRequest, "bad request", "")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusServiceUnavailable, "request cancelled", "")
	default:
		// Includes object.ErrCorrupt: a damaged tree is an operator's problem.
		a.log.Error("object routes", "method", c.r.Method, "path", c.r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error", "")
	}
}

func bad(c call, detail string) { writeError(c.w, http.StatusBadRequest, "bad request", detail) }

// bodyReadTimeout is how long a document may take to arrive. A variable so a
// test need not wait.
var bodyReadTimeout = 30 * time.Second

// --- request parts ----------------------------------------------------------------

func (c call) key() (string, bool) {
	k := c.r.PathValue("key")
	if k == "" {
		bad(c, "no key")
		return "", false
	}
	return k, true
}

// base reads the revision a change is based on from the standard preconditions:
// If-Match: "N" for an existing object, If-None-Match: * to create. Neither is
// 428, so a client cannot overwrite without saying what it saw.
func (c call) base() (int64, bool) {
	match, none := c.r.Header.Get("If-Match"), c.r.Header.Get("If-None-Match")
	switch {
	case match != "" && none != "":
		bad(c, "send If-Match or If-None-Match, not both")
	case none != "":
		if strings.TrimSpace(none) != "*" {
			bad(c, `If-None-Match must be *`)
			return 0, false
		}
		return 0, true
	case match != "":
		n, ok := revisionTag(match)
		if !ok {
			bad(c, `If-Match must be one revision number, like "3"`)
			return 0, false
		}
		return n, true
	default:
		writeError(c.w, http.StatusPreconditionRequired, "precondition required", `send If-Match: "<revision>", or If-None-Match: * to create`)
	}
	return 0, false
}

// revisionTag reads "N" or N, and nothing looser: no weak tag, no list, no
// stray quote, no sign, no space.
func revisionTag(v string) (int64, bool) {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		v = v[1 : len(v)-1]
	}
	if v == "" || v[0] == '0' && v != "0" {
		return 0, false
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil && n >= 1
}

func (c call) client() (object.Client, bool) {
	cl := object.Client{Name: c.r.Header.Get("X-Client-Name"), Version: c.r.Header.Get("X-Client-Version")}
	if (cl.Name == "") != (cl.Version == "") {
		bad(c, "send X-Client-Name and X-Client-Version together")
		return cl, false
	}
	return cl, true
}

// body reads a JSON request body, refusing a larger one before buffering it.
func (a *ObjectAPI) body(c call) ([]byte, bool) {
	limit := int64(a.svc.MaxDocumentBytes())
	if mt, _, err := mime.ParseMediaType(c.r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(c.w, http.StatusUnsupportedMediaType, "send application/json", "")
		return nil, false
	}
	// A client that promises a body and does not send it must not hold the
	// connection: the document has this long to arrive.
	_ = http.NewResponseController(c.w).SetReadDeadline(time.Now().Add(bodyReadTimeout))
	// Deliberately NOT cleared afterwards. net/http resets it itself before the
	// next request, and when a body stalls the server drains what is left of it
	// before reusing the connection: with the deadline cleared that drain waits
	// as long as the client likes (TestASlowBodyIsNotWaitedForForever).
	if c.r.ContentLength > limit {
		writeError(c.w, http.StatusRequestEntityTooLarge, "document too large", "")
		return nil, false
	}
	b, err := io.ReadAll(http.MaxBytesReader(c.w, c.r.Body, limit))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(c.w, http.StatusRequestEntityTooLarge, "document too large", "")
		} else {
			bad(c, "the body could not be read")
		}
		return nil, false
	}
	return b, true
}

func (c call) rev(param string) (int64, bool, bool) {
	v := c.r.URL.Query().Get(param)
	if v == "" {
		return 0, false, true
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 {
		bad(c, param+" must be a revision number")
		return 0, false, false
	}
	return n, true, true
}

// --- handlers ---------------------------------------------------------------------

func setRevision(w http.ResponseWriter, p object.Provenance) {
	setRev(w, p.Rev)
	w.Header().Set("X-Content-SHA256", p.ContentSHA256)
}

// setRev names a revision in the headers, so a client can form its next
// If-Match without reading a response body.
func setRev(w http.ResponseWriter, rev int64) {
	w.Header().Set("X-Revision", strconv.FormatInt(rev, 10))
	w.Header().Set("ETag", `"`+strconv.FormatInt(rev, 10)+`"`)
}

func (a *ObjectAPI) get(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	rev, haveRev, ok := c.rev("rev")
	if !ok {
		return
	}
	var o object.Object
	var err error
	if haveRev {
		o, err = a.svc.Revision(c.r.Context(), c.full(rel), rev)
	} else {
		o, err = a.svc.Get(c.r.Context(), c.full(rel))
	}
	if err != nil {
		a.fail(c, err)
		return
	}
	setRevision(c.w, o.Provenance)
	if o.Deleted {
		c.w.Header().Set("X-Deleted", "true")
	}
	c.w.Header().Set("Content-Type", "application/json")
	_, _ = c.w.Write(o.Doc)
}

// resultBody is the answer to a change. The key is the client's own, relative.
func resultBody(rel string, r object.Result) map[string]any {
	return map[string]any{"key": rel, "rev": r.Rev, "sha256": r.SHA256, "saved_at": r.SavedAt, "unchanged": r.Unchanged, "deleted": r.Deleted}
}

func (a *ObjectAPI) put(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	base, ok := c.base()
	if !ok {
		return
	}
	cl, ok := c.client()
	if !ok {
		return
	}
	doc, ok := a.body(c)
	if !ok {
		return
	}
	res, err := a.svc.Write(c.r.Context(), object.WriteRequest{
		Key: c.full(rel), Doc: doc, BaseRev: base, By: c.id, Client: cl, Source: c.r.Header.Get("X-Source"),
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	setRev(c.w, res.Rev)
	status := http.StatusOK
	if base == 0 && !res.Unchanged {
		status = http.StatusCreated
	}
	writeJSON(c.w, status, resultBody(rel, res))
}

func (a *ObjectAPI) del(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	base, ok := c.base()
	if !ok {
		return
	}
	cl, ok := c.client()
	if !ok {
		return
	}
	res, err := a.svc.Delete(c.r.Context(), c.full(rel), base, c.id, cl)
	if err != nil {
		a.fail(c, err)
		return
	}
	setRev(c.w, res.Rev)
	writeJSON(c.w, http.StatusOK, resultBody(rel, res))
}

func (a *ObjectAPI) restore(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	rev, have, ok := c.rev("rev")
	if !ok {
		return
	}
	if !have {
		bad(c, "rev is required")
		return
	}
	base, ok := c.base()
	if !ok {
		return
	}
	cl, ok := c.client()
	if !ok {
		return
	}
	res, err := a.svc.Restore(c.r.Context(), c.full(rel), rev, base, c.id, cl)
	if err != nil {
		a.fail(c, err)
		return
	}
	setRev(c.w, res.Rev)
	writeJSON(c.w, http.StatusOK, resultBody(rel, res))
}

func (a *ObjectAPI) validate(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	doc, ok := a.body(c)
	if !ok {
		return
	}
	if err := a.svc.Check(c.full(rel), doc); err != nil {
		a.fail(c, err)
		return
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"valid": true})
}

func (a *ObjectAPI) history(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	limit := 0
	if v := c.r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			bad(c, "limit must be a positive number")
			return
		}
		limit = n
	}
	revs, err := a.svc.History(c.r.Context(), c.full(rel), limit)
	if err != nil {
		a.fail(c, err)
		return
	}
	type entry struct {
		object.Provenance
		Deleted bool `json:"deleted"`
	}
	out := make([]entry, 0, len(revs))
	for _, r := range revs {
		out = append(out, entry{r.Provenance, r.Deleted})
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"key": rel, "revisions": out})
}

func (a *ObjectAPI) list(c call) {
	if a.cat != nil {
		a.listCatalog(c)
		return
	}
	prefix := c.r.URL.Query().Get("prefix")
	// The store's prefix is whole-segment and has no trailing slash.
	at := strings.TrimSuffix(c.root+prefix, "/")
	infos, err := a.svc.List(c.r.Context(), at)
	if err != nil {
		a.fail(c, err)
		return
	}
	type item struct {
		Key      string    `json:"key"`
		Size     int64     `json:"size"`
		Modified time.Time `json:"modified"`
	}
	out := []item{}
	truncated := false
	for _, in := range infos {
		if len(out) == a.max {
			truncated = true
			break
		}
		out = append(out, item{Key: strings.TrimPrefix(in.Key, c.root), Size: in.Size, Modified: in.ModTime})
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"objects": out, "truncated": truncated})
}

func (a *ObjectAPI) schemaList(c call) {
	writeJSON(c.w, http.StatusOK, map[string]any{"schemas": a.svc.Registry().IDs()})
}

func (a *ObjectAPI) schemaGet(c call) {
	s, ok := a.svc.Registry().Lookup(c.r.PathValue("id"))
	if !ok {
		writeError(c.w, http.StatusNotFound, "no such schema", "")
		return
	}
	c.w.Header().Set("Content-Type", "application/json")
	_, _ = c.w.Write(s.JSON)
}
