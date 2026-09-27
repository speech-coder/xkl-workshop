// Package cloudauth is the cloud's way of knowing who is calling: it verifies the signed
// identity token tiny-auth-ws made and the proxy passed on (design 02, 03). It is the ONLY
// package that imports tiny-auth-lib, so a build without it (the desktop's, W51) carries
// no verifier and no dependency on that library; a test keeps it so.
package cloudauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	tinyauth "github.com/speech-coder/tiny-auth-lib"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/server"
)

// Identity is how the server knows who is calling.
type Identity struct {
	// Auth says who is calling the object routes.
	Auth server.Authenticator

	// Protect goes in front of EVERY route: nothing but the health check is reachable
	// without a verified token.
	Protect func(http.Handler) http.Handler

	// Describe is what start-up says about it, for the log. Never a key.
	Describe []any
}

// Open verifies the signed token tiny-auth-ws made, against the public keys in
// cfg.Auth.KeysFile.
//
// Verification is the cloud's only way. The server has no development bypass of its
// own there: that lives in tiny-auth-ws, which hands out a properly SIGNED dev token,
// so the code that runs in production runs in development too.
func Open(ctx context.Context, cfg config.Config, log *slog.Logger) (Identity, error) {
	keys, sum, err := readKeys(cfg.Auth.KeysFile)
	if err != nil {
		return Identity{}, fmt.Errorf("auth.keys_file: %w", err)
	}
	v, err := tinyauth.NewVerifier(tinyauth.VerifierOptions{Keys: keys, Issuer: cfg.Auth.Issuer})
	if err != nil {
		return Identity{}, fmt.Errorf("auth: %w", err)
	}
	go watchKeys(ctx, cfg.Auth.KeysFile, v, cfg.Auth.Reload, sum, log)

	protect := tinyauth.Middleware(v, tinyauth.MiddlewareOptions{
		Header: cfg.Auth.Header,
		// The health check is how a launcher or a proxy learns the server is up, and says
		// nothing worth guarding. Everything else, including routes added later, is protected.
		Public: func(r *http.Request) bool {
			return (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/api/health"
		},
		// The client is told nothing but "unauthenticated"; the reason is for this log.
		OnReject: func(r *http.Request, err error) {
			log.Info("identity token refused", "reason", err.Error(), "method", r.Method, "path", r.URL.Path)
		},
	})
	return Identity{
		// The middleware has verified the token and put who it is in the context.
		Auth: server.AuthFunc(func(r *http.Request) (object.Identity, error) {
			id, ok := tinyauth.FromContext(r.Context())
			if !ok {
				return object.Identity{}, server.ErrUnauthenticated
			}
			return object.Identity{UserID: id.UserID, DeviceID: id.DeviceID}, nil
		}),
		Protect: protect,
		Describe: []any{"auth", "verify", "issuer", cfg.Auth.Issuer, "header", cfg.Auth.Header,
			"keys", keyIDs(keys), "keys_file", cfg.Auth.KeysFile, "reload", cfg.Auth.Reload},
	}, nil
}

// readKeys reads the key file and returns the keys and a digest of what was read, so a
// change can be told from no change. An error names the file and the problem, never
// what is in it.
func readKeys(path string) (map[string]ed25519.PublicKey, [32]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, [32]byte{}, err
	}
	keys, err := tinyauth.ParseKeySet(bytes.TrimSpace(data))
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("%s: %w", path, err)
	}
	return keys, sha256.Sum256(data), nil
}

func keyIDs(keys map[string]ed25519.PublicKey) string {
	ids := make([]string, 0, len(keys))
	for id := range keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// watchKeys looks at the key file every interval and, when it has changed, makes the
// verifier use what is in it: that is key rotation with no restart (add the new key,
// switch the signer, remove the old one a minute later). A file that has changed into
// something unusable is NOT used: the keys in force stay, and it is said once per
// change, loudly, because the operator thinks they have rotated and have not.
func watchKeys(ctx context.Context, path string, v *tinyauth.Verifier, every time.Duration, last [32]byte, log *slog.Logger) {
	t := time.NewTicker(every)
	defer t.Stop()
	var lastBad [32]byte // what was already reported as unusable, so it is said once
	var lastReadErr string
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if msg := err.Error(); msg != lastReadErr {
				log.Error("auth keys file cannot be read; the keys in use are unchanged", "file", path, "err", msg)
				lastReadErr = msg
			}
			continue
		}
		lastReadErr = ""
		sum := sha256.Sum256(data)
		if sum == last || sum == lastBad {
			continue
		}
		keys, err := tinyauth.ParseKeySet(bytes.TrimSpace(data))
		if err == nil {
			err = v.ReplaceKeys(keys)
		}
		if err != nil {
			lastBad = sum
			log.Error("auth keys file changed but is not usable; the keys in use are unchanged", "file", path, "err", err)
			continue
		}
		last, lastBad = sum, [32]byte{}
		log.Info("auth keys reloaded", "file", path, "keys", keyIDs(keys))
	}
}
