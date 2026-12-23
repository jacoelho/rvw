# rvw

`rvw` is the human checkpoint in an agent loop. An agent runs one blocking command. You review the
change in a terminal or in your browser and finish the review. `rvw` then prints your review on stdout for the
agent and exits.

macOS only. Requires `git` 2.50 or newer on `PATH`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/files-dark.png">
  <img alt="The file list in the agent's order beside a file's diff" src="docs/images/files-light.png">
</picture>

## Install

```sh
go install github.com/jacoelho/rvw/cmd/rvw@latest
```

The web UI is embedded in the binary; no Node.js is needed to install.

## Usage

```sh
rvw last                                # the last commit
rvw branch [<base-ref>]                 # the commits on this branch since <base-ref>
rvw branch [<base-ref>] --uncommitted   # those commits plus uncommitted changes
rvw uncommitted                         # uncommitted changes, untracked files included
```

There is no default source. `branch` diffs from the merge base of `<base-ref>` and `HEAD`; without
a base ref it uses the target of `origin/HEAD`, and fails when that is not set. The base ref goes
directly after `branch`. Any argument there other than one of rvw's options is the base ref, even
if it starts with `-`; write a ref named like an option in full (`refs/heads/--json`). Ignored
files are never shown. Uncommitted changes are snapshotted with `git add -A` into a private index, so a large
untracked directory that is not ignored makes startup slow: add it to `.gitignore`.

Options:

| Option | Effect |
| --- | --- |
| `--json` | print the result as JSON instead of Markdown |
| `--web` | open the review in the browser, also from a terminal |
| `--seed <file\|->` | add agent comments from a JSON seed document; `-` reads stdin |
| `-h`, `--help` | show help |

`rvw` listens on a random port of `127.0.0.1` and prints the review URL on stderr. When you type the
command in a terminal, the review opens there, and the result is printed when it closes; you can redirect it with
`rvw last > review.md`. When an agent runs it inside Rex or herdr, the review opens in a new pane beside the agent.
Otherwise, with `--web`, or when the pane does not open within 10 seconds, `rvw` opens the URL in your default browser.
If the browser doesn't open, copy the URL from stderr into your browser while `rvw` is running. Keep the URL private.

While a review is running, `rvw attach` in its worktree opens it in your terminal; `rvw attach <id>` opens one of
several. Closing a terminal or a page keeps the review running while another one shows it.

### In the terminal

The terminal UI shows the same review as the page, with the file list beside the diff from 100 columns and one of them
below that. `tab` moves between them. The bottom row names the most useful keys, and `?` lists every key.

| Key | Action |
| --- | --- |
| `j` `k` | next, previous file |
| `n` `p` | next, previous hunk |
| `]` `[` | next, previous comment, also in other files |
| `c`, `C` | comment on the line, on the file |
| `V` | select lines, then `c` to comment on them |
| `enter` | edit the comment at the cursor, or show the lines left out there |
| `v` | mark the file viewed and go to the next one that is not; on a heading, mark all its files |
| `/`, `ctrl+k` | filter the file list; search file names, and file contents after `#` |
| `s`, `w`, `h` | side by side or unified; wrap long lines; hide whitespace changes |
| `t`, `a` | the agent's order or the tree; the changes since your last review or all changes |
| `S` | the changed declarations of a Go file |
| `1` `2` `3` `4` | the files, the agent's diagrams, the interface changes, the Go packages |
| `i` | in the packages: list all importers and imports of the package, and go to one |
| `r` | refresh to a new snapshot |
| `o` | open the review in the browser |
| `ctrl+s` | save a comment; open Finish, and there send the review |

The mouse works too: click files, lines and buttons, drag across line numbers to select a range, and scroll. Because
`rvw` takes the mouse, hold Option (iTerm2, Terminal) or Shift (most others) to select text in the terminal.

### In the browser

- The file tree shows each changed file's status, line counts, comment count and viewed mark.
- Vendored directories (`node_modules/`, and `vendor/` beside a `go.sum`) start collapsed. Generated Go files
  (`// Code generated … DO NOT EDIT.`) are grouped per directory, collapsed. Neither gets line counts.
- A pure rename has no line changes; its whole content can be expanded as context and commented on.
- The diff is shown unified or side by side, with changed words highlighted and syntax highlighting
  for Go, Go templates, JavaScript/JSX, TypeScript/TSX, shell, Makefile, Markdown (including fenced code and YAML front matter), Rust,
  Terraform/HCL, JSON, YAML, TOML, Python, Dockerfile, CSS and SQL. Wrap lines wraps long lines instead of scrolling sideways.
- Click a line number to comment on it; shift-click, or drag across line numbers, to select a
  range. Comment on a whole file from its header, or on the whole review from the Finish dialog.
- **Finish** opens the Finish dialog: write a summary, curate every comment (including the
  agent's), each shown with the code it is on and edited in place, copy the review as Markdown,
  and send it, or copy and send in one step with Copy and finish. Cancel is in the same dialog.
- While the page is visible, `rvw` checks every 10 s whether the change under review changed: a new
  commit, a moved base ref, or edited, added or deleted uncommitted files. A notice then offers
  **Refresh**, which is also in the header. Refresh takes a new snapshot of the same source and
  carries your comments over: a line or range comment whose lines changed becomes a file comment,
  and one whose file left the change becomes a review comment, with its text kept; the page lists
  the moved comments. Other open tabs reload.
- When the seed has diagrams or interface changes, or the change touches Go packages, a column of tabs beside the sidebar switches it
  between Diagrams, Interface changes, Packages and Files, each tab showing its count. The tab follows what
  the page shows: opening a file chooses Files.
- When the agent's seed has diagrams, the page opens on the first one, drawn with the bundled
  [pele](https://github.com/obsidianmd/pele) renderer, and the Diagrams tab lists them; clicking a
  node opens the files it names. Parts the agent marks added, removed or modified are drawn in their
  own styles, with a legend.
- **Interface changes** lists exported API findings for changed Go libraries and any agent
  entries. Choose **Breaking** to isolate incompatible changes or **Agent** for the original
  seed. Select a package to narrow the results. Open either declaration at its source lines.
  An unchanged file has a location only. A linked cause can explain a change elsewhere.
  Overlaps show where a claim lands. They cannot establish that it is correct or complete.
- The offline comparison uses the local Go toolchain and apidiff. It reports breaking or
  compatible findings, unlocated diagnostics and unchecked work separately. Tests, commands,
  vendored code and manifest-only changes do not select libraries. Missing Go or missing
  dependencies can leave libraries unchecked. Files, comments and Finish remain available.
- **Packages** shows which Go packages import which, with the change marked: green `+` for an added package or import, red
  `−` for a removed one, orange `~` for a package with changed files. It starts from the change. Click the number on a
  package to add its importers or imports, or search for any package. Drag or scroll to move, scroll with `⌘` to zoom, and choose a package to
  open its changed files. `rvw` reads the imports from Git, so this works without Go. Imports made by test files are not shown.
- In **Files**, open **Changed symbols** for Go header, body and documentation edits, including
  commands and tests. This reads the displayed file pair and works without Go. Formatting
  counts. Build selection, test coverage and compatibility are separate questions. In Since,
  choose **Show all** first.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/diagram-dark.png">
  <img alt="An agent's diagram of the change, with added and modified parts marked" src="docs/images/diagram-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/interface-changes-dark.png">
  <img alt="The Interface changes tab: each change by name beside its card with the quoted lines" src="docs/images/interface-changes-light.png">
</picture>

Keys:

| Key | Action |
| --- | --- |
| `j` / `k` | next / previous file |
| `n` / `p` | next / previous hunk |
| `]` / `[` | next / previous comment |
| `c` | comment on the current line or selection |
| `v` | toggle viewed and go to the next unviewed file |
| `s` | toggle unified / split view |
| `w` | toggle Wrap lines |
| `←` / `→` | scroll the split view sideways |
| `/` | focus the file filter |
| `d` / `D` | show the agent's diagram shown last, then the next / previous one |
| `⌘K` | search: files, `path:line`, `:line`, `#text` |
| `⌘↵` | save the comment; in the Finish dialog, send; elsewhere, open Finish |
| `Esc` | close the editor, else the dialog, else return from a diagram, the interface changes or the packages to the file |

In the search palette, plain text finds changed files by fuzzy path; `path:12` opens the best match at line 12;
`:12` goes to line 12 of the shown file; `#text` searches the changed files' contents (at least 3 characters, a fixed
string, ignoring ASCII case unless the text has an ASCII uppercase letter).

### Exit status

| Status | Meaning | stdout |
| --- | --- | --- |
| 0 | review finished | the review |
| 1 | error, including a failed write of the result (the draft is kept) | empty |
| 2 | usage error | empty |
| 3 | review cancelled (the draft is deleted) | empty |
| 4 | the review page was closed (saved draft changes are kept) | empty |
| 130 / 143 | interrupted by SIGINT / SIGTERM (the draft is kept) | empty |

Everything other than the review goes to stderr.

### Drafts

Every change you make is saved before the UI acknowledges it, under
`~/Library/Application Support/rvw/drafts`. Running the same command on the same change resumes
the draft; any different content starts a new review. A refresh saves the draft under the new
snapshot and deletes the old one. Only one session can review a given change at a time. Drafts
unused for 30 days are deleted.

### Seeding agent comments

```sh
rvw branch main --seed findings.json
```

```json
{"comments": [
  {"target": "review", "body": "..."},
  {"target": "file", "path": "a.go", "body": "..."},
  {"target": "line", "path": "a.go", "side": "new", "line": 12, "body": "..."},
  {"target": "range", "path": "a.go", "side": "old", "start": 3, "end": 9, "body": "..."}
]}
```

Seeded comments have author `agent`; editing one makes it `human`. An invalid seed fails before
anything is served. A seed is ignored when a draft is resumed.

## Result

Markdown by default:

````markdown
# Review

Source: branch main..HEAD (base 1a2b3c4, head 5d6e7f8)

## Summary

> Please split the parser change out.

## Comments

### `internal/source/git.go`:40-44 (new)

```
<the quoted code lines>
```

(agent)
> This retries without a bound.
````

With `--json`, one JSON document with the source, tree IDs, summary and comments
(author, target, quoted code lines, body). Line numbers refer to the reviewed snapshot.

## Agent skill

[`skills/rvw-human-review`](skills/rvw-human-review/SKILL.md) tells an agent when to ask for
review, how to capture each job privately, and how to act on a complete result. In Claude Code, invoke it
with `/rvw-human-review` and ask for review steps and diagrams in the same prompt:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/claude-code-dark.gif">
  <img alt="Claude Code runs /rvw-human-review, writes a seed with review steps and a diagram, and rvw opens on the diagram and then the files in reading order" src="docs/images/claude-code-light.gif">
</picture>

## Guarantees

- `git` is only run as a subprocess; `rvw` never changes refs, the index, worktree files or
  configuration. Uncommitted changes are snapshotted through a private copy of the index, which
  the change check also uses and which is deleted when the snapshot is released.
- The only network connection is the loopback listener. API requests need a random token from the
  URL fragment; the Host header, cross-origin writes (Sec-Fetch-Site and Origin) and a content
  security policy are enforced.

## Development

```sh
make check   # format, lint, web build freshness, tests, race tests, vet, build
make web     # rebuild web/dist after changing web/src (needs Node.js)
make web-check  # type-check and compare the in-memory build with web/dist
make design  # refresh DESIGN.md after changing theme or spacing tokens
```

`make web-check` leaves the worktree and index alone. It checks the files on disk, so
you can run it before staging. Commit the rebuilt `web/dist` alongside source changes.

[DESIGN.md](DESIGN.md) describes the UI using the [Google DESIGN.md format](https://github.com/google-labs-code/design.md).
Edit the visual tokens in `web/src/app.css` and the component mappings in `web/scripts/design.mjs`.
Run `make design` to update the generated front matter above typography. Edit the typography
and prose directly. `make lint` checks for drift.

Documentation:

- [docs/contract.md](docs/contract.md): requirements; its header names the accepted revision.
- [docs/decisions.md](docs/decisions.md): rationale and rejected alternatives.
- [docs/architecture.md](docs/architecture.md): ownership, boundaries, lifecycle, bounds and trade-offs.
