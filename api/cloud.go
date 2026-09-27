//go:build !desktop

package main

import (
	"context"
	"log/slog"

	"github.com/speech-coder/xkl-workshop/api/cloudauth"
	"github.com/speech-coder/xkl-workshop/api/config"
)

// openVerified is the cloud's identity: the signed token, verified.
func openVerified(ctx context.Context, cfg config.Config, log *slog.Logger) (identity, error) {
	v, err := cloudauth.Open(ctx, cfg, log)
	if err != nil {
		return identity{}, err
	}
	return identity{auth: v.Auth, protect: v.Protect, describe: v.Describe}, nil
}

// checkBuild: the cloud build serves any configuration.
func checkBuild(config.Config) error { return nil }
