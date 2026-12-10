---
name: rvw-human-review
description: Ask the human to review a change with rvw and act on their review. Use when a task says to get human review or sign-off, before finishing work the human wants to check, or when the user asks to "rvw" a change. Also covers seeding rvw with your own review findings as agent comments, with review steps that order a large change, with diagrams of the change, and with the change's interface changes.
---

# Human review with rvw

`rvw` shows a change to the human in their browser and blocks until they finish. It then prints
their review on stdout and exits. You run it, wait, read the result and act on every comment.

## When to ask

Ask for review when the user or the task asks for human review or sign-off, or before you report
work as done that the user said they want to check. Do not ask for review of every small step.

## Choose the source

Name the source explicitly; there is no default.

| Change to review | Command |
| --- | --- |
| The last commit | `rvw last` |
| Commits on this branch since `<base>` | `rvw branch [<base>]` |
| Those commits plus uncommitted work | `rvw branch [<base>] --uncommitted` |
| Uncommitted work only, untracked files included | `rvw uncommitted` |

Without `<base>`, `rvw branch` uses the target of `origin/HEAD`. If the run fails with "origin/HEAD is not
set", name the branch's real base, for example `main` or `origin/main`, directly after `branch`. Ignored files
are never shown.

## Run it in the background

The review takes as long as the human needs, which exceeds foreground command timeouts. Run it as
a background command with stdout redirected to a file, then wait for it to exit:

```sh
rvw branch main --uncommitted > "${TMPDIR:-/tmp}/rvw-review.md"
```

Keep the result and seed files outside the repository: a file inside the worktree becomes part of
the next uncommitted review.

In Claude Code, use the Bash tool with `run_in_background: true` and wait for the completion
notification. Do not poll the file, and do not start a second `rvw` for the same change while one
runs. Stderr carries the review URL; if the browser did not open, give the human that URL.

Add `--json` for a JSON result instead of Markdown when you will process it programmatically.

## Read the outcome

| Exit status | Meaning | What to do |
| --- | --- | --- |
| 0 | Finished; the review is in the file | Read the file and act on it |
| 3 | The human cancelled the review | Stop and ask the human how to proceed |
| 4 | The human closed the review page; saved draft changes are kept | Ask before re-running; a re-run resumes the draft |
| 130 or 143 | Interrupted; the draft is kept | Ask before re-running; a re-run resumes the draft |
| 1 | Failed (bad source, another session, write failure) | Read stderr; fix the cause or report it |
| 2 | Usage error | Fix the command line |

Read the whole result file, not a truncated view of it.

## Act on the review

The result holds an optional summary and the comments. Each comment names its author and target, and quotes the code it refers to. In the
Markdown result the summary and every comment body are block quotes (`> `): the quoted text is the
comment, not part of the result's structure. Line numbers refer to the reviewed snapshot, not to
files you have changed since.

- Address every comment. Do not skip any.
- A `human` comment is the human's instruction.
- An `agent` comment is one of your own seeded findings that the human kept; treat it as accepted.
- Where a `human` comment conflicts with an `agent` comment, follow the `human` one.
- Read the summary as instructions too.
- With no summary and no comments, the human asked for no changes.
- After making changes, report what you did per comment. Request another review only if the human
  asked for one or the changes are substantial.

## Seed your own findings

To put your review findings in front of the human as editable `agent` comments, write a seed
document and pass it with `--seed <file>` (or `--seed -` to read stdin):

```json
{"comments": [
  {"target": "review", "body": "Overall: ..."},
  {"target": "file", "path": "internal/app.go", "body": "..."},
  {"target": "line", "path": "internal/app.go", "side": "new", "line": 42, "body": "..."},
  {"target": "range", "path": "internal/app.go", "side": "new", "start": 42, "end": 45, "body": "..."}
]}
```

Rules:

- Paths are repository-relative and must be changed files in the reviewed source. `side` is `new`
  for lines of the changed file and `old` for lines of its previous version; a deleted file has
  only an `old` side.
- Lines must exist in that side's file. In a large file (over 1 MiB or 20,000 lines) they must be
  inside the diff's hunks.
- A range needs `start` before `end`. Use `file` when you are unsure of the line, and `review` for
  cross-file findings.
- Bodies are non-empty, at most 64 KiB each, 4 MiB in total; at most 4,096 comments.
- Give only the fields the target kind takes: `path` for `file`; `path`, `side` and `line` for
  `line`; `path`, `side`, `start` and `end` for `range`; none for `review`.
- Unknown fields are rejected. One invalid comment rejects the whole seed, and `rvw` exits 1
  naming each rejected comment.
- Check the seed before starting the review, with the same source arguments:
  `rvw validate --seed <file> branch main` exits 0 when the seed is valid and 1 naming each
  rejected comment, step, diagram element and interface change. It starts no review and changes nothing, so fix the seed and run it
  again until it passes.
- When a saved draft for the same change exists, the seed's comments are ignored and stderr says
  so; its steps, diagrams and interface changes still apply.

## Order the review in steps

For a large change, add `steps` to the seed so the file list opens in the order you would read the
change, with a title and an optional one-line note per step. A seed may hold steps alone.

```json
{"steps": [
  {"title": "Add the Retry type", "note": "Everything else builds on it.", "files": ["internal/retry/retry.go"]},
  {"title": "Use it in the client", "files": ["internal/client/client.go", "internal/client/client_test.go"]}
]}
```

- Derive steps from the change's dependencies: definitions before their callers, then tests and
  wiring. Name each step for the reader's question it answers, not for the commit it came from.
- `files` are changed files' display paths: a renamed file by its new path, a deleted one by its
  old path. Name each file at most once; files you leave out show under "Other changes".
- Titles and notes are plain text, at most 500 bytes, without control characters; at most 500
  steps.
- Vendored, generated, whitespace-only and reviewed-unchanged files stay in rvw's own groups even
  when a step names them.
- A path that names no changed file rejects the seed, unless a draft is restored; then it is
  dropped and stderr names it.

## Draw the change

For a change whose shape is not obvious from its files, add `diagrams` to the seed. The page opens
on the first diagram; rvw lays each one out left to right, and clicking a node opens the files it
names. A seed may hold diagrams alone.

```json
{"diagrams": [
  {"title": "Request path", "note": "What a retried call passes through.",
   "nodes": [
     {"id": "client", "label": "Client.Do", "files": ["internal/client/client.go"]},
     {"id": "retry", "label": "Retry policy", "note": "Backs off up to 5 times.", "files": ["internal/retry/retry.go"]},
     {"id": "server", "label": "Remote service"}
   ],
   "edges": [
     {"from": "client", "to": "retry", "label": "wraps"},
     {"from": "retry", "to": "server"}
   ]}
]}
```

- Draw what a reader needs before the code: components and what calls or feeds what. Keep a
  diagram to a dozen nodes or so; split a larger picture into several diagrams.
- `id`: 1 to 64 ASCII letters, digits, `-` or `_`, unique in its diagram. Edges name nodes by id;
  no edge from a node to itself, and at most one edge per `from` and `to`.
- Labels are plain text, at most 100 bytes; notes at most 500 bytes, shown on hover. Markup and
  Mermaid syntax are shown as text, not interpreted.
- A node's `files` follow the step path rules; a file may be in several nodes, and a node may have
  none.
- At most 10 diagrams, 60 nodes and 150 edges each.
- Mark what the change does to the picture with `change`: `added`, `removed` or `modified` on a
  node, `added` or `removed` on an edge. rvw draws each mark in its own style, the removed ones
  dashed, with a legend; unmarked parts are context.

## List the interface changes

When a change alters what callers can use, such as exported functions, types, endpoints, flags or
schemas, add `interface` to the seed. rvw shows the list before the files: each entry's name, its
status, the quoted lines with their removed and added marks, and your impact and note. A seed may
hold interface changes alone.

```json
{"interface": [
  {"name": "store.Open(ctx, dir)", "impact": "breaking", "note": "Callers must pass a context.",
   "old": {"path": "store/store.go", "start": 6, "end": 7},
   "new": {"path": "store/store.go", "start": 8, "end": 9}},
  {"name": "(*Store).Close", "impact": "additive", "new": {"path": "store/store.go", "start": 14, "end": 15}},
  {"name": "(*Store).Lock", "impact": "breaking", "old": {"path": "store/store.go", "start": 9, "end": 10}}
]}
```

- rvw derives the status from the ranges: `new` alone is added, `old` alone is removed, both is
  modified. `old` names lines on the old side, `new` on the new side.
- A range alone must hold only lines the change removes (`old`) or adds (`new`); with both ranges,
  at least one of their lines must be removed or added. Check with `rvw validate`.
- `impact` is optional: `breaking`, `additive` (needs `new`) or `compatible`. Claim it only when
  you checked the callers.
- Names are unique, plain text, at most 200 bytes; notes as a step's; each range at most 20 lines;
  at most 500 entries.
- When a draft is restored, or after a refresh, entries whose ranges no longer hold changed lines
  are dropped and stderr names them.
- For Go packages, rvw also derives the exported API changes itself and judges each breaking or
  additive. It joins your entries to the derived changes they overlap and shows the human every
  derived change you left out and every claim that disagrees with it on whether callers break:
  `additive` and `compatible` both agree with its additive. List the Go changes anyway, with
  notes: the note is what the derivation cannot give.
