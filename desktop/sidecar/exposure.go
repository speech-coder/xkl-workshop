package sidecar

import (
	"fmt"
	"net"
	"strconv"
	"time"
)

// RequireLoopbackOnly checks that nothing on this machine's own network addresses answers on
// port, which is how a service listening on 0.0.0.0 (or ::) shows itself: the loopback address
// always answers, the others only if it listens beyond this machine.
//
// The shell calls it on the DSP sidecar after it starts. That service has no authentication and
// reads the file:// URI it is given, so a sidecar offered to the network would let any machine
// that can reach it have files analysed; the check makes the shell refuse to run like that,
// whatever the sidecar's own configuration says. It cannot tell a service listening on one
// non-loopback address from another that is firewalled: it reports what answers from here.
func RequireLoopbackOnly(port int) error {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return fmt.Errorf("cannot list this machine's addresses to check the sidecar is not exposed: %w", err)
	}
	return requireLoopbackOnly(addrs, port, 500*time.Millisecond)
}

func requireLoopbackOnly(addrs []net.Addr, port int, timeout time.Duration) error {
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() || ipn.IP.IsLinkLocalUnicast() || ipn.IP.IsUnspecified() {
			continue // link-local needs a zone to dial, and is not routed beyond the link anyway
		}
		target := net.JoinHostPort(ipn.IP.String(), strconv.Itoa(port))
		c, err := net.DialTimeout("tcp", target, timeout)
		if err == nil {
			c.Close()
			return fmt.Errorf("the sidecar answers on %s: it is listening beyond this machine, and has no authentication. "+
				"Set its listener address to 127.0.0.1 (xkl-ws: config/config.yaml)", target)
		}
	}
	return nil
}
