package store

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// The S3 store (design 04, G11): the same flat namespace as Local, held in one
// bucket of an S3-compatible object store (Garage in production).
//
// It follows the way the existing s3-go-client talks to Garage: static
// credentials and nothing read from the ambient AWS environment, path-style
// addressing, and checksums only where an operation requires them, because the
// aws-chunked trailers the SDK would otherwise add are not understood by every
// S3-compatible server.
//
// What differs from Local, and how it is made the same:
//
//   - A bucket has no folders, so there is nothing to prune on Delete, but it
//     would also happily hold "a" and "a/b" together. Put checks for that and
//     reports ErrConflict, as Local must, because the desktop and cloud trees
//     are one tree (W10, W39). The check and the write must be one step or two
//     writers could each see the other's name free, and the gateway's locks are
//     per key, not per tree, so the store holds its own guard: a Put waits while
//     another Put of a parent or a child of its key is in flight (nsGuard). That
//     covers one process, which is what the orchestrator is (design 04: one
//     instance). Another process writing to the same bucket is not excluded.
//   - A Put must stream and must not leave a partial object. Anything up to one
//     part is a single PutObject; more is a multipart upload, which a bucket
//     publishes only when it is completed, and which is aborted on any failure
//     before that. So a reader sees the old object or the new one, as with Local.
//   - The one thing a network adds is a publishing request that took effect and
//     whose answer was lost. Put then looks at the object; if it still cannot
//     tell, it returns ErrUncertain, which is not a plain failure (see store.go).
//   - Errors name the key, never the endpoint, the bucket or the credentials.

// S3Options say where the bucket is and how to reach it.
type S3Options struct {
	// Endpoint is the base URL of the S3 API, e.g. https://garage.example.org.
	Endpoint string
	// Region the bucket is in. Garage accepts any; it is part of the signature.
	Region string
	// AccessKey and SecretKey are static credentials. They come from the
	// environment or an untracked file, never a tracked one (W18).
	AccessKey, SecretKey string
	// Bucket holds the tree. The store keeps nothing outside it.
	Bucket string

	// PartSize is the size of one part of a multipart upload, and so the most a
	// Put holds in memory (plus one more while it looks ahead). 0 means 8 MiB.
	// S3 refuses parts under 5 MiB other than the last.
	PartSize int64

	// HTTPClient, if set, carries the requests. The default is a client with no
	// overall timeout, because an upload of a large recording is long; the
	// caller's context bounds each call instead.
	HTTPClient *http.Client

	// allowSmallParts lets a test in this package use parts under 5 MiB against
	// a fake server; a real one would refuse them at Complete.
	allowSmallParts bool

	// Attempts is how many times the SDK tries a request that fails in a way
	// that is worth retrying. 0 means 5, as in s3-go-client.
	Attempts int
}

const (
	defaultPartSize = 8 << 20
	defaultAttempts = 5
	// minPart is what S3 accepts for every part but the last.
	minPart = MinS3PartSize
)

// MinS3PartSize is the smallest part S3 accepts for any part but the last; see
// config.MinS3PartSize, which is the same number.
const MinS3PartSize = 5 << 20

// MaxS3PartSize is the largest part this store will hold in memory. S3 takes
// parts of up to 5 GiB, but a Put keeps one part at a time in memory and a
// misconfigured size would otherwise be a way to exhaust the server; see
// config.MaxS3PartSize, which is the same number.
const MaxS3PartSize = 256 << 20

// S3 is a Store in a bucket. Build one with OpenS3.
type S3 struct {
	client   *s3.Client
	bucket   string
	partSize int64
	ns       *nsGuard
}

var _ Store = (*S3)(nil)

// Errors OpenS3 reports for options it cannot work with.
var (
	ErrS3Endpoint    = errors.New("s3 store: no endpoint")
	ErrS3Credentials = errors.New("s3 store: no access key or secret key")
	ErrS3Bucket      = errors.New("s3 store: no bucket")
	ErrS3PartSize    = errors.New("s3 store: part size must be between 5 MiB (what S3 accepts) and 256 MiB (what an upload may hold in memory)")
)

// OpenS3 builds the store. It does not contact the server; call Check to learn
// at startup that the endpoint, the credentials and the bucket are right.
func OpenS3(o S3Options) (*S3, error) {
	switch {
	case o.Endpoint == "":
		return nil, ErrS3Endpoint
	case o.AccessKey == "" || o.SecretKey == "":
		return nil, ErrS3Credentials
	case o.Bucket == "":
		return nil, ErrS3Bucket
	}
	part := o.PartSize
	if part == 0 {
		part = defaultPartSize
	}
	// A test store with tiny parts talks to a fake that does not care; a real
	// one would refuse them at Complete, far from the cause. Anything below the
	// floor must be asked for knowingly, by a test in this package.
	if (part < minPart && !o.allowSmallParts) || part < 0 || part > MaxS3PartSize {
		return nil, ErrS3PartSize
	}
	attempts := o.Attempts
	if attempts == 0 {
		attempts = defaultAttempts
	}
	hc := o.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	region := o.Region
	if region == "" {
		region = "us-east-1"
	}
	cfg := aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(o.AccessKey, o.SecretKey, ""),
		HTTPClient:  hc,
		Retryer: func() aws.Retryer {
			return retry.NewStandard(func(so *retry.StandardOptions) { so.MaxAttempts = attempts })
		},
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	client := s3.NewFromConfig(cfg, func(so *s3.Options) {
		so.BaseEndpoint = aws.String(o.Endpoint)
		so.UsePathStyle = true
	})
	return &S3{client: client, bucket: o.Bucket, partSize: part, ns: newNSGuard()}, nil
}

// Check says whether the bucket can be reached with these credentials.
//
// A HEAD has no body, so the server's own error code never arrives, only a status;
// the two that an operator will meet are said in words, because "Forbidden" does
// not say whose fault it is.
func (s *S3) Check(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)})
	if err == nil {
		return nil
	}
	if ctx.Err() == nil {
		if re, ok := errors.AsType[*awshttp.ResponseError](err); ok {
			switch re.HTTPStatusCode() {
			case http.StatusForbidden:
				return errors.New("check the bucket: the access key or secret was refused, or may not use this bucket (403)")
			case http.StatusNotFound:
				return errors.New("check the bucket: there is no such bucket at this endpoint (404)")
			}
		}
	}
	return s3Err(ctx, "check the bucket of", "", err)
}

// --- errors ---------------------------------------------------------------------------

// s3Err describes a failed call by key and keeps what went wrong, and drops
// what the SDK adds that must not travel: a url.Error prints the full URL (the
// endpoint, the bucket, the key), and an operation error the request id and the
// endpoint. errors.Is still sees ctx's error and ErrNotFound-style causes.
func s3Err(ctx context.Context, op, key string, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	// A deadline or a cancellation can arrive with the context still live (a client
	// timeout in the transport), wrapped in a url.Error that prints the whole URL.
	// Hand back the sentinel alone, so errors.Is works and nothing else comes along.
	for _, sentinel := range []error{context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, sentinel) {
			if key == "" {
				return fmt.Errorf("%s: %w", op, sentinel)
			}
			return fmt.Errorf("%s %q: %w", op, key, sentinel)
		}
	}
	what := "the object store could not be reached"
	if api, ok := errors.AsType[smithy.APIError](err); ok {
		what = "the object store refused it: " + api.ErrorCode()
	}
	if key == "" {
		return fmt.Errorf("%s: %s", op, what)
	}
	return fmt.Errorf("%s %q: %s", op, key, what)
}

func isNotFound(err error) bool {
	var nsk *types.NoSuchKey
	var nf *types.NotFound
	if errors.As(err, &nsk) || errors.As(err, &nf) {
		return true
	}
	if api, ok := errors.AsType[smithy.APIError](err); ok {
		switch api.ErrorCode() {
		case "NoSuchKey", "NotFound", "404":
			return true
		}
	}
	return false
}

func isInvalidRange(err error) bool {
	var api smithy.APIError
	return errors.As(err, &api) && (api.ErrorCode() == "InvalidRange" || api.ErrorCode() == "416")
}

// readErr reports a failure of the reader a Put was given. That error is the
// caller's own, not the object store's, so it is passed on as it is (errors.Is
// still sees it), not described as a store failure.
func readErr(ctx context.Context, key string, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	return fmt.Errorf("put %q: reading the content: %w", key, err)
}

func notFound(key string) error { return fmt.Errorf("%w: %q", ErrNotFound, key) }

// --- reads ----------------------------------------------------------------------------

func (s *S3) head(ctx context.Context, op, key string) (Info, string, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		if isNotFound(err) {
			return Info{}, "", notFound(key)
		}
		return Info{}, "", s3Err(ctx, op, key, err)
	}
	return Info{Key: key, Size: aws.ToInt64(out.ContentLength), ModTime: aws.ToTime(out.LastModified)}, aws.ToString(out.ETag), nil
}

// Stat reports an object without reading it.
func (s *S3) Stat(ctx context.Context, key string) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	if err := ValidKey(key); err != nil {
		return Info{}, err
	}
	info, _, err := s.head(ctx, "stat", key)
	return info, err
}

// Get opens an object. The caller closes the reader.
func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, Info{}, err
	}
	if err := ValidKey(key); err != nil {
		return nil, Info{}, err
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		if isNotFound(err) {
			return nil, Info{}, notFound(key)
		}
		return nil, Info{}, s3Err(ctx, "get", key, err)
	}
	info := Info{Key: key, Size: aws.ToInt64(out.ContentLength), ModTime: aws.ToTime(out.LastModified)}
	return &errReader{rc: out.Body, ctx: ctx, op: "read", key: key}, info, nil
}

// errReader keeps a failure part-way through a body from carrying the URL the
// transport was fetching.
type errReader struct {
	rc  io.ReadCloser
	ctx context.Context
	op  string
	key string
}

func (e *errReader) Read(p []byte) (int, error) {
	n, err := e.rc.Read(p)
	if err != nil && err != io.EOF {
		return n, s3Err(e.ctx, e.op, e.key, err)
	}
	return n, err
}

func (e *errReader) Close() error { return e.rc.Close() }

// GetRange opens length bytes of an object starting at offset; a negative
// length means to the end.
func (s *S3) GetRange(ctx context.Context, key string, offset, length int64) (io.ReadCloser, Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, Info{}, err
	}
	if err := ValidKey(key); err != nil {
		return nil, Info{}, err
	}
	if offset < 0 {
		return nil, Info{}, fmt.Errorf("%w: offset %d", ErrInvalidRange, offset)
	}
	empty := func(info Info) (io.ReadCloser, Info, error) {
		if offset > info.Size {
			return nil, Info{}, fmt.Errorf("%w: offset %d is past the end of %q (%d bytes)", ErrInvalidRange, offset, key, info.Size)
		}
		return io.NopCloser(bytes.NewReader(nil)), info, nil
	}
	if length == 0 {
		info, _, err := s.head(ctx, "stat", key)
		if err != nil {
			return nil, Info{}, err
		}
		return empty(info)
	}
	rng := "bytes=" + strconv.FormatInt(offset, 10) + "-"
	// The last byte wanted is offset+length-1, which for a length near MaxInt64
	// does not fit; such a length asks for everything to the end.
	if length > 0 && length-1 <= math.MaxInt64-offset {
		rng += strconv.FormatInt(offset+length-1, 10)
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Range: aws.String(rng)})
	if err != nil {
		if isNotFound(err) {
			return nil, Info{}, notFound(key)
		}
		if isInvalidRange(err) {
			// Past the end, or an empty object: the size says which.
			info, _, herr := s.head(ctx, "stat", key)
			if herr != nil {
				return nil, Info{}, herr
			}
			return empty(info)
		}
		return nil, Info{}, s3Err(ctx, "get", key, err)
	}
	body := io.ReadCloser(&errReader{rc: out.Body, ctx: ctx, op: "read", key: key})
	info := Info{Key: key, ModTime: aws.ToTime(out.LastModified)}
	if total, ok := totalOf(aws.ToString(out.ContentRange)); ok {
		info.Size = total
		return body, info, nil
	}
	// No Content-Range: the server ignored Range and sent the whole object (200).
	// Take the range from it here rather than hand back the wrong bytes.
	info.Size = aws.ToInt64(out.ContentLength)
	if offset > info.Size {
		_ = body.Close()
		return nil, Info{}, fmt.Errorf("%w: offset %d is past the end of %q (%d bytes)", ErrInvalidRange, offset, key, info.Size)
	}
	if _, err := io.CopyN(io.Discard, body, offset); err != nil {
		_ = body.Close()
		return nil, Info{}, s3Err(ctx, "read", key, err)
	}
	if length < 0 {
		return body, info, nil
	}
	return limited{io.LimitReader(body, length), body}, info, nil
}

type limited struct {
	io.Reader
	c io.Closer
}

func (l limited) Close() error { return l.c.Close() }

// totalOf reads the object's whole size from "bytes first-last/total".
func totalOf(contentRange string) (int64, bool) {
	_, after, ok := strings.Cut(contentRange, "/")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(after, 10, 64)
	return n, err == nil && n >= 0
}

// --- writes ---------------------------------------------------------------------------

// conflicts reports whether key cannot be written because of what is stored: an
// object at a whole-segment prefix of it, or one below it.
func (s *S3) conflicts(ctx context.Context, key string) error {
	out, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket), Prefix: aws.String(key + "/"), MaxKeys: aws.Int32(1),
		// Encoded, as in List: a key below ours that another tool left with a character
		// XML cannot carry would otherwise fail the page, and with it the check. Only
		// whether there is one is asked, so nothing needs decoding.
		EncodingType: types.EncodingTypeUrl,
	})
	if err != nil {
		return s3Err(ctx, "put", key, err)
	}
	if len(out.Contents) > 0 {
		return fmt.Errorf("%w: %q is a prefix of stored objects", ErrConflict, key)
	}
	for i := range len(key) {
		if key[i] != '/' {
			continue
		}
		parent := key[:i]
		if _, _, err := s.head(ctx, "put", parent); err == nil {
			return fmt.Errorf("%w: %q lies below the stored object %q", ErrConflict, key, parent)
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// nsGuard keeps a Put of a key from running alongside a Put of a parent or a
// child of it. The names are checked for conflict and then written, and without
// this two such writers could each find the other's name free. Puts of one key
// and of unrelated keys are never held up.
type nsGuard struct {
	mu      sync.Mutex
	held    map[string]int // keys with a Put in flight, and how many
	changed chan struct{}  // closed, and replaced, whenever a Put ends
}

func newNSGuard() *nsGuard {
	return &nsGuard{held: map[string]int{}, changed: make(chan struct{})}
}

// related says whether one key is a whole-segment prefix of the other.
func related(a, b string) bool {
	return strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// acquire waits until no Put of a parent or child of key is in flight, or ctx
// ends, and returns the function that ends this one.
func (g *nsGuard) acquire(ctx context.Context, key string) (func(), error) {
	for {
		g.mu.Lock()
		blocked := false
		for k := range g.held {
			if related(k, key) {
				blocked = true
				break
			}
		}
		if !blocked {
			g.held[key]++
			g.mu.Unlock()
			var once sync.Once
			return func() {
				once.Do(func() {
					g.mu.Lock()
					if g.held[key]--; g.held[key] == 0 {
						delete(g.held, key)
					}
					close(g.changed)
					g.changed = make(chan struct{})
					g.mu.Unlock()
				})
			}, nil
		}
		wait := g.changed
		g.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// fill reads from r into buf, from the start, until it holds limit bytes or the
// source ends, and returns it. The buffer GROWS as bytes arrive, up to limit and
// no further, and is not sized up front: a Put of two hundred bytes must not cost
// a whole part, however large parts are set to be. A buffer handed back in is
// reused, so a large Put holds one part's worth and not one per part.
//
// Only the source's own io.EOF is an end. io.ReadFull would turn a short read
// into io.ErrUnexpectedEOF, which is also what net/http gives for a request body
// cut short, and the two cannot then be told apart: a truncated upload would look
// like a complete one. The error is nil only when the buffer holds limit bytes.
func fill(r io.Reader, buf []byte, limit int) ([]byte, error) {
	buf = buf[:0]
	for empty := 0; len(buf) < limit; {
		if len(buf) == cap(buf) {
			grown := make([]byte, len(buf), min(max(2*cap(buf), 64<<10), limit))
			copy(grown, buf)
			buf = grown
		}
		m, err := r.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+m]
		if err != nil {
			return buf, err
		}
		if m == 0 {
			if empty++; empty >= 100 {
				return buf, io.ErrNoProgress
			}
		} else {
			empty = 0
		}
	}
	return buf, nil
}

// maybeCommitted says whether a failed publishing request may nonetheless have
// taken effect: no answer came (a transport error, a timeout, the context ending)
// or the server itself failed. A refusal (the other 4xx) did not.
func maybeCommitted(err error) bool {
	if re, ok := errors.AsType[*awshttp.ResponseError](err); ok {
		code := re.HTTPStatusCode()
		return code == 0 || code >= 500 || code == http.StatusRequestTimeout
	}
	return true
}

func sameETag(a, b string) bool {
	return a != "" && b != "" && strings.Trim(a, `"`) == strings.Trim(b, `"`)
}

// multipartETag is the ETag S3 gives a completed multipart upload: the MD5 of the
// parts' MD5s, and the number of parts. "" if a part's ETag is not an MD5.
func multipartETag(parts []types.CompletedPart) string {
	h := md5.New()
	for _, p := range parts {
		raw, err := hex.DecodeString(strings.Trim(aws.ToString(p.ETag), `"`))
		if err != nil {
			return ""
		}
		h.Write(raw)
	}
	return fmt.Sprintf("%x-%d", h.Sum(nil), len(parts))
}

type outcome int

const (
	didNotHappen outcome = iota
	happened
	notKnown
)

// settle finds out what became of a publishing request whose answer was lost, by
// looking at the object: it is ours (the request took effect), it is as it was
// before (it did not), or it is neither or cannot be read (not known). It uses a
// context of its own, because the caller's may be what ended the request.
func (s *S3) settle(ctx context.Context, key, ours, before string) (outcome, Info) {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	info, etag, err := s.head(sctx, "stat", key)
	switch {
	case err == nil && sameETag(etag, ours):
		return happened, info
	case err == nil && sameETag(etag, before):
		return didNotHappen, Info{}
	case errors.Is(err, ErrNotFound) && before == "":
		return didNotHappen, Info{}
	}
	return notKnown, Info{}
}

// Put stores r under key, replacing any object already there.
func (s *S3) Put(ctx context.Context, key string, r io.Reader) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	if err := ValidKey(key); err != nil {
		return Info{}, err
	}
	release, err := s.ns.acquire(ctx, key)
	if err != nil {
		return Info{}, err
	}
	defer release()
	if err := s.conflicts(ctx, key); err != nil {
		return Info{}, err
	}
	// What is there now, so that a publishing request whose answer is lost can be
	// told from one that never took effect.
	_, before, err := s.head(ctx, "put", key)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return Info{}, err
		}
		before = ""
	}

	// The digest is taken as the bytes pass, whichever way they go. The reader is
	// wrapped so that a look-ahead byte is hashed once, when it is first read.
	h := sha256.New()
	br := bufio.NewReader(io.TeeReader(ctxReader{ctx, r}, h))

	var buf []byte // grown as bytes arrive, see fill
	var (
		total    int64
		uploadID *string
		parts    []types.CompletedPart
		etag     string
		ours     string // the ETag the object will have, if we can know it
		modTime  time.Time
		settled  bool
	)
	// Whatever goes wrong after the upload was begun, it is abandoned, with a
	// context of its own: the caller's may be what ended.
	abort := func() {
		if uploadID == nil {
			return
		}
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_, _ = s.client.AbortMultipartUpload(actx, &s3.AbortMultipartUploadInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: uploadID,
		})
	}
	// publishFailed decides what a failed publishing request means. It returns an
	// error, or, if the request turns out to have taken effect, nil.
	publishFailed := func(perr error) error {
		if !maybeCommitted(perr) {
			abort()
			return s3Err(ctx, "put", key, perr)
		}
		switch got, info := s.settle(ctx, key, ours, before); got {
		case happened:
			settled, modTime = true, info.ModTime
			return nil
		case didNotHappen:
			abort()
			return s3Err(ctx, "put", key, perr)
		}
		abort() // if it did not happen after all, the parts are not left behind
		return fmt.Errorf("put %q: %w: the request was sent and its answer lost, and the object cannot be told from before", key, ErrUncertain)
	}

	for number := int32(1); ; number++ {
		var err error
		buf, err = fill(br, buf, int(s.partSize))
		n := len(buf)
		more := false
		switch {
		case err == nil:
			// A full part. Is there anything after it? Peek reads one byte ahead
			// (through the hash) without losing it.
			if _, perr := br.Peek(1); perr == nil {
				more = true
			} else if perr != io.EOF {
				abort()
				return Info{}, readErr(ctx, key, perr)
			}
		case err == io.EOF:
			// The source ended: a short or empty last part.
		default:
			abort()
			return Info{}, readErr(ctx, key, err)
		}
		total += int64(n)

		if number == 1 && !more {
			sum := md5.Sum(buf[:n])
			ours = hex.EncodeToString(sum[:])
			out, perr := s.client.PutObject(ctx, &s3.PutObjectInput{
				Bucket: aws.String(s.bucket), Key: aws.String(key), Body: bytes.NewReader(buf[:n]),
			})
			if perr != nil {
				if err := publishFailed(perr); err != nil {
					return Info{}, err
				}
				break
			}
			etag = aws.ToString(out.ETag)
			break
		}
		if uploadID == nil {
			out, cerr := s.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
				Bucket: aws.String(s.bucket), Key: aws.String(key),
			})
			if cerr != nil {
				return Info{}, s3Err(ctx, "put", key, cerr)
			}
			uploadID = out.UploadId
		}
		up, uerr := s.client.UploadPart(ctx, &s3.UploadPartInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: uploadID,
			PartNumber: aws.Int32(number), Body: bytes.NewReader(buf[:n]),
		})
		if uerr != nil {
			abort()
			return Info{}, s3Err(ctx, "put", key, uerr)
		}
		parts = append(parts, types.CompletedPart{ETag: up.ETag, PartNumber: aws.Int32(number)})
		if !more {
			ours = multipartETag(parts)
			done, derr := s.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
				Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: uploadID,
				MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
			})
			if derr != nil {
				if err := publishFailed(derr); err != nil {
					return Info{}, err
				}
				break
			}
			etag = aws.ToString(done.ETag)
			break
		}
	}

	info := Info{Key: key, Size: total, SHA256: hex.EncodeToString(h.Sum(nil)), ModTime: time.Now()}
	if settled {
		info.ModTime = modTime // looked at after a lost answer: it is ours, with the bucket's time
		return info, nil
	}
	// The time the bucket gave it, if what is there is still what was written. A
	// Put reports what IT stored; if another writer has replaced the key since,
	// the clock is the honest answer, not that writer's time.
	if head, headETag, err := s.head(ctx, "stat", key); err == nil && etag != "" && headETag == etag {
		info.ModTime = head.ModTime
	}
	return info, nil
}

// Delete removes an object, or reports ErrNotFound. S3 reports success for a key
// that is not there, so the object is looked for first; another writer's delete
// can still land between the two, which is then reported as the success it is.
func (s *S3) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidKey(key); err != nil {
		return err
	}
	if _, _, err := s.head(ctx, "delete", key); err != nil {
		return err
	}
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil {
		return s3Err(ctx, "delete", key, err)
	}
	return nil
}

// List returns every object at or below prefix, sorted by key. Keys another
// tool put in the bucket that this tree could not hold (not a valid key) are
// not listed, as Local does not list them.
func (s *S3) List(ctx context.Context, prefix string) ([]Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validPrefix(prefix); err != nil {
		return nil, err
	}
	return s.list(ctx, prefix, false)
}

// ListBelow lists the objects strictly below dir, sorted by key: what List(dir)
// gives without an object named dir itself, and, on a bucket, without asking for
// more. A bucket's prefix is plain text, so List("users") asks for everything that
// begins with "users", and fetches the names and sizes of "usersish/..." to throw
// them away. ListBelow asks for "users/", which matches only what is under it. A
// Fence uses it.
func (s *S3) ListBelow(ctx context.Context, dir string) ([]Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ValidKey(dir); err != nil {
		return nil, err
	}
	return s.list(ctx, dir, true)
}

// list is List and ListBelow. below asks for the objects under prefix+"/" only.
func (s *S3) list(ctx context.Context, prefix string, below bool) ([]Info, error) {
	// Ask for URL-encoded keys: a bucket shared with other tools can hold a key with
	// a character XML 1.0 cannot carry, which a server sends raw and which then
	// breaks the whole page. The SDK does not decode them, so it is done here, and
	// only when the response says the server encoded them: one that ignores the
	// request sends keys as they are, and decoding those would turn "a+b" or
	// "50%25" into something else.
	in := &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), EncodingType: types.EncodingTypeUrl}
	switch {
	case below:
		in.Prefix = aws.String(prefix + "/")
	case prefix != "":
		// Plain prefix, then filtered to whole segments below: "corpora/a" must
		// match "corpora/a" and "corpora/a/x" and not "corpora/ab/x".
		in.Prefix = aws.String(prefix)
	}
	var out []Info
	pages := s3.NewListObjectsV2Paginator(s.client, in)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, s3Err(ctx, "list", prefix, err)
		}
		encoded := page.EncodingType == types.EncodingTypeUrl
		for _, o := range page.Contents {
			k := aws.ToString(o.Key)
			if encoded {
				dk, err := url.QueryUnescape(k)
				if err != nil {
					continue // not something this tree could have put there
				}
				k = dk
			}
			if prefix != "" && k != prefix && !strings.HasPrefix(k, prefix+"/") {
				continue
			}
			if ValidKey(k) != nil {
				continue
			}
			out = append(out, Info{Key: k, Size: aws.ToInt64(o.Size), ModTime: aws.ToTime(o.LastModified)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}
