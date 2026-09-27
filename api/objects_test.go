package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/internal/s3fake"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func cloudConfig(f *s3fake.Server) config.Config {
	c := config.Default()
	c.Listen = "127.0.0.1:8080"
	c.Objects.Catalog = "/unused.db"
	c.Objects.S3 = config.S3{Endpoint: f.URL(), Bucket: f.Bucket, Region: "garage"}
	return c
}

func goodEnv(f *s3fake.Server) func(string) string {
	access, secret := f.Credentials()
	return env(map[string]string{config.EnvS3AccessKey: access, config.EnvS3SecretKey: secret})
}

func TestTheCloudStoreIsFencedToUsersAndRootsUsersThere(t *testing.T) {
	f := s3fake.New(t)
	f.Put("lamit/SPEAKER_1/a.wav", "the operator's recording")
	ctx := context.Background()
	o, err := openObjectStore(ctx, cloudConfig(f), goodEnv(f), quiet())
	if err != nil {
		t.Fatal(err)
	}
	if o.local != "" {
		t.Errorf("a cloud store has no folder: %q", o.local)
	}
	// The user's tree is users/<id>/, and the catalog agrees whose a key is.
	root, err := o.root(object.Identity{UserID: "me"})
	if err != nil || root != "users/me/" {
		t.Errorf("%q %v", root, err)
	}
	if got := o.owner("users/me/corpora/x.json"); got != "users/me/" {
		t.Errorf("owner %q", got)
	}
	if _, err := o.root(object.Identity{UserID: "a/b"}); err == nil {
		t.Error("a user id with a slash was given a root")
	}
	// Users' objects work; the operator's are out of reach, and not even listed.
	if _, err := o.store.Put(ctx, "users/me/x.json", strings.NewReader("{}")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := o.store.Get(ctx, "lamit/SPEAKER_1/a.wav"); !errors.Is(err, store.ErrInvalidKey) {
		t.Errorf("an operator's object was reachable: %v", err)
	}
	if _, err := o.store.Put(ctx, "lamit/new.wav", strings.NewReader("x")); !errors.Is(err, store.ErrInvalidKey) {
		t.Errorf("an operator's area was writable: %v", err)
	}
	l, err := o.store.List(ctx, "")
	if err != nil || len(l) != 1 || l[0].Key != "users/me/x.json" {
		t.Errorf("List(\"\") = %+v %v", l, err)
	}
	for _, line := range f.Log() {
		if strings.Contains(line, "lamit") {
			t.Errorf("the server was asked about the operator's objects: %q", line)
		}
	}
	// What the log says is where, never the keys.
	access, secret := f.Credentials()
	for _, v := range o.describe {
		if s, ok := v.(string); ok && (strings.Contains(s, access) || strings.Contains(s, secret)) {
			t.Errorf("the description holds a credential: %v", o.describe)
		}
	}
}

func TestTheCloudStoreRefusesToStartWithoutUsableCredentials(t *testing.T) {
	f := s3fake.New(t)
	ctx := context.Background()
	access, secret := f.Credentials()

	// None: the message says where to put them.
	_, err := openObjectStore(ctx, cloudConfig(f), env(nil), quiet())
	if err == nil || !strings.Contains(err.Error(), "XKL_S3_ACCESS_KEY") {
		t.Errorf("%v", err)
	}
	// A key the server does not know: said, without the key or the secret in it.
	_, err = openObjectStore(ctx, cloudConfig(f), env(map[string]string{
		config.EnvS3AccessKey: "AKWRONGKEY", config.EnvS3SecretKey: "the-wrong-secret-value"}), quiet())
	if err == nil || !strings.Contains(err.Error(), "objects.s3") {
		t.Fatalf("%v", err)
	}
	for _, leak := range []string{"AKWRONGKEY", "the-wrong-secret-value", access, secret, f.URL(), f.Bucket} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("the error shows %q: %v", leak, err)
		}
	}
	// A bucket that is not there.
	c := cloudConfig(f)
	c.Objects.S3.Bucket = "no-such-bucket"
	if _, err := openObjectStore(ctx, c, goodEnv(f), quiet()); err == nil || strings.Contains(err.Error(), "no-such-bucket") {
		t.Errorf("%v", err)
	}
	// Files work as well as the environment.
	dir := t.TempDir()
	c = cloudConfig(f)
	c.Objects.S3.AccessKeyFile = writeFile(t, filepath.Join(dir, "a"), access+"\n")
	c.Objects.S3.SecretKeyFile = writeFile(t, filepath.Join(dir, "s"), secret+"\n")
	if _, err := openObjectStore(ctx, c, env(nil), quiet()); err != nil {
		t.Errorf("credentials from files: %v", err)
	}
}

func TestTheCloudStoreRefusesToStartWhenItCannotBeReached(t *testing.T) {
	f := s3fake.New(t)
	cfg := cloudConfig(f)
	env := goodEnv(f)
	f.Close()
	old := connectTimeout
	connectTimeout = 3 * time.Second
	defer func() { connectTimeout = old }()
	start := time.Now()
	_, err := openObjectStore(context.Background(), cfg, env, quiet())
	if err == nil || !strings.Contains(err.Error(), "cannot be used") {
		t.Fatalf("%v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v to give up", time.Since(start))
	}
	if strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("the error shows the address: %v", err)
	}
}

func TestTheDesktopStoreIsTheFolderItself(t *testing.T) {
	c := config.Default()
	c.Objects.Root = filepath.Join(t.TempDir(), "mxklab")
	c.Objects.DevUser = "me"
	o, err := openObjectStore(context.Background(), c, env(nil), quiet())
	if err != nil {
		t.Fatal(err)
	}
	if o.local != c.Objects.Root {
		t.Errorf("%q", o.local)
	}
	if root, err := o.root(object.Identity{UserID: "me"}); err != nil || root != "" {
		t.Errorf("the desktop's root is the store itself: %q %v", root, err)
	}
	if o.owner("anything/at/all") != "" {
		t.Error("the desktop has one owner")
	}
	// Not fenced: the folder is the user's, all of it.
	if _, err := o.store.Put(context.Background(), "corpora/x.json", strings.NewReader("{}")); err != nil {
		t.Error(err)
	}
}

func TestWhichHostsAreThisMachine(t *testing.T) {
	for h, want := range map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true, "garage.example.org": false, "10.0.0.5": false, "": false} {
		if isLocalHost(h) != want {
			t.Errorf("%q", h)
		}
	}
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The configuration and the store each state the limits on a part, because neither
// may import the other for it; this is what keeps them one number.
func TestThePartSizeLimitsAreTheSameInTheConfigurationAndTheStore(t *testing.T) {
	if config.MinS3PartSize != store.MinS3PartSize || config.MaxS3PartSize != store.MaxS3PartSize {
		t.Errorf("config %d..%d, store %d..%d", config.MinS3PartSize, config.MaxS3PartSize, store.MinS3PartSize, store.MaxS3PartSize)
	}
}
