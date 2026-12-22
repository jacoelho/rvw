// Package theme is how the terminal UI draws: every style by its role, the signs of each state, and the
// meter of the terminal.
package theme

import (
	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
)

// Viewed is the sign of a viewed file.
const Viewed = "✓"

// Cursor says how a row shows the cursor of its panel.
type Cursor uint8

// The cursors: none, that of a panel without the focus, and that of the panel with it.
const (
	CursorNone Cursor = iota
	CursorResting
	CursorActive
)

// Sign returns the mark in a row's first column.
func (c Cursor) Sign() string {
	switch c {
	case CursorActive:
		return "▸"
	case CursorResting:
		return "·"
	case CursorNone:
	}
	return " "
}

// Theme holds the styles of one frame. Every state they show also has a sign or a text style, so the
// screen reads without colour.
type Theme struct { //nolint:govet // fieldalignment: 8 bytes in a value made once
	Meter cells.Meter
	// Text is ordinary text, Quiet what surrounds it, Strong a title, and Active the row at the cursor.
	Text, Quiet, Strong, Active lipgloss.Style
}

// New returns the theme for a terminal measured by m.
func New(m cells.Meter) Theme {
	plain := lipgloss.NewStyle()
	return Theme{Meter: m, Text: plain, Quiet: plain.Faint(true), Strong: plain.Bold(true), Active: plain.Bold(true)}
}

// Row returns base, or the style of the row at the active cursor.
func (t Theme) Row(c Cursor, base lipgloss.Style) lipgloss.Style {
	if c == CursorActive {
		return t.Active
	}
	return base
}
