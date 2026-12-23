//go:build darwin

package main

import (
	"testing"
	"time"
)

const (
	orderPressed = `(document.querySelector('.order-switch button[aria-pressed="true"]')?.textContent ?? "")`
	// stepTitles are the shown step rows' titles, top to bottom.
	stepTitles = `JSON.stringify([...document.querySelectorAll(".tree-step")].sort((a, b) => a.getBoundingClientRect().top - b.getBoundingClientRect().top).map((r) => r.querySelector(".step-title").textContent))`
	// listRows are the file list's rows top to bottom: "#title" for a step, "--" for the heading
	// over the other changes, and the name for anything else, after its directory when the row shows one.
	listRows = `JSON.stringify([...document.querySelectorAll(".tree-row")].sort((a, b) => a.getBoundingClientRect().top - b.getBoundingClientRect().top).map((r) =>
		r.classList.contains("tree-step") ? "#" + r.querySelector(".step-title").textContent : r.classList.contains("tree-other") ? "--" :
		(r.querySelector(".tree-path") ? r.querySelector(".tree-path").textContent + "/" : "") + (r.querySelector(".tree-name")?.textContent ?? "")))`
	palPaths = `JSON.stringify([...document.querySelectorAll(".pal-row")].sort((a, b) => parseFloat(a.style.top) - parseFloat(b.style.top)).map((r) => r.querySelector(".pal-path")?.textContent ?? ""))`
)

// stepsSeed names six files across three steps: a deletion by its old path, a rename by its new
// path, a vendored and a generated file, with markup in a title and a note.
const stepsSeed = `{"steps":[
	{"title":"<b>Types</b>","note":"<i>why</i> first","files":["api/a.go","gen/named.go"]},
	{"title":"Other changes","files":["new.txt","del.txt","vendor/lib/v.go"]},
	{"title":"Web","files":["web/b.ts"]}],
	"comments":[
	{"target":"line","path":"new.txt","side":"new","line":1,"body":"on new"},
	{"target":"line","path":"del.txt","side":"old","line":1,"body":"on del"}]}`

// TestBrowserAgentOrder covers AC-NAV-005: the page opens in the agent's order with rvw's grouping
// kept; keys, the strip, the palette and a filter follow it; the tree choice survives a refresh's
// reload, and a fresh tab opens in Agent order.
func TestBrowserAgentOrder(t *testing.T) {
	// Not parallel, like TestBrowserRefresh.
	w := newWorld(t)
	w.write("go.sum", "")
	w.write("old.txt", numbered("keep", 12))
	w.write("del.txt", "gone 1\ngone 2\n")
	w.write("api/a.go", "package api\n")
	w.write("vendor/lib/v.go", "package lib\n")
	w.write("vendor/lib/w.go", "package lib\n")
	w.write("z/rest.txt", "rest\n")
	w.commit("base")
	w.git("mv", "old.txt", "new.txt")
	w.write("new.txt", "keep 1 edited\n"+numbered("keep", 12)[len("keep 1\n"):])
	w.git("rm", "-q", "del.txt")
	w.write("api/a.go", "package api\n\nvar A = 1\n")
	w.write("web/b.ts", "export const b = 1;\n")
	w.write("vendor/lib/v.go", "package lib\n\nvar V = 1\n")
	w.write("vendor/lib/w.go", "package lib\n\nvar W = 1\n")
	w.write("gen/named.go", generatedGo)
	w.write("gen/other.go", generatedGo)
	w.write("z/rest.txt", "rest edited\n")
	w.git("add", "-A")
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", stepsSeed))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()

	pg.waitTrue("Agent order chosen", orderPressed+` === "Agent order"`)
	pg.waitTrue("the steps in seed order", stepTitles+` === `+jsString(`["<b>Types</b>","Other changes","Web"]`))
	if !pg.bool(`document.querySelector(".tree-step b, .tree-step i") === null && [...document.querySelectorAll(".step-note")].map((n) => n.textContent).join() === "<i>why</i> first"`) {
		pg.fatalf("step markup is rendered, or the note is not shown as text")
	}
	if !pg.bool(`[...document.querySelectorAll(".tree-step")].every((r) => r.querySelector(".step-agent") !== null)`) {
		pg.fatalf("a step row lacks the agent's mark")
	}
	// Generated marks have arrived: gen/named.go and the vendored file are in rvw's rows.
	const head = `["#<b>Types</b>","api/a.go","#Other changes","new.txt","del.txt","#Web","web/b.ts","--"]`
	pg.waitTrue("the steps over the other changes", `JSON.stringify(JSON.parse(`+listRows+`).slice(0, 8)) === `+jsString(head))
	pg.waitTrue("api/a.go shown first", shownPath+` === "api/a.go"`)

	pg.typeKey("j")
	pg.waitTrue("j to new.txt", shownPath+` === "new.txt" && `+fileLoaded)
	pg.typeKey("j")
	pg.waitTrue("j to del.txt", shownPath+` === "del.txt" && `+fileLoaded)
	pg.typeKey("k")
	pg.waitTrue("k to new.txt", shownPath+` === "new.txt" && `+fileLoaded)
	pg.typeKey("k")
	pg.waitTrue("k to api/a.go", shownPath+` === "api/a.go" && `+fileLoaded)
	pg.press("]", "BracketRight", 221, 0)
	pg.waitTrue("] into new.txt, the next file in Agent order", shownPath+` === "new.txt" && `+fileLoaded)
	pg.typeKey("v")
	pg.waitTrue("v marks new.txt and moves to del.txt", totals+`.includes("1 viewed") && `+shownPath+` === "del.txt"`)

	var at struct{ X, Y float64 }
	pg.eval(`(() => { const r = document.querySelector(".strip-canvas").getBoundingClientRect(); return { X: r.left + r.width * 3.5 / 9, Y: r.top + r.height / 2 }; })()`, &at)
	pg.press1(at.X, at.Y, 0, 1)
	pg.waitTrue("the strip's fourth cell is web/b.ts", shownPath+` === "web/b.ts" && `+fileLoaded)

	pg.openPalette()
	const first = `["api/a.go","new.txt","del.txt","web/b.ts"]`
	pg.waitTrue("the empty palette in Agent order", `JSON.stringify(JSON.parse(`+palPaths+`).slice(0, 4)) === `+jsString(first))
	pg.press("Escape", "Escape", 27, 0)
	pg.waitTrue("the palette closed", `!`+palOpen)

	pg.click("the filter", `document.querySelector(".filter")`, 0)
	pg.insertText("t")
	pg.waitTrue("a filter hides the step with no match", stepTitles+` === `+jsString(`["Other changes","Web"]`))
	pg.eval(`document.activeElement.blur()`, nil)
	pg.typeKey("k")
	pg.waitTrue("k under the filter to del.txt", shownPath+` === "del.txt" && `+fileLoaded)
	pg.click("the filter", `document.querySelector(".filter")`, 0)
	pg.selectAll()
	pg.press("Backspace", "Backspace", 8, 0)
	pg.waitTrue("every step back", stepTitles+` === `+jsString(`["<b>Types</b>","Other changes","Web"]`))

	pg.click("Tree", button(".order-switch", "Tree"), 0)
	pg.waitTrue("the tree", orderPressed+` === "Tree" && document.querySelector(".tree-step, .tree-other") === null`)

	w.write("z/rest.txt", "rest edited again\n")
	changed := time.Now()
	for !pg.bool(changedBanner + ` !== null`) {
		if time.Since(changed) > 20*time.Second {
			pg.fatalf("no change notice 20 s after the worktree changed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	pg.eval(`window.rvwBeforeReload = true`, nil)
	pg.click("Refresh in the notice", button(".changed-banner", "Refresh"), 0)
	pg.waitTrue("the reloaded page", `window.rvwBeforeReload === undefined && document.readyState === "complete" && document.querySelector(".tree-row") !== null`)
	pg.ready()
	pg.waitTrue("the tree after the refresh", orderPressed+` === "Tree" && document.querySelector(".tree-step, .tree-other") === null`)

	other := openTab(pg)
	other.ready()
	other.waitTrue("a fresh tab in Agent order", orderPressed+` === "Agent order" && `+stepTitles+` === `+jsString(`["<b>Types</b>","Other changes","Web"]`))
	pg.noPageErrors()
	other.noPageErrors()
}

func TestBrowserWithoutStepsOrDiagramsHasNoOrderSwitchOrDiagramList(t *testing.T) {
	t.Parallel()
	w := oneFileWorld(t)
	p := w.start(procOptions{}, "last")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	if !pg.bool(`document.querySelector(".order-switch, .tree-step, .tree-other, .rail-item[data-view=diagrams], .diagram-list, .diagram-view:not(.interface-view, .packages-view)") === null`) {
		pg.fatalf("a review without steps or diagrams shows the order switch, a step row or a diagram")
	}
	pg.noPageErrors()
}
