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

	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/corpus"
	"github.com/speech-coder/xkl-workshop/api/logging"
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

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server.New(cfg, c, reg, log, policy).Routes(),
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
