// Package change is what the services that write to the store tell whoever
// keeps a record of it.
//
// The object and blob services change the store; the catalog (design 04)
// records what they changed. They meet here, in a type neither owns, so that
// neither has to import the other: the services depend on this interface, the
// catalog implements it, and a test can implement it with a slice.
package change

import (
	"context"
	"time"
)

// Kind says which service wrote it.
type Kind string

const (
	Object Kind = "object" // a JSON document, with revisions and history
	Blob   Kind = "blob"   // a recording
)

// Event is one change to one name.
type Event struct {
	Key  string
	Kind Kind

	// Rev is the revision, for an object; 0 for a blob.
	Rev int64

	// SHA256 is the lower-case hex digest of the content: of the canonical
	// document without its provenance for an object, of the file for a blob.
	// Empty when not known.
	SHA256 string

	// Size is the bytes the name now holds: the head's size for an object, the
	// file's for a blob; 0 for a deletion.
	Size int64

	Modified time.Time

	// Deleted: the name no longer holds content. For an object the history
	// still does.
	Deleted bool

	// HistoryBytes is what this change added to the user's storage outside the
	// name itself: the history entry an object write or delete made. It is how
	// the total a user holds, history included, is kept without listing the
	// store.
	HistoryBytes int64

	// HistoryRev is the revision whose history entry those bytes are. The
	// catalog counts a history entry once: if it has already counted that
	// revision (a scan found the file, or this event was reported before), the
	// bytes are not added again. That is what lets a healed head be reported both
	// in the process that crashed and in one that restarted.
	HistoryRev int64
}

// Recorder is told about each change after it has been made. It must not fail
// the change: the catalog is derived from the store and can be rebuilt from it,
// so a Recorder that cannot record notes that it is behind and lets
// reconciliation close the gap. It is called with the name's lock held, so
// changes to one name arrive in the order they were made.
type Recorder interface {
	Record(ctx context.Context, e Event)
}

// Missable is a Recorder that can be told a change happened which it was not
// told of, and cannot be: a history entry left behind that nothing accounts for.
// The services call Missed in that case, so the catalog knows it is behind and
// reconciles instead of waiting to be asked.
type Missable interface {
	Missed()
}
