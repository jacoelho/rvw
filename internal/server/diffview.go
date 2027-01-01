package server

import (
	"context"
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

func buildHunks(ctx context.Context, out *reviewapi.FileDiff, d source.FileDiff, oldSpans, newSpans [][]highlight.Span) {
	gs := d.Facts.Gaps()
	gapAt := func(k int) *reviewapi.Gap {
		if gs == nil {
			return nil
		}
		return gapOf(gs[k])
	}
	out.Hunks = make([]reviewapi.Hunk, len(d.Hunks))
	out.GapAfter = gapAt(len(d.Hunks))
	for k, h := range d.Hunks {
		hj := &out.Hunks[k]
		hj.Header, hj.GapBefore = hunkHeader(h), gapAt(k)
		for i := 0; i < len(h.Lines); {
			if ctx.Err() != nil {
				return
			}
			start := i
			for i < len(h.Lines) && h.Lines[i].Op == source.OpContext {
				i++
			}
			if i > start {
				lines := shownLines(h.Lines[start:i], newSpans)
				hj.Blocks = append(hj.Blocks, reviewapi.Block{Context: lines})
				continue
			}
			for i < len(h.Lines) && h.Lines[i].Op == source.OpDelete {
				i++
			}
			mid := i
			for i < len(h.Lines) && h.Lines[i].Op == source.OpAdd {
				i++
			}
			old, added := h.Lines[start:mid], h.Lines[mid:i]
			out.Count.Deleted += len(old)
			out.Count.Added += len(added)
			rows := changeRows(ctx, old, added, oldSpans, newSpans)
			hj.ChangedRows += len(rows)
			hj.Blocks = append(hj.Blocks, reviewapi.Block{Changes: rows})
		}
	}
}

func shownLines(lines []source.Line, spans [][]highlight.Span) []reviewapi.Line {
	out := make([]reviewapi.Line, len(lines))
	for i, l := range lines {
		n := l.New
		if l.Op == source.OpDelete {
			n = l.Old
		}
		out[i] = reviewapi.Line{Old: l.Old, New: l.New, Text: strings.ToValidUTF8(l.Text, "\uFFFD"), NoEOL: l.NoEOL, Spans: spansAt(spans, n)}
	}
	return out
}

func changeRows(ctx context.Context, deleted, added []source.Line, oldSpans, newSpans [][]highlight.Span) []reviewapi.ChangeRow {
	old, next := shownLines(deleted, oldSpans), shownLines(added, newSpans)
	text := func(lines []source.Line) []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = l.Text
		}
		return out
	}
	pairs := worddiff.Align(ctx, text(deleted), text(added))
	rows := make([]reviewapi.ChangeRow, 0, len(old)+len(next)-len(pairs))
	i, j := 0, 0
	unpaired := func(endOld, endNew int) {
		for ; i < endOld; i++ {
			rows = append(rows, reviewapi.ChangeRow{Old: &old[i]})
		}
		for ; j < endNew; j++ {
			rows = append(rows, reviewapi.ChangeRow{New: &next[j]})
		}
	}
	for _, p := range pairs {
		unpaired(p.Old, p.New)
		old[i].Words, next[j].Words = p.OldWords, p.NewWords
		rows = append(rows, reviewapi.ChangeRow{Old: &old[i], New: &next[j]})
		i++
		j++
	}
	unpaired(len(old), len(next))
	return rows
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
