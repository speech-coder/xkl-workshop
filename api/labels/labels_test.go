package labels_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/labels"
	"github.com/speech-coder/xkl-workshop/api/tiers"
)

// read writes the files beside a recording called rec and reads its one label set, at 1000 Hz and 1000 samples.
func read(t *testing.T, files map[string]string) (*tiers.File, []string, error) {
	t.Helper()
	dir := t.TempDir()
	var names []string
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	sets := labels.Detect(filepath.Join(dir, "rec.wav"), names)
	if len(sets) != 1 {
		t.Fatalf("sets = %v", sets)
	}
	return sets[0].Read(1000, 1000)
}

// show is a tier as "name: from-to=text ...", in seconds.
func show(t tiers.Tier) string {
	out := t.Name + ":"
	for _, iv := range t.Intervals {
		out += fmt.Sprintf(" %g-%g=%s", iv.T0, iv.T1, iv.Text)
	}
	return out
}

func check(t *testing.T, f *tiers.File, want ...string) {
	t.Helper()
	var got []string
	for _, tier := range f.Tiers {
		got = append(got, show(tier))
	}
	if !slices.Equal(got, want) {
		t.Errorf("tiers:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDetect(t *testing.T) {
	for _, c := range []struct {
		files []string
		want  string
	}{
		{[]string{"rec.phn", "rec.wrd", "rec.txt"}, "timit"},
		{[]string{"REC.PHN"}, ""}, // another recording's: names are compared as written
		{[]string{"rec.PHN", "rec.TXT"}, "timit"},
		{[]string{"rec.words", "rec.phones", "rec.log"}, "buckeye"},
		{[]string{"rec.txt", "rec.log"}, ""}, // ordinary files
		{[]string{"rec2.phn", "rec.x.phn"}, ""},
	} {
		var got []string
		for _, s := range labels.Detect("/d/rec.wav", c.files) {
			got = append(got, s.Format)
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%v: %v, want %q", c.files, got, c.want)
		}
	}
}

func TestTIMIT(t *testing.T) {
	f, notes, err := read(t, map[string]string{
		"rec.txt": "0 900 She had your suit.\r\n",
		"rec.wrd": "100 300 had\n250 500 your\n500 900 suit\n",
		"rec.phn": "0 100 h#\n100 100 q\n100 900 ax\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	check(t, f,
		"text: 0-0.9=She had your suit. 0.9-1=",
		"words: 0-0.1= 0.1-0.3=had 0.3-0.5= 0.5-0.9=suit 0.9-1=",
		"words 2: 0-0.25= 0.25-0.5=your 0.5-1=",
		"phones: 0-0.1=h# 0.1-0.9=ax 0.9-1=")
	if f.XMax != 1 || !strings.Contains(strings.Join(notes, " "), `"q"`) {
		t.Errorf("xmax %g, notes %q", f.XMax, notes)
	}
}

// A label of no length inside another must not make a tier of its own.
func TestTIMITNoLengthInsideAnother(t *testing.T) {
	f, notes, err := read(t, map[string]string{"rec.phn": "0 1000 a\n100 100 q\n"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, f, "phones: 0-1=a")
	if said := strings.Join(notes, " "); !strings.Contains(said, `"q"`) || strings.Contains(said, "overlap") {
		t.Errorf("notes %q", notes)
	}
}

func TestBuckeye(t *testing.T) {
	const head = "signal s\ncolor 121\n#\n"
	f, notes, err := read(t, map[string]string{
		"rec.words":  head + "  0.2 122 <SIL>; S; S; null\n  0.6 122 okay; ow k ey; k ey; JJ\n  0.6 122 <X>; U; U; null\n  1.004 122 so; s ow; s ow; RB\n",
		"rec.phones": head + "  0.2 121 SIL\n  0.6 121 k\n",
		"rec.log":    head + "  0.5 121 <VOICE=creaky>\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	check(t, f,
		"words: 0-0.2=<SIL> 0.2-0.6=okay 0.6-1=so", // 4 ms past the audio is held at its end
		"canonical: 0-0.2=S 0.2-0.6=ow k ey 0.6-1=s ow",
		"realized: 0-0.2=S 0.2-0.6=k ey 0.6-1=s ow",
		"pos: 0-0.2=null 0.2-0.6=JJ 0.6-1=RB",
		"phones: 0-0.2=SIL 0.2-0.6=k 0.6-1=")
	if len(f.PointTiers) != 1 || len(f.PointTiers[0].Points) != 1 || f.PointTiers[0].Points[0].T != 0.5 {
		t.Errorf("events: %+v", f.PointTiers)
	}
	if !strings.Contains(strings.Join(notes, " "), `"<X>"`) {
		t.Errorf("notes %q", notes)
	}
}

func TestRefusals(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"after the audio": {"rec.phn": "0 1011 ax\n"},
		"not numbers":     {"rec.phn": "a b ax\n"},
		"backwards":       {"rec.phn": "200 100 ax\n"},
		"no header":       {"rec.words": "0.2 122 <SIL>; S; S; null\n"},
		"time order":      {"rec.phones": "#\n0.5 121 a\n0.2 121 b\n"},
		"word fields":     {"rec.words": "#\n0.5 122 only\n"},
	} {
		if _, _, err := read(t, files); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
