package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// sidecar is xkl-ws, a separate process the shell starts and stops (W2, W51).
type sidecar struct {
	cmd  *exec.Cmd
	done chan struct{}
}

// launch runs the binary in its own process group, from its own folder (it reads
// config/config.yaml relative to the working directory). It is tied to this process: if the
// shell dies without stopping it (a crash, kill -9), the operating system ends it too, where
// that can be arranged (see sidecar_linux.go).
func launch(dir, bin string, args ...string) (*sidecar, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so stopping it stops anything it started
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := start(cmd); err != nil {
		return nil, err
	}
	s := &sidecar{cmd: cmd, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(s.done) }()
	return s, nil
}

// startSidecar launches xkl-ws and waits for its health route.
func startSidecar(ctx context.Context, dir, bin, healthURL string) (*sidecar, error) {
	s, err := launch(dir, bin)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-s.done:
			return nil, errors.New("the sidecar exited while starting")
		case <-ctx.Done():
			s.stop()
			return nil, ctx.Err()
		default:
		}
		if healthy(ctx, healthURL) {
			return s, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.stop()
	return nil, fmt.Errorf("the sidecar did not answer %s within 15 s", healthURL)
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

// stop asks the whole group to end, and kills it if it does not within 5 s. It reports
// whether the process is gone.
func (s *sidecar) stop() bool {
	pgid := -s.cmd.Process.Pid
	_ = syscall.Kill(pgid, syscall.SIGTERM)
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		_ = syscall.Kill(pgid, syscall.SIGKILL)
		<-s.done
	}
	return syscall.Kill(s.cmd.Process.Pid, 0) != nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
