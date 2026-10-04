package sidecar

import (
	"net"
	"strings"
	"testing"
	"time"
)

// A non-loopback address of this machine, or the test cannot say anything.
func outwardAddrs(t *testing.T) []net.Addr {
	t.Helper()
	all, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var out []net.Addr
	for _, a := range all {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && !ipn.IP.IsLinkLocalUnicast() && ipn.IP.To4() != nil {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		t.Skip("this machine has no non-loopback IPv4 address: nothing to test the check against")
	}
	return out
}

func listen(t *testing.T, addr string) int {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestALoopbackOnlyServiceIsAccepted(t *testing.T) {
	addrs := outwardAddrs(t)
	port := listen(t, "127.0.0.1:0")
	if err := requireLoopbackOnly(addrs, port, time.Second); err != nil {
		t.Fatalf("a service on 127.0.0.1 was called exposed: %v", err)
	}
}

func TestAServiceOnEveryInterfaceIsRefused(t *testing.T) {
	addrs := outwardAddrs(t)
	port := listen(t, "0.0.0.0:0")
	err := requireLoopbackOnly(addrs, port, time.Second)
	if err == nil {
		t.Fatal("a service listening on 0.0.0.0 was accepted")
	}
	if !strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("the message does not say what to do: %v", err)
	}
}

func TestNothingListeningIsNotExposure(t *testing.T) {
	addrs := outwardAddrs(t)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // the port is now free
	if err := requireLoopbackOnly(addrs, port, 300*time.Millisecond); err != nil {
		t.Fatalf("a closed port was called exposed: %v", err)
	}
}

func TestOnlyLoopbackAndLinkLocalAddressesMeansNothingToDial(t *testing.T) {
	_, lo, _ := net.ParseCIDR("127.0.0.1/8")
	_, ll, _ := net.ParseCIDR("169.254.0.0/16")
	if err := requireLoopbackOnly([]net.Addr{lo, ll}, 1, time.Second); err != nil {
		t.Fatal(err)
	}
}

// The public function, with this machine's real address list (loopback among them, and first
// on most systems): a loopback-only service passes, one on every interface does not.
func TestWithTheRealAddressListALoopbackOnlyServicePasses(t *testing.T) {
	port := listen(t, "127.0.0.1:0")
	if err := RequireLoopbackOnly(port); err != nil {
		t.Fatalf("a service on 127.0.0.1 was called exposed: %v", err)
	}
}

func TestWithTheRealAddressListAServiceOnEveryInterfaceIsRefused(t *testing.T) {
	outwardAddrs(t) // skips where there is nothing to be exposed on
	port := listen(t, "0.0.0.0:0")
	if err := RequireLoopbackOnly(port); err == nil {
		t.Fatal("a service listening on 0.0.0.0 was accepted")
	}
}
