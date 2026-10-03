package main

import (
	"context"
	"net"
	"testing"
	"time"
)

// A health route that accepts the connection and never answers must not hold start-up past
// its context: the probe is bounded, and the context is honoured.
func TestStartingASidecarWhoseHealthRouteNeverAnswersEndsWithTheContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close() // held open, never answered
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		s, err := startSidecar(ctx, "", "yes", "http://"+ln.Addr().String()+"/health")
		if err == nil {
			s.stop()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("start-up reported success on a health route that never answered")
		}
	case <-time.After(6 * time.Second):
		t.Fatal("start-up was still waiting 6 s in: the health probe is not bounded")
	}
}
