package schemas

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

// --- the shared fixtures ---------------------------------------------------

type fixture struct {
	File    string `json:"file"`
	Schema  string `json:"schema"`
	Valid   bool   `json:"valid"`
	Why     string `json:"why"`
	Pointer string `json:"pointer"`
}

func fixturesDir() string {
	return filepath.Join("..", "..", "packages", "annotation-schema", "fixtures")
}

func manifest(t *testing.T) []fixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixturesDir(), "manifest.json"))
	if err != nil {
		// Failing, not skipping: a gate that quietly does not run reads as a pass.
		t.Fatalf("cannot read the shared fixtures: %v", err)
	}
	var m []fixture
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) == 0 {
		t.Fatal("the fixture manifest is empty")
	}
	return m
}

func read(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixturesDir(), file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// pointers lists where a result says the document is wrong, sorted.
func pointers(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Pointer)
	}
	sort.Strings(out)
	return out
}

func has(ps []Problem, pointer string) bool {
	for _, p := range ps {
		if p.Pointer == pointer {
			return true
		}
	}
	return false
}

// validPointer: RFC 6901 syntax. Empty, or "/"-led tokens in which "~" is
// followed only by 0 or 1.
func validPointer(p string) bool {
	if p == "" {
		return true
	}
	if p[0] != '/' {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] == '~' && (i+1 >= len(p) || (p[i+1] != '0' && p[i+1] != '1')) {
			return false
		}
	}
	return true
}

// The Go half of the equivalence gate (design 07, Q61). Zod is the source and
// the TypeScript tests hold the generated JSON Schema to it; these hold THIS
// validator, the one the server runs, to the same fixtures and the same
// verdicts, and to the same exact location for every invalid document.
func TestEveryFixtureGetsItsVerdictAndTheRightPlace(t *testing.T) {
	for _, f := range manifest(t) {
		t.Run(f.File, func(t *testing.T) {
			schema, problems := Builtin().Validate(read(t, f.File))
			if f.Valid {
				if len(problems) != 0 {
					t.Fatalf("a valid document was refused: %v", problems)
				}
				if schema.ID != f.Schema {
					t.Errorf("resolved to %q, want %q", schema.ID, f.Schema)
				}
				return
			}
			if len(problems) == 0 {
				t.Fatalf("an invalid document was accepted (%s)", f.Why)
			}
			if !has(problems, f.Pointer) {
				t.Errorf("not flagged at %q (%s); flagged at %v", f.Pointer, f.Why, pointers(problems))
			}
			for _, p := range problems {
				if !validPointer(p.Pointer) || p.Code == "" || p.Message == "" {
					t.Errorf("a malformed problem: %+v", p)
				}
			}
		})
	}
}

func TestEveryFixtureFileIsInTheManifest(t *testing.T) {
	listed := map[string]bool{}
	for _, f := range manifest(t) {
		listed[f.File] = true
	}
	for _, dir := range []string{"valid", "invalid"} {
		entries, err := os.ReadDir(filepath.Join(fixturesDir(), dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !listed[dir+"/"+e.Name()] {
				t.Errorf("%s/%s is not in the manifest, so no gate runs it", dir, e.Name())
			}
		}
	}
}

// What is reported, exactly. A validator's raw output names the union that did
// not match, the root, and every field of every branch the document was NOT
// trying to be; a client shown those is shown fields that are fine. These pin
// the whole set for the documents where that matters, so a generic error, an
// ancestor or a sibling cannot hide in it.
func TestOnlyTheRealPlaceIsReported(t *testing.T) {
	want := map[string][]string{
		"invalid/annotation.negative-sample.json":             {"/tiers/2/items/0/sample"},
		"invalid/annotation.misspelt-key.json":                {"/tiers/0/items/0/labell"},
		"invalid/annotation.unknown-tier-kind.json":           {"/tiers/0/kind"},
		"invalid/annotation.interval-item-in-point-tier.json": {"/tiers/2/items/0/end_sample", "/tiers/2/items/0/start_sample"},
		"invalid/annotation.non-pair-attribute.json":          {"/tiers/1/items/3/attributes/0/key", "/tiers/1/items/3/attributes/0/stress", "/tiers/1/items/3/attributes/0/value"},
		"invalid/annotation.no-schema.json":                   {"/schema"},
		"invalid/annotation.wrong-schema-id.json":             {"/schema"},
		"invalid/annotation-schema.bad-severity.json":         {"/rules/0/severity"},
		"invalid/annotation-schema.unknown-rule-type.json":    {"/rules/0/type"},
		"invalid/annotation-schema.no-encoding.json":          {"/symbol_encoding"},
		"invalid/annotation.slash-in-unknown-key.json":        {"/recording~1name"},
		"invalid/annotation.tilde-in-unknown-key.json":        {"/a~0b"},
		"invalid/recording-meta.offset-time.json":             {"/recorded_at"},
	}
	for file, pointers_ := range want {
		_, ps := Builtin().Validate(read(t, file))
		if got := pointers(ps); !reflect.DeepEqual(got, pointers_) {
			t.Errorf("%s:\n   reported %v\n   want     %v", file, got, pointers_)
		}
	}
}

func TestPointerTokensAreEscaped(t *testing.T) {
	// A stray key named "recording/name" must not read as the valid nested
	// field recording -> name.
	_, ps := Builtin().Validate(read(t, "invalid/annotation.slash-in-unknown-key.json"))
	if !has(ps, "/recording~1name") {
		t.Errorf("the unknown key is not located at /recording~1name: %v", pointers(ps))
	}
	if has(ps, "/recording/name") {
		t.Error("an unknown key was reported at the location of a valid field")
	}
	_, ps = Builtin().Validate(read(t, "invalid/annotation.tilde-in-unknown-key.json"))
	if !has(ps, "/a~0b") || has(ps, "/a~b") {
		t.Errorf("a tilde was not escaped: %v", pointers(ps))
	}
	if got := escapeToken("~/"); got != "~0~1" {
		t.Errorf("escapeToken(~/) = %q: the tilde must be escaped first", got)
	}
}

func TestAMessageIsShortEnoughToRead(t *testing.T) {
	// The library repeats the whole regular expression for a pattern failure,
	// which for a timestamp is several hundred characters.
	_, ps := Builtin().Validate(read(t, "invalid/recording-meta.offset-time.json"))
	if len(ps) == 0 {
		t.Fatal("expected a problem")
	}
	for _, p := range ps {
		if n := len([]rune(p.Message)); n > maxMessage+1 {
			t.Errorf("a message of %d characters: %.80s...", n, p.Message)
		}
	}
}

// --- structure only ---------------------------------------------------------

func TestOnlyStructureIsValidated(t *testing.T) {
	// An interval that ends before it starts, and a landmark outside its
	// parent, are rules for the client's rules engine; JSON Schema cannot say
	// them and the server does not pretend to.
	for _, file := range []string{"valid/annotation.end-before-start.json", "valid/annotation.point-outside-parent.json"} {
		if _, ps := Builtin().Validate(read(t, file)); len(ps) != 0 {
			t.Errorf("%s: %v", file, ps)
		}
	}
}

// --- numbers ------------------------------------------------------------------

const withSample = `{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",` +
	`"recording":{"name":"c","sample_rate":16000,"total_samples":100},` +
	`"tiers":[{"id":"0190a1c2-5b3e-7000-8000-000000000010","name":"t","kind":"point",` +
	`"items":[{"id":"0190a1c2-5b3e-7000-8000-000000000011","sample":%s,"label":"x"}]}]}`

func TestNumbersAreJudgedExactly(t *testing.T) {
	cases := []struct {
		literal string
		valid   bool
		code    string // of the problem, for an invalid one
	}{
		{"0", true, ""},
		{"16086", true, ""},
		{"16086.0", true, ""}, // an integer, however it is written
		{"1e2", true, ""},
		{"1E2", true, ""},
		{"100.000", true, ""},
		{"-0", true, ""},
		{"9007199254740991", true, ""}, // the largest safe integer
		{"1.5", false, "type"},
		{"-1", false, "minimum"},
		// Past 2^53 a double cannot tell neighbours apart, and the exact
		// comparison can; both ends are refused.
		{"9007199254740992", false, "maximum"},
		{"9007199254740993", false, "maximum"},
		{"1e308", false, "maximum"},
		{"1e400", false, "maximum"},
		// Not an integer to an exact reader, though a double rounds it to 1.
		// The server is the stricter of the two, which is the safe direction.
		{"1.0000000000000001", false, "type"},
	}
	for _, c := range cases {
		_, ps := Builtin().Validate([]byte(fmt.Sprintf(withSample, c.literal)))
		if c.valid {
			if len(ps) != 0 {
				t.Errorf("sample %s was refused: %v", c.literal, ps)
			}
			continue
		}
		if !has(ps, "/tiers/0/items/0/sample") {
			t.Errorf("sample %s was not refused at the sample: %v", c.literal, ps)
			continue
		}
		if ps[0].Code != c.code {
			t.Errorf("sample %s: code %q, want %q", c.literal, ps[0].Code, c.code)
		}
	}
}

// A number literal can be short and expensive: the validator parses numbers
// exactly, and 1e999999 costs tens of milliseconds and megabytes. A document
// full of them is a lever on the server, so they are refused before the schema
// sees them.
func TestANumberNoReaderCouldHoldIsRefusedBeforeTheSchemaSeesIt(t *testing.T) {
	huge := strings.Repeat("9", 500)
	for _, lit := range []string{"1e401", "1e999999", "1e99999999", "1E+9999", "-1e999999999", "1e-401", "0.5e-999", huge} {
		_, ps := Builtin().Validate([]byte(fmt.Sprintf(withSample, lit)))
		if len(ps) != 1 || ps[0].Code != CodeNumberOutOfRange || ps[0].Pointer != "/tiers/0/items/0/sample" {
			t.Errorf("%.30s: %+v", lit, ps)
		}
	}
	// The largest exponents that are still finite doubles are judged normally.
	for _, lit := range []string{"1e400", "1e-400", "0.0000000000000000000000001"} {
		_, ps := Builtin().Validate([]byte(fmt.Sprintf(withSample, lit)))
		if len(ps) == 1 && ps[0].Code == CodeNumberOutOfRange {
			t.Errorf("%s is within the limit and was refused as out of range", lit)
		}
	}
}

func TestAHostileNumberDocumentIsRefusedQuicklyAndBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",`)
	b.WriteString(`"recording":{"name":"c","sample_rate":16000,"total_samples":100},`)
	b.WriteString(`"tiers":[{"id":"0190a1c2-5b3e-7000-8000-000000000010","name":"t","kind":"point","items":[`)
	for i := 0; i < 20000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"id":"0190a1c2-5b3e-7000-8000-000000000011","sample":1e999999,"label":"x"}`)
	}
	b.WriteString(`]}]}`)

	start := time.Now()
	_, ps := Builtin().Validate([]byte(b.String()))
	if took := time.Since(start); took > 3*time.Second {
		// Validating each would take ~37ms a time, nearly twenty minutes.
		t.Errorf("took %v: the numbers reached the validator", took)
	}
	if len(ps) != MaxProblems+1 || ps[len(ps)-1].Code != CodeTruncated {
		t.Errorf("%d problems, last %+v; want the list capped at %d plus a truncation note", len(ps), ps[len(ps)-1], MaxProblems)
	}
}

// --- duplicate keys -----------------------------------------------------------

func TestADuplicateKeyIsReportedAtTheKey(t *testing.T) {
	head := `"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",`
	rec := `"recording":{"name":"c","sample_rate":16000,"total_samples":100}`
	cases := []struct {
		name string
		doc  string
		want []string
	}{
		{"at the top level", `{` + head + rec + `,"tiers":[],"tiers":[]}`, []string{"/tiers"}},
		{"in a nested object", `{` + head + `"recording":{"name":"c","name":"d","sample_rate":16000,"total_samples":100},"tiers":[]}`, []string{"/recording/name"}},
		{"in an object inside an array", `{` + head + rec + `,"tiers":[{"id":"0190a1c2-5b3e-7000-8000-000000000010","name":"a","name":"b","kind":"point","items":[]}]}`, []string{"/tiers/0/name"}},
		{"a key with a slash in it", `{` + head + rec + `,"tiers":[],"a/b":1,"a/b":2}`, []string{"/a~1b", "/a~1b"}},
	}
	for _, c := range cases {
		_, ps := Builtin().Validate([]byte(c.doc))
		var dups []string
		for _, p := range ps {
			if p.Code == CodeDuplicateKey {
				dups = append(dups, p.Pointer)
			}
		}
		sort.Strings(dups)
		// A key with a slash is also an unknown property; only the duplicate
		// entries are compared here.
		if !reflect.DeepEqual(dups, dedup(c.want)) {
			t.Errorf("%s: duplicate keys at %v, want %v (all: %v)", c.name, dups, dedup(c.want), ps)
		}
	}
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func TestTheSameKeyInDifferentObjectsIsNotADuplicate(t *testing.T) {
	// Every tier and every item has an "id"; siblings, parents and children
	// reuse names all the time.
	if _, ps := Builtin().Validate(read(t, "valid/annotation.lamit-like.json")); len(ps) != 0 {
		t.Errorf("a valid document was refused: %v", ps)
	}
	doc := `{"schema":"xkl.recording-meta/1","recording":{"name":"a"},"speaker":{"id":"s"},"notes":"n"}`
	if _, ps := Builtin().Validate([]byte(doc)); len(ps) != 0 {
		t.Errorf("%v", ps)
	}
}

func TestADuplicateAndASchemaViolationAreBothReported(t *testing.T) {
	doc := `{"schema":"xkl.recording-meta/1","recording":{"name":"a"},"recording":{"name":"b"},"licence":5}`
	_, ps := Builtin().Validate([]byte(doc))
	codes := map[string]bool{}
	for _, p := range ps {
		codes[p.Code+" "+p.Pointer] = true
	}
	if !codes["duplicate_key /recording"] || !codes["type /licence"] {
		t.Errorf("want both the duplicate key and the wrong type; got %v", ps)
	}
}

func TestKeysThatOnlyDifferInCaseAreNotDuplicatesButAreStillWrong(t *testing.T) {
	// "Name" and "name" are two keys to JSON. The closed schema refuses the
	// stray one as an unknown property.
	doc := `{"schema":"xkl.recording-meta/1","recording":{"name":"a","Name":"b"}}`
	_, ps := Builtin().Validate([]byte(doc))
	if len(ps) != 1 || ps[0].Code != "additionalProperties" || ps[0].Pointer != "/recording/Name" {
		t.Errorf("%+v", ps)
	}
}

// --- what a document that names no schema becomes -------------------------------

func TestADocumentThatNamesNoUsableSchemaIsOneProblemInTheRightPlace(t *testing.T) {
	cases := []struct {
		doc     string
		pointer string
		code    string
	}{
		{``, "", CodeNotJSON},
		{`{`, "", CodeNotJSON},
		{`[1]`, "", CodeNotObject},
		{`{}`, "/schema", CodeNoSchema},
		{`{"schema":1}`, "/schema", CodeBadSchemaField},
		{`{"schema":"xkl.annotation/1","schema":"xkl.annotation/1"}`, "/schema", CodeDuplicateSchema},
		{`{"SCHEMA":"xkl.annotation/1"}`, "/schema", CodeAmbiguousSchema},
		{`{"schema":"nothing/1"}`, "/schema", CodeUnknownSchema},
	}
	for _, c := range cases {
		schema, ps := Builtin().Validate([]byte(c.doc))
		if schema.ID != "" {
			t.Errorf("%q resolved to %q", c.doc, schema.ID)
		}
		if len(ps) != 1 || ps[0].Pointer != c.pointer || ps[0].Code != c.code {
			t.Errorf("%q: %+v, want %q %q", c.doc, ps, c.pointer, c.code)
		}
	}
}

func TestAnInvalidDocumentStillSaysWhichSchemaItNamed(t *testing.T) {
	schema, ps := Builtin().Validate(read(t, "invalid/annotation.negative-sample.json"))
	if len(ps) == 0 || schema.ID != "xkl.annotation/1" {
		t.Errorf("schema %q, problems %v", schema.ID, ps)
	}
}

// --- bounds and stability ----------------------------------------------------------

func TestTheProblemListIsBoundedSortedAndStable(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",`)
	b.WriteString(`"recording":{"name":"c","sample_rate":16000,"total_samples":100},`)
	b.WriteString(`"tiers":[{"id":"0190a1c2-5b3e-7000-8000-000000000010","name":"t","kind":"point","items":[`)
	for i := 0; i < 500; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"id":"0190a1c2-5b3e-7000-8000-000000000011","sample":-1,"label":"x"}`)
	}
	b.WriteString(`]}]}`)
	doc := []byte(b.String())

	_, first := Builtin().Validate(doc)
	if len(first) != MaxProblems+1 {
		t.Fatalf("%d problems, want %d and a note", len(first), MaxProblems+1)
	}
	last := first[len(first)-1]
	if last.Code != CodeTruncated || !strings.Contains(last.Message, "400") {
		t.Errorf("the last problem should say 400 more were left out: %+v", last)
	}
	listed := first[:len(first)-1]
	if !sort.SliceIsSorted(listed, func(i, j int) bool { return listed[i].Pointer < listed[j].Pointer }) {
		t.Error("problems are not sorted by location")
	}
	_, second := Builtin().Validate(doc)
	if !reflect.DeepEqual(first, second) {
		t.Error("the same document gave a different answer the second time")
	}
}

func TestValidateIsSafeForConcurrentUse(t *testing.T) {
	files := []string{"valid/annotation.lamit-like.json", "invalid/annotation.negative-sample.json",
		"invalid/annotation-schema.bad-severity.json", "valid/recording-meta.lamit-like.json"}
	docs := make([][]byte, len(files))
	serial := make([][]Problem, len(files))
	for i, f := range files {
		docs[i] = read(t, f)
		_, serial[i] = Builtin().Validate(docs[i])
	}
	var wg sync.WaitGroup
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				k := (g + i) % len(docs)
				if _, ps := Builtin().Validate(docs[k]); !reflect.DeepEqual(ps, serial[k]) {
					t.Errorf("%s: a concurrent result differs from the serial one", files[k])
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestAnAnnotationOfThousandsOfItemsValidatesInReasonableTime(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",`)
	b.WriteString(`"recording":{"name":"c","sample_rate":16000,"total_samples":9000000},`)
	b.WriteString(`"tiers":[{"id":"0190a1c2-5b3e-7000-8000-000000000010","name":"t","kind":"interval","items":[`)
	for i := 0; i < 20000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"0190a1c2-5b3e-7000-8000-000000000011","start_sample":%d,"end_sample":%d,"label":"a"}`, i*10, i*10+9)
	}
	b.WriteString(`]}]}`)
	start := time.Now()
	_, ps := Builtin().Validate([]byte(b.String()))
	if len(ps) != 0 {
		t.Fatalf("%v", ps[:1])
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a 20,000-item annotation took %v", took)
	}
}

// --- the loader ------------------------------------------------------------------------

func TestARemoteReferenceInASchemaIsNeverFetched(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"type":"string"}`))
	}))
	defer srv.Close()

	body := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","type":"object",` +
		`"properties":{"schema":{"const":"xkl.a/1"},"note":{"$ref":"` + srv.URL + `/string.json"}},"required":["schema"]}`
	_, err := New(fstest.MapFS{"a.schema.json": {Data: []byte(body)}})
	if err == nil {
		t.Fatal("a schema with a remote $ref was accepted")
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Errorf("the compiler made %d request(s) on a schema's behalf", n)
	}
}

// The default loader reads "file:" references, so a "$ref" to a file would
// pull its contents into the schema, and a path someone chooses becomes a read
// the server makes. The same schema compiles happily with the library's
// default loader, which is what makes this test able to fail.
func TestAFileReferenceInASchemaIsNeverRead(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere.json")
	if err := os.WriteFile(target, []byte(`{"type":"string"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	body := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","type":"object",` +
		`"properties":{"schema":{"const":"xkl.a/1"},"note":{"$ref":"file://` + filepath.ToSlash(target) + `"}},"required":["schema"]}`
	if _, err := New(fstest.MapFS{"a.schema.json": {Data: []byte(body)}}); err == nil {
		t.Fatal("a schema with a file $ref was accepted: the file was read")
	}
}

func TestASchemaThatDoesNotCompileIsRefusedWhenTheRegistryIsBuilt(t *testing.T) {
	body := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","type":"object",` +
		`"properties":{"schema":{"const":"xkl.a/1"},"x":{"type":"string","pattern":"("}},"required":["schema"]}`
	_, err := New(fstest.MapFS{"a.schema.json": {Data: []byte(body)}})
	if err == nil || !strings.Contains(err.Error(), "does not compile") {
		t.Errorf("err = %v, want it to say the schema does not compile", err)
	}
}
