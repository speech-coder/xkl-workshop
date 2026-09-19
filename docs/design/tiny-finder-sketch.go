// ============================================================================
// tinyfinder — "super fast grep over S3/Garage buckets"
//
// Repo layout
//   cmd/tinyfinder/main.go      server binary
//   cmd/finderctl/main.go       CLI client
//   internal/query/query.go     grammar + parser            <-- LOCKED, complete
//   internal/extract/*.go       per-format extractors + registry
//   internal/index/index.go     bbolt trigram index
//   internal/crawl/crawl.go     LIST + ETag diff
//   internal/search/search.go   candidates -> snippets
//   internal/api/api.go         HTTP handlers
//
// Deps (deliberately few)
//   go.etcd.io/bbolt                          index store
//   github.com/klauspost/compress/s2          compressed stored text
//   github.com/aws/aws-sdk-go-v2/service/s3   Garage via path-style endpoint
//   gopkg.in/yaml.v3                          config
// ============================================================================


// ============================================================================
// internal/query/query.go
// ============================================================================

package query

// ---------------------------------------------------------------------------
// GRAMMAR — locked v1
//
//   query  := term+                        // implicit AND
//   term   := [ path ":" ] value
//   path   := seg ( "." seg )*
//   seg    := name [ "[*]" ]
//   name   := [A-Za-z0-9_-]+
//   value  := bare | quoted
//   bare   := any rune except space/tab/newline/'"'
//   quoted := '"' ( '\"' | '\\' | any-except-'"' )* '"'
//
// Rules
//   R1  Each term splits on the FIRST ':' only.
//       "url:http://x"  ->  path="url"  value="http://x"
//   R2  A term with no ':' is free text (Path == "").
//   R3  Unquoted whitespace separates terms; quotes protect whitespace in values.
//   R4  Matching is case-insensitive substring containment.
//   R5  Array indices collapse to [*] on BOTH sides before comparison.
//   R6  A path matches exactly, or as a dotted-prefix:
//       "speaker" matches "speaker.name"; "annotations[*]" matches
//       "annotations[*].label".
//   R7  Inside quotes only \" and \\ are escapes; any other backslash is literal.
//   R8  An empty value ("path:") is an error, not a wildcard.
//
// Deliberately NOT in v1: numeric ranges, boolean operators, regex, existence
// tests, aggregation.
// ---------------------------------------------------------------------------

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Term is one parsed search term.
type Term struct {
	Raw   string // original token, for echoing back in results
	Path  string // "" means "anywhere"
	Value string // substring to find
}

// Query is a parsed query: all terms must match (implicit AND).
type Query struct {
	Raw   string
	Terms []Term
}

// Parse turns a query string into Terms. Errors are user-facing.
func Parse(s string) (Query, error) {
	toks, err := tokenize(s)
	if err != nil {
		return Query{}, err
	}
	if len(toks) == 0 {
		return Query{}, errors.New("empty query")
	}

	q := Query{Raw: s}
	for _, t := range toks {
		// R1: first colon only, and only if it isn't the leading rune.
		if i := strings.IndexByte(t, ':'); i > 0 {
			path, value := t[:i], t[i+1:]
			if value == "" { // R8
				return Query{}, fmt.Errorf("term %q: empty value", t)
			}
			if err := validatePath(path); err != nil {
				return Query{}, fmt.Errorf("term %q: %w", t, err)
			}
			q.Terms = append(q.Terms, Term{Raw: t, Path: canonicalPath(path), Value: value})
			continue
		}
		q.Terms = append(q.Terms, Term{Raw: t, Value: t}) // R2
	}
	return q, nil
}

// tokenize splits on unquoted whitespace, stripping the quote characters (R3, R7).
func tokenize(s string) ([]string, error) {
	var (
		toks    []string
		cur     strings.Builder
		inQuote bool
		escaped bool
	)
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case inQuote && r == '\\':
			escaped = true
		case r == '"':
			inQuote = !inQuote
		case !inQuote && (r == ' ' || r == '\t' || r == '\n' || r == '\r'):
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	if inQuote {
		return nil, errors.New("unterminated quote")
	}
	if escaped {
		return nil, errors.New("trailing backslash")
	}
	flush()
	return toks, nil
}

var segRE = regexp.MustCompile(`^[A-Za-z0-9_-]+(\[\*\])?$`)

func validatePath(p string) error {
	if p == "" {
		return errors.New("empty path")
	}
	for _, seg := range strings.Split(p, ".") {
		if !segRE.MatchString(seg) {
			return fmt.Errorf("bad path segment %q", seg)
		}
	}
	return nil
}

var idxRE = regexp.MustCompile(`\[[0-9]+\]`)

// canonicalPath lowercases and collapses concrete array indices to [*] (R5).
func canonicalPath(p string) string {
	return idxRE.ReplaceAllString(strings.ToLower(p), "[*]")
}

// MatchPath reports whether pattern selects the given field path (R6).
// Both arguments are canonicalised here, so callers may pass raw paths.
func MatchPath(pattern, actual string) bool {
	p, a := canonicalPath(pattern), canonicalPath(actual)
	if p == "" {
		return true
	}
	if p == a {
		return true
	}
	return strings.HasPrefix(a, p+".") || strings.HasPrefix(a, p+"[")
}


// ============================================================================
// internal/extract/extract.go — registry (each format self-registers via init)
// ============================================================================

package extract

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
)

// Field is one indexable line, carrying provenance for snippets.
//
// Structured formats emit one Field per flattened leaf:
//     Path="annotations[*].label"  Text="voiced"
// Plain text emits one Field per line with Path=="".
// TextGrid emits one Field per "text =" / "name =" line, and may stash
// tier/item/interval/time info in Ref (used to enrich snippet headers).
type Field struct {
	Line int    // 1-based line in the original file
	Path string // flattened key path, "" for unstructured
	Text string // the value itself
	Ref  string // optional provenance, e.g. `tier 2 "Annotations" 1.846s-2.103s`
}

// Extractor turns a raw object body into Fields.
// The signature is intentionally narrow; widen to an interface when a format
// needs async work (audio transcription) or non-text payloads.
type Extractor func(ctx context.Context, r io.Reader, size int64) ([]Field, error)

var (
	mu  sync.RWMutex
	mux = map[string]Extractor{} // ".textgrid" -> fn
)

// Register binds lowercase extensions (with dot) to an extractor.
// Duplicate registration panics: it is a programming error, not a runtime one.
func Register(exts []string, fn Extractor) {
	mu.Lock()
	defer mu.Unlock()
	for _, e := range exts {
		e = strings.ToLower(e)
		if _, dup := mux[e]; dup {
			panic("tinyfinder: duplicate extractor for " + e)
		}
		mux[e] = fn
	}
}

// Lookup resolves a key to its extractor.
func Lookup(key string) (Extractor, bool) {
	mu.RLock()
	defer mu.RUnlock()
	fn, ok := mux[strings.ToLower(filepath.Ext(key))]
	return fn, ok
}

// Registered returns all known extensions (used to fail fast on bad config).
func Registered() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(mux))
	for e := range mux {
		out = append(out, e)
	}
	return out
}

// --- format files -----------------------------------------------------------

// plain.go
func init() { Register([]string{".txt", ".md", ".yaml", ".yml"}, extractPlain) }

func extractPlain(_ context.Context, r io.Reader, _ int64) ([]Field, error) {
	// TODO: bufio.Scanner, one Field per line, Path="" .
	// For .yaml/.yml prefer extractYAML (below) so paths survive.
	panic("TODO")
}

// json.go
func init() { Register([]string{".json"}, extractJSON) }

func extractJSON(_ context.Context, r io.Reader, _ int64) ([]Field, error) {
	// TODO: json.Decoder with UseNumber() -> walk tree ->
	//   emit Field{Path: "annotations[0].label", Text: "voiced"} per leaf.
	// Concrete indices are kept in Path; canonicalPath() collapses them at
	// query time, so no normalization is needed here.
	panic("TODO")
}

// textgrid.go
func init() { Register([]string{".textgrid"}, extractTextGrid) }

func extractTextGrid(_ context.Context, r io.Reader, _ int64) ([]Field, error) {
	// TODO: line scanner over "name = " / "text = " lines.
	// Track current item index + interval xmin/xmax while scanning and put
	// them in Field.Ref so snippets read:
	//   tier 2 "Annotations" item[42] interval[3] @1.846s-2.103s
	// Detect the binary TextGrid magic and return a typed error -> 415.
	panic("TODO")
}


// ============================================================================
// internal/index/index.go — bbolt trigram index
// ============================================================================

package index

import (
	"context"
	"encoding/binary"

	"github.com/klauspost/compress/s2"
	bolt "go.etcd.io/bbolt"

	"tinyfinder/internal/extract"
	"tinyfinder/internal/query"
)

// Buckets
//   docs    : docID(u32 BE)                 -> JSON{bucket,key,etag,size,modtime,nfields}
//   paths   : bucket 0x00 key               -> docID
//   tri     : 3-byte trigram                -> delta+uvarint postings (sorted docIDs)
//   content : docID                         -> s2(compressed rendered field lines)
//   meta    : "nextDocID", crawl cursors
var (
	bktDocs    = []byte("docs")
	bktPaths   = []byte("paths")
	bktTri     = []byte("tri")
	bktContent = []byte("content")
	bktMeta    = []byte("meta")
)

type DocMeta struct {
	Bucket  string `json:"bucket"`
	Key     string `json:"key"`
	ETag    string `json:"etag"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modtime"`
	NFields int    `json:"nfields"`
}

type DB struct{ b *bolt.DB }

func Open(path string) (*DB, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 0})
	if err != nil {
		return nil, err
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{bktDocs, bktPaths, bktTri, bktContent, bktMeta} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		return nil
	})
	return &DB{b: db}, err
}

func (d *DB) Close() error { return d.b.Close() }

// PutDoc inserts or replaces a document atomically. Replacing removes the old
// postings first, so the index never accumulates orphans. docIDs are monotonic;
// gaps from deletions are fine.
func (d *DB) PutDoc(ctx context.Context, m DocMeta, fields []extract.Field) (uint32, error) {
	// TODO:
	//   tx := d.b.Update
	//   docID, existed := lookupOrCreate(tx, m.Bucket, m.Key)
	//   if existed { for _, tg := range docTrigrams(tx, docID) { removePosting(tx, tg, docID) } }
	//   text := renderFields(fields)            // "path: value\n" per field
	//   for _, tg := range dedup(trigrams(text)) { addPosting(tx, tg, docID) }
	//   tx.Put(bktContent, key(docID), s2.Encode(nil, []byte(text)))
	//   tx.Put(bktDocs, key(docID), jsonEncode(m))
	panic("TODO")
}

// DeleteDoc removes a document and all its postings.
func (d *DB) DeleteDoc(bucket, key string) error {
	// TODO: reverse of PutDoc; delete docs/paths/content entries.
	panic("TODO")
}

// Candidates returns docIDs satisfying ALL terms (trigram intersection),
// ranked by the fraction of each term's trigrams present. Exact substring
// confirmation happens later, in search.Snippets.
func (d *DB) Candidates(q query.Query) ([]uint32, error) {
	// TODO per term:
	//   tgs := trigrams(term.Value)
	//   pick the 2-3 shortest posting lists, intersect (decode uvarints, merge)
	//   if term.Path != "" additionally require the doc's path list to match
	// then intersect across terms and score.
	panic("TODO")
}

// Content returns the stored, decompressed field lines for a doc.
func (d *DB) Content(docID uint32) (string, error) {
	// TODO: b.View -> s2.Decode
	panic("TODO")
}

func (d *DB) Meta(docID uint32) (DocMeta, error) { panic("TODO") }

// --- trigram primitives -----------------------------------------------------

// trigrams pads like pg_trgm ("  hello  ") and returns unique 3-byte grams.
func trigrams(s string) [][3]byte {
	p := "  " + s + "  "
	seen := make(map[[3]byte]struct{}, len(p))
	for i := 0; i+3 <= len(p); i++ {
		seen[[3]byte{p[i], p[i+1], p[i+2]}] = struct{}{}
	}
	out := make([][3]byte, 0, len(seen))
	for g := range seen {
		out = append(out, g)
	}
	return out
}

// Postings are sorted docIDs, delta-encoded with binary.PutUvarint.
func encodePostings(ids []uint32) []byte {
	buf := make([]byte, 0, len(ids)*2)
	var prev uint32
	tmp := make([]byte, binary.MaxVarintLen32)
	for _, id := range ids {
		n := binary.PutUvarint(tmp, uint64(id-prev))
		buf = append(buf, tmp[:n]...)
		prev = id
	}
	return buf
}

func decodePostings(b []byte) []uint32 {
	var (
		out  []uint32
		prev uint32
	)
	for len(b) > 0 {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			break
		}
		prev += uint32(v)
		out = append(out, prev)
		b = b[n:]
	}
	return out
}

func key(id uint32) []byte {
	k := make([]byte, 4)
	binary.BigEndian.PutUint32(k, id)
	return k
}


// ============================================================================
// internal/search/search.go — candidates -> snippets (the precision pass)
// ============================================================================

package search

import (
	"strings"

	"tinyfinder/internal/index"
	"tinyfinder/internal/query"
)

type Snippet struct {
	Line   int      `json:"line"`
	Path   string   `json:"path,omitempty"`
	Ref    string   `json:"ref,omitempty"` // e.g. tier/interval/time provenance
	Before []string `json:"before,omitempty"`
	Text   string   `json:"text"`
	After  []string `json:"after,omitempty"`
}

type Result struct {
	Bucket   string    `json:"bucket"`
	Key      string    `json:"key"`
	Score    float64   `json:"score"`
	Snippets []Snippet `json:"snippets"`
}

// Run executes a full query: trigram candidates, then exact confirmation and
// snippet extraction over the stored field lines.
func Run(db *index.DB, q query.Query, limit, maxSnips, ctxLines int) ([]Result, error) {
	cands, err := db.Candidates(q)
	if err != nil {
		return nil, err
	}
	var out []Result
	for _, id := range cands {
		if len(out) >= limit {
			break
		}
		text, err := db.Content(id)
		if err != nil {
			continue
		}
		snips := matchLines(text, q.Terms, maxSnips, ctxLines)
		if len(snips) == 0 {
			continue // trigram false positive
		}
		m, _ := db.Meta(id)
		out = append(out, Result{Bucket: m.Bucket, Key: m.Key, Snippets: snips})
	}
	return out, nil
}

// matchLines confirms terms by exact substring containment and collects
// non-overlapping context windows. Adjacent matches merge into one snippet.
func matchLines(text string, terms []query.Term, maxSnips, ctx int) []Snippet {
	lines := strings.Split(text, "\n")
	lower := make([]string, len(lines))
	for i, l := range lines {
		lower[i] = strings.ToLower(l)
	}

	hit := func(i int) bool {
		for _, t := range terms {
			if !strings.Contains(lower[i], strings.ToLower(t.Value)) {
				return false
			}
			if t.Path != "" && !query.MatchPath(t.Path, pathOf(lines[i])) {
				return false
			}
		}
		return true
	}

	var (
		out  []Snippet
		used = map[int]bool{}
	)
	for i := range lines {
		if used[i] || !hit(i) {
			continue
		}
		s := Snippet{Line: i + 1, Text: lines[i], Path: pathOf(lines[i]), Ref: refOf(lines[i])}
		for c := 1; c <= ctx; c++ {
			if j := i - c; j >= 0 && !used[j] {
				s.Before = append([]string{lines[j]}, s.Before...)
				used[j] = true
			}
			if j := i + c; j < len(lines) && !used[j] {
				s.After = append(s.After, lines[j])
				used[j] = true
			}
		}
		used[i] = true
		out = append(out, s)
		if len(out) >= maxSnips {
			break
		}
	}
	return out
}

// pathOf recovers the flattened path from a rendered line ("speaker.name: Maria").
func pathOf(line string) string {
	if i := strings.Index(line, ": "); i > 0 {
		return line[:i]
	}
	return ""
}

func refOf(string) string { return "" } // TODO: parse Ref marker if rendered


// ============================================================================
// internal/api/api.go — HTTP surface
// ============================================================================

package api

// Routes
//   GET    /search?q=&bucket=&limit=&context=&snips=
//   PUT    /doc/{bucket}/{key...}?fetch=true|false   body = raw bytes when !fetch
//   DELETE /doc/{bucket}/{key...}
//   POST   /reindex                                  {"mode":"full"|"incremental"}
//   GET    /status                                   index stats + live job counters
//
// Mutators require a bearer token (env TINYFINDER_TOKEN) AND are additionally
// restricted at Caddy to remote_ip 100.64.0.0/10. /search and /status are open
// on the mesh.

type Server struct {
	// db *index.DB
	// s3 *s3.Client
	// cfg *config.Config
	// job *Job  // single-flight reindex state, guarded by mu
}

// Job tracks a background reindex. Polled by /status and the CLI's `watch`.
type Job struct {
	Mode    string `json:"mode"`
	Started int64  `json:"started"`
	Total   int64  `json:"total"`
	Indexed int64  `json:"indexed"`
	Skipped int64  `json:"skipped"`
	Err     string `json:"err,omitempty"`
	Done    bool   `json:"done"`
}

// handlePutDoc
//   resolve extractor via extract.Lookup(key) -> 415 if absent
//   if fetch=true: s3.GetObject, else body from request
//   fields, err := fn(ctx, body, size)
//   db.PutDoc(...)  -> 200 {"indexed":true,"docID":N,"fields":len(fields)}
func handlePutDoc() {} // TODO

// handleReindex
//   mu-guarded single flight; 409 if a job is running, else 202 and
//   `go runReindex(job, mode)`. Crawler pages ListObjectsV2 across configured
//   buckets, skips unchanged ETags in incremental mode, and funnels docs to a
//   single writer goroutine that batches N docs per bbolt transaction.
func handleReindex() {} // TODO


// ============================================================================
// internal/config/config.go
// ============================================================================

package config

// YAML shape. Startup fails fast if a bucket lists an extension that is not
// registered, or if a registered extension is enabled nowhere.
type Config struct {
	Listen      string `yaml:"listen"`
	IndexPath   string `yaml:"index_path"`
	CrawlEvery  string `yaml:"crawl_every"`
	Token       string `yaml:"token_env"`
	S3          S3     `yaml:"s3"`
	Buckets     []Bucket `yaml:"buckets"`
}

type S3 struct {
	Endpoint  string `yaml:"endpoint"`   // https://garage.officinavoce.it
	Region    string `yaml:"region"`     // must match Garage's scope region
	PathStyle bool   `yaml:"path_style"` // true for Garage
}

type Bucket struct {
	Name       string   `yaml:"name"`
	Extensions []string `yaml:"extensions"`
}

// listen: ":8080"
// index_path: "/var/lib/tinyfinder/index.db"
// crawl_every: "15m"
// s3:
//   endpoint: "https://garage.officinavoce.it"
//   region: "garage"
//   path_style: true
// buckets:
//   - name: "officinavoce-audio"
//     extensions: [".textgrid", ".json", ".yaml"]
//   - name: "officinavoce-docs"
//     extensions: [".md", ".txt"]


// ============================================================================
// cmd/finderctl/main.go — CLI
// ============================================================================

package main

// Subcommands (stdlib flag, no framework):
//
//   finderctl search "formant shift" --bucket officinavoce-audio -n 5 --context 1
//   finderctl add officinavoce-audio corpus/clip_0042.TextGrid            # fetch=true
//   finderctl add --file ./notes.md officinavoce-docs notes/2026-10-30.md # bytes in body
//   finderctl rm  officinavoce-docs notes/2026-10-30.md
//   finderctl reindex [--full]
//   finderctl status
//   finderctl watch                                                       # poll /status
//
// Global: --addr https://finder.officinavoce.it  (resolves via hosts file to the
// NetBird mesh IP; TLS terminated by Caddy). Token from TINYFINDER_TOKEN.
//
// Output mirrors ripgrep so muscle memory transfers:
//   officinavoce-audio:corpus/clip_0042.TextGrid:1187
//         intervals [42]:
//             text = "formant shift detected"
//         intervals [43]:

func main() { /* TODO: dispatch on os.Args[1] */ }


// ============================================================================
// Packaging
// ============================================================================

// Dockerfile (multi-stage, distroless-ish):
//   FROM golang:1.27-alpine AS build
//   WORKDIR /src
//   COPY . .
//   RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tinyfinder ./cmd/tinyfinder \
//    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/finderctl  ./cmd/finderctl
//   FROM gcr.io/distroless/static-debian12
//   COPY --from=build /out/tinyfinder /out/finderctl /
//   VOLUME /var/lib/tinyfinder
//   ENTRYPOINT ["/tinyfinder"]
//
// docker-compose.yml (alongside the Garage stack):
//   services:
//     tinyfinder:
//       image: ghcr.io/<you>/tinyfinder:latest
//       restart: unless-stopped
//       volumes:
//         - ./data:/var/lib/tinyfinder
//       env_file: .env            # TINYFINDER_TOKEN, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY
//       # no published ports: Caddy reaches it over the compose network
//
// Caddyfile:
//   finder.officinavoce.it {
//       @mutators method PUT DELETE POST
//       handle @mutators {
//           @mesh remote_ip 100.64.0.0/10
//           handle @mesh { reverse_proxy tinyfinder:8080 }
//           respond 403
//       }
//       reverse_proxy tinyfinder:8080
//   }
//
// Credentials: Garage access key + secret live in Proton Pass
// ("Officina Voce Mesh" vault) and are injected as env vars by the compose
// file, exactly as the Garage stack already does it.

// ============================================================================
// Build order for fleshing this out
//   1. query.Parse + MatchPath (already complete) with table-driven tests
//   2. extract registry + extractPlain, then extractJSON, then extractTextGrid
//   3. index.Open/PutDoc/DeleteDoc/Content + trigram primitives
//   4. search.Run + matchLines
//   5. api: /search, then /doc, then /reindex + /status
//   6. crawl: paginated LIST + ETag diff
//   7. finderctl
// ============================================================================
