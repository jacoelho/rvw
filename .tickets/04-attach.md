# 04: Review a running review with rvw attach

Delivers: TUL-1, TUL-7, TUL-9, TUL-10, TUL-20, TUL-24, TUR-3, TUR-13, TUR-27, TUR-37
Tests: acceptance/04

The walking skeleton. A running review is recorded so that rvw attach finds it. The TUI lists the changed files, shows a file's diff, and quits after a question. Whenever rvw opens the browser, stderr names rvw attach.

## Acceptance

1. Without Rex or herdr, an agent-started `rvw uncommitted` runs in this worktree and an agent-started `rvw last` runs in a linked worktree, then `rvw attach` runs here and the review is finished through the API - command line, screen and HTTP; catches: attaching to the wrong worktree, a TUI on its own copy of the review, a result that misses the agent, a missing pointer to the terminal client; expected: each start calls `open` once with its own review URL and its stderr contains `rvw attach`; the screen lists this worktree's changed files and shows the first file's added and removed lines, no file of the other worktree appears, the stdout of this worktree's starter is the exact Markdown with the API's summary, and it exits 0; doubles: fake `open`; reuse: none [TUL-1, TUL-7, TUL-20]
2. `rvw attach` with no review ever started, after a review finished, and while only another worktree has a review - command line; catches: a hang, a stale record treated as live, a review of another worktree offered; expected: each time exit 1, empty stdout, and stderr saying no review runs in this worktree; doubles: fake `open`; reuse: none [TUL-9]
3. `q` then decline, Ctrl+C then confirm, first while a second client polls GET /api/status and then with the TUI as the only client - screen and command line; catches: quitting without a question, Ctrl+C killing the TUI, a quit that ends a review another client has open, a lost draft; expected: both keys show the quit question; declining returns to the same screen; with the second client the starter still runs 15 s after the quit; without it the starter exits 4 within 15 s with empty stdout; the next `rvw` on the same change resumes with the saved summary; doubles: fake `open`, a test HTTP client as the second client; reuse: TestPageClosed as the model [TUL-10, TUL-24]
4. Three changed files a.txt, b.txt and c.txt in the root, where one changed line of c.txt holds ESC `]0;pwned` BEL and another holds U+202E; Down is pressed twice in the file list - screen and raw terminal bytes; catches: a list that needs Enter to show a file, a diff that lags one file behind the cursor, reviewed code that controls the human's terminal; expected: a.txt's diff shows at first, b.txt's after one Down and c.txt's after two; c.txt shows `<U+001B>]0;pwned<U+0007>` and `<U+202E>` (the marks HEAD shows in the browser), and the raw bytes contain neither the title sequence nor U+202E; doubles: fake `open`; reuse: input of TestBrowserHiddenCharacters [TUR-13, TUR-27, TUR-37]
5. List the module's packages - `go list ./...`; catches: a TUI component published for other modules; expected: outside `acceptance/`, the only packages without `/internal/` in their path are cmd/rvw and web (passes today, and fails when a public package is added); doubles: none; reuse: none [TUR-3]

## Out of scope

Comments, finishing, choosing between several reviews.
