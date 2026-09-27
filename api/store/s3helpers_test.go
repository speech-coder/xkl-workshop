package store

import (
	"testing"

	"github.com/speech-coder/xkl-workshop/api/internal/s3fake"
)

// storeFor returns an S3 store pointed at the fake. Small parts are allowed, which
// OpenS3 refuses for anything else, because the fake does not mind them.
func storeFor(t testing.TB, f *s3fake.Server, part int64) *S3 {
	t.Helper()
	access, secret := f.Credentials()
	s, err := OpenS3(S3Options{
		Endpoint: f.URL(), AccessKey: access, SecretKey: secret, Bucket: f.Bucket,
		PartSize: part, Attempts: 1, allowSmallParts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
