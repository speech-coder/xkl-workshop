package annotation

import (
	_ "embed"
	"fmt"
	"path"
	"regexp"
)

//go:embed defaults.yaml
var defaultsYAML []byte

// Rules are the values an editor uses: every one concrete, after the layers are merged.
type Rules struct {
	SameInstantMs    float64
	MinIntervalSamps int
	InferNesting     bool
	InferMinShare    float64
	Nests            []Nest
	Siblings         [][]string
	Contains         []Contain

	overflow *regexp.Regexp
}

// Defaults are the rules in defaults.yaml, which is parsed and validated by the same code as any other
// file, so a default is no more trusted than a user's.
func Defaults() (Rules, error) {
	s, err := Parse(defaultsYAML, "built-in defaults")
	if err != nil {
		return Rules{}, err
	}
	r := Rules{}
	return r.With(s)
}

// With layers a schema over these rules: what the file sets replaces, the rest stays.
func (r Rules) With(s *Schema) (Rules, error) {
	if s.SameInstantMs != nil {
		r.SameInstantMs = *s.SameInstantMs
	}
	if s.MinIntervalSamps != nil {
		r.MinIntervalSamps = *s.MinIntervalSamps
	}
	if s.OverflowLanes != nil {
		re, err := regexp.Compile(*s.OverflowLanes)
		if err != nil {
			return r, fmt.Errorf("overflow_lanes: %w", err)
		}
		r.overflow = re
	}
	if s.Infer != nil {
		if s.Infer.Nesting != nil {
			r.InferNesting = *s.Infer.Nesting
		}
		if s.Infer.MinShare != nil {
			r.InferMinShare = *s.Infer.MinShare
		}
	}
	if s.Nests != nil {
		r.Nests = append([]Nest(nil), s.Nests...)
	}
	if s.Siblings != nil {
		r.Siblings = make([][]string, len(s.Siblings))
		for i, g := range s.Siblings {
			r.Siblings[i] = append([]string(nil), g...)
		}
	}
	if s.Contain != nil {
		r.Contains = append([]Contain(nil), s.Contain...)
	}
	return r, nil
}

// Base is the lane an overflow lane overflows from: "words 2" is of "words". A lane that is not an overflow
// is its own base.
func (r Rules) Base(lane string) string {
	if r.overflow != nil {
		if m := r.overflow.FindStringSubmatch(lane); m != nil {
			return m[1]
		}
	}
	return lane
}

func match(pattern, lane string) bool {
	ok, err := path.Match(pattern, lane)
	return err == nil && ok
}

// Declared reports whether the schema says child nests in parent. An overflow lane counts as its base
// ("words 2" nests whatever "words" does), because an overflow holds more of the same lane.
func (r Rules) Declared(parent, child string) bool {
	p, c := r.Base(parent), r.Base(child)
	for _, n := range r.Nests {
		if (match(n.Parent, parent) || match(n.Parent, p)) && (match(n.Child, child) || match(n.Child, c)) {
			return true
		}
	}
	return false
}

// AreSiblings reports whether two lanes are listed as one segmentation, so their boundaries move together.
func (r Rules) AreSiblings(a, b string) bool {
	if a == b {
		return false
	}
	for _, g := range r.Siblings {
		var hasA, hasB bool
		for _, p := range g {
			hasA = hasA || match(p, a)
			hasB = hasB || match(p, b)
		}
		if hasA && hasB {
			return true
		}
	}
	return false
}
