package tiers

import (
	"fmt"
	"strings"
)

// span is a half-open byte range of the decoded text: the value of one field, nothing around it.
type span struct{ a, b int }

// block is the whole of an interval or a point: its "intervals [k]:" line to just before the next header (or the end
// of the file), so removing it removes whole lines. hdr is the k in that line.
type ivSpans struct{ xmin, xmax, text, block, hdr span }
type ptSpans struct{ number, mark, block, hdr span }

type itemIndex struct {
	class string
	ivs   []ivSpans
	pts   []ptSpans
	// size is the number in "intervals: size = N" or "points: size = N".
	size span
}

// index finds where every editable value of a long-format TextGrid is, in the order the file has its items.
// It reads the same lines Parse does, and follows a quoted value across line breaks and doubled quotes, so
// a label that holds `intervals [` or a quote cannot be mistaken for structure.
func index(s string) ([]itemIndex, error) {
	var items []itemIndex
	var cur *itemIndex
	inIv, inPt := false, false
	// closeBlock ends the block being read at the start of the next header.
	closeBlock := func(end int) {}

	pos := 0
	for pos < len(s) {
		eol := strings.IndexByte(s[pos:], '\n')
		lineEnd := len(s)
		next := len(s)
		if eol >= 0 {
			lineEnd, next = pos+eol, pos+eol+1
		}
		line := s[pos:lineEnd]
		trimmed := strings.TrimSpace(line)
		lead := len(line) - len(strings.TrimLeft(line, " \t\r\f\v"))

		key, hasEq := "", false
		if i := strings.IndexByte(trimmed, '='); i >= 0 {
			key, hasEq = strings.TrimSpace(trimmed[:i]), true
		}

		// valueStart: the first byte after "=" and its spaces.
		valueStart := func() int {
			i := pos + lead + strings.IndexByte(trimmed, '=') + 1
			for i < lineEnd && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
			return i
		}
		numberSpan := func() span {
			a := valueStart()
			b := lineEnd
			for b > a && strings.ContainsRune(" \t\r", rune(s[b-1])) {
				b--
			}
			return span{a, b}
		}
		// textSpan follows a quoted value to its closing quote, over lines, and moves next past that line.
		textSpan := func() (span, error) {
			a := valueStart()
			if a >= len(s) || s[a] != '"' {
				return span{}, fmt.Errorf("a text value does not start with a quote near byte %d", a)
			}
			i := a + 1
			for {
				j := strings.IndexByte(s[i:], '"')
				if j < 0 {
					return span{}, fmt.Errorf("a text value starting at byte %d is never closed", a)
				}
				i += j
				if i+1 < len(s) && s[i+1] == '"' {
					i += 2
					continue
				}
				break
			}
			end := i + 1
			if k := strings.IndexByte(s[end:], '\n'); k >= 0 {
				next = end + k + 1
			} else {
				next = len(s)
			}
			return span{a, end}, nil
		}

		// the k of "intervals [k]:" or "points [k]:"
		hdrNumber := func() span {
			a := pos + lead + strings.IndexByte(trimmed, '[') + 1
			b := a + strings.IndexByte(trimmed[strings.IndexByte(trimmed, '[')+1:], ']')
			return span{a, b}
		}
		if strings.HasPrefix(trimmed, "intervals [") || strings.HasPrefix(trimmed, "points [") || strings.HasPrefix(trimmed, "item [") {
			closeBlock(pos)
			closeBlock = func(int) {}
		}

		switch {
		case hasEq && key == "class":
			items = append(items, itemIndex{class: unquote(after(trimmed, "="))})
			cur = &items[len(items)-1]
			inIv, inPt = false, false
		case strings.HasPrefix(trimmed, "intervals ["):
			if cur != nil {
				cur.ivs = append(cur.ivs, ivSpans{})
				inIv, inPt = true, false
				iv := &cur.ivs[len(cur.ivs)-1]
				iv.block, iv.hdr = span{a: pos}, hdrNumber()
				closeBlock = func(end int) { iv.block.b = end }
			}
		case strings.HasPrefix(trimmed, "points ["):
			if cur != nil {
				cur.pts = append(cur.pts, ptSpans{})
				inIv, inPt = false, true
				pt := &cur.pts[len(cur.pts)-1]
				pt.block, pt.hdr = span{a: pos}, hdrNumber()
				closeBlock = func(end int) { pt.block.b = end }
			}
		case hasEq && cur != nil && (key == "intervals: size" || key == "points: size"):
			cur.size = numberSpan()
		case hasEq && cur != nil && inIv && key == "xmin":
			cur.ivs[len(cur.ivs)-1].xmin = numberSpan()
		case hasEq && cur != nil && inIv && key == "xmax":
			cur.ivs[len(cur.ivs)-1].xmax = numberSpan()
		case hasEq && cur != nil && inIv && key == "text":
			sp, err := textSpan()
			if err != nil {
				return nil, err
			}
			cur.ivs[len(cur.ivs)-1].text = sp
		case hasEq && cur != nil && inPt && key == "number":
			cur.pts[len(cur.pts)-1].number = numberSpan()
		case hasEq && cur != nil && inPt && key == "mark":
			sp, err := textSpan()
			if err != nil {
				return nil, err
			}
			cur.pts[len(cur.pts)-1].mark = sp
		case hasEq && (key == "name") && strings.Contains(trimmed, `"`):
			// A tier's name can be anything, including a line that looks like structure: skip it whole.
			if _, err := textSpan(); err != nil {
				return nil, err
			}
		}
		pos = next
	}

	closeBlock(len(s))
	for n, it := range items {
		for i, v := range it.ivs {
			if v.xmin == (span{}) || v.xmax == (span{}) || v.text == (span{}) {
				return nil, fmt.Errorf("item %d, interval %d: xmin, xmax or text is missing", n+1, i+1)
			}
		}
		for i, v := range it.pts {
			if v.number == (span{}) || v.mark == (span{}) {
				return nil, fmt.Errorf("item %d, point %d: number or mark is missing", n+1, i+1)
			}
		}
	}
	return items, nil
}
