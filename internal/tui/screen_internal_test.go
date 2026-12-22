package tui

import (
	"image/color"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/theme"
)

func addedLine(s *screen) color.Color {
	return s.theme().Line(theme.CursorNone, theme.Added).GetBackground()
}

func TestTerminalWithoutAnswerGetsDarkColours(t *testing.T) {
	t.Parallel()
	colours := []color.Color{}
	for _, msg := range []tea.Msg{
		nil, tea.BackgroundColorMsg{}, tea.BackgroundColorMsg{Color: color.Black}, tea.BackgroundColorMsg{Color: color.White},
	} {
		var s screen
		s.learn(msg)
		colours = append(colours, addedLine(&s))
	}
	if dark := []color.Color{colours[2], colours[2], colours[2]}; !slices.Equal(colours[:3], dark) {
		t.Errorf("the added line's background is %v without an answer, want %v", colours[:2], colours[2])
	}
	if colours[3] == colours[2] {
		t.Errorf("the added line's background is %v on black and on white", colours[3])
	}
}
