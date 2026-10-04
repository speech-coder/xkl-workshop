package sidecar

import (
	"net"
	"testing"
)

func TestAFreePortCanBeBoundRightAway(t *testing.T) {
	for i := 0; i < 20; i++ {
		port, err := FreePort()
		if err != nil || port < 1024 || port > 65535 {
			t.Fatalf("port %d, err %v", port, err)
		}
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", itoa(port)))
		if err != nil {
			t.Fatalf("the port %d it returned could not be bound: %v", port, err)
		}
		ln.Close()
	}
}

func TestFreePortsAreNotAlwaysTheSameOne(t *testing.T) {
	// "random": a fixed port would be the thing this exists to avoid.
	seen := map[int]bool{}
	for i := 0; i < 10; i++ {
		p, _ := FreePort()
		seen[p] = true
	}
	if len(seen) < 2 {
		t.Fatalf("ten calls gave one port: %v", seen)
	}
}

func itoa(n int) string { return (&net.TCPAddr{Port: n}).String()[len(":"):] }
