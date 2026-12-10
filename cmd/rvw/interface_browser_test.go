//go:build darwin

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	ifaceShown  = `(document.querySelector(".interface-view:not([hidden])") !== null)`
	ifaceEntry  = `document.querySelector('.rail-item[data-view="interface"]')`
	ifaceRowAt  = `document.querySelectorAll(".interface-view .interface-row")[%d]`
	ifaceQuoted = `JSON.stringify([...%s.querySelectorAll(".interface-line")].map((l) => l.querySelector(".interface-mark").textContent + "|" + l.querySelector(".interface-text").textContent))`
)

// interfaceSeed lists a.txt's three interface changes, one of each status, two diagrams, the first
// with every change mark and the second with none, and a step, so the page offers both orders.
const interfaceSeed = `{
	"steps":[{"title":"S","files":["a.txt"]}],
	"interface":[
		{"name":"New()","impact":"additive","note":"<b>helper</b>","new":{"path":"a.txt","start":3,"end":3}},
		{"name":"Gone()","old":{"path":"a.txt","start":3,"end":3}},
		{"name":"A(x)","impact":"breaking","old":{"path":"a.txt","start":1,"end":2},"new":{"path":"a.txt","start":2,"end":2}}],
	"diagrams":[
		{"title":"Marked","nodes":[
			{"id":"n","label":"N","change":"added","files":["a.txt"]},
			{"id":"g","label":"G","change":"removed"},
			{"id":"a","label":"A","change":"modified"}],
		 "edges":[{"from":"a","to":"n","change":"added"},{"from":"a","to":"g","change":"removed"}]},
		{"title":"Plain","nodes":[{"id":"x","label":"X"}],"edges":[]}]}`

func ifaceRow(k int) string { return fmt.Sprintf(ifaceRowAt, k) }

// TestBrowserInterfaceChanges covers AC-NAV-007.
func TestBrowserInterfaceChanges(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("a.txt", "package a\nfunc A(x int) {}\nfunc Gone() {}\n")
	w.commit("base")
	w.write("a.txt", "package a\nfunc A(x, y int) {}\nfunc New() {}\n")
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", interfaceSeed))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.waitTrue("the page opens on the first diagram", diagramShown+` === "Marked"`)

	const marks = `JSON.stringify([...document.querySelectorAll(".diagram-view:not([hidden]) g.pele-node, .diagram-view:not([hidden]) g.pele-edge")].filter((g) => [...g.classList].some((c) => c.startsWith("mark-"))).map((g) => [...g.classList].find((c) => c.startsWith("mark-")) + ":" + g.getAttribute("aria-label")).sort())`
	want := `["mark-added:Edge from A to N, added","mark-added:N, added, 1 file","mark-modified:A, modified","mark-removed:Edge from A to G, removed","mark-removed:G, removed"]`
	if got := pg.text(marks); got != want {
		pg.fatalf("marks = %s\nwant %s", got, want)
	}
	if !pg.bool(`[...document.querySelectorAll(".diagram-view .mark-removed rect, .diagram-view .mark-removed path:not(.pele-marker)")].every((e) => getComputedStyle(e).strokeDasharray !== "none")`) {
		pg.fatalf("a removed element is not dashed")
	}
	if !pg.bool(`getComputedStyle(document.querySelector(".diagram-view .mark-added rect")).stroke !== getComputedStyle(document.querySelector(".diagram-view .mark-removed rect")).stroke`) {
		pg.fatalf("added and removed nodes share a style")
	}
	const legend = `JSON.stringify([...document.querySelectorAll(".diagram-view:not([hidden]) .diagram-legend-item")].map((i) => i.className.split(" ")[1] + " " + i.querySelector(".diagram-legend-swatch").classList[1]))`
	if got := pg.text(legend); got != `["mark-added node","mark-removed node","mark-modified node","mark-added edge","mark-removed edge"]` {
		pg.fatalf("legend = %s", got)
	}
	if !pg.bool(`document.querySelector(".diagram-legend .agent-mark[role=img]") !== null`) {
		pg.fatalf("the legend is not labelled as the agent's")
	}
	pg.typeKey("d")
	pg.waitTrue("the unmarked diagram", diagramShown+` === "Plain"`)
	if !pg.bool(`document.querySelector(".diagram-view .diagram-legend") === null`) {
		pg.fatalf("a diagram without marks shows a legend")
	}

	const entryFollows = `JSON.stringify([...document.querySelectorAll(".rail-item")].map((b) => b.dataset.view)) === '["diagrams","interface","files"]'`
	if !pg.bool(entryFollows + ` && document.querySelector("#panel-interface .panel-title .agent-mark") !== null && ` + ifaceEntry + `.getAttribute("aria-label").includes("agent's")`) {
		pg.fatalf("the entry is not after the diagrams, before the files, labelled as the agent's")
	}
	const entry = ifaceEntry
	pg.click("the entry", entry, 0)
	pg.waitTrue("the view shown", ifaceShown+` && document.querySelectorAll(".interface-row").length === 3`)
	if got := pg.text(`document.querySelector(".interface-counts").textContent`); got != "1 added, 1 removed, 1 modified" {
		pg.fatalf("counts = %q", got)
	}
	if got := pg.text(`document.querySelector(".interface-claims").textContent`); got != "Agent3 listed, 1 breaking, 1 additive" {
		pg.fatalf("claims = %q", got)
	}
	const head = `JSON.stringify([...document.querySelectorAll(".interface-row")].map((r) => r.querySelector(".interface-name").textContent + " " + r.querySelector(".interface-status").textContent + " " + (r.querySelector(".interface-impact")?.textContent ?? "-")))`
	if got := pg.text(head); got != `["New() added additive","Gone() removed -","A(x) modified breaking"]` {
		pg.fatalf("rows = %s", got)
	}
	if !pg.bool(ifaceRow(0) + `.querySelector(".interface-note > span").textContent === "<b>helper</b>"`) {
		pg.fatalf("the note is not shown as text")
	}
	pg.waitTrue("the quotes", fmt.Sprintf(ifaceQuoted, ifaceRow(2))+` === `+jsString(`[" |package a","-|func A(x int) {}","+|func A(x, y int) {}"]`))
	if got := pg.text(fmt.Sprintf(ifaceQuoted, ifaceRow(1))); got != `["-|func Gone() {}"]` {
		pg.fatalf("removed quote = %s", got)
	}
	if !pg.bool(entryFollows) {
		pg.fatalf("the entry moved")
	}
	const indexed = `JSON.stringify([...document.querySelectorAll(".interface-index-item")].map((b) => b.getAttribute("aria-label")))`
	if got := pg.text(indexed); got != `["New(), added","Gone(), removed","A(x), modified"]` {
		pg.fatalf("index = %s", got)
	}
	pg.click("A(x) in the index", `document.querySelectorAll(".interface-index-item")[2]`, 0)
	pg.waitTrue("A(x) focused and marked", `document.activeElement === `+ifaceRow(2)+` && document.querySelectorAll(".interface-index-item")[2].getAttribute("aria-current") === "true"`)
	if !pg.bool(entry + `.tabIndex >= 0 && [...document.querySelectorAll(".interface-row")].every((r) => r.tabIndex === 0 && [...r.querySelectorAll(".interface-open")].every((b) => b.tabIndex >= 0))`) {
		pg.fatalf("the entry, a row or a control is not reachable from the keyboard")
	}

	pg.click("A's new range", ifaceRow(2)+`.querySelectorAll(".interface-open")[1]`, 0)
	pg.waitTrue("a.txt at the range", shownPath+` === "a.txt" && `+fileLoaded+` && !`+ifaceShown+` && `+selectedLine("new", 2))

	pg.click("the entry again", entry, 0)
	pg.waitTrue("the view shown again", ifaceShown)
	pg.press("Escape", "Escape", 27, 0)
	pg.waitTrue("Esc back to the file", "!"+ifaceShown+` && `+shownPath+` === "a.txt"`)

	pg.click("Tree", button(".order-switch", "Tree"), 0)
	if !pg.bool(entryFollows) {
		pg.fatalf("in the tree order the entry is not after the diagrams")
	}
	pg.noPageErrors()
}

// TestBrowserInterfaceChangesBounded covers AC-NAV-007's 500 entries: only shown rows are in the
// page, and the view opens within one second.
func TestBrowserInterfaceChangesBounded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("base.txt", "base\n")
	w.commit("base")
	var src strings.Builder
	entries := make([]string, 500)
	for k := range entries {
		fmt.Fprintf(&src, "func F%d() {}\n", k)
		entries[k] = fmt.Sprintf(`{"name":"F%d()","new":{"path":"many.go","start":%d,"end":%d}}`, k, k+1, k+1)
	}
	w.write("many.go", src.String())
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", `{"interface":[`+strings.Join(entries, ",")+`]}`))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()

	started := time.Now()
	pg.click("the entry", ifaceEntry, 0)
	pg.waitTrue("the first rows", ifaceShown+` && document.querySelector(".interface-row .interface-name")?.textContent === "F0()"`)
	if d := time.Since(started); d > time.Second {
		pg.fatalf("the view opened in %v; want within 1s", d)
	}
	if got := pg.text(`document.querySelector(".interface-counts").textContent`); got != "500 added, 0 removed, 0 modified" {
		pg.fatalf("counts = %q", got)
	}
	if !pg.bool(`document.querySelectorAll(".interface-row").length < 200`) {
		pg.fatalf("%s rows in the page; want only the shown ones", pg.text(`String(document.querySelectorAll(".interface-row").length)`))
	}
	pg.eval(`document.querySelector(".interface-rows").scrollTop = 1e9`, nil)
	pg.waitTrue("the last row", `[...document.querySelectorAll(".interface-name")].some((n) => n.textContent === "F499()")`)
	pg.waitTrue("its quote", `[...document.querySelectorAll(".interface-row")].find((r) => r.querySelector(".interface-name").textContent === "F499()")?.querySelector(".interface-line.add .interface-text")?.textContent === "func F499() {}"`)
	pg.noPageErrors()
}
