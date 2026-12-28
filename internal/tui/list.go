package tui

import (
	"fmt"

	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func (m *root) listArea() (intro []string, height int) {
	if m.dialog == dialogSymbols {
		intro = m.symbolIntro()
	}
	return intro, max(1, m.dialogHeight()-len(intro))
}

func (m *root) listRows(at, count int, text func(i int) string) (lines []string, position string) {
	intro, height := m.listArea()
	var w rows.Window
	w.Follow(at, height, count)
	lines = w.AppendVisible(intro, at, theme.CursorActive, func(i int, c theme.Cursor) string { return c.Sign() + " " + text(i) })
	if from, to := w.Rows(); to-from < count {
		position = fmt.Sprintf(", %d to %d", from+1, to)
	}
	return lines, position
}
