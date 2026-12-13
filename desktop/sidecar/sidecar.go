package sidecar

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Sidecar is xkl-ws, a separate process the shell starts and stops (W2, W51).
type Sidecar struct {
	cmd  *exec.Cmd
	done chan struct{}
	out  *tail
	os   osState // what this platform keeps to stop the whole tree (proc_unix.go, proc_windows.go)
}

// tail keeps the last bytes written to it and never blocks: the sidecar's output has to be read
// for as long as it runs (a full pipe would stop it), but is only wanted when it fails to start.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

const tailMax = 2048

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailMax {
		t.buf = t.buf[len(t.buf)-tailMax:]
	}
	return len(p), nil
}

// Output is what the sidecar last printed, trimmed.
func (s *Sidecar) Output() string {
	s.out.mu.Lock()
	defer s.out.mu.Unlock()
	return strings.TrimSpace(string(s.out.buf))
}

// launch runs the binary as the head of a process tree it can end as a whole (a process group
// on Unix, a job object on Windows), from its own folder (it reads config/config.yaml relative
// to the working directory). It is tied to this process: if the shell dies without stopping it
// (a crash, kill -9), the operating system ends it too, where that can be arranged (Linux's
// parent-death signal in start_linux.go, a job object on Windows; macOS has nothing yet).
func launch(dir, bin string, args ...string) (*Sidecar, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = procAttr()
	out := &tail{}
	cmd.Stdout, cmd.Stderr = out, out
	s := &Sidecar{cmd: cmd, done: make(chan struct{}), out: out}
	if err := s.start(); err != nil {
		return nil, err
	}
	go func() { _ = cmd.Wait(); close(s.done) }()
	return s, nil
}

// Start launches xkl-ws and waits for its health route.
func Start(ctx context.Context, dir, bin, healthURL string) (*Sidecar, error) {
	return startIn(ctx, dir, bin, healthURL)
}

// errExitedWhileStarting is the sidecar ending before it ever answered: a port taken, a bad config.
var errExitedWhileStarting = errors.New("the sidecar exited while starting")

// startTimeout is how long a sidecar has to answer its health route; a variable so tests can shorten it.
var startTimeout = 15 * time.Second

// errNeverAnswered is the sidecar staying up but never answering: not a port clash (that ends it).
var errNeverAnswered = errors.New("the sidecar never answered its health route")

func startIn(ctx context.Context, dir, bin, healthURL string, args ...string) (*Sidecar, error) {
	s, err := launch(dir, bin, args...)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-s.done:
			s.release() // on Windows this ends whatever it had started
			if o := s.Output(); o != "" {
				return nil, fmt.Errorf("%w; it said: %s", errExitedWhileStarting, o)
			}
			return nil, errExitedWhileStarting
		case <-ctx.Done():
			s.Stop()
			return nil, ctx.Err()
		default:
		}
		if healthy(ctx, healthURL) {
			return s, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.Stop()
	return nil, fmt.Errorf("%w: %s within %s", errNeverAnswered, healthURL, startTimeout)
}

// healthy asks once, for at most two seconds and no longer than ctx: a service that accepts
// the connection and never answers must not hold the start-up past its own deadline.
func healthy(ctx context.Context, url string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200
}

// Stop asks the whole tree to end, and kills it if it does not within 5 s. It reports whether
// the process is gone.
func (s *Sidecar) Stop() bool {
	s.terminate()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		s.kill()
		<-s.done
	}
	s.release()
	return !s.running()
}

func Exists(p string) bool { _, err := os.Stat(p); return err == nil }
