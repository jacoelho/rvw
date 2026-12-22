package main

import (
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

func TestInFileJumpWhileCommentContextLoadsStillFoldsSidebar(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var base strings.Builder
	for i := 1; i <= 60; i++ {
		base.WriteString("line " + strings.Repeat("x", i%7) + "\n")
	}
	w.write("a.txt", "a\n")
	w.write("b.txt", base.String())
	w.write("c.txt", "c\n")
	w.commit("base")
	w.write("a.txt", "a2\n")
	edited := strings.Split(base.String(), "\n")
	edited[19], edited[49] = "changed 20", "changed 50"
	w.write("b.txt", strings.Join(edited, "\n"))
	w.write("c.txt", "c2\n")
	seed := `{"comments":[{"target":"line","path":"b.txt","side":"new","line":2,"body":"in a gap"}]}`
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", seed))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.send("Emulation.setDeviceMetricsOverride", map[string]any{"width": 700, "height": support.ViewHeight, "deviceScaleFactor": 1, "mobile": false})
	pg.frames()
	const open = `document.getElementById("app").classList.contains("files-open")`

	pg.click("the Files button", `document.querySelector(".files-btn")`, 0)
	pg.waitTrue("sidebar open", open)
	pg.click("c.txt", treeRow("c.txt"), 0)
	pg.waitTrue("control: choosing a file folds the sidebar", shownPath+` === "c.txt" && `+fileLoaded+` && !`+open)

	pg.wrapFetch()
	pg.eval(`window.rvwContextHold = new Promise((r) => (window.rvwContextRelease = r))`, nil)
	pg.click("the Files button", `document.querySelector(".files-btn")`, 0)
	pg.waitTrue("sidebar open", open)
	pg.click("b.txt", treeRow("b.txt"), 0)
	pg.waitTrue("b.txt loaded, comment context held", shownPath+` === "b.txt" && `+fileLoaded+` && window.rvwURLs.some((u) => u.startsWith("/api/file/context"))`)
	pg.typeKey("n")
	pg.frames()
	pg.eval(`window.rvwContextHold = null; window.rvwContextRelease()`, nil)
	pg.waitTrue("the gap comment shown", `document.querySelector(".d-comment") !== null`)
	pg.frames()
	if pg.bool(open) {
		pg.fatalf("b.txt is shown but the sidebar stayed open after an in-file jump")
	}
	pg.noPageErrors()
}
