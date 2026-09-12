package logging

import (
	"testing"
	"time"
)

// The rule is easy to state and easy to get subtly wrong, and getting it wrong
// is invisible: a filter slightly too eager produces a log that looks fine, and
// one slightly too quiet produces a log that looks fine as well. The failure
// shows up later, as an incident with nothing in the log.
//
// These are the same properties tested in xkl-ws/tests/log-policy-test.cpp. The
// two implementations are separate; the two test files are what keeps them one
// rule rather than two that happen to resemble each other.

func TestClassifyComesFromTheRequestNotTheLevel(t *testing.T) {
	p := Default()
	routine := Facts{Status: 200, Elapsed: 100 * time.Microsecond, ResponseBytes: 128}

	cases := []struct {
		name string
		f    Facts
		want Level
	}{
		{"fast small 200 is routine", routine, Info},
		{"slow 200 is a warning", Facts{Status: 200, Elapsed: 750 * time.Millisecond}, Warn},
		{"big response is a warning", Facts{Status: 200, ResponseBytes: 1<<20 + 1}, Warn},
		{"big request is a warning", Facts{Status: 200, RequestBytes: 1<<20 + 1}, Warn},
		{"404 is an error, not a warning", Facts{Status: 404}, Error},
		{"503 is an error", Facts{Status: 503}, Error},
	}
	for _, c := range cases {
		if got := p.Classify(c.f); got != c.want {
			t.Errorf("%s: Classify = %v, want %v", c.name, got, c.want)
		}
	}

	// The configured level must not influence the severity, only the floor.
	quiet := Default()
	quiet.Level = Error
	if p.Classify(routine) != quiet.Classify(routine) {
		t.Error("classification changed with the configured level")
	}
}

func TestThresholdsAreStrictlyGreater(t *testing.T) {
	// "more than 0.5 second", "above a certain limit". A request landing
	// exactly on a threshold is under it. Stated as a test because the other
	// reading is just as plausible and nothing else would catch a drift.
	p := Default()
	if got := p.Classify(Facts{Status: 200, Elapsed: p.Slow}); got != Info {
		t.Errorf("exactly the slow threshold: %v, want info", got)
	}
	if got := p.Classify(Facts{Status: 200, Elapsed: p.Slow + time.Nanosecond}); got != Warn {
		t.Errorf("one nanosecond over: %v, want warn", got)
	}
	if got := p.Classify(Facts{Status: 200, ResponseBytes: p.LargeBytes}); got != Info {
		t.Errorf("exactly the byte limit: %v, want info", got)
	}
	if got := p.Classify(Facts{Status: 200, ResponseBytes: p.LargeBytes + 1}); got != Warn {
		t.Errorf("one byte over: %v, want warn", got)
	}
}

func TestLevelIsAFloor(t *testing.T) {
	// The property the whole feature rests on: the five-second /capabilities
	// poll that motivated it is absent at warn and present at info.
	poll := Facts{Status: 200, Elapsed: 140 * time.Microsecond, ResponseBytes: 900}
	slow := Facts{Status: 200, Elapsed: 800 * time.Millisecond, ResponseBytes: 4096}
	failed := Facts{Status: 400, Elapsed: 2 * time.Millisecond, RequestBytes: 64}

	want := map[Level]map[string]bool{
		Info:  {"poll": true, "slow": true, "failed": true},
		Warn:  {"poll": false, "slow": true, "failed": true},
		Error: {"poll": false, "slow": false, "failed": true},
	}
	for level, expect := range want {
		p := Default()
		p.Level = level
		got := map[string]bool{
			"poll":   p.ShouldLog(poll),
			"slow":   p.ShouldLog(slow),
			"failed": p.ShouldLog(failed),
		}
		for k, v := range expect {
			if got[k] != v {
				t.Errorf("level %v, %s: ShouldLog = %v, want %v", level, k, got[k], v)
			}
		}
	}
}

func TestReason(t *testing.T) {
	p := Default()
	cases := []struct {
		f    Facts
		want string
	}{
		{Facts{Status: 200, ResponseBytes: 900}, ""},
		{Facts{Status: 200, Elapsed: time.Second}, "slow"},
		{Facts{Status: 404}, "status"},
		{Facts{Status: 500, Elapsed: 2 * time.Second, ResponseBytes: 1<<20 + 1},
			"status+slow+resp-bytes"},
		{Facts{Status: 200, RequestBytes: 1<<20 + 1}, "req-bytes"},
	}
	for _, c := range cases {
		if got := p.Reason(c.f); got != c.want {
			t.Errorf("Reason(%+v) = %q, want %q", c.f, got, c.want)
		}
	}
}

func TestParseLevel(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Level
		ok   bool
	}{
		{"info", Info, true},
		{"WARN", Warn, true},
		{"warning", Warn, true},
		{" error ", Error, true},
		{"wrn", Info, false},
		{"", Info, false},
	} {
		got, ok := ParseLevel(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseLevel(%q) = %v,%v want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestResolvePrecedence(t *testing.T) {
	base := Default()

	if p, src := Resolve(base, "", ""); p.Level != Info || src != "default" {
		t.Errorf("nothing set: %v from %q, want info from default", p.Level, src)
	}
	if p, src := Resolve(base, "warn", ""); p.Level != Warn || src != "config" {
		t.Errorf("config only: %v from %q, want warn from config", p.Level, src)
	}
	// The environment wins. This is what lets dev.sh run xkl-ws at warn while
	// the orchestrator stays at info, with neither config file edited.
	if p, src := Resolve(base, "info", "error"); p.Level != Error || src != "XKL_LOG_LEVEL" {
		t.Errorf("env over config: %v from %q, want error from XKL_LOG_LEVEL", p.Level, src)
	}
	// A typo falls back to what was already resolved and says so, rather than
	// failing to start or silently reverting to info.
	p, src := Resolve(base, "warn", "erro")
	if p.Level != Warn {
		t.Errorf("bad env level: %v, want the config level warn to stand", p.Level)
	}
	if src == "config" {
		t.Error("bad env level resolved silently; the source must say it was rejected")
	}
	// The thresholds are not touched by level resolution.
	if p.Slow != base.Slow || p.LargeBytes != base.LargeBytes {
		t.Error("Resolve changed a threshold")
	}
}
