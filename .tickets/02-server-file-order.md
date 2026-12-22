# 02: Show the same file order and groups in every client

Delivers: TUR-4, TUR-21, TUR-36
Tests: acceptance/02

The server computes the tree order, the agent order, the groups and the filter, and the web UI shows what it returns. The files that already had a comment are fixed when the review starts or refreshes.

## Acceptance

1. Changed files a.txt, api/z.go, cmd/a.go, docs/n.md, generated gen/zz.go and vendored vendor/lib/v.go, with steps "Docs" (docs/n.md, vendor/lib/v.go) and "Callers" (cmd/a.go) - HTTP GET /api/arrangement and the file list in Chrome; catches: a client that keeps its own order, a step that pulls in a vendored file, a filter that is ignored; expected: agent order docs/n.md, cmd/a.go, api/z.go, gen/zz.go, vendor/lib/v.go, a.txt; tree order api/z.go, cmd/a.go, docs/n.md, gen/zz.go, vendor/lib/v.go, a.txt; filter `DOCS` leaves only docs/n.md in the rows; Chrome lists the same order, with the vendored and generated groups collapsed (order rules at HEAD); `order=x` gives 400; doubles: fake `open`; reuse: cases of web/test/arrangement.test.mjs [TUR-4, TUR-36]
2. A file reviewed in a delivered round and unchanged since gets a comment, then the page is reloaded, then another file is edited and the review is refreshed - HTTP API and Chrome; catches: grouping decided again at each page load; expected: after the comment and after the reload the file is still under "Reviewed, unchanged" in both the API reply and the page; after the refresh it is outside that group in both; doubles: fake `open`; reuse: round setup of cmd/rvw/rounds_browser_test.go [TUR-21]

## Out of scope

Which groups a user has collapsed: each client keeps that. The TUI.
