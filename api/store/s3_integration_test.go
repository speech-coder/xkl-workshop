package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"testing"
)

// The conformance suite against a REAL S3-compatible server, to check the fake
// the other tests use against something that did not come from the same reading
// of the protocol. It is skipped unless a server is named in the environment:
//
//	XKL_S3_TEST_ENDPOINT   e.g. http://localhost:9000
//	XKL_S3_TEST_ACCESS_KEY, XKL_S3_TEST_SECRET_KEY, XKL_S3_TEST_BUCKET
//	XKL_S3_TEST_REGION     optional
//	XKL_S3_TEST_KEEPS_FOLDERS=1   for a filesystem-backed server (s2-server) that
//	                       leaves an empty folder behind when the last object in it
//	                       is deleted; two steps that reuse such a name are skipped
//
// Each case works under its own random prefix in the bucket and deletes what it
// made, so a shared bucket is safe, though a bucket you care about is better not
// used. For a throwaway one: s2-server (go install github.com/mojatter/s2/cmd/s2-server)
// with S2_SERVER_USER, S2_SERVER_PASSWORD and S2_SERVER_BUCKETS set.
func TestConformanceS3AgainstARealServer(t *testing.T) {
	endpoint := os.Getenv("XKL_S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("set XKL_S3_TEST_ENDPOINT (and _ACCESS_KEY, _SECRET_KEY, _BUCKET) to run against a real S3 server")
	}
	base, err := OpenS3(S3Options{
		Endpoint: endpoint, Region: os.Getenv("XKL_S3_TEST_REGION"),
		AccessKey: os.Getenv("XKL_S3_TEST_ACCESS_KEY"), SecretKey: os.Getenv("XKL_S3_TEST_SECRET_KEY"),
		Bucket: os.Getenv("XKL_S3_TEST_BUCKET"), PartSize: minPart,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := base.Check(context.Background()); err != nil {
		t.Fatalf("the server named in the environment is not usable: %v", err)
	}
	if os.Getenv("XKL_S3_TEST_KEEPS_FOLDERS") != "" {
		serverKeepsEmptyFolders = true
		defer func() { serverKeepsEmptyFolders = false }()
		t.Log("XKL_S3_TEST_KEEPS_FOLDERS is set: two steps that reuse a deleted folder's name as an object are NOT run")
	}
	runConformance(t, func(t *testing.T) Store {
		var b [8]byte
		_, _ = rand.Read(b[:])
		p := &prefixed{Store: base, prefix: "conformance-" + hex.EncodeToString(b[:]) + "/"}
		t.Cleanup(func() {
			ctx := context.Background()
			l, _ := p.List(ctx, "")
			for _, i := range l {
				_ = p.Delete(ctx, i.Key)
			}
		})
		return p
	}, 12<<20)
}

// prefixed keeps a Store inside one prefix of another, so that cases that expect
// an empty store can share a bucket. Keys come out as they went in.
type prefixed struct {
	Store
	prefix string
}

func (p *prefixed) k(key string) string {
	if key == "" {
		return key
	}
	return p.prefix + key
}

func (p *prefixed) Get(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := ValidKey(key); err != nil {
		return nil, Info{}, err
	}
	rc, i, err := p.Store.Get(ctx, p.k(key))
	i.Key = key
	return rc, i, scrub(err, p.prefix)
}

func (p *prefixed) GetRange(ctx context.Context, key string, off, n int64) (io.ReadCloser, Info, error) {
	if err := ValidKey(key); err != nil {
		return nil, Info{}, err
	}
	rc, i, err := p.Store.GetRange(ctx, p.k(key), off, n)
	i.Key = key
	return rc, i, scrub(err, p.prefix)
}

func (p *prefixed) Stat(ctx context.Context, key string) (Info, error) {
	if err := ValidKey(key); err != nil {
		return Info{}, err
	}
	i, err := p.Store.Stat(ctx, p.k(key))
	i.Key = key
	return i, scrub(err, p.prefix)
}

func (p *prefixed) Put(ctx context.Context, key string, r io.Reader) (Info, error) {
	if err := ValidKey(key); err != nil {
		return Info{}, err
	}
	i, err := p.Store.Put(ctx, p.k(key), r)
	i.Key = key
	return i, scrub(err, p.prefix)
}

func (p *prefixed) Delete(ctx context.Context, key string) error {
	if err := ValidKey(key); err != nil {
		return err
	}
	return scrub(p.Store.Delete(ctx, p.k(key)), p.prefix)
}

func (p *prefixed) List(ctx context.Context, prefix string) ([]Info, error) {
	if err := validPrefix(prefix); err != nil {
		return nil, err
	}
	full := strings.TrimSuffix(p.prefix, "/")
	if prefix != "" {
		full = p.prefix + prefix
	}
	l, err := p.Store.List(ctx, full)
	var out []Info
	for _, i := range l {
		if strings.HasPrefix(i.Key, p.prefix) {
			i.Key = strings.TrimPrefix(i.Key, p.prefix)
			out = append(out, i)
		}
	}
	return out, scrub(err, p.prefix)
}

// scrub leaves errors alone: the prefix is only in messages, and the cases test
// errors with errors.Is.
func scrub(err error, _ string) error { return err }
