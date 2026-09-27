// xkl-workshop: the orchestrator.
//
// Serves the SPA, owns the corpus and (later) annotation tiers and identity,
// and forwards analysis to registered DSP services. It contains no DSP itself:
// xkl-ws stays a separate process (W2), and additional analyzers register as
// further services behind the same contract rather than linking in.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/speech-coder/xkl-workshop/api/blob"
	"github.com/speech-coder/xkl-workshop/api/catalog"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/registry"
	"github.com/speech-coder/xkl-workshop/api/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// The config path is a flag, not a constant. xkl-ws hardcodes a relative
	// path, which quietly makes the working directory part of the deployment
	// contract; this does not repeat that.
	cfgPath := flag.String("config", "config.yaml", "path to the configuration file")
	flag.Parse()

	// The handler level stays at Info whatever the request level is. Raising
	// it here would take the startup lines with it, and those are the context
	// every later line is read against - including the line that says what the
	// request level actually resolved to.
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}

	policy := logging.Default()
	if cfg.Log.Slow > 0 {
		policy.Slow = cfg.Log.Slow
	}
	if cfg.Log.LargeBytes > 0 {
		policy.LargeBytes = cfg.Log.LargeBytes
	}
	policy, levelSource := logging.Resolve(policy, cfg.Log.Level, os.Getenv("XKL_LOG_LEVEL"))
	c, err := corpus.Open(cfg.Corpus)
	if err != nil {
		return err
	}
	reg := registry.New(cfg.Services, cfg.ServiceTimeout)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Discover what each service can do, then keep asking. A service that
	// gains an analyzer becomes usable without restarting this one (W22).
	go reg.Poll(ctx, cfg.CapabilitiesRefresh)

	api := server.New(cfg, c, reg, log, policy)
	if err := checkBuild(cfg); err != nil {
		return err
	}
	if cfg.Objects.Enabled() {
		objs, err := openObjectStore(ctx, cfg, os.Getenv, log)
		if err != nil {
			return err
		}
		st := objs.store
		log.Info("object store", objs.describe...)
		idn, err := openIdentity(ctx, cfg, log)
		if err != nil {
			return err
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
			return err
		}
		defer cat.Close()
		rep, err := cat.Reconcile(ctx, st, catalog.ReconcileOptions{})
		if err != nil {
			return err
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
		if cfg.AuthMode() == "dev" {
			log.Warn("object routes serve every request as one fixed user, with no authentication",
				"user", cfg.Objects.DevUser, "store", objs.describe[1])
		}
	}

	guarded, err := server.GuardFromConfig(cfg, os.Getenv, log)
	if err != nil {
		return err
	}
	if guarded != nil {
		api.WithGuard(guarded)
	} else if cfg.AuthMode() == "dev" {
		log.Warn("the object routes are not guarded: any web page the user visits, and any program on this machine, can read and write the user's files through localhost; set desktop.guard to on")
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		// Drain rather than cut: an analysis in flight has already cost the
		// DSP service real work.
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	log.Info("xkl-workshop listening",
		"addr", cfg.Listen, "corpus", c.Root(), "services", len(cfg.Services))
	// Always, at every level. Which requests get logged is the first thing a
	// reader needs to know about a log, and the last thing they can work out
	// from its contents - an empty log and a quiet level look identical.
	// "requests", not "level": slog already puts a level= on every line, and
	// two different level= keys on one line is worse than not saying it.
	log.Info("request log",
		"requests", policy.Level.String(), "from", levelSource,
		"slow", policy.Slow, "large_bytes", policy.LargeBytes)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("stopped cleanly")
	return nil
}
