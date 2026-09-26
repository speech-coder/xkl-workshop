// Package blob stores recordings: large opaque files that are streamed in and
// out, hashed on the way, size-limited and type-checked, and never parsed.
//
// Design 04. The object service holds JSON documents with a schema, a revision
// and a history. A recording has none of those: it is written once, read many
// times (with byte ranges, so a browser can seek), and replaced by deleting it
// and writing another. Keeping the two apart is what lets each be simple, and
// the names keep them apart: an object is *.json, a blob is one of the types
// below, and neither route will touch the other's names.
package blob

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/change"
	"github.com/speech-coder/xkl-workshop/api/internal/keylock"
	"github.com/speech-coder/xkl-workshop/api/object"
	"github.com/speech-coder/xkl-workshop/api/store"
)

var (
	// ErrTooLarge: the file is over the size limit. The upload is cut off as it
	// crosses the limit, not read to the end and then refused.
	ErrTooLarge = errors.New("file too large")

	// ErrType: the name's extension is not one that is stored here, or the
	// content does not begin like that type of file.
	ErrType = errors.New("file type not allowed")

	// ErrExists: something is already stored under that name. Blobs are written
	// once; replacing one means deleting it first, so that a recording an
	// annotation was made on cannot change under it.
	ErrExists = errors.New("already exists")

	// ErrBusy: another upload or delete of the same name is in progress.
	ErrBusy = errors.New("another change to this file is in progress")

	// ErrChanged: the file was replaced while it was being read.
	ErrChanged = errors.New("file changed while being read")
)

// Type is a kind of file that may be stored.
type Type struct {
	// ContentType is what the file is served as.
	ContentType string

	// HeadLen bytes from the start of the file are given to Check before
	// anything is stored. A file shorter than that is refused.
	HeadLen int
	Check   func(head []byte) bool
}

// WAV is a RIFF (or, past 4 GiB, RF64) container holding WAVE data. This
// checks that a file begins like one, not that it is well-formed: the DSP
// service owns what a waveform container is.
var WAV = Type{
	ContentType: "audio/wav",
	HeadLen:     12,
	Check: func(h []byte) bool {
		return (bytes.Equal(h[:4], []byte("RIFF")) || bytes.Equal(h[:4], []byte("RF64"))) && bytes.Equal(h[8:12], []byte("WAVE"))
	},
}

// Options configure a Service. The zero value is usable.
type Options struct {
	// MaxBytes is the largest file accepted. Default 512 MiB.
	MaxBytes int64

	// Types maps a lower-case extension, with its dot, to the type stored under
	// it. Default: just ".wav". ".json" is never allowed: it is the object
	// service's name.
	Types map[string]Type

	// ReadChunk is how much of a file one read of the store asks for. Default
	// 4 MiB. A download is a series of such windows, not one open-ended read,
	// so a client that stops early (a player that seeks, a browser that hangs
	// up) costs the store one window and not the rest of a large file, and the
	// file is checked again at every window.
	ReadChunk int64

	// Recorder is told of every file stored or removed, with the name's lock
	// held. Nil records nothing.
	Recorder change.Recorder

	// Quota, if set, is asked as an upload streams in, so one that will not fit
	// is stopped when it crosses the line. A deletion is never refused.
	Quota change.Quota
}

// Service stores blobs in a Store.
type Service struct {
	st    store.Store
	max   int64
	types map[string]Type
	chunk int64
	locks *keylock.Lock
	rec   change.Recorder
	quota change.Quota
}

// DefaultReadChunk is the default size of one read of the store.
const DefaultReadChunk = 4 << 20

// DefaultMaxBytes is the default limit on one file.
const DefaultMaxBytes = 512 << 20

// New returns a Service over st. It panics if Types holds ".json".
func New(st store.Store, o Options) *Service {
	s := &Service{st: st, max: o.MaxBytes, types: o.Types, locks: keylock.New(), rec: o.Recorder, quota: o.Quota}
	if s.max <= 0 {
		s.max = DefaultMaxBytes
	}
	s.chunk = o.ReadChunk
	if s.chunk <= 0 {
		s.chunk = DefaultReadChunk
	}
	if s.types == nil {
		s.types = map[string]Type{".wav": WAV}
	}
	for ext := range s.types {
		if strings.EqualFold(ext, ".json") {
			panic("blob: .json belongs to the object service")
		}
	}
	return s
}

// MaxBytes is the largest file Put accepts. The HTTP layer applies it to the
// request before reading the body.
func (s *Service) MaxBytes() int64 { return s.max }

// typeOf checks a name and returns what is stored under it.
func (s *Service) typeOf(key string) (Type, error) {
	if err := store.ValidKey(key); err != nil {
		return Type{}, err
	}
	if object.InReservedArea(key) {
		return Type{}, fmt.Errorf("%w: %q holds %q", object.ErrReservedKey, key, object.ReservedDir)
	}
	name := path.Base(key)
	ext := strings.ToLower(path.Ext(name))
	t, ok := s.types[ext]
	if !ok || ext == name {
		return Type{}, fmt.Errorf("%w: %q", ErrType, ext)
	}
	return t, nil
}

// Put stores r under key and returns what it stored, with its SHA-256 computed
// as the bytes went by. Nothing is stored unless the whole file arrives, is
// within the limit, and begins like its type; the name is never half-written.
func (s *Service) Put(ctx context.Context, key string, r io.Reader) (store.Info, error) {
	return s.PutSized(ctx, key, r, -1)
}

// PutSized is Put for a caller that knows how many bytes are coming (an HTTP
// request's Content-Length): the user's quota is reserved for all of them before
// the first is read, so a file that will not fit is refused at once and two that
// together will not fit are decided first come first served, instead of each
// holding a part of the room and starving the other. size is -1 if not known, and
// then the reservation grows with the bytes as they arrive.
func (s *Service) PutSized(ctx context.Context, key string, r io.Reader, size int64) (store.Info, error) {
	t, err := s.typeOf(key)
	if err != nil {
		return store.Info{}, err
	}
	release, ok := s.locks.TryLock(lockKey(key))
	if !ok {
		return store.Info{}, fmt.Errorf("%w: %s", ErrBusy, key)
	}
	defer release()

	if _, err := s.st.Stat(ctx, key); err == nil {
		return store.Info{}, fmt.Errorf("%w: %s", ErrExists, key)
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Info{}, err
	}

	// Held until the upload is recorded: the deferred Release runs after it.
	var res change.Reservation
	var credit int64
	if s.quota != nil {
		res = s.quota.Begin(key)
		defer res.Release()
		if size > 0 {
			if size > s.max {
				return store.Info{}, fmt.Errorf("%w: %d bytes, the limit is %d", ErrTooLarge, size, s.max)
			}
			if err := res.Add(size); err != nil {
				return store.Info{}, err
			}
			credit = size
		}
	}

	// Look at the start before anything is written.
	head := make([]byte, t.HeadLen)
	if _, err := io.ReadFull(r, head); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return store.Info{}, fmt.Errorf("%w: too short to be a %s file", ErrType, t.ContentType)
		}
		return store.Info{}, err
	}
	if !t.Check(head) {
		return store.Info{}, fmt.Errorf("%w: does not begin like a %s file", ErrType, t.ContentType)
	}
	body := &capped{r: io.MultiReader(bytes.NewReader(head), r), left: s.max, res: res, credit: credit}
	info, err := s.st.Put(ctx, key, body)
	if err != nil {
		if errors.Is(err, store.ErrUncertain) {
			// The store could not tell whether the recording was stored. It may have
			// been, and nothing is recorded for it, so the catalog is told it is behind.
			// The uploader is told the outcome is unknown; a retry with If-None-Match
			// then learns the truth (412 if it is there).
			if m, ok := s.rec.(change.Missable); ok {
				m.Missed()
			}
		}
		return store.Info{}, err
	}
	s.record(ctx, change.Event{Key: key, Kind: change.Blob, SHA256: info.SHA256, Size: info.Size, Modified: info.ModTime})
	return info, nil
}

func (s *Service) record(ctx context.Context, e change.Event) {
	if s.rec != nil {
		s.rec.Record(context.WithoutCancel(ctx), e)
	}
}

// lockKey names the lock for a key. Folded, because on a case-insensitive disk
// (the Windows and macOS desktop) "A.wav" and "a.wav" are one file and must not
// be written at the same time. Over-serialising two distinct names on a
// case-sensitive store costs nothing.
func lockKey(key string) string { return strings.ToLower(key) }

// capped fails with ErrTooLarge as soon as more than left bytes have been read,
// and with the quota's error as soon as the user's reservation will not stretch.
type capped struct {
	r      io.Reader
	left   int64
	res    change.Reservation
	credit int64 // reserved up front for bytes not yet arrived
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, ErrTooLarge
	}
	// One more than allowed is enough to know. (Not left+1 when left is the
	// largest int64: that overflows.)
	if int64(len(p))-1 > c.left {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return 0, ErrTooLarge
	}
	// Reserve exactly what arrived, as it arrives. Reserving ahead (a step at a
	// time) would hold bytes that have not come, and refuse a second upload from
	// the same user that fits beside this one; the lookup per read is nothing
	// beside the read.
	if c.res != nil && n > 0 {
		if used := min(c.credit, int64(n)); used > 0 {
			c.credit -= used // already reserved
			n2 := int64(n) - used
			if n2 == 0 {
				return n, err
			}
			if rerr := c.res.Add(n2); rerr != nil {
				return 0, rerr
			}
			return n, err
		}
		if rerr := c.res.Add(int64(n)); rerr != nil {
			return 0, rerr
		}
	}
	return n, err
}

// Delete removes a blob. It is not soft: a recording has no history.
func (s *Service) Delete(ctx context.Context, key string) error {
	if _, err := s.typeOf(key); err != nil {
		return err
	}
	release, ok := s.locks.TryLock(lockKey(key))
	if !ok {
		return fmt.Errorf("%w: %s", ErrBusy, key)
	}
	defer release()
	if err := s.st.Delete(ctx, key); err != nil {
		return err
	}
	s.record(ctx, change.Event{Key: key, Kind: change.Blob, Deleted: true, Modified: time.Now()})
	return nil
}

// File is an open blob. It is an io.ReadSeekCloser whose reads are range
// requests on the store, so seeking costs nothing and reading from the middle
// reads only from the middle.
type File struct {
	ctx  context.Context
	st   store.Store
	info store.Info
	typ  Type
	pos  int64
	rc   io.ReadCloser
	left int64 // bytes still to come from rc, the current window
	win  int64
}

// Open returns a blob for reading.
func (s *Service) Open(ctx context.Context, key string) (*File, error) {
	t, err := s.typeOf(key)
	if err != nil {
		return nil, err
	}
	info, err := s.st.Stat(ctx, key)
	if err != nil {
		return nil, err
	}
	return &File{ctx: ctx, st: s.st, info: info, typ: t, win: s.chunk}, nil
}

// Info describes the blob as it was when opened.
func (f *File) Info() store.Info { return f.info }

// ContentType is what the file is served as.
func (f *File) ContentType() string { return f.typ.ContentType }

// Read reads from the current window of the file, opening the next one when the
// last is used up. Each window is a bounded read of the store and is checked
// against the file as it was opened, so a file replaced part-way is noticed at
// the next window instead of being read on from an old copy.
func (f *File) Read(p []byte) (int, error) {
	if f.pos >= f.info.Size {
		return 0, io.EOF
	}
	if f.rc == nil {
		n := min(f.win, f.info.Size-f.pos)
		rc, got, err := f.st.GetRange(f.ctx, f.info.Key, f.pos, n)
		if err != nil {
			return 0, err
		}
		if got.Size != f.info.Size || !got.ModTime.Equal(f.info.ModTime) {
			_ = rc.Close()
			return 0, fmt.Errorf("%w: %s", ErrChanged, f.info.Key)
		}
		f.rc, f.left = rc, n
	}
	if int64(len(p)) > f.left {
		p = p[:f.left]
	}
	n, err := f.rc.Read(p)
	f.pos += int64(n)
	f.left -= int64(n)
	if f.left == 0 {
		_ = f.rc.Close()
		f.rc = nil
		if err == io.EOF {
			err = nil // the window ended where it should; the file may go on
		}
	} else if err == io.EOF {
		// The store ran out before the window did: the file is shorter than it was.
		_ = f.rc.Close()
		f.rc = nil
		if n == 0 {
			return 0, fmt.Errorf("%w: %s is shorter than when it was opened", ErrChanged, f.info.Key)
		}
		err = nil
	}
	return n, err
}

// Seek moves the read position. It does no I/O: the next Read opens the store
// at the new place.
func (f *File) Seek(offset int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = f.pos
	case io.SeekEnd:
		base = f.info.Size
	default:
		return 0, fmt.Errorf("blob: bad whence %d", whence)
	}
	next := base + offset
	if next < 0 {
		return 0, fmt.Errorf("blob: seek to %d before the start", next)
	}
	if next != f.pos && f.rc != nil {
		_ = f.rc.Close()
		f.rc = nil
	}
	f.pos = next
	return next, nil
}

// Close releases the open stream, if any.
func (f *File) Close() error {
	if f.rc != nil {
		err := f.rc.Close()
		f.rc = nil
		return err
	}
	return nil
}
