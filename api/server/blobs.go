package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/blob"
)

// The blob routes (design 04, G7): recordings, streamed.
//
//	PUT    /api/store/blobs/{key...}   upload; If-None-Match: * required (a blob is written once)
//	GET    /api/store/blobs/{key...}   download, with byte ranges (HEAD too)
//	DELETE /api/store/blobs/{key...}   remove (hard: a recording has no history)
//
// They share the object routes' identity, root and headers. What a name may be
// is the other half of the bargain with the object routes: here *.wav and
// nothing else, there *.json and nothing else.

// blobIdleTimeout is how long an upload may go without sending a byte. It is
// an idle timeout, not a deadline for the whole upload: a recording takes as
// long as the connection needs, but a client that has gone quiet must not hold
// the connection and the name.
var blobIdleTimeout = 30 * time.Second

// uploadTypes are the Content-Types an upload may declare. The file's own
// first bytes decide what it is; this only refuses a client that says it is
// sending something else.
var uploadTypes = map[string]bool{"audio/wav": true, "audio/x-wav": true, "audio/wave": true, "application/octet-stream": true}

// maxRanges is the most byte ranges one request may ask for. A player asks for
// one, occasionally a few; every range is a separate read of the store, so a
// header listing thousands would make one request cost thousands of opens.
const maxRanges = 16

// idleReader pushes the connection's read deadline forward before each read,
// and remembers a failure that came from the client's side, so a failed upload
// can be told from a failed disk.
type idleReader struct {
	r    io.Reader
	rc   *http.ResponseController
	idle time.Duration
	err  error
}

func (i *idleReader) Read(p []byte) (int, error) {
	_ = i.rc.SetReadDeadline(time.Now().Add(i.idle))
	n, err := i.r.Read(p)
	if err != nil && err != io.EOF {
		i.err = err
	}
	return n, err
}

func (a *ObjectAPI) putBlob(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	switch {
	case c.r.Header.Get("If-Match") != "":
		bad(c, "a recording is written once: send If-None-Match: *, and delete it first to replace it")
		return
	case c.r.Header.Get("If-None-Match") == "":
		writeError(c.w, http.StatusPreconditionRequired, "precondition required", "send If-None-Match: *")
		return
	case strings.TrimSpace(c.r.Header.Get("If-None-Match")) != "*":
		bad(c, "If-None-Match must be *")
		return
	}
	if mt, _, err := mime.ParseMediaType(c.r.Header.Get("Content-Type")); err != nil || !uploadTypes[mt] {
		writeError(c.w, http.StatusUnsupportedMediaType, "send audio/wav", "")
		return
	}
	limit := a.blobs.MaxBytes()
	if c.r.ContentLength > limit {
		writeError(c.w, http.StatusRequestEntityTooLarge, "file too large", "")
		return
	}
	body := &idleReader{r: http.MaxBytesReader(c.w, c.r.Body, limit), rc: http.NewResponseController(c.w), idle: blobIdleTimeout}
	info, err := a.blobs.PutSized(c.r.Context(), c.full(rel), body, c.r.ContentLength)
	if err != nil {
		a.failUpload(c, err, body.err)
		return
	}
	c.w.Header().Set("X-Content-SHA256", info.SHA256)
	writeJSON(c.w, http.StatusCreated, map[string]any{"key": rel, "size": info.Size, "sha256": info.SHA256})
}

// failUpload separates what the client did from what the server did.
func (a *ObjectAPI) failUpload(c call, err, clientSide error) {
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &mbe), errors.Is(err, blob.ErrTooLarge):
		writeError(c.w, http.StatusRequestEntityTooLarge, "file too large", "")
	case clientSide != nil && errors.Is(clientSide, os.ErrDeadlineExceeded):
		writeError(c.w, http.StatusRequestTimeout, "the upload stopped arriving", "")
	case clientSide != nil && !errors.Is(err, blob.ErrType):
		// The connection broke or the client sent a malformed body.
		writeError(c.w, http.StatusBadRequest, "the upload was interrupted", "")
	default:
		a.fail(c, err)
	}
}

func (a *ObjectAPI) getBlob(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	f, err := a.blobs.Open(c.r.Context(), c.full(rel))
	if err != nil {
		a.fail(c, err)
		return
	}
	defer f.Close()
	info := f.Info()
	if rng := c.r.Header.Get("Range"); strings.Count(rng, ",") >= maxRanges {
		c.w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", info.Size))
		writeError(c.w, http.StatusRequestedRangeNotSatisfiable, "too many ranges", "")
		return
	}
	h := c.w.Header()
	h.Set("Content-Type", f.ContentType())
	// Weak, because it is made from the size and time, not the content.
	h.Set("ETag", fmt.Sprintf(`W/"%d-%d"`, info.Size, info.ModTime.UnixNano()))
	// ServeContent does the rest: Range, If-Range, If-None-Match, HEAD, 206/304/416.
	rd := &watched{File: f}
	http.ServeContent(c.w, c.r, "", info.ModTime, rd)
	if rd.err != nil {
		// ServeContent has already sent the status and the length of the file as
		// it was, and cannot take them back. net/http drops the connection when a
		// handler returns short of its Content-Length (and resets an HTTP/2
		// stream), so the client sees a broken download and never one that looks
		// complete; all that is left to do here is say so in the log.
		a.log.Error("blob download failed part-way", "path", c.r.URL.Path, "err", rd.err)
	}
}

// watched remembers a read failure that is the server's, not the client's: the
// file changed or went missing, or the store failed. A client that hangs up
// surfaces as a cancelled context and is not one.
type watched struct {
	*blob.File
	err error
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.File.Read(p)
	if err != nil && err != io.EOF && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		w.err = err
	}
	return n, err
}

func (a *ObjectAPI) deleteBlob(c call) {
	rel, ok := c.key()
	if !ok {
		return
	}
	if err := a.blobs.Delete(c.r.Context(), c.full(rel)); err != nil {
		a.fail(c, err)
		return
	}
	c.w.WriteHeader(http.StatusNoContent)
}
