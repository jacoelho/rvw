//go:build darwin

package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const symbolsOpen = `document.querySelector("dialog.symbols[open]") !== null`

func (pg *page) openSymbols() {
	pg.t.Helper()
	pg.click("Changed symbols", button(".file-header", "Changed symbols"), 0)
	pg.waitTrue("the symbol list", symbolsOpen)
}

func TestBrowserSymbolsWithoutGo(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err = os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	mainFile := "package main\nfunc main() {\n" + strings.Repeat("  println(1)\n", 100) + "  println(2)\n}\n"
	testFile := "//go:build special\n\npackage main\nfunc TestRun(){\n println(2)\n}\n"
	w.write("main.go", mainFile)
	w.write("main_test.go", testFile)
	w.commit("base")
	w.write("main.go", strings.Replace(mainFile, "println(2)", "println(3)", 1))
	w.write("main_test.go", strings.Replace(testFile, "println(2)", "println(4)", 1))
	p := w.start(procOptions{extra: []string{"PATH=" + fakeBin + ":" + bin}}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("line 103", newLine(103), 0)
	pg.waitFocus("comment", diffEditor)
	pg.insertText("check the new value")
	pg.openSymbols()
	pg.waitTrue("one body edit", `document.querySelectorAll(".symbol").length===1 && document.querySelector(".symbol-label")?.textContent==="mainBody"`)
	body := button(".symbols", "main new Body line 103")
	pg.click("first changed body line", body, 0)
	pg.waitTrue("body", openEditors+" === 0 && "+selectedLine("new", 103))
	if comments := p.sessionComments(); len(comments) != 1 || comments[0].Body != "check the new value" || comments[0].Target.Line != 103 {
		pg.fatalf("draft after symbol navigation = %+v", comments)
	}
	pg.openSymbols()
	pg.waitFocus("previously selected body link", body)
	pg.click("expand old header", button(".symbols", "main old Header line 2"), 0)
	pg.waitTrue("context expanded", selectedLine("old", 2))
	if pg.bool(`document.querySelector(".fh-viewed input").checked`) {
		pg.fatalf("jump marked file viewed")
	}
	pg.click("test source", treeRow("main_test.go"), 0)
	pg.waitTrue("test file loaded", shownPath+` === "main_test.go" && `+fileLoaded)
	pg.openSymbols()
	pg.click("test edit", button(".symbols", "TestRun new Body line 5"), 0)
	pg.waitTrue("test body", selectedLine("new", 5))
	pg.click("Finish", button("header", "Finish…"), 0)
	if result := pg.sendAndCheck(); !strings.Contains(result, "check the new value") {
		pg.fatalf("draft absent from result")
	}
	pg.noPageErrors()
}

func TestBrowserSymbolsSince(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("p.go", "package p\nfunc original() {}\n")
	w.commit("base")
	w.git("checkout", "-q", "-b", "feature")
	w.write("p.go", "package p\nfunc reviewed() {}\n")
	w.commit("feature")
	p := w.start(procOptions{}, "branch", "main")
	p.waitURL()
	p.must(http.MethodPut, "/api/viewed", `{"files":[0],"viewed":true}`, http.StatusNoContent)
	p.finishOK()
	w.write("p.go", "package p\nfunc updated() {}\n")
	w.commit("updated")
	p = w.start(procOptions{}, "branch", "main")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.waitTrue("Since", sinceChosen)
	pg.openSymbols()
	if pg.bool(`document.querySelector(".symbol")!==null`) {
		pg.fatalf("Since exposed a symbol jump")
	}
	pg.click("Show all", button(".symbols", "Show all"), 0)
	pg.waitTrue("All changes", allChosen+" && "+symbolsOpen)
	pg.click("old declaration", button(".symbols", "original old Header line 2"), 0)
	pg.waitTrue("original side", selectedLine("old", 2)+` && document.querySelector(".d-line.sel").textContent.includes("func original()")`)
	pg.noPageErrors()
}

func TestBrowserSymbolsBoundsAndSupersession(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	decl := "package p\nfunc Start() {\n" + strings.Repeat("println(1)\n", 100) + "println(2)\n}\n"
	w.write("a_test.go", decl)
	w.write("b_test.go", "package p\n")
	w.commit("base")
	var input strings.Builder
	input.WriteString(strings.Replace(decl, "println(2)", "println(3)", 1))
	for i := range 500 {
		fmt.Fprintf(&input, "var A%d = true\n", i)
	}
	w.write("a_test.go", input.String())
	w.write("b_test.go", "package p\nfunc Other(){}\n")
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.openSymbols()
	pg.waitTrue("truncation notice", `document.querySelector(".symbols").textContent.includes("1 omitted")`)
	pg.press("End", "End", 35, 0)
	last := button(".symbols", "A498 new Header line 603")
	pg.waitFocus("last symbol", last)
	if !pg.bool(`(() => {
		const viewport = document.querySelector(".symbols-list").getBoundingClientRect();
		return [...document.querySelectorAll(".symbol")].filter(e => {
			const box = e.getBoundingClientRect();
			return box.bottom <= viewport.top || box.top >= viewport.bottom;
		}).length <= 50;
	})()`) {
		pg.fatalf("symbol list exceeded viewport bound")
	}
	pg.press("Home", "Home", 36, 0)
	// Buffer the response before the next jump so it can still arrive after cancellation.
	pg.eval(`(() => {
		const real = window.fetch;
		window.fetch = async (input, init) => {
			const res = await real(input, init);
			if (!String(input).startsWith("/api/file/context")) return res;
			const body = await res.text();
			return new Promise(resolve => {
				window.rvwReleaseContext = (fail) => {
					window.rvwReleaseContext = null;
					resolve(fail ? new Response("late error", {status: 500}) : new Response(body, {status: res.status}));
				};
			});
		};
	})()`, nil)
	holdHeader := func() {
		pg.click("signature in a gap", button(".symbols", "Start old Header line 2"), 0)
		pg.waitTrue("the buffered header response", `typeof window.rvwReleaseContext === "function"`)
	}
	for _, side := range []string{"new", "old"} {
		holdHeader()
		pg.openSymbols()
		pg.click("visible body", button(".symbols", "Start "+side+" Body line 103"), 0)
		body := selectedLine(side, 103) + " && " + centred(side, 103)
		pg.waitTrue("body selected and centred", body)
		pg.eval(fmt.Sprintf(`window.rvwReleaseContext(%t)`, side == "old"), nil)
		pg.frames()
		if !pg.bool(body) || pg.bool(`document.querySelector('.d-ln[data-line="2"]') !== null || `+toastText+` !== ""`) {
			pg.fatalf("late header response disrupted the %s-side body jump", side)
		}
		pg.openSymbols()
	}
	holdHeader()
	pg.typeKey("j")
	pg.waitTrue("another file", shownPath+` === "b_test.go" && `+fileLoaded)
	pg.eval(`window.rvwReleaseContext(false)`, nil)
	pg.frames()
	pg.openSymbols()
	if !pg.bool(`document.querySelector(".d-line.sel") === null && document.querySelectorAll(".symbol").length===1 && document.querySelector(".symbol code").textContent==="Other"`) {
		pg.fatalf("stale symbol list or reveal")
	}
	pg.noPageErrors()
}

func TestBrowserSymbolsLongNames(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	prefix := strings.Repeat("LongName", 20)
	var old, head strings.Builder
	old.WriteString("package p\nvar _ io.Reader = (*T)(nil)\n")
	head.WriteString("package p\nvar _ io.Reader = (*T)(nil)\n")
	for i := range 100 {
		fmt.Fprintf(&old, "// Old\nfunc %s%d(v int) { print(v) }\n", prefix, i)
		fmt.Fprintf(&head, "// New\nfunc %s%d(v string) { println(v) }\n", prefix, i)
	}
	w.write("long_test.go", old.String())
	w.commit("base")
	w.write("long_test.go", head.String())
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.openSymbols()
	pg.send("Emulation.setDeviceMetricsOverride", map[string]any{"width": 420, "height": support.ViewHeight, "deviceScaleFactor": 1, "mobile": false})
	pg.frames()
	pg.waitTrue("only the 100 edited declarations", `document.querySelector(".symbols-count").textContent === "100"`)
	pg.press("End", "End", 35, 0)
	pg.waitFocus("last declaration", button(".symbols", prefix+"99 old Header line 202"))
	pg.press("ArrowUp", "ArrowUp", 38, 0)
	pg.waitFocus("previous declaration", button(".symbols", prefix+"98 old Header line 200"))
	pg.frames()
	if !pg.bool(`(() => {
		const viewport = document.querySelector(".symbols-list").getBoundingClientRect();
		const selected = document.activeElement.closest(".symbol");
		const box = selected.getBoundingClientRect();
		const label = selected.querySelector("code");
		const [old, head] = selected.querySelectorAll(".symbol-side");
		return label.title === label.textContent && label.scrollWidth > label.clientWidth &&
			old.getBoundingClientRect().bottom <= head.getBoundingClientRect().top &&
			box.top >= viewport.top - 1 && box.bottom <= viewport.bottom + 1 &&
			[...document.querySelectorAll(".symbol")].every(row => row.scrollHeight <= row.clientHeight + 1);
	})()`) {
		pg.fatalf("wrapped locations overlap rows or keyboard navigation lost the selected declaration")
	}
	pg.noPageErrors()
}

func TestBrowserSymbolsCloseOnRefreshWithEditor(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("a_test.go", "package p\nvar A = 1\n")
	w.commit("base")
	w.write("a_test.go", "package p\nvar A = 2\n")
	p := w.start(procOptions{}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("changed line", newLine(2), 0)
	pg.waitFocus("comment", diffEditor)
	pg.insertText("copy this text")
	pg.openSymbols()
	w.write("a_test.go", "package p\nvar A = 3\n")
	if status, _ := p.doWith(http.MethodPost, "/api/refresh", "", http.Header{"Rvw-Generation": {"1"}}); status != http.StatusOK {
		t.Fatalf("refresh: %d", status)
	}
	pg.waitTrue("reload prompt", supersededBanner+" !== null")
	if pg.bool(symbolsOpen) || pg.text(diffEditor+".value") != "copy this text" {
		pg.fatalf("stale symbol dialog or lost editor")
	}
	pg.noPageErrors()
}
