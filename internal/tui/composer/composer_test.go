package composer_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/composer"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func open(text string) *composer.Model {
	return composer.New("Edit comment", text)
}

func view(m *composer.Model, height int) string {
	m.Resize(cells.GraphemeMeter(), 20, height)
	return ansi.Strip(m.View(theme.New(cells.GraphemeMeter(), theme.Dark), theme.CursorActive))
}

func TestOpeningChangesOnlyTabs(t *testing.T) {
	t.Parallel()
	m := open("\tif x {\r\n\t\treturn \x1b[31m\n\t}")
	view(m, 10)
	if got, want := m.Text(), "    if x {\r\n        return \x1b[31m\n    }"; got != want {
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

func TestPastedTabsBecomeSpaces(t *testing.T) {
	t.Parallel()
	m := open("")
	m.Update(tea.PasteMsg{Content: "a\n\tb"})
	if got, want := m.Text(), "a\n    b"; got != want {
		t.Errorf("Text = %q, want %q", got, want)
	}
}

// inside returns the lines of text in the box, without the space after them.
func inside(m *composer.Model, height int) []string {
	lines := strings.Split(view(m, height), "\n")
	var out []string
	for _, l := range lines[1 : len(lines)-1] {
		out = append(out, strings.TrimRight(strings.TrimPrefix(l, "│ "), " "))
	}
	return out
}

const family = "👨‍👩‍👧"

func TestTextIsWrappedWithTheCursorInIt(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, text string
		lines      []string
		x, y       int
	}{
		{"a full line", "12345678901234567", []string{"12345678901234567"}, 17, 0},
		{"one more character", "123456789012345678", []string{"12345678901234567", "8"}, 1, 1},
		{"a space after a full line", "12345678901234567 ", []string{"12345678901234567"}, 0, 1},
		{"a word that does not fit", "one two three four", []string{"one two three", "four"}, 4, 1},
		{"spaces at the start", "   one two three four", []string{"   one two three", "four"}, 4, 1},
		{"wide characters", "世界世界世界世界世界", []string{"世界世界世界世界", "世界"}, 4, 1},
		{"emoji sequences", strings.Repeat(family, 9), []string{strings.Repeat(family, 8), family}, 2, 1},
		{"accents", strings.Repeat("e\xcc\x81", 18), []string{strings.Repeat("e\xcc\x81", 17), "e\xcc\x81"}, 1, 1},
		{"tabs", "\t\tx", []string{"        x"}, 9, 0},
		{"a control character", "a\x1b[31m", []string{"a<U+001B>[31m"}, 13, 0},
		{"line ends of two bytes", "one\r\ntwo\r\n", []string{"one", "two"}, 0, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := open(tt.text)
			want := append(tt.lines, "", "", "")[:max(3, len(tt.lines))]
			if got := inside(m, 10); !slices.Equal(got, want) {
				t.Errorf("the box has %q, want %q", got, want)
			}
			if x, y := m.Cursor(); x != tt.x+2 || y != tt.y+1 {
				t.Errorf("Cursor = %d, %d, want %d, %d", x, y, tt.x+2, tt.y+1)
			}
		})
	}
}

func TestUpAndDownKeepTheCell(t *testing.T) {
	t.Parallel()
	press := func(m *composer.Model, code rune, mod tea.KeyMod) (x, y int) {
		m.Update(tea.KeyPressMsg{Code: code, Mod: mod})
		view(m, 20)
		x, y = m.Cursor()
		return x - 2, y - 1
	}
	m := open("one two three four five\nab\r\n世界世界世界")
	view(m, 20)
	for i, want := range []struct {
		code rune
		mod  tea.KeyMod
		x, y int
	}{
		{tea.KeyLeft, 0, 10, 3},
		{tea.KeyUp, 0, 2, 2},
		{tea.KeyUp, 0, 9, 1},
		{tea.KeyUp, 0, 10, 0},
		{tea.KeyUp, 0, 10, 0},
		{tea.KeyRight, 0, 11, 0},
		{tea.KeyDown, 0, 9, 1},
		{'n', tea.ModCtrl, 2, 2},
		{tea.KeyDown, 0, 10, 3},
		{'p', tea.ModCtrl, 2, 2},
		{tea.KeyHome, tea.ModCtrl, 0, 0},
		{tea.KeyEnd, tea.ModCtrl, 12, 3},
		{tea.KeyPgUp, 0, 12, 0},
	} {
		if x, y := press(m, want.code, want.mod); x != want.x || y != want.y {
			t.Fatalf("after key %d the cursor is at %d, %d, want %d, %d", i, x, y, want.x, want.y)
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got, want := m.Text(), "one two thre\ne four five\nab\r\n世界世界世界"; got != want {
		t.Errorf("Enter made %q, want %q", got, want)
	}
}

func TestBoxScrollsToTheCursor(t *testing.T) {
	t.Parallel()
	m := open("1\n2\n3\n4\n5\n6")
	if got, want := inside(m, 6), []string{"3", "4", "5", "6"}; !slices.Equal(got, want) {
		t.Fatalf("the box has %q, want %q", got, want)
	}
	for range 4 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	}
	if got, want := inside(m, 6), []string{"2", "3", "4", "5"}; !slices.Equal(got, want) {
		t.Errorf("after four lines up the box has %q, want %q", got, want)
	}
	if _, y := m.Cursor(); y != 1 {
		t.Errorf("the cursor is on row %d, want 1", y)
	}
}

func TestBoxGrowsWithItsTextUpToTheHeight(t *testing.T) {
	t.Parallel()
	m := open("")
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
	m := open("text")
	m.Notify("Not saved: the server is gone")
	if got := view(m, 10); !strings.Contains(got, "│ Not saved: the") || !strings.Contains(got, "│ server is gone") {
		t.Errorf("the notice is not shown whole:\n%s", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := view(m, 10); strings.Contains(got, "Not saved") {
		t.Errorf("the notice stays after an edit:\n%s", got)
	}
}
