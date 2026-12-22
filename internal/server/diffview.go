package server

import (
	"fmt"
	"strings"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// The file response carries everything the UI shows, derived here once: line numbers, change
// blocks that pair deleted with added lines, word changes and the expandable gaps. The UI only
// lays these out as unified or split rows.

// hunkHeader formats a hunk header as git prints it.
func hunkHeader(h source.Hunk) string {
	r := func(start, count int) string {
		if count == 1 {
			return fmt.Sprint(start)
		}
		return fmt.Sprintf("%d,%d", start, count)
	}
	s := fmt.Sprintf("@@ -%s +%s @@", r(h.OldStart, h.OldCount), r(h.NewStart, h.NewCount))
	if h.Section != "" {
		s += " " + h.Section
	}
	return s
}

// gapOf is g on the wire, nil for the zero Gap.
func gapOf(g source.Gap) *reviewapi.Gap {
	if g == (source.Gap{}) {
		return nil
	}
	return &reviewapi.Gap{From: g.From, To: g.To, OldFrom: g.OldFrom}
}

// buildHunks derives the shown hunks with their expandable gaps; trailing is the gap after the
// last hunk.
func buildHunks(d source.FileDiff, oldSpans, newSpans [][]highlight.Span) (hunks []reviewapi.Hunk, trailing *reviewapi.Gap) {
	gs := d.Facts.Gaps()
	gapAt := func(k int) *reviewapi.Gap {
		if gs == nil {
			return nil
		}
		return gapOf(gs[k])
	}
	hunks = make([]reviewapi.Hunk, 0, len(d.Hunks))
	for k, h := range d.Hunks {
		hj := reviewapi.Hunk{Header: hunkHeader(h), GapBefore: gapAt(k), Blocks: []reviewapi.Block{}}
		var cur *reviewapi.Block
		for _, l := range h.Lines {
			line := reviewapi.Line{Old: l.Old, New: l.New, Text: strings.ToValidUTF8(l.Text, "\uFFFD"), NoEOL: l.NoEOL}
			switch l.Op {
			case source.OpContext:
				line.Spans = spansAt(newSpans, l.New)
				if cur == nil || cur.Context == nil {
					hj.Blocks = append(hj.Blocks, reviewapi.Block{Context: []reviewapi.Line{}})
					cur = &hj.Blocks[len(hj.Blocks)-1]
				}
				cur.Context = append(cur.Context, line)
			case source.OpDelete:
				line.Spans = spansAt(oldSpans, l.Old)
				if cur == nil || cur.Context != nil || cur.Add != nil {
					hj.Blocks = append(hj.Blocks, reviewapi.Block{})
					cur = &hj.Blocks[len(hj.Blocks)-1]
				}
				cur.Del = append(cur.Del, line)
			case source.OpAdd:
				line.Spans = spansAt(newSpans, l.New)
				if cur == nil || cur.Context != nil {
					hj.Blocks = append(hj.Blocks, reviewapi.Block{})
					cur = &hj.Blocks[len(hj.Blocks)-1]
				}
				cur.Add = append(cur.Add, line)
			}
		}
		for b := range hj.Blocks {
			pairWords(&hj.Blocks[b])
		}
		hunks = append(hunks, hj)
	}
	return hunks, gapAt(len(d.Hunks))
}

func pairWords(b *reviewapi.Block) {
	for k := range min(len(b.Del), len(b.Add)) {
		if wd, wa, ok := worddiff.Diff(b.Del[k].Text, b.Add[k].Text); ok {
			b.Del[k].Words, b.Add[k].Words = wd, wa
		}
	}
}

func spansAt(lines [][]highlight.Span, n int) []highlight.Span {
	if n < 1 || n > len(lines) {
		return nil
	}
	return lines[n-1]
}

// validText replaces invalid UTF-8 so that text, its highlight spans and its word ranges agree
// with what JSON carries.
func validText(b []byte) string {
	return strings.ToValidUTF8(string(b), "�")
}
