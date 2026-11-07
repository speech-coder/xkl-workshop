package annotation

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// compileLabel compiles a child_label. The page runs the same pattern as a JavaScript regular expression
// (with the u flag), and the two engines read many things differently, so a pattern is accepted only if it is
// written in the small part they read the same way (jsSafe), and not by listing what is known to differ.
func compileLabel(pat string) (*regexp.Regexp, error) {
	if err := jsSafe(pat); err != nil {
		return nil, fmt.Errorf("%q %v", pat, err)
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, fmt.Errorf("is not a regular expression: %v", err)
	}
	return re, nil
}

// jsSafe accepts literal characters; the classes \d \w \D \W and \b \B; escapes \n \r \t \f and \xHH; an
// escaped syntax character (\^$\.*+?()[]{}|/ and, in a class, -); groups (...) and (?:...); the quantifiers *, +,
// ?, {n}, {n,}, {n,m} with an optional lazy ?; |, ^, $, . ; and [...] sets of literals, ranges and those
// escapes. It refuses what only one engine reads: \p and \P, \s and \S (Unicode spaces in JavaScript, ASCII in
// Go), \x{...}, \u, \A, \z, \Q..\E, POSIX classes, flags, named groups, lookaround, a lone ] or {, an escaped
// letter or digit it does not list, and \b inside a set.
func jsSafe(pat string) error {
	r := []rune(pat)
	bad := func(i int, why string) error {
		return fmt.Errorf("at position %d: %s; the page's regular expressions do not read it the way the service does", i, why)
	}
	syntax := `^$\.*+?()[]{}|/`
	inSet := false
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '\\':
			if i+1 >= len(r) {
				return bad(i, "a backslash ends the pattern")
			}
			i++
			e := r[i]
			switch {
			case strings.ContainsRune("dDwW", e), strings.ContainsRune("nrtf", e):
			case (e == 'b' || e == 'B') && !inSet:
			case e == 'x':
				if i+2 >= len(r) || !isHex(r[i+1]) || !isHex(r[i+2]) {
					return bad(i-1, `\x needs exactly two hex digits (\x{...} is not read the same)`)
				}
				i += 2
			case strings.ContainsRune(syntax, e), e == '-' && inSet:
			default:
				return bad(i-1, fmt.Sprintf(`\%c`, e))
			}
		case inSet:
			switch c {
			case ']':
				inSet = false
			case '[':
				return bad(i, "an unescaped [ inside a set")
			}
		case c == '[':
			inSet = true
			if i+1 < len(r) && r[i+1] == '^' {
				i++
			}
			if i+1 < len(r) && r[i+1] == ']' {
				return bad(i, "an empty set")
			}
		case c == ']':
			return bad(i, "a ] with no [ (write \\])")
		case c == '}':
			return bad(i, "a } on its own (write \\})")
		case c == '{':
			j := i + 1
			digits := func() int {
				n := 0
				for j < len(r) && r[j] >= '0' && r[j] <= '9' {
					j++
					n++
				}
				return n
			}
			ok := digits() > 0
			if ok && j < len(r) && r[j] == ',' {
				j++
				digits()
			}
			if !ok || j >= len(r) || r[j] != '}' {
				return bad(i, "a { that does not start a count like {2} or {1,3} (write \\{)")
			}
			i = j
		case c == '(':
			if i+1 < len(r) && r[i+1] == '?' {
				if i+2 >= len(r) || r[i+2] != ':' {
					return bad(i, "a group that starts (? but not (?: (flags, names and lookaround)")
				}
				i += 2
			}
		}
	}
	if inSet {
		return bad(len(r), "a [ that is never closed")
	}
	return nil
}

func isHex(c rune) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

var groupRef = regexp.MustCompile(`\$([0-9])`)

// groupsUsed lists the $n a parent_label refers to.
func groupsUsed(tpl string) []int {
	var out []int
	for _, m := range groupRef.FindAllStringSubmatch(tpl, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

// expand replaces $1..$9 in a parent_label with the captured groups ($0 is the whole match).
func expand(tpl string, groups []string) string {
	return groupRef.ReplaceAllStringFunc(tpl, func(ref string) string {
		n, _ := strconv.Atoi(ref[1:])
		if n < len(groups) {
			return groups[n]
		}
		return ""
	})
}

// Item is one thing in a lane: an interval, or a point (Start == End and Point set). Times are in seconds.
type Item struct {
	Start, End float64
	Label      string
	Point      bool
}

// Lane is a named list of items, in any order.
type Lane struct {
	Name  string
	Items []Item
}

// Violation says which item breaks which rule (an index into Rules.Contains) and how.
type Violation struct {
	Rule   int
	Lane   string
	Item   Item
	Reason string
}

// Check tests the containment rules over a recording's lanes. A child item is satisfied when SOME lane that the
// parent pattern names has a labelled interval that holds it (a parent interval with no label holds nothing:
// "unlabelled" is not a phone). With a label rule, that interval must also carry the expected label. A lane is
// never its own parent, and an overflow lane (words 2) counts as its base for the patterns, as in Declared.
func (r Rules) Check(lanes []Lane) []Violation {
	var out []Violation
	for i, c := range r.Contains {
		slack := 0.0
		if c.SlackMs != nil {
			slack = *c.SlackMs / 1000
		}
		var cre *regexp.Regexp
		if c.ChildLabel != nil {
			cre, _ = compileLabel(*c.ChildLabel)
		}
		var parents []Lane
		for _, l := range lanes {
			if r.matches(c.Parent, l.Name) {
				parents = append(parents, l)
			}
		}
		for _, lane := range lanes {
			if !r.matches(c.Child, lane.Name) {
				continue
			}
			// A rule that names a lane this annotation does not have has nothing to apply to: a landmark cannot be outside
			// a phone that is not there. (An annotation made from a schema may leave lanes out, and a corpus's rules
			// cover every recording in it.)
			others := 0
			for _, p := range parents {
				if p.Name != lane.Name {
					others++
				}
			}
			if others == 0 {
				continue
			}
			for _, it := range lane.Items {
				if !it.Point && strings.TrimSpace(it.Label) == "" {
					continue
				}
				want, ok := "", false
				if cre != nil {
					m := cre.FindStringSubmatch(it.Label)
					if m == nil {
						continue // not covered by this rule
					}
					want, ok = expand(*c.ParentLabel, m), true
				}
				inside, right := false, !ok
				for _, p := range parents {
					if p.Name == lane.Name {
						continue
					}
					for _, pi := range p.Items {
						if pi.Point || strings.TrimSpace(pi.Label) == "" {
							continue
						}
						if it.Start >= pi.Start-slack && it.End <= pi.End+slack {
							inside = true
							if ok && pi.Label == want {
								right = true
							}
						}
					}
				}
				switch {
				case !inside:
					out = append(out, Violation{i, lane.Name, it, "is not inside any interval of " + c.Parent})
				case !right:
					out = append(out, Violation{i, lane.Name, it, fmt.Sprintf("is not inside %q in %s", want, c.Parent)})
				}
			}
		}
	}
	return out
}

// matches reports whether a lane is named by a lane pattern, itself or as an overflow of the lane that is.
func (r Rules) matches(pattern, lane string) bool {
	if ok, err := path.Match(pattern, lane); err == nil && ok {
		return true
	}
	b := r.Base(lane)
	ok, err := path.Match(pattern, b)
	return err == nil && ok
}
