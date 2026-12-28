package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diagramview"
	"github.com/jacoelho/rvw/internal/tui/importgraph"
	"github.com/jacoelho/rvw/internal/tui/rows"
)

// packagesView is the state of the Packages view in the root (REQ-PKG-006).
type packagesView struct { //nolint:govet // fieldalignment: grouped by what the fields are about; there is one
	chartPanels                    // the focus is panelList without a graph
	graph       *importgraph.Graph // nil until rvw has derived it
	missing     string             // why there is no graph
	measured    neighbourLayout
	longest     int
	listed      []packageRow     // the rows of nodes
	drawn       int              // the row in drawing, or none
	at          int              // the row at the cursor of dialogNeighbours
	side        importgraph.Side // that it lists
	asked       bool             // the graph is requested, or shown
	again       bool             // the last reply is not the final one
}

type neighbourLayout struct {
	pkg, width int
	side       importgraph.Side
	meter      cells.Meter
}

// packageRow is a row of the list: a package, or below it an import that it gained or lost.
type packageRow struct {
	imported importgraph.Neighbour // the zero value in the row of the package itself
	pkg      int
}

const derivingPackages = "rvw is reading the imports…"

func newPackagesView() packagesView { return packagesView{missing: derivingPackages, drawn: none} }

// loadPackages requests the graph when its view shows for the first time.
func (m *root) loadPackages() tea.Cmd {
	if !m.loaded || m.view != viewPackages || m.packages.asked {
		return nil
	}
	m.packages.asked = true
	return ask(m, &m.packagesRead, m.generation.Packages, m.showPackages)
}

func (m *root) showPackages(graph reviewapi.PackageGraph, err error) tea.Cmd {
	v := &m.packages
	v.again = err != nil || graph.State == reviewapi.PackagesRunning
	switch {
	case err != nil:
		v.missing = "The packages could not be loaded: " + err.Error()
		return m.readFailed(err)
	case graph.State == reviewapi.PackagesRunning:
		v.missing = derivingPackages
	case graph.State == reviewapi.PackagesFailed:
		v.missing = "rvw could not read the imports: " + graph.Error
	case len(graph.Start) == 0:
		v.missing = "No package changed."
	default:
		v.graph = importgraph.New(graph)
		for _, p := range graph.Start {
			v.listed = append(v.listed, packageRow{pkg: p})
			for _, n := range v.graph.Neighbours(p, importgraph.Imports) {
				if n.Change != "" {
					v.listed = append(v.listed, packageRow{pkg: p, imported: n})
				}
			}
		}
		v.list(0)
	}
	return nil
}

// list shows the listed rows with the cursor on one of them.
func (v *packagesView) list(at int) {
	nodes := make([]diagramview.PathNode, len(v.listed))
	for i, row := range v.listed {
		if im := row.imported; im.Change != "" {
			nodes[i].Lead = "  → "
			nodes[i].Label, nodes[i].Change = importgraph.Name(v.graph.Package(im.Package)), string(im.Change)
		} else {
			nodes[i].Node = v.graph.Node(row.pkg)
		}
	}
	v.nodes.ShowPaths(nodes)
	v.nodes.Move(at)
}

// selected returns the package at the cursor of the list, or above it for an import. It needs a graph.
func (v *packagesView) selected() int { return v.listed[v.nodes.At()].pkg }

// choose selects a package, which joins the list when it is not there.
func (v *packagesView) choose(p int) {
	row := packageRow{pkg: p}
	at := slices.Index(v.listed, row)
	if at < 0 {
		at = len(v.listed)
		v.listed = append(v.listed, row)
	}
	v.list(at)
}

func (v *packagesView) neighbours() []importgraph.Neighbour {
	return v.graph.Neighbours(v.selected(), v.side)
}

func (m *root) resizePackages() {
	v := &m.packages
	v.nodes.Resize(m.body())
	if v.graph == nil {
		return
	}
	layout := neighbourLayout{v.selected(), m.width - 8, v.side, m.theme.Meter}
	if m.dialog == dialogNeighbours && layout != v.measured {
		v.measured, v.longest = layout, 0
		for _, n := range v.neighbours() {
			text := layout.text(v.graph.Package(n.Package), n.Change)
			v.longest = max(v.longest, layout.meter.Width(text))
			if v.longest >= layout.width {
				v.longest = layout.width
				break
			}
		}
	}
	if at := v.nodes.At(); at != v.drawn {
		v.drawn = at
		diagram, drawnAt := v.graph.Diagram(v.selected())
		v.drawing.Show(diagram)
		v.drawing.Describe(0)
		v.drawing.Beside(besideSelected(diagram, drawnAt, v.listed[at].imported))
	}
	v.drawing.Resize(m.screen.surface(), m.diffWidth(), m.body())
}

// besideSelected returns the node to show with the first one: the import at the cursor when it is drawn, or else
// the first changed import, or none.
func besideSelected(d reviewapi.Diagram, drawnAt map[int]int, imported importgraph.Neighbour) int {
	if node, ok := drawnAt[imported.Package]; ok && imported.Change != "" {
		return node
	}
	i := slices.IndexFunc(d.Edges, func(e reviewapi.Edge) bool { return e.Change != "" })
	if i < 0 {
		return none
	}
	return max(d.Edges[i].From, d.Edges[i].To)
}

func (m *root) actInPackages(a action) tea.Cmd {
	v := &m.packages
	switch a {
	case actShowPackages:
		m.view = viewPackages
	case actOpenPackage:
		return m.openFiles(v.nodes.Node())
	case actNeighbours:
		v.at, v.side = 0, importgraph.Importers
		if len(v.neighbours()) == 0 {
			v.side = importgraph.Imports
		}
		m.dialog = dialogNeighbours
	case actOtherNeighbours:
		v.at, v.side = 0, importgraph.Imports-v.side
	case actOpenNeighbour:
		if list := v.neighbours(); len(list) > 0 {
			m.dialog = dialogNone
			v.choose(list[v.at].Package)
		}
	default:
	}
	return nil
}

func (m *root) packagesPanel(width int) string {
	v := &m.packages
	if v.graph == nil {
		return m.title(panelList, " Packages", "", width) + "\n" + m.theme.Quiet.Render(strings.Join(rows.Fill(m.missingLines(width), width, m.body()), "\n"))
	}
	return m.title(panelList, " Packages", fmt.Sprintf("%d changed", v.graph.Changed()), width) + "\n" +
		v.nodes.View(m.theme, width, m.cursor(panelList))
}

// missingLines says in lines of the list why there is no graph.
func (m *root) missingLines(width int) []string {
	lines := m.theme.Meter.Wrap(m.packages.missing, width-2)
	for i, line := range lines {
		lines[i] = m.theme.Meter.Fit(" "+line, width)
	}
	return lines[:min(len(lines), m.body())]
}

func (m *root) packagePanel(width int) string {
	v := &m.packages
	if v.graph == nil {
		return m.title(panelDiff, "", "derived by rvw", width) + "\n" + blank(width, m.body())
	}
	p := v.selected()
	about := fmt.Sprintf("  imported by %s, imports %s", v.graph.Count(p, importgraph.Importers), v.graph.Count(p, importgraph.Imports))
	right := "derived by rvw"
	room := width - m.theme.Meter.Width(about+right) - 2
	name := " " + m.theme.Meter.CutStart(importgraph.Name(v.graph.Package(p)), max(minPath, room-1))
	return m.title(panelDiff, name+about, right, width) + "\n" + v.drawing.View(m.theme)
}

// neighboursBox draws the list of all packages on one side of the selected one.
func (m *root) neighboursBox(screen string) string {
	v := &m.packages
	list, name := v.neighbours(), importgraph.Name(v.graph.Package(v.selected()))
	title := fmt.Sprintf("%d %s of ", len(list), v.side.Of(len(list)))
	if len(list) == 0 {
		return m.overlay(screen, m.boxTitle(title+name, ""), []string{"None."})
	}
	most, longest := m.width-4, v.longest
	lines, position := listRows(v.at, m.dialogHeight(), len(list), func(i int) string {
		n := list[i]
		p := v.graph.Package(n.Package)
		mark := diagramview.Mark(m.theme, string(cmp.Or(n.Change, p.Change)))
		return mark + m.theme.Meter.Fit(v.measured.text(p, n.Change), longest)
	})
	title += m.theme.Meter.CutStart(name, max(1, most-2-m.theme.Meter.Width(title+position))) + position
	width := min(most, max(m.theme.Meter.Width(title)+2, longest+4))
	for i := range lines {
		lines[i] += strings.Repeat(" ", width-longest-4)
	}
	return m.box(screen, title, lines, width)
}

func (l neighbourLayout) text(p reviewapi.GoPackage, change reviewapi.PackageChange) string {
	var about string
	switch {
	case change != "" && p.Change != "":
		about = "  import " + string(change) + ", package " + string(p.Change)
	case change != "":
		about = "  import " + string(change)
	case p.Change != "":
		about = "  package " + string(p.Change)
	}
	return l.meter.CutStart(importgraph.Name(p), max(minPath, l.width-l.meter.Width(about))) + about
}
