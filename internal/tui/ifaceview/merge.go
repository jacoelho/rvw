package ifaceview

import (
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// codeLine is a line of a declaration. An unchanged one has the numbers of the sides that show it.
type codeLine struct {
	text     string
	words    []worddiff.Range
	old, new int
	change   theme.Change
}

// merge returns the lines of a declaration before and after the change in the order of a diff.
func merge(before, after []codeLine) []codeLine {
	out := make([]codeLine, 0, len(before)+len(after))
	// Both ranges are parts of one file, so their unchanged lines are parts of one sequence. These are the
	// positions in it of the next unchanged line of each side.
	atBefore, atAfter := align(before, after), 0
	for len(before) > 0 && len(after) > 0 {
		switch {
		case atBefore < atAfter:
			if before[0].change == theme.Unchanged {
				atBefore++
			}
			out, before = append(out, before[0]), before[1:]
		case atAfter < atBefore:
			if after[0].change == theme.Unchanged {
				atAfter++
			}
			out, after = append(out, after[0]), after[1:]
		default:
			removed, added := changedFirst(before), changedFirst(after)
			pairWords(before[:removed], after[:added])
			out = append(append(out, before[:removed]...), after[:added]...)
			before, after = before[removed:], after[added:]
			if len(before) > 0 && len(after) > 0 {
				both := after[0]
				both.old = before[0].old
				out, before, after = append(out, both), before[1:], after[1:]
				atBefore, atAfter = atBefore+1, atAfter+1
			}
		}
	}
	return append(append(out, before...), after...)
}

// align returns the position of the first unchanged line of before, counted from the first one of after: where
// most of them are the same and none differs. Without such a place, before ends where after starts, and where one
// side has only changed lines, the first changes of both are together.
func align(oldLines, newLines []codeLine) int {
	before, after := unchanged(oldLines), unchanged(newLines)
	if len(before) == 0 || len(after) == 0 {
		return unchangedFirst(newLines) - unchangedFirst(oldLines)
	}
	best, most := -len(before), 0
	for at := 1 - len(before); at < len(after); at++ {
		from, to := max(0, -at), min(len(before), len(after)-at)
		same := true
		for i := from; i < to && same; i++ {
			same = before[i] == after[i+at]
		}
		if same && to-from > most {
			best, most = at, to-from
		}
	}
	return best
}

func unchanged(lines []codeLine) []string {
	var out []string
	for i := range lines {
		if lines[i].change == theme.Unchanged {
			out = append(out, lines[i].text)
		}
	}
	return out
}

// unchangedFirst returns how many lines before the first changed one there are.
func unchangedFirst(lines []codeLine) int {
	n := 0
	for n < len(lines) && lines[n].change == theme.Unchanged {
		n++
	}
	return n
}

// changedFirst returns how many lines before the first unchanged one there are.
func changedFirst(lines []codeLine) int {
	n := 0
	for n < len(lines) && lines[n].change != theme.Unchanged {
		n++
	}
	return n
}

func pairWords(removed, added []codeLine) {
	for i := range min(len(removed), len(added)) {
		if before, after, ok := worddiff.Diff(removed[i].text, added[i].text); ok {
			removed[i].words, added[i].words = before, after
		}
	}
}

// codeOf returns the quoted lines of one side of a declaration.
func codeOf(at *reviewapi.InterfaceRange, quote *reviewapi.Quote, side reviewapi.Side) []codeLine {
	if at == nil || quote == nil {
		return nil
	}
	out := make([]codeLine, len(quote.Code))
	for i, text := range quote.Code {
		l := codeLine{text: text}
		changed := i < len(at.Changed) && at.Changed[i]
		if side == reviewapi.Old {
			l.old = at.Start + i
			if changed {
				l.change = theme.Deleted
			}
		} else {
			l.new = at.Start + i
			if changed {
				l.change = theme.Added
			}
		}
		out[i] = l
	}
	return out
}
