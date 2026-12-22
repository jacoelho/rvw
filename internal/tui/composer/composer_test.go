package composer_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/composer"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func open(t *testing.T, text string) *composer.Model {
	t.Helper()
	m, err := composer.New("Edit comment", text)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func view(m *composer.Model, height int) string {
	m.Resize(cells.Meter{}, 20, height)
	return ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark), theme.CursorActive))
}

func TestOpeningChangesOnlyTabs(t *testing.T) {
	t.Parallel()
	m := open(t, "\tif x {\n\t\treturn\n\t}")
	if got, want := m.Text(), "    if x {\n        return\n    }"; got != want {
		t.Errorf("Text = %q, want %q", got, want)
	}
	if m.Changed() {
		t.Error("an editor that was only opened reports a change")
	}
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if !m.Changed() {
		t.Error("typed text is not reported as a change")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.Changed() {
		t.Error("text that is the same again is reported as a change")
	}
}

func TestTextThatWouldChangeIsRefused(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"a control character": "red \x1b[31m",
		"a carriage return":   "one\r\ntwo",
		"too many lines":      strings.Repeat("x\n", 20_000),
	} {
		if _, err := composer.New("Edit comment", text); !errors.Is(err, composer.ErrUnsupported) {
			t.Errorf("a text with %s gives %v", name, err)
		}
	}
}

func TestBoxGrowsWithItsTextUpToTheHeight(t *testing.T) {
	t.Parallel()
	m := open(t, "")
	want := strings.Join([]string{
		"╭ Edit comment ─────",
		"│                   ",
		"│                   ",
		"│                   ",
		"╰───────────────────",
	}, "\n")
	if got := view(m, 8); got != want {
		t.Errorf("an empty editor is\n%s\nwant\n%s", got, want)
	}
	m.Update(tea.PasteMsg{Content: "one\ntwo\nthree\nfour\nfive\nsix\nseven"})
	got := view(m, 8)
	if lines := strings.Count(got, "\n") + 1; lines != 8 || m.Rows() != 8 {
		t.Errorf("seven lines take %d rows, and Rows is %d, want 8:\n%s", lines, m.Rows(), got)
	}
	if !strings.Contains(got, "│ seven") || strings.Contains(got, "│ one") {
		t.Errorf("the box does not show the end of the text, where the cursor is:\n%s", got)
	}
	if x, y := m.Cursor(); x != 7 || y != 6 {
		t.Errorf("Cursor = %d, %d, want the end of the last line at 7, 6", x, y)
	}
}

func TestNoticeStaysUntilTheNextEdit(t *testing.T) {
	t.Parallel()
	m := open(t, "text")
	m.Notify("Not saved: the server is gone")
	if got := view(m, 10); !strings.Contains(got, "│ Not saved: the") || !strings.Contains(got, "│ server is gone") {
		t.Errorf("the notice is not shown whole:\n%s", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := view(m, 10); strings.Contains(got, "Not saved") {
		t.Errorf("the notice stays after an edit:\n%s", got)
	}
}
