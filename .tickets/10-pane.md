# 10: Open the TUI in a pane beside the agent

Delivers: TUL-2, TUL-5, TUL-6, TUL-14, TUL-17, TUL-18, TUL-19, TUL-22
Tests: acceptance/10

Inside Rex or herdr, rvw opens the TUI in a new pane and leaves the focus where it was. When the pane or the TUI does not start, the browser opens.

## Acceptance

1. Journey: an agent runs `rvw uncommitted` with REX_BLOCK=b7, the fake `rex` runs the pane command on a pseudo-terminal, the human comments and sends the review 15 s later - command line, screen and `ps`; catches: a browser beside the pane, stolen focus, a wrong position, a leaked token, a pane left open; expected: one `rex split` beside b7, to the right (given or by default), ratio 50 (given or by default), `--focus=false`, no `--keep-open`; the token is absent from the `rex` arguments and from the pane process's command line and environment; `open` is never called; the agent's stdout is the exact Markdown with the comment, exit 0; the pane command exits; doubles: fake `rex` that runs the command, fake `open`; reuse: none [TUL-2, TUL-6, TUL-14, TUL-17, TUL-18]
2. The same start with HERDR_ENV, HERDR_PANE_ID=w1:p1 and REX_BLOCK all set - command line and screen; catches: a pane in the outer program, wrong herdr options; expected: `rex` is not called; `herdr pane split` targets w1:p1 with direction right, ratio 0.5 and `--no-focus`; `herdr pane run` then starts the TUI in the returned pane; after sending, the agent gets the review and the pane's shell ends or `herdr pane close` names that pane; doubles: fakes `herdr`, `rex` and `open`; reuse: none [TUL-19, TUL-14, TUL-17, TUL-18]
3. The pane fails in two ways: the fake `rex split` prints `no such block` and exits 1; in a second run the fake `herdr` accepts both commands but never runs the TUI - command line; catches: a review nobody can reach, a swallowed error, an endless wait, a fallback that comes too early; expected: with `rex`, `open` is called once with the review URL, stderr contains `no such block` and `rvw attach`, and the review can be finished with exit 0; with `herdr`, `open` is not called in the first 9 s and is called once by 15 s, and stderr says the terminal UI did not start and names `rvw attach`; doubles: fakes `rex`, `herdr` and `open`; reuse: TestBrowserOpenFails as the model [TUL-5, TUL-22]

## Out of scope

Other terminal programs, such as tmux.
