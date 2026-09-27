package main

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/server"
)

// identity is how the server knows who is calling.
type identity struct {
	// auth says who is calling the object routes.
	auth server.Authenticator

	// protect, if set, goes in front of EVERY route: nothing but the health check is
	// reachable without a verified token. Nil on the desktop.
	protect func(http.Handler) http.Handler

	// describe is what start-up says about it, for the log. Never a key.
	describe []any
}

// openIdentity builds what the configuration names: the desktop's fixed user, or
// verification of the signed token tiny-auth-ws made (design 02, 03). Verification is
// in package cloudauth, which this file reaches only through openVerified, so a build
// for the desktop (-tags desktop) does not contain it (W51).
func openIdentity(ctx context.Context, cfg config.Config, log *slog.Logger) (identity, error) {
	if cfg.AuthMode() != "verify" {
		return identity{
			auth:     server.StaticUser(object.Identity{UserID: cfg.Objects.DevUser, DeviceID: "dev"}),
			describe: []any{"auth", "fixed user", "user", cfg.Objects.DevUser},
		}, nil
	}
	return openVerified(ctx, cfg, log)
}
