// Package cells puts text into terminal cells. All text of the review reaches the terminal through it, so
// it is the one place that measures text and marks hidden and control characters.
package cells

import (
	"math"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/visible"
)

// TabWidth is the distance between tab stops in code.
const TabWidth = 4

const ellipsis = "…"

// Meter measures text the way the terminal does. The zero value is for a terminal that has not reported
// grapheme support.
type Meter struct{ method ansi.Method }

// GraphemeMeter returns the meter for a terminal that draws a grapheme cluster, such as an emoji
// sequence, as one character.
func GraphemeMeter() Meter { return Meter{method: ansi.GraphemeWidth} }

// Run is a piece of a line in one style.
type Run struct {
	Style lipgloss.Style
	Text  string
}

// Label returns text safe for one line of the screen, at its full width.
func (m Meter) Label(text string) string { return oneLine(text) }

// Width returns the cells that Label(text) takes.
func (m Meter) Width(text string) int { return m.method.StringWidth(oneLine(text)) }

// Fit returns text in exactly width cells: padded, or cut to end in an ellipsis.
func (m Meter) Fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = oneLine(text)
	if m.method.StringWidth(text) > width {
		text, _ = m.split(text, width-1)
		text += ellipsis
	}
	return text + strings.Repeat(" ", width-m.method.StringWidth(text))
}

// CutStart returns text in at most width cells, cut at its start, for a path whose end says the most.
func (m Meter) CutStart(text string, width int) string {
	text = oneLine(text)
	if m.method.StringWidth(text) <= width {
		return text
	}
	if width <= 0 {
		return ""
	}
	for text != "" && m.method.StringWidth(text) > width-1 {
		cluster, _ := ansi.FirstGraphemeCluster(text, m.method)
		text = text[len(cluster):]
	}
	return ellipsis + text
}

// Character returns the first character of text as a reader sees it, such as an emoji sequence or a letter with
// its accents.
func Character(text string) string {
	if len(text) == 1 || len(text) > 1 && text[0] < utf8.RuneSelf && text[1] < utf8.RuneSelf && text[0] != '\r' {
		return text[:1]
	}
	c, _ := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
	return c
}

// Span is the bytes From..To of a text.
type Span struct{ From, To int }

// Break returns the lines of at most width cells that text makes, broken after spaces where it can. Every
// line of text starts a new one, and its line end is in none. A space at the end of a line may stand past
// width.
func (m Meter) Break(text string, width int) []Span {
	width = max(2, width) // the widest character
	var out []Span
	for from := 0; ; {
		end := len(text)
		if i := strings.IndexByte(text[from:], '\n'); i >= 0 {
			end = from + i
		}
		line := end
		if end < len(text) && end > from && text[end-1] == '\r' {
			line--
		}
		for {
			to := m.breakAt(text, Span{from, line}, width)
			out = append(out, Span{from, to})
			if from = to; from == line {
				break
			}
		}
		if end == len(text) {
			return out
		}
		from = end + 1
	}
}

// breakAt returns where the first line of width cells of a span ends.
func (m Meter) breakAt(text string, s Span, width int) int {
	cell, space, word := 0, 0, false
	for at := s.From; at < s.To; {
		c := Character(text[at:s.To])
		next, blank := at+len(c), c == " " || c == "\t"
		if blank && word {
			space = next
		}
		cell += m.method.StringWidth(m.Piece(text, Span{at, next}))
		if cell > width && at > s.From {
			if space > 0 {
				return space
			}
			return at
		}
		word = word || !blank
		at = next
	}
	return s.To
}

// Piece returns a line that Break made as it is drawn: hidden characters are marked, and tabs are spaces.
func (m Meter) Piece(text string, s Span) string {
	return strings.ReplaceAll(visible.Slice(text, s.From, s.To), "\t", strings.Repeat(" ", TabWidth))
}

// Wrap returns the lines that Break makes of text as they are drawn.
func (m Meter) Wrap(text string, width int) []string {
	text = strings.TrimSuffix(text, "\r")
	spans := m.Break(text, width)
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = m.Piece(text, s)
		if i+1 < len(spans) && spans[i+1].From == s.To {
			out[i] = strings.TrimRight(out[i], " ")
		}
	}
	return out
}

// oneLine marks hidden characters and turns tabs and line ends, which a path may contain, into spaces.
func oneLine(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, visible.Text(text))
}

// Line draws one line of code from the cell offset on, in exactly width cells, with fill after its end.
// The runs together are the line; its final carriage return is not drawn.
func (m Meter) Line(runs []Run, offset, width int, fill lipgloss.Style) string {
	p := painter{meter: m, from: offset, to: offset + width}
	var whole strings.Builder
	for _, r := range runs {
		whole.WriteString(r.Text)
	}
	line := strings.TrimSuffix(whole.String(), "\r")
	at := 0
	for _, r := range runs {
		end := min(at+len(r.Text), len(line))
		p.paint(line, at, end, r.Style)
		if at = end; p.cell >= p.to {
			break
		}
	}
	if rest := width - p.drawn; rest > 0 {
		p.out.WriteString(fill.Render(strings.Repeat(" ", rest)))
	}
	return p.out.String()
}

// LineWidth returns the cells that Line needs for all of a line.
func (m Meter) LineWidth(line string) int {
	line = strings.TrimSuffix(line, "\r")
	if !strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' }) {
		return len(line)
	}
	p := painter{meter: m, from: math.MaxInt, to: math.MaxInt}
	p.paint(line, 0, len(line), lipgloss.Style{})
	return p.cell
}

// painter writes the cells from..to of a line.
type painter struct {
	out      strings.Builder
	run      strings.Builder
	meter    Meter
	from, to int
	cell     int // the next cell of the line
	drawn    int
}

func (p *painter) paint(line string, at, end int, style lipgloss.Style) {
	for at < end && p.cell < p.to {
		cluster, width := line[at:at+1], 1
		if line[at] >= utf8.RuneSelf || (at+1 < end && line[at+1] >= utf8.RuneSelf) {
			cluster, width = ansi.FirstGraphemeCluster(line[at:end], p.meter.method)
		}
		switch shown := visible.Slice(line, at, at+len(cluster)); {
		case cluster == "\t":
			for next := (p.cell/TabWidth + 1) * TabWidth; p.cell < next; {
				p.put(" ", 1)
			}
		case shown != cluster:
			p.mark(shown)
		default:
			p.put(cluster, width)
		}
		at += len(cluster)
	}
	if p.run.Len() > 0 {
		p.out.WriteString(style.Render(p.run.String()))
		p.run.Reset()
	}
}

// mark puts text that holds marks such as <U+202E>, which take more cells than what they replace.
func (p *painter) mark(shown string) {
	for shown != "" {
		cluster, width := ansi.FirstGraphemeCluster(shown, p.meter.method)
		p.put(cluster, width)
		shown = shown[len(cluster):]
	}
}

// put draws a cluster. One that crosses an edge of the window leaves spaces in its cells inside it.
func (p *painter) put(cluster string, width int) {
	start := p.cell
	p.cell += width
	if p.cell <= p.from || start >= p.to {
		return
	}
	inside := min(p.cell, p.to) - max(start, p.from)
	if inside < width {
		cluster = strings.Repeat(" ", inside)
	}
	p.run.WriteString(cluster)
	p.drawn += inside
}

// Overlay draws box over base with its top left corner at column x and row y. The lines of box have one
// width, and the box lies within base.
func (m Meter) Overlay(base, box string, x, y int) string {
	lines := strings.Split(base, "\n")
	for i, b := range strings.Split(box, "\n") {
		if y+i < 0 || y+i >= len(lines) {
			continue
		}
		left, _ := m.split(lines[y+i], x)
		_, right := m.split(lines[y+i], x+m.method.StringWidth(b))
		lines[y+i] = left + ansi.ResetStyle + b + ansi.ResetStyle + right
	}
	return strings.Join(lines, "\n")
}

// split cuts a drawn line at a cell. The right part starts with the escape sequences of the left one, so
// it keeps its style. A wide character across the cut becomes spaces. The WcWidth
// functions of x/ansi cannot do this: truncate measures with the grapheme StringWidth, and cut uses
// TruncateWc for the left side too
// (https://github.com/charmbracelet/x/blob/ansi/v0.12.1/ansi/truncate.go#L30-L69).
func (m Meter) split(line string, at int) (left, right string) {
	var kept, styles strings.Builder
	cell := 0
	var state byte
	for line != "" {
		seq, width, n, next := m.method.DecodeSequenceInString(line, state, nil)
		if width > 0 && cell+width > at {
			if cell == at {
				break
			}
			kept.WriteString(strings.Repeat(" ", at-cell))
			return kept.String(), styles.String() + strings.Repeat(" ", cell+width-at) + line[n:]
		}
		kept.WriteString(seq)
		if seq[0] == ansi.ESC {
			styles.WriteString(seq)
		}
		cell, state, line = cell+width, next, line[n:]
	}
	return kept.String(), styles.String() + line
}
