//go:build desktop

package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/speech-coder/xkl-workshop/api/config"
)

var errNoCloud = errors.New("this build is for the desktop and has no cloud identity: a bucket (objects.s3) needs the cloud build")

// openVerified is not in a desktop build: the desktop has one user and no auth service,
// and does not carry the library that verifies the cloud's tokens.
func openVerified(context.Context, config.Config, *slog.Logger) (identity, error) {
	return identity{}, errNoCloud
}

// checkBuild refuses, before anything is opened (no store, no network), a configuration that
// names a bucket: the desktop build has no way to know who is asking of it.
func checkBuild(cfg config.Config) error {
	if cfg.Objects.Cloud() {
		return errNoCloud
	}
	return nil
}
