// Package object is the gateway's object service: the layer that turns "store
// these bytes under this key" into "save this document, as this person, on top
// of the revision they were looking at".
//
// Design 04. It owns what makes an object more than a file: the server-set
// provenance block, a revision number that only moves forward, a kept history,
// soft delete, restore, and one writer at a time per object. It knows no HTTP
// (the routes are the next slice) and no annotation concepts (the schema
// registry says what is valid).
//
// The order of a write, and why:
//
//  1. The document is canonicalised, and only then validated. Validation must
//     judge the bytes that will be stored, not the bytes that were sent:
//     canonicalisation refuses things the validator accepts (a lone surrogate
//     escape), and the other order would store a document its own validator
//     had never seen.
//  2. Under the object's lock the base revision is compared with the current
//     one, the provenance is built, and the new revision is written to history
//     first and to the head second. A crash between the two leaves history one
//     ahead, which the next access heals from history.
package object

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/speech-coder/xkl-workshop/api/schemas"
)

// Errors a caller can test for with errors.Is.
var (
	// ErrInvalid: the document is not acceptable. The error is an *InvalidError
	// carrying every problem found.
	ErrInvalid = errors.New("invalid document")

	// ErrTooLarge: the document is over the size limit. Checked before it is
	// parsed, so a huge body costs nothing but the bytes already received.
	ErrTooLarge = errors.New("document too large")

	// ErrConflict: the revision the caller based its change on is not the
	// current one. The error is a *ConflictError naming the current one.
	ErrConflict = errors.New("revision conflict")

	// ErrNotFound: no such object, or no such revision of it.
	ErrNotFound = errors.New("no such object")

	// ErrDeleted: the object was deleted. It also satisfies ErrNotFound, so a
	// caller that does not care why can test only that.
	ErrDeleted = errors.New("object was deleted")

	// ErrNotRestorable: the revision named is a deletion marker, which holds no
	// content to bring back.
	ErrNotRestorable = errors.New("revision holds no content")

	// ErrSchemaNotAllowed: the document names a schema that may not be written
	// at this key (a workspace cannot be saved into a corpus).
	ErrSchemaNotAllowed = errors.New("schema not allowed here")

	// ErrReservedKey: the key names the server's own area. A client can never
	// address history by key; it asks for a revision of an object.
	ErrReservedKey = errors.New("key is reserved")

	// ErrBadRequest: an argument was wrong in a way that is the caller's code,
	// not the user's document: an empty user id, a negative revision.
	ErrBadRequest = errors.New("bad request")

	// ErrCorrupt: what is stored is not what this service writes. Someone edited
	// the tree by hand, or a bug. It is reported, never papered over.
	ErrCorrupt = errors.New("stored object is damaged")
)

// InvalidError carries the problems found in a document.
type InvalidError struct{ Problems []schemas.Problem }

func (e *InvalidError) Error() string {
	if len(e.Problems) == 0 {
		return ErrInvalid.Error()
	}
	p := e.Problems[0]
	more := ""
	if n := len(e.Problems) - 1; n > 0 {
		more = fmt.Sprintf(" (and %d more)", n)
	}
	return fmt.Sprintf("%s: %s: %s%s", ErrInvalid, p.Pointer, p.Message, more)
}

func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

// ConflictError says which revision is current, so a client can fetch it and
// merge, or ask again.
type ConflictError struct {
	Current int64 // the current revision; 0 if the object never existed
	Deleted bool  // the current revision is a deletion
}

func (e *ConflictError) Error() string {
	state := ""
	if e.Deleted {
		state = " (deleted)"
	}
	return fmt.Sprintf("%s: the current revision is %d%s", ErrConflict, e.Current, state)
}

func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

// Identity is who is saving, taken from the verified identity header and never
// from the request body.
type Identity struct {
	UserID   string // required
	DeviceID string // optional
}

// Client names the program that sent the change. It is informational only.
type Client struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Provenance is the block the server writes into every stored document, under
// the reserved key "_provenance". The schemas allow it and the service
// overwrites it on every save; whatever a client sends in its place is dropped.
type Provenance struct {
	SavedBy       string  `json:"saved_by"`
	SavedAt       string  `json:"saved_at"`
	Rev           int64   `json:"rev"`
	BaseRev       int64   `json:"base_rev"`
	ContentSHA256 string  `json:"content_sha256"`
	DeviceID      string  `json:"device_id,omitempty"`
	Client        *Client `json:"client,omitempty"`
	Source        string  `json:"source,omitempty"`
}

// The reserved names. ReservedDir holds the server's own data beside the
// objects it belongs to.
const (
	ProvenanceKey = "_provenance"
	ReservedDir   = ".xkl"

	// TombstoneSchema is the schema id of a deletion marker in history. It is
	// not in the registry: markers are written by this service and never
	// validated or served as documents.
	TombstoneSchema = "xkl.tombstone/1"

	maxRev = 1<<53 - 1 // the largest integer every reader holds exactly
)

// Field limits for identity, client and source text. They are bounds, not
// formats: the schemas only ask for non-empty strings.
const (
	maxIDBytes     = 256
	maxClientBytes = 128
	maxSourceBytes = 1024
)

func checkText(name, s string, max int, required bool) error {
	switch {
	case s == "" && required:
		return fmt.Errorf("%w: %s is required", ErrBadRequest, name)
	case len(s) > max:
		return fmt.Errorf("%w: %s is longer than %d bytes", ErrBadRequest, name, max)
	case !utf8.ValidString(s):
		return fmt.Errorf("%w: %s is not valid UTF-8", ErrBadRequest, name)
	case strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return fmt.Errorf("%w: %s holds a control character", ErrBadRequest, name)
	}
	return nil
}

func (i Identity) check() error {
	if err := checkText("user id", i.UserID, maxIDBytes, true); err != nil {
		return err
	}
	return checkText("device id", i.DeviceID, maxIDBytes, false)
}

func (c Client) check() error {
	if (c.Name == "") != (c.Version == "") {
		return fmt.Errorf("%w: client name and version go together", ErrBadRequest)
	}
	if err := checkText("client name", c.Name, maxClientBytes, false); err != nil {
		return err
	}
	return checkText("client version", c.Version, maxClientBytes, false)
}

func stamp(t time.Time) string { return t.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z") }
