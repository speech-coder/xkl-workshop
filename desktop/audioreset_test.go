package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func postReset(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/__shell/audio-reset", nil))
	return rec
}

func noLog(string, ...any) {}

func TestAudioResetOnlyUnderWSLg(t *testing.T) {
	ran := false
	h := audioResetHandler(false, time.Minute, func(context.Context) (string, bool, error) { ran = true; return "", true, nil }, noLog)
	if rec := postReset(h); rec.Code != http.StatusNotFound || ran {
		t.Fatalf("no WSLg: got %d, ran=%v; want 404 and nothing run", rec.Code, ran)
	}
}

func TestAudioResetSaysTheLastLine(t *testing.T) {
	cases := []struct {
		name   string
		out    string
		ok     bool
		err    error
		code   int
		want   string
		logged bool
	}{
		{"restarted", "WSLg's PulseAudio is pid 7. Its threads wait in:\n  rdp-sink sock_alloc_send_pskb\nRestarting it...\nA new PulseAudio (pid 9) is running and answers. Press Play again in the app.\n", true, nil, 200,
			"A new PulseAudio (pid 9) is running and answers. Press Play again in the app.", false},
		{"failed", "WSLg's PulseAudio is pid 7.\nNo new PulseAudio started within 15 s. Run wsl --shutdown in Windows (it closes every WSL app).\n", false, nil, 502,
			"No new PulseAudio started within 15 s. Run wsl --shutdown in Windows (it closes every WSL app).", true},
		{"did not run", "", false, errors.New(`exec: "bash": executable file not found in $PATH`), 502,
			`The sound could not be reset: exec: "bash": executable file not found in $PATH.`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			logged := false
			h := audioResetHandler(true, time.Minute, func(context.Context) (string, bool, error) { return c.out, c.ok, c.err }, func(string, ...any) { logged = true })
			rec := postReset(h)
			if rec.Code != c.code || rec.Body.String() != c.want || logged != c.logged {
				t.Fatalf("got %d %q logged=%v; want %d %q logged=%v", rec.Code, rec.Body.String(), logged, c.code, c.want, c.logged)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
				t.Fatalf("Content-Type %q: the page takes only text/plain", ct)
			}
		})
	}
}

func TestAudioResetOneAtATime(t *testing.T) {
	release := make(chan struct{})
	var runs atomic.Int32
	h := audioResetHandler(true, time.Minute, func(context.Context) (string, bool, error) {
		runs.Add(1)
		<-release
		return "done", true, nil
	}, noLog)
	first := make(chan int)
	go func() { first <- postReset(h).Code }()
	for runs.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	second := make(chan int, 1)
	go func() { second <- postReset(h).Code }()
	select {
	case code := <-second:
		if code != http.StatusConflict {
			t.Fatalf("a second press while one runs: got %d, want 409", code)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("a second press while one runs waited for it, instead of being told at once (409)")
	}
	close(release)
	if code := <-first; code != 200 {
		t.Fatalf("the first: got %d", code)
	}
	if rec := postReset(h); rec.Code != 200 || runs.Load() != 2 {
		t.Fatalf("after it ended a press runs again: got %d, runs=%d", rec.Code, runs.Load())
	}
}

func TestLastLineIsBounded(t *testing.T) {
	if got := lastLine("a\n\n" + strings.Repeat("é", 300) + "\n\n"); len(got) > 400 || !strings.HasPrefix(got, "éé") || !strings.HasSuffix(got, "é") {
		t.Fatalf("got %d bytes, %q...", len(got), got[:10])
	}
}

// The embedded script itself, run the way the route runs it, with WSL_DISTRO_NAME unset (also under WSL, where that keeps it away
// from the real sound server): it must stop at its first check and say so on its last line, with a failing status.
func TestRunResetScriptOutsideWSL(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "")
	out, ok, err := runResetScript(context.Background())
	if err != nil || ok || lastLine(out) != "This is not WSL with WSLg (no WSL_DISTRO_NAME, or no /mnt/wslg/PulseServer): nothing to reset here." {
		t.Fatalf("got ok=%v err=%v out=%q", ok, err, out)
	}
}

func TestAudioResetTooLong(t *testing.T) {
	h := audioResetHandler(true, time.Millisecond, func(ctx context.Context) (string, bool, error) {
		<-ctx.Done() // what exec does when the time is up: the script is killed
		return "Restarting it...\n", false, errors.New("signal: killed")
	}, noLog)
	rec := postReset(h)
	if rec.Code != http.StatusBadGateway || !strings.HasPrefix(rec.Body.String(), "The reset took over 3 minutes and was stopped;") {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}
