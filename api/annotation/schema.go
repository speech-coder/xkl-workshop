package annotation

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Version is the schema format this code reads. A file says which it is written for, so the format can
// change without an old file being misread.
const Version = 1

// FormatName is what a file calls its format in xkl-schemas (specs/annotation-schema-file.md). The number 1, which this
// tool wrote before the format had a name, is read as the same thing.
const FormatName = "xkl.annotation-schema-file/1"

// Format is the `schema` key: the format a file is written for, as the number 1 or as FormatName.
type Format int

// UnmarshalYAML reads either spelling. Anything else is an error that says what it is looking at.
func (f *Format) UnmarshalYAML(n *yaml.Node) error {
	switch {
	case n.Kind == yaml.ScalarNode && n.Tag == "!!int":
		var v int
		if err := n.Decode(&v); err != nil {
			return err
		}
		*f = Format(v)
		return nil
	case n.Kind == yaml.ScalarNode && n.Tag == "!!str" && n.Value == FormatName:
		*f = Version
		return nil
	}
	return fmt.Errorf("line %d: schema is not %q or the number %d", n.Line, FormatName, Version)
}

// The two ways a check of the schema can be held to: said, or asked about before saving.
const (
	Advice   = "advice"
	Enforced = "enforced"
)

// Limits that keep a typo from becoming a behaviour: a tolerance of 5 s would link every boundary.
const (
	MaxSameInstantMs = 50
	MaxMinInterval   = 1 << 20
)

// Schema is one file. A scalar left out of the file is nil and changes nothing when layered; a list that
// is present, even empty, replaces the one below it.
type Schema struct {
	Version Format `yaml:"schema"`
	// ID and Revision identify the schema and its version, so an annotation can say which it was made under.
	ID       *string `yaml:"id"`
	Revision *int    `yaml:"revision"`
	Name     string  `yaml:"name"`
	// Description is what a person reads; ShortName is the variant an annotation made from this schema is given;
	// ExportTag names a TextGrid export that follows a corpus's own file naming.
	Description string `yaml:"description"`
	ShortName   string `yaml:"short_name"`
	ExportTag   string `yaml:"export_tag"`
	// Lanes are the lanes an annotation of this kind may have, in the order they are shown.
	Lanes []SchemaLane `yaml:"lanes"`

	SameInstantMs    *float64 `yaml:"same_instant_ms"`
	MinIntervalSamps *int     `yaml:"min_interval_samples"`
	OverflowLanes    *string  `yaml:"overflow_lanes"`
	// NestingCheck says how a place where nested lanes disagree is treated: Advice (the default) lists it, and Enforced
	// asks before a file with one is saved. Neither moves anything: boundaries are linked by W58 as before.
	NestingCheck *string `yaml:"nesting_check"`

	Infer    *Infer     `yaml:"infer"`
	Nests    []Nest     `yaml:"nests"`
	Siblings [][]string `yaml:"siblings"`
	Contain  []Contain  `yaml:"contain"`
	// EmptyMeans says what an empty interval is called in a lane: the word the page shows for it ("silence",
	// "pause"), where the lane says nothing, "unlabeled".
	EmptyMeans []EmptyMean `yaml:"empty_means"`
}

// SchemaLane is one lane an annotation may have. Kind is KindInterval or KindPoint.
type SchemaLane struct {
	Name        string `yaml:"name"`
	Kind        string `yaml:"kind"`
	Role        string `yaml:"role"`
	Modifies    string `yaml:"modifies"`
	Description string `yaml:"description"`
}

// The kinds of lane, as the annotation document names them.
const (
	KindInterval = "interval"
	KindPoint    = "point"
)

// EmptyMean names what an empty interval is in the lanes that Lane matches (a lane pattern, as in Nests).
type EmptyMean struct {
	Lane  string `yaml:"lane"`
	Means string `yaml:"means"`
}

// MaxMeansLen bounds the word: it is written inside a lane's box.
const MaxMeansLen = 24

// Infer says how a nesting nobody declared is found.
type Infer struct {
	Nesting  *bool    `yaml:"nesting"`
	MinShare *float64 `yaml:"min_share"`
}

// Nest declares that every boundary of Child's intervals that is also one of Parent's is the same boundary.
type Nest struct {
	Parent string `yaml:"parent"`
	Child  string `yaml:"child"`
}

// Contain declares that what is in the Child lane (a point, or an interval) lies inside an interval of the Parent
// lane: every landmark inside a phone, every phone inside a word. It is separate from tolerance (same_instant_ms
// says when two boundaries are one instant; this says what must be inside what) and from Nests (which says which
// boundaries are the same boundary).
//
// Child and Parent are lane patterns, as in Nests. Slack widens the parent by that many ms either side (0: a point
// on the parent's edge is inside it, and no more). ChildLabel and ParentLabel are given together or not at all:
// ChildLabel is a regular expression run on the child's label, and an item it does not match is not covered by
// the rule; ParentLabel is the label the parent interval must have, with $1..$9 replaced by what the groups of
// ChildLabel captured. So {child_label: '^(.+)_onset$', parent_label: '$1'} says a "p_onset" lies in a "p" interval.
type Contain struct {
	Child       string   `yaml:"child"`
	Parent      string   `yaml:"parent"`
	SlackMs     *float64 `yaml:"slack_ms"`
	ChildLabel  *string  `yaml:"child_label"`
	ParentLabel *string  `yaml:"parent_label"`
}

// Error says which file and which key was wrong, so the person who wrote it can find it.
type Error struct {
	Source string
	Key    string
	Err    error
}

func (e *Error) Error() string {
	if e.Key == "" {
		return fmt.Sprintf("%s: %v", e.Source, e.Err)
	}
	return fmt.Sprintf("%s: %s: %v", e.Source, e.Key, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// Parse reads one schema file. An unknown key is an error, not ignored: a misspelt `same_instant_ms`
// that fell back to the default would be a wrong edit with nothing to say so. yaml's own errors carry
// the line.
func Parse(data []byte, source string) (*Schema, error) {
	// First pass: the document as a tree, to find what a struct cannot show: a second document, and
	// a key given as null (which decodes the same as a key left out, and must not).
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &Error{Source: source, Err: errors.New("the file is empty; it needs at least `schema: 1`")}
		}
		return nil, &Error{Source: source, Err: err}
	}
	var second yaml.Node
	switch err := dec.Decode(&second); {
	case errors.Is(err, io.EOF):
	case err != nil:
		return nil, &Error{Source: source, Err: err}
	default:
		line := second.Line
		if len(second.Content) > 0 {
			line = second.Content[0].Line
		}
		return nil, &Error{Source: source, Err: fmt.Errorf("line %d: more than one YAML document; a schema file is one", line)}
	}
	if err := rejectNull(&doc, ""); err != nil {
		var ke *keyError
		errors.As(err, &ke)
		return nil, &Error{Source: source, Key: ke.key, Err: ke.err}
	}

	if err := rejectEmptyStrings(&doc, ""); err != nil {
		var ke *keyError
		errors.As(err, &ke)
		return nil, &Error{Source: source, Key: ke.key, Err: ke.err}
	}

	// Second pass: strictly into the struct.
	strict := yaml.NewDecoder(bytes.NewReader(data))
	strict.KnownFields(true)
	var s Schema
	if err := strict.Decode(&s); err != nil {
		return nil, &Error{Source: source, Err: err}
	}
	if err := s.Validate(); err != nil {
		if ke, ok := errors.AsType[*keyError](err); ok {
			return nil, &Error{Source: source, Key: ke.key, Err: ke.err}
		}
		return nil, &Error{Source: source, Err: err}
	}
	return &s, nil
}

// rejectNull refuses a null anywhere in the file. `nests:` with nothing after it, or `same_instant_ms: null`,
// would otherwise read as "not set" and change nothing: a layer that meant to clear a list would not.
func rejectNull(n *yaml.Node, path string) error {
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			if err := rejectNull(c, path); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			if path != "" {
				key = path + "." + key
			}
			if err := rejectNull(n.Content[i+1], key); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if err := rejectNull(c, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return bad(path, "line %d: is null; give it a value, or leave the key out (an empty list is [])", n.Line)
		}
	}
	return nil
}

type keyError struct {
	key string
	err error
}

func (e *keyError) Error() string { return e.key + ": " + e.err.Error() }

func bad(key, format string, a ...any) error { return &keyError{key, fmt.Errorf(format, a...)} }

// Validate checks the values a file may hold.
func (s *Schema) Validate() error {
	if s.Version == 0 {
		return bad("schema", "missing; this file must say which format it is written for (schema: %d)", Version)
	}
	if s.Version != Version {
		return bad("schema", "is %d; this version reads %d", s.Version, Version)
	}
	if v := s.SameInstantMs; v != nil && (math.IsNaN(*v) || *v < 0 || *v > MaxSameInstantMs) {
		return bad("same_instant_ms", "is %v; it must be from 0 to %d", *v, MaxSameInstantMs)
	}
	if v := s.MinIntervalSamps; v != nil && (*v < 1 || *v > MaxMinInterval) {
		return bad("min_interval_samples", "is %d; it must be at least 1 (an interval cannot be empty) and at most %d", *v, MaxMinInterval)
	}
	if v := s.NestingCheck; v != nil && *v != Advice && *v != Enforced {
		return bad("nesting_check", "is %q; it is %q (lists where nested lanes disagree) or %q (and asks before saving a file that has one)", *v, Advice, Enforced)
	}
	if v := s.OverflowLanes; v != nil {
		re, err := regexp.Compile(*v)
		if err != nil {
			return bad("overflow_lanes", "is not a regular expression: %v", err)
		}
		if re.NumSubexp() < 1 {
			return bad("overflow_lanes", "needs a group that captures the base lane's name, like ^(.*) [0-9]+$")
		}
	}
	if s.Infer != nil && s.Infer.MinShare != nil {
		if v := *s.Infer.MinShare; math.IsNaN(v) || v <= 0 || v > 1 {
			return bad("infer.min_share", "is %v; it must be above 0 and at most 1", v)
		}
	}
	for i, n := range s.Nests {
		for _, f := range []struct{ k, v string }{{"parent", n.Parent}, {"child", n.Child}} {
			key := fmt.Sprintf("nests[%d].%s", i, f.k)
			if f.v == "" {
				return bad(key, "is empty")
			}
			if _, err := path.Match(f.v, ""); err != nil {
				return bad(key, "%q is not a lane pattern: %v", f.v, err)
			}
		}
	}
	for i, c := range s.Contain {
		if err := c.validate(fmt.Sprintf("contain[%d]", i)); err != nil {
			return err
		}
	}
	for i, m := range s.EmptyMeans {
		key := fmt.Sprintf("empty_means[%d]", i)
		if m.Lane == "" {
			return bad(key+".lane", "is empty")
		}
		if _, err := path.Match(m.Lane, ""); err != nil {
			return bad(key+".lane", "%q is not a lane pattern: %v", m.Lane, err)
		}
		if err := checkMeans(strings.TrimSpace(m.Means)); err != nil {
			return bad(key+".means", "%v", err)
		}
	}
	if err := s.validateIdentity(); err != nil {
		return err
	}
	if err := s.validateLanes(); err != nil {
		return err
	}
	for i, g := range s.Siblings {
		key := fmt.Sprintf("siblings[%d]", i)
		if len(g) < 2 {
			return bad(key, "has %d lane(s); a group of siblings needs at least two", len(g))
		}
		for j, v := range g {
			if v == "" {
				return bad(fmt.Sprintf("%s[%d]", key, j), "is empty")
			}
			if _, err := path.Match(v, ""); err != nil {
				return bad(fmt.Sprintf("%s[%d]", key, j), "%q is not a lane pattern: %v", v, err)
			}
		}
	}
	return nil
}

// checkMeans: a short word on one line that says something.
func checkMeans(m string) error {
	if strings.TrimSpace(m) == "" {
		return errors.New("is empty; say what an empty interval is (silence, pause)")
	}
	if utf8.RuneCountInString(m) > MaxMeansLen {
		return fmt.Errorf("is longer than %d characters; it is shown inside a lane", MaxMeansLen)
	}
	for _, r := range m {
		if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return errors.New("has a control character; it is one line")
		}
	}
	return nil
}

func (c Contain) validate(key string) error {
	for _, f := range []struct{ k, v string }{{"parent", c.Parent}, {"child", c.Child}} {
		if f.v == "" {
			return bad(key+"."+f.k, "is empty")
		}
		if _, err := path.Match(f.v, ""); err != nil {
			return bad(key+"."+f.k, "%q is not a lane pattern: %v", f.v, err)
		}
	}
	if v := c.SlackMs; v != nil && (math.IsNaN(*v) || *v < 0 || *v > MaxSameInstantMs) {
		return bad(key+".slack_ms", "is %v; it must be from 0 to %d", *v, MaxSameInstantMs)
	}
	if (c.ChildLabel == nil) != (c.ParentLabel == nil) {
		return bad(key, "child_label and parent_label go together: one says what to capture, the other what the parent must be called")
	}
	if c.ChildLabel == nil {
		return nil
	}
	re, err := compileLabel(*c.ChildLabel)
	if err != nil {
		return bad(key+".child_label", "%v", err)
	}
	for _, n := range groupsUsed(*c.ParentLabel) {
		if n > re.NumSubexp() {
			return bad(key+".parent_label", "uses $%d, but child_label has %d group(s)", n, re.NumSubexp())
		}
	}
	return nil
}

var (
	uuidV7  = regexp.MustCompile(`^(?i:[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12})$`)
	shortID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// validateIdentity checks the keys that name the schema.
func (s *Schema) validateIdentity() error {
	if s.ID != nil && !uuidV7.MatchString(*s.ID) {
		return bad("id", "is %q; it is a UUIDv7", *s.ID)
	}
	if s.Revision != nil && (*s.Revision < 1 || *s.Revision > MaxRevision) {
		return bad("revision", "is %d; revisions are from 1 to %d", *s.Revision, MaxRevision)
	}
	if err := tooLong("name", s.Name, MaxNameLen); err != nil {
		return err
	}
	if err := tooLong("description", s.Description, MaxDescriptionLen); err != nil {
		return err
	}
	if s.ShortName != "" && !shortID.MatchString(s.ShortName) {
		return bad("short_name", "is %q; letters, digits, _ and -, 1 to 64 of them (it is part of a file name)", s.ShortName)
	}
	if s.ExportTag != "" && !shortID.MatchString(s.ExportTag) {
		return bad("export_tag", "is %q; letters, digits, _ and -, 1 to 64 of them", s.ExportTag)
	}
	return nil
}

// validateLanes checks what the JSON Schema of the format cannot say (specs/annotation-schema-file.md): names are
// unique, a lane that modifies another names a lane of this schema, and a modification lane says which.
func (s *Schema) validateLanes() error {
	names := map[string]bool{}
	for i, l := range s.Lanes {
		key := fmt.Sprintf("lanes[%d]", i)
		if strings.TrimSpace(l.Name) == "" {
			return bad(key+".name", "is empty")
		}
		if err := tooLong(key+".name", l.Name, MaxNameLen); err != nil {
			return err
		}
		if err := tooLong(key+".description", l.Description, MaxLaneDescriptionLen); err != nil {
			return err
		}
		if names[l.Name] {
			return bad(key+".name", "%q is the name of an earlier lane; lane names are unique", l.Name)
		}
		names[l.Name] = true
		if l.Kind != KindInterval && l.Kind != KindPoint {
			return bad(key+".kind", "is %q; a lane is %q or %q", l.Kind, KindInterval, KindPoint)
		}
		switch l.Role {
		case "", "manual", "predicted", "modification":
		default:
			return bad(key+".role", "is %q; it is manual, predicted or modification", l.Role)
		}
	}
	for i, l := range s.Lanes {
		key := fmt.Sprintf("lanes[%d]", i)
		if l.Modifies != "" && (!names[l.Modifies] || l.Modifies == l.Name) {
			return bad(key+".modifies", "%q is not another lane of this schema", l.Modifies)
		}
		if l.Role == "modification" && l.Modifies == "" {
			return bad(key+".modifies", "a modification lane says which lane it modifies")
		}
	}
	return nil
}

// The limits the format states (the JSON Schema of xkl.annotation-schema-file/1), so this reader and that schema agree
// on what a valid file is.
const (
	MaxNameLen            = 200
	MaxDescriptionLen     = 2000
	MaxLaneDescriptionLen = 500
	MaxRevision           = 1<<53 - 1
)

func tooLong(key, v string, max int) error {
	if n := utf8.RuneCountInString(v); n > max {
		return bad(key, "has %d characters; at most %d", n, max)
	}
	return nil
}

// rejectEmptyStrings refuses a key that is written as an empty string where the format wants something: `name: ""` is not
// a name, and `role: ""` is not a role (a key that is left out is how a file says nothing). A struct cannot tell the two
// apart, so the tree is looked at, as for null.
func rejectEmptyStrings(n *yaml.Node, path string) error {
	nonEmpty := map[string]bool{"name": true, "short_name": true, "export_tag": true, "role": true, "modifies": true}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			if err := rejectEmptyStrings(c, path); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			full := key
			if path != "" {
				full = path + "." + key
			}
			v := n.Content[i+1]
			if nonEmpty[key] && v.Kind == yaml.ScalarNode && v.Tag == "!!str" && v.Value == "" {
				return bad(full, "line %d: is an empty string; give it a value, or leave the key out", v.Line)
			}
			if err := rejectEmptyStrings(v, full); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if err := rejectEmptyStrings(c, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Pick is the lanes of the schema an annotation is made from, in the schema's order. With no names it is all of them; with
// names, those, each of which must be a lane of the schema (a name used twice is an error, since a lane is there or not).
// A rule of the schema that names a lane that was not picked has nothing to apply to, and is not an error.
func (s *Schema) Pick(names []string) ([]SchemaLane, error) {
	if len(names) == 0 {
		return append([]SchemaLane(nil), s.Lanes...), nil
	}
	want := map[string]bool{}
	for _, n := range names {
		if want[n] {
			return nil, fmt.Errorf("lane %q is named twice", n)
		}
		want[n] = true
	}
	var out []SchemaLane
	for _, l := range s.Lanes {
		if want[l.Name] {
			out = append(out, l)
			delete(want, l.Name)
		}
	}
	for _, n := range names { // in the order they were asked for, so the one that is reported is always the same
		if want[n] {
			return nil, fmt.Errorf("%q is not a lane of %s", n, s.Name)
		}
	}
	return out, nil
}
