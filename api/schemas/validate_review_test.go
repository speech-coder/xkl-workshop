package schemas

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

// Findings from an independent review of this package (PR #7), each written as
// a test first so the defect is seen to exist before it is fixed.

// allocated reports how many bytes f allocated, counting garbage too: the
// cost a hostile document makes the server pay, not what is left afterwards.
func allocated(f func()) uint64 {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

const metaHead = `{"schema":"xkl.recording-meta/1","x":`

// Finding 1: scan stopped collecting at MaxProblems, and with it stopped
// looking, so enough duplicate keys in front of a hostile number hid the number
// from the guard and let the schema parse it.
func TestManyDuplicateKeysDoNotHideAHostileNumber(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"schema":"xkl.recording-meta/1","d":{`)
	for i := 0; i < 102; i++ {
		b.WriteString(`"k":1,`)
	}
	b.WriteString(`"z":1},"a":[`)
	for i := 0; i < 50; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`1e999999`)
	}
	b.WriteString(`]}`)

	start := time.Now()
	_, ps := Builtin().Validate([]byte(b.String()))
	took := time.Since(start)

	found := false
	for _, p := range ps {
		found = found || p.Code == CodeNumberOutOfRange
	}
	if !found {
		t.Error("the hostile numbers were not refused: more than 100 duplicate keys ended the scan before it reached them")
	}
	if took > 500*time.Millisecond {
		t.Errorf("took %v: the numbers reached the validator (about 37ms each)", took)
	}
}

// Finding 2: every open container kept the whole pointer to itself, so memory
// grew with the SQUARE of the depth.
func TestDeepNestingCostsLittle(t *testing.T) {
	const depth = 9990
	cases := map[string]string{
		"arrays":  metaHead + strings.Repeat("[", depth) + strings.Repeat("]", depth) + `}`,
		"objects": metaHead + strings.Repeat(`{"abcdefgh":`, depth) + `1` + strings.Repeat("}", depth) + `}`,
	}
	for name, doc := range cases {
		cost := allocated(func() { Builtin().Validate([]byte(doc)) })
		// About 110 MB and 560 MB before the fix, for a document of 20 KB and
		// 130 KB: thousands of bytes of work per byte of input.
		if limit := uint64(len(doc)) * 500; cost > limit {
			t.Errorf("%s: %d bytes of document cost %d MB to validate (limit %d MB)", name, len(doc), cost>>20, limit>>20)
		}
	}
}

// "Linear" is a claim about how cost grows, so it is tested as one: twice the
// depth must cost about twice as much, where the first version cost four times.
func TestTheScanAloneIsLinearInDepth(t *testing.T) {
	cost := func(depth int) uint64 {
		doc := []byte(metaHead + strings.Repeat("[", depth) + strings.Repeat("]", depth) + `}`)
		return allocated(func() { scan(doc) })
	}
	half, full := cost(4995), cost(9990)
	if ratio := float64(full) / float64(half); ratio > 3 {
		t.Errorf("doubling the depth multiplied the cost by %.1f (%d KB to %d KB); linear is about 2, quadratic about 4", ratio, half>>10, full>>10)
	}
	if full > 8<<20 {
		t.Errorf("a depth of 9990 allocated %d MB", full>>20)
	}
}

// Finding 3: a key was repeated in full inside the message.
func TestALongKeyDoesNotMakeALongMessage(t *testing.T) {
	// Two lengths, because shortening a pointer also clips its message, which
	// would hide a message that is not clipped on its own. A 3,000-character key
	// keeps its pointer under the limit, so only the message code is tested; a
	// megabyte key tests the two together.
	for _, n := range []int{3000, 1 << 20} {
		key := strings.Repeat("k", n)
		doc := `{"schema":"xkl.recording-meta/1","` + key + `":1,"` + key + `":2}`
		_, ps := Builtin().Validate([]byte(doc))
		if len(ps) == 0 {
			t.Fatal("expected problems")
		}
		for _, p := range ps {
			if got := len([]rune(p.Message)); got > maxMessage+1 {
				t.Errorf("key of %d: a %q message is %d characters long", n, p.Code, got)
			}
		}
	}
}

// A pointer is a location and has to be exact, so a long one cannot be clipped
// mid-token; it is shortened to the nearest ancestor that fits, which is still
// a valid pointer to a place the document is wrong.
func TestAPointerIsBoundedAndStaysAValidPointer(t *testing.T) {
	long := strings.Repeat("a", 3000)
	doc := `{"schema":"xkl.recording-meta/1","x":{"` + long + `":{"` + long + `":1,"` + long + `":2}}}`
	_, ps := Builtin().Validate([]byte(doc))
	if len(ps) == 0 {
		t.Fatal("expected problems")
	}
	for _, p := range ps {
		if len(p.Pointer) > maxPointer {
			t.Errorf("a pointer of %d bytes", len(p.Pointer))
		}
		if !validPointer(p.Pointer) {
			t.Errorf("a pointer that is not a pointer: %.60q", p.Pointer)
		}
	}
}

// The response as a whole is bounded however many long keys it names: a hundred
// problems at four kilobytes each, from a document of a few hundred kilobytes
// of keys, was a hundredfold amplification.
func TestTheWholeListIsBoundedInBytes(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"schema":"xkl.recording-meta/1"`)
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&b, `,"%s%03d":1`, strings.Repeat("a", 3500), i)
	}
	b.WriteString(`}`)
	_, ps := Builtin().Validate([]byte(b.String()))
	raw, _ := json.Marshal(ps)
	if len(raw) > maxOutputBytes+4096 {
		t.Errorf("%d problems make %d bytes of response", len(ps), len(raw))
	}
	if last := ps[len(ps)-1]; last.Code != CodeTruncated {
		t.Errorf("a list cut for size must say so; the last problem is %+v", last)
	}
}

// Finding 5: the code is the keyword, which is the FIRST element of the
// library's keyword path ("dependentRequired", then the property).
func TestTheCodeIsTheKeyword(t *testing.T) {
	hdr := `"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","type":"object","required":["schema"],`
	cases := []struct {
		name, body, doc, code string
	}{
		{"dependentRequired", `"properties":{"schema":{"const":"xkl.a/1"}},"dependentRequired":{"a":["b"]}`, `{"schema":"xkl.a/1","a":1}`, "dependentRequired"},
		{"not", `"properties":{"schema":{"const":"xkl.a/1"},"n":{"not":{"type":"integer"}}}`, `{"schema":"xkl.a/1","n":1}`, "not"},
		{"a false schema", `"properties":{"schema":{"const":"xkl.a/1"},"x":false}`, `{"schema":"xkl.a/1","x":1}`, "false"},
		{"unevaluatedProperties", `"properties":{"schema":{"const":"xkl.a/1"}},"unevaluatedProperties":false`, `{"schema":"xkl.a/1","extra":1}`, "false"},
		{"minProperties", `"properties":{"schema":{"const":"xkl.a/1"}},"minProperties":3`, `{"schema":"xkl.a/1"}`, "minProperties"},
	}
	for _, c := range cases {
		reg, err := New(fstest.MapFS{"a.schema.json": {Data: []byte("{" + hdr + c.body + "}")}})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		_, ps := reg.Validate([]byte(c.doc))
		if len(ps) != 1 || ps[0].Code != c.code {
			t.Errorf("%s: %+v, want one problem with code %q", c.name, ps, c.code)
		}
	}
}

// Finding 6: gaps. Exactly at the depth the decoder allows, and one past it.
func TestTheDepthLimit(t *testing.T) {
	at := func(n int) []Problem {
		_, ps := Builtin().Validate([]byte(metaHead + strings.Repeat("[", n) + strings.Repeat("]", n) + `}`))
		return ps
	}
	// The object holding it is one level, so 9999 more is the deepest the
	// decoder reads.
	for _, p := range at(9999) {
		if p.Code == CodeNotJSON || p.Code == CodeTooDeep {
			t.Errorf("a document at the limit was refused for depth: %+v", p)
		}
	}
	over := at(10000)
	if len(over) != 1 || (over[0].Code != CodeNotJSON && over[0].Code != CodeTooDeep) {
		t.Errorf("one level past the limit: %+v", over)
	}
}

// Nested unions: the closest branch is chosen at every level, not only the
// outermost.
func TestNestedUnionsPickTheClosestBranchAtEveryLevel(t *testing.T) {
	body := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://x/xkl.a/1","type":"object","required":["schema"],` +
		`"properties":{"schema":{"const":"xkl.a/1"},"v":{"oneOf":[` +
		`{"type":"object","required":["k","p"],"additionalProperties":false,"properties":{"k":{"const":"a"},` +
		`"p":{"anyOf":[{"type":"integer"},{"type":"string","maxLength":1}]}}},` +
		`{"type":"object","required":["k","q","r"],"additionalProperties":false,"properties":{"k":{"const":"b"},"q":{"type":"integer"},"r":{"type":"integer"}}}]}}}`
	reg, err := New(fstest.MapFS{"a.schema.json": {Data: []byte(body)}})
	if err != nil {
		t.Fatal(err)
	}
	_, ps := reg.Validate([]byte(`{"schema":"xkl.a/1","v":{"k":"a","p":[]}}`))
	for _, p := range ps {
		if p.Pointer != "/v/p" {
			t.Errorf("a field that is fine, or a branch the document was not trying to be: %+v", p)
		}
	}
	if len(ps) == 0 {
		t.Error("an invalid document was reported as valid")
	}
}

// The reviewer could not rule these out, so they are tested: no spelling of a
// reference makes the registry load anything.
func TestNoKindOfReferenceLoadsAnything(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"type":"string","$anchor":"anchor","$dynamicAnchor":"meta"}`))
	}))
	defer srv.Close()

	for name, ref := range map[string]string{
		"a relative reference":      `{"$ref":"other.json"}`,
		"a parent-relative one":     `{"$ref":"../other.json"}`,
		"an anchor in another file": `{"$ref":"other.json#anchor"}`,
		"an absolute URL":           `{"$ref":"` + srv.URL + `/x.json"}`,
		"a dynamic reference":       `{"$dynamicRef":"other.json#meta"}`,
	} {
		body := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"` + srv.URL + `/xkl.a/1","type":"object",` +
			`"properties":{"schema":{"const":"xkl.a/1"},"x":` + ref + `},"required":["schema"]}`
		if _, err := New(fstest.MapFS{"a.schema.json": {Data: []byte(body)}}); err == nil {
			t.Errorf("%s: the schema was accepted", name)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Errorf("%d request(s) reached the server", n)
	}
}

// The scanner holds the keys of every open object in one stack, popped as each
// object closes. A key repeated inside a NESTED object is not a repeat of the
// outer one, and the outer object's own keys must survive the nested one.
func TestTheKeyStackIsPoppedAsObjectsClose(t *testing.T) {
	dups := func(doc string) []string {
		var out []string
		ps, _ := scan([]byte(doc))
		for _, p := range ps {
			if p.Code == CodeDuplicateKey {
				out = append(out, p.Pointer)
			}
		}
		return out
	}
	for _, c := range []struct {
		name, doc string
		want      string
	}{
		{"the same key inside a nested object", `{"a":1,"o":{"a":2},"b":3}`, ``},
		{"the same key in two sibling objects", `{"p":{"x":1},"q":{"x":2}}`, ``},
		{"the outer key repeated after a nested object closed", `{"a":1,"o":{"a":2},"a":3}`, `/a`},
		{"a repeat inside the nested object only", `{"o":{"k":1,"k":2},"k":3}`, `/o/k`},
		{"a repeat in an object in an array", `{"l":[{"k":1},{"k":1,"k":2}]}`, `/l/1/k`},
		{"arrays of arrays of objects", `[[{"k":1,"k":2}],[{"k":1}]]`, `/0/0/k`},
	} {
		got := strings.Join(dups(c.doc), ",")
		if got != c.want {
			t.Errorf("%s: duplicate keys at %q, want %q", c.name, got, c.want)
		}
	}
}

// Past setThreshold keys an object's keys are also held in a set. A repeat must
// be found whether its first copy came before or after the set was built, and a
// huge object must be scanned in linear time, not compared key against key.
func TestAnObjectWithManyKeysIsScannedFastAndStillFindsRepeats(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{`)
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, `"k%03d":%d,`, i, i)
	}
	b.WriteString(`"k010":0,"k099":0,"k200":1}`) // k010 came before the set, k099 after it
	ps, _ := scan([]byte(b.String()))
	var got []string
	for _, p := range ps {
		got = append(got, p.Pointer)
	}
	if strings.Join(got, ",") != "/k010,/k099" {
		t.Errorf("repeats found at %v, want /k010 and /k099", got)
	}

	var big strings.Builder
	big.WriteString(`{`)
	for i := 0; i < 60000; i++ {
		if i > 0 {
			big.WriteByte(',')
		}
		fmt.Fprintf(&big, `"key-%d":1`, i)
	}
	big.WriteString(`}`)
	start := time.Now()
	ps, _ = scan([]byte(big.String()))
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("60,000 keys took %v: the scan is comparing every key with every other", took)
	}
	if len(ps) != 0 {
		t.Errorf("distinct keys reported as repeats: %v", ps[:1])
	}
}
