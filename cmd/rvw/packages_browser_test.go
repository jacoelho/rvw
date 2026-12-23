//go:build darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	packagesTab   = `document.querySelector('.rail-item[data-view="packages"]')`
	packagesShown = `(document.querySelector(".packages-view:not([hidden])") !== null)`
	drawnBoxes    = `JSON.stringify([...document.querySelectorAll(".packages-box .packages-name text")].map((t) => t.textContent).sort())`
	boxCount      = `document.querySelectorAll(".packages-box").length`
	changedArrows = `JSON.stringify([...document.querySelectorAll(".packages-arrow[aria-label]")].map((a) => a.getAttribute("aria-label")).sort())`
	arrowSigns    = `[...document.querySelectorAll(".packages-sign")].map((t) => t.textContent).sort().join("")`
	graphSummary  = `document.querySelector(".packages-summary").innerText`
	graphCamera   = `document.querySelector(".packages-svg > g").getAttribute("transform")`
	paneTitle     = `(document.querySelector(".packages-pane:not([hidden]) h3")?.innerText.replaceAll("\n", " ") ?? "")`
	paneFiles     = `JSON.stringify([...document.querySelectorAll(".packages-pane .packages-file")].map((b) => b.textContent))`
	paneRowCount  = `document.querySelectorAll(".packages-pane-list .packages-row").length`
	panelRows     = `JSON.stringify([...document.querySelectorAll(".packages-index .packages-row")].map((b) => b.textContent))`
)

func boxNamed(text string) string {
	return `([...document.querySelectorAll(".packages-name")].find((g) => g.querySelector("text").textContent === ` + jsString(text) + `) ?? null)`
}

func hubNumber(flow string) string {
	return boxNamed("hub") + `?.parentElement.querySelector('.packages-number[data-flow="` + flow + `"]')`
}

func paneRowNamed(name string) string {
	return `([...document.querySelectorAll(".packages-pane-list .packages-row")].find((b) => (b.querySelector(".packages-row-name") ?? b).textContent === ` + jsString(name) + `) ?? null)`
}

// packagesWorld is a module where package a stops importing old and starts importing hub, which 21 packages
// import and which imports 20, and where package lone has two edited files.
func packagesWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write("go.mod", "module example.com/m\n\ngo 1.22\n")
	var hub strings.Builder
	hub.WriteString("package hub\n\nimport (\n")
	for i := range 20 {
		dir := fmt.Sprintf("used/v%02d", i)
		w.write(dir+"/v.go", "package v\n")
		fmt.Fprintf(&hub, "\t_ %q\n", "example.com/m/"+dir)
	}
	hub.WriteString(")\n")
	w.write("hub/hub.go", hub.String())
	for i := range 21 {
		w.write(fmt.Sprintf("user/u%02d/u.go", i), "package u\n\nimport _ \"example.com/m/hub\"\n")
	}
	w.write("old/old.go", "package old\n")
	w.write("a/a.go", "package a\n\nimport _ \"example.com/m/old\"\n")
	w.write("lone/lone.go", "package lone\n")
	w.write("lone/lone_test.go", "package lone\n")
	w.commit("base")
	w.write("a/a.go", "package a\n\nimport _ \"example.com/m/hub\"\n")
	w.write("lone/lone.go", "package lone\n\nvar X = 1\n")
	w.write("lone/lone_test.go", "package lone\n\nvar Y = 1\n")
	return w
}

// TestBrowserPackages covers the browser's part of AC-PKG-002.
func TestBrowserPackages(t *testing.T) {
	t.Parallel()
	w := packagesWorld(t)
	before := deriveRepoState(w)
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	if !pg.bool(packagesTab + ` !== null && !` + packagesShown) {
		pg.fatalf("the review does not open on a file with a Packages tab beside it")
	}
	pg.click("the Packages tab", packagesTab, 0)
	pg.waitTrue("the initial packages alone", packagesShown+` && `+drawnBoxes+` === `+jsString(`["hub","old","~ a","~ lone"]`))
	if got := pg.text(changedArrows); got != `["a imports hub, added","a imports old, removed"]` {
		pg.fatalf("marked imports = %s", got)
	}
	if got := pg.text(arrowSigns); got != "+−" {
		pg.fatalf("signs on the arrows = %q", got)
	}
	if got := pg.text(graphSummary); !strings.Contains(got, "Derived by rvw") || !strings.Contains(got, "4 of 45 packages") {
		pg.fatalf("summary = %q", got)
	}
	if got := pg.text(panelRows); got != `["~a","+→hub","−→old","~a","~lone"]` {
		pg.fatalf("panel = %s", got)
	}

	pg.click("lone", boxNamed("~ lone"), 0)
	pg.waitTrue("lone's changed files in shown order", paneFiles+` === `+jsString(`["lone/lone.go","lone/lone_test.go"]`))
	pg.click("the test file", paneRowNamed("lone/lone_test.go"), 0)
	pg.waitTrue("the file shown", shownPath+` === "lone/lone_test.go" && !`+packagesShown+` && `+railChosen+` === "files"`)
	pg.click("the Packages tab", packagesTab, 0)
	pg.waitTrue("the choice kept", packagesShown+` && `+paneTitle+` === "~ lone changed"`)
	pg.doubleClick("a", boxNamed("~ a"))
	pg.waitTrue("the only changed file of a shown", shownPath+` === "a/a.go" && !`+packagesShown)

	pg.click("the Packages tab", packagesTab, 0)
	pg.doubleClick("old, which has no changed file", boxNamed("old"))
	pg.waitTrue("old chosen, no file opened", packagesShown+` && `+paneTitle+` === "old" && `+paneFiles+` === "[]"`)

	pg.click("the 20 imports of hub", hubNumber("imports"), 0)
	pg.waitTrue("20 packages added", boxCount+` === 24 && `+hubNumber("imports")+` === null`)
	pg.click("the 21 importers of hub", hubNumber("importers"), 0)
	pg.waitTrue("21 packages listed", paneTitle+` === "hub: 21 importers not drawn" && `+paneRowCount+` === 21 && `+boxCount+` === 24`)
	pg.click("one of them", paneRowNamed("user/u07"), 0)
	pg.waitTrue("it is added, the others stay listed", boxNamed("user/u07")+` !== null && `+paneRowCount+` === 20 && `+boxCount+` === 25`)

	pg.click("Reset", button(".packages-zooms", "Reset"), 0)
	pg.waitTrue("the initial packages again", drawnBoxes+` === `+jsString(`["hub","old","~ a","~ lone"]`)+` && `+paneTitle+` === ""`)
	pg.click("Find", `document.querySelector(".packages-find")`, 0)
	pg.insertText("used/v1")
	pg.waitTrue("the matches", paneTitle+` === "10 packages found"`)
	pg.selectAll()
	pg.insertText("v13")
	pg.waitTrue("one match", paneTitle+` === "1 package found"`)
	pg.enter()
	pg.waitTrue("the unchanged package added and chosen", boxNamed("used/v13")+`?.getAttribute("aria-pressed") === "true" && `+paneTitle+` === "used/v13"`)

	camera := pg.text(graphCamera)
	pg.typeKey("+")
	pg.waitTrue("zoomed", graphCamera+` !== `+jsString(camera))
	camera = pg.text(graphCamera)
	x, y := pg.pressAt("the graph's background", `document.querySelector(".packages-svg")`, 0)
	pg.dragTo(x+60, y+40, 0)
	pg.releaseAt(x+60, y+40, 0)
	pg.waitTrue("moved", graphCamera+` !== `+jsString(camera))
	if got := pg.text(paneTitle); got != "used/v13" {
		pg.fatalf("after a zoom and a drag %q is chosen, want used/v13", got)
	}

	pg.escape()
	pg.waitTrue("Esc clears the choice first", packagesShown+` && `+paneTitle+` === ""`)
	pg.escape()
	pg.waitTrue("Esc then goes back to the file", `!`+packagesShown+` && `+shownPath+` === "a/a.go"`)
	if after := deriveRepoState(w); after != before {
		t.Fatalf("repository state changed:\n%s\nwas:\n%s", after, before)
	}
	pg.noPageErrors()
}

// TestBrowserPackagesKeyboard reaches the graph's packages, numbers and moves without the pointer (REQ-PKG-005).
func TestBrowserPackagesKeyboard(t *testing.T) {
	t.Parallel()
	w := packagesWorld(t)
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("the Packages tab", packagesTab, 0)
	pg.waitTrue("the graph", packagesShown+` && `+boxCount+` === 4`)
	pg.eval(boxNamed("~ a")+`.focus()`, nil)
	pg.press("ArrowRight", "ArrowRight", 39, 0)
	pg.waitTrue("the focus on an imported package", `["hub", "old"].includes(document.activeElement.querySelector("text")?.textContent)`)
	pg.eval(boxNamed("hub")+`.focus()`, nil)
	pg.enter()
	pg.waitTrue("hub chosen", paneTitle+` === "hub"`)
	pg.press("Tab", "Tab", 9, 0)
	pg.press("Tab", "Tab", 9, 0)
	pg.waitTrue("the focus on hub's number of imports", `document.activeElement === `+hubNumber("imports"))
	pg.enter()
	pg.waitTrue("its 20 imports added", boxCount+` === 24`)
	camera := pg.text(graphCamera)
	pg.press("ArrowRight", "ArrowRight", 39, support.ModShift)
	pg.waitTrue("Shift and an arrow move the graph", graphCamera+` !== `+jsString(camera)+` && `+paneTitle+` === "hub"`)
	pg.noPageErrors()
}

func TestBrowserPackagesEnterListsTheFilesOverASearch(t *testing.T) {
	t.Parallel()
	p := packagesWorld(t).start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("the Packages tab", packagesTab, 0)
	pg.waitTrue("the graph", packagesShown+` && `+boxCount+` === 4`)
	pg.click("lone", boxNamed("~ lone"), 0)
	pg.click("Find", `document.querySelector(".packages-find")`, 0)
	pg.insertText("used")
	pg.waitTrue("the matches", paneTitle+` === "20 packages found"`)
	pg.eval(boxNamed("~ lone")+`.focus()`, nil)
	pg.enter()
	pg.waitTrue("the focus on the first changed file", `document.activeElement.textContent === "lone/lone.go" && `+paneTitle+` === "~ lone changed"`)
}

// TestBrowserPackagesLimit draws 150 of 151 changed packages and names the other one (AC-PKG-002).
func TestBrowserPackagesLimit(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("go.mod", "module example.com/m\n")
	for i := range 151 {
		w.write(fmt.Sprintf("p%03d/p.go", i), "package p\n")
	}
	w.commit("base")
	for i := range 151 {
		w.write(fmt.Sprintf("p%03d/p.go", i), "package p\n\nvar X = 1\n")
	}
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("the Packages tab", packagesTab, 0)
	pg.waitTrue("150 packages drawn, 1 named as not drawn", packagesShown+` && `+boxCount+` === 150 && `+graphSummary+`.includes("1 not drawn")`)
	pg.click("Find", `document.querySelector(".packages-find")`, 0)
	pg.insertText("p150")
	pg.enter()
	pg.waitTrue("the one left out drawn once found", boxNamed("~ p150")+` !== null && `+boxCount+` === 150`)
	pg.noPageErrors()
}

func TestBrowserNoPackagesForTestFiles(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("go.mod", "module example.com/m\n")
	w.write("p/p.go", "package p\n")
	w.write("p/p_test.go", "package p\n")
	w.commit("base")
	w.write("p/p_test.go", "package p\n\nvar X = 1\n")
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	if !pg.bool(packagesTab + ` === null`) {
		pg.fatalf("a change to a test file alone offers the Packages view")
	}
	pg.noPageErrors()
}

func TestBrowserPackagesStayWhenTheButtonIsReleasedOutside(t *testing.T) {
	t.Parallel()
	p := packagesWorld(t).start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("the Packages tab", packagesTab, 0)
	pg.waitTrue("the graph", packagesShown+` && `+boxCount+` > 0`)
	camera := pg.text(graphCamera)
	x, y := pg.pressAt("the graph", `document.querySelector(".packages-svg")`, 0)
	pg.dragTo(5, 5, 0)
	pg.releaseAt(5, 5, 0)
	pg.send("Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": x + 40, "y": y + 40})
	if got := pg.text(graphCamera); got != camera {
		pg.fatalf("the graph follows a mouse without a button from %s to %s", camera, got)
	}
}

func TestBrowserPackagesThatFailHaveNoCount(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("a/a.go", "package a\n")
	w.write("b/b.go", "package b\n")
	w.commit("base")
	w.write("a/a.go", "package a\n\nvar A int\n")
	w.commit("head")
	id := strings.TrimSpace(w.git("rev-parse", "HEAD:b/b.go"))
	if err := os.Remove(filepath.Join(w.repo, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	p := w.start(procOptions{}, "last")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.waitTrue("the reason", graphSummary+`.includes("b/b.go")`)
	if got := pg.text(packagesTab + `.getAttribute("aria-label")`); got != "Packages, not available" {
		pg.fatalf("the tab of a failed graph is named %q", got)
	}
}
