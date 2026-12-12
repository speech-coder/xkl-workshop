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
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/speech-coder/xkl-workshop/api/app"
	"github.com/speech-coder/xkl-workshop/api/brand"
	"github.com/speech-coder/xkl-workshop/api/config"
	"github.com/speech-coder/xkl-workshop/api/settings"
	"github.com/speech-coder/xkl-workshop/desktop/sidecar"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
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
	size := flag.String("size", "auto", "window size: auto (most of the screen it opens on), or WIDTHxHEIGHT such as 1600x1000")
	zoomFlag := flag.String("zoom", "auto", "page zoom: auto (from the screen: x2 on a 3840x2400 panel that does not scale), or a factor such as 1.5")
	check := flag.String("check", "", "run the self-check inside the window, write its report here, and exit")
	flag.Parse()
	wantW, wantH, err := parseSize(*size)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	wantZoom, err := parseZoom(*zoomFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	zoomGiven := false
	flag.Visit(func(f *flag.Flag) { zoomGiven = zoomGiven || f.Name == "zoom" })
	cfgDir, _ := os.UserConfigDir()
	wantZoom = startupZoom(zoomGiven, wantZoom, cfgDir)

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
	cfg.Workspaces = filepath.Join(*data, "workspaces") // the page's workspace: its views, kept for the next start (design 15, §5.4)
	cfg.Sources = filepath.Join(*data, "sources.json")  // the folders the user added as sources of recordings (design 20, §3.1a)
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
	orch, err := app.New(ctx, cfg, app.Options{Log: logger, NoPort: true})
	if err != nil {
		return err
	}
	defer orch.Close()

	mux := http.NewServeMux()
	mux.Handle("/api/", orch.Handler)
	mux.Handle("/", spa(site))

	opts := application.WebviewWindowOptions{
		Title: brand.AppName, Width: 1280, Height: 860, URL: "/",
		KeyBindings: keyBindings(),
	}
	var quit func()
	var guard *closeGuard
	// Set (in a check) when the window went through the close guard and closed.
	var closedByGuard atomic.Bool
	var win *application.WebviewWindow
	var wails *application.App
	// The page's answers to a close the window has refused (closeguard.go): it has the question, and it says to close.
	asks := make(chan struct{}, 1)
	// The page waits here to be told that the window was asked to close; no answer within 25 s is a plain "ask again".
	mux.HandleFunc("GET /__shell/wait", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-asks:
			_, _ = w.Write([]byte("close"))
		case <-r.Context().Done():
		case <-time.After(25 * time.Second):
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("POST /__shell/ask", func(w http.ResponseWriter, _ *http.Request) { guard.taken(); w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /__shell/close", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go guard.confirm()
	})
	// The page hands a file here (an export) and the person chooses where it goes, in the system's Save dialog; a check writes to the
	// folder named by XKL_CHECK_SAVE_DIR instead, since a modal dialog cannot be answered from inside it.
	mux.HandleFunc("POST /__shell/save", func(w http.ResponseWriter, r *http.Request) {
		saveHandler(func(name, dir string) (string, error) {
			if *check != "" {
				return filepath.Join(os.Getenv("XKL_CHECK_SAVE_DIR"), name), nil
			}
			d := wails.Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true).AttachToWindow(win)
			if dir != "" {
				d.SetDirectory(dir)
			}
			if ext := filepath.Ext(name); ext != "" {
				d.AddFilter(strings.ToUpper(ext[1:])+" file", "*"+ext)
			}
			return d.PromptForSingleSelection()
		})(w, r)
	})
	// The page reports a warning or an error here (the audio devices, say), and it is written to the terminal: the window has no console.
	mux.Handle("POST /__shell/log", logHandler(os.Stderr))
	// The person chooses a folder for a source in the system's folder dialog; a check answers with XKL_CHECK_FOLDER instead.
	mux.Handle("POST /__shell/folder", folderHandler(func() (string, error) {
		if *check != "" {
			return os.Getenv("XKL_CHECK_FOLDER"), nil
		}
		return wails.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(false).AttachToWindow(win).PromptForSingleSelection()
	}))
	if *check != "" {
		opts.JS = selfCheckScript
		// the workspace check runs the window twice on one data folder (selfcheck_workspace.go)
		switch os.Getenv("XKL_CHECK_MODE") {
		case "ws_a":
			opts.JS = workspaceSetupScript
		case "ws_b":
			opts.JS = workspaceVerifyScript
		}
		mux.Handle("POST /__check", checkReceiver(*check, func() { quit() }, &closedByGuard))
		// The settings file as a person would edit it while the app runs (the page reads it again when it is focused).
		mux.HandleFunc("POST /__check/settings", func(w http.ResponseWriter, r *http.Request) {
			dir, err := os.UserConfigDir()
			body, rerr := io.ReadAll(io.LimitReader(r.Body, 1<<16))
			if err != nil || rerr != nil || os.MkdirAll(filepath.Join(dir, brand.AppName), 0o700) != nil ||
				os.WriteFile(filepath.Join(dir, brand.AppName, settings.FileName), body, 0o600) != nil {
				http.Error(w, "could not write the settings", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		// The corpus's schema as a person would write it between two looks at a recording (the page reads the rules again
		// when it loads a recording's tiers).
		mux.HandleFunc("POST /__check/schema", func(w http.ResponseWriter, r *http.Request) {
			body, rerr := io.ReadAll(io.LimitReader(r.Body, 1<<16))
			if rerr != nil || os.WriteFile(filepath.Join(cfg.Corpus, "schema.yaml"), body, 0o600) != nil {
				http.Error(w, "could not write the schema", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		// The page asks for the window to be closed the way the X does, to see the question and what comes of the answer.
		mux.HandleFunc("POST /__check/close", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
			go win.HandleWindowEvent(uint(events.Common.WindowClosing)) // what the X does: the hooks first, then the close
		})
	}
	wails = application.New(application.Options{
		Name:   brand.AppName,
		Assets: application.AssetOptions{Handler: mux},
		Linux:  application.LinuxOptions{ApplicationID: appID},
	})
	quit = wails.Quit
	// Once GTK is up, on the thread that owns it: the window's size, and a title bar with minimize and maximize, not only close.
	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		application.InvokeSync(func() {
			if _, layout, changed, err := requestWindowButtons(); err != nil {
				logger.Warn("could not ask for minimize and maximize buttons", "err", err)
			} else if changed {
				logger.Info("window buttons", "layout", layout)
			}
		})
	})
	win = wails.Window.NewWithOptions(opts)
	guard = &closeGuard{
		grace:    3 * time.Second,
		closeNow: func() { win.Close() },
		// Not by running script in the page (ExecJS waits for a runtime the page may never load): the page asks
		// and waits (GET /__shell/wait, above), and this is what it is told.
		ask: func() {
			select {
			case asks <- struct{}{}:
			default:
			}
		},
	}
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if guard.requested() {
			e.Cancel()
		}
	})
	if *check != "" {
		// Reached only when the hook let the close through: the window really is going.
		win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			closedByGuard.Store(true)
			markReport(*check, true)
			quit()
		})
	}
	// Sized once it is shown, when GTK has made the window: asked earlier, it is sometimes not there yet.
	// A check keeps the fixed size, so its measurements are the same on every screen.
	if *check == "" {
		var once sync.Once
		win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
			once.Do(func() { application.InvokeSync(func() { sizeWindow(win, wantW, wantH, wantZoom, logger) }) })
		})
	}

	if *check != "" { // a check that hangs is no answer
		go func() {
			time.Sleep(300 * time.Second)
			writeReport(*check, `{"error":"the page never reported within 300 s"}`)
			wails.Quit()
		}()
	}
	return wails.Run()
}

// sizeWindow sets the window to wantW x wantH, or, when those are 0, to a share of the screen it opened on
// (windowsize.go), and puts it in the middle of that screen. The screen is asked of the window: the
// application's own list of screens is empty when the window first shows.
func sizeWindow(win *application.WebviewWindow, wantW, wantH int, wantZoom float64, logger *slog.Logger) {
	w, h, zoom := wantW, wantH, wantZoom
	if w == 0 || zoom == 0 {
		sc, err := win.GetScreen()
		if err != nil || sc == nil {
			logger.Warn("could not ask which screen the window is on; keeping its size", "err", err)
			return
		}
		if w == 0 {
			w, h = fitWindow(sc.WorkArea.Width, sc.WorkArea.Height)
		}
		if zoom == 0 {
			zoom = fitZoom(sc.WorkArea.Width, sc.WorkArea.Height, sc.ScaleFactor)
		}
		logger.Info("window", "screen", sc.Name, "work_area", fmt.Sprintf("%dx%d", sc.WorkArea.Width, sc.WorkArea.Height), "scale", sc.ScaleFactor, "size", fmt.Sprintf("%dx%d", w, h), "zoom", zoom)
	}
	win.SetSize(w, h)
	win.SetZoom(zoom)
	// The title bar is GTK's, not the page's: zoomed with it, or it stays the size of a 1920-pixel screen's.
	if err := applyTitleBarCSS(titleBarCSS(zoom)); err != nil {
		logger.Warn("could not size the title bar", "err", err)
	}
	win.Center()
}

// defaultData is where this user's files go (api/brand.DataDir).
func defaultData() string {
	cfgDir, _ := os.UserConfigDir()
	return brand.DataDir(runtime.GOOS, os.Getenv("XDG_DATA_HOME"), os.Getenv("HOME"), cfgDir)
}

// keyBindings are the keys the window owns, as opposed to the page's (ui/src/lib/timeline/keys.ts).
// F11 toggles between full screen and the normal window, as in a browser. The page leaves a key it
// does not handle to the window, so F11 never reaches it.
func keyBindings() map[string]func(application.Window) {
	return map[string]func(application.Window){
		"F11": func(w application.Window) { w.ToggleFullscreen() },
	}
}
