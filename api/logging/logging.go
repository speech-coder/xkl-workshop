// Package logging decides what a request line is worth.
//
// The level here is NOT a severity filter over everything the process says. It
// filters PER-REQUEST lines only. Startup messages are logged outside this path
// and appear at every level, because "which port, which corpus, how many
// services" is the context every later line is read against - and a log whose
// first line is missing is a log you cannot interpret at all.
//
// A request's severity comes from the request, never from the configured level:
//
//	error   the request failed          (status >= 400)
//	warn    it was slow, or it was big  (over Slow, over LargeBytes)
//	info    it was routine
//
// and the configured level is the floor. So warn shows exactly what the name
// suggests - the requests something could be wrong with - and info shows all of
// them.
//
// This mirrors xkl-ws's src/service/log_policy.h deliberately. Two services
// that log by different rules cannot be read side by side, and in this project
// they are read side by side constantly: dev.sh interleaves them into one
// terminal. The rule is duplicated rather than shared because the two are
// different languages in different repositories; the tests on both sides state
// the same properties, which is what keeps the duplication honest.
package logging

import (
	"fmt"
	"strings"
	"time"
)

type Level int

const (
	Info Level = iota
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Warn:
		return "warn"
	case Error:
		return "error"
	default:
		return "info"
	}
}

// ParseLevel reports whether the text was recognised rather than returning an
// error, because an unrecognised level must not stop a service from starting -
// but it must not pass unnoticed either. The caller logs what it resolved to.
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "info":
		return Info, true
	case "warn", "warning":
		return Warn, true
	case "error":
		return Error, true
	}
	return Info, false
}

type Policy struct {
	Level Level

	// Slow is where an interactive request stops feeling immediate. The
	// waveform lanes issue an analysis per cursor move, so this is the point
	// at which the UI starts to feel it.
	Slow time.Duration

	// LargeBytes is C13's inline limit, deliberately the same number that
	// xkl-ws uses. One size means "big" in this system, not two.
	LargeBytes int64
}

func Default() Policy {
	return Policy{Level: Info, Slow: 500 * time.Millisecond, LargeBytes: 1 << 20}
}

type Facts struct {
	Status        int
	Elapsed       time.Duration
	RequestBytes  int64
	ResponseBytes int64
}

// Classify is strictly greater on both thresholds: "takes more than 0.5
// second", "above a certain limit". A request landing exactly on a threshold
// is under it.
func (p Policy) Classify(f Facts) Level {
	// 4xx counts as an error, not a warning. It is a request that did not get
	// what it asked for, and at error level the question being asked is "is
	// anything failing" - a wall of 404s answers it.
	switch {
	case f.Status >= 400:
		return Error
	case f.Elapsed > p.Slow:
		return Warn
	case f.RequestBytes > p.LargeBytes, f.ResponseBytes > p.LargeBytes:
		return Warn
	}
	return Info
}

func (p Policy) ShouldLog(f Facts) bool { return p.Classify(f) >= p.Level }

// Reason says why a request earned its line - "status", "slow", "resp-bytes",
// or several joined. Empty for a routine request. Without it a lone warn in the
// log is a puzzle: every number is on the line, but which one crossed a
// threshold is left for the reader to work out against limits they would have
// to go and look up.
func (p Policy) Reason(f Facts) string {
	var why []string
	if f.Status >= 400 {
		why = append(why, "status")
	}
	if f.Elapsed > p.Slow {
		why = append(why, "slow")
	}
	if f.RequestBytes > p.LargeBytes {
		why = append(why, "req-bytes")
	}
	if f.ResponseBytes > p.LargeBytes {
		why = append(why, "resp-bytes")
	}
	return strings.Join(why, "+")
}

// Resolve applies the precedence: environment beats config file beats the
// default. The environment wins so dev.sh can run one service quieter than
// another without editing a config file that is checked in.
//
// It returns the source as well as the policy so the caller can say where the
// level came from. That matters most when it came from somewhere the reader
// did not expect - a level set in a shell that is still exported three
// terminals later is exactly the kind of thing that makes a log look broken.
func Resolve(base Policy, configLevel, envLevel string) (Policy, string) {
	p := base
	source := "default"
	if configLevel != "" {
		if lvl, ok := ParseLevel(configLevel); ok {
			p.Level, source = lvl, "config"
		} else {
			source = fmt.Sprintf("default (config log.level %q not recognised)", configLevel)
		}
	}
	if envLevel != "" {
		if lvl, ok := ParseLevel(envLevel); ok {
			p.Level, source = lvl, "XKL_LOG_LEVEL"
		} else {
			source += fmt.Sprintf(" (XKL_LOG_LEVEL %q not recognised)", envLevel)
		}
	}
	return p, source
}
