// xkl-workshop: the orchestrator.
//
// A thin main over package app (W51): it reads the configuration, listens on the
// configured address and drains on a signal. The wiring is in app, shared with the
// desktop shell.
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

	"github.com/speech-coder/xkl-workshop/api/app"
	"github.com/speech-coder/xkl-workshop/api/config"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx, cfg, app.Options{Log: log})
	if err != nil {
		return err
	}
	defer a.Close()

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           a.Handler,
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

	a.Listening()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("stopped cleanly")
	return nil
}
