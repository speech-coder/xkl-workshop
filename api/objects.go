package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/speech-coder/xkl-workshop/api/catalog"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/server"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// objectStore is the store the object routes sit on, with the two things that
// must agree with it: where a user's tree is in it, and whose a key is.
type objectStore struct {
	store store.Store

	// root maps an identity to the prefix its keys live under; owner is its
	// inverse, for the catalog (design 02, "one tree, two stores").
	root  func(object.Identity) (string, error)
	owner func(key string) string

	// describe is what start-up says about it, for the log. Never a credential.
	describe []any

	// local is the folder, on the desktop; "" in the cloud.
	local string
}

// connectTimeout bounds the check that the bucket can be reached at start-up. A
// server that cannot reach its store should say so and stop, not start and answer
// every request with an error.
var connectTimeout = 20 * time.Second

// openObjectStore opens what the configuration names: the desktop's folder, or the
// cloud's bucket.
//
// The cloud's differs in three ways, each of which matters:
//
//   - The credentials come from the environment or files, never the config (W18).
//   - The store is FENCED to users/: the bucket also holds the operator's own
//     objects (design 02, Q52), which the gateway and the catalog must neither
//     reach nor scan. Without the fence the catalog's first scan would list the
//     whole bucket and read every recording in it to hash it.
//   - The user's tree is users/<id>/, not the store itself. Who the user is comes with
//     each request, verified (see openIdentity), and server.UserRoot refuses an id that
//     would not be one path segment, so users/<id>/ cannot reach into another's tree.
func openObjectStore(ctx context.Context, cfg config.Config, getenv func(string) string, log *slog.Logger) (objectStore, error) {
	if !cfg.Objects.Cloud() {
		st, err := store.OpenLocal(cfg.Objects.Root)
		if err != nil {
			return objectStore{}, err
		}
		return objectStore{
			store: st, root: server.LocalRoot, owner: catalog.SingleOwner,
			describe: []any{"store", "folder", "root", st.Root()}, local: st.Root(),
		}, nil
	}

	s3c := cfg.Objects.S3
	access, secret, err := s3c.Credentials(getenv)
	if err != nil {
		return objectStore{}, err
	}
	s3, err := store.OpenS3(store.S3Options{
		Endpoint: s3c.Endpoint, Region: s3c.Region, Bucket: s3c.Bucket,
		AccessKey: access, SecretKey: secret, PartSize: s3c.PartSize,
	})
	if err != nil {
		return objectStore{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := s3.Check(cctx); err != nil {
		return objectStore{}, fmt.Errorf("the S3 store (objects.s3) cannot be used: %w", err)
	}
	if u, err := url.Parse(s3c.Endpoint); err == nil && u.Scheme == "http" && !isLocalHost(u.Hostname()) {
		log.Warn("the S3 endpoint is plain http and not on this machine: the credentials are signed but the objects travel in the clear", "endpoint", s3c.Endpoint)
	}
	fenced, err := store.Fence(s3, "users")
	if err != nil {
		return objectStore{}, err
	}
	return objectStore{
		store: fenced, root: server.UserRoot, owner: catalog.UserOwner,
		describe: []any{"store", "s3", "endpoint", s3c.Endpoint, "bucket", s3c.Bucket, "region", regionOrDefault(s3c.Region), "within", "users/"},
	}, nil
}

func regionOrDefault(r string) string {
	if r == "" {
		return "us-east-1"
	}
	return r
}

func isLocalHost(h string) bool {
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}
