package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// Choice is a running review that the user can choose.
type Choice struct {
	Started time.Time
	Source  string
}

// Choose lets the user pick one of choices and returns its index. It is false when the user quits. It
// restores the terminal before it returns.
func Choose(ctx context.Context, t Terminal, choices []Choice) (int, bool, error) {
	m := &chooser{theme: theme.New(cells.Meter{}), choices: choices, now: time.Now()}
	if err := runProgram(ctx, t, m); err != nil {
		return 0, false, err
	}
	return m.cursor, m.chosen, nil
}

type chooser struct {
	now     time.Time
	theme   theme.Theme
	choices []Choice
	cursor  int
	top     int
	width   int
	height  int
	chosen  bool
}

func (m *chooser) Init() tea.Cmd { return nil }

func (m *chooser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ModeReportMsg:
		if msg.Mode == ansi.ModeUnicodeCore && !msg.Value.IsNotRecognized() {
			m.theme = theme.New(cells.GraphemeMeter())
		}
	case tea.KeyPressMsg:
		return m, m.act(resolve(modeChooser, msg.String()))
	}
	return m, nil
}

func (m *chooser) act(a action) tea.Cmd {
	switch a { //nolint:exhaustive // the other actions have no key in modeChooser
	case actUp:
		m.cursor = rows.Clamp(m.cursor-1, len(m.choices))
	case actDown:
		m.cursor = rows.Clamp(m.cursor+1, len(m.choices))
	case actChoose:
		m.chosen = true
		return tea.Quit
	case actQuit:
		return tea.Quit
	}
	return nil
}

func (m *chooser) View() tea.View {
	v := tea.NewView(m.frame())
	v.AltScreen = true
	return v
}

func (m *chooser) frame() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if text, small := tooSmall(m.width, m.height); small {
		return m.theme.Text.Render(m.theme.Meter.Fit(text, m.width))
	}
	fit := func(text string) string { return m.theme.Meter.Fit(text, m.width) }
	lines := []string{
		m.theme.Text.Render(fit(" rvw  " + plural(len(m.choices), "review") + " of this worktree")),
		m.theme.Strong.Render(fit(" Choose a review")),
		m.theme.Text.Render(strings.Repeat("━", m.width)),
	}
	height := m.height - chrome
	m.top = rows.Scroll(m.top, m.cursor, height, len(m.choices))
	for i := m.top; i < min(len(m.choices), m.top+height); i++ {
		cursor := theme.CursorNone
		if i == m.cursor {
			cursor = theme.CursorActive
		}
		c := m.choices[i]
		left := cursor.Sign() + " " + c.Source
		right := "started " + clock(c.Started, m.now)
		room := m.width - m.theme.Meter.Width(right) - 1
		lines = append(lines, m.theme.Row(cursor, m.theme.Text).Render(m.theme.Meter.Fit(left, room)+m.theme.Meter.Label(" "+right)))
	}
	for len(lines) < m.height-1 {
		lines = append(lines, fit(""))
	}
	return strings.Join(append(lines, m.theme.Quiet.Render(fit(" "+hints(modeChooser, m.width-1)))), "\n")
}

// clock writes t in the zone of now, with the date when t is on another day.
func clock(t, now time.Time) string {
	t = t.In(now.Location())
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}
