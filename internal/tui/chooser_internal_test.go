package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func TestChooserShowsEachReviewAndKeepsTheCursorVisible(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	m := &chooser{theme: theme.New(cells.Meter{}), now: now, choices: []Choice{
		{Source: "last commit", Started: now.Add(-time.Hour)},
		{Source: "main..HEAD", Started: now.Add(-24 * time.Hour)},
	}}
	for range 20 {
		m.choices = append(m.choices, Choice{Source: "uncommitted changes", Started: now})
	}
	m.Update(tea.WindowSizeMsg{Width: 44, Height: 10})
	screen := ansi.Strip(m.frame())
	for _, want := range []string{
		"▸ last commit                  started 09:00",
		"  main..HEAD             started 1 Dec 10:00",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the list has no %q:\n%s", want, screen)
		}
	}
	for range 30 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	screen = ansi.Strip(m.frame())
	if m.cursor != len(m.choices)-1 || !strings.Contains(screen, "▸ uncommitted changes") {
		t.Errorf("at row %d the list is\n%s", m.cursor, screen)
	}
	if n := strings.Count(screen, "\n") + 1; n != 10 {
		t.Errorf("the screen has %d lines, want 10", n)
	}
}

func TestChooserQuitChoosesNothing(t *testing.T) {
	t.Parallel()
	for key, chosen := range map[rune]bool{tea.KeyEnter: true, tea.KeyEscape: false, 'q': false} {
		m := &chooser{theme: theme.New(cells.Meter{}), choices: []Choice{{Source: "last commit"}}}
		press := tea.KeyPressMsg{Code: key}
		if key == 'q' {
			press.Text = "q"
		}
		if _, cmd := m.Update(press); cmd == nil || m.chosen != chosen {
			t.Errorf("%s: chosen = %v, ends = %v; want %v, true", press, m.chosen, cmd != nil, chosen)
		}
	}
}
