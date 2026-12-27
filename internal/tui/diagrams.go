package tui

import (
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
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
	viewPackages
)

// chartPanels is a list of nodes beside the drawing that they are in.
type chartPanels struct {
	drawing diagramview.Drawing
	nodes   diagramview.Nodes // in panelList
	focus   panel
}

// charts returns the panels of the shown view, or nil when the view has no drawing.
func (m *root) charts() *chartPanels { return m.chartsOf(m.view) }

func (m *root) chartsOf(v view) *chartPanels {
	switch v {
	case viewDiagrams:
		return &m.diagrams.chartPanels
	case viewPackages:
		return &m.packages.chartPanels
	case viewFiles, viewInterface:
	}
	return nil
}

type (
	drawingArranged struct {
		err     error
		chart   diagramview.Chart
		of      view
		request int
	}
	drawingLate struct {
		of      view
		request int
	}
)

// arrangeDrawing lays out the drawing of the shown view when it lacks a layout for its size. It runs beside the
// program, because a large diagram takes seconds.
func (m *root) arrangeDrawing() tea.Cmd {
	charts := m.charts()
	if charts == nil {
		return nil
	}
	plan, ok := charts.drawing.Wanted()
	if !ok {
		return nil
	}
	of := m.view
	ctx, request := m.drawingReads[of].begin(m.reads)
	return tea.Batch(func() tea.Msg {
		chart, err := diagramview.Arrange(ctx, plan)
		return drawingArranged{err: err, chart: chart, of: of, request: request}
	}, tea.Tick(loadingDelay, func(time.Time) tea.Msg { return drawingLate{of: of, request: request} }))
}

// followDrawing takes the messages of arrangeDrawing.
func (m *root) followDrawing(msg tea.Msg) {
	switch msg := msg.(type) {
	case drawingArranged:
		if m.drawingReads[msg.of].ends(msg.request) {
			m.chartsOf(msg.of).drawing.Place(msg.chart, msg.err)
		}
	case drawingLate:
		if m.drawingReads[msg.of].awaits(msg.request) {
			m.chartsOf(msg.of).drawing.Late()
		}
	}
}

// diagramsView is the state of the diagrams in the root.
type diagramsView struct {
	chartPanels
	shown int
}

// fileChoice is what dialogFiles offers.
type fileChoice struct {
	of    string // what the files belong to
	files []int  // in shown order
	at    int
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
	if m.session.Packages {
		has |= hasPackages
	}
	if m.packages.graph != nil {
		has |= hasPackageGraph
	}
	if has&(hasDiagrams|hasInterface|hasPackages) != 0 {
		has |= hasViews
	}
	if m.sinceOffered {
		has |= hasRound
	}
	has |= m.hasInDefinitions()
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

func (m *root) stepDiagram(by int) {
	if to := rows.Clamp(m.diagrams.shown+by, len(m.session.Diagrams)); to != m.diagrams.shown {
		m.showDiagram(to)
	}
}

func (m *root) actInDiagrams(a action) tea.Cmd {
	switch a {
	case actShowFiles:
		m.view = viewFiles
	case actShowDiagrams:
		m.view = viewDiagrams
	case actNextDiagram:
		m.stepDiagram(1)
	case actPreviousDiagram:
		m.stepDiagram(-1)
	case actOpenNode:
		return m.openFiles(m.diagrams.nodes.Node())
	default:
	}
	return nil
}

// openFiles shows the file of a node, or asks which of several.
func (m *root) openFiles(node reviewapi.Node) tea.Cmd {
	if len(node.Files) == 1 {
		return m.openAt(node.Files[0], diffview.Lines{})
	}
	m.choice = fileChoice{of: node.Label, files: slices.Clone(node.Files)}
	m.tree.Sort(m.choice.files)
	m.dialog = dialogFiles
	return nil
}

func (m *root) openChosenFile() tea.Cmd {
	m.dialog = dialogNone
	return m.openAt(m.choice.files[m.choice.at], diffview.Lines{})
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

// filesBox draws the question which of several files to open.
func (m *root) filesBox(screen string) string {
	files, height := m.choice.files, m.dialogHeight()
	top := rows.Scroll(0, m.choice.at, height, len(files))
	var lines []string
	for i := top; i < min(len(files), top+height); i++ {
		cursor := theme.CursorNone
		if i == m.choice.at {
			cursor = theme.CursorActive
		}
		lines = append(lines, cursor.Sign()+" "+m.theme.Meter.CutStart(m.session.Files[files[i]].Path(), m.width-6))
	}
	return m.overlay(screen, m.boxTitle("Files in "+m.choice.of), lines)
}

// boxTitle returns the title of a window, cut to fit it.
func (m *root) boxTitle(title string) string {
	return trimEnd(m.theme.Meter.Fit(title, min(askWidth, m.width-8)))
}
