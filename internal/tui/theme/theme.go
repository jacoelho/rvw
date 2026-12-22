// Package theme is how the terminal UI draws: every style by its role, the signs of each state, and the
// meter of the terminal.
package theme

import (
	"image/color"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/tui/cells"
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
)

// Theme holds the styles of one frame. Every state they show also has a sign or a text style, so the
// screen reads without colour.
type Theme struct { //nolint:govet // fieldalignment: a few bytes in a value made once
	Meter cells.Meter
	// Text is ordinary text, Quiet what surrounds it, Strong a title, and Focus the rule of the panel with
	// the focus.
	Text, Quiet, Strong, Focus cells.Style
	// Hunk is a hunk header. Plus, Minus and Changed are what was added, removed and modified.
	Hunk, Plus, Minus, Changed cells.Style

	lines, gutters, words [3]cells.Style // by Change
	classes               map[highlight.Class]color.Color
	cursor                color.Color
}

// rgb is a colour as 0xrrggbb.
type rgb uint32

// RGBA makes rgb a color.Color.
func (c rgb) RGBA() (r, g, b, a uint32) {
	return uint32(c>>16) * 0x101, uint32(c>>8&0xff) * 0x101, uint32(c&0xff) * 0x101, 0xffff
}

type colours struct {
	fg, muted, line, accent, soft, hunk, plus, minus   rgb
	changed                                            rgb
	addLine, addGutter, addWord                        rgb
	delLine, delGutter, delWord                        rgb
	keyword, text, comment, number, function, typeName rgb
}

func (p Palette) colours() colours {
	if p == Light {
		return colours{
			fg: 0x131416, muted: 0x5b5e60, line: 0x66696b, accent: 0x1b6c80, soft: 0xe2eff2, hunk: 0xf4f6f6,
			plus: 0x186a43, minus: 0xc4242a, changed: 0x92400e,
			addLine: 0xeaf6ee, addGutter: 0xd3ecdb, addWord: 0xb3e0c0,
			delLine: 0xfcecec, delGutter: 0xf5d6d6, delWord: 0xedb0b0,
			keyword: 0xcf222e, text: 0x0a3069, comment: 0x5b5e60, number: 0x0550ae, function: 0x7643d3, typeName: 0x953800,
		}
	}
	return colours{
		fg: 0xeceef0, muted: 0xa2a6ad, line: 0x8f949b, accent: 0x5fb6c9, soft: 0x10262c, hunk: 0x191b1f,
		plus: 0x3fc07a, minus: 0xef6b6b, changed: 0xe5a93b,
		addLine: 0x11241a, addGutter: 0x193a27, addWord: 0x1d562a,
		delLine: 0x28161a, delGutter: 0x4a2125, delWord: 0x7b2e2d,
		keyword: 0xff7b72, text: 0xa5d6ff, comment: 0x9ea7b3, number: 0x79c0ff, function: 0xd2a8ff, typeName: 0xffa657,
	}
}

// New returns the theme for a terminal measured by m.
func New(m cells.Meter, p Palette) Theme {
	var plain cells.Style
	strong := cells.Style{Bold: true}
	if p == NoColor {
		quiet, word := cells.Style{Faint: true}, cells.Style{Underline: true}
		return Theme{
			Meter: m, Text: plain, Quiet: quiet, Strong: strong, Focus: plain, Hunk: quiet, Plus: plain, Minus: plain, Changed: plain,
			gutters: [3]cells.Style{Unchanged: quiet}, words: [3]cells.Style{Unchanged: word, Added: word, Deleted: word},
		}
	}
	c := p.colours()
	on := func(fg, bg rgb) cells.Style { return cells.Style{Foreground: fg, Background: bg} }
	fg := func(c rgb) cells.Style { return cells.Style{Foreground: c} }
	return Theme{
		Meter: m, Text: plain, Quiet: fg(c.muted), Strong: strong, Focus: fg(c.accent),
		Hunk: on(c.muted, c.hunk), Plus: fg(c.plus), Minus: fg(c.minus), Changed: fg(c.changed),
		lines:   [3]cells.Style{Unchanged: plain, Added: on(c.fg, c.addLine), Deleted: on(c.fg, c.delLine)},
		gutters: [3]cells.Style{Unchanged: fg(c.line), Added: on(c.fg, c.addGutter), Deleted: on(c.fg, c.delGutter)},
		words:   [3]cells.Style{Unchanged: plain, Added: on(c.fg, c.addWord), Deleted: on(c.fg, c.delWord)},
		cursor:  c.soft,
		classes: map[highlight.Class]color.Color{
			highlight.ClassKeyword: c.keyword, highlight.ClassOperator: c.keyword,
			highlight.ClassString: c.text, highlight.ClassComment: c.comment,
			highlight.ClassNumber: c.number, highlight.ClassFunction: c.function,
			highlight.ClassType: c.typeName,
		},
	}
}

// Row returns the style of a row at a cursor or in its selection, where base is that of other rows.
func (t Theme) Row(c Cursor, base cells.Style) cells.Style {
	if c == CursorResting {
		base.Bold = true
		return base
	}
	if c != CursorActive && c != CursorSelected {
		return base
	}
	if base.Background == nil {
		base.Background = t.cursor
	}
	base.Bold = base.Bold || c == CursorActive
	return base
}

// Gutter returns the style of a line's number and sign.
func (t Theme) Gutter(c Cursor, change Change) cells.Style { return t.Row(c, t.gutters[change]) }

// Line returns the style of a line of code where nothing more is known about the text.
func (t Theme) Line(c Cursor, change Change) cells.Style { return t.Row(c, t.lines[change]) }

// Code returns the style of a token in a line.
func (t Theme) Code(c Cursor, change Change, class highlight.Class) cells.Style {
	base := t.lines[change]
	if fg, ok := t.classes[class]; ok {
		base.Foreground = fg
	}
	return t.Row(c, base)
}

// Word returns the style of a changed word in a line. It has no colour for syntax, which would be hard to
// read on a changed word's background.
func (t Theme) Word(c Cursor, change Change) cells.Style { return t.Row(c, t.words[change]) }
