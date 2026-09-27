package store

import (
	"testing"

	"github.com/speech-coder/xkl-workshop/api/internal/s3fake"
)

// The local folder is the reference: the suite must pass on it.
func TestConformanceLocal(t *testing.T) {
	runConformance(t, func(t *testing.T) Store { return newLocal(t) }, 12<<20)
}

// The S3 store against the in-memory fake, with parts of three sizes: tiny ones
// so that every case but the smallest is a multipart upload, one that straddles
// the large object, and the default so that small objects take the single-request
// path.
func TestConformanceS3(t *testing.T) {
	for _, v := range []struct {
		name string
		part int64
		big  int
	}{
		{"16-byte parts", 16, 4096},
		{"1 MiB parts", 1 << 20, 12 << 20},
		{"default parts", 0, 12 << 20},
	} {
		t.Run(v.name, func(t *testing.T) {
			runConformance(t, func(t *testing.T) Store {
				f := s3fake.New(t)
				f.MinPart = int(v.part) // S3 refuses a short part other than the last
				return storeFor(t, f, v.part)
			}, v.big)
		})
	}
}
