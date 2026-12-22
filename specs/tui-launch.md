# TUI launch and session

## TUL-1 Terminal client of the running review

Rule: The TUI and the web UI are two clients of the same review API, served by the same rvw process.
Case: an agent starts `rvw uncommitted`; the human reviews in a terminal pane, and the result reaches the agent's stdout.

## TUL-2 Where the review opens

Rule: rvw opens the TUI in a new pane beside the agent, and opens no browser.
Case: Claude Code in a Rex pane runs `rvw uncommitted`.
Rejected: rvw opens the browser, and opens the TUI only when the human has set RVW_UI=tui. | rvw opens the browser, and the human runs `rvw attach` in a pane of their choice.

## TUL-3 Claude Code outside Rex and herdr

Rule: The browser opens.
Case: Claude Code in Terminal.app runs `rvw last`; opening /dev/tty from that command fails.

## TUL-4 A human runs rvw in a terminal

Rule: The TUI runs in that terminal, and the result prints there after the TUI closes.
Case: the human types `rvw last` in a shell, with stdin, stdout and stderr all on the terminal.
Rejected: rvw does the same as when an agent starts it.

## TUL-5 Pane cannot be opened

Rule: rvw opens the browser instead and writes the failure to stderr.
Case: the `rex split` command exits 1.

## TUL-6 Session token

Rule: The token never appears in a pane's command line or environment.
Case: `ps` lists the pane's command while the review is open.

## TUL-7 Attach with one running review

Rule: `rvw attach` opens the TUI on the current worktree's only running review.
Case: one `rvw last` runs in this worktree, and the human types `rvw attach` in it.

## TUL-8 Attach with several running reviews

Rule: `rvw attach` shows a list of the running reviews to choose from.
Case: `rvw last` and `rvw uncommitted` both run in this worktree.

## TUL-9 Attach with no running review

Rule: `rvw attach` exits 1 and says that no review runs in this worktree.
Case: the human types `rvw attach` after the review was finished.

## TUL-10 Quitting the TUI

Rule: Quitting the last open client ends the review with exit status 4 and keeps the draft.
Case: the human quits the TUI without finishing, and no browser page is open.

## TUL-11 TUI killed

Rule: A killed TUI counts as a closed client.
Case: the human closes the Rex pane, or `kill -9` ends the TUI.

## TUL-12 TUI and browser together

Rule: A comment saved in one client shows in the other within 5 seconds.
Case: the TUI and a browser page are open on the same review, and a comment is added in the browser.

## TUL-13 Moving to the browser

Rule: One key in the TUI opens the same review in the browser and leaves the TUI running.
Case: the human wants to see a diagram drawn.

## TUL-14 After Finish

Rule: The TUI exits once the result was delivered, and a pane that rvw opened closes.
Case: the human sends the review from a pane that rvw opened in Rex.

## TUL-15 Delivery failure

Rule: The TUI stays open and shows that the agent did not get the result.
Case: the agent closed the stdout pipe before the human finished.

## TUL-16 Choosing the browser

Rule: The `--web` flag opens the browser instead of the TUI.
Case: Claude Code in a Rex pane runs `rvw uncommitted --web`.

## TUL-17 Focus of the new pane

Rule: The focus stays in the agent's pane when rvw opens the TUI pane.
Case: the human is typing a message to the agent when the pane opens.

## TUL-18 Position of the new pane

Rule: The TUI pane opens to the right of the agent's pane and takes half its width.
Case: Claude Code runs in a full-width Rex pane.

## TUL-19 herdr inside Rex

Rule: rvw opens the pane in herdr.
Case: herdr runs in a Rex pane, so the environment names both.

## TUL-20 Pointer to attach

Rule: Whenever rvw opens the browser, stderr also names the `rvw attach` command.
Case: Claude Code in Terminal.app runs `rvw last`.

## TUL-21 Human with redirected output

Rule: The TUI runs in that terminal, and the result goes only to the redirected stdout.
Case: the human types `rvw last > review.md` at a shell prompt.
Rejected: The browser opens, and the result goes only to the redirected stdout.

## TUL-22 Pane opens but the TUI does not start

Rule: After 10 seconds without a connected TUI, rvw opens the browser and says so on stderr.
Case: the shell in the new herdr pane waits at a prompt and never runs the command.

## TUL-23 Attach from another rvw version

Rule: `rvw attach` exits 1 and says that the running review was started by another version of rvw.
Case: rvw was upgraded while a review was open.

## TUL-24 Quit key

Rule: `q` and Ctrl+C ask before quitting.
Case: the human presses `q` by accident while no browser page is open.

## TUL-25 A human starts rvw inside Rex

Rule: The TUI opens in the terminal where the human typed the command.
Case: a human types `rvw last` in a shell inside Rex.

## TUL-26 Exit status of attach

Rule: `rvw attach` exits 0 when the human sends the review or quits.
Case: the human quits an attached TUI, and the starter exits 4.

## TUL-27 What another version is

Rule: Builds of different commits are different versions.
Case: two builds from neighbouring commits, neither with a release tag.

## TUL-28 A human pipes the seed

Rule: The TUI still opens in the terminal.
Case: `cat seed.json | rvw last --seed - > review.md` at a shell prompt.

## TUL-29 Order of the running reviews

Assumed: `rvw attach` lists the reviews from the oldest start to the newest.
Case: `rvw last` started at 9:00 and `rvw uncommitted` at 10:00 in one worktree.

## TUL-30 After a review that the agent did not get

Assumed: The TUI stays open until the human closes it, offers to copy the review, and exits 0.
Case: the agent closed the stdout pipe before the human sent the review.

## TUL-31 Send without a reply

Assumed: The TUI says that it is not known whether the agent got the review, and stays open until the human closes it.
Case: rvw is killed after the human pressed Ctrl+S in Finish.

## TUL-32 Terminal that cannot draw

Assumed: The browser opens when TERM is unset or `dumb`.
Case: an agent runs `rvw last` on a pseudo-terminal that nobody sees, with TERM=dumb.

## TUL-33 rvw in the background of a shell

Assumed: The browser opens.
Case: the human types `rvw last &` at a shell prompt.

## TUL-34 Quitting the TUI in the terminal where rvw was started

Assumed: rvw says that it ends in 10 seconds unless a review page is open, and does so.
Case: the human types `rvw last`, then quits with `q` and `y`.

## TUL-35 Messages of rvw while its terminal shows the TUI

Assumed: They appear after the TUI has closed.
Case: `kill` ends rvw, which says that the draft is kept.

## TUL-36 Attaching to an ID that does not run

Assumed: `rvw attach` exits 1 naming the ID.
Case: the human runs `rvw attach ABCD` after that review ended.

## TUL-37 herdr pane whose command cannot be started

Assumed: rvw closes the pane and opens the browser.
Case: `herdr pane split` succeeds and `herdr pane run` fails.
