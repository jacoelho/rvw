// Package theme is how the terminal UI draws: every style by its role, the signs of each state, and the
// meter of the terminal.
package theme

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// The signs of a viewed file and, before their number, of comments.
const (
	Viewed    = "✓"
	Commented = "●"
)

// Cursor says how a row shows the cursor of its panel.
type Cursor uint8

// The cursors: none, that of a panel without the focus, that of the panel with it, and a row that is
// selected together with the row at the cursor.
const (
	CursorNone Cursor = iota
	CursorResting
	CursorActive
	CursorSelected
)

// Sign returns the mark in a row's first column.
func (c Cursor) Sign() string {
	switch c {
	case CursorActive:
		return "▸"
	case CursorResting:
		return "·"
	case CursorSelected:
		return "┃"
	case CursorNone:
	}
	return " "
}

// Palette is a set of colours for one kind of terminal.
type Palette uint8

// The palettes: for a dark background, for a light one, and without colour.
const (
	Dark Palette = iota
	Light
	NoColor
)

// Change is what happened to a line of code.
type Change uint8

// The changes of a line.
const (
	Unchanged Change = iota
	Added
	Deleted
	ModifiedOld
	ModifiedNew
	SplitAdded
	SplitDeleted
	changeCount
)

// Sign returns the mark between a line's numbers and its code.
func (c Change) Sign() string {
	return [...]string{
		Unchanged: " ", Added: "+", Deleted: "-", ModifiedOld: "-", ModifiedNew: "+", SplitAdded: "+", SplitDeleted: "-",
	}[c]
}

// Number returns a line number in width cells, which are empty for 0.
func Number(n, width int) string {
	if n == 0 {
		return strings.Repeat(" ", width)
	}
	return fmt.Sprintf("%*d", width, n)
}

// Theme holds the styles of one frame. Every state they show also has a sign or a text style, so the
// screen reads without colour.
type Theme struct { //nolint:govet // fieldalignment: a few bytes in a value made once
	Meter cells.Meter
	// Text is ordinary text, Quiet what surrounds it, Strong a title, and Focus the rule of the panel with
	// the focus.
	Text, Quiet, Strong, Focus lipgloss.Style
	// Hunk is a hunk header. Plus, Minus and Changed are what was added, removed and modified.
	Hunk, Plus, Minus, Changed lipgloss.Style

	palette Palette
	lines   *[changeCount]lineStyle
	cursor  color.Color
}

type lineStyle struct {
	classes            map[highlight.Class]color.Color
	connector          color.Color
	line, gutter, word lipgloss.Style
}

type colours struct {
	fg, muted, line, accent, soft, hunk, plus, minus    string
	changed, modified, modifiedWord, splitAdd, splitDel string
	linkModified, linkAdd, linkDel                      string
	addLine, addGutter, addWord                         string
	delLine, delGutter, delWord                         string
	syntax, splitSyntax                                 syntaxColours
}

type syntaxColours struct {
	keyword, text, comment, number, function, typeName string
}

func (s syntaxColours) classes() map[highlight.Class]color.Color {
	return map[highlight.Class]color.Color{
		highlight.ClassKeyword: lipgloss.Color(s.keyword), highlight.ClassOperator: lipgloss.Color(s.keyword),
		highlight.ClassString: lipgloss.Color(s.text), highlight.ClassComment: lipgloss.Color(s.comment),
		highlight.ClassNumber: lipgloss.Color(s.number), highlight.ClassFunction: lipgloss.Color(s.function),
		highlight.ClassType: lipgloss.Color(s.typeName),
	}
}

func (p Palette) colours() colours {
	if p == Light {
		syntax := syntaxColours{keyword: "#cf222e", text: "#0a3069", comment: "#5b5e60", number: "#0550ae", function: "#7643d3", typeName: "#953800"}
		split := syntax
		split.keyword = "#b21b24"
		split.function = "#6630c0"
		return colours{
			fg: "#131416", muted: "#5b5e60", line: "#66696b", accent: "#1b6c80", soft: "#e2eff2", hunk: "#f4f6f6",
			plus: "#186a43", minus: "#c4242a", changed: "#92400e", modified: "#ecf0f5", modifiedWord: "#cbd2da",
			splitAdd: "#d3ecdb", splitDel: "#f5d6d6",
			linkModified: "#959da6", linkAdd: "#5fa67a", linkDel: "#d98080",
			addLine: "#eaf6ee", addGutter: "#d3ecdb", addWord: "#b3e0c0",
			delLine: "#fcecec", delGutter: "#f5d6d6", delWord: "#edb0b0",
			syntax: syntax, splitSyntax: split,
		}
	}
	syntax := syntaxColours{keyword: "#ff7b72", text: "#a5d6ff", comment: "#9ea7b3", number: "#79c0ff", function: "#d2a8ff", typeName: "#ffa657"}
	split := syntax
	split.keyword = "#ffb4ae"
	split.comment = "#c0c7cf"
	split.number = "#95ccff"
	split.function = "#dcbaff"
	split.typeName = "#ffb970"
	return colours{
		fg: "#eceef0", muted: "#a2a6ad", line: "#8f949b", accent: "#5fb6c9", soft: "#10262c", hunk: "#191b1f",
		plus: "#3fc07a", minus: "#ef6b6b", changed: "#e5a93b", modified: "#4f5258", modifiedWord: "#66696f",
		splitAdd: "#005523", splitDel: "#5b494a",
		linkModified: "#4f5258", linkAdd: "#005523", linkDel: "#5b494a",
		addLine: "#11241a", addGutter: "#193a27", addWord: "#1d562a",
		delLine: "#28161a", delGutter: "#4a2125", delWord: "#7b2e2d",
		syntax: syntax, splitSyntax: split,
	}
}

// Ink is the colours of a picture, which has no colours of the terminal.
type Ink struct {
	Background, Fill, Line, Text, Muted, Accent, Plus, Minus, Changed color.RGBA
}

// Ink returns the colours of a picture on the background of the terminal, or on black when that is nil.
func (p Palette) Ink(background color.Color) Ink {
	c := p.colours()
	if background == nil {
		background = color.Black
	}
	solid := func(c color.Color) color.RGBA {
		r, g, b, _ := c.RGBA()
		return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff} //nolint:gosec // at most 0xff
	}
	hex := func(text string) color.RGBA { return solid(lipgloss.Color(text)) }
	return Ink{
		Background: solid(background), Fill: hex(c.hunk), Line: hex(c.line), Text: hex(c.fg), Muted: hex(c.muted),
		Accent: hex(c.accent), Plus: hex(c.plus), Minus: hex(c.minus), Changed: hex(c.changed),
	}
}

// New returns the theme for a terminal measured by m.
func New(m cells.Meter, p Palette) Theme {
	plain := lipgloss.NewStyle()
	if p == NoColor {
		quiet := plain.Faint(true)
		var lines [changeCount]lineStyle
		for i := range lines {
			lines[i].word, lines[i].connector = plain.Underline(true), lipgloss.NoColor{}
		}
		lines[Unchanged].gutter = quiet
		return Theme{
			palette: p, Meter: m, Text: plain, Quiet: quiet, Strong: plain.Bold(true), Focus: plain, Hunk: quiet, Plus: plain, Minus: plain, Changed: plain,
			lines: &lines,
		}
	}
	c := p.colours()
	on := func(fg, bg string) lipgloss.Style {
		return plain.Foreground(lipgloss.Color(fg)).Background(lipgloss.Color(bg))
	}
	fg := func(hex string) lipgloss.Style { return plain.Foreground(lipgloss.Color(hex)) }
	ordinary, split := c.syntax.classes(), c.splitSyntax.classes()
	solid := func(bg, word, connector string) lineStyle {
		line := on(c.fg, bg)
		return lineStyle{line: line, gutter: line, word: on(c.fg, word), connector: lipgloss.Color(connector), classes: split}
	}
	modified := solid(c.modified, c.modifiedWord, c.linkModified)
	return Theme{
		palette: p, Meter: m, Text: plain, Quiet: fg(c.muted), Strong: plain.Bold(true), Focus: fg(c.accent),
		Hunk: on(c.muted, c.hunk), Plus: fg(c.plus), Minus: fg(c.minus), Changed: fg(c.changed),
		lines: &[changeCount]lineStyle{
			Unchanged:   {gutter: fg(c.line), classes: ordinary},
			Added:       {line: on(c.fg, c.addLine), gutter: on(c.fg, c.addGutter), word: on(c.fg, c.addWord), classes: ordinary},
			Deleted:     {line: on(c.fg, c.delLine), gutter: on(c.fg, c.delGutter), word: on(c.fg, c.delWord), classes: ordinary},
			ModifiedOld: modified, ModifiedNew: modified,
			SplitAdded: solid(c.splitAdd, c.addWord, c.linkAdd), SplitDeleted: solid(c.splitDel, c.delWord, c.linkDel),
		},
		cursor: lipgloss.Color(c.soft),
	}
}

// Palette returns the colour scheme used for code.
func (t Theme) Palette() Palette { return t.palette }

// Row returns the style of a row at a cursor or in its selection, where base is that of other rows.
func (t Theme) Row(c Cursor, base lipgloss.Style) lipgloss.Style {
	if c == CursorResting {
		return base.Bold(true)
	}
	if c != CursorActive && c != CursorSelected {
		return base
	}
	if _, none := base.GetBackground().(lipgloss.NoColor); none && t.cursor != nil {
		base = base.Background(t.cursor)
	}
	return base.Bold(c == CursorActive || base.GetBold())
}

// Gutter returns the style of a line's number and sign.
func (t Theme) Gutter(c Cursor, change Change) lipgloss.Style {
	return t.Row(c, t.lines[change].gutter)
}

// Line returns the style of a line of code where nothing more is known about the text.
func (t Theme) Line(c Cursor, change Change) lipgloss.Style { return t.Row(c, t.lines[change].line) }

// Connector returns the colour of the marks that join the two sides of a split change. They stand on the
// terminal's own background, where the background of a changed line can be too faint to follow.
func (t Theme) Connector(change Change) color.Color { return t.lines[change].connector }

// Underlined returns base with an underline in the colour of change's connector, and base itself for Unchanged.
func (t Theme) Underlined(base lipgloss.Style, change Change) lipgloss.Style {
	if change == Unchanged {
		return base
	}
	return base.Underline(true).UnderlineSpaces(true).UnderlineColor(t.Connector(change))
}

// Code returns the style of a token in a line.
func (t Theme) Code(c Cursor, change Change, class highlight.Class) lipgloss.Style {
	base := t.lines[change].line
	if fg, ok := t.lines[change].classes[class]; ok {
		base = base.Foreground(fg)
	}
	return t.Row(c, base)
}

// Word returns the style of a changed word in a line. It has no colour for syntax, which would be hard to
// read on a changed word's background.
func (t Theme) Word(c Cursor, change Change) lipgloss.Style { return t.Row(c, t.lines[change].word) }

// Runs cuts a line of code where its syntax or its changed words begin and end. Without spans, all of the text is
// plain.
func (t Theme) Runs(c Cursor, change Change, text string, spans []highlight.Span, changed []worddiff.Range) []cells.Run {
	if len(spans) == 0 {
		spans = []highlight.Span{{Text: text}}
	}
	out := make([]cells.Run, 0, len(spans)+2*len(changed))
	at := 0
	for _, span := range spans {
		rest := span.Text
		for rest != "" {
			n, style := len(rest), t.Code(c, change, span.Class)
			for len(changed) > 0 && changed[0][1] <= at {
				changed = changed[1:]
			}
			if len(changed) > 0 {
				if from, to := changed[0][0], changed[0][1]; from <= at {
					n, style = min(n, to-at), t.Word(c, change)
				} else {
					n = min(n, from-at)
				}
			}
			out = append(out, cells.Run{Text: rest[:n], Style: style})
			rest, at = rest[n:], at+n
		}
	}
	return out
}
