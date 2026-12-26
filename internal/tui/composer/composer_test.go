package composer_test

import (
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
	return composer.New("Edit comment", text)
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

func TestTextThatTheEditorCannotHoldIsReducedAndTheHumanIsTold(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ text, want string }{
		"a control character": {"red \x1b[31m!", "red [31m!"},
		"too many lines":      {strings.Repeat("x\n", 20_000), strings.Repeat("x\n", 9_999) + "x"},
	} {
		m := open(t, c.text)
		if got := m.Text(); got != c.want {
			t.Errorf("%s: Text has %d bytes, want %d", name, len(got), len(c.want))
		}
		if m.Changed() {
			t.Errorf("%s: an editor that was only opened reports a change", name)
		}
		if got := view(m, 12); !strings.Contains(got, "keeps only") {
			t.Errorf("%s: no notice says that text is left out:\n%s", name, got)
		}
		m.Notify("Not saved: the server is gone")
		m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		if got := view(m, 12); !strings.Contains(got, "keeps only") {
			t.Errorf("%s: after a key no notice says that text is left out:\n%s", name, got)
		}
	}
}

func TestWindowsLineEndsBecomeNewlines(t *testing.T) {
	t.Parallel()
	m := open(t, "one\r\ntwo")
	if got := m.Text(); got != "one\ntwo" {
		t.Errorf("Text = %q", got)
	}
	if got := view(m, 12); strings.Contains(got, "keeps only") {
		t.Errorf("a notice says that text is left out:\n%s", got)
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
