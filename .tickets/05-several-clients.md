# 05: Handle several reviews, lost terminals and other versions

Delivers: TUL-8, TUL-11, TUL-23, TUL-27
Tests: acceptance/05

rvw attach lists the reviews when there are several. A killed TUI counts as closed. A review started by another rvw version is refused.

## Acceptance

1. `rvw last` and `rvw uncommitted` both run, and `rvw attach` runs twice: Enter on the first row, then Down and Enter - screen; catches: attaching to an arbitrary review, a list whose rows open the same review; expected: a list with "last commit" and "uncommitted changes", and the two choices open the two different reviews, each showing its own changed file; doubles: fake `open`; reuse: none [TUL-8]
2. The only TUI ends by `kill -9`, and in a second run by closing its terminal - command line; catches: a review that waits forever for a dead client, a lost draft; expected: each time the starter exits 4 within 15 s with empty stdout, and the next run resumes the saved comment; doubles: fake `open`; reuse: TestPageClosed as the model [TUL-11]
3. A review started by one rvw build, then `rvw attach` from a build of another commit - command line; catches: a client that misreads another version's replies; expected: exit 1, stderr saying the review was started by another version of rvw, and the running review still answers and can be finished; doubles: fake `open`; reuse: none [TUL-23, TUL-27]

## Out of scope

Reconnecting to a review that has ended.
