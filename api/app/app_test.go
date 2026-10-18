package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/speech-coder/xkl-workshop/api/config"
)

// The desktop's shape: a folder, one fixed user, no bucket.
func desktopConfig(t *testing.T) config.Config {
	t.Helper()
	dir := t.TempDir()
	c := config.Default()
	c.Corpus = dir
	c.Objects.Root = filepath.Join(dir, "objects")
	c.Objects.Catalog = filepath.Join(dir, "catalog.db")
	c.Objects.DevUser = "me"
	c.Desktop.Guard = "off"
	return c
}

func get(h http.Handler, path string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Code
}

func TestNewReturnsTheHandlerOverEverythingTheConfigurationNames(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := New(ctx, desktopConfig(t), Options{Log: quiet(), Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if got := get(a.Handler, "/api/health"); got != http.StatusOK {
		t.Errorf("health: %d", got)
	}
	if got := get(a.Handler, "/api/store/list"); got != http.StatusOK {
		t.Errorf("the object routes are not mounted: %d", got)
	}
	if got := get(a.Handler, "/api/no-such-route"); got != http.StatusNotFound {
		t.Errorf("an unknown route: %d", got)
	}
}

func TestNewWithoutObjectsServesNoObjectRoutes(t *testing.T) {
	c := config.Default()
	c.Corpus = t.TempDir()
	c.Desktop.Guard = "off"
	a, err := New(context.Background(), c, Options{Log: quiet(), Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if got := get(a.Handler, "/api/store/list"); got != http.StatusNotFound {
		t.Errorf("no store is configured, and the route answers %d", got)
	}
}

func TestCloseReleasesTheCatalogAndMayBeCalledTwice(t *testing.T) {
	cfg := desktopConfig(t)
	a, err := New(context.Background(), cfg, Options{Log: quiet(), Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("a second Close: %v", err)
	}
	reopenable(t, cfg)
}

// A New that fails after it opened the catalog must not leave it open: the caller has no
// App to Close, and the next start would find the file locked.
func TestAFailedNewLeavesNothingOpen(t *testing.T) {
	cfg := desktopConfig(t)
	bad := cfg
	bad.Desktop.Guard = "on"
	bad.Desktop.TokenFile = filepath.Join(t.TempDir(), "no-such-dir", "token") // the guard cannot be set up
	if _, err := New(context.Background(), bad, Options{Log: quiet(), Getenv: env(nil)}); err == nil {
		t.Fatal("New succeeded with a guard it could not set up")
	}
	reopenable(t, cfg)
}

func reopenable(t *testing.T, cfg config.Config) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		a, err := New(context.Background(), cfg, Options{Log: quiet(), Getenv: env(nil)})
		if err == nil {
			err = a.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the catalog could not be opened again: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the catalog is still locked")
	}
}

func TestEachThingOpenedIsClosedOnceAndInReverse(t *testing.T) {
	var order []int
	a := &App{}
	for i := 1; i <= 3; i++ {
		a.closers = append(a.closers, func() error { order = append(order, i); return nil })
	}
	_ = a.Close()
	_ = a.Close()
	if len(order) != 3 || order[0] != 3 || order[2] != 1 {
		t.Errorf("closed %v, want 3 2 1 once", order)
	}
}

// goroutines waits for the count to come back to what it was: background work ends when its
// context is cancelled, which is soon but not at once.
func goroutinesBackTo(t *testing.T, want int) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if runtime.NumGoroutine() <= want {
			return
		}
	}
	t.Fatalf("%d goroutines, want %d or fewer: background work was left running", runtime.NumGoroutine(), want)
}

// A caller that retries start-up with a context that never ends must not collect a poller per
// failed attempt.
func TestAFailedNewLeavesNoBackgroundWorkRunning(t *testing.T) {
	cfg := desktopConfig(t)
	cfg.Desktop.Guard = "on"
	cfg.Desktop.TokenFile = filepath.Join(t.TempDir(), "no-such-dir", "token") // fails late, after the poller has started
	before := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		if _, err := New(context.Background(), cfg, Options{Log: quiet(), Getenv: env(nil)}); err == nil {
			t.Fatal("New succeeded with a guard it could not set up")
		}
	}
	goroutinesBackTo(t, before)
}

func TestCloseEndsTheBackgroundWorkWhateverContextWasGiven(t *testing.T) {
	before := runtime.NumGoroutine()
	a, err := New(context.Background(), desktopConfig(t), Options{Log: quiet(), Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.NumGoroutine() <= before {
		t.Fatal("no background work started: the test would prove nothing")
	}
	_ = a.Close()
	goroutinesBackTo(t, before)
}

// logged runs New with the desktop's config and returns what it logged, at every level.
func logged(t *testing.T, o Options) string {
	t.Helper()
	var buf bytes.Buffer
	o.Log = slog.New(slog.NewTextHandler(&buf, nil))
	o.Getenv = env(nil)
	a, err := New(context.Background(), desktopConfig(t), o)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	return buf.String()
}

// A server that listens says, as a warning, that the object routes are open to the machine;
// the desktop opens no port, so the same words there would be untrue.
func TestWarningsThatSayTheRoutesAreReachableAreOnlyForAServerThatListens(t *testing.T) {
	listening := logged(t, Options{})
	for _, w := range []string{"no authentication", "are not guarded"} {
		if !strings.Contains(listening, w) {
			t.Errorf("a listening server did not warn %q:\n%s", w, listening)
		}
	}
	local := logged(t, Options{NoPort: true})
	if strings.Contains(local, "level=WARN") {
		t.Errorf("a server with no port warned:\n%s", local)
	}
	if !strings.Contains(local, "no port is opened") {
		t.Errorf("the fact was not logged at all:\n%s", local)
	}
}

func TestTheDesktopReadsTheUsersSettingsFileAndTheHostedServiceDoesNot(t *testing.T) {
	dir := t.TempDir()
	desktop := desktopConfig(t) // a folder for objects, like the desktop's
	want := filepath.Join(dir, "mxklab", "config.yaml")
	if got := settingsFileFor(desktop, dir); got != want {
		t.Errorf("desktop: %q, want %q", got, want)
	}
	hosted := desktopConfig(t)
	hosted.Objects.S3.Bucket = "b"
	if !hosted.Objects.Cloud() {
		t.Fatal("the test's hosted config is not one")
	}
	if got := settingsFileFor(hosted, dir); got != "" {
		t.Errorf("hosted: %q, want none", got)
	}
}

func TestAnAppOnTheDesktopServesTheSettingsFile(t *testing.T) {
	cfgHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfgHome, "mxklab"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgHome, "mxklab", "config.yaml"), []byte("autosave: {enabled: true}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := New(context.Background(), desktopConfig(t), Options{Log: quiet(), Getenv: env(nil), ConfigDir: cfgHome})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/settings", nil))
	if !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
