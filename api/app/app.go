// Package app is the orchestrator's wiring: configuration in, an http.Handler and its
// lifecycle out (W51). The cloud server is a thin main over it; the desktop shell is
// another. Nothing here listens on a port: that is the caller's choice, and the desktop
// has none.
//
// It contains no DSP: xkl-ws stays a separate process (W2), and additional analyzers
// register as further services behind the same contract rather than linking in.
package app

import (
	"context"
	"github.com/speech-coder/xkl-workshop/api/settings"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/speech-coder/xkl-workshop/api/annotation"
	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/brand"
	"github.com/speech-coder/xkl-workshop/api/catalog"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/registry"
	"github.com/speech-coder/xkl-workshop/api/server"
)

// Options are what the caller decides, as opposed to what the configuration says.
type Options struct {
	// Log is where start-up and requests are logged. Its level should stay at Info
	// whatever the request level is: raising it would take the startup lines with it,
	// and those are the context every later line is read against.
	Log *slog.Logger

	// Getenv reads the environment (credentials, the log level, the launch token).
	// nil is os.Getenv.
	Getenv func(string) string

	// NoPort says the caller serves Handler inside its own process and opens no port
	// (the desktop shell). The warnings that anything on the machine, or a web page, can
	// reach the object routes through localhost are then untrue, and are not logged; the
	// one-line fact of what is served is logged at Info instead.
	NoPort bool

	// ConfigDir is the user's config folder (the settings and the annotation schema live under it). "" is
	// os.UserConfigDir, which is where a person has it; a test names its own so it does not depend on the platform's
	// variable (XDG_CONFIG_HOME, APPDATA, ...).
	ConfigDir string
}

// App is a running orchestrator: serve Handler, and Close it when done. The background
// work it started (polling services, repairing the catalog, watching keys) stops at Close,
// or earlier with the context given to New.
type App struct {
	// Handler is every route, with the identity and the guard in front as configured.
	Handler http.Handler

	log         *slog.Logger
	cfg         config.Config
	corpusRoot  string
	policy      logging.Policy
	levelSource string
	closers     []func() error
	stop        context.CancelFunc // ends the background work
}

// New opens everything the configuration names (corpus, stores, identity, catalog) and
// returns the handler over them. On error nothing it opened is left open.
func New(ctx context.Context, cfg config.Config, opts Options) (_ *App, err error) {
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	// The background work (polling services, repairing the catalog, watching keys) runs under
	// a context of its own, so a New that fails, or a Close, ends it whatever context the
	// caller gave: a caller that retries start-up must not leave a poller behind each time.
	ctx, cancel := context.WithCancel(ctx)
	a := &App{log: log, cfg: cfg, stop: cancel}
	defer func() {
		if err != nil {
			_ = a.Close()
		}
	}()

	// First, before anything is opened or any network touched: a build that cannot serve
	// this configuration says so and does nothing else.
	if err := checkBuild(cfg); err != nil {
		return nil, err
	}

	policy := logging.Default()
	if cfg.Log.Slow > 0 {
		policy.Slow = cfg.Log.Slow
	}
	if cfg.Log.LargeBytes > 0 {
		policy.LargeBytes = cfg.Log.LargeBytes
	}
	a.policy, a.levelSource = logging.Resolve(policy, cfg.Log.Level, getenv("XKL_LOG_LEVEL"))

	c, err := corpus.Open(cfg.Corpus)
	if err != nil {
		return nil, err
	}
	a.corpusRoot = c.Root()
	reg := registry.New(cfg.Services, cfg.ServiceTimeout)

	// Discover what each service can do, then keep asking. A service that
	// gains an analyzer becomes usable without restarting this one (W22).
	go reg.Poll(ctx, cfg.CapabilitiesRefresh)

	api := server.New(cfg, c, reg, log, a.policy)
	dir, cfgErr := opts.ConfigDir, error(nil)
	if dir == "" {
		dir, cfgErr = os.UserConfigDir()
	}
	if cfgErr == nil {
		api.WithSchemaFile(filepath.Join(dir, brand.AppName, annotation.FileName))
		api.WithSchemasDir(filepath.Join(dir, brand.AppName, "schemas"))
		api.WithSettingsFile(settingsFileFor(cfg, dir))
	}
	// the desktop keeps the page's workspace; the cloud does not (it has no folder of the person's, and one tree per user is the object store's)
	if cfg.Workspaces != "" && !cfg.Objects.Cloud() {
		api.WithWorkspaces(cfg.Workspaces)
	}
	if cfg.Objects.Enabled() {
		objs, err := openObjectStore(ctx, cfg, getenv, log)
		if err != nil {
			return nil, err
		}
		st := objs.store
		log.Info("object store", objs.describe...)
		idn, err := openIdentity(ctx, cfg, log)
		if err != nil {
			return nil, err
		}
		log.Info("identity", idn.describe...)
		if idn.protect != nil {
			api.WithIdentity(idn.protect)
		}
		// The catalog is derived from the store (W35): open it, bring it into line
		// with what is on disk, and let the services keep it so from then on.
		cat, err := catalog.Open(cfg.Objects.Catalog, catalog.Options{
			Owner: objs.owner, Log: log,
			Limit: func(string) int64 { return cfg.Objects.QuotaBytes },
		})
		if err != nil {
			return nil, err
		}
		a.closers = append(a.closers, cat.Close)
		rep, err := cat.Reconcile(ctx, st, catalog.ReconcileOptions{})
		if err != nil {
			return nil, err
		}
		log.Info("catalog reconciled", "file", cfg.Objects.Catalog, "epoch", cat.Epoch(), "names", rep.Seen,
			"added", rep.Added, "updated", rep.Updated, "removed", rep.Removed, "tombstones", rep.Tombstones,
			"damaged", rep.Damaged, "bytes", rep.Bytes, "ms", rep.Elapsed.Milliseconds())
		// A change the catalog could not write is found again here, without a restart.
		go cat.Repair(ctx, st, time.Minute)
		svc := object.New(st, object.Options{MaxDocumentBytes: cfg.Objects.MaxDocumentBytes, Recorder: cat, Quota: cat})
		api.WithObjects(server.NewObjectAPI(svc, server.ObjectOptions{
			Blobs:   blob.New(st, blob.Options{MaxBytes: cfg.Objects.MaxBlobBytes, Recorder: cat, Quota: cat}),
			Catalog: cat,
			Auth:    idn.auth,
			Root:    objs.root,
			Log:     log,
		}))
		// At every level, like the other facts a reader needs to interpret the log.
		if cfg.AuthMode() == "dev" && opts.NoPort {
			log.Info("object routes serve every request as one fixed user; no port is opened, so only this process can send them",
				"user", cfg.Objects.DevUser, "store", objs.describe[1])
		} else if cfg.AuthMode() == "dev" {
			log.Warn("object routes serve every request as one fixed user, with no authentication",
				"user", cfg.Objects.DevUser, "store", objs.describe[1])
		}
	}

	guarded, err := server.GuardFromConfig(cfg, getenv, log)
	if err != nil {
		return nil, err
	}
	if guarded != nil {
		api.WithGuard(guarded)
	} else if cfg.AuthMode() == "dev" && !opts.NoPort {
		log.Warn("the object routes are not guarded: any web page the user visits, and any program on this machine, can read and write the user's files through localhost; set desktop.guard to on")
	}

	a.Handler = api.Routes()
	return a, nil
}

// Listening logs the two lines every start says last: where it listens, and which
// requests the log will hold.
func (a *App) Listening() {
	a.log.Info("xkl-workshop listening",
		"addr", a.cfg.Listen, "corpus", a.corpusRoot, "services", len(a.cfg.Services))
	// Always, at every level. Which requests get logged is the first thing a
	// reader needs to know about a log, and the last thing they can work out
	// from its contents - an empty log and a quiet level look identical.
	// "requests", not "level": slog already puts a level= on every line, and
	// two different level= keys on one line is worse than not saying it.
	a.log.Info("request log",
		"requests", a.policy.Level.String(), "from", a.levelSource,
		"slow", a.policy.Slow, "large_bytes", a.policy.LargeBytes)
}

// Close ends the background work and releases what New opened. It is safe to call twice, and on a half-built App.
func (a *App) Close() error {
	if a.stop != nil {
		a.stop() // the background work first: some of it uses what is closed below
	}
	var first error
	for _, v := range slices.Backward(a.closers) {
		if err := v(); err != nil && first == nil {
			first = err
		}
	}
	a.closers = nil
	return first
}

// settingsFileFor is where the user's settings are, or "" for none. The settings are one person's own, on their
// own machine: the desktop, which keeps its objects in a folder. The hosted service (a bucket) has many users and
// one config folder, so it gives none of them a settings file: they would all read the operator's.
func settingsFileFor(cfg config.Config, userConfigDir string) string {
	if cfg.Objects.Cloud() {
		return ""
	}
	return filepath.Join(userConfigDir, brand.AppName, settings.FileName)
}
