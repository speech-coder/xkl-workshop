// The desktop shell (W51): the SPA in a native window, and the orchestrator inside the same
// process. No port is opened for the app: the window's asset handler is the SPA's files and,
// under /api/, the orchestrator's handler (package app) called directly.
//
//	desktop/build.sh                  build the SPA into the binary, then the binary
//	./xkl-workshop-desktop            run it on the default data folder
//	./xkl-workshop-desktop -data D -ui ../ui/build -check out.json    (see selfcheck.go)
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/speech-coder/xkl-workshop/api/app"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/desktop/sidecar"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// web is the built SPA, copied here by build.sh. A binary built without it says so on its
// first page rather than failing to compile.
//
//go:embed all:web
var web embed.FS

func main() {
	if err := run(); err != nil {
		log.Fatal(err) // after run's deferred cleanup has run: nothing is left behind
	}
}

func run() error {
	data := flag.String("data", defaultData(), "folder for this user's corpus, objects and catalog")
	uiDir := flag.String("ui", "", "serve the SPA from this folder (ui/build) instead of the embedded copy")
	check := flag.String("check", "", "run the self-check inside the window, write its report here, and exit")
	flag.Parse()

	var site fs.FS
	if *uiDir != "" {
		site = os.DirFS(*uiDir)
	} else {
		sub, err := fs.Sub(web, "web")
		if err != nil {
			return err
		}
		site = sub
	}

	cfg := config.Default()
	cfg.Corpus = filepath.Join(*data, "corpus")
	cfg.Objects.Root = filepath.Join(*data, "objects")
	cfg.Objects.Catalog = filepath.Join(*data, "catalog.db")
	cfg.Objects.DevUser = "me" // the desktop has one user (design 02)
	cfg.Desktop.Guard = "off"  // nothing listens, so there is nothing to guard
	for _, d := range []string{cfg.Corpus, cfg.Objects.Root} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// xkl-ws, the DSP service, as a sidecar of this process (W2, W51): started here, stopped
	// with the window, and ended by the operating system if this process is killed (Linux).
	var side *sidecar.Sidecar
	wsDir := os.Getenv("WS_DIR")
	if wsDir == "" {
		wsDir = filepath.Join(os.Getenv("HOME"), "xkl-ws")
	}
	var sidePort int
	if bin := filepath.Join(wsDir, "build", "xkl-ws"); sidecar.Exists(bin) {
		var err error
		// On a free loopback port of our own choosing, so another service holding 3000 (or any
		// fixed port) cannot collide with it or be mistaken for it: the sidecar runs from a
		// private copy of its config that names the port.
		if side, sidePort, err = sidecar.StartLoopback(ctx, wsDir, bin); err != nil {
			return err
		}
		cfg.Services = []config.Service{{Name: "xkl-ws", BaseURL: fmt.Sprintf("http://127.0.0.1:%d", sidePort), Health: "/health"}}
		cfg.CapabilitiesRefresh = 2 * time.Second
	} else {
		log.Printf("xkl-ws is not built at %s: the app opens, but analysis is unavailable", bin)
	}
	if side != nil {
		defer side.Stop() // from here every way out of run ends the sidecar
		// The sidecar has no authentication and reads the file:// URI it is given: confirm that
		// nothing on this machine's other addresses answers on its port, however it came to be.
		if err := sidecar.RequireLoopbackOnly(sidePort); err != nil {
			return err
		}
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	orch, err := app.New(ctx, cfg, app.Options{Log: logger})
	if err != nil {
		return err
	}
	defer orch.Close()

	mux := http.NewServeMux()
	mux.Handle("/api/", orch.Handler)
	mux.Handle("/", spa(site))

	opts := application.WebviewWindowOptions{Title: "XKL Workshop", Width: 1280, Height: 860, URL: "/"}
	var quit func()
	if *check != "" {
		opts.JS = selfCheckScript
		mux.Handle("POST /__check", checkReceiver(*check, func() { quit() }))
	}
	wails := application.New(application.Options{
		Name:   "XKL Workshop",
		Assets: application.AssetOptions{Handler: mux},
	})
	quit = wails.Quit
	wails.Window.NewWithOptions(opts)

	if *check != "" { // a check that hangs is no answer
		go func() {
			time.Sleep(60 * time.Second)
			writeReport(*check, `{"error":"the page never reported within 60 s"}`)
			wails.Quit()
		}()
	}
	return wails.Run()
}

// defaultData is where this user's files go: XDG's data home on Linux, the platform's
// per-user config folder elsewhere.
func defaultData() string {
	if runtime.GOOS == "linux" {
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return filepath.Join(x, "xkl-workshop")
		}
		return filepath.Join(os.Getenv("HOME"), ".local", "share", "xkl-workshop")
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "xkl-workshop")
}
