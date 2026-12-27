package main

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// The reset script travels inside the binary: an installed app has no desktop/ folder beside it, and the page's Reset sound button
// (shown only under WSLg, with the hint of audiohint.go) runs the same checks a person runs from the terminal.
//
//go:embed wslg-audio-reset.sh
var wslgResetScript string

// resetTimeout bounds one run. A run usually takes 5 to 15 s, but at worst about two minutes: a 3 s probe, a second look 5 s later,
// 30 waits of 0.5 s for a new server each with a wsl.exe call of its own, and 20 probes of up to 3 s each while the new one comes up.
const resetTimeout = 3 * time.Minute

// runResetScript runs the embedded script with --force: it is run only when a person presses Reset sound, who does so because
// the sound is stuck in a way the script's own checks do not always see (W157). The script is an argument, not stdin: wsl.exe
// reads stdin, and would eat the rest of a script fed that way.
func runResetScript(ctx context.Context) (out string, ok bool, err error) {
	return runScript(ctx, wslgResetScript, "--force")
}

// runScript runs a bash script as the reset runs it: its own process group, all of which a cancel kills (inGroup).
func runScript(ctx context.Context, script string, args ...string) (out string, ok bool, err error) {
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", script, "wslg-audio-reset"}, args...)...)
	inGroup(cmd)
	cmd.WaitDelay = 2 * time.Second // and should anything still hold the pipes, it must not hold the reply
	b, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		return string(b), false, nil // the script ran and said why it failed
	}
	if err != nil {
		return string(b), false, err
	}
	return string(b), true, nil
}

// lastLine is the script's conclusion: every way it ends says what happened, or what to do, on its last line.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	line := strings.TrimSpace(lines[len(lines)-1])
	if len(line) > 400 {
		line = strings.ToValidUTF8(line[:400], "")
	}
	return line
}

// audioResetHandler answers POST /__shell/audio-reset: 404 where there is no WSLg (nothing to reset), 409 while a run is going on,
// and otherwise the script's last line as text, 200 when it ended well and 502 (logged, with all it said) when it did not. One run at a time: a second press
// while the first waits on the server must not kill the new server the first one started.
func audioResetHandler(enabled bool, timeout time.Duration, run func(context.Context) (string, bool, error), log func(msg string, args ...any)) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !enabled {
			http.NotFound(w, r)
			return
		}
		if !mu.TryLock() {
			http.Error(w, "The sound is already being reset.", http.StatusConflict)
			return
		}
		defer mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), timeout) // not the request's: a reload must not kill it half-way
		defer cancel()
		out, ok, err := run(ctx)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		switch {
		case ctx.Err() != nil:
			log("sound reset stopped: it took too long", "output", out)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("The reset took over 3 minutes and was stopped; the server may have been restarted already. Press Play again, or run wsl --shutdown in Windows."))
		case err != nil:
			log("sound reset could not run", "err", err, "output", out)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("The sound could not be reset: " + err.Error() + "."))
		case !ok:
			log("sound reset failed", "output", out)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(lastLine(out)))
		default:
			_, _ = w.Write([]byte(lastLine(out)))
		}
	})
}
