package main

import (
	"sync"
	"time"
)

// A closed window takes its page's unsaved edits with it. The page knows whether it has any, the shell
// does not, so the shell does not close on the first request: it refuses, asks the page, and closes when
// the page says to (an empty page says so at once; one with edits asks the reader first).
//
// If the page never answers (it has crashed, or never loaded) the window must still be closable, so a
// request the page has not even taken up within `grace` is closed anyway.
type closeGuard struct {
	// ask puts the question to the page; closeNow closes the window for real (it goes round again, and is let through).
	ask      func()
	closeNow func()
	grace    time.Duration

	mu      sync.Mutex
	allowed bool
	timer   *time.Timer
}

// requested is a close that has been asked for (the X, Alt+F4). It reports whether to refuse it.
func (g *closeGuard) requested() (refuse bool) {
	g.mu.Lock()
	if g.allowed {
		g.mu.Unlock()
		return false
	}
	if g.timer != nil {
		g.timer.Stop()
	}
	g.timer = time.AfterFunc(g.grace, g.confirm)
	g.mu.Unlock()
	go g.ask() // not on the thread that is handling the event
	return true
}

// taken is the page saying it has the question: it is the one to decide now, and no time limit applies.
func (g *closeGuard) taken() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
}

// confirm is the decision to close: the page's, or the time running out.
func (g *closeGuard) confirm() {
	g.mu.Lock()
	g.allowed = true
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	g.mu.Unlock()
	g.closeNow()
}
