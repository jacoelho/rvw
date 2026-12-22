# 03: Rank file names for the file search on the server

Delivers: TUR-22, TUR-34, TUR-35
Tests: acceptance/03

The server ranks changed files for a typed query, and the web UI's file search shows that order.

## Acceptance

1. File search for `apits`, `oldname` and `store` - HTTP GET /api/files?q= and the ⌘K palette in Chrome; catches: a server ranking that differs from HEAD, old paths not matched, a page that ranks again; expected: `apits` gives web/src/api.ts then internal/api/tests.go; `oldname` gives only moved/renamed.txt (was legacy/oldname_util.txt); `store` gives a/store.go then b/store.go, the shown order for equal scores; 60 matches give 50 and an empty `q` gives the first 50 files in shown order; Chrome shows the same order each time (ranking at HEAD); doubles: fake `open`; reuse: TestBrowserPaletteRanking as the model [TUR-22, TUR-34, TUR-35]

## Out of scope

Content search, which the server already does.
