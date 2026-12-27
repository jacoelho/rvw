---
name: rvw-human-review
description: Ask the human to review a change with rvw and act on their review. Use when a task says to get human review or sign-off, before finishing work the human wants to check, or when the user asks to "rvw" a change. Also covers seeding rvw with your own review findings and questions as agent comments, with review steps that order a large change, with diagrams of the change, and with the change's interface changes.
---

# Human review with rvw

`rvw` shows a change to the human in a terminal and blocks until they finish. It then prints
their review on stdout and exits. You run it, wait, read the result and act on every comment.

## When to ask

Ask for review when the user or the task asks for human review or sign-off, or before you report
work as done that the user said they want to check. Do not ask for review of every small step.

When the human wants to review the work and it adds new types, contracts or data formats that much other code will build
on, offer one earlier review: once those exist, and before you build on them. Changing them later costs the most. Ask
first; if the human declines, or you work without them, continue and review at the end.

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

## Own one local job

Use a local macOS job that the main session can track, wait for and interrupt while the human
can still send messages. Check permission to use loopback and private temporary storage. If the host loses jobs or exit status on a timeout, have the human run the
CLI independently. Keep the worktree stable until the job ends,
also in an earlier review: do not build further while the human reads.

Choose the source above and use exactly the same source arguments for validation and review.
Keep seeds outside the worktree. Validate any seed first, for example
`rvw validate --seed "$seed" branch main --uncommitted`. Stop on failure. With `--seed -`,
supply a fresh copy on stdin for each command. Add `--json` to the review only for a JSON result, and `--no-lsp` only when the human wants no language servers started.

In a separate setup step, create a fresh directory outside the worktree and retain its exact
path. Stop if setup fails. Verify it belongs to this job and has mode 0700.

```sh
mktemp -d /private/tmp/rvw.XXXXXXXX
```

Pass the returned path explicitly as `run` to a tracked background job. For example, with
the uncommitted source and no seed, run the following **in that job**. Use the selected source
and flags in place of the example as needed.

```sh
set -eu
: "${run:?missing private job directory}"
umask 077
set -C
exec rvw uncommitted >"$run/result" 2>"$run/diagnostics"
```

Retain the job handle. The two files must be new, distinct and mode 0600. Keep both streams
out of chat. Avoid detached shells, shared names and pipes that could fill.

Inside Rex or herdr, `rvw` opens the review in a pane beside yours. Otherwise, or when the pane fails, the review waits.
Before you wait, tell the human that the review is ready and that `rvw attach`, run in the worktree in their own terminal,
opens it. Give them the local diagnostics path alone, and do not print diagnostics in tool output. Private files do not
protect against same-user processes. Only the human operates the review. Keep the original job through long waits. A wait timeout, a notification, a file
or a visible Finish acknowledgement cannot establish delivery.

## Read the outcome

Wait for the original exit status. If an interrupt races Finish, use the actual outcome.

| Exit | Action |
| --- | --- |
| 0 | Read the entire result exactly once, in chunks if needed, and act on it below. |
| 3 | Confirmed Cancel discarded the draft. Stop for the human. |
| 4 | Review closed in every terminal. Saved draft kept. Ask before resuming. |
| 130 or 143 | Interrupted before decision. Saved draft kept. Ask before resuming. |
| 1 | Reject even partial stdout. A delivery failure keeps the draft. A lock conflict belongs to a different job. |
| 2 | Correct the invocation before review. |
| Unknown or abrupt termination | Reconcile the original job and files privately. |

On failure have the human inspect diagnostics locally. Retain a sanitised cause and any draft
path before cleanup. If status is lost, output is unreadable or ownership fails, interrupt and
reap the original job if still owned. Preserve any possible result privately until the human
reconciles the original task and files. A failed read after success can leave no draft.
Never infer approval or retry automatically.

After exit and consumption or reconciliation, remove only the files this job created and
then its empty directory. Clean up a failed setup the same way.

## Act on the review

The result holds an optional summary and the comments. Each comment names its author and target, and quotes the code it refers to. In the
Markdown result the summary and every comment body are block quotes (`> `): the quoted text is the
comment, not part of the result's structure. Line numbers refer to the reviewed snapshot, not to
files you have changed since.

- Address every comment. Do not skip any.
- A `human` comment is the human's instruction.
- An `agent` comment is one of your own seeded findings that the human kept; treat it as accepted. A question is the
  exception: see [Ask about your decisions](#ask-about-your-decisions).
- Where a `human` comment conflicts with an `agent` comment, follow the `human` one.
- Read the summary as instructions too.
- With no summary and no comments, the human asked for no changes.
- After making changes, report what you did per comment. Request another review only if the human
  asked for one or the changes are substantial. An earlier review does not replace the review of the finished work.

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
  again until it passes. For a risky change, [another agent then checks the seed](#check-the-seed-with-another-agent).
- When a saved draft for the same change exists, the seed's comments are ignored and stderr says
  so; its steps, diagrams and interface changes still apply.

## Ask about your decisions

Where the task left something open and you decided it, ask the human at the code that holds the decision. Seed the question as
a `line` or `range` comment:

```json
{"target": "line", "path": "internal/retry/retry.go", "side": "new", "line": 18,
 "body": "Question: should a failed payment be retried? I retry it up to 3 times. The alternative is to fail at once and let the caller decide. If the provider took the payment but the first reply was lost, the customer pays more than once. I traced that internal/refund can return a payment by its id, but only after somebody notices the duplicate, and we never get the id of a payment whose reply was lost. I searched the repository and found no check for duplicates, so I assume nobody notices until the customer complains."}
```

- Begin the body with `Question:`. State the choice you made and the alternative you did not take. Then say what follows if the
  choice is wrong: who it affects, whether it can be undone, and whether anyone would notice. State as fact only what you
  checked, and mark the rest as an assumption.
- Keep a list of all open decisions, ranked by the damage of a wrong choice, even when one line holds the choice. Damage is greater
  when it reaches users or their data, cannot be undone, or stays unnoticed. Ask about the worst, at most five. Do not ask what the
  task, the code or a test already answers. With no open decision, ask nothing.
- When you added something the task did not ask for, such as a feature, a setting or a dependency, rank it with your other choices. An
  addition that can do serious damage and ranks among the first four gets its own question at its code. Use one of the five for all
  other additions: a `review` comment that lists them, the most harmful first, gives the place of each and the harm it can do, and asks
  for each one whether to keep it. When only one is left, ask about it at its code instead.
- Tell the human that they answer by editing the comment, which makes them its author. The edited text may still hold your
  question; act on the answer in it.
- A question that is still an `agent` comment, or is missing from the result, is **unanswered**. Keep the choice you stated,
  list the question as unanswered in your report, and never say that the human approved it.
- A restored draft ignores the seed's comments, so new questions and findings do not show there. Give those in your report.

A change is **risky** when it touches a public contract, persisted data, security or concurrency, or is too large to read in one
sitting. For a risky change, let another agent write the questions, if you can start one. Give it the task, the diff, the repository at
the reviewed version, the rules above and the check below, not your reasoning. Ask for the decisions the diff makes that the task does
not settle: the questions, and the ranked list of the decisions it left out, each with its place, its damage and the claims behind its
rank, and for those that the check covers also what it searched and what it assumes. The author of a decision often does not see that
it was one. After that, a different agent [checks the finished seed](#check-the-seed-with-another-agent).

Before you give the human the questions, your own or another agent's, in the seed or in your report, check them and the lines they name
against the code. Check every claim that something is lost, does not exist, is the only one, never happens, goes unnoticed, cannot be
undone or can be repaired. Do the same for the three decisions ranked just below your questions, and for up to five lower ones that you
ranked low because you believe that their damage is repaired, noticed, impossible or reaches nobody. Take those that would do the most
damage if you are wrong. Note in the list what you searched and what you assume. Just before you start the review, after every check
and correction, tell the human each decision that you left out because of an assumption, and how many you did not check. These are the
checks:

- List everything that the changed code writes, deletes or sends, such as files, tables, logs and calls to other systems. Search the
  rest of the code for what copies, detects or restores it. Look in each place for a case that proves the claim wrong. For a claim
  about callers, inputs or states, search for one that proves it wrong.
- When you find a case, correct the claim, or limit it to the case and the time for which it holds. When you find none, say what you
  searched, and mark what you could not check as an assumption.
- When two of your comments disagree, check both against the code and correct the wrong one.
- Say that something repairs the damage, such as a retry, a later run, a restore, an undo command or a manual fix, only after you
  followed it from the state that the failure leaves: run it in a copy that cannot reach real data or systems, or trace it in the code.
- When a correction changes the damage, rank the decisions again and choose the questions by the rules above. Check each new or
  rewritten question, and each decision that moved up to the three below them, in the same way.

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
- When many files got the same edit, such as a rename, put them in one step of their own after the definition, even when that
  places them before other callers. Compare the added and removed lines of those files with a command first, and leave out
  each file that differs. In the note, state the edit and how you compared it. Do not tell the human to skip those files.
- Put the files that one command generates from other files, such as an API client, in a step of their own, right after the
  step that holds their input. Before the review, run the command in a copy of the reviewed version and compare; for `rvw last` and
  `rvw branch` without `--uncommitted`, that version leaves out uncommitted edits. In the note, give the command and the result.
  Leave a file that differs out of this step.
- The human can miss a note, so also seed a comment when you could not run the command, or when a file differs or should have changed. Put
  it on that file, or on `review` when the file is not in the change.
- Keep snapshots and golden files with the tests that use them, because regenerating them repeats a bug in the code. Do not tell
  the human to skip generated files.
- `files` are changed files' display paths: a renamed file by its new path, a deleted one by its
  old path. Name each file at most once; files you leave out show under "Other changes".
- Titles and notes are plain text, at most 500 bytes, without control characters; at most 500
  steps.
- Vendored, whitespace-only and reviewed-unchanged files, and Go files marked `// Code generated ... DO NOT EDIT.`, stay in rvw's
  own groups even when a step names them. A step left with no file is not shown, so name the command for generated Go files in
  the note of the step that holds their input, or in a `review` comment when their input did not change.
- A path that names no changed file rejects the seed, unless a draft is restored; then it is
  dropped and stderr names it.

## Draw the change

For a change whose shape is not obvious from its files, add `diagrams` to the seed. The review opens
on the first diagram; rvw lays each one out, and choosing a node opens the files it names. A seed may hold diagrams alone.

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
- Labels are plain text, at most 100 bytes; notes at most 500 bytes, shown for the selected
  node. Markup and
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
- For changed Go libraries, rvw separately reports breaking or compatible-by-apidiff findings.
  One range may intersect several declarations. Overlap only locates your claim. A different
  impact means exactly one assessment is breaking. A package diagnostic may have no location,
  and unchecked packages have no verdict. Explain caller context in the note.

## Check the seed with another agent

For a [risky change](#ask-about-your-decisions), let a fresh agent try to prove the finished seed wrong before you start the review,
also when the seed has no questions. Use an agent that wrote no part of the seed and no question. If you cannot start one, tell the
human that no other agent checked the seed.

Give it the whole seed, any questions for your report, the left-out decisions whose claims you checked, the task, the diff and the
repository at the reviewed version, not your reasoning. Ask it to check each statement of fact, also each count, each "only" and
"nothing", and each result you say you got. It looks for a case that makes the statement false, and runs code only in a copy that
cannot reach real data or systems. It returns each statement that is false, too broad or without support, with the code line or the
output that shows it, and each statement that it could not check.

- Check that evidence yourself, then correct, limit or remove the statement. Mark a statement that nobody could check as an assumption,
  or remove it.
- When a correction changes the damage, rank the decisions again and choose the questions again. Let the same agent, or another fresh
  one, check each new or rewritten question once. Correct, limit or remove what it disproves, and then stop.
- Validate the seed again when you changed it. Tell the human which statements you changed after the last check by another
  agent.
