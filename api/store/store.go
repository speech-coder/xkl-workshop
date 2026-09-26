// Package store is the flat namespace of objects every user file lives in.
//
// Design 04: the storage gateway is the one door to a user's files, in both
// deployments, and the store is what it opens onto. On the desktop that is a
// folder (Local, below); in the cloud it is an S3 bucket, a later
// implementation of the same interface. Everything above this package is
// identical in both.
//
// A store knows nothing about JSON, schemas, revisions or users. It holds
// bytes under keys. What an object IS, who may write it, and what it must
// satisfy are the gateway's concern, one layer up, and keeping them out of here
// is what lets a second implementation be only a second implementation.
package store

import (
	"context"
	"errors"
	"io"
	"time"
)

// Errors a caller can test for with errors.Is. Messages name the key, never a
// path on disk: the layout of a store is private to it.
var (
	// ErrNotFound: no object under that key.
	ErrNotFound = errors.New("no such object")

	// ErrInvalidKey: the key is not a legal key, or it would resolve outside
	// the store. The two are one error on purpose; a caller cannot usefully
	// tell them apart and an attacker should not be able to.
	ErrInvalidKey = errors.New("invalid key")

	// ErrConflict: the key is fine but cannot be written because of what is
	// already stored. No key may be a whole-segment prefix of another, so
	// "a/b" cannot be written while "a" is an object, nor "a" while objects
	// lie below it. An S3 bucket would allow both; a folder cannot, and the
	// desktop tree and the cloud tree are the same tree (W10, W39), so both
	// stores forbid it.
	ErrConflict = errors.New("conflicts with a stored object")
)

// ErrInvalidRange: the offset is past the end of the object, or negative.
var ErrInvalidRange = errors.New("invalid range")

// ErrUncertain: a Put was sent and what became of it is not known. A store held
// across a network can send the final request that publishes an object and then
// lose the answer (a timeout, a dropped connection), so that the object may or may
// not have been replaced, and asking again does not settle it. The store first
// looks to see; it returns this only when it could not tell. Anything that undoes
// work on a failed Put (a history entry, a reservation) must NOT undo it on this
// error, because the write may have happened: leaving it is what a crash leaves,
// and is repaired the same way. Local never returns it: a rename either happened or
// it did not.
var ErrUncertain = errors.New("outcome unknown")

// Info describes one object.
type Info struct {
	Key     string
	Size    int64
	ModTime time.Time

	// SHA256 is the lowercase hex digest of the content. It is set by Put,
	// which computes it while the bytes stream past, and is empty from Stat and
	// List: reading every object to hash it would turn a listing into a scan.
	// Whoever needs the digest of an existing object keeps it (the catalog,
	// design 04) or asks for the object.
	SHA256 string
}

// Store is a flat namespace of objects.
//
// Keys are slash-separated, relative, and made of ordinary segments; see
// ValidKey. A "directory" is only a shared prefix.
//
// Keys that differ only by letter case are different keys here, as in S3. A
// case-insensitive disk (macOS, Windows) would merge them; keeping them apart
// on such a disk is the concern of whoever syncs the two (design 05).
type Store interface {
	// Get opens an object. The caller closes the reader.
	Get(ctx context.Context, key string) (io.ReadCloser, Info, error)

	// GetRange opens length bytes of an object starting at offset; a negative
	// length means to the end. The Info is the whole object's, so a caller can
	// answer a Range request without a second lookup. An offset past the end is
	// ErrInvalidRange; an offset at the end gives an empty reader. A store that
	// holds objects in a bucket asks the bucket for just those bytes.
	GetRange(ctx context.Context, key string, offset, length int64) (io.ReadCloser, Info, error)

	// Stat reports an object without reading it.
	Stat(ctx context.Context, key string) (Info, error)

	// Put stores r under key, replacing any object already there, and returns
	// what it stored with its SHA256 set. It reports ErrConflict if the key is
	// a prefix of a stored object or lies below one.
	//
	// It is atomic: a reader sees the old object or the new one, never part of
	// either, and a failure part-way (the reader errors, the context ends, the
	// process dies) leaves the old object untouched.
	//
	// It streams. r is never read into memory whole, because a waveform is
	// large and this is the path it takes.
	Put(ctx context.Context, key string, r io.Reader) (Info, error)

	// Delete removes an object, or reports ErrNotFound. It does not remove a
	// prefix. A folder left empty by it is removed too, so a stored object
	// never leaves behind a name that blocks a legal key.
	Delete(ctx context.Context, key string) error

	// List returns every object at or below prefix, sorted by key. An empty
	// prefix lists everything. The prefix is a whole-segment prefix:
	// "corpora/a" matches "corpora/a/x" and not "corpora/ab/x".
	List(ctx context.Context, prefix string) ([]Info, error)
}
