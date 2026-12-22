package tui

import (
	"image/color"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// screen is what the terminal has said about itself. The zero value is for one that says nothing.
type screen struct {
	meter   cells.Meter
	light   bool
	noColor bool
}

// learn reports whether msg is the terminal's answer to a question about itself, and keeps the answer.
func (s *screen) learn(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		s.light = msg.Color != color.Color(nil) && !msg.IsDark()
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

func (s *screen) theme() theme.Theme {
	palette := theme.Dark
	switch {
	case s.noColor:
		palette = theme.NoColor
	case s.light:
		palette = theme.Light
	}
	return theme.New(s.meter, palette)
}
