package tui

import (
	"image"
	"image/color"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diagramview"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// screen is what the terminal has said about itself. The zero value is for one that says nothing.
type screen struct {
	background color.Color // nil when the terminal did not say
	cell       image.Point // the pixels of a cell, zero when the terminal shows no Kitty pictures
	meter      cells.Meter
	noColor    bool
}

// learn reports whether msg is the terminal's answer to a question about itself, and keeps the answer.
func (s *screen) learn(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		s.background = msg.Color
	case tea.ImageSupportMsg:
		s.cell = image.Point{}
		if msg.Protocol == tea.ImageProtocolKitty {
			s.cell = image.Pt(msg.CellWidth, msg.CellHeight)
		}
	case tea.ColorProfileMsg:
		s.noColor = msg.Profile <= colorprofile.ASCII
	case tea.ModeReportMsg:
		if msg.Mode == ansi.ModeUnicodeCore && !msg.Value.IsNotRecognized() {
			s.meter = cells.GraphemeMeter()
		}
	default:
		return false
	}
	return true
}

func (s *screen) palette() theme.Palette {
	switch {
	case s.noColor:
		return theme.NoColor
	case s.background != nil && !tea.BackgroundColorMsg{Color: s.background}.IsDark():
		return theme.Light
	}
	return theme.Dark
}

func (s *screen) theme() theme.Theme { return theme.New(s.meter, s.palette()) }

// surface returns what diagrams are drawn on. Text has no ink, so that a new background does not lay it out again.
func (s *screen) surface() diagramview.Surface {
	if s.cell == (image.Point{}) {
		return diagramview.Surface{Meter: s.meter}
	}
	return diagramview.Surface{Meter: s.meter, Cell: s.cell, Ink: s.palette().Ink(s.background)}
}
