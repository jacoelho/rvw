# 09: Run the TUI when a human starts rvw in a terminal

Delivers: TUL-4, TUL-16, TUL-21, TUL-25, TUL-28
Tests: acceptance/09

rvw runs the TUI in the terminal it was started from and prints the result there after the TUI closes, or only to a redirected stdout. --web opens the browser instead.

## Acceptance

1. Journey: a human runs `rvw last` on a terminal, comments with `c` and Ctrl+S, and finishes; repeated with REX_BLOCK set - screen; catches: the browser opening, a result lost with the TUI's screen, a pane for a human; expected: the TUI runs in that terminal, after it closes the terminal shows the Markdown review with the comment, exit 0, and neither `open` nor `rex` is called; doubles: fakes `open` and `rex`; reuse: none [TUL-4, TUL-25]
2. `rvw last > review.md` on a terminal, and the same with the seed piped to `--seed -` - screen and file; catches: screen codes in the file, a result printed twice, no TUI when stdout is redirected; expected: the TUI runs in the terminal, review.md is the exact Markdown and nothing else, the terminal never shows `# Review`, and `open` is not called; doubles: fake `open`; reuse: none [TUL-21, TUL-28]
3. `rvw last --web` on a terminal, and agent-started `rvw uncommitted --web` with REX_BLOCK set - command line; catches: a flag that only works for one kind of start; expected: each time `open` is called once with the review URL, `rex` is not called, no file list is drawn, and stderr contains `rvw attach`; doubles: fakes `open` and `rex`; reuse: none [TUL-16]

## Out of scope

Panes.
