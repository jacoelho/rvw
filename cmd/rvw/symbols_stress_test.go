//go:build darwin

package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

func TestBrowserSymbolsStress(t *testing.T) {
	if os.Getenv("RVW_TEST_STRESS") != "1" {
		t.Skip("set RVW_TEST_STRESS=1 to measure 1,000 files in Chrome")
	}
	w := newWorld(t)
	old := "package main\nfunc main() {\n" + strings.Repeat("\tprintln(1)\n", 9996) + "\tprintln(2)\n}\n"
	head := strings.Replace(old, "println(2)", "println(3)", 1)
	var seed []string
	for i := range 1000 {
		name := fmt.Sprintf("p%04d_test.go", i)
		w.write(name, old)
		if i < 500 {
			seed = append(seed, fmt.Sprintf(`{"target":"file","path":"%s","body":"note %d"}`, name, i))
		}
	}
	w.commit("base")
	for i := range 1000 {
		w.write(fmt.Sprintf("p%04d_test.go", i), head)
	}
	w.commit("head")
	support.SharedChrome(t)
	started := time.Now()
	p := w.start(procOptions{}, "last", "--seed", w.seedFile("seed.json", `{"comments":[`+strings.Join(seed, ",")+`]}`))
	p.waitURL()
	pg := openPage(t, p)
	pg.waitTrue("first usable diff", `document.querySelector(".d-row.opadd") !== null`)
	t.Logf("First usable diff after %s from launch and %s ms from page navigation", time.Since(started), pg.text("String(performance.now())"))
	pg.ready()
	pg.eval(`(async () => {
		window.rvwSummary = null;
		const latency = [], load = [], bytes = [], nodes = [], rows = [];
		let live = 0, peak = 0;
		const real = fetch;
		window.fetch = async (...args) => {
			if (!String(args[0]).startsWith("/api/file?")) return real(...args);
			peak = Math.max(peak, ++live);
			try { return await real(...args); } finally { live--; }
		};
		for (let i = 1; i <= 30; i++) {
			const name = "p" + String(i).padStart(4, "0") + "_test.go";
			const row = [...document.querySelectorAll(".tree-row")].find(r => r.querySelector(".tree-name")?.textContent === name);
			const start = performance.now();
			row.click();
			do { await new Promise(resolve => requestAnimationFrame(resolve)); }
			while (document.querySelector(".fh-path").textContent !== name || !document.querySelector(".d-row.opadd"));
			latency.push(performance.now() - start);
			const req = performance.getEntriesByType("resource").filter(r => r.name.includes("/api/file?")).at(-1);
			load.push(req.duration);
			bytes.push(req.decodedBodySize);
			nodes.push(document.querySelectorAll("*").length);
			rows.push(document.querySelectorAll(".d-row").length);
		}
		const spread = xs => {
			xs.sort((a, b) => a - b);
			return [xs[0], (xs[14]+xs[15])/2, xs[28], xs[29]];
		};
		window.rvwSummary = JSON.stringify({
			latencyMs: spread(latency), loadMs: spread(load), bytes: spread(bytes),
			nodes: spread(nodes), rows: spread(rows), peakFileRequests: peak
		});
	})()`, nil)
	pg.waitTrue("30 file changes", `window.rvwSummary!==null`)
	t.Log("Min, median, p95, max", pg.text(`window.rvwSummary`))
	var heap struct {
		UsedSize float64 `json:"usedSize"`
	}
	if err := pg.tab.Call("HeapProfiler.collectGarbage", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := pg.tab.Call("Runtime.getHeapUsage", nil, &heap); err != nil {
		t.Fatal(err)
	}
	t.Logf("retained %.3f MiB", heap.UsedSize/(1024*1024))
	pg.noPageErrors()
}
