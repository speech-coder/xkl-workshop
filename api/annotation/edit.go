package annotation

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Changes to a schema file's rules, made as changes to its TEXT, not by parsing it into a struct and writing the struct back
// (which would erase every comment). A key's list is found with the YAML parser, which says which lines it covers; the items
// that stay are copied as they are written, comments and layout included, the ones that go are dropped and the ones that are
// new are added in the same style. Everything else in the file, down to the blank lines, is byte for byte what it was.

// Edit is one change to the rules that concern a lane.
type Edit struct {
	// Op is "set_parent" (the lane nests in Parent, or in none if Parent is empty), "set_siblings" (the lane is one
	// segmentation with Others, or with none) or "set_inside" (the lane lies inside each of Others, or none).
	// "add_lane" adds the lane (of Kind "interval" or "point") to the schema's lanes, before the lane named Before or at the end;
	// "rename_lane" gives the lane NewName wherever the file names it.
	Op      string   `json:"op"`
	Lane    string   `json:"lane"`
	Parent  string   `json:"parent"`
	Others  []string `json:"others"`
	Kind    string   `json:"kind"`
	Before  string   `json:"before"`
	NewName string   `json:"new_name"`
}

// ApplyEdit returns the text of a schema file with the edit made, its revision raised by one. The result is read again by
// Parse before it is returned: an edit that would make the file wrong is an error and the file is not to be written.
func ApplyEdit(text []byte, e Edit) ([]byte, error) {
	if strings.TrimSpace(e.Lane) == "" {
		return nil, fmt.Errorf("an edit names a lane")
	}
	for _, o := range e.Others {
		if o == "" || o == e.Lane {
			return nil, fmt.Errorf("a lane is not related to itself or to nothing: %q", o)
		}
	}
	// a file written with CRLF line endings is edited as one with LF and given its endings back
	crlf := bytes.Contains(text, []byte("\r\n"))
	if crlf {
		text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	}
	var out []byte
	var err error
	switch e.Op {
	case "set_parent":
		if e.Parent == e.Lane {
			return nil, fmt.Errorf("a lane does not nest in itself")
		}
		out, err = editList(text, "nests", func(items []item) ([]entry, error) {
			var keep []entry
			has := false
			for _, it := range items {
				switch {
				case it.fields["child"] != e.Lane:
					keep = append(keep, stays(it))
				case e.Parent != "" && it.fields["parent"] == e.Parent && !has:
					keep = append(keep, stays(it)) // already says so: left as it is written
					has = true
				}
			}
			if e.Parent != "" && !has {
				keep = append(keep, fresh(fmt.Sprintf("{parent: %s, child: %s}", scalar(e.Parent), scalar(e.Lane))))
			}
			return keep, nil
		})
	case "set_inside":
		out, err = editList(text, "contain", func(items []item) ([]entry, error) {
			var keep []entry
			have := map[string]bool{}
			for _, it := range items {
				// only the plain "this lane lies inside that one" is this edit's: a rule with more to it (a slack, a label
				// pattern) is the person's own and is left as it is
				if it.fields["child"] != e.Lane || !isPlainContain(it) {
					keep = append(keep, stays(it))
					continue
				}
				if slices.Contains(e.Others, it.fields["parent"]) && !have[it.fields["parent"]] {
					keep = append(keep, stays(it)) // still wanted: as it is written
					have[it.fields["parent"]] = true
				}
			}
			for _, p := range e.Others {
				if !have[p] {
					keep = append(keep, fresh(fmt.Sprintf("{child: %s, parent: %s}", scalar(e.Lane), scalar(p))))
				}
			}
			return keep, nil
		})
	case "set_siblings":
		out, err = editSiblings(text, e)
	case "add_lane":
		out, err = addLane(text, e)
	case "rename_lane":
		out, err = renameLane(text, e)
	default:
		return nil, fmt.Errorf("no such edit %q", e.Op)
	}
	if err != nil {
		return nil, err
	}
	out, err = bumpRevision(out)
	if err != nil {
		return nil, err
	}
	if _, err := Parse(out, "the edited file"); err != nil {
		return nil, fmt.Errorf("the change would leave the file wrong: %w", err)
	}
	if crlf {
		out = bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n"))
	}
	return out, nil
}

// isPlainContain: a containment rule that says only child and parent.
func isPlainContain(it item) bool {
	for k := range it.fields {
		if k != "child" && k != "parent" {
			return false
		}
	}
	return true
}

// scalar is a lane name written as a YAML value: plain when it can be, quoted when it has to be.
func scalar(s string) string {
	b, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSpace(string(b))
}

// item is one entry of a list as the file has it: the lines it was written on (the comment lines just above it with it), its
// text without the `- `, and for a mapping its plain string fields.
type item struct {
	raw    []string
	text   string
	fields map[string]string
}

// topKeys parses the file and returns its top-level mapping.
func topKeys(text []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("a schema file is a mapping")
	}
	return doc.Content[0], nil
}

// section is where a top-level key's value sits in the text: its key line (0-based) and the lines [from, to) that the key and
// its value cover, not counting the comments and blank lines that belong to the key after it.
type section struct {
	key        *yaml.Node
	value      *yaml.Node
	start, end int // 0-based, end exclusive
}

func findSection(lines []string, top *yaml.Node, name string) (*section, int) {
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != name {
			continue
		}
		start := top.Content[i].Line - 1
		end := len(lines)
		if i+2 < len(top.Content) {
			end = top.Content[i+2].Line - 1
			// the comments and blank lines just above the next key are its own
			for end > start+1 {
				l := strings.TrimSpace(lines[end-1])
				if l == "" || strings.HasPrefix(l, "#") {
					end--
					continue
				}
				break
			}
		} else {
			for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
				end--
			}
		}
		return &section{key: top.Content[i], value: top.Content[i+1], start: start, end: end}, i
	}
	return nil, -1
}

// editList rewrites the list under a top-level key: `change` is given the entries as they are and returns the entries the list
// is to have, in order: an entry that was there and stays is given back as it is (its `raw` lines, comments with it), a new one
// is text. The list is written in block style, one `- ` entry a line, indented like the entries it had.
func editList(text []byte, key string, change func([]item) ([]entry, error)) ([]byte, error) {
	top, err := topKeys(text)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(text), "\n")
	sec, _ := findSection(lines, top, key)
	var items []item
	indent := "  "
	if sec != nil && sec.value.Kind == yaml.SequenceNode {
		keyLine := sec.start
		flowList := sec.value.Style&yaml.FlowStyle != 0 // `nests: [{...}, {...}]`, on one line or several
		for k, node := range sec.value.Content {
			it := item{fields: map[string]string{}}
			from := node.Line - 1
			if flowList || from == keyLine { // written inline after the key
				it.text = flow(node) // no lines of its own: it is written again in block style, with the same words
			} else {
				// the comment lines just above it are its own
				for from > keyLine+1 && strings.HasPrefix(strings.TrimSpace(lines[from-1]), "#") {
					from--
				}
				if k == 0 {
					for from > keyLine+1 && strings.HasPrefix(strings.TrimSpace(lines[from-1]), "#") {
						from--
					}
				}
				to := sec.end
				if k+1 < len(sec.value.Content) {
					to = sec.value.Content[k+1].Line - 1
					for to > node.Line && (strings.HasPrefix(strings.TrimSpace(lines[to-1]), "#") || strings.TrimSpace(lines[to-1]) == "") {
						to--
					}
				}
				it.raw = lines[from:to]
				body := strings.Join(lines[node.Line-1:to], "\n")
				it.text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), "-"))
				if k == 0 {
					if p := strings.Index(lines[node.Line-1], "-"); p >= 0 {
						indent = lines[node.Line-1][:p]
					}
				}
			}
			if node.Kind == yaml.MappingNode {
				for j := 0; j+1 < len(node.Content); j += 2 {
					it.fields[node.Content[j].Value] = node.Content[j+1].Value
				}
			}
			items = append(items, it)
		}
	} else if sec != nil {
		return nil, fmt.Errorf("%s is not a list", key)
	}
	keep, err := change(items)
	if err != nil {
		return nil, err
	}
	var block []string
	if len(keep) == 0 {
		block = []string{key + ": []"}
	} else {
		block = append(block, key+":")
		for _, k := range keep {
			if k.raw != nil {
				block = append(block, k.raw...)
				continue
			}
			parts := strings.Split(k.text, "\n")
			block = append(block, indent+"- "+parts[0])
			for _, more := range parts[1:] {
				block = append(block, indent+"  "+strings.TrimSpace(more))
			}
		}
	}
	var out []string
	if sec == nil {
		out = append(out, lines...)
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
		out = append(out, "", "# (added by the program)")
		out = append(out, block...)
		out = append(out, "")
	} else {
		out = append(out, lines[:sec.start]...)
		out = append(out, block...)
		out = append(out, lines[sec.end:]...)
	}
	return []byte(strings.Join(out, "\n")), nil
}

// entry is an entry of a list to be written: one that stays (its lines as they were) or a new one (its text).
type entry struct {
	raw  []string
	text string
}

func stays(it item) entry  { return entry{raw: it.raw, text: it.text} }
func fresh(t string) entry { return entry{text: t} }

// flow writes a node as a one-line YAML flow value: `{parent: a, child: b}`, `[a, b]`.
func flow(n *yaml.Node) string {
	c := *n
	c.Style = yaml.FlowStyle
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""
	b, err := yaml.Marshal(&c)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// editSiblings makes the lane one segmentation with Others: it leaves the groups it is in (a group left with one lane is gone),
// and joins the group that has one of Others, or makes a new group.
func editSiblings(text []byte, e Edit) ([]byte, error) {
	return editList(text, "siblings", func(items []item) ([]entry, error) {
		type group struct {
			it     item
			names  []string
			change bool
		}
		var groups []*group
		for _, it := range items {
			var node yaml.Node
			if err := yaml.Unmarshal([]byte(it.text), &node); err != nil || len(node.Content) == 0 || node.Content[0].Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("siblings holds a group that is not a list: %s", it.text)
			}
			g := &group{it: it}
			for _, n := range node.Content[0].Content {
				g.names = append(g.names, n.Value)
			}
			if slices.Contains(g.names, e.Lane) {
				g.names = slices.DeleteFunc(g.names, func(x string) bool { return x == e.Lane })
				g.change = true
			}
			groups = append(groups, g)
		}
		if len(e.Others) > 0 {
			// the lane joins the group that has one of Others; if Others are in several groups those are one segmentation now
			var into *group
			for _, g := range groups {
				if !slices.ContainsFunc(g.names, func(x string) bool { return slices.Contains(e.Others, x) }) {
					continue
				}
				if into == nil {
					into = g
					continue
				}
				for _, n := range g.names {
					if !slices.Contains(into.names, n) {
						into.names = append(into.names, n)
					}
				}
				g.names = nil
				g.change = true
			}
			if into == nil {
				into = &group{names: []string{e.Lane}, change: true}
				groups = append(groups, into)
			} else {
				into.names = append(into.names, e.Lane)
				into.change = true
			}
			for _, o := range e.Others {
				if !slices.Contains(into.names, o) {
					into.names = append(into.names, o)
				}
			}
		}
		var keep []entry
		for _, g := range groups {
			if len(g.names) < 2 {
				continue
			}
			if !g.change {
				keep = append(keep, stays(g.it))
				continue
			}
			quoted := make([]string, len(g.names))
			for i, n := range g.names {
				quoted[i] = scalar(n)
			}
			keep = append(keep, fresh("["+strings.Join(quoted, ", ")+"]"))
		}
		return keep, nil
	})
}

// bumpRevision raises the file's `revision` by one, in place, or says `revision: 2` after the schema line if it had none.
func bumpRevision(text []byte) ([]byte, error) {
	top, err := topKeys(text)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(text), "\n")
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != "revision" {
			continue
		}
		v := top.Content[i+1]
		n, err := strconv.Atoi(v.Value)
		if err != nil {
			return nil, fmt.Errorf("revision is not a number")
		}
		ln := lines[v.Line-1]
		// by where the value is, not by its first appearance on the line (a comment may say the same number)
		col := v.Column - 1
		if v.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			return nil, fmt.Errorf("revision is written as a string; it is a number")
		}
		if col < 0 || col+len(v.Value) > len(ln) || ln[col:col+len(v.Value)] != v.Value {
			return nil, fmt.Errorf("cannot find where the revision is written")
		}
		lines[v.Line-1] = ln[:col] + strconv.Itoa(n+1) + ln[col+len(v.Value):]
		return []byte(strings.Join(lines, "\n")), nil
	}
	// none: put one after the schema line
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "schema" {
			at := top.Content[i].Line
			out := append(append(append([]string{}, lines[:at]...), "revision: 2"), lines[at:]...)
			return []byte(strings.Join(out, "\n")), nil
		}
	}
	return nil, fmt.Errorf("the file has no schema key, so it is not a schema file")
}

// addLane adds the lane to the schema's `lanes`, written in block style, before Before when the schema has that lane
// and at the end when it has not. A lane the schema already has is refused: it is one lane.
func addLane(text []byte, e Edit) ([]byte, error) {
	if e.Kind != "interval" && e.Kind != "point" {
		return nil, fmt.Errorf("a lane is an interval lane or a point lane, not %q", e.Kind)
	}
	if err := checkLaneName(e.Lane); err != nil {
		return nil, err
	}
	return editList(text, "lanes", func(items []item) ([]entry, error) {
		var keep []entry
		added := false
		line := "name: " + scalar(e.Lane) + "\nkind: " + e.Kind
		for _, it := range items {
			if it.fields["name"] == e.Lane {
				return nil, fmt.Errorf("the schema already has a lane called %q", e.Lane)
			}
			if e.Before != "" && it.fields["name"] == e.Before && !added {
				keep = append(keep, fresh(line))
				added = true
			}
			keep = append(keep, stays(it))
		}
		if !added {
			keep = append(keep, fresh(line))
		}
		return keep, nil
	})
}

// laneNamingPaths are the places a schema file names a lane exactly, as a path of keys: a list's entries' key, or a list of
// lists' names. Patterns (a rule's `parent: "[ix]*"`, `overflow_lanes`) are not in them unless they equal the name.
var laneNamingPaths = [][]string{
	{"lanes", "name"}, {"lanes", "modifies"},
	{"nests", "parent"}, {"nests", "child"},
	{"contain", "parent"}, {"contain", "child"},
	{"siblings", "*"},
	{"empty_means", "lane"},
}

// renameLane writes NewName in place of the lane's name everywhere the file names it exactly, one value at a time, at the place the
// parser says it is, so every other byte of the file stays. A name that the file does not have is an error, so is a new name that
// another lane of the schema has, and so is a value written in a way that cannot be replaced safely (over several lines).
func renameLane(text []byte, e Edit) ([]byte, error) {
	if e.NewName == e.Lane {
		return nil, fmt.Errorf("a rename gives another name")
	}
	if err := checkLaneName(e.NewName); err != nil {
		return nil, err
	}
	top, err := topKeys(text)
	if err != nil {
		return nil, err
	}
	var found []*yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		key, val := top.Content[i].Value, top.Content[i+1]
		if val.Kind != yaml.SequenceNode {
			continue
		}
		for _, entry := range val.Content {
			for _, path := range laneNamingPaths {
				if path[0] != key {
					continue
				}
				switch {
				case path[1] == "*" && entry.Kind == yaml.SequenceNode:
					for _, n := range entry.Content {
						found = append(found, laneValue(n, e.Lane)...)
					}
				case entry.Kind == yaml.MappingNode:
					for j := 0; j+1 < len(entry.Content); j += 2 {
						if entry.Content[j].Value == path[1] {
							found = append(found, laneValue(entry.Content[j+1], e.Lane)...)
						}
						// the new name is taken by another lane
						if key == "lanes" && path[1] == "name" && entry.Content[j].Value == "name" && entry.Content[j+1].Value == e.NewName {
							return nil, fmt.Errorf("the schema already has a lane called %q", e.NewName)
						}
					}
				}
			}
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("the schema does not name a lane %q", e.Lane)
	}
	lines := strings.Split(string(text), "\n")
	// from the last to the first on a line, so that a replacement does not move the ones before it
	slices.SortFunc(found, func(a, b *yaml.Node) int {
		if a.Line != b.Line {
			return b.Line - a.Line
		}
		return b.Column - a.Column
	})
	for _, n := range found {
		row := []rune(lines[n.Line-1])
		at := n.Column - 1
		old := yamlToken(n)
		if at < 0 || at+len([]rune(old)) > len(row) || string(row[at:at+len([]rune(old))]) != old {
			return nil, fmt.Errorf("line %d names the lane in a way that cannot be changed safely: change it by hand", n.Line)
		}
		lines[n.Line-1] = string(row[:at]) + scalar(e.NewName) + string(row[at+len([]rune(old)):])
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// laneValue is the node if it is a plain value that says the lane.
func laneValue(n *yaml.Node, lane string) []*yaml.Node {
	if n.Kind == yaml.ScalarNode && n.Value == lane {
		return []*yaml.Node{n}
	}
	return nil
}

// yamlToken is the scalar as the file wrote it: the value, with its quotes when it was quoted.
func yamlToken(n *yaml.Node) string {
	switch n.Style {
	case yaml.DoubleQuotedStyle:
		return `"` + n.Value + `"`
	case yaml.SingleQuotedStyle:
		return "'" + n.Value + "'"
	case 0:
		return n.Value
	}
	return "\x00" // a block scalar: not replaced
}

// checkLaneName: a name a schema file can hold as it is, and that the annotation's side (which trims) would call the same.
func checkLaneName(n string) error {
	switch {
	case strings.TrimSpace(n) == "":
		return fmt.Errorf("a lane has a name")
	case n != strings.TrimSpace(n):
		return fmt.Errorf("the name %q has a space at its start or end", n)
	case strings.ContainsAny(n, "\r\n"):
		return fmt.Errorf("a lane's name is on one line")
	}
	return nil
}
