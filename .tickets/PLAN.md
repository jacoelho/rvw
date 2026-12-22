# Plan: review in a terminal, with the TUI as a second client of the rvw API

Specs: specs/tui-launch.md specs/tui-review.md

## Interface

Tests go through the `rvw` command line, its terminal screen, its HTTP API, and the web page where a ticket changes it. The design is in docs/tui-design.md. "Unstated" marks a detail no source states.

- Commands: `rvw last|branch [<base-ref>]|uncommitted`, with `--web` new, and `rvw attach [<id>]`, new. Exit codes: 0 finished, 1 error, 2 usage, 3 cancelled, 4 last client closed, 130 and 143 signals.
- New routes, with the existing token, Host, page and generation checks: `GET /api/arrangement?order=agent|tree&filter=`, `GET /api/files?q=`, `GET /api/draft`, `GET /api/presence`. `GET /api/status` gains `draft` and `arrangement`. Shapes are in the design's Wire API table.
- Rows of `/api/arrangement`: `rows` lists every row from top to bottom, also those below a collapsed row, for the given filter. A row has `kind`, `key`, `label` and `depth`; a row contains the rows after it that are deeper. `key` is unique and opaque. Kinds, all unstated: `step` (`step` is the index in the session's steps, `label` its title, its files one deeper), `other` (the heading "Other changes", which contains nothing), `dir` and `vendored` (`label` is the directory name, a chain of single-child directories joined by `/`), `generated`, `round` (`label` "Reviewed, unchanged" or "Whitespace only") and `file` (`file` is the file index; `label` is the full path below a step, else the file name). Every kind but `other` and `file` has `count`, its files at any depth. `collapsed` is present and true on `vendored`, `generated` and `round` rows without a filter, and absent otherwise. A missing `order` counts as unknown, and `agent` without steps gives the tree. `filter` matches the path or the old path, ignoring case.
- Keys: the tables under "Panels" in docs/tui-design.md, which keep those of the README and use Ctrl+K and Ctrl+S for the Command key.
- Messages: tests look for these fragments, ignoring case: `no review`, `another version`, `unsaved`, `not delivered`, `did not start`, `rvw attach`. Control labels are those of the web UI, such as Copy and Discard review. Bottom-row hints and `N of M files not viewed` are worded as in the design.
- Build: `go build -o <temp>/rvw ./cmd/rvw`. A test runs the binary in its own temporary HOME and Git repository, and reads the address and token from the "review at" line on stderr.
- Terminal: a test runs rvw on a pseudo-terminal of a chosen size, types bytes, and reads the screen through a terminal emulator. The emulator library is unstated.
- Other programs: rvw finds `rex`, `herdr`, `open` and `pbcopy` through PATH, so a test puts fakes there that record their arguments. `REX_BLOCK` names Rex; `HERDR_ENV` and `HERDR_PANE_ID` name herdr. A test clears all three unless it sets them. That rvw uses `pbcopy` is unstated.
- Acceptance tests: `acceptance/<ticket number>`, one Go package each. Shared helpers go in `acceptance/support`, committed before the first lock.

## Order

Tickets 01 to 03 change the server and the web UI only, so the TUI starts on one owner for each rule. Ticket 04 is the walking skeleton. Tickets 05 to 08 make it a complete review by hand through `rvw attach`. Tickets 09 and 10 then make the TUI open by itself; they come after finishing works, so nobody lands in a TUI that cannot send a review. Tickets 11 to 13 complete what the web UI offers.

## Journeys

- An agent runs rvw in Rex, the human comments and sends the review in the pane, and the agent receives it: completed by ticket 10.
- A human runs rvw in a terminal, comments, finishes, and reads the result there: completed by ticket 09.
- A comment is written in the TUI and continued in the browser: completed by ticket 13.

## Tickets

- [x] [Give the API reply shapes one Go owner](01-wire-types.md)
- [x] [Show the same file order and groups in every client](02-server-file-order.md)
- [x] [Rank file names for the file search on the server](03-server-file-ranking.md)
- [x] [Review a running review with rvw attach](04-attach.md)
- [x] [Handle several reviews, lost terminals and other versions](05-several-clients.md)
- [x] [Fit the screen to the terminal](06-layout-and-colour.md)
- [x] [Write and edit comments](07-comments.md)
- [x] [Finish the review from the TUI](08-finish.md)
- [x] [Run the TUI when a human starts rvw in a terminal](09-human-terminal.md)
- [x] [Open the TUI in a pane beside the agent](10-pane.md)
- [x] [Show diagrams](11-diagrams.md)
- [x] [Use the mouse](12-mouse.md)
- [x] [Do everything the web UI does](13-parity.md)

## Gaps

- TUL-1 Missing
- TUL-2 Wrong: inside Rex, rvw opens the browser and no pane.
- TUL-3 Tested: cmd/rvw/process_test.go TestFinishPrintsMarkdown
- TUL-4 Wrong: a human in a terminal gets the browser.
- TUL-5 Partial: the browser opens, but no pane is tried and stderr names no failure.
- TUL-6 Missing
- TUL-7 Missing
- TUL-8 Missing
- TUL-9 Missing
- TUL-10 Missing
- TUL-11 Missing
- TUL-12 Missing
- TUL-13 Missing
- TUL-14 Missing
- TUL-15 Missing
- TUL-16 Missing
- TUL-17 Missing
- TUL-18 Missing
- TUL-19 Missing
- TUL-20 Partial: the browser opens, but stderr does not name rvw attach.
- TUL-21 Wrong: the browser opens; the result already goes only to the redirected stdout.
- TUL-22 Missing
- TUL-23 Missing
- TUL-24 Missing
- TUR-1 Missing
- TUR-2 Missing
- TUR-3 Missing
- TUR-4 Missing
- TUR-5 Missing
- TUR-6 Missing
- TUR-7 Missing
- TUR-8 Missing
- TUR-9 Missing
- TUR-10 Missing
- TUR-11 Missing
- TUR-12 Missing
- TUR-13 Missing
- TUR-14 Missing
- TUR-15 Missing
- TUR-16 Missing
- TUR-17 Missing
- TUR-18 Missing
- TUR-19 Missing
- TUR-20 Missing
- TUR-21 Wrong: a page loaded after the comment shows the file outside the group.
- TUR-22 Missing
- TUR-23 Missing
- TUR-24 Missing
- TUR-25 Missing
- TUR-26 Missing
- TUR-27 Missing
- TUR-28 Missing
- TUR-29 Missing
- TUR-30 Missing
- TUR-31 Missing
- TUR-32 Missing
- TUR-33 Missing
- TUL-25 Missing
- TUL-26 Missing
- TUL-27 Missing
- TUL-28 Missing
- TUR-34 Missing
- TUR-35 Missing
- TUR-36 Missing
- TUR-37 Missing
- TUR-38 Missing
- TUR-39 Missing
- TUR-40 Missing
- TUR-41 Missing
- TUR-42 Tested: internal/server/files_test.go TestFileSearchKeepsTheRequestedOrder
- TUR-43 Tested: acceptance/04/attach_test.go TestFileListShowsFileAtCursor
- TUL-29 Tested: internal/review/running_test.go TestRunningReviewsListsLiveReviewsOfTheWorktreeOldestFirst
- TUR-44 Tested: internal/tui/theme/theme_test.go TestTextIsReadable
- TUR-45 Tested: internal/tui/screen_internal_test.go TestTerminalWithoutAnswerGetsDarkColours
- TUR-46 Tested: internal/tui/comments_internal_test.go TestSaveOverAnotherClientsEditAsksAgain
- TUR-47 Tested: internal/tui/comments_internal_test.go TestSaveOfACommentDeletedElsewhereAddsIt
- TUR-48 Tested: internal/tui/comments_internal_test.go TestBlankCommentIsNotSent
- TUR-49 Tested: internal/tui/composer/composer_test.go TestTextThatWouldChangeIsRefused
- TUR-50 Tested: internal/tui/comments_internal_test.go TestCommentKeysReachOtherFiles
- TUR-51 Tested: internal/tui/writer_internal_test.go TestFinishRunsEachPendingWriteOnce
- TUL-30 Tested: internal/tui/finishing_internal_test.go TestEndOfTheReviewWaitsForTheDelivery
- TUL-31 Tested: internal/tui/finishing_internal_test.go TestEndOfTheReviewWaitsForTheDelivery
- TUR-52 Tested: internal/tui/finishing_internal_test.go TestSummaryIsSavedWhenFinishCloses
- TUR-53 Tested: internal/tui/finishing_internal_test.go TestCopyAndSend
- TUR-54 Tested: internal/tui/finishing_internal_test.go TestCopyAndSend
- TUR-55 Tested: internal/tui/finishing_internal_test.go TestDeleteAllShown
- TUR-56 Tested: internal/tui/finishing_internal_test.go TestDeleteAllShown
- TUR-57 Tested: internal/tui/finishing_internal_test.go TestHeldCtrlSOpensFinishOnly
- TUL-32 Tested: cmd/rvw/start_test.go TestTerminalThatCannotDrawGetsTheBrowser
- TUL-33 Tested: cmd/rvw/start_test.go TestBackgroundJobGetsTheBrowser
- TUL-34 Tested: cmd/rvw/start_test.go TestQuittingTheTerminalUIEndsTheReviewItStarted
- TUL-35 Tested: cmd/rvw/start_test.go TestSignalGivesTheTerminalBack
- TUL-36 Tested: cmd/rvw/start_test.go TestAttachToAnUnknownReviewNamesIt
- TUL-37 Tested: internal/pane/pane_test.go TestHerdrPaneIsClosedWhenItsCommandCannotRun
- TUR-58 Tested: internal/tui/diagrams_internal_test.go TestReviewOpensOnItsFirstDiagram
- TUR-59 Tested: internal/tui/diagrams_internal_test.go TestEnterOnANodeWithFilesListsThemInShownOrder
- TUR-60 Tested: internal/tui/diagrams_internal_test.go TestEnterOnANodeWithoutFilesDoesNothing
- TUR-61 Tested: internal/tui/diagrams_internal_test.go TestRefreshWithoutDiagramsShowsTheFiles
- TUR-62 Tested: internal/tui/mouse_internal_test.go TestWheelScrollsThePanelUnderTheMouse
- TUR-63 Tested: internal/tui/mouse_internal_test.go TestClickDoesNotLoseText
- TUR-64 Tested: internal/tui/mouse_internal_test.go TestSecondClickOnANodeOpensItsFile
- TUR-65 Tested: internal/tui/mouse_internal_test.go TestDragOverNumbersOnly
- TUR-66 Tested: internal/tui/rounds_internal_test.go TestViewedOnAHeadingIsForAllItsFiles
- TUR-67 Tested: internal/tui/rounds_internal_test.go TestViewedChangesOnlyAfterTheServerSaved
- TUR-68 Tested: internal/tui/rounds_internal_test.go TestViewedChangesOnlyAfterTheServerSaved
- TUR-69 Tested: internal/tui/rounds_internal_test.go TestNoticesComeOneAtATime
- TUR-70 Tested: internal/tui/rounds_internal_test.go TestNoticesComeOneAtATime
- TUR-71 Tested: internal/tui/rounds_internal_test.go TestEscGoesBackOneStepAtATime
- TUR-72 Tested: internal/tui/rounds_internal_test.go TestOldLineOfAChangedFileShowsAllChanges
- TUR-73 Tested: internal/tui/finding_internal_test.go TestOpeningAFileThatTheFilterHidesDropsTheFilter
- TUR-74 Tested: internal/tui/finding_internal_test.go TestSearchGoesOnInANewSnapshot
- TUR-75 Tested: internal/tui/rounds_internal_test.go TestEarlierCommentWithoutAFileIsReadOnFinish
- TUR-76 Tested: internal/tui/rounds_internal_test.go TestChangeCheckWaitsForTheLineCounts
- TUR-77 Tested: internal/tui/diagramview/diagramview_test.go TestSelectedNodeIsShownWithAHeavyBorder
- TUR-78 Tested: internal/tui/diagramview/diagramview_test.go TestSelectedNodeStaysInViewWhenTheSizeChanges
- TUR-79 Tested: internal/tui/filetree/filetree_test.go TestLongPathKeepsItsFileName
- TUR-80 Tested: internal/tui/root_internal_test.go TestHeaderShowsTotalsAndHiddenWhitespace
