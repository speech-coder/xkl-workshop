package server

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type rulesReply struct {
	Rules *struct {
		SameInstantMs float64           `json:"same_instant_ms"`
		Bases         map[string]string `json:"bases"`
		Contain       []struct {
			Child       string  `json:"child"`
			Parent      string  `json:"parent"`
			SlackMs     float64 `json:"slack_ms"`
			ChildLabel  *string `json:"child_label"`
			ParentLabel *string `json:"parent_label"`
		} `json:"contain"`
	} `json:"rules"`
	RulesError string `json:"rules_error"`
}

func getRules(t *testing.T, srv *Server) rulesReply {
	t.Helper()
	w := hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	// the rules are each annotation's own: the first one's are what these tests are about
	var all struct {
		Sets []rulesReply `json:"sets"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Sets) == 0 {
		t.Fatalf("no annotation: %s", w.Body)
	}
	return all.Sets[0]
}

func TestTiersCarryTheDefaultRulesAndEachLanesBase(t *testing.T) {
	_, srv := saveSetup(t)
	got := getRules(t, srv)
	if got.Rules == nil || got.RulesError != "" {
		t.Fatalf("%+v", got)
	}
	if got.Rules.SameInstantMs != 2 {
		t.Errorf("same instant %v, the default is 2 ms", got.Rules.SameInstantMs)
	}
	if got.Rules.Bases["words"] != "words" {
		t.Errorf("bases %v: a lane that overflows nothing is its own base", got.Rules.Bases)
	}
}

func TestACorpusSchemaAndTheUsersFileAreLayeredOverTheDefaults(t *testing.T) {
	root, srv := saveSetup(t)
	user := filepath.Join(t.TempDir(), "schema.yaml")
	if err := os.WriteFile(user, []byte("schema: 1\nsame_instant_ms: 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv.WithSchemaFile(user)
	if got := getRules(t, srv); got.Rules == nil || got.Rules.SameInstantMs != 5 {
		t.Fatalf("the user's file: %+v", got)
	}
	if err := os.WriteFile(filepath.Join(root, "schema.yaml"), []byte("schema: 1\nsame_instant_ms: 0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := getRules(t, srv); got.Rules == nil || got.Rules.SameInstantMs != 0.5 {
		t.Fatalf("the corpus's file is more specific and wins: %+v", got)
	}
}

func TestASchemaThatDoesNotLoadIsSaidAndNotGuessedAround(t *testing.T) {
	root, srv := saveSetup(t)
	if err := os.WriteFile(filepath.Join(root, "schema.yaml"), []byte("schema: 1\nsame_instnt_ms: 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getRules(t, srv)
	if got.Rules != nil || got.RulesError == "" {
		t.Fatalf("%+v", got)
	}
	// the tiers themselves are still served
	w := hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	var any struct {
		Sets []jsontext.Value `json:"sets"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &any)
	if len(any.Sets) == 0 {
		t.Error("a bad schema must not hide the annotations")
	}
}

func TestAnOverflowLaneNamesTheLaneItOverflowsFrom(t *testing.T) {
	root, srv := saveSetup(t)
	two := strings.Replace(saveGrid, "size = 1 \nitem []:", "size = 2 \nitem []:", 1)
	two = strings.TrimRight(two, "\n") + "\n" + strings.Replace(
		strings.Split(saveGrid, "item []: \n")[1], `name = "words"`, `name = "words 2"`, 1)
	two = strings.Replace(two, "    item [1]:", "    item [1]:", 1)
	two = strings.Replace(two, "item [1]:\n        class = \"IntervalTier\" \n        name = \"words 2\"", "item [2]:\n        class = \"IntervalTier\" \n        name = \"words 2\"", 1)
	if err := os.WriteFile(filepath.Join(root, "a_LEXI.TextGrid"), []byte(two), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getRules(t, srv)
	if got.Rules == nil || got.Rules.Bases["words 2"] != "words" || got.Rules.Bases["words"] != "words" {
		t.Fatalf("%+v %s", got, two)
	}
}

func TestContainmentRulesReachThePageWithTheirLabelPatterns(t *testing.T) {
	root, srv := saveSetup(t)
	yaml := "schema: 1\ncontain:\n  - {child: LM, parent: words, slack_ms: 1.5, child_label: '^(.+)_onset$', parent_label: '$1'}\n  - {child: words, parent: text}\n"
	if err := os.WriteFile(filepath.Join(root, "schema.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getRules(t, srv)
	if got.Rules == nil || len(got.Rules.Contain) != 2 {
		t.Fatalf("%+v", got)
	}
	c := got.Rules.Contain[0]
	if c.Child != "LM" || c.Parent != "words" || c.SlackMs != 1.5 || c.ChildLabel == nil || *c.ChildLabel != "^(.+)_onset$" || c.ParentLabel == nil || *c.ParentLabel != "$1" {
		t.Errorf("%+v", c)
	}
	if d := got.Rules.Contain[1]; d.ChildLabel != nil || d.ParentLabel != nil || d.SlackMs != 0 {
		t.Errorf("a rule with no label pattern carries none: %+v", d)
	}
	// none declared: an empty list, not null, so the page can always iterate
	_ = os.Remove(filepath.Join(root, "schema.yaml"))
	w := hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	if !strings.Contains(w.Body.String(), `"contain":[]`) {
		t.Errorf("%s", w.Body)
	}
}

func TestAnOverflowLandmarkLaneNamesItsBaseToo(t *testing.T) {
	root, srv := saveSetup(t)
	grid := strings.Replace(saveGrid, "size = 1 \nitem []:", "size = 2 \nitem []:", 1)
	grid = strings.TrimRight(grid, "\n") + `
    item [2]:
        class = "TextTier" 
        name = "LM 2" 
        xmin = 0 
        xmax = 2 
        points: size = 1 
        points [1]:
            number = 0.5 
            mark = "V" 
`
	if err := os.WriteFile(filepath.Join(root, "a_LEXI.TextGrid"), []byte(grid), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getRules(t, srv)
	if got.Rules == nil || got.Rules.Bases["LM 2"] != "LM" {
		t.Fatalf("the page cannot match a rule for LM* to the lane LM 2 without it: %+v", got)
	}
}

func TestSettingsRouteGivesTheDefaultsWithoutAFileAndTheFileWhenThereIsOne(t *testing.T) {
	_, srv := saveSetup(t)
	type reply struct {
		Settings struct {
			Autosave struct {
				Enabled bool `json:"enabled"`
				Seconds int  `json:"seconds"`
			} `json:"autosave"`
		} `json:"settings"`
		Error string `json:"error"`
	}
	get := func() reply {
		w := hit(srv.Routes(), "GET", "/api/settings", nil)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		var r reply
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := get(); r.Settings.Autosave.Enabled || r.Settings.Autosave.Seconds != 5 || r.Error != "" {
		t.Fatalf("%+v", r)
	}
	file := filepath.Join(t.TempDir(), "config.yaml")
	srv.WithSettingsFile(file)
	if err := os.WriteFile(file, []byte("autosave: {enabled: true, seconds: 3}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := get(); !r.Settings.Autosave.Enabled || r.Settings.Autosave.Seconds != 3 || r.Error != "" {
		t.Fatalf("%+v", r)
	}
	if err := os.WriteFile(file, []byte("autosav: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := get(); r.Settings.Autosave.Enabled || !strings.Contains(r.Error, "config.yaml") {
		t.Fatalf("%+v", r)
	}
}

func TestWhatAnEmptyIntervalMeansReachesThePage(t *testing.T) {
	root, srv := saveSetup(t)
	yaml := "schema: 1\nempty_means:\n  - {lane: 'words*', means: silence}\n  - {lane: phones, means: pause}\n"
	if err := os.WriteFile(filepath.Join(root, "schema.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	w := hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	var got struct {
		Rules *struct {
			EmptyMeans []struct {
				Lane  string `json:"lane"`
				Means string `json:"means"`
			} `json:"empty_means"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(firstSet(t, w.Body.Bytes()), &got); err != nil || got.Rules == nil || len(got.Rules.EmptyMeans) != 2 {
		t.Fatalf("%v %s", err, w.Body)
	}
	if m := got.Rules.EmptyMeans; m[0].Lane != "words*" || m[0].Means != "silence" || m[1].Lane != "phones" || m[1].Means != "pause" {
		t.Errorf("%+v", m)
	}
	// none said: an empty list, not null
	_ = os.Remove(filepath.Join(root, "schema.yaml"))
	if w := hit(srv.Routes(), "GET", "/api/tiers/a", nil); !strings.Contains(w.Body.String(), `"empty_means":[]`) {
		t.Errorf("%s", w.Body)
	}
}

func TestTheNestingRulesReachThePage(t *testing.T) {
	root, srv := saveSetup(t)
	yaml := "schema: 1\nnesting_check: enforced\ninfer: {nesting: false, min_share: 0.9}\nnests:\n  - {parent: words, child: 'phon*'}\nsiblings:\n  - [ipa, xsampa]\n"
	if err := os.WriteFile(filepath.Join(root, "schema.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	w := hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	var got struct {
		Rules *struct {
			NestingCheck string `json:"nesting_check"`
			Nests        []struct {
				Parent string `json:"parent"`
				Child  string `json:"child"`
			} `json:"nests"`
			Siblings [][]string `json:"siblings"`
			Infer    struct {
				Nesting  bool    `json:"nesting"`
				MinShare float64 `json:"min_share"`
			} `json:"infer"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(firstSet(t, w.Body.Bytes()), &got); err != nil || got.Rules == nil {
		t.Fatalf("%v %s", err, w.Body)
	}
	r := got.Rules
	if r.NestingCheck != "enforced" || len(r.Nests) != 1 || r.Nests[0].Parent != "words" || r.Nests[0].Child != "phon*" ||
		len(r.Siblings) != 1 || len(r.Siblings[0]) != 2 || r.Infer.Nesting || r.Infer.MinShare != 0.9 {
		t.Errorf("%+v", r)
	}
	// nothing said: the defaults, and lists that are empty, not null
	_ = os.Remove(filepath.Join(root, "schema.yaml"))
	w = hit(srv.Routes(), "GET", "/api/tiers/a", nil)
	for _, want := range []string{`"nesting_check":"advice"`, `"nests":[]`, `"siblings":[]`, `"nesting":true`, `"min_share":0.8`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("no %s in %s", want, w.Body)
		}
	}
}

// firstSet is the first annotation of a reply: the rules are each annotation's own.
func firstSet(t *testing.T, body []byte) []byte {
	t.Helper()
	var all struct {
		Sets []jsontext.Value `json:"sets"`
	}
	if err := json.Unmarshal(body, &all); err != nil || len(all.Sets) == 0 {
		t.Fatalf("no annotation: %v %s", err, body)
	}
	return all.Sets[0]
}
