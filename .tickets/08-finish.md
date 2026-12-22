# 08: Finish the review from the TUI

Delivers: TUL-14, TUL-15, TUR-14, TUR-33, TUL-26
Tests: acceptance/08

The Finish screen sends the review, copies it and discards it. The TUI exits after delivery and stays open when delivery fails.

## Acceptance

1. Three changed files, one marked viewed through the API, and one saved comment; in the attached TUI Ctrl+S opens Finish, a summary is typed, and Ctrl+S sends - screen and command line; catches: a TUI left open, a result sent twice, a lost summary, a wrong count of files not viewed, a send refused because of them; expected: Finish shows `2 of 3 files not viewed` (wording in the design) and still sends; the starter's stdout is exactly one Markdown review with that summary and comment, the starter exits 0, and `rvw attach` exits 0; doubles: fake `open`; reuse: expected format of TestFinishPrintsMarkdown [TUL-14, TUR-33, TUL-26]
2. The agent closes the read end of stdout, then the human sends the review - screen and command line; catches: a TUI that closes as if all went well; expected: the TUI still runs 5 s later and says the agent did not get the result, the starter exits 1, and the next run resumes the draft (README exit status 1); doubles: fake `open`; reuse: TestClosedStdout as the model [TUL-15]
3. Choose Copy in the Finish screen, then Discard review and confirm - screen, command line and HTTP; catches: an incomplete copy, a copy that ends the review, a discard that sends or keeps the draft; expected: `pbcopy` gets exactly the bytes of GET /api/result.md and the review still runs; after the discard the starter exits 3 with empty stdout, and the next run starts without the comment; doubles: fakes `pbcopy` and `open`; reuse: none [TUR-14, TUR-1]

## Out of scope

Closing a pane that rvw opened: ticket 10 completes it.
