package annotation

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The cases are shared with the page (ui/src/lib/tiers/contain.test.ts): the same rules must say the same
// thing in both places.
type caseItem struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Label string  `json:"label"`
	Point bool    `json:"point"`
}

func TestContainmentCasesSharedWithThePage(t *testing.T) {
	data, err := os.ReadFile("testdata/contain-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []map[string]jsontext.Value
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 9 {
		t.Fatalf("%d cases: the file was cut", len(cases))
	}
	for _, raw := range cases {
		var name string
		_ = json.Unmarshal(raw["name"], &name)
		t.Run(name, func(t *testing.T) {
			var ys []Contain // JSON is YAML, and the struct's tags are yaml's
			if err := yaml.Unmarshal(raw["rules"], &ys); err != nil {
				t.Fatal(err)
			}
			rules, err := Defaults()
			if err != nil {
				t.Fatal(err)
			}
			rules, err = rules.With(&Schema{Contain: ys})
			if err != nil {
				t.Fatal(err)
			}
			if err := (&Schema{Version: Version, Contain: ys}).Validate(); err != nil {
				t.Fatal(err)
			}
			var lanes []Lane
			var in []struct {
				Name  string     `json:"name"`
				Items []caseItem `json:"items"`
			}
			if err := json.Unmarshal(raw["lanes"], &in); err != nil {
				t.Fatal(err)
			}
			for _, l := range in {
				ln := Lane{Name: l.Name}
				for _, it := range l.Items {
					ln.Items = append(ln.Items, Item{Start: it.Start, End: it.End, Label: it.Label, Point: it.Point})
				}
				lanes = append(lanes, ln)
			}
			var want []struct {
				Rule  int     `json:"rule"`
				Lane  string  `json:"lane"`
				Start float64 `json:"start"`
				Label string  `json:"label"`
			}
			_ = json.Unmarshal(raw["violations"], &want)
			got := rules.Check(lanes)
			if len(got) != len(want) {
				t.Fatalf("got %d violations %+v, want %d %+v", len(got), got, len(want), want)
			}
			for i, w := range want {
				g := got[i]
				if g.Rule != w.Rule || g.Lane != w.Lane || g.Item.Start != w.Start || g.Item.Label != w.Label {
					t.Errorf("violation %d: got %+v, want %+v", i, g, w)
				}
			}
		})
	}
}

func TestContainRulesAreValidated(t *testing.T) {
	cases := []struct{ yaml, want string }{
		{"contain:\n  - {child: '', parent: p}\n", "contain[0].child: is empty"},
		{"contain:\n  - {child: LM, parent: p, slack_ms: -1}\n", "slack_ms"},
		{"contain:\n  - {child: LM, parent: p, child_label: '^(.)$'}\n", "go together"},
		{"contain:\n  - {child: LM, parent: p, parent_label: 'x'}\n", "go together"},
		{"contain:\n  - {child: LM, parent: p, child_label: '^(.$', parent_label: '$1'}\n", "regular expression"},
		{"contain:\n  - {child: LM, parent: p, child_label: '^(.)$', parent_label: '$2'}\n", "uses $2"},
		{"contain:\n  - {child: LM, parent: p, child_label: '^(?P<a>.)$', parent_label: '$1'}\n", "(?P"},
		{"contain:\n  - {child: LM, parent: p, child_label: '(?i)p', parent_label: 'p'}\n", "(?i"},
		{"contain:\n  - {child: LM, parent: p, child_label: '^[[:alpha:]]$', parent_label: 'p'}\n", "[[:"},
		{"contain:\n  - {child: 'LM[', parent: p}\n", "not a lane pattern"},
		{"contain:\n  - {child: LM, parent: p, extra: 1}\n", "extra"},
	}
	for _, c := range cases {
		_, err := Parse([]byte("schema: 1\n"+c.yaml), "t.yaml")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: error %v, want one saying %q", c.yaml, err, c.want)
		}
	}
	ok := "schema: 1\ncontain:\n  - {child: LM, parent: phones, slack_ms: 1, child_label: '^(.+)_onset$', parent_label: '$1'}\n  - {child: phones, parent: words}\n"
	if _, err := Parse([]byte(ok), "t.yaml"); err != nil {
		t.Errorf("a good file: %v", err)
	}
}

func TestContainLayersReplaceLikeTheOtherLists(t *testing.T) {
	base, _ := Defaults()
	a, _ := Parse([]byte("schema: 1\ncontain:\n  - {child: a, parent: b}\n"), "a")
	r, _ := base.With(a)
	if len(r.Contains) != 1 {
		t.Fatalf("%+v", r.Contains)
	}
	none, _ := Parse([]byte("schema: 1\ncontain: []\n"), "n")
	r2, _ := r.With(none)
	if len(r2.Contains) != 0 {
		t.Error("a present empty list clears")
	}
	only, _ := Parse([]byte("schema: 1\nsame_instant_ms: 3\n"), "o")
	r3, _ := r.With(only)
	if len(r3.Contains) != 1 {
		t.Error("a file that does not mention contain leaves it")
	}
}

// The label patterns the two engines are asked to read, shared with the page (contain.test.ts): what is accepted
// must compile there and match the same text the same way, and what only one engine reads must be refused.
func TestLabelPatternsAreTheSubsetBothEnginesRead(t *testing.T) {
	data, err := os.ReadFile("testdata/label-patterns.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Accept  []string `json:"accept"`
		Reject  []string `json:"reject"`
		Matches []struct {
			Pattern string   `json:"pattern"`
			Input   string   `json:"input"`
			Groups  []string `json:"groups"`
		} `json:"matches"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Accept) < 10 || len(f.Reject) < 20 || len(f.Matches) < 8 {
		t.Fatal("the file was cut")
	}
	for _, p := range f.Accept {
		if _, err := compileLabel(p); err != nil {
			t.Errorf("accept %q: %v", p, err)
		}
	}
	for _, p := range f.Reject {
		if _, err := compileLabel(p); err == nil {
			t.Errorf("reject %q: accepted", p)
		}
	}
	for _, m := range f.Matches {
		re, err := compileLabel(m.Pattern)
		if err != nil {
			t.Errorf("%q: %v", m.Pattern, err)
			continue
		}
		got := re.FindStringSubmatch(m.Input)
		if len(got) != len(m.Groups) || (got == nil) != (m.Groups == nil) {
			t.Errorf("%q on %q: %q, want %q", m.Pattern, m.Input, got, m.Groups)
			continue
		}
		for i := range got {
			if got[i] != m.Groups[i] {
				t.Errorf("%q on %q: group %d is %q, want %q", m.Pattern, m.Input, i, got[i], m.Groups[i])
			}
		}
	}
}

// Lane patterns are path.Match; the page reimplements it (contain.ts), on these cases too.
func TestLanePatternCasesSharedWithThePage(t *testing.T) {
	data, err := os.ReadFile("testdata/glob-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Pattern string `json:"pattern"`
		Name    string `json:"name"`
		Match   bool   `json:"match"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 20 {
		t.Fatal("the file was cut")
	}
	for _, c := range cases {
		got, err := path.Match(c.Pattern, c.Name)
		if err != nil || got != c.Match {
			t.Errorf("path.Match(%q, %q) = %v, %v; the file says %v", c.Pattern, c.Name, got, err, c.Match)
		}
	}
}
