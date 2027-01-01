# rvw

`rvw` is the human checkpoint in an agent loop. An agent runs one blocking command. You review the
change in a terminal and finish the review. `rvw` then prints your review on stdout for the
agent and exits.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/changed-since-viewed-dark.png">
  <img alt="A file that changed after it was marked viewed: the diff shows only the later change, and the title counts it against the whole change" src="docs/images/changed-since-viewed-light.png">
</picture>

macOS only. Requires `git` 2.50 or newer on `PATH`.

## Install

```sh
go install github.com/jacoelho/rvw/cmd/rvw@latest
```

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
| `--seed <file\|->` | add agent comments from a JSON seed document; `-` reads stdin |
| `--no-lsp` | do not start language servers; changed symbols and definitions are then not available |
| `-h`, `--help` | show help |

When you type the command in a terminal, the review opens there, and the result is printed when it closes; you can
redirect it with `rvw last > review.md`. When an agent runs it inside Rex or herdr, the review opens in a new pane beside the
agent (see [In Rex and herdr](#in-rex-and-herdr)). Otherwise, or when the pane does not open within 10 seconds, the review waits: run
`rvw attach` in the same worktree, in your own terminal.

`rvw attach <id>` opens one of several reviews. Closing a terminal keeps the review running while another one shows it.

### In Rex and herdr

A review that an agent starts opens in a new pane to the right of the agent's pane. It takes half the width, and the focus stays on
the agent. This needs no setup.

To see the review in a tab of its own, at full width, run one of these in the worktree while the review runs:

```sh
# Rex
rex run --interactive -- rvw attach

# herdr, with jq
herdr pane run "$(herdr tab create --cwd "$PWD" --focus | jq -r .result.root_pane.pane_id)" "rvw attach"
```

In herdr you can also press `ctrl+b` `c`, confirm the tab name with `enter`, and type `rvw attach` in the new tab. The tab shows the
same review as the pane. You can then close the pane, but save an open comment or summary there first: the tab shows only what is
saved.

To start a review yourself beside the current pane, in Rex:

```sh
rex split --interactive --keep-open -- rvw last
```

`--interactive` reads your shell's startup files, such as `~/.zshrc`, so that Rex finds `rvw` when they put it on `PATH`. `--keep-open`
keeps the result on screen after you send the review. In herdr, press `ctrl+b` `v` to split the pane side by side, and type `rvw last`
in the new one.

### In the terminal

From 100 columns, the file list appears beside the diff. Press `T` to hide the list for a full-width diff or show it again. In narrower terminals, `T` switches between the two. `tab` cycles through the list and the visible diff sides, restoring the list when it gets focus. The bottom row names the most useful keys, and `?` lists every key.

Press `s` for side-by-side review. Each side needs room, so the diff switches back to unified below 100 columns of diff space. A grey connector joins the first lines of an edit when its two sides are at different heights. Green wedges mark insertions and red wedges mark deletions. The numbers on either side of the gutter can move apart when only one side changes.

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
| `t`, `a` | the agent's order or the tree; the changes since your previous view or all changes |
| `S` | the changed declarations of a Go, Rust or TypeScript file |
| `g` | where the names on the line are defined and implemented |
| `1` `2` `3` `4` | the files, the agent's diagrams, the interface changes, the Go packages |
| `i` | in the packages: list all importers and imports of the package, and go to one |
| `r` | refresh to a new snapshot |
| `ctrl+s` | save a comment; open Finish, and there send the review |

The mouse works too: click files, lines and buttons, drag across line numbers to select a range, and scroll. Because
`rvw` takes the mouse, hold Option (iTerm2, Terminal) or Shift (most others) to select text in the terminal.

What the review shows:

- **File list.** Each changed file with its status, line counts, number of comments and viewed mark. Vendored directories
  (`node_modules/`, and `vendor/` beside a `go.sum`) and generated Go files (`// Code generated … DO NOT EDIT.`) start
  collapsed and get no line counts.
- **Diff.** Unified or side by side, with changed words marked, and syntax highlighting for Go, Go templates,
  JavaScript/JSX, TypeScript/TSX, shell, Makefile, Markdown (including fenced code and YAML front matter), Rust,
  Terraform/HCL, JSON, YAML, TOML, Python, Dockerfile, CSS and SQL. A pure rename has no line changes; its content can be shown
  as context and commented on.
- **What changed since you viewed a file.** A refresh keeps the viewed mark of each file that did not change. A file that did change
  opens on the changes made since you marked it; `a` shows all its changes. The same holds in the next review of the worktree for files you
  sent as viewed.
- **Refresh.** `rvw` checks every 10 s whether the change under review changed: a new commit, a moved base ref, or edited, added
  or deleted uncommitted files. It then offers a refresh. A refresh takes a new snapshot of the same source and carries your
  comments over: a line or range comment whose lines changed becomes a file comment, and one whose file left the change
  becomes a review comment. `rvw` lists the comments it moved.
- **Diagrams.** When the agent drew some, the review opens on the first one. Choosing a node opens the files it names. Parts marked
  added, removed or modified have their own styles, with a legend.
- **Interface changes.** The findings for the exported API of changed Go libraries, and the agent's own entries. The
  comparison is offline and uses the local Go toolchain and apidiff. Without Go or a dependency, libraries stay unchecked, and `rvw` says
  so. Press `i` for the report, including analysis totals and how many agent entries leave impact unspecified.
  In the report, `u` lists unchecked packages, `x` lists excluded directories and `Esc` returns to the selected change.
  An overlap between a finding and an agent's entry shows where the claim lands, not that it is correct.
- **Packages.** Which Go packages import which, with the change marked: `+` for an added package or import, `−` for a removed one,
  `~` for a package with changed files. `rvw` reads the imports from Git, so this works without Go. Imports made by test files are not
  shown.
- **Changed symbols.** The changed declarations of the shown Go, Rust or TypeScript file. This needs the language's own
  language server on `PATH`: `gopls` for Go, `rust-analyzer` for Rust, and `tsc` 7 or newer for TypeScript. `rvw` gives them the reviewed text only, and does not
  restrict what else they do. Start the review with `--no-lsp` to keep them from running. Imports and
  other top-level lines are not listed.
- **Definitions.** `g` on a line of Go, Rust or TypeScript shows the code that defines a name on it; `tab` shows its implementations, and
  `enter` opens the place in the diff when its file is part of the change. The code is that of the reviewed version. A name from the standard library or a
  dependency shows its documentation. This uses the same language servers, which read your worktree as they do in an editor, so the project's
  configuration can make them run programs. The first question in a project can take longer, while the server loads it.
- **Finish.** Write a summary, edit or delete any comment, including the agent's, then send the review, copy it as Markdown, or do both.
  You can also discard the review here.

In the search window, plain text finds changed files by fuzzy path; `path:12` opens the best match at line 12;
`:12` goes to line 12 of the shown file; `#text` searches the changed files' contents (at least 3 characters, a fixed
string, ignoring ASCII case unless the text has an ASCII uppercase letter).

### Exit status

| Status | Meaning | stdout |
| --- | --- | --- |
| 0 | review finished | the review |
| 1 | error, including a failed write of the result (the draft is kept) | empty |
| 2 | usage error | empty |
| 3 | review cancelled (the draft is deleted) | empty |
| 4 | the last terminal that showed the review was closed (saved draft changes are kept) | empty |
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

An agent can ask about a decision at the line that holds it:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/agent-question-dark.png">
  <img alt="An agent comment under a changed line that asks whether a failed payment should be sent again" src="docs/images/agent-question-light.png">
</picture>

Seeded comments have author `agent`; editing one makes it `human`. An invalid seed fails before
anything is served. When a draft is resumed, the seed's comments are ignored.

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

```text
/rvw-human-review review this branch against main, with review steps in reading order and a diagram
```

## Guarantees

- `git` is only run as a subprocess; `rvw` never changes refs, the index, worktree files or
  configuration. Uncommitted changes are snapshotted through a private copy of the index, which
  the change check also uses and which is deleted when the snapshot is released.
- `rvw` itself opens no network connection but the loopback listener. The language servers it starts for
  Changed symbols and definitions are not confined; `--no-lsp` starts none. Every request needs a random token,
  which stands only in a file that your user alone can read; the Host header and cross-origin writes (Sec-Fetch-Site and Origin) are
  checked.

## Development

```sh
make check   # format, lint, tests, race tests, vet, build
```

Documentation:

- [docs/contract.md](docs/contract.md): requirements; its header names the accepted revision.
- [docs/decisions.md](docs/decisions.md): rationale and rejected alternatives.
- [docs/architecture.md](docs/architecture.md): ownership, boundaries, lifecycle, bounds and trade-offs.
