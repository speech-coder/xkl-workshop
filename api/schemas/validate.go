package schemas

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// refuseLoader is the compiler's only way to fetch a schema it was not given,
// and it fetches nothing. A schema is data the operator publishes, and a
// "$ref" in one must never become a request this server makes on someone's
// behalf: that is server-side request forgery with a JSON Schema as the lever.
type refuseLoader struct{}

func (refuseLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("remote schemas are not loaded (asked for %s)", url)
}

// compile builds the validator for one schema. Draft 2020-12; format and
// content keywords are annotations, not assertions, which is the default for
// that draft and what the TypeScript side is tested against: Zod writes a
// "pattern" beside every "format" it cares about, so the pattern decides.
func compile(s Schema) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(s.JSON))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(refuseLoader{})
	if err := c.AddResource(s.URI, doc); err != nil {
		return nil, err
	}
	return c.Compile(s.URI)
}

// Validate checks a document against the schema it names, and says everything
// that is wrong with it. An empty result means the document is valid.
//
// It returns the schema the document resolved to, or the zero Schema if it
// named none that exists. It does not stop at the first problem: a client
// fixing a document should see all of them at once.
//
// Validation is of STRUCTURE only. Rules that relate two fields (an interval
// starts before it ends, a child lies inside its parent) are not expressible in
// JSON Schema and run in the client (design 07). The gateway enforces what the
// schema says, and nothing else.
//
// The reserved "_provenance" block is the schema's to allow and the gateway's
// to strip before calling this (design 04); a stored document carries it, so
// it validates when read back.
func (r *Registry) Validate(doc []byte) (Schema, []Problem) {
	schema, err := r.Resolve(doc)
	if err != nil {
		return Schema{}, []Problem{resolveProblem(err)}
	}

	problems, refuse := scan(doc)
	if refuse {
		// A number the validator could not parse in reasonable time, or
		// nesting past what readers handle, is not passed on to the schema:
		// the problem is already the answer, and validating would be the very
		// work being refused.
		return schema, tidy(problems)
	}

	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		// Resolve has read the whole document, so this is not expected.
		return schema, tidy(append(problems, Problem{Code: CodeNotJSON, Message: err.Error()}))
	}
	compiled := r.compiled[schema.ID]
	if verr := compiled.Validate(instance); verr != nil {
		if ve, ok := errors.AsType[*jsonschema.ValidationError](verr); ok {
			problems = append(problems, violations(ve, message.NewPrinter(language.English))...)
		} else {
			problems = append(problems, Problem{Code: CodeInternal, Message: verr.Error()})
		}
	}
	return schema, tidy(problems)
}

// resolveProblem turns why a document names no usable schema into a Problem.
func resolveProblem(err error) Problem {
	switch {
	case errors.Is(err, ErrNotJSON):
		return Problem{Code: CodeNotJSON, Message: err.Error()}
	case errors.Is(err, ErrNotAnObject):
		return Problem{Code: CodeNotObject, Message: err.Error()}
	case errors.Is(err, ErrNoSchema):
		return Problem{Pointer: "/schema", Code: CodeNoSchema, Message: err.Error()}
	case errors.Is(err, ErrBadSchemaField):
		return Problem{Pointer: "/schema", Code: CodeBadSchemaField, Message: err.Error()}
	case errors.Is(err, ErrDuplicateSchema):
		return Problem{Pointer: "/schema", Code: CodeDuplicateSchema, Message: err.Error()}
	case errors.Is(err, ErrAmbiguousSchema):
		return Problem{Pointer: "/schema", Code: CodeAmbiguousSchema, Message: err.Error()}
	case errors.Is(err, ErrUnknownSchema):
		return Problem{Pointer: "/schema", Code: CodeUnknownSchema, Message: err.Error()}
	}
	return Problem{Code: CodeInternal, Message: err.Error()}
}

// violations flattens the validator's error tree into the places a document is
// wrong.
//
// The tree is not a list of places. A union (oneOf, anyOf) has one cause per
// branch, and a document written for one branch naturally breaks the others in
// many ways: a rule of one kind lacks the fields of the other two and has the
// third's unknown. Listing all of them reports fields that are fine. Only the
// CLOSEST branch, the one with the fewest problems, is the one the document
// was trying to be, so only its problems are kept. Wrappers (Group, Schema,
// Reference, allOf) say nothing of their own and are looked through. A missing
// or unknown key is reported on its parent by the library; it becomes the key's
// own location.
func violations(e *jsonschema.ValidationError, p *message.Printer) []Problem {
	switch k := e.ErrorKind.(type) {
	case *kind.OneOf, *kind.AnyOf:
		if len(e.Causes) == 0 {
			// oneOf matched MORE than one branch: there are no failing
			// branches to descend into, and the union itself is the problem.
			return []Problem{leaf(e, p)}
		}
		branches := make([][]Problem, len(e.Causes))
		for i, c := range e.Causes {
			branches[i] = violations(c, p)
		}
		return closest(branches)
	case *kind.Schema, *kind.Group, *kind.Reference, *kind.AllOf:
		var out []Problem
		for _, c := range e.Causes {
			out = append(out, violations(c, p)...)
		}
		if len(out) == 0 { // a wrapper with nothing under it: report it
			return []Problem{leaf(e, p)}
		}
		return out
	case *kind.Required:
		var out []Problem
		for _, name := range k.Missing {
			out = append(out, Problem{
				Pointer: pointer(append(append([]string{}, e.InstanceLocation...), name)...),
				Code:    "required",
				Message: fmt.Sprintf("missing property %q", clip(name, maxKeyInMessage)),
			})
		}
		return out
	case *kind.AdditionalProperties:
		var out []Problem
		for _, name := range k.Properties {
			out = append(out, Problem{
				Pointer: pointer(append(append([]string{}, e.InstanceLocation...), name)...),
				Code:    "additionalProperties",
				Message: fmt.Sprintf("property %q is not allowed", clip(name, maxKeyInMessage)),
			})
		}
		return out
	}
	return []Problem{leaf(e, p)}
}

// leaf is a Problem for an error that is itself the place.
func leaf(e *jsonschema.ValidationError, p *message.Printer) Problem {
	return Problem{
		Pointer: pointer(e.InstanceLocation...),
		Code:    codeOf(e.ErrorKind),
		Message: clip(strings.TrimSpace(e.ErrorKind.LocalizedString(p)), maxMessage),
	}
}

// codeOf names the JSON Schema keyword that failed. The library's keyword path
// starts with the keyword and may go on to what it applies to
// ([dependentRequired a]), so it is the FIRST element. Two kinds have no path:
// "not", and a false schema, which is what a location the schema forbids
// outright reports (an unevaluated property, a "false" subschema).
func codeOf(k jsonschema.ErrorKind) string {
	switch k.(type) {
	case *kind.Not:
		return "not"
	case *kind.FalseSchema:
		return "false"
	}
	if path := k.KeywordPath(); len(path) > 0 {
		return path[0]
	}
	return "schema"
}

// closest returns the branch with the fewest problems, or all of those that tie.
func closest(branches [][]Problem) []Problem {
	fewest := -1
	for _, b := range branches {
		if fewest < 0 || len(b) < fewest {
			fewest = len(b)
		}
	}
	var out []Problem
	for _, b := range branches {
		if len(b) == fewest {
			out = append(out, b...)
		}
	}
	return out
}
