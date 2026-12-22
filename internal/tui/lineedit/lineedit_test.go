package lineedit_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/lineedit"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func typed(text string) *lineedit.Model {
	m := lineedit.New()
	for _, r := range text {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestFieldShowsTheTextAroundItsCursor(t *testing.T) {
	th := theme.New(cells.Meter{}, theme.Dark)
	tests := []struct {
		name, text string
		back       int
		want       string
		cursor     int
	}{
		{"empty", "", 0, "hint    ", 0},
		{"short", "abc", 0, "abc     ", 3},
		{"full, with the cursor after it", "abcdefgh", 0, "bcdefgh ", 7},
		{"long, at its end", "abcdefghijkl", 0, "fghijkl ", 7},
		{"long, at its start", "abcdefghijkl", 12, "abcdefg…", 0},
		{"wide characters", "世界世界世界", 0, "界世界  ", 6},
		{"accents", strings.Repeat("e\xcc\x81", 9), 1, strings.Repeat("e\xcc\x81", 8), 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := typed(tt.text)
			for range tt.back {
				m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
			}
			if got := ansi.Strip(m.View(th, 8, "hint")); got != tt.want {
				t.Errorf("View = %q, want %q", got, tt.want)
			}
			if got := m.Cursor(th.Meter, 8); got != tt.cursor {
				t.Errorf("Cursor = %d, want %d", got, tt.cursor)
			}
		})
	}
}

func TestUpdateReportsOnlyAnotherText(t *testing.T) {
	m := typed("ab")
	if m.Update(tea.KeyPressMsg{Code: tea.KeyLeft}) {
		t.Error("moving the cursor counts as another text")
	}
	if !m.Update(tea.PasteMsg{Content: "x\ny"}) {
		t.Error("a paste does not count as another text")
	}
	if got := m.Text(); strings.Contains(got, "\n") || !strings.HasPrefix(got, "ax") {
		t.Errorf("Text = %q after pasting two lines", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	if got := m.Text(); !strings.HasSuffix(got, "b") {
		t.Errorf("ctrl+k deleted text: %q", got)
	}
}
