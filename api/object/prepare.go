package object

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/speech-coder/xkl-workshop/api/canonical"
	"github.com/speech-coder/xkl-workshop/api/schemas"
)

// maxExpansion is how much larger than the document its canonical form may be.
// Indentation grows with depth, so a deeply nested document is made larger; this
// is the allowance. It also bounds how much of a stored object is ever read.
const maxExpansion = 4

// prepared is a document that has been through the whole pipeline short of the
// lock: canonical, valid, hashed.
type prepared struct {
	body     []byte // canonical, without provenance, ending in a newline
	schemaID string
	sha256   string
}

// Check is the dry run of a write: it reports every problem a write of doc at
// key would be refused for, and writes nothing. A nil error means a write of the
// same bytes would not be refused on its content (it can still conflict).
func (s *Service) Check(key string, doc []byte) error {
	if err := checkKey(key); err != nil {
		return err
	}
	_, err := s.prepare(key, doc, s.maxDoc)
	return err
}

// prepare is everything that needs no lock, and is most of the cost, so it runs
// before the lock is taken: a slow document must not hold up the object.
func (s *Service) prepare(key string, doc []byte, limit int) (*prepared, error) {
	if len(doc) > limit {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", ErrTooLarge, len(doc), limit)
	}
	// Canonical first, validated second (see the package comment). Omit drops a
	// client-sent provenance block: the server's is the only one that counts.
	body, err := canonical.Canonicalize(doc, canonical.Options{Omit: []string{ProvenanceKey}, MaxExpansion: maxExpansion})
	if err != nil {
		return nil, &InvalidError{Problems: s.explain(doc, err)}
	}
	schema, problems := s.reg.Validate(body)
	if len(problems) > 0 {
		return nil, &InvalidError{Problems: problems}
	}
	if s.allow != nil && !s.allow(key, schema.ID) {
		return nil, fmt.Errorf("%w: %s at %s", ErrSchemaNotAllowed, schema.ID, key)
	}
	sum := sha256.Sum256(body)
	return &prepared{body: body, schemaID: schema.ID, sha256: hex.EncodeToString(sum[:])}, nil
}

// explain says what is wrong with a document the canonicaliser refused. The
// validator already locates syntax errors, repeated keys, impossible numbers and
// excess nesting precisely, with a JSON Pointer, so its answer is preferred.
// The canonicaliser's own is the fallback, for what the validator lets through:
// text that is not valid Unicode, and output that would be too large.
func (s *Service) explain(doc []byte, cerr error) []schemas.Problem {
	if _, problems := s.reg.Validate(doc); len(problems) > 0 {
		return problems
	}
	p := schemas.Problem{Pointer: "", Message: cerr.Error()}
	switch {
	case errors.Is(cerr, canonical.ErrInvalidString):
		p.Code = schemas.CodeInvalidString
	case errors.Is(cerr, canonical.ErrTooLarge):
		p.Code = schemas.CodeTooLarge
	case errors.Is(cerr, canonical.ErrDuplicateKey):
		p.Code = schemas.CodeDuplicateKey
	case errors.Is(cerr, canonical.ErrTooDeep):
		p.Code = schemas.CodeTooDeep
	case errors.Is(cerr, canonical.ErrNumberRange):
		p.Code = schemas.CodeNumberOutOfRange
	case errors.Is(cerr, canonical.ErrNotObject):
		p.Code = schemas.CodeNotObject
	case errors.Is(cerr, canonical.ErrSyntax):
		p.Code = schemas.CodeNotJSON
	default:
		p.Code = schemas.CodeInternal
	}
	if len(p.Message) > 200 {
		p.Message = strings.ToValidUTF8(p.Message[:200], "")
	}
	return []schemas.Problem{p}
}
