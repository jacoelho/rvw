# AGENTS.md

## Product and authorities

`rvw` is the human checkpoint in an agent loop. An agent runs one blocking command; a human reviews
the change in a terminal UI and finishes the review; `rvw` prints the review on stdout and exits.

It reviews exactly three sources: the last commit (`rvw last`), the commits on the current branch
since a base ref (`rvw branch [<base-ref>]`), and uncommitted changes (`rvw uncommitted`), the last
two combinable as `rvw branch [<base-ref>] --uncommitted`. It has exactly one output: the review result
on stdout, as Markdown or, with `--json`, as JSON. `rvw validate --seed <file|-> <source>` checks a seed against
a source without starting a review; it writes nothing to stdout.

Do not introduce new review sources or output modes, GitHub access, or an MCP server unless
explicitly requested. Avoid unrelated feature expansion.

[The contract](docs/contract.md) is the product and runtime authority. Its header names the accepted
revision; do not describe a later revision as accepted unless the repository owner explicitly accepts
it. [The decision record](docs/decisions.md) holds the rationale and rejected alternatives.
[The architecture](docs/architecture.md) is the architecture entry point; update it when ownership,
boundaries, lifecycle, bounds or trade-offs change.

## Non-functional requirements

- Support macOS only. Do not add Linux, Windows or WebAssembly code, build tags, tests or CI.
- Obtain every Git fact from the `git` executable through the single runner in `internal/source`.
  Do not parse Git objects or reimplement Git behaviour.
- Open no network connection other than the loopback review listener. The one exception is what the user's own
  language servers open for Changed symbols and definitions (INV-PLAT-003, INV-PLAT-006).
- Leave the repository's index, worktree files, configuration and refs unchanged. The one exception, if contract
  revision 3 is accepted, is the retention refs under `refs/rvw/` (INV-PLAT-004).
- Design for at least 1,000 changed files of at least 10,000 lines each, plus hundreds of comments.
  The server reads a file's patch and contents only when the UI asks for it and retains nothing
  per file; the UI renders only visible rows plus bounded overscan.
- Validate external data at boundaries: seed documents, HTTP requests, and `git` output.
- The terminal UI (`internal/tui`) is a client of the loopback HTTP API. It never imports `internal/server`,
  `internal/review` or `internal/source`.
- The server owns all review calculations, including line numbers, change blocks, line pairing,
  word highlights and expandable gaps. Return those results through the API. The terminal UI handles
  input, presentation state, layout and rendering only. It must never derive or recompute review data.

## Checks

`make check` runs formatting, lint, tests, race tests, vet and the build; it must pass before a change is done.
