package store

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeS3 is an in-memory S3 server for the tests, path-style, speaking just what
// S3 does for the calls the store makes: PutObject, GetObject (with Range),
// HeadObject, DeleteObject, ListObjectsV2 with paging, HeadBucket and the four
// multipart calls. It is deliberately strict where a real server is, so that a
// store that gets the protocol wrong fails here and not only in production:
//
//   - the request must be signed with the access key it was given,
//   - a payload whose x-amz-content-sha256 does not match its bytes is refused,
//   - a part under minPartForComplete (other than the last) fails Complete, as
//     S3 does with EntityTooSmall; the store's own tests set it to the size of
//     their small parts,
//   - a range that starts at or past the end is 416.
//
// Its knobs let a test make it misbehave.
type fakeS3 struct {
	t         *testing.T
	srv       *httptest.Server
	bucket    string
	accessKey string

	mu      sync.Mutex
	objs    map[string]*fakeObject
	uploads map[string]*fakeUpload
	nextID  int
	log     []string // "METHOD /path?query" of every request, in order

	// Knobs.
	pageSize    int                            // keys per list page; 0 means 1000
	ignoreRange bool                           // answer a Range request with the whole object, 200
	noEncoding  bool                           // ignore encoding-type=url and send keys as they are
	hook        func(r *http.Request)          // called for every request, before it is handled; may block or sleep
	drop        func(r *http.Request) dropMode // lose the connection instead of (or after) answering
	inject      func(r *http.Request) int      // a status to answer with instead; 0 means behave
	afterPut    func(key string)               // called after an object is stored, before the reply
	clock       func() time.Time               // LastModified; default time.Now
	minPart     int                            // parts under this fail Complete (but the last)
	maxBody     int                            // largest request body seen, in bytes
	partSizes   []int                          // size of every part received
	completed   int                            // multipart uploads completed
	aborted     int                            // multipart uploads aborted
	signedAs    map[string]bool                // access keys seen in Authorization headers
}

type fakeObject struct {
	data []byte
	etag string
	mod  time.Time
}

type fakeUpload struct {
	key   string
	parts map[int][]byte
	etags map[int]string
}

// dropMode is what a lost connection did: nothing happened, or the request was
// carried out and only the answer was lost, which a client cannot tell apart.
type dropMode int

const (
	dropNone   dropMode = iota
	dropBefore          // the request never took effect
	dropAfter           // it took effect; the answer never came
)

func closeConn(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			conn.Close()
		}
	}
}

func newFakeS3(t *testing.T) *fakeS3 {
	t.Helper()
	f := &fakeS3{t: t, bucket: "test-bucket", accessKey: "AKTESTKEY", objs: map[string]*fakeObject{},
		uploads: map[string]*fakeUpload{}, signedAs: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		drop := f.drop
		f.mu.Unlock()
		mode := dropNone
		if drop != nil {
			mode = drop(r)
		}
		switch mode {
		case dropBefore:
			closeConn(w)
		case dropAfter:
			f.serve(httptest.NewRecorder(), r) // carried out, and nobody hears of it
			closeConn(w)
		default:
			f.serve(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// set changes the fake's knobs while requests may be running.
func (f *fakeS3) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fakeS3) now() time.Time {
	if f.clock != nil {
		return f.clock()
	}
	return time.Now()
}

// store returns an S3 store pointed at the fake.
func (f *fakeS3) store(part int64) *S3 {
	f.t.Helper()
	s, err := OpenS3(S3Options{
		Endpoint: f.srv.URL, AccessKey: f.accessKey, SecretKey: "secret-never-shown", Bucket: f.bucket,
		PartSize: part, Attempts: 1, allowSmallParts: true,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *fakeS3) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ks []string
	for k := range f.objs {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func (f *fakeS3) put(key, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[key] = &fakeObject{data: []byte(body), etag: etagOf([]byte(body)), mod: f.now()}
}

func (f *fakeS3) openUploads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.uploads)
}

func etagOf(b []byte) string {
	sum := md5.Sum(b)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

type s3Error struct {
	XMLName xml.Name `xml:"Error"`
	Code    string
	Message string
}

func fail(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return // a HEAD has no body; the SDK works the error out from the status
	}
	_ = xml.NewEncoder(w).Encode(s3Error{Code: code, Message: msg})
}

func (f *fakeS3) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.log = append(f.log, r.Method+" "+r.URL.RequestURI())
	if r.Method == http.MethodPut && len(body) > f.maxBody {
		f.maxBody = len(body) // an upload; the XML of a Complete is not a part
	}
	inject, hook := f.inject, f.hook
	f.mu.Unlock()
	if hook != nil {
		hook(r)
	}

	// Signed with the key we were given.
	auth := r.Header.Get("Authorization")
	if i := strings.Index(auth, "Credential="); i >= 0 {
		key, _, _ := strings.Cut(auth[i+len("Credential="):], "/")
		f.mu.Lock()
		f.signedAs[key] = true
		f.mu.Unlock()
		if key != f.accessKey {
			fail(w, r, 403, "InvalidAccessKeyId", "unknown key "+key)
			return
		}
	} else {
		fail(w, r, 403, "AccessDenied", "unsigned request")
		return
	}
	if sum := r.Header.Get("X-Amz-Content-Sha256"); len(body) > 0 && sum != "" && !strings.HasPrefix(sum, "UNSIGNED") && !strings.HasPrefix(sum, "STREAMING") {
		got := sha256.Sum256(body)
		if hex.EncodeToString(got[:]) != sum {
			fail(w, r, 400, "XAmzContentSHA256Mismatch", "payload does not match its hash")
			return
		}
	}
	if inject != nil {
		if code := inject(r); code != 0 {
			fail(w, r, code, "InternalError", "injected")
			return
		}
	}

	// Path-style: /bucket or /bucket/key.
	p := strings.TrimPrefix(r.URL.EscapedPath(), "/")
	bucket, rawKey, _ := strings.Cut(p, "/")
	if bucket != f.bucket {
		fail(w, r, 404, "NoSuchBucket", "no such bucket")
		return
	}
	key, err := url.PathUnescape(rawKey)
	if err != nil {
		fail(w, r, 400, "InvalidURI", "bad key")
		return
	}
	q := r.URL.Query()

	switch {
	case key == "" && r.Method == http.MethodHead:
		w.WriteHeader(200)
	case key == "" && r.Method == http.MethodGet && q.Get("list-type") == "2":
		f.list(w, r, q)
	case key == "":
		fail(w, r, 400, "InvalidRequest", "not supported")

	case r.Method == http.MethodPost && q.Has("uploads"):
		f.mu.Lock()
		f.nextID++
		id := fmt.Sprintf("upload-%d", f.nextID)
		f.uploads[id] = &fakeUpload{key: key, parts: map[int][]byte{}, etags: map[int]string{}}
		f.mu.Unlock()
		xmlOut(w, struct {
			XMLName  xml.Name `xml:"InitiateMultipartUploadResult"`
			Bucket   string
			Key      string
			UploadId string
		}{Bucket: f.bucket, Key: key, UploadId: id})

	case r.Method == http.MethodPut && q.Has("uploadId"):
		n, _ := strconv.Atoi(q.Get("partNumber"))
		f.mu.Lock()
		u := f.uploads[q.Get("uploadId")]
		if u == nil || u.key != key || n < 1 {
			f.mu.Unlock()
			fail(w, r, 404, "NoSuchUpload", "no such upload")
			return
		}
		u.parts[n] = body
		u.etags[n] = etagOf(body)
		f.partSizes = append(f.partSizes, len(body))
		f.mu.Unlock()
		w.Header().Set("ETag", etagOf(body))
		w.WriteHeader(200)

	case r.Method == http.MethodPost && q.Has("uploadId"):
		f.complete(w, r, key, q.Get("uploadId"), body)

	case r.Method == http.MethodDelete && q.Has("uploadId"):
		f.mu.Lock()
		_, ok := f.uploads[q.Get("uploadId")]
		delete(f.uploads, q.Get("uploadId"))
		if ok {
			f.aborted++
		}
		f.mu.Unlock()
		if !ok {
			fail(w, r, 404, "NoSuchUpload", "no such upload")
			return
		}
		w.WriteHeader(204)

	case r.Method == http.MethodPut:
		f.mu.Lock()
		f.objs[key] = &fakeObject{data: body, etag: etagOf(body), mod: f.now()}
		after := f.afterPut
		f.mu.Unlock()
		if after != nil {
			after(key)
		}
		w.Header().Set("ETag", etagOf(body))
		w.WriteHeader(200)

	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		f.read(w, r, key)

	case r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.objs, key)
		f.mu.Unlock()
		w.WriteHeader(204) // as S3: success whether or not it was there

	default:
		fail(w, r, 405, "MethodNotAllowed", r.Method)
	}
}

func xmlOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(200)
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(v)
}

func (f *fakeS3) read(w http.ResponseWriter, r *http.Request, key string) {
	f.mu.Lock()
	o := f.objs[key]
	ignore := f.ignoreRange
	f.mu.Unlock()
	if o == nil {
		fail(w, r, 404, "NoSuchKey", "no such key")
		return
	}
	data := o.data
	h := w.Header()
	h.Set("ETag", o.etag)
	h.Set("Last-Modified", o.mod.UTC().Format(http.TimeFormat))
	h.Set("Accept-Ranges", "bytes")
	status := 200
	if rng := r.Header.Get("Range"); rng != "" && !ignore {
		spec := strings.TrimPrefix(rng, "bytes=")
		a, b, _ := strings.Cut(spec, "-")
		start, _ := strconv.Atoi(a)
		end := len(data) - 1
		if b != "" {
			end, _ = strconv.Atoi(b)
		}
		if end < start {
			// An end before the start: not a range any object can satisfy.
			h.Set("Content-Range", fmt.Sprintf("bytes */%d", len(data)))
			fail(w, r, 416, "InvalidRange", "The requested range is not satisfiable")
			return
		}
		if start >= len(data) {
			h.Set("Content-Range", fmt.Sprintf("bytes */%d", len(data)))
			fail(w, r, 416, "InvalidRange", "The requested range is not satisfiable")
			return
		}
		if end >= len(data) {
			end = len(data) - 1
		}
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		data = data[start : end+1]
		status = 206
	}
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (f *fakeS3) complete(w http.ResponseWriter, r *http.Request, key, id string, body []byte) {
	var req struct {
		Parts []struct {
			PartNumber int
			ETag       string
		} `xml:"Part"`
	}
	if err := xml.Unmarshal(body, &req); err != nil || len(req.Parts) == 0 {
		fail(w, r, 400, "MalformedXML", "bad complete request")
		return
	}
	f.mu.Lock()
	u := f.uploads[id]
	if u == nil || u.key != key {
		f.mu.Unlock()
		fail(w, r, 404, "NoSuchUpload", "no such upload")
		return
	}
	var data []byte
	var sums []byte
	for i, p := range req.Parts {
		part, ok := u.parts[p.PartNumber]
		if !ok || u.etags[p.PartNumber] != p.ETag || (i > 0 && p.PartNumber <= req.Parts[i-1].PartNumber) {
			f.mu.Unlock()
			fail(w, r, 400, "InvalidPart", "a part is missing, out of order, or its ETag differs")
			return
		}
		if i < len(req.Parts)-1 && len(part) < f.minPart {
			f.mu.Unlock()
			fail(w, r, 400, "EntityTooSmall", "a part other than the last is too small")
			return
		}
		data = append(data, part...)
		s := md5.Sum(part)
		sums = append(sums, s[:]...)
	}
	m := md5.Sum(sums)
	etag := fmt.Sprintf(`"%s-%d"`, hex.EncodeToString(m[:]), len(req.Parts))
	f.objs[key] = &fakeObject{data: data, etag: etag, mod: f.now()}
	delete(f.uploads, id)
	f.completed++
	f.mu.Unlock()
	xmlOut(w, struct {
		XMLName xml.Name `xml:"CompleteMultipartUploadResult"`
		Bucket  string
		Key     string
		ETag    string
	}{Bucket: f.bucket, Key: key, ETag: etag})
}

type listContent struct {
	Key          string `xml:",innerxml"`
	LastModified string
	ETag         string
	Size         int
	StorageClass string
}

// rawXML escapes the characters XML reserves and nothing else.
func rawXML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func (f *fakeS3) list(w http.ResponseWriter, r *http.Request, q url.Values) {
	prefix := q.Get("prefix")
	after := q.Get("continuation-token")
	enc := q.Get("encoding-type") == "url" && !f.noEncoding
	max := 1000
	if f.pageSize > 0 {
		max = f.pageSize
	}
	if m, err := strconv.Atoi(q.Get("max-keys")); err == nil && m > 0 && m < max {
		max = m
	}
	f.mu.Lock()
	var keys []string
	for k := range f.objs {
		if strings.HasPrefix(k, prefix) && k > after {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	truncated := len(keys) > max
	if truncated {
		keys = keys[:max]
	}
	var contents []listContent
	for _, k := range keys {
		o := f.objs[k]
		// Unencoded, a key goes into the XML as it is, control characters and all, as
		// S3 sends it, and an XML parser then refuses the page. Encoded, it is safe.
		name := "<Key>" + rawXML(k) + "</Key>"
		if enc {
			name = "<Key>" + url.QueryEscape(k) + "</Key>"
		}
		contents = append(contents, listContent{Key: name, LastModified: o.mod.UTC().Format("2006-01-02T15:04:05.000Z"),
			ETag: o.etag, Size: len(o.data), StorageClass: "STANDARD"})
	}
	f.mu.Unlock()
	out := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		Name                  string
		Prefix                string
		KeyCount              int
		MaxKeys               int
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		EncodingType          string `xml:",omitempty"`
		Contents              []listContent
	}{Name: f.bucket, Prefix: prefix, KeyCount: len(contents), MaxKeys: max, IsTruncated: truncated, Contents: contents}
	if enc {
		out.Prefix = url.QueryEscape(prefix)
		out.EncodingType = "url"
	}
	if truncated {
		out.NextContinuationToken = keys[len(keys)-1] // the marker is "the last key given"
	}
	xmlOut(w, out)
}
