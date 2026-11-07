package document

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/internal/uuid7"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

// Suffix ends the name of every annotation document: `<recording>.<variant>.annot.json` (W84).
const Suffix = ".annot.json"

// maxDocumentBytes is the largest document the store takes. The object service's own default (4 MiB) is for the
// small documents of settings and workspaces; the annotation of a long recording is larger (a Buckeye hour is
// about a megabyte).
const maxDocumentBytes = 32 << 20

var variantPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Store reads and writes the annotation documents of a corpus folder, through the object service (W87): the corpus
// folder is the store's root, so `<recording>.<variant>.annot.json` sits beside the audio, and the history of each
// is in `<corpus>/.xkl/history/` as design 02 lays out. No catalog is attached (it would scan the recordings).
type Store struct {
	svc  *object.Service
	root string
	ids  *uuid7.Source
}

// Options configure Open. The zero value is usable.
type Options struct {
	// Now is the clock the object service stamps saves with; nil is time.Now. A test sets it.
	Now func() time.Time
	// IDs is where ids come from; nil is the shared source.
	IDs *uuid7.Source
}

// Open returns the Store of the corpus folder at root.
func Open(root string, opts ...Options) (*Store, error) {
	var o Options
	if len(opts) > 0 {
		o = opts[0]
	}
	st, err := store.OpenLocal(root)
	if err != nil {
		return nil, err
	}
	// the one folder is both what the service stores in and what Variants reads: they cannot disagree
	svc := object.New(st, object.Options{MaxDocumentBytes: maxDocumentBytes, Now: o.Now})
	return &Store{svc: svc, root: root, ids: o.IDs}, nil
}

// baseOf is a recording's path without the extension of its audio file. The recording is the audio file's path in the
// corpus (`003/MGDB_003_v1.wav`), slash-separated, and it must have its extension: a name like `utt.take2` is a whole
// name, and stripping what follows its last dot would make `utt.take1` and `utt.take2` one recording.
func baseOf(recording string) (string, error) {
	ext := path.Ext(recording)
	base := strings.TrimSuffix(recording, ext)
	if ext == "" || base == "" || strings.HasSuffix(base, "/") {
		return "", fmt.Errorf("recording %q: give the audio file's path with its extension (003/name.wav)", recording)
	}
	return base, nil
}

// Key is the key of a recording's annotation of one variant. `recording` is the audio file's path in the corpus,
// with its extension (`003/MGDB_003_v1.wav`).
func Key(recording, variant string) (string, error) {
	if !variantPattern.MatchString(variant) {
		return "", fmt.Errorf("variant %q: letters, digits, _ and -, 1 to 64 of them", variant)
	}
	base, err := baseOf(recording)
	if err != nil {
		return "", err
	}
	return base + "." + variant + Suffix, nil
}

// Read is a stored document and the revision it is.
type Read struct {
	Doc  *Document
	Rev  int64
	Key  string
	Prov object.Provenance
}

// ErrOtherDocument says an update carried the id of a different document than the one stored at the key.
var ErrOtherDocument = errors.New("not the same document")

// Get reads the document at key. ErrNoDocument when there is none.
func (s *Store) Get(ctx context.Context, key string) (*Read, error) {
	o, err := s.svc.Get(ctx, key)
	if err != nil {
		if errors.Is(err, object.ErrNotFound) {
			return nil, fmt.Errorf("%w: %s", ErrNoDocument, key)
		}
		return nil, err
	}
	return s.read(o)
}

// Revision reads an earlier revision of the document at key (the history of `.xkl/history/`).
func (s *Store) Revision(ctx context.Context, key string, rev int64) (*Read, error) {
	o, err := s.svc.Revision(ctx, key, rev)
	if err != nil {
		return nil, err
	}
	return s.read(o)
}

func (s *Store) read(o object.Object) (*Read, error) {
	if o.Deleted {
		// a revision that records a deletion holds no document: it is not one to read, edit or restore from
		return nil, fmt.Errorf("%w: %s was deleted at revision %d", ErrNoDocument, o.Key, o.Provenance.Rev)
	}
	d, err := Parse(o.Doc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", o.Key, err)
	}
	return &Read{Doc: d, Rev: o.Provenance.Rev, Key: o.Key, Prov: o.Provenance}, nil
}

// Write stores d at key on top of revision base (0 to create). Ids are minted for what has none, the document is
// checked (Check), and the object service then checks it against the published schema, takes the revision and
// keeps the history. A stale base is an *object.ConflictError and nothing is written. d is not changed.
func (s *Store) Write(ctx context.Context, key string, d *Document, base int64, by object.Identity, client object.Client) (object.Result, error) {
	return s.write(ctx, key, d, base, by, client, "")
}

// Import stores a document made from another file (a TextGrid) as revision 1, and records in its provenance what it
// came from (`source`, the file's name). It refuses to replace a document that is there: an import is never an edit.
func (s *Store) Import(ctx context.Context, key string, d *Document, by object.Identity, client object.Client, source string) (object.Result, error) {
	if source == "" {
		return object.Result{}, errors.New("an import says what it came from")
	}
	return s.write(ctx, key, d, 0, by, client, source)
}

func (s *Store) write(ctx context.Context, key string, d *Document, base int64, by object.Identity, client object.Client, source string) (object.Result, error) {
	c := d.Clone()
	if base > 0 {
		// An update is the same document: its id is the stored one (W8: identity is stable). A page that built the
		// document afresh and left the id out is given it; one that sent another id is refused, not obeyed.
		head, err := s.Get(ctx, key)
		switch {
		case errors.Is(err, ErrNoDocument):
			// nothing to compare with: the service says what is wrong with the base
		case err != nil:
			return object.Result{}, err
		case c.ID == "":
			c.ID = head.Doc.ID
		case c.ID != head.Doc.ID:
			return object.Result{}, fmt.Errorf("%w: the document at %s has id %s, not %s", ErrOtherDocument, key, head.Doc.ID, c.ID)
		}
	}
	c.Mint(s.ids)
	c.Provenance = nil // the service's to write, not ours
	if err := c.Check(); err != nil {
		return object.Result{}, err
	}
	b, err := c.Marshal()
	if err != nil {
		return object.Result{}, err
	}
	return s.svc.Write(ctx, object.WriteRequest{Key: key, Doc: b, BaseRev: base, By: by, Client: client, Source: source})
}

// Variants lists the keys of a recording's annotation documents, sorted. `recording` is as for Key. It reads the one
// folder the recording is in (not the tree below it: a listing through the store would walk a whole corpus for a
// recording at its top), so the Store being over a folder is used here and nowhere else.
func (s *Store) Variants(ctx context.Context, recording string) ([]string, error) {
	base, err := baseOf(recording)
	if err != nil {
		return nil, err
	}
	if err := object.CheckPrefix(base); err != nil { // a legal key, and not the server's own area (.xkl)
		return nil, err
	}
	dir, name := path.Split(base)
	entries, err := os.ReadDir(filepath.Join(s.root, filepath.FromSlash(dir)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var keys []string
	for _, e := range entries {
		if e.Type().IsRegular() && IsVariantFile(name, e.Name()) {
			keys = append(keys, dir+e.Name())
		}
	}
	sort.Strings(keys)
	return keys, ctx.Err()
}

// History is the revisions kept of the document at key, newest first.
func (s *Store) History(ctx context.Context, key string, limit int) ([]object.RevisionInfo, error) {
	return s.svc.History(ctx, key, limit)
}

// IsVariantFile says whether a file name is an annotation document of the recording called `name` (no extension, no folder):
// `<name>.<variant>.annot.json`, with a variant that is a legal one. It is the one rule for what belongs to a recording, so
// `speaker.1.default.annot.json` is recording `speaker.1`'s and not `speaker`'s.
func IsVariantFile(name, file string) bool {
	rest, ok := strings.CutPrefix(file, name+".")
	if !ok {
		return false
	}
	v, ok := strings.CutSuffix(rest, Suffix)
	return ok && variantPattern.MatchString(v)
}
