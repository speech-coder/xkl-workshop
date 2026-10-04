package sidecar

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
)

// FreePort asks the operating system for a loopback TCP port nothing is using right now. There is
// a short gap between this returning and the sidecar binding it in which something else could take
// it; StartLoopback covers that by trying again.
func FreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// StartLoopback starts the sidecar binary on a free loopback port of this process's choosing and
// returns it with that port. srcDir is the xkl-ws checkout: it is where the sidecar runs and
// where its config/config.yaml is read from. The port goes on the command line, which is what
// xkl-ws's --listen is for: `--listen 127.0.0.1:N` listens there whatever the file says, so nothing
// is written anywhere and no other service's port can collide with it.
//
// If it ends while starting (typically because the port was taken between choosing and binding)
// it tries again with another, up to three times in all. A sidecar that stays up and never
// answers is not retried: that is an xkl-ws that does not know --listen, and it says so.
func StartLoopback(ctx context.Context, srcDir, bin string) (*Sidecar, int, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		port, err := FreePort()
		if err != nil {
			return nil, 0, err
		}
		url := fmt.Sprintf("http://127.0.0.1:%d/health", port)
		s, err := startIn(ctx, srcDir, bin, url,
			"--listen", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), "--config", filepath.Join(srcDir, "config", "config.yaml"))
		if err == nil {
			return s, port, nil
		}
		last = err
		if ctx.Err() != nil || !errors.Is(err, errExitedWhileStarting) {
			break // only an early exit is worth another port
		}
	}
	return nil, 0, fmt.Errorf("the sidecar did not start: %w. "+
		"The shell starts xkl-ws with --listen 127.0.0.1:N; an xkl-ws built before it had that ignores it and listens where its "+
		"config says, which fails if something else holds that port and goes unanswered otherwise: rebuild it from a version with --listen", last)
}
