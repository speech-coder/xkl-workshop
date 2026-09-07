// Package tiers reads Praat TextGrid annotations.
//
// PROVISIONAL, and deliberately so. This reads a TextGrid for DISPLAY: it
// mints no identifiers and writes nothing back. The real importer is O1 in
// docs/decisions.md, still open, because a round-trip has to reconcile Praat's
// model with W8's stable per-annotation UUIDs and provenance - and W8 records
// that those ids CANNOT be retrofitted. Minting them here would settle that
// question by accident, and the ids invented would be the ones the corpus was
// then stuck with.
//
// So: intervals come back with times and text, and nothing that looks like an
// identity. When the importer is written it decides identity from scratch.
package tiers

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Interval is one labelled span. Times are SECONDS, the TextGrid's own unit;
// converting to samples needs the file's rate, which the client has from the
// analysis manifest and this package does not.
type Interval struct {
	T0   float64 `json:"t0_s"`
	T1   float64 `json:"t1_s"`
	Text string  `json:"text"`
}

// Tier is one interval tier. Point tiers (Praat's TextTier) are counted but
// not returned: they are marks rather than spans and want a different lane.
type Tier struct {
	Name      string     `json:"name"`
	Intervals []Interval `json:"intervals"`
}

type File struct {
	XMin       float64 `json:"xmin_s"`
	XMax       float64 `json:"xmax_s"`
	Tiers      []Tier  `json:"tiers"`
	PointTiers int     `json:"point_tiers_skipped"`
}

// Parse reads the long ("ooTextFile") text format, which is what Praat writes
// by default and what the corpus contains. The short format is a different
// grammar and is not handled; a caller gets an error rather than silence.
func Parse(r io.Reader) (*File, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	out := &File{}
	sawHeader := false

	var cur *Tier
	var inInterval bool
	var iv Interval
	var haveT0, haveT1 bool

	flush := func() {
		if cur != nil && inInterval && haveT0 && haveT1 {
			cur.Intervals = append(cur.Intervals, iv)
		}
		inInterval, haveT0, haveT1 = false, false, false
		iv = Interval{}
	}

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, `File type =`):
			// "ooTextFile short" CONTAINS "ooTextFile", so a substring test
			// accepts the short format and then reads it as an empty long
			// one - a plausible-looking result rather than an error.
			if unquote(after(line, "=")) != "ooTextFile" {
				return nil, fmt.Errorf("not a long-format TextGrid: %q", line)
			}
			sawHeader = true

		case strings.HasPrefix(line, `class =`):
			flush()
			class := unquote(after(line, "="))
			if class == "IntervalTier" {
				out.Tiers = append(out.Tiers, Tier{})
				cur = &out.Tiers[len(out.Tiers)-1]
			} else {
				if class == "TextTier" {
					out.PointTiers++
				}
				// TextGrid itself, or a point tier: stop collecting.
				cur = nil
			}

		case strings.HasPrefix(line, `name =`):
			if cur != nil {
				cur.Name = unquote(after(line, "="))
			}

		case strings.HasPrefix(line, "intervals ["):
			flush()
			inInterval = true

		case strings.HasPrefix(line, "points ["):
			// A point tier's contents; cur is already nil.
			flush()

		case strings.HasPrefix(line, "xmin ="):
			v, err := number(line)
			if err != nil {
				return nil, err
			}
			if inInterval {
				iv.T0, haveT0 = v, true
			} else if cur == nil && out.XMax == 0 && !haveT0 {
				out.XMin = v
			}

		case strings.HasPrefix(line, "xmax ="):
			v, err := number(line)
			if err != nil {
				return nil, err
			}
			if inInterval {
				iv.T1, haveT1 = v, true
			} else if out.XMax == 0 {
				out.XMax = v
			}

		case strings.HasPrefix(line, "text ="):
			if inInterval {
				iv.Text = unquote(after(line, "="))
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read TextGrid: %w", err)
	}
	flush()

	if !sawHeader {
		return nil, fmt.Errorf("missing TextGrid header")
	}
	return out, nil
}

func after(line, sep string) string {
	i := strings.Index(line, sep)
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(line[i+len(sep):])
}

func number(line string) (float64, error) {
	v, err := strconv.ParseFloat(after(line, "="), 64)
	if err != nil {
		return 0, fmt.Errorf("bad number in %q: %w", line, err)
	}
	return v, nil
}

// unquote strips the surrounding quotes and undoes Praat's doubling of an
// embedded quote: a label of  he said ""hi""  is  he said "hi".
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		s = s[1 : len(s)-1]
	}
	return strings.ReplaceAll(s, `""`, `"`)
}
