package main

import (
	"net/http"
	"testing"
)

func TestBrowserFinishShowsASummaryFromElsewhere(t *testing.T) {
	t.Parallel()
	w := oneFileWorld(t)
	p := w.start(procOptions{}, "last")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("Finish…", button("header", "Finish…"), 0)
	pg.waitTrue("the dialog", `document.querySelector("dialog").open`)
	pg.waitFocus("the summary", summaryField)

	p.must(http.MethodPut, "/api/summary", `{"summary":"from elsewhere"}`, http.StatusNoContent)
	pg.waitTrue("the summary from elsewhere", summaryField+`.value === "from elsewhere"`)

	pg.insertText(" and mine")
	p.must(http.MethodPut, "/api/summary", `{"summary":"another"}`, http.StatusNoContent)
	pg.wrapStatusPolls()
	pg.waitTrue("two status polls", statusPolls+` > 1`)
	mine := pg.text(summaryField + `.value`)
	pg.click("Close", button("dialog .fin-head", "Close"), 0)
	waitSession(pg, func(s sessionView) bool { return s.Summary == mine }, "the human's text saved")
	if mine != "from elsewhere and mine" {
		t.Errorf("the summary became %q", mine)
	}
	pg.noPageErrors()
}
