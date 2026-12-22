package tui

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/diagramview"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// view is what the two panels show.
type view uint8

const (
	viewFiles view = iota
	viewDiagrams
	viewInterface
)

// diagramsView is the state of the diagrams in the root.
type diagramsView struct {
	files   []int             // those that dialogNodeFiles offers, in shown order
	nodes   diagramview.Nodes // in panelList
	drawing diagramview.Drawing
	at      int // the file at the cursor of dialogNodeFiles
	shown   int
	focus   panel
}

// sidewaysStep is the cells that one key press scrolls sideways.
const sidewaysStep = 8

func (m *root) has() content {
	var has content
	if len(m.session.Diagrams) > 0 {
		has |= hasDiagrams
	}
	if len(m.session.Diagrams) > 1 {
		has |= hasSeveralDiagrams
	}
	if len(m.session.Interface) > 0 || m.session.Derives {
		has |= hasInterface
	}
	if has&(hasDiagrams|hasInterface) != 0 {
		has |= hasViews
	}
	if m.sinceOffered {
		has |= hasRound
	}
	if len(m.session.Moved) > 0 && !m.movedClosed {
		has |= hasMoved
	}
	return has
}

// setDiagrams follows a new review.
func (m *root) setDiagrams() {
	if len(m.session.Diagrams) == 0 {
		if m.view == viewDiagrams {
			m.view = viewFiles
		}
		return
	}
	m.showDiagram(m.diagrams.shown)
}

func (m *root) showDiagram(i int) {
	m.diagrams.shown = rows.Clamp(i, len(m.session.Diagrams))
	d := m.session.Diagrams[m.diagrams.shown]
	m.diagrams.nodes.Show(d.Nodes)
	m.diagrams.drawing.Show(d)
}

func (m *root) actInDiagrams(a action) tea.Cmd {
	switch a {
	case actShowFiles:
		m.view = viewFiles
	case actShowDiagrams:
		m.view = viewDiagrams
	case actNextDiagram:
		m.showDiagram(m.diagrams.shown + 1)
	case actPreviousDiagram:
		m.showDiagram(m.diagrams.shown - 1)
	case actOpenNode:
		return m.openNode()
	case actOpenNodeFile:
		m.dialog = dialogNone
		return m.openAt(m.diagrams.files[m.diagrams.at], diffview.Lines{})
	default:
	}
	return nil
}

// openNode shows the file of the node at the cursor, or asks which of several.
func (m *root) openNode() tea.Cmd {
	files := m.diagrams.nodes.Node().Files
	if len(files) == 1 {
		return m.openAt(files[0], diffview.Lines{})
	}
	m.diagrams.files, m.diagrams.at = slices.Clone(files), 0
	m.tree.Sort(m.diagrams.files)
	m.dialog = dialogNodeFiles
	return nil
}

func (m *root) nodesPanel(width int) string {
	nodes := m.session.Diagrams[m.diagrams.shown].Nodes
	return m.title(panelList, " Nodes", fmt.Sprint(len(nodes)), width) + "\n" +
		m.diagrams.nodes.View(m.theme, width, m.cursor(panelList))
}

func (m *root) drawingPanel(width int) string {
	position := fmt.Sprintf("agent's diagram %d of %d", m.diagrams.shown+1, len(m.session.Diagrams))
	return m.title(panelDiff, " "+m.session.Diagrams[m.diagrams.shown].Title, position, width) + "\n" +
		m.diagrams.drawing.View(m.theme)
}

// nodeFilesBox draws the question which file of a node to open.
func (m *root) nodeFilesBox(screen string) string {
	files, height := m.diagrams.files, m.dialogHeight()
	top := rows.Scroll(0, m.diagrams.at, height, len(files))
	var lines []string
	for i := top; i < min(len(files), top+height); i++ {
		cursor := theme.CursorNone
		if i == m.diagrams.at {
			cursor = theme.CursorActive
		}
		lines = append(lines, cursor.Sign()+" "+m.theme.Meter.CutStart(m.session.Files[files[i]].Path(), m.width-6))
	}
	title := m.theme.Meter.Fit("Files in "+m.diagrams.nodes.Node().Label, min(askWidth, m.width-8))
	return m.overlay(screen, trimEnd(title), lines)
}
