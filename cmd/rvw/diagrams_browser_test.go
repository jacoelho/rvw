//go:build darwin

package main

import (
	"fmt"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	diagramShown = `(document.querySelector(".diagram-view:not([hidden]) .diagram-title")?.textContent ?? "")`
	railChosen   = `(document.querySelector('.rail-item[aria-selected="true"]')?.dataset.view ?? "")`
	diagramItems = `JSON.stringify([...document.querySelectorAll(".diagram-item")].map((b) => (b.getAttribute("aria-current") === "true" ? "*" : "") + b.textContent))`
	nodeAt       = `[...document.querySelectorAll(".diagram-view:not([hidden]) g.pele-node")].find((g) => g.querySelector(".pele-label").textContent.startsWith(%s))`
)

// diagramsSeed has two diagrams; the first has a cycle, a node without files, nodes naming one
// and three files, and markup in a label, a note and an edge label.
const diagramsSeed = `{"steps":[{"title":"S","files":["d.txt","b.txt"]}],
	"diagrams":[
	{"title":"Flow","note":"<i>how</i>","nodes":[
		{"id":"m","label":"<b>M</b>","note":"<i>n</i>"},
		{"id":"one","label":"One","files":["a.txt"]},
		{"id":"three","label":"Three","files":["c.txt","b.txt","d.txt"]}],
	 "edges":[{"from":"one","to":"three","label":"<script>x</script>"},{"from":"three","to":"m"},{"from":"m","to":"one","label":"back"}]},
	{"title":"Second","nodes":[{"id":"x","label":"X","files":["c.txt"]}],"edges":[]}]}`

func nodeExpr(label string) string {
	return fmt.Sprintf(nodeAt, jsString(label))
}

// TestBrowserDiagrams covers AC-NAV-006.
func TestBrowserDiagrams(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for _, f := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		w.write(f, "base\n")
	}
	w.commit("base")
	for _, f := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		w.write(f, "edited\n")
	}
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", diagramsSeed))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()

	pg.waitTrue("the page opens on the first diagram", diagramShown+` === "Flow"`)
	if got := pg.text(diagramItems); got != `["*Flow","Second"]` {
		pg.fatalf("diagram list = %s", got)
	}
	if !pg.bool(`JSON.stringify([...document.querySelectorAll(".rail-item")].map((b) => b.dataset.view + ":" + b.getAttribute("aria-selected"))) === '["diagrams:true","files:false"]'`) {
		pg.fatalf("the Diagrams tab is not first and chosen, before Files")
	}
	if !pg.bool(`document.querySelector(".diagram-view .step-agent") !== null && document.querySelector(".diagram-note").textContent === "<i>how</i>"`) {
		pg.fatalf("the diagram lacks the agent's mark or its note as text")
	}
	if !pg.bool(`document.querySelector(".diagram-view b, .diagram-view i, .diagram-view script") === null`) {
		pg.fatalf("seed markup was rendered as elements")
	}
	if !pg.bool(`document.querySelectorAll(".diagram-view g.pele-node").length === 3 && document.querySelectorAll(".diagram-view g.pele-edge").length === 3`) {
		pg.fatalf("not every node and edge is drawn")
	}
	if !pg.bool(`[...document.querySelectorAll(".diagram-view .pele-edge-label")].map((l) => l.textContent).sort().join() === "<script>x</script>,back"`) {
		pg.fatalf("edge labels are not drawn as text")
	}
	if !pg.bool(nodeExpr("<b>M</b>") + `?.querySelector("title")?.textContent === "<i>n</i>"`) {
		pg.fatalf("the node's note is not its hover text")
	}
	if !pg.bool(nodeExpr("Three") + `.querySelector(".pele-label").textContent.endsWith("3 files")`) {
		pg.fatalf("the node does not show its file count")
	}

	pg.click("the node without files", nodeExpr("<b>M</b>"), 0)
	if !pg.bool(diagramShown + ` === "Flow" && document.querySelector(".diagram-files").hidden`) {
		pg.fatalf("activating a node without files did something")
	}

	pg.click("the one-file node", nodeExpr("One"), 0)
	pg.waitTrue("its file shown", shownPath+` === "a.txt" && `+fileLoaded+` && `+diagramShown+` === ""`)
	if !pg.bool(railChosen + ` === "files" && document.querySelector(".filter").getClientRects().length > 0 && document.querySelector(".diagram-list").getClientRects().length === 0`) {
		pg.fatalf("a shown file does not choose Files alone")
	}
	if got := pg.text(diagramItems); got != `["Flow","Second"]` {
		pg.fatalf("diagram list over a file = %s", got)
	}

	pg.typeKey("d")
	pg.waitTrue("d back to the diagram shown last", diagramShown+` === "Flow"`)
	pg.typeKey("d")
	pg.waitTrue("d to the next diagram", diagramShown+` === "Second"`)
	pg.press("Escape", "Escape", 27, 0)
	pg.waitTrue("Esc back to the file shown last", diagramShown+` === "" && `+shownPath+` === "a.txt" && `+railChosen+` === "files"`)
	pg.click("the Diagrams tab", `document.querySelector('.rail-item[data-view="diagrams"]')`, 0)
	pg.waitTrue("the tab opens the diagram shown last", diagramShown+` === "Second"`)
	pg.click("the first diagram in the list", `document.querySelector(".diagram-item")`, 0)
	pg.waitTrue("the list opens a diagram", diagramShown+` === "Flow"`)

	pg.eval(nodeExpr("Three")+`.focus()`, nil)
	pg.press("Enter", "Enter", 13, 0)
	const listed = `JSON.stringify([...document.querySelectorAll(".diagram-file")].map((b) => b.textContent))`
	pg.waitTrue("the three-file node lists its files in Agent order", listed+` === `+jsString(`["d.txt","b.txt","c.txt"]`))
	pg.click("b.txt in the list", button(".diagram-files", "b.txt"), 0)
	pg.waitTrue("the listed file shown", shownPath+` === "b.txt" && `+fileLoaded+` && `+diagramShown+` === ""`)

	pg.click("Tree", button(".order-switch", "Tree"), 0)
	if got := pg.text(diagramItems); got != `["Flow","Second"]` {
		pg.fatalf("diagram list in the tree = %s", got)
	}
	pg.noPageErrors()
}

// TestBrowserNarrowRail covers AC-NAV-008 below the narrow breakpoint: a tab keeps the folded
// sidebar open on its panel, the Files tab returns to the shown file and keeps it open, and the
// Files panel shows the shown file's row however the file was reached while
// another panel showed.
func TestBrowserNarrowRail(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	const n = 60
	for i := range n {
		w.write(fmt.Sprintf("f%02d.txt", i), "base\n")
	}
	w.commit("base")
	for i := range n {
		w.write(fmt.Sprintf("f%02d.txt", i), "edited\n")
	}
	seed := `{"diagrams":[{"title":"Flow","nodes":[{"id":"a","label":"A","files":["f00.txt"]}],"edges":[]}]}`
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", seed))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.send("Emulation.setDeviceMetricsOverride", map[string]any{"width": 700, "height": support.ViewHeight, "deviceScaleFactor": 1, "mobile": false})
	pg.frames()
	pg.waitTrue("the page opens on the diagram", diagramShown+` === "Flow"`)

	const open = `document.getElementById("app").classList.contains("files-open")`
	last := fmt.Sprintf("f%02d.txt", n-1)
	pg.click("the Files button", `document.querySelector(".files-btn")`, 0)
	pg.click("the Files tab", `document.querySelector('.rail-item[data-view="files"]')`, 0)
	pg.waitTrue("the Files tab returns to the first file and keeps the sidebar open", shownPath+` === "f00.txt" && `+fileLoaded+` && `+open)
	pg.press("Escape", "Escape", 27, 0)
	pg.waitTrue("Esc folds the sidebar", "!"+open)
	for range n - 1 {
		pg.typeKey("j")
	}
	pg.waitTrue("j to the last file", shownPath+` === `+jsString(last)+` && `+fileLoaded)
	pg.typeKey("d")
	pg.waitTrue("d to the diagram", diagramShown+` === "Flow"`)

	pg.click("the Files button", `document.querySelector(".files-btn")`, 0)
	pg.waitTrue("the sidebar opens on the Diagrams tab", open+` && `+railChosen+` === "diagrams"`)
	pg.click("the Diagrams tab", `document.querySelector('.rail-item[data-view="diagrams"]')`, 0)
	pg.frames()
	if !pg.bool(open + ` && document.activeElement === document.querySelector('.rail-item[data-view="diagrams"]')`) {
		pg.fatalf("choosing a tab folded the sidebar or moved focus off the tab")
	}
	pg.click("the Files tab", `document.querySelector('.rail-item[data-view="files"]')`, 0)
	pg.waitTrue("the Files panel shows the shown file's row", railChosen+` === "files" && (() => {
		const row = [...document.querySelectorAll(".tree-row")].find((r) => r.textContent.includes(`+jsString(last)+`));
		if (!row) return false;
		const r = row.getBoundingClientRect(), v = document.querySelector("#panel-files").getBoundingClientRect();
		return r.top >= v.top && r.bottom <= v.bottom;
	})()`)
	pg.noPageErrors()
}
