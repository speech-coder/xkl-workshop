package canonical

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/quick"

	"github.com/speech-coder/xkl-workshop/api/schemas"
)

func TestOmit(t *testing.T) {
	out, err := Canonicalize([]byte(`{"b":1,"_provenance":{"x":1},"a":2}`), Options{Omit: []string{"_provenance", "absent"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "{\n  \"a\": 2,\n  \"b\": 1\n}\n" {
		t.Errorf("%s", out)
	}
	// Only the top level.
	out, _ = Canonicalize([]byte(`{"o":{"_provenance":1}}`), Options{Omit: []string{"_provenance"}})
	if !strings.Contains(string(out), "_provenance") {
		t.Error("Omit reached below the top level")
	}
}

func TestSet(t *testing.T) {
	out, err := Canonicalize([]byte(`{"b":1,"a":2}`), Options{Set: []Member{
		{Key: "a", Value: []byte(` {"z" : 1.50 , "y":[ ]} `)},
		{Key: "c", Value: []byte(`"x"`)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": {\n    \"y\": [],\n    \"z\": 1.5\n  },\n  \"b\": 1,\n  \"c\": \"x\"\n}\n"
	if string(out) != want {
		t.Errorf("%s", out)
	}
}

func TestOmitAndSetNeedAnObject(t *testing.T) {
	for _, o := range []Options{{Omit: []string{"a"}}, {Set: []Member{{Key: "a", Value: []byte("1")}}}} {
		for _, in := range []string{`[]`, `1`, `"x"`, `null`} {
			if _, err := Canonicalize([]byte(in), o); !errors.Is(err, ErrNotObject) {
				t.Errorf("%s: %v", in, err)
			}
		}
	}
}

func TestOmittingAKeyDoesNotHideARepeatOfIt(t *testing.T) {
	_, err := Canonicalize([]byte(`{"_provenance":1,"_provenance":2}`), Options{Omit: []string{"_provenance"}})
	if !errors.Is(err, ErrDuplicateKey) {
		t.Errorf("%v", err)
	}
	_, err = Canonicalize([]byte(`{"a":1,"a":2}`), Options{Set: []Member{{Key: "a", Value: []byte("1")}}})
	if !errors.Is(err, ErrDuplicateKey) {
		t.Errorf("replacing a key must not hide a repeat of it: %v", err)
	}
}

func TestSetTwiceAndBadValues(t *testing.T) {
	_, err := Canonicalize([]byte(`{}`), Options{Set: []Member{{Key: "a", Value: []byte("1")}, {Key: "a", Value: []byte("2")}}})
	if !errors.Is(err, ErrDuplicateKey) {
		t.Errorf("%v", err)
	}
	for _, v := range []string{``, `{`, `1 2`, `{"a":1,"a":2}`, `"` + esc("D800") + `"`} {
		_, err := Canonicalize([]byte(`{}`), Options{Set: []Member{{Key: "k", Value: []byte(v)}}})
		var ce *Error
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), "k") {
			t.Errorf("%q: %v", v, err)
		}
	}
}

// The flow the object service uses: the hash is taken over the document
// without its provenance block, so it must not depend on what that block says
// or on how the document was written.
func TestTheHashDoesNotDependOnProvenanceOrLayout(t *testing.T) {
	a := `{"schema":"xkl.annotation/1","name":"x","_provenance":{"revision":1}}`
	b := "{ \"_provenance\" : {\"revision\": 7, \"user\":\"u\"},\n \"name\":\"x\", \"schema\":\"xkl.annotation/1\" }"
	h := func(s string) [32]byte {
		out, err := Canonicalize([]byte(s), Options{Omit: []string{"_provenance"}})
		if err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(out)
	}
	if h(a) != h(b) {
		t.Error("the hash changed with the provenance or the layout")
	}
	if h(a) == h(`{"schema":"xkl.annotation/1","name":"y"}`) {
		t.Error("the hash ignored the content")
	}
}

// --- every fixture ---------------------------------------------------------------------

func fixtures(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob("../../packages/annotation-schema/fixtures/" + dir + "/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures in %s (%v): the gate cannot run, so it fails", dir, err)
	}
	m := map[string][]byte{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m[filepath.Base(p)] = b
	}
	return m
}

func TestFixturesKeepTheirMeaningAndTheirValidity(t *testing.T) {
	n := 0
	for _, dir := range []string{"valid", "invalid"} {
		for name, raw := range fixtures(t, dir) {
			out, err := Canonicalize(raw, Options{})
			if err != nil {
				// An invalid fixture may be invalid as JSON-level text; none are today.
				t.Errorf("%s/%s: %v", dir, name, err)
				continue
			}
			n++
			if err := semanticallyEqual(raw, out); err != nil {
				t.Errorf("%s/%s changed meaning: %v", dir, name, err)
			}
			again, err := Canonicalize(out, Options{})
			if err != nil || !bytes.Equal(again, out) {
				t.Errorf("%s/%s: the canonical form is not a fixed point", dir, name)
			}
			_, before := schemas.Builtin().Validate(raw)
			_, after := schemas.Builtin().Validate(out)
			if fmt.Sprint(before) != fmt.Sprint(after) {
				t.Errorf("%s/%s: validation differs before and after\n%v\n%v", dir, name, before, after)
			}
		}
	}
	if n < 30 {
		t.Errorf("only %d fixtures ran", n)
	}
}

// --- properties ---------------------------------------------------------------------------

type gen struct{ r *rand.Rand }

func (g gen) str() string {
	pool := []string{"a", "b", "é", "日", "\U0001F600", "/", "\"", "\\", "\n", "\t", " ", "\x01", " ", "_", "A", "z", "0"}
	var sb strings.Builder
	for i := g.r.Intn(4); i > 0; i-- {
		sb.WriteString(pool[g.r.Intn(len(pool))])
	}
	return sb.String()
}

func (g gen) num() string {
	ds := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte('0' + g.r.Intn(10))
		}
		return string(b)
	}
	s := ""
	if g.r.Intn(4) == 0 {
		s = "-"
	}
	if g.r.Intn(3) == 0 {
		s += "0"
	} else {
		s += string(rune('1'+g.r.Intn(9))) + ds(g.r.Intn(25))
	}
	if g.r.Intn(2) == 0 {
		s += "." + ds(1+g.r.Intn(8))
	}
	if g.r.Intn(3) == 0 {
		s += []string{"e", "E", "e+", "e-"}[g.r.Intn(4)] + ds(1+g.r.Intn(3))
	}
	return s
}

// write serialises a random tree with random spacing and random but valid
// escaping, so the same tree comes out spelt differently every time.
func (g gen) write(sb *strings.Builder, depth int, shape *[]string) {
	ws := func() { sb.WriteString([]string{"", " ", "\n", "\t ", "\r\n"}[g.r.Intn(5)]) }
	switch k := g.r.Intn(8); {
	case depth < 5 && k < 2:
		sb.WriteString("[")
		n := g.r.Intn(4)
		for i := 0; i < n; i++ {
			if i > 0 {
				sb.WriteString(",")
			}
			ws()
			g.write(sb, depth+1, shape)
			ws()
		}
		sb.WriteString("]")
	case depth < 5 && k < 4:
		sb.WriteString("{")
		n := g.r.Intn(4)
		used := map[string]bool{}
		first := true
		for i := 0; i < n; i++ {
			key := g.str()
			if used[key] {
				continue
			}
			used[key] = true
			if !first {
				sb.WriteString(",")
			}
			first = false
			ws()
			sb.WriteString(g.quote(key))
			ws()
			sb.WriteString(":")
			ws()
			g.write(sb, depth+1, shape)
			ws()
		}
		sb.WriteString("}")
	case k < 6:
		sb.WriteString(g.num())
	case k == 6:
		sb.WriteString(g.quote(g.str()))
	default:
		sb.WriteString([]string{"true", "false", "null"}[g.r.Intn(3)])
	}
}

func (g gen) quote(s string) string {
	var sb strings.Builder
	sb.WriteString(`"`)
	for _, c := range s {
		switch {
		case c == '"':
			sb.WriteString(bs + `"`)
		case c == '\\':
			sb.WriteString(bs + bs)
		case c < 0x20 || (g.r.Intn(4) == 0 && c < 0x10000):
			sb.WriteString(fmt.Sprintf("%su%04x", bs, c))
		case c >= 0x10000 && g.r.Intn(3) == 0:
			c -= 0x10000
			sb.WriteString(fmt.Sprintf("%su%04X%su%04X", bs, 0xD800+(c>>10), bs, 0xDC00+(c&0x3FF)))
		case c == '/' && g.r.Intn(2) == 0:
			sb.WriteString(bs + "/")
		default:
			sb.WriteRune(c)
		}
	}
	sb.WriteString(`"`)
	return sb.String()
}

func TestRandomDocuments(t *testing.T) {
	for seed := int64(0); seed < 3000; seed++ {
		g := gen{rand.New(rand.NewSource(seed))}
		var sb strings.Builder
		g.write(&sb, 0, nil)
		doc := sb.String()
		out, err := Canonicalize([]byte(doc), Options{MaxExpansion: 64})
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, doc)
		}
		if err := semanticallyEqual([]byte(doc), out); err != nil {
			t.Fatalf("seed %d changed meaning: %v\n%s\n%s", seed, err, doc, out)
		}
		again, err := Canonicalize(out, Options{MaxExpansion: 64})
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("seed %d: not idempotent\n%s\n%s", seed, out, again)
		}
		// Same tree, different spelling: write it again from the canonical form
		// with new spacing and escaping, and the result must be identical.
		respelt := respell(t, g, string(out))
		third, err := Canonicalize([]byte(respelt), Options{MaxExpansion: 64})
		if err != nil || !bytes.Equal(third, out) {
			t.Fatalf("seed %d: spelling changed the output\n%s\n%s", seed, out, third)
		}
	}
}

// respell re-emits a canonical document with different whitespace only.
func respell(t *testing.T, g gen, canonical string) string {
	t.Helper()
	var sb strings.Builder
	inStr := false
	esc := false
	for _, c := range canonical {
		switch {
		case inStr:
			sb.WriteRune(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
		case c == '"':
			inStr = true
			sb.WriteRune(c)
		case c == '\n' || c == ' ':
			if g.r.Intn(2) == 0 {
				sb.WriteString([]string{" ", "\t", "\r\n", ""}[g.r.Intn(4)])
			}
		default:
			sb.WriteRune(c)
		}
	}
	return sb.String()
}

func TestQuickIntegersAreWrittenAsTheyAre(t *testing.T) {
	f := func(n int64) bool {
		out, err := Canonicalize([]byte(fmt.Sprint(n)), Options{})
		return err == nil && string(out) == fmt.Sprint(n)+"\n"
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

// --- cost -----------------------------------------------------------------------------------

func TestCostFollowsTheDocument(t *testing.T) {
	// 60 000 keys, a 300 000-element array, and a document of long strings.
	var keys strings.Builder
	keys.WriteString("{")
	for i := 0; i < 60000; i++ {
		if i > 0 {
			keys.WriteString(",")
		}
		fmt.Fprintf(&keys, `"k%06d":%d`, (i*7919)%60000, i)
	}
	keys.WriteString("}")
	arr := "[" + strings.Repeat("1.50,", 299999) + "1]"
	long := `["` + strings.Repeat("x", 5<<20) + `"]`
	for name, doc := range map[string]string{"keys": keys.String(), "array": arr, "string": long} {
		allocs := testing.AllocsPerRun(1, func() {
			if _, err := Canonicalize([]byte(doc), Options{}); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		})
		if limit := float64(len(doc)) / 4; allocs > limit {
			t.Errorf("%s: %.0f allocations for %d bytes", name, allocs, len(doc))
		}
	}
}

func TestDeepNestingIsNotQuadratic(t *testing.T) {
	doc := strings.Repeat("[", MaxDepth) + strings.Repeat("]", MaxDepth)
	var m1, m2 testingMem
	m1.read()
	for i := 0; i < 200; i++ {
		if _, err := Canonicalize([]byte(doc), Options{MaxExpansion: 1000}); err != nil {
			t.Fatal(err)
		}
	}
	m2.read()
	if per := (m2.total - m1.total) / 200; per > 1<<20 {
		t.Errorf("%d bytes allocated for a %d-byte document", per, len(doc))
	}
}

func TestSafeForConcurrentUse(t *testing.T) {
	raw := fixtures(t, "valid")["annotation.lamit-like.json"]
	want, err := Canonicalize(raw, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				got, err := Canonicalize(raw, Options{})
				if err != nil || !bytes.Equal(got, want) {
					t.Error("concurrent result differs")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestTheInputIsNotModified(t *testing.T) {
	in := []byte(`{"b" : 1.50, "a":"` + bs + `/"}`)
	cp := append([]byte(nil), in...)
	if _, err := Canonicalize(in, Options{}); err != nil || !bytes.Equal(in, cp) {
		t.Error("the input changed")
	}
}

func FuzzCanonicalize(f *testing.F) {
	for _, dir := range []string{"valid", "invalid"} {
		paths, _ := filepath.Glob("../../packages/annotation-schema/fixtures/" + dir + "/*.json")
		for _, p := range paths {
			b, _ := os.ReadFile(p)
			f.Add(b)
		}
	}
	for _, s := range []string{`1e5`, `"` + esc("D83D") + esc("DE00") + `"`, `{"a":1,"a":2}`, `[` + strings.Repeat("[", 300), `-0.0e-5`, `123456789012345678901234`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, doc []byte) {
		out, err := Canonicalize(doc, Options{})
		if err != nil {
			var ce *Error
			if !errors.As(err, &ce) {
				t.Fatalf("error of type %T", err)
			}
			return
		}
		if err := semanticallyEqual(doc, out); err != nil {
			t.Fatalf("meaning changed: %v\n%q\n%q", err, doc, out)
		}
		again, err := Canonicalize(out, Options{})
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("not idempotent: %q -> %q (%v)", out, again, err)
		}
	})
}
