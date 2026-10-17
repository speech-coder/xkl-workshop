package main

import (
	"sync/atomic"
	"testing"
	"time"
)

func newGuard(grace time.Duration) (g *closeGuard, asked, closed *atomic.Int32) {
	asked, closed = new(atomic.Int32), new(atomic.Int32)
	g = &closeGuard{ask: func() { asked.Add(1) }, closeNow: func() { closed.Add(1) }, grace: grace}
	return
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestACloseIsRefusedAndTheQuestionGoesToThePage(t *testing.T) {
	g, asked, closed := newGuard(time.Hour)
	if !g.requested() {
		t.Fatal("the first close must be refused: the shell cannot know whether the page has unsaved edits")
	}
	eventually(t, "the page was not asked", func() bool { return asked.Load() == 1 })
	if closed.Load() != 0 {
		t.Error("closed before the page decided")
	}
}

func TestTheWindowClosesWhenThePageSaysSoAndOnlyThen(t *testing.T) {
	g, _, closed := newGuard(time.Hour)
	g.requested()
	g.taken()
	if closed.Load() != 0 {
		t.Fatal("a page that has taken the question and not answered keeps the window")
	}
	g.confirm()
	if closed.Load() != 1 {
		t.Fatal("not closed after the page said to")
	}
	if g.requested() {
		t.Error("the close the shell then makes must be let through, or it would ask again for ever")
	}
}

func TestAPageThatKeepsEditingCanBeAskedAgain(t *testing.T) {
	g, asked, closed := newGuard(time.Hour)
	g.requested()
	g.taken() // the reader chose "keep editing": no confirm
	g.requested()
	eventually(t, "asked once for each close", func() bool { return asked.Load() == 2 })
	if closed.Load() != 0 {
		t.Error("closed without the page saying so")
	}
}

func TestAPageThatNeverAnswersDoesNotTrapTheWindow(t *testing.T) {
	g, _, closed := newGuard(20 * time.Millisecond)
	g.requested()
	eventually(t, "a page that took no notice must not keep the window open", func() bool { return closed.Load() == 1 })
}

func TestAPageThatHasTakenTheQuestionIsNotTimedOut(t *testing.T) {
	g, _, closed := newGuard(30 * time.Millisecond)
	g.requested()
	g.taken()
	time.Sleep(120 * time.Millisecond)
	if closed.Load() != 0 {
		t.Error("the reader is deciding; the time limit is only for a page that does not answer")
	}
}

func TestASecondRequestRestartsTheTimeNotStacksIt(t *testing.T) {
	g, _, closed := newGuard(60 * time.Millisecond)
	g.requested()
	time.Sleep(40 * time.Millisecond)
	g.requested()
	time.Sleep(40 * time.Millisecond) // 80 ms since the first, 40 since the second
	if closed.Load() != 0 {
		t.Error("the first request's timer was left running")
	}
	eventually(t, "the second request's time ran out", func() bool { return closed.Load() == 1 })
}
