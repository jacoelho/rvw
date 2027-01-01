# rvw next: decision record

Decision record for [contract.md](contract.md). It is not normative; the contract is. Entries under "Proposed, then
accepted" were proposals that the repository owner accepted with contract revision 1 on 2026-11-05.

## Decided by the repository owner

### Q-01 — Review sources

Decided 2026-11-05: last commit, branch commits, uncommitted changes. GitHub pull requests were not selected. Staged-only
review and arbitrary `A..B` ranges are dropped: an agent's work is either the last commit, the branch, or the worktree,
and `rvw branch <base-ref> --uncommitted` covers "branch plus what I have not committed yet".

Rejected: keeping all four current sources. Each extra source multiplies snapshot, identity and test work for a workflow
that does not use it.

### Q-02 — No GitHub

Decided 2026-11-05 ("no github comments"). Consequence: no remote fetch, tokens, publication, pending-review
reconciliation or rate-limit handling. This deletes the largest and riskiest part of the current code
(`internal/source` GitHub and smart-Git paths, `internal/change` publication and pending state).

### Q-04 — Browser UI replaces the TUI; project-owned renderer

Superseded by [Q-75](#q-75--terminal-ui-only) in contract revision 26: the terminal UI is the only one. The project-owned renderer stays.

Decided 2026-11-04 (web UI) and 2026-11-05 ("avoid pierre libraries and implement ourselves"). The diff renderer, file
tree and virtual scroller are project code. Reference ideas from Pierre (`@pierre/diffs`, `@pierre/trees`) only as
design input:

- rows of fixed height;
- the git patch as input, not a second diff;
- a flattened directory tree.

Rejected:

- **Pierre packages.** These were rejected by the owner's decision.
- **Keeping the TUI.** Two presentation stacks for one product would be the "parallel implementation" AGENTS.md design
  stance rejects. The browser gives split view, mouse selection of ranges and rich comment editing cheaply.

Consequence: [tui-design.md](https://github.com/jacoelho/rvw/blob/75309d2/docs/tui-design.md) is superseded on acceptance. That includes its rejection of Chroma,
which rested on terminal byte budgets and per-frame cost. Neither applies to a server-side tokenizer that sends
per-line spans for viewed files.

Refinement, decided by the repository owner 2026-11-05 ("could we have the backend do the calculations of the
hunks?"): the server derives everything about a file's diff — line numbers, change blocks and their pairing, word
changes and expandable gaps — and the browser only lays out rows. Word changes use Myers' O(ND) algorithm over tokens
(`internal/worddiff`), capped at 256 edits per pair, with ranges in bytes of the line; they were
UTF-16 code units while a browser read them.

Rejected:

- **Deriving rows in the browser.** It duplicated patch knowledge across Go and TypeScript (numbering, pairing,
  gap bounds) and ran a quadratic LCS per pair on the main thread. One owner in Go is testable with the rest of the
  diff model and keeps the UI a renderer.

### Q-05 — Blocking return path, no MCP

Decided 2026-11-05. The agent runs `rvw`, the browser opens, and `rvw` exits when the human finishes, printing the
result. No MCP server: one blocking process needs no session discovery, no extra protocol, and works with any agent
that can run a command.

Constraint: Claude Code's foreground Bash timeout is at most 10 minutes. The skill therefore runs `rvw` with
`run_in_background` and waits for the exit notification (REQ-AGT-001).

Rejected: an MCP server with `wait_for_review`. That needs a long-lived daemon and session selection, and it ties rvw
to one agent protocol.

### Q-14 — macOS only

Decided 2026-11-04. Linux support is dropped; that narrows AGENTS.md's "Linux and macOS" and must be changed there on
acceptance. Consequences: `open` launches the browser, drafts go to `~/Library/Application Support/rvw`, and
`//go:build darwin` applies to the command.

### Q-19 — Syntax highlighting

Owner direction, 2026-11-05: use an existing tokenizer if its impact is small; otherwise hand-write lexers for Go,
TypeScript, shell and Makefile.

Measured on this machine (executed observation, Go 1.26.5, chroma v2.27.0):

| Check | Result |
| --- | --- |
| `lexers.Get` for go, typescript, tsx, bash, makefile | all present |
| `lexers.Match` for `x.go`, `x.ts`, `x.sh`, `Makefile`, `GNUmakefile` | all match |
| Hello-world binary size | 2.43 MB without Chroma, 8.19 MB with it (+5.8 MB; all lexers are embedded) |
| `govulncheck ./...` | no vulnerabilities found |
| New module dependencies | `github.com/dlclark/regexp2` |

Proposal: use Chroma, pure Go, on the server, restricted to the four languages so the language list stays a product
decision rather than whatever Chroma ships. Tokenize the whole file side once per request (REQ-HL-001) and send spans.

Rejected:

- **Shiki or another browser tokenizer.** It adds WASM or a large JS payload, conflicts with the strict CSP
  (REQ-SEC-003), and duplicates file content transfer.
- **Hand-written lexers now.** About 1–2k lines of lexer code and tests that Chroma already provides. Keep them as the
  fallback if the +5.8 MB size proves unacceptable.

Sub-question resolved 2026-11-05: the owner accepted the +5.8 MB.

Superseded 2026-11-07 for the tokenizer: Q-52 replaces Chroma with project-owned scanners, accepted with contract
revision 5. The four languages and the server-side, whole-file design stand.

## Proposed, then accepted 2026-11-05

### Q-03 — No compatibility obligations

Proposal: treat the current CLI, `--stdout`/`--json` output, persisted pending-review state and config file as
replaceable without migration. Basis: the owner's "blank canvas" framing (2026-11-04) and the user-level design stance
of preferring deletion over shims. Existing drafts on disk are ignored, not migrated.

### Q-06 — `git` executable as the only Git implementation

Proposal: replace the go-git plumbing and native diff kernel with `git` subprocesses.

Rationale:

- `git` is already required for the user's workflow.
- It is the oracle users compare against: renames, attributes, filters, ignore rules and submodules come for free.
- It removes about 20k lines of reimplementation.

Cost: process spawn per request, mitigated by `cat-file --batch` for file contents and one `diff --raw` for the file
list.

Minimum version: Git 2.50, accepted by the repository owner on 2026-11-05 for `git diff-pairs` (Q-33). It also
covers `GIT_NO_LAZY_FETCH` (2.44, INV-PLAT-005) and `rev-parse --end-of-options`. Checked at startup with a clear
error. Verified only on Apple Git 2.54.

Porcelain `git diff` is not used: user configuration changes its output. Executed observation by the critic review on
Apple Git 2.54: `color.diff=always`, `diff.noprefix`, `diff.relative` and a textconv driver each changed `git diff`
output, and a root-relative pathspec run from a subdirectory matched nothing. The contract fixes one plumbing command
line ("snapshot diff command") and runs everything from the top level with literal pathspecs. User configuration is
not discarded wholesale, because `core.excludesFile` must still shape `git add -A`.

### Q-07 — Uncommitted snapshot via a private index

Proposal: copy the index named by `git rev-parse --git-path index` (a linked worktree has its own) to a temp file under
`os.TempDir()`, or start from a new file when there is no index yet, run
`GIT_INDEX_FILE=<copy> git -c core.splitIndex=false add -A`, then `git write-tree`. Executed observation by the critic
review: with split index enabled, the temp add wrote a `sharedindex` file into the real Git directory.

Executed observation on Apple Git 2.54:

- the real index was unchanged;
- untracked files were included and ignored files excluded;
- a copy placed inside the worktree ended up in the tree, so the copy must be outside the worktree;
- the copy must keep the index's modification time. Git rereads a file whose cached stat data is as new as the index
  (racy-git protection); a copy with a fresh time made a same-size edit, saved in the index's last second, look
  unchanged, and the snapshot missed it. Observed by the test review on 2026-11-05.

Trade-off: `git add -A` writes blob and tree objects into the repository's object database. They are unreachable and
`git gc` prunes them. INV-PLAT-004 allows this explicitly. Revision 3 keeps the objects of a delivered review
reachable through a retention ref, so the next round can diff against them ([Q-49](#q-49--review-rounds)).

Rejected alternatives:

- **`git stash create`.** It omits untracked files.
- **Diffing the live worktree.** It gives no stable identity, so a draft could not be keyed and line numbers would
  drift while the human reviews.

Skip-worktree and assume-unchanged entries: `git add -A` honours them, so such a file shows its index content. Accepted
as documented behaviour, not worked around.

### Q-08 — Source edge cases

Proposals:

- **Merge commit, `rvw last`:** diff against the first parent, as `git show --first-parent` does. An agent's merge
  commit usually brings in the base branch, and the first-parent diff shows what the merge changed on this branch.
- **Root commit:** diff against the empty tree.
- **Unborn `HEAD`:** `rvw uncommitted` uses the empty tree as base. `last` and `branch` fail.
- **Empty snapshot:** exit 1, "nothing to review". An agent should not block on an empty review.
- **Detached `HEAD`:** works for all sources.

### Q-09 — No default source

Proposal: bare `rvw` is a usage error (exit 2); the skill always names the source.

Rejected: defaulting to uncommitted changes when the worktree is dirty, otherwise the last commit. Any untracked,
non-ignored file (a scratch note, a generated file) silently switches the review away from the agent's commit. This
repository at 75309d2 has two such files. The agent knows what it just did; the tool would be guessing.

### Q-10 — Exit status

| Status | Meaning | stdout |
| --- | --- | --- |
| 0 | finished | review result |
| 1 | error, including unresolvable source, invalid seed, lock held, stdout write failure | empty |
| 2 | usage error | empty |
| 3 | human cancelled | empty |
| 130 / 143 | SIGINT / SIGTERM | empty |

Exit status 0 means the human finished; what they asked for is in the comments and summary (Q-31).

### Q-11 — Presentation scope for v1

Proposals:

- no line wrapping: horizontal scroll keeps rows fixed-height, which keeps virtualization trivial (REQ-PERF-001);
- word-level highlight only for paired lines of at most 1,000 characters;
- context expansion only for files that are not large.

Wrapping can come later with measured row heights.

### Q-12 — Local server, security, limits

Proposals:

- **Listener:** bind `127.0.0.1:0`. Executed observation: binding works in the sandboxed shell.
- **Token:** keep it in the URL fragment, move it to `sessionStorage`, and send it as `Authorization: Bearer`. A cookie
  is rejected because cookies are not port-isolated, so any other localhost app's page could ride on it.
- **Request checks:** check Host against the listener (DNS rebinding) and check Origin on writes. Serve a strict CSP
  with no inline script. Send no CORS headers.
- **Large-file threshold:** 1 MiB or 20k lines, provisional.
- **Latency:** time to first diff, file switch and scroll frame time are measured in AC-PERF-001, not pass/fail, until
  numbers exist.

### Q-13 — Drafts

Proposals:

- **Location:** `~/Library/Application Support/rvw/drafts/<key>.json`, with `<key>.lock` beside it.
- **Key:** SHA-256 of the common Git directory, the worktree path, the source kind, the base tree ID and the head tree
  ID. A branch source's base ref is not part of it (Q-38).
- **Writes:** write to a temp file, fsync, then rename.
- **Lock:** `flock` on the `.lock` file, because a rename replaces the inode a lock on the draft file would hold. The
  lock file records the session URL so a second instance can print it.
- **Expiry:** drafts unused for 30 days are deleted at startup.

Same content resumes, and a seed given on resume is ignored with a stderr notice, because the draft already holds the
human-curated seed. Any content change is a new review. There is deliberately no re-anchoring of comments across
snapshots in v1 (Q-17).

### Q-15 — Browser opening under agent sandboxes

Superseded in contract revision 26 by [Q-75](#q-75--terminal-ui-only): rvw opens no browser.

Unverified: whether `open` works when Claude Code runs `rvw` under its sandbox. REQ-SES-002 makes failure harmless,
since the URL is on stderr and the agent can show it to the human. Check this manually.

### Q-16 — Result format

Proposal: Markdown by default because agents read it directly, and `--json` for scripted use. Each comment quotes up to
20 code lines from the snapshot so the agent need not re-read files that may have changed (REQ-OUT-006). Agent
harnesses truncate long command output, so the skill redirects stdout to a file and reads it.

Targets: old-side line targets name the old path, others the new path (the old path for a deleted file). Lines outside
the shown hunks are commentable, except in large files. Paths that are not valid UTF-8 or contain control characters
accept only review comments; this avoids a byte-preserving path encoding for a rare case. The Markdown shape is in
[the contract's Formats section](contract.md#formats).

### Q-17 — Out of scope for v1

- ~~Reloading the snapshot during a session.~~ Superseded by [Q-57](#q-57--change-notice-and-refresh) in contract
  revision 10 (accepted 2026-11-07): the notice covers worktree edits without writing objects, and the human refreshes from the
  page.
- ~~Carrying comments into a second review round.~~ Superseded by [Q-49](#q-49--review-rounds) in contract revision 3
  (proposed): real use of `rvw branch --uncommitted` showed it is needed.

### Q-18 — Agent comment seeding

Proposal: keep seeding so an agent can pre-review and let the human curate, through an explicit `--seed <file|->`
flag capped at 16 MiB (the current limit). Implicit stdin reading is rejected: an inherited pipe that never closes
would block startup. Seed comments carry author `agent`, and the human can edit or delete them. An edit that changes the body makes the author `human` (REQ-CMT-007), because the author tells the agent whose words it is reading: the skill follows `human` comments over its own `agent` findings (REQ-AGT-001), and keeping `agent` would misattribute the human's rewrite. An `edited` flag that keeps seed provenance was rejected for v1 as an extra result field with no consumer. The seed schema is new
and simpler ([the contract's Formats section](contract.md#formats)); the current `{"target":{"type":…},"binding":…,"comment":…}` schema is not kept, and
the skill rewrite changes its output. The current product's comment limits are kept.

### Q-20 — Comment overview and copy

Proposal, from the repository owner's request on 2026-11-05: the Finish dialog lists every comment with edit and
delete (REQ-CMT-006; show-in-file was replaced by Q-32), and offers "Copy as Markdown" (REQ-OUT-007), also on the page shown after Finish. An Agent filter narrows the list to
`agent` comments, which excludes seeds the human has edited (REQ-CMT-007). Copy and Finish both save pending edits first, so the copy equals what stdout then receives. Finish
replies only after stdout is written (REQ-SES-011), so "Review sent" is never shown for an undelivered result.

Rejected: choosing the output format (Markdown, text, JSON) in the browser. The agent parses stdout, so the reader of
stdout must choose its format, through `--json`. A plain-text format adds nothing, because the Markdown already reads
as text.

### Q-21 — Reporting skipped rename detection

Decided while fixing review findings on 2026-11-05. The snapshot diff command fixes `-l1000`, so the contract promises
no rename detection beyond Git's limit; the session only reports when the limit was hit (`rename_detection:
"limit_exceeded"`). rvw detects it from the `-M` listing's stderr, run with `LC_ALL=C`, by the substring `rename
detection was skipped`, which both Git's older and newer wordings contain. A Git that says neither degrades to no
notice.

Rejected: computing the limit from the counts of unpaired added and deleted files. It duplicates Git's rule, which
excludes exact renames and has changed between versions, so the arithmetic could disagree with what Git did.

### Q-22 — Line counts with missing blobs

Superseded by Q-33: counts now come from the list's records, so only a file whose own blob is missing is uncounted.

Decided on 2026-11-05. Without blobs, `diff-tree --numstat` over the whole snapshot fails on the first missing blob and
loses every count. rvw runs it over the files whose blobs are present, as literal pathspecs batched under 64 KiB of
arguments. Without rename detection each file has one path, but a literal pathspec also names every path below it: a
file that replaced a directory, or was replaced by one, would read the blobs under that directory. Such a file is left
uncounted when one of those blobs is missing.

Rejected: one `--numstat` per file, which spawns up to one process per changed file (1,000 or more); and skipping counts
altogether when a blob is missing, which drops counts that are available.

### Q-23 — Vendored directories

Proposed on 2026-11-05 for contract revision 2; not accepted. The repository owner chose to keep vendored files in the
list but collapse their directories and show no line counts for them. A vendored directory is a directory named exactly
`node_modules` at any depth, or named exactly `vendor` with a regular file `go.sum` beside it, looked up in the
displayed side's tree. The repository owner asked for the `go.sum` condition on 2026-11-05: a bare `vendor` name also
matched directories that are not Go module vendoring. Every module's `vendor` directory qualifies on its own, so a
repository with several modules hides each. `internal/source` applies the rule when it resolves the snapshot, with one
`git ls-tree` per tree over the candidate `go.sum` paths, and the server sends the outermost such directory, so one
owner decides and the UI only renders. Case is significant: `Vendor/` is not vendored.

`diff-tree --numstat` still runs over the whole snapshot and the server drops vendored files' counts, so Git spends
the CPU on them. Restricting the command with pathspecs would change which renames Git detects: excluding a large
`node_modules` churn can bring the remaining candidates under `-l1000`, and a rename across the boundary loses its
other side. Counts would then fail to match the snapshot's file list.

Rejected: hiding vendored files, which would leave their changes and any agent comments on them unreviewable; honouring
`linguist-vendored` from `.gitattributes`, which needs a `git check-attr` pass over every changed path and a choice of
which tree's attributes apply; matching only a top-level `vendor/`, which misses nested modules and workspaces;
requiring `go.mod` instead of `go.sum`, which the repository owner did not choose; and a
`--numstat` pathspec filter, for the rename reason above.

### Q-24 — Generated Go files

Proposed on 2026-11-05 for contract revision 2; not accepted. The repository owner asked that well-formed generated
Go files be hidden like vendored ones and chose to group them per directory: one collapsed row per directory, no
line counts. The rule is the Go convention that `go/ast.IsGenerated` applies: a line `// Code generated … DO NOT
EDIT.` before the package clause. Git reads the blobs: one `git grep -m 1` per tree for either the marker or
`^package `, over the changed `.go` paths as literal pathspecs in 64 KiB batches; a file is generated when its first
match is the marker. The server reads only each record's path and the first 18 bytes of the matched line. A vendored
file is never also generated: its directory row already hides it, and skipping `vendor/` keeps the grep small.

It runs in the background after the UI is served, alongside the line counts, and the marks reach the UI through
`/api/status`. One owner, `contentFacts` in the server, holds both facts under one lock: counts found before the
marks wait until the marks land, so no generated file's count is ever published and a client polling from 0 gets the
marks with or before its first count. The marks are sent only in replies to `since=0`; a client whose cursor moved
past 0 already has them. A Git failure is reported as `generated_error`: nothing is grouped and every non-vendored
file is counted. The cost is that rows regroup after first paint, so `j`/`k` order can change under the human; the
UI keeps a file the human selected or has scrolled or clicked in shown and in place; a generated file shown only
because it sorted first, and not yet touched, gives way to the first file outside a collapsed group, so groups still
start collapsed. Measured at the target workload (1,000 changed files of 10,000 lines), the grep takes 0.7–2 s,
about as long as the line counts; `-m 1` does not stop Git inflating each blob.

Rejected: running it before the URL is printed, so rows never regroup. REQ-PERF-004 and AGENTS.md allow startup to
read file contents only as Git does to build the snapshot, and the 0.7–2 s delay would block the review URL. Rejected:
running it before the line counts in sequence, which delays counts by the grep's whole duration. Rejected: reading
each blob's first bytes through the server's `cat-file` reader and classifying in Go, which streams whole blobs
through one single-threaded pipe into the server: 8.4 s against `git grep`'s 2 s on deep delta chains, though 0.4 s
on a pack without deltas; a path or name rule
such as `*.pb.go` or `zz_*`, which misses most generators and marks hand-written files; and any language other than
Go, which the owner did not ask for.

Approximations: a line starting `package` inside a leading block comment ends the search early, so such a file is
not marked generated; `go/ast` parses the file, and a regular expression cannot without reimplementing Go's lexer. A
file with a missing blob on either side is not read, since `ChangedFile.Missing` is per file and `git grep` fails on
an unreadable blob. Symlinks and submodules are not Go source.

### Q-25 — Unrestorable drafts

Proposed on 2026-11-05 for contract revision 2 (REQ-DRF-005); not accepted. The repository owner chose to move a
draft that cannot be restored aside and say so, rather than fail. A draft is unrestorable when it is oversized, not
JSON, of another format version, or holds anything the snapshot rejects: a comment whose target or body fails the
rules a new comment must meet, a duplicate ID or sequence number, an over-limit summary or comment
total, or a viewed mark naming no changed file. It is renamed to `<key>.discarded-<unix nanoseconds>.json` in the
drafts directory, its modification time set to now, and deleted by the same 30-day expiry as other drafts. The seed
is validated first, so an invalid seed still fails the start. A Git or file system error during restore fails the
start: it says nothing about the draft, and moving the draft aside would lose work over a transient fault.

The draft format is version 2 and owns its own types; its target shape is not the agent's. Viewed marks are keyed by
path (old and new), since the draft key already fixes the trees. Restoring re-validates every comment against the
snapshot: one patch run per commented file and, for a file with line comments, the sides' line facts. Restored
sequence numbers are renumbered 0..n-1 in their saved order: they only order comments, so numbering then never grows
across restarts, cannot overflow, and stays exact as a JavaScript number in the UI's order key. Its cost at the
target workload is unmeasured.

Rejected: failing the start, which strands the human until they find the file; deleting the draft, which loses work;
migrating version 1, which had no deployed users (Q-03); and one moved-aside name per key, which would overwrite an
earlier moved-aside draft.

### Q-26 — Quoted bodies in the Markdown result

Proposed on 2026-11-05 for contract revision 2 (REQ-OUT-001); not accepted. The summary and each comment body are
written as block quotes, one `> ` per line and a bare `>` for an empty line, after an `(author)` line. A body is
free text from a human or an agent; unquoted, a body line `## Comments` or an unclosed fence would change how an agent
reads every comment after it.

Rejected: escaping Markdown metacharacters, which changes the text the agent reads and is easy to get wrong; and
fencing bodies, which needs a fence longer than any backtick run and turns prose into code.

### Q-27 — Comment order, file index and save preconditions

Decided on 2026-11-05 (implementation; [architecture.md](architecture.md#ownership)). The review package owns the result order (REQ-OUT-003)
and which file a comment targets. Each comment reply carries the file index, the target with its path, a version and
an opaque order key derived from the comment alone, so a reply is never stale and the UI neither resolves paths nor
re-implements the order.

- **Create by file index.** A create names its changed file by index in a placement
  (`{"target": kind, "file", "side", "line" | "start", "end"}`). The server checks the request's shape (the kind, and
  only the members that kind takes) and answers 400; it builds a `review.Placement`, which is unchecked data.
  `CreateComment` alone checks it against the snapshot (file index, side, lines, range order) through the `Target` it
  resolves to, and answers 422, so a placement's rules and a target's are one set of rules. `review` picks the path
  from the side, so the UI no longer duplicates the side-to-path rule. The seed and the result keep their path-based
  target format.
- **Edit by version.** A create sends `If-None-Match: *`; an edit sends `If-Match: "<version>"` and changes only the
  body. An edit that changes the body assigns a new version. A create or edit whose resolved target and normalised
  body equal the stored comment returns it unchanged, at any version: the write's result is already stored, so a
  request resent after its reply was lost succeeds without a second write. 412 therefore means the stored comment
  differs: a stale editor with other text, or an edit of a deleted comment, so two editors cannot silently overwrite
  each other. A missing precondition is 428; both headers, `If-Match: *` or a malformed version are 400. The server
  sends no `ETag`: comments arrive in bulk, so the JSON `version` is the entity tag.
- **Delete by version.** A delete sends `If-Match: "<version>"` too. A comment saved since that version is not deleted
  (412), so a page that has not seen another page's edit cannot discard it; the UI reloads the comments and shows the
  newer text. Deleting an absent comment succeeds, so a resent delete does not fail. Missing and malformed
  preconditions answer as for an edit.
- **Summary and viewed marks are last-writer-wins.** Each is one value the human sets in one place, and a later write
  is the human's latest intent; a version would need a merge or reload flow for a free-text field that two pages
  rarely edit together.

Rejected: sending the full comment order with every save, an O(n) reply on every keystroke-save; refetching the
session after each save, an extra round trip and a race window; a POST for create with PUT for edit, where an edit
of a missing comment would reply 404, which is indistinguishable from an unknown route; `If-Match: *`, which checks
only that the comment exists and let a stale editor overwrite newer text; persisting versions in the draft, since no
reader of a version outlives the process; `ETag` response headers, since comments arrive in bulk in the session reply;
and `file` as a sibling of `target` in the request, which allows a file and a target that disagree. Also rejected:
a new version for every save, an unchanged body included, under which a resent request whose first attempt was saved
replied 412 and the UI had to guess whether its own write had landed; and comparing on the client after a 412, which
re-implements body normalisation and target resolution in the UI.

### Q-28 — Context ranges

Decided on 2026-11-05 (implementation). A context request names new-side lines that must lie inside one gap; the
reply numbers each line on both sides, so the UI does no old-side arithmetic. One function decides where a file's
gaps are, for both the file and the context replies. There is no line cap: a gap of a file that is not large is at
most 20,000 lines (REQ-PERF-002), and the file reply already reads and highlights the whole file.

Rejected: a 5,000-line request cap, which made "Show all" unavailable on long gaps and duplicated the large-file rule.

Line numbers have one owner: `source` numbers each patch line on both sides from its hunk header, and
`FileDiff.Context` numbers context lines and splits them on LF, as a side's line count does. The server only renders
them.

### Q-29 — HEAD checks for the moved-HEAD notice

Superseded by [Q-57](#q-57--change-notice-and-refresh) in contract revision 10 (accepted 2026-11-07): the check covers the base
ref and uncommitted changes, runs only for a visible page and at most every 10 s, and a found change stays reported.

Decided on 2026-11-05 (implementation). The UI polls `/api/status` every 5 s and the server caches the HEAD check for
2 s, so a move shows within 7 s, inside REQ-SES-010's 10 s. A failed check is cached like a successful one and logged
once; the notice keeps its last known answer. A broken repository then costs one `git` run per 2 s, not one per poll. A `HEAD` that no longer resolves to any
commit (an unborn branch) also shows the notice: REQ-SES-010 requires it for a different commit and does not forbid
it otherwise, and the human's `HEAD` no longer matches the reviewed one either way.

### Q-30 — Review reads the snapshot directly

Decided on 2026-11-05 (implementation). The review package validated lines and quoted code through a `Files`
interface the server implemented. It now asks `source.Snapshot` directly, so one owner decides which lines accept a
comment (REQ-CMT-001) and the large-file rule is not restated in the server. The cost is test coverage: no test can
deterministically hold a Finish's code quoting in flight, so the property that building the result holds no session
lock is covered for validation (through a `git` shim) and delivery, not for quoting.

Rejected: keeping a narrow hook for Finish alone, a second path that production never takes.

### Q-31 — No verdict

Proposed on 2026-11-05 for contract revision 2; not accepted. The repository owner removed the verdict ("approved" or
"changes requested") as noise: the agent acts on the comments and summary, and a result with neither asks for nothing.
Finish and Copy no longer wait for a choice, and the Markdown and JSON results, the draft and the HTTP API carry no
verdict. The draft format version stays 2, since no released build wrote it; a local draft that still holds a
`verdict` member fails strict decoding and is moved aside (REQ-DRF-005).

Rejected: keeping the verdict optional. An optional field the human may skip still has to be read, rendered and
explained, and an agent would have to decide what its absence means.

### Q-32 — Quoted code and in-place editing in the Finish dialog

[Q-75](#q-75--terminal-ui-only) drops the quoted code of the list; editing in place stays.

Proposed on 2026-11-05 for contract revision 2; not accepted. Show closed the dialog and scrolled to the comment in
its file, which the repository owner found distracting. The dialog now shows each line or range comment's quoted code,
the same lines as the result (REQ-OUT-006), and clicking a comment's text edits it in place. The UI reads quotes from
`GET /api/quotes` for the rows it mounts, at most 128 IDs a request and one request per render pass, and caches them
only while the dialog is open. A quote block's height is fixed by the target's span before the lines arrive, so a reply
never moves the list. No pagination: the list is already virtualized and the session holds at most 4,096 comments.

Rejected: quoting in `GET /api/session`, which would read every commented file at load for a dialog that may never
open; and keeping Show beside in-place editing, which leaves the jump the change removes.

### Q-33 — Per-file patches and counts from the list's records

Proposed on 2026-11-05 for contract revision 2 (Definitions, snapshot diff command); not accepted as part of that
revision. The repository owner accepted raising the minimum Git from 2.44 to 2.50 for `diff-pairs` on 2026-11-05.

The changed-file list decides how each file's sides are paired, and the patch and line counts must agree with it. A
file's patch came from the snapshot diff command run again, restricted to the file's paths, and line counts with
missing blobs from runs restricted by pathspec. A literal pathspec `foo` also matches `foo/x`, so Git could pair the
sides differently: executed on Apple Git 2.54, the full list gave `R100 foo/x bar` and `A foo`, and the run restricted
to `foo` gave `R099 foo/x foo`, so `foo`'s diff failed. A restricted run also has fewer rename candidates, so it can
detect renames the list skipped past `-l1000`.

`source.Snapshot` keeps each file's raw record exactly as the list printed it, score and paths included, and feeds it
to `git diff-pairs -z` (Git 2.50) with the pinned options: `-p` for one file's patch, `--numstat` for the counts of
every file whose blobs are present, in one command. `diff-pairs` takes no pathspecs and detects no renames, prints one
result per record in input order, honours `.gitattributes` binary marks, and splits a type change into two patch
sections. Executed on Apple Git 2.54. A file whose own blob is missing gets no count; a file that replaced a directory
holding a missing blob is now counted (REQ-DIFF-008).

Counts stream. Each record on `diff-pairs`' stdin is followed by a lone NUL, which ends a batch: `diff-pairs` writes
that record's count and then echoes the NUL. Executed on Apple Git 2.54: the output for a record arrived while stdin
was still open. `source` parses one count at a time, checks it against its file, yields it at once and checks the
context before the next, so the UI shows counts as they are computed. A yielded count is final; an error can still
follow it, and the UI keeps the counts it has.

Rejected: restricted re-runs, for the reproduction above; keeping 2.44 by re-running unrenamed files with
`--no-renames` and their exact path, which still leaves a renamed file whose new path was a directory in the base
unavailable; a record field on `ChangedFile`, which would break its value equality and give the same facts a
second form; and one buffered numstat run, parsed after it ends, under which no count appears until every file is
counted.

### Q-34 — File slots for every request that runs Git

Decided on 2026-11-05 (implementation). Two file slots bound concurrent `git` reads from the UI. Every request handler
that runs `git` takes one, including the result preview, which reads quoted code. A request whose wait ends with the
session replies 503 with a reason, not an empty 200. Finish takes no slot: the session phase already serializes it, and
it must not queue behind file views. The status HEAD check takes none either: it is cached and runs at most once per
interval.

Rejected: a slot for Finish, which can stall the human's last action behind two slow file views.

Revision 2 adds content search (Q-47) to the slot holders: it validates its text first, so refused text takes no
slot, then holds one slot for its `git grep` runs.

### Q-35 — Abandoned deliveries

Decided on 2026-11-05 (implementation; [architecture.md](architecture.md#state-and-lifecycle)). After a signal, Run
waits the finish wait for a delivery in progress. When the wait runs out, it calls `Session.Abandon`, which
moves a delivery still in progress to `abandoned`; Run then reports a delivery failure. If the stuck write later
completes, `Finish` returns a `*DeliveryError` with `ErrAbandoned` and keeps the draft, so the finish reply, Run's
outcome and the draft agree that the review was not delivered, and the next run resumes it. A delivery that completed
as the wait ran out is reported as `Finished`.

Rejected: reporting a delivery failure without telling the session, under which a write that completed late deleted
the draft and replied "delivered" after `rvw` had reported it undelivered.

Decided on 2026-11-05: the second signal settles the session through `Abandon`; `End` and `Abandon` share one
interrupt transition; the first signal decides the signal status; a second signal after a serve failure exits with the
signal status. `Server.Abandon` maps the session's fate to an `Outcome`, and `cmd/rvw` reports that outcome on stderr
once, whether the main path or the second signal gets there first. The contract does not specify a second signal or
mixed signals; these choices follow REQ-SES-006 and REQ-SES-007 and await the owner's review.

Rejected:

- A "writing" flag in `cmd/rvw`. It duplicated the session phase, reported a delivered review as failed and a cancel
  as interrupted, and did not stop a result still being built from being delivered.
- Mapping every not-delivered state to the signal status. After a failed write part of the result may be on stdout,
  which breaks REQ-SES-007.
- Clearing the running review before reporting its outcome. A second signal after a delivered review would then race
  `rvw` into exit 130 while the main path returns 0.

### Q-36 — Empty comment bodies

Decided on 2026-11-05 (implementation). REQ-CMT-001's "whitespace only" is Unicode White_Space as Go's
`unicode.IsSpace` has it, owned by `review`: U+0009–000D, U+0020, U+0085, U+00A0, U+1680, U+2000–200A, U+2028,
U+2029, U+202F, U+205F and U+3000. U+FEFF is not whitespace, so a body of it alone is accepted. The UI checks only
ASCII whitespace to decide whether a blank editor may close without saving; every other rejection is the server's
422, whose reason the editor shows.

Rejected: mirroring the server's set in the UI, a second owner of the rule.

### Q-37 — Resending a comment write whose reply was lost

Decided on 2026-11-05 (implementation). When a create or edit gets no reply (a network error), the editor keeps the
request it sent and, on the next save, resends that exact request with the same precondition before anything else;
because a repeated write returns the stored comment (Q-27), the resend succeeds whether or not the first attempt
landed. The editor adopts a version only from the reply to its own request, or, after a 412, from the reloaded
comment it then shows (Q-41). Until a lost create is settled, the
editor keeps its target: moving it to another line shows a notice instead, since the same id with another target
would be refused.

Rejected: adopting the comment found by reloading the session, which cannot tell the editor's write from another
writer's; and resending with a new target, which turns a lost create into a 412.

### Q-38 — Default base ref from origin/HEAD

Decided by the repository owner on 2026-11-05: `rvw branch` without a base ref reviews the commits since
origin/HEAD's target. Proposed for contract revision 2 (REQ-SRC-002, REQ-SRC-004, REQ-SES-009,
AC-SRC-001, AC-SRC-003, AC-DRF-001); not accepted with it.

The argument directly after `branch` is the base ref unless it is absent or one of rvw's options (`--uncommitted`,
`--json`, `--seed`, `--seed=…`, `-h`, `--help`); `cmd/rvw` keeps that list in one predicate, which the option parsing
also uses. Any other argument starting with `-` is still a ref, so `rvw branch -x` fails to resolve (exit 1), and a
ref named like an option is written in full (`refs/heads/--json`). A ref after an option (`rvw branch --uncommitted
main`) is the generic "unexpected argument" usage error; the usage line documents the order.

`internal/source` owns the Git fact: `Repo.OriginHead` runs `git symbolic-ref --quiet --short
refs/remotes/origin/HEAD` through the single runner and returns its output, `origin/main`, or `remotes/origin/main`
when a local branch shares the short name. Exit 1, which Git gives silently for a missing and for a non-symbolic
origin/HEAD (executed on Apple Git 2.54), is `ErrOriginHeadUnset`; any other failure, cancellation included, is
wrapped with its cause. `cmd/rvw` owns the defaulting policy: it asks `OriginHead` before resolving, turns
`ErrOriginHeadUnset` into "origin/HEAD is not set; name a base ref: rvw branch <base-ref>" (exit 1, REQ-SRC-007),
and otherwise builds `source.Branch` from the returned name. Everything after that sees an ordinary branch source,
so the resolved ref appears in the snapshot's source, the stderr description, the UI's source label, the JSON
`"branch"` member and the Markdown source line. A dangling origin/HEAD fails in `Resolve` as a base ref that does
not resolve. In an unborn repository without origin/HEAD the origin/HEAD error comes first, because `OriginHead`
runs before `Resolve`.

The draft key stays as REQ-DRF-002 defines it, without the base ref (owner, 2026-11-05). The base tree already
identifies the base, so `rvw branch`, `rvw branch main` and `rvw branch origin/main` share one draft whenever they
name the same base and head trees, and so do other spellings such as `refs/heads/main` or a commit ID.

Rejected:

- Falling back to `main` or `master` when origin/HEAD is not set (owner): a guess can review against the wrong base.
- Requiring the base ref (owner).
- A `source.Request` type resolved inside `Resolve`: it changes 15 `Resolve` call sites across 10 files and the tests
  that build `review.Result`, and adds no invariant beyond what `Branch` with a non-empty ref already guarantees.
- Running `git` from `cmd/rvw`: it bypasses the single runner (INV-PLAT-002, INV-PLAT-005).
- The CLI hint in `source`: command syntax belongs to the CLI, so `source` returns the sentinel.
- Keying the draft by the base's full refname from `git rev-parse --symbolic-full-name`: it needs another Git call,
  has no value for a commit-ID base, and differs from the ref the human sees.
- Adding the base ref as written to the draft key (owner): identical trees reviewed under another spelling of the
  same base, such as the origin/HEAD default and `main`, would start an empty draft, and the human would have to
  match spellings to resume their work.

### Q-39 — Whether a comment is saved

Decided on 2026-11-05 (implementation). `State` alone says whether a comment is saved (`CommentEditor.saved` asks it).
Where an editor's row goes derives from that: a saved comment's editor takes its comment's row, in the diff view and in
the Finish dialog, and the Finish dialog shows its open editor whatever its filter. An editor whose comment is deleted,
or whose id names another target's comment, closes (Q-41). The editor keeps only the base its writes assume (Q-37,
Q-41), from which it picks its request and whether it may still close as blank. Before, the hosts placed the editor from
saved-ness the editor derived from its own precondition, which `State` notifies ahead of: `State.put` notifies inside
the create, and a 412 reloads the comments, both while the editor still holds "create". A save that failed after either
showed a comment row and a new-comment editor for one comment.

Rejected:

- `State` notifying only after the editor adopts its reply: it couples `State` to editors.
- Rebuilding the rows when a save fails: it treats the symptom and leaves the two owners.

### Q-40 — An unchanged editor sends nothing

Decided on 2026-11-05 (implementation). An editor whose text equals the text it loaded or last stored, with no lost
request to resend, saves and leaves without a request. It compares its textarea's value with the value the textarea
held when that text was set, since a textarea normalises line endings. The server rule is unchanged: an edit with an
equal body returns the stored comment, and a stale version is refused only when the bodies differ.

Rejected:

- Always sending: a no-op request, which another tab's edit turns into a "changed" refusal that blocks leaving.
- Comparing with `State`'s body: another tab's edit is not in this tab's `State`, and `State` is not the editor's
  precondition.

### Q-41 — A refused write loads the stored comment

Decided on 2026-11-05 (implementation). After any 412, `State` reloads the comments, and the editor either loads the
stored comment it was writing or closes when the stored comment is not the one it was writing:

- an edit that finds the comment changed, or a create that finds its id at its own placement, shows the stored text,
  edits the stored version from then on, and keeps the human's refused text in its error;
- an edit that finds the comment deleted closes and reports it;
- a create that finds its id at another target closes and reports that another comment uses the id;
- a create that finds no comment (another writer created the id and deleted it) stays open, and its next save creates
  the comment.

Hosts close an editor on one rule, `CommentEditor.stale`: an edit whose comment `State` no longer holds, or a create
whose id `State` holds at another target. Invariant: once a write has settled, a saved editor that is not stale has a
base; it never keeps a create for an id `State` holds. Before, the editor kept its create, or its old version, after
the refusal while `State` held the comment, so every save, and every leave, was refused again until Close.

What is guaranteed: the human's refused text shows in the error until the editor closes. Leaving a rebased editor
without further edits (Save, ⌘↵, opening Finish, Send) sends nothing and discards that text. Replacing the textarea
value also clears its undo history. The target-mismatch close drops the human's text; it happens only when another
writer reuses a page-generated UUID, since an edit never changes a target and a lost create fixes its target. In that
case, a reload caused by another editor's write also closes this one, without a toast. Closing an editor (Esc, Close)
whose lost request the resend finds refused closes it as asked: the reply settled the request.

This does not contradict Q-37's rejection of adopting the comment found by reloading: that rejection is about a lost
reply, where the editor cannot tell its own write from another writer's. After a 412 the stored text is known to
differ, and it is shown before any further write.

Rejected:

- Closing the editor on every 412: it loses the text and the focus.
- Keeping the human's text over the newer version: the next implicit leave would overwrite text the human has not
  chosen to replace, against Q-27. The refusal shows the other version, but an implicit leave is not a choice.
- Blocking the first leave after a rebase: it brings back a refused leave, the defect being fixed, for text that is
  already shown.
- Adopting the stored target on a mismatch: the diff view would then hold an editor for a comment at another place or
  in another file.

### Q-42 — Closing the review page ends the session

Superseded in contract revision 26 by [Q-75](#q-75--terminal-ui-only) for the close notice of a page: only a held presence connection counts. The 10 s grace and exit status 4 stay.

Decided by the repository owner on 2026-11-05. Proposed for contract revision 2 (new REQ-SES-012, and changes to
REQ-SES-003, REQ-AGT-001 and AC-SES-001); not accepted with it.

Before this, a human who closed the review tab left `rvw` running until someone pressed Ctrl+C, and the agent
waited. Now the page sends a close notice on `pagehide`: `POST /api/page-closed`, a `keepalive` fetch with the
session token. It is same-origin, so it passes the checks of Q-44 without a preflight. The server then ends the
session as page closed after a 10-second grace, unless some page makes an authenticated request first. `rvw` keeps
the saved draft, writes nothing to stdout, writes the record `msg="the review page was closed; saved draft changes
are kept" draft=<path>` to stderr and exits 4.

The presence rule is that any authenticated request after the notice keeps the session, unless it comes from the
page that sent the notice. Every request names its page in an `Rvw-Page` header: a random id each page load picks,
and a page restored from the back/forward cache replaces; a request without a valid one is refused with 400. A
notice marks its id closed, and the server keeps the last 32 closed ids, so a request the closing page had in flight
does not keep the session (added 2026-11-07 as contract revision 12, which the owner accepted that day: this request reaching the server
just after the notice left `rvw` running, and failed `TestBrowserBackForwardCache` in CI). A reload sends the notice
and then loads the session again under a new id. Another open tab polls the status. Two things keep that tab's request inside the
grace:

- The server sets the poll interval to half the grace, at most 5 s, and sends it in `GET /api/session` as
  `status_interval_ms`.
- The closing tab posts `closing` on a `BroadcastChannel`, and each tab that receives it polls 1 s later.

A notice sent while a page enters the back/forward cache counts as a close, because the page may never return. A
page restored from the cache takes a new page id and polls at once, inside the grace.
`TestBrowserBackForwardCache` restores a page from the cache in Chrome and checks both halves.

A restore or a sibling's close asks the page's one poll loop for an immediate poll. `Page.pollRun` owns which run is
live; the timer is only its schedule. A superseded run stops before and after its fetch, and does not report
`isGone`; the live run reports it, at most one interval later. A superseded run's fetch may still settle and apply its
reply, which `State` applies idempotently. Before this, every restart started a second loop when a fetch was in flight,
and the sibling's message had its own status path. `TestBrowserPollRestartKeepsOneLoop` covers a restart with a fetch
in flight, triggered both by a synthetic `pageshow` and by a sibling message. A real cache restore with a fetch in
flight is still untested in Chrome.

Known limits:

- A sibling tab that is frozen or in the back/forward cache gets no `BroadcastChannel` message and does not poll, so
  the session can end with exit 4 while that tab still exists. Its draft is kept.
- Chrome under heavy load can tear the closing tab down before its `closing` message leaves, even though the
  message is posted before the notice. The sibling then depends on its regular poll, scheduled half the grace or 5 s
  apart. That keeps the session only while the browser runs the sibling's timer on time. A visible sibling's timer
  runs on time. A hidden sibling's timer may be delayed beyond the grace (see the rejected "Polling alone"), and the
  session can then end with exit 4 while that tab still exists. Its draft is kept.
- Text not yet saved in an editor is lost. The stderr line and the exit-4 wording say "saved draft changes".
- A crashed browser sends no notice, so Ctrl+C is still needed.

Rejected:

- A heartbeat timeout that ends the session when polls stop: a sleeping laptop or a throttled background tab would
  end the session.
- `navigator.sendBeacon`: it cannot set `Authorization`, so it would need a second way to authenticate.
- A registry of page IDs that ends the session when the last page leaves: a crashed tab never deregisters, so the
  session would never end. The page ids above only exclude closed pages from presence; the grace still decides.
- Aborting the in-flight poll on `pagehide` instead of page ids: a request the server has already received still
  counts, so it narrows the race without closing it.
- Polling alone for several tabs: browsers may delay a hidden tab's timers beyond the grace. Chrome's intensive
  throttling allows one wake-up a minute for chained timers in a tab hidden for 5 minutes. Whether it applies to this
  poll, whose timer is set from a fetch continuation rather than from a timer callback, is not verified. The
  `closing` message is an event, not a timer, so it reaches a hidden tab that is not frozen.
- Sending the grace to the UI instead of the interval: the UI would duplicate the rule that derives the interval.
- Saving pending editor text at unload: a keepalive save would race the notice, and its failure has no one to report
  to.
- A fixed 5 s interval with a compile-time check against the grace: the check covers only the default grace, not the
  shorter ones tests configure.
- An in-flight flag plus a "poll again" flag instead of the run counter: if a fetch frozen in the back/forward cache
  never settles, polling stops for good and the close grace ends the session.
- Aborting the superseded run's fetch: it adds an `AbortSignal` path through `State.syncStatus` and `Api.status` and
  gives no extra guarantee.

### Q-43 — Copy and finish

Decided by the repository owner on 2026-11-05. Proposed for contract revision 2 (new REQ-OUT-008, and a change to
AC-CMT-002); not accepted with it.

The Finish dialog gains a Copy and finish button between Copy as Markdown and Send review (renamed Copy and send and moved into Send review's menu by [Q-59](#q-59--delete-all-comments)). It saves what the dialog
shows, puts the Markdown result for the saved draft on the clipboard, and finishes only after the clipboard write
succeeds. A refused write shows the selectable text and keeps the session open; a failed save shows the save failure
and neither copies nor finishes.

One path copies and one path finishes. `FinishDialog.copyResult` starts the clipboard write before any await, so
the click's user activation still holds; the save and the result fetch run inside the `ClipboardItem`'s promise. It
resolves to the copied text. `FinishDialog.send` finishes and compares the delivered Markdown with that text. Both
are rendered by `review.RenderMarkdown`, so they are equal unless the draft changed between the copy and the finish,
for example from another tab. The end page then says "The review changed after it was copied; copy it again below",
and its Copy button holds the delivered text. Otherwise the end page is titled "Review sent and copied".

Rejected:

- Finishing inside the `ClipboardItem` promise: the clipboard's refusal is only known after the review has
  finished.
- A draft-revision `If-Match` on finish, so the finish fails when the draft changed after the copy: it adds a
  session-wide concept for a rare race that the stale end page already makes visible.
- Copying the finish reply: by the time it arrives no user activation remains, so Safari refuses the write.
- Treating every rejected write as a refusal: when the save failed, the fallback would show text that was not saved
  as if it were the result.

### Q-44 — Cross-origin checks from the standard library

Decided by the repository owner on 2026-11-05. Proposed for contract revision 2 (REQ-SEC-002, AC-SEC-001); not
accepted with it.

Every request passes the first two checks in `internal/server`, in this order; the router makes the third for each route
([Q-81](#q-81--typed-http-handlers)), so a cross-site write to a path that does not exist gets 404:

1. The Host header must equal the listener's address (421). This stops DNS rebinding: a page on another name that
   resolves to 127.0.0.1 sends its own name as Host, and the next check compares Origin with that very Host.
2. An API request must carry the session token (401, REQ-SEC-001). Only the page holds it, from the URL fragment.
3. `http.CrossOriginProtection.Check` (403). GET, HEAD and OPTIONS pass. Otherwise Sec-Fetch-Site `same-origin` or
   `none` passes and any other value is refused; without Sec-Fetch-Site, an Origin whose host differs from the Host
   header is refused, so `null` is refused; a request with neither header passes.

The rule compares only the Origin's host, because the standard library compares only the host. The listener serves
plain HTTP on a loopback address, so a page on another scheme at the same host and port cannot exist as another
site. A request with neither header is accepted: browsers send Sec-Fetch-Site on every request since 2023, so such a
request comes from a non-browser client, and the token already stops a forged one.

Rejected:

- Keeping the hand-written Origin comparison: it is custom security code and ignores Sec-Fetch-Site.
- Also refusing writes that carry no Origin: that brings the custom code back, and the token already blocks such
  requests.
- `CrossOriginProtection` without the Host check: it does not cover DNS rebinding.
- Comparing the Origin's scheme: it needs custom code and protects nothing on a loopback HTTP listener.

### Q-45 — Graceful shutdown

Decided on 2026-11-05 (implementation), from an audit of the shutdown path against the usual rules for a Go HTTP
server. [The architecture's Shutdown entry](architecture.md#state-and-lifecycle) records the resulting order.

- Stop accepting, finish the requests in flight, then release resources: met by `Shutdown` with a 5 s deadline, then
  `Close`, then the deferred `store.Close` and `repo.Close`, in reverse order of creation. One deliberate deviation:
  `Run` cancels the requests' base context before `Shutdown`, because once the session has ended no reply to a read
  has a consumer. A mutation started before the end holds the session's mutex and `End` waits for it, so the cancel
  never tears a draft write; the finish delivery is detached with `context.WithoutCancel`.
- `Shutdown`'s error is checked; `Close` is the fallback. When the result was already delivered, the error is reported
  on stderr and the exit status stays the outcome's.
- Context-aware work: no handler sleeps or uses `context.Background`. `context.WithoutCancel` appears only in the
  finish delivery, the shutdown deadline and the `cat-file` process, which `Repo.Close` cancels.
- Signals: `cmd/rvw` keeps its own channel, now buffering two signals instead of one, so a second signal sent before
  the first is read is not dropped.
- The one gap found: a process killed between `CreateTemp(".draft-*")` and `Rename` left the temporary file forever.
  Startup expiry now removes temporary draft files older than 30 days; a live session's temporary file exists for
  milliseconds.
- A readiness probe and a drain delay do not apply: the only client is one loopback page, behind no load balancer.

Rejected:

- `signal.NotifyContext`: its cause is an unexported error type, so telling SIGINT (130) from SIGTERM (143) would
  compare strings; and its `stop` restores the default action, so a second SIGINT would kill the process without
  `Abandon` or the outcome report, against REQ-SES-007.
- Cancelling the base context only after `Shutdown` fails: shutdown would wait up to 5 s on Git work whose reply
  nobody reads.
- A drain delay before `Shutdown`: nothing routes new requests away from a loopback listener, so it only delays exit.

### Q-46 — One editor transition at a time

Describes the browser UI, which [Q-75](#q-75--terminal-ui-only) removes. The terminal UI has its own code for this.

Decided on 2026-11-05 (implementation), from an architecture review.

Leaving the diff view's open editor is one gate, `FileView.leaveEditor`, for every transition: opening another
editor, showing another file and opening Finish. While a leave is pending, every other transition is refused; the
transition that started the leave decides what is shown next. A failed save keeps the editor open with the reason and
releases the gate.

Root cause of the defect: the rule "an editor switch is pending" was enforced by one caller, Finish, through a
`switchingEditor` check, while `show` never checked it. A file navigation during an editor switch therefore awaited
the same in-flight save as the switch, and both resumed: the file changed and the switch's editor was dropped. Esc
stays ungated: it can only close the editor, which the pending transition then finds closed.

Consequence: `Page.regroup`'s automatic reselect is dropped when it fires during a pending leave. Before, it
navigated after the save; now the human's transition wins, and the generated file stays shown until the human moves.

Rejected:

- `show` rechecks after its await and also leaves the newly opened editor: it chains a second save with a second
  failure path, and the human's Edit click silently becomes a navigation.
- Queueing the navigation to run after the switch: hidden deferred work, and it is unclear which click wins.
- A `switchingEditor` check in each caller: that duplicated policy caused the defect.

### Q-47 — Search palette

[Q-75](#q-75--terminal-ui-only) removes the browser palette; the terminal UI keeps its rules.

Decided on 2026-11-05/06: the repository owner asked for a ⌘K palette that finds changed files by fuzzy path, goes
to `path:line` and `:line`, and searches text with `#text` (REQ-NAV-006, REQ-NAV-007, AC-NAV-003). The rest is
proposed in contract revision 2 and decided in implementation:

- Search reads the snapshot's trees (`git grep <tree> -- <paths>`), never the worktree, so results match the diff
  shown even after the worktree changes.
- Blob sizes come from the `batch-check` the snapshot already runs; sides over 1 MiB are skipped before `git` runs,
  binary sides through `git grep -I`, which follows git's own binary detection, and missing blobs, submodules and
  mode-only files are never named.
- Mode-only means both sides are regular files (`100644`/`100755`) with the same blob and different modes. One
  predicate, `ChangedFile.modeOnly`, gives both `KindModeOnly` (REQ-DIFF-005) and the search skip, so mode-only
  files never use up the 500-line cap. A type change is excluded even
  with equal blobs, because git diffs it as a deletion plus an addition, both with lines.
- Bounds: 500 matched lines, 16 MiB of output through `stream`'s limit, a 2 s budget, and a 496-byte window per line
  (120 + 256 + 120: 120 bytes each side of a match of at most 256). Reaching the line cap or the output limit ends the run; the budget
  is a context cause. A `git` failure is an error, not truncation, even when it coincides with a cap.
- Order is deterministic: head-tree files in changed-file order, then base-tree (deleted) files, each in line order.
  A truncated result is therefore the matches found first in that order.
- `source` returns each match's window already split into the text before the match, the matched bytes and the text
  after, cut at rune starts; the server only replaces invalid UTF-8.
- The palette lists changed files regardless of the file filter: it exists to reach any changed file, and the filter
  is a separate view of the tree (REQ-NAV-002). Opening a file through it keeps the filter.
- The wire names a file by its changed-file index, so no raw path crosses it and the UI resolves paths it already
  validated.
- `git` runs under `LC_ALL=C` with smart case limited to ASCII: the text ignores ASCII case unless it holds an ASCII
  uppercase letter. Git and rvw then apply one rule whatever the environment's locale.
- `NewSearchText` owns the text rules: at least 3 characters, at most 256 bytes, valid UTF-8, no NUL, CR or LF. The
  session document carries the two length rules, so the UI checks the server's values, not a copy of them, to avoid
  sending text the server refuses; the server's check is still the authority.
- A match names its file and side; the UI refuses a reply naming a side the file does not have.
- One truncation flag, with UI text ("some files may not be listed") that holds for every cause.
- Pathspec batches of at most 64 KiB, the policy `GoGenerated` and `markRegularFiles` already use.
- Content search takes a file slot (Q-34) and is cancelled with its request: client disconnect, session end, or the
  budget all stop its `git` process.
- The palette's close cleans up synchronously: the dialog's close event comes a task later, after a fast reopen, and
  focus left on the closed input would swallow the page's next key.

Approximations:

- Search decides per searched side; the view decides per file. A match can therefore be listed in a file the view
  shows without that line: a file large by line count but at most 1 MiB; a file whose other side is over 1 MiB,
  for a match outside its hunks; and a file whose other side is binary, which the view shows as binary. Choosing
  such a match opens the file with a notice (REQ-NAV-006). Deciding exactly needs each file's patch, a `git` run
  per searched file, which the per-file laziness of the server rules out; skipping every file with a large side
  would drop matches the view does show, such as a large file cut to a small one.
- Symlink sides are not searched: `git grep` reads no symlink blob, and reading the targets would need a second
  way of reading blobs beside `git grep`. The view shows a symlink's target as a text line, so a target holding the
  text is not listed.
- A `<path>:<n>` query whose path itself ends in `:<digits>` is read as a line; the file is still found as a plain
  files query without the suffix.
- Line counts for `path:N` come from the file's own diff, not the background line counts, so a line past the end is
  reported before the counts arrive.

Rejected:

- Symbol search: needs a parser per language and an index; not asked for.
- Client-side content search: the UI would have to load every changed file, against REQ-PERF-003 and the 1,000-file
  target.
- Fuzzy or regular-expression content matching: costlier to bound, and regex text is a second language for the human.
- Unicode case folding: locale-dependent in `git`, and git's rules differ from Go's, so the server could not state
  what matched.
- Searching the worktree: it can differ from the snapshot the diff shows.
- Searching removed lines: needs a second tree grep per file and a two-sided result model.
- `:(literal)` pathspec magic: the paths are already literal under `--literal-pathspecs`.
- Server-side fuzzy file search: the UI already holds every path; a round trip per keystroke buys nothing.
- Counting lines before searching: a second full read of every blob.
- A per-file `-m` cap: a file with many matches would still dominate; the global cap with deterministic order
  defines the subset.
- Streaming replies: partial UI state per keystroke, for at most 500 rows.
- A persistent index: memory and staleness against a per-query `git grep` whose cost is bounded.
- Skipping the file slot: an unbounded number of concurrent greps.
- A truncation-reason enum: one message covers every cause, and the owner did not ask for per-cause text.
- Interleaving trees per batch: alternating indices would multiply `git` runs for no ordering the human sees.
- Recording mode-only matches as an approximation: their lines are unreachable, they use up the 500-line cap, and the
  rule for which files show lines would stay split between the diff and the search.
- Showing a mode-only file's content as context: it changes accepted REQ-DIFF-005.
- A blob-equality-only mode-only predicate: it would reclassify same-content type changes and hide their diff.
- Exported offsets into one window string: the transport would depend on an invariant only `source` checks.
- The palette respecting the file filter: the palette's purpose is reaching any changed file, and the filter is a
  separate tree view (REQ-NAV-002).

## Supersession on acceptance

Done with the acceptance of contract revision 1 (2026-11-05):

- [rvw-specification.md](https://github.com/jacoelho/rvw/blob/75309d2/docs/rvw-specification.md) and its acceptance
  record are superseded and deleted;
- [tui-design.md](https://github.com/jacoelho/rvw/blob/75309d2/docs/tui-design.md) is deleted, including its Chroma rejection;
- [AGENTS.md](../AGENTS.md) is rewritten for three sources, one output, and macOS only;
- the pre-rewrite analysis's sections on Pierre, PR fetching, GitHub publication and MCP are superseded by Q-02,
  Q-04 and Q-05; the analysis is since deleted.

### Q-48 — Line selection and a stable view

[Q-75](#q-75--terminal-ui-only) removes the browser code; the terminal UI keeps the behaviour.

Proposed on 2026-11-06 for contract revision 2; not accepted. The repository owner asked for drag-select for
multi-line ranges and for the scroll jump to be fixed, 2026-11-06. REQ-CMT-008 and REQ-DIFF-010 record the
behaviour; click and shift-click predate the request and are recorded with it.

Line selection:

- A drag starts only on a line number with no modifier key held, so Shift, ⌘, Ctrl and Alt clicks keep their meaning.
  A press and release on one line is a click, so a jittering click never becomes a one-line drag.
- A drag selects on the pressed side only; over a row with no line on that side the last line is kept.
- A drag, click or shift-click with a new comment's editor open moves that editor to the selection, its text kept,
  through the same transition as opening any editor (Q-46).

Stable view:

- Each list row has an identity separate from its height key. When the rows change, the list scrolls so the topmost
  row in view that is still shown stays where it was drawn, the row CSS scroll anchoring would pick. Rows below it may
  move: a draft moved into the view pushes the lines under it down.
- Comment and draft ids include where the row sits, so a moved row does not drag the view with it.
- A re-render restores the focus, text selection and caret of the element that had the focus inside the list, so an
  open editor keeps typing.
- Another file opens at its first row, then any line or comment the navigation targets is revealed.

Rejected:

- Keeping the list's scroll offset across a rebuild, the previous behaviour: rows inserted or removed above the view
  shift every line in view.
- Refocusing the editor by hand after each failed save, discard or leave: it covered only the rebuilds its callers
  knew about, and a rebuild the editor did not cause still sent the next keys to the page shortcuts.

### Q-49 — Review rounds

Proposed on 2026-11-06 for contract revision 3; not accepted. The repository owner's main use is `rvw branch
--uncommitted`, run again after each agent turn, and asked, 2026-11-06, to hide whitespace changes, hide what was
already reviewed and has not changed, show what changed since the last review as a subset, through a toggle or
dropdown, and keep earlier comments where they still hold, marking the rest outdated like GitHub. The owner then
decided:

- reviewed means marked viewed, with an easier way to mark files, "perhaps per directory" (REQ-NAV-010);
- an untracked ref is acceptable for keeping reviewed objects ("if is not tracked seems the cleanest?");
- "support the use case I described": this supersedes the carry-over half of Q-17.

Design:

- **Review ledger** (REQ-RND-001 to REQ-RND-007). Per worktree, beside the drafts, not per snapshot: every agent edit
  is a new snapshot and a new draft, so only something keyed by worktree can carry over. Entries are keyed by file key
  and hold file versions (modes and blob IDs), so a round state is a comparison with the changed-file list and costs
  no Git work at start. It is written once, after a delivered result, under a short lock that merges into the latest
  content, because sessions for different snapshots of one worktree can overlap.
- **Retention refs** (REQ-RND-005). `refs/rvw/<worktree ID>/<base>-<head>`, one per delivered snapshot that the ledger
  still names. Shared refs, namespaced per worktree, because `git gc` in any worktree must see them. Executed
  observation on Apple Git 2.54: they keep their objects through `git gc --prune=now` from any worktree and are not
  sent by `git push` or `git push --all`; `update-ref` runs the `reference-transaction` hook unless hooks are disabled
  for the command; `commit-tree --no-gpg-sign` overrides `commit.gpgSign`. Known cost: `git push --mirror` sends them
  and `git log --all` shows them in every worktree. Each delivery points the ref at a new commit dated by rvw's clock,
  so the ref's age is its newest delivery's. The ref is written before the ledger and stale refs are deleted after it,
  so this worktree's ledger on disk never names a ref this worktree deleted; refs older than 30 days are deleted by
  any worktree's recording, which cleans up after a removed worktree. Expiry also applies on read, so another
  worktree's age prune stays consistent with every ledger, idle or not. Expiry covers only reviewed versions and
  earlier comments: the Hide whitespace setting and last-review time name no snapshot and persist. A ledger write over
  64 MiB is refused rather than trimmed: the readable ledger stays intact, and the condition needs paths averaging
  over 1.5 KiB across 20,000 versions.
- **Whitespace** (REQ-DIFF-011, REQ-NAV-009). Hide hunks of the normal patch that the `-w` patch leaves without a
  changed line; never show the `-w` patch. When the `-w` patch changes a line outside the normal patch's changed
  lines, it has paired repeated lines differently, and nothing in that file is hidden: executed observation by the
  critic review, an indented `x` above ten `x` lines, deleted, gives a normal hunk deleting line 1 and a `-w` hunk
  deleting line 11.
- **Reviewed with whitespace hidden** is its own round state, labelled and not grouped while whitespace is shown, so a
  review that hid whitespace never counts for a view that shows it.
- **Since last review** (REQ-RND-010). The interdiff is one `git diff-pairs` run on a raw record built from two blob
  IDs, the same shape as every other patch (Q-33). Executed observation: `diff-pairs` accepts such a hand-built
  record.
- **Earlier comments** (REQ-CMT-009 to REQ-CMT-012). Only the last delivered result's comments carry over. A comment
  that still applies is carried forward by Still applies; one the human does not carry is treated as addressed. Status
  comes from Git's diff between the comment's blob and the snapshot's, computed when the file opens.
- **Grouping precedence**: vendored, then reviewed unchanged, then generated, then whitespace only. A file with a
  comment or earlier comment at start is never grouped by the two new rows.
- **Draft format** stays version 2 (REQ-DRF-005). Rounds add only optional members (`hide_whitespace`,
  `copied_from`, a viewed mark's `whitespace`), each omitted at its zero value, so a draft written by v0.0.3 restores
  unchanged. A draft that uses them is moved aside by an older build, whose strict decoder rejects unknown members;
  that costs only a downgrade. Rejected: version 3, which would move every interrupted v0.0.3 review aside for no
  change in meaning; reading both versions, a parallel path for one format.

Open for the owner before acceptance: the request said "a subset of the changes"; the Since view shows the interdiff,
which also shows lines the agent added and then removed and, after a rebase, upstream edits. The subset filter is
rejected below.

Rejected:

- Showing the `git diff-pairs -w -p` patch: its context lines carry new-side text on both sides, so old-side lines and
  quoted code would disagree with the snapshot (REQ-DIFF-001).
- Dimming whitespace-only lines instead of hiding: the owner asked to hide them.
- Recording reviewed versions when a viewed mark is set: a mark cleared before Finish, or a cancelled review, would
  count as reviewed.
- Keying the ledger by source kind or snapshot: a file reviewed under `rvw uncommitted` is equally reviewed under
  `rvw branch --uncommitted`, and the blob IDs already identify the content.
- Relying on `git gc`'s default two-week grace for unreachable objects: `git gc --prune=now` or an aggressive
  configuration loses the reviewed blobs.
- An rvw-private object store read through `GIT_ALTERNATE_OBJECT_DIRECTORIES`: it copies blobs and adds storage and
  expiry code, to avoid a ref the owner accepts.
- Per-worktree refs (`refs/worktree/rvw/`), the first proposal: executed observation by the critic review on Apple
  Git 2.54, confirmed: `git gc --prune=now` run from another worktree pruned their objects, and `git for-each-ref` and
  `git gc` in the owning worktree then failed on the missing object. A linked worktree for the agent beside the main
  checkout is the target workflow, and the default two-week prune is shorter than the ledger's 30 days.
- Un-namespaced shared refs such as `refs/rvw/<base>-<head>` (lgtm's approach): two worktrees' recordings would
  delete each other's refs.
- A Git or agent hook: the baseline is the human's viewed marks, which rvw already sees; a hook adds nothing.
- A subset filter (snapshot hunks intersected with the interdiff's lines): more logic, and lines the agent added then
  removed would only be markers; the interdiff shows them directly.
- Placing comments by searching for their text (lgtm's anchor): a duplicated line places a comment wrongly, and wrong
  placement is worse than "outdated". Git's diff is deterministic.
- Accumulating earlier comments across rounds: it needs a resolve action and unbounded growth; one round plus Still
  applies covers it.
- Listing files reviewed earlier that are no longer changed ("reverted"): they are not changed files, so they cannot
  be commented, and the ledger cannot tell them from another branch's files.
- Detecting reformatting that moves code across lines (for example with `gofmt`): `-w` does not cover it, and a
  formatter-based check is per language and runs user-visible tools; deferred until real use asks for it.
- Live reloading of the snapshot (lgtm polls every 500 ms): Q-17's first point still holds.

### Q-50 — Stderr records

Decided on 2026-11-06 by the repository owner: use `log/slog` instead of `*log.Logger`, and deny the `log` package in
depguard. No contract revision is needed: the contract fixes what goes to stderr (REQ-OUT-005, REQ-SES-001, and the
draft and ledger requirements naming a path and a reason), not how a line is laid out.

- Every stderr line is one `slog.TextHandler` record with the time left out: `level=INFO msg="review at"
  url="http://127.0.0.1:…/#token=…"`. A value is quoted when it holds a space, `=` or a quote, so the review URL
  (because of `#token=`) and draft paths under `Application Support` always are. An agent can read the URL, the draft
  path and the reason as named values instead of matching a prose sentence.
- The time is dropped because the human reads the lines as the session goes and the agent already sees them in order.
- Usage help stays plain text after the `invalid command line` record, since it is meant for a person.
- Rejected: keeping the `rvw: …` prose lines through `*log.Logger`. Each message had its own sentence shape, so a
  reader had to match each sentence to find a path or the URL inside it.

### Q-51 — Line wrapping

[Q-75](#q-75--terminal-ui-only) removes the browser code; the terminal UI wraps lines and does not save the setting.

Proposed on 2026-11-06 for contract revision 4, which the repository owner accepted on 2026-11-06. The owner compared rvw with diffshub
(`@pierre/diffs`, whose `overflow` option wraps or scrolls) and asked for its options, 2026-11-06. REQ-DIFF-013
records the behaviour; it lifts the Q-11 exclusion.

- Wrapped code rows become measured rows of the virtual list. Before a row is measured its height is estimated from
  its text length and the column's width in characters, so a long jump lands close to its target before
  measurement corrects it; REQ-DIFF-010's anchoring keeps the topmost row in place while rows ahead are measured.
- A split row is one row with two halves, so its height is the taller half's and the halves stay aligned.
  [Q-83](#q-83--line-pairing) amends this for one-sided changes, which leave no empty half in the other pane.
- Wrapping removes split view's shared horizontal scrollbar; unwrapped split keeps it.
- The setting is kept in the browser, like the unified or split choice, because it changes no review fact.
- Rejected: wrapping by CSS alone with fixed-height rows. Wrapped rows would overflow their slots and overlap.
- Rejected: wrapping only the unified view. Split halves are half as wide, so long lines hurt most there.
- Rejected: keeping it in the draft, as Hide whitespace is. Hide whitespace changes what a viewed mark means
  (Q-49); wrapping does not.

Comparison with diffshub, recorded for the options it raises (from the `@pierre/diffs` and `@pierre/trees`
documentation; the live page renders client-side and was not observed):

- Adopted: file-type icons (Catppuccin's, see [architecture.md](architecture.md#platform-and-isolation)); visual
  design needs no contract change.
- Adopted here: line wrapping.
- Not proposed: rendering every file in one scroll region, browser-side highlighting in a worker pool, and the
  `@pierre/diffs` renderer itself. The contract requires a project-owned renderer (Intent and boundary), and
  REQ-PERF-003 reads a file only when the UI asks for it, which bounds server memory to two files at 1,000 files of
  10,000 lines.
- Not proposed: character-level line diffs and alternative change-marker styles; word diff (REQ-DIFF-003) covers the
  review need.

### Q-52 — Project-owned highlighting scanners

Proposed on 2026-11-07 for contract revision 5, which the repository owner accepted on 2026-11-07. The owner asked for a highlighter without regular
expressions, "performance centric", covering Go, Go templates, TypeScript/TSX, JavaScript, shell, Makefile,
Markdown, Rust and Terraform/HCL, starting from the architecture of Pierre's highlighter (the one diffshub uses),
2026-11-07.

Evidence against Chroma (executed observation, chroma v2.27.0): about 233 ms for a 10,000-line Go file, and up to
4.4 s on crafted Makefiles below the large-file limit, which is past the 2 s budget, so such a file showed as plain
text. Its lexers are regular-expression state machines on `regexp2`, which backtracks, so no input size bounds the
time.

Design, in `internal/highlight`:

- One hand-written scanner per language, in plain Go, over the whole side. A token is a substring of the input with
  one of the 7 classes the UI renders; adjacent tokens of a class merge. Every token boundary falls on an ASCII byte,
  so a span is valid UTF-8 whenever the text is.
- Linear time: each scanner advances on every step, and a search for a closer that fails is not repeated (a failed
  regular expression or link destination marks the rest of its line; a missing closer ends the token at the end of
  the input). Nesting is bounded: 1,024 frames, 4 levels of fenced-code embedding, 32 nested make function calls.
- Embedding by range: a Markdown fence calls its language's scanner on the fence body; a Makefile recipe calls the
  shell scanner in make mode, where `$(...)` is a make reference; an HCL here-document is a template scanned up to its
  closing line.
- Cancellation is checked every 1,024 lines, so the server's 2 s budget stops the work.

Measured on this machine (executed observation, Go 1.27, the test corpus repeated to about 1 MiB, the large-file
limit):

| Input | Time | Throughput |
| --- | --- | --- |
| Go | 13 ms | 79 MB/s |
| Go template | 15 ms | 69 MB/s |
| TypeScript | 21 ms | 50 MB/s |
| JavaScript | 22 ms | 48 MB/s |
| Shell | 19 ms | 55 MB/s |
| Makefile | 13 ms | 79 MB/s |
| Markdown with fences | 8 ms | 126 MB/s |
| Rust | 16 ms | 65 MB/s |
| HCL | 17 ms | 63 MB/s |

Adversarial inputs of about 1 MiB per language (unclosed strings, regexes, templates, heredocs, fences, deep nesting)
finish within the 2 s budget in `TestLinesPathological`. Two were quadratic until fixed: HCL here-documents inside
interpolations inside here-documents (a here-document no longer opens another), and many quoted shell here-document
delimiters on one line (each searched to the line's end for its closing quote). The command binary went from 15.2 MB to
11.5 MB, and the module has no dependencies left.

Taken from Pierre: hand-written lexers rather than grammars, and leaving what cannot be lexed cheaply unstyled.
Changed: Pierre compiles WebAssembly for the browser, keeps about 70 token types and per-line lexer state for
incremental edits. rvw lexes on the server, whole files once per request, so it needs neither the line state nor
a WASM payload under the strict CSP, and it keeps the 7 classes the UI renders.

Rejected:

- **Keep Chroma and add a timeout per lexer.** The budget already exists; the defect is that legitimate files exceed it.
- **Port Pierre's lexers or a TextMate grammar engine.** TextMate grammars are regular expressions, with the same
  backtracking; a port of WASM lexers adds a browser payload and moves highlighting off the server, which the file
  reply design (REQ-HL-001, REQ-PERF-003) relies on.
- **Tree-sitter.** Accurate, but it needs cgo or WASM and per-language grammars far larger than the scanners.

Known limits: the scanners class tokens, not syntax trees. A JavaScript `/` after `)` is read as division, so
`if (x) /re/.test(y)` misses the regex; Markdown emphasis is not classed, since no class renders it.
Languages not listed are shown plain; Protobuf is a candidate (JSON, YAML and TOML: Q-53; Python and Dockerfile:
Q-54; CSS and SQL: Q-55). The measurements above predate Q-53's output change, which makes every row faster.

### Q-53 — JSON, YAML and TOML, and highlighting only the lines sent

Proposed on 2026-11-07 for contract revision 6, which the repository owner accepted on 2026-11-07. The owner asked for JSON, YAML and TOML, and for the
scanners to share their lexical helpers and to cut memory where an iterator or similar would, 2026-11-07.

Languages (REQ-HL-001): JSON with JSONC comments (`.json`, `.jsonc`), YAML (`.yaml`, `.yml`) and TOML (`.toml`), also as
Markdown fence words. A key is a type in all three: a JSON string or YAML scalar followed by a colon, a TOML name before
`=`; a TOML table header is a keyword. YAML block scalars are strings by indentation; the core schema's booleans, nulls
and numbers are classed, so `10GB` stays a string. `.json5` is not JSON and stays plain. Each has adversarial inputs in
`TestLinesPathological`.

Output (`internal/highlight.Lines`): the scanners still read the whole side, since a token may span lines, but the
server sends only a file's hunk lines, or one context range, so it now passes a `keep(line)` predicate and only kept
lines get spans. Spans are cut into chunks of 64 to 4,096 spans that grow geometrically, so a line no longer
allocates its own slice; each line's spans are a capacity-clipped sub-slice, so a caller that appends to one cannot
overwrite the next. The short-lived scanners (a shell scanner per Makefile recipe line, an HCL scanner per
here-document) are reused per file instead of allocated per use.

Measured on this machine (executed observation, Go 1.27, `BenchmarkLines`, corpus repeated to about 1 MiB, 5 to 6
runs against the Q-52 code with JSON, YAML and TOML): time per side −30 % (geometric mean), memory −41 %,
allocations from 23k–342k per side to 8–113. Examples: Go 8.7 → 6.0 ms, TypeScript 17.6 → 13.3 ms, Makefile 11.5 →
7.2 ms, TOML 18.6 → 8.2 ms. Keeping 1 % of a Go file's lines costs 4.9 ms and 2.2 MiB against 6.0 ms and 8.8 MiB for
all of them; the scan itself dominates the time. A side that is only empty lines (1 MiB of LF) got slower, 12.2 → 15.4
ms, from the per-line bookkeeping, still far inside the 2 s budget.

Shared helpers in `scan.go`: `commentEnd` (`//` and `/* */`: Go, JavaScript, JSON, HCL), `nextIs` (a call's `(` or a
key's `:` after blanks), `isASCIIIdentByte` (shell and TOML names).

Rejected:

- **An `iter.Seq2` of lines with a final error check.** Highlighting is all or nothing (REQ-HL-002: a side whose budget
  ends is shown plain), so the server must buffer the kept lines before replying anyway; an iterator would add a
  borrowed-slice lifetime and an error check the caller can forget, and save nothing.
- **A fixed-size array for the scanners' first frames.** Escape analysis moved it to the heap, through the recursion
  between the HCL scanner's methods and the frame pointer the shell scanner returns, which made a Makefile cost 52k
  allocations per side instead of 71.
- **Scanning only the lines kept.** A line's classes depend on every earlier line (an open string, a here-document);
  the whole side is read either way.

### Q-54 — Python and Dockerfile

Proposed on 2026-11-07 for contract revision 7, which the repository owner accepted on 2026-11-07. The owner asked for Python and Dockerfile, 2026-11-07.

Languages (REQ-HL-001): Python 3 (`.py`, `.pyi`, `.pyw`; fence words `py`, `python`, `python3`, `pyi`) and Dockerfile
(`Dockerfile`, `Containerfile`, either lower case, `Dockerfile.<suffix>`, `.dockerfile`, `.containerfile`; fence words
`dockerfile`, `docker`, `containerfile`).

Design:

- Python: a string's prefix (`r`, `b`, `f`, `u`, `t` and pairs, any case) belongs to the string; triple-quoted strings
  span lines through `tripleQuoteEnd`, now shared with TOML's multi-line strings. A decorator is a function, a name after
  `def` a function, after `class` or `type` a type. The soft keywords `match`, `case` and `type` are keywords only at
  the start of a line with a name, literal, `[`, `-` or `*` after them, so `match = len(x)` stays a name.
- Dockerfile: instructions are keywords in any case; `ONBUILD` and `HEALTHCHECK` go on to the instruction they hold.
  `RUN`, `CMD`, `ENTRYPOINT` and `SHELL` scan their argument with the shell scanner over the instruction's logical line,
  so a quote left open ends with the instruction as Docker ends it, and then read the bodies of the here-documents it
  opens; the exec form (`[`) is scanned as JSON. A backslash before CRLF continues the line, as before LF, in shell
  and Dockerfile alike (`escapeEnd`). Other
  instructions class `--flag`s, `ENV`, `ARG` and `LABEL` keys, `$variables`, quotes and numbers, and `AS` in `FROM`.

Measured on this machine (executed observation, Go 1.27, `BenchmarkLines`, corpus repeated to about 1 MiB): Python 7.0
ms (150 MB/s) and 75 allocations per side; Dockerfile 6.4 ms (160 MB/s) and 63 allocations, after upper-casing
instruction words into a stack buffer instead of `strings.ToUpper`, which allocated for every word not already upper
case (3,238 allocations). Adversarial inputs for both are in `TestLinesPathological`.

Known limits: an f-string is classed whole, its replacement fields included, except that a replacement field holding
the string's own quote (allowed since Python 3.12, PEP 701) ends the string there; the rest of that line is misclassed. The `escape` parser directive is not read,
so a Windows Dockerfile using a backtick escape is classed as if the escape were a backslash. A comment line inside a
continued `RUN` ends the shell command early, and a `COPY` here-document body is not classed as a string.

Rejected:

- **Classing f-string replacement fields as code.** It needs a nested Python scanner per string with its own quote and
  brace rules; the gain is colour on short expressions.
- **A separate scanner for `RUN` arguments.** Shell syntax, here-documents included, already has one owner.
- **A shell mode that stops at the first unescaped line break.** A quote left open (`RUN echo it's`) or `\` before
  CRLF made the scan run past the instruction, misclassing the rest of the file or the continued lines; bounding the
  scan by the logical line Docker already computes removes both.

### Q-55 — CSS and SQL

Proposed on 2026-11-07 for contract revision 8, which the repository owner accepted on 2026-11-07. The owner asked for CSS and SQL, 2026-11-07.

Languages (REQ-HL-001): CSS (`.css`; fence word `css`) and SQL (`.sql`; fence words `sql`, `pgsql`, `postgresql`,
`postgres`, `mysql`, `sqlite`, `plpgsql`). SCSS and Less (`//` comments, `$` variables, mixins) are not CSS and stay
plain.

Design:

- CSS: a statement inside a block is a rule when `{` ends it and a declaration when `;` or `}` does, found by one read
  ahead to the statement's end that skips strings, comments and unquoted `url(…)` arguments (a data URI holds `;`); the statement is then classed within that range, so
  each byte is read at most twice. This tells native nesting (`.card { padding: 0; &:hover { … } }`) apart without
  tracking which at-rule opened a block. The top level holds only rules and at-rules. In a selector, element names,
  `*` and `&` are keywords, `.class` and `#id` types, pseudo-classes and pseudo-elements functions, combinators
  operators. In a declaration or at-rule prelude, a name before `:` is a type (as a JSON key is), numbers with their
  unit or `%` and hex colours are numbers, a name before `(` is a function, an unquoted `url(…)` argument is a
  string, `!important` is a keyword, and `and`, `or`, `not` and `only` are keywords in a prelude.
- SQL: keywords and types ignore case, looked up by `lookupFold`, which upper-cases into a stack buffer and is now
  shared with the Dockerfile instructions. A string doubles its quote and may span lines; `E''` also takes backslash
  escapes, and `N''`, `B''` and `X''` prefixes belong to the string. `"name"` and `` `name` `` are names, not strings.
  PostgreSQL dollar-quoted strings (`$$ … $$`, `$tag$ … $tag$`) are strings; `$1`, `:name` and `@name` parameters are
  types; `::` is an operator. A name after a dot is never a keyword or type, so `u.select` is a column, but `s.f(x)` is a function. A name before `(`
  that is not a keyword or type is a function.

Measured on this machine (executed observation, Go 1.27, `BenchmarkLines`, corpus repeated to about 1 MiB): CSS 7.1
ms (147 MB/s) and 68 allocations per side; SQL 7.6 ms (137 MB/s) and 71 allocations. Adversarial inputs for both are
in `TestLinesPathological`.

Known limits: an unquoted keyword used as a name (a column called `key` or `date`) is classed as a keyword or type.
Dialect-specific syntax outside the common set (T-SQL `[name]`, MySQL `#` comments and backslash escapes in plain
strings, nested PostgreSQL block comments) is not read. A CSS declaration whose value holds `{` (a custom property
holding a block) is read as a rule.

Rejected:

- **Tracking the block kind from the at-rule that opened it.** `@media` holds rules and `@font-face` declarations, but
  native nesting mixes both in one block, so the kind must come from each statement anyway.
- **One SQL dialect.** Files rarely name their dialect; the common lexical set covers PostgreSQL, MySQL and SQLite
  schema and query files, and a dialect's extra syntax degrades to plain text.

### Q-56 — Markdown front matter and a span bound per line

Proposed on 2026-11-07 for contract revision 9, which the repository owner accepted on 2026-11-07. The owner asked for both after a comparison with Pierre's
highlighter (`@pierre/diffs`), 2026-11-07.

Front matter (REQ-HL-001): a Markdown document, or a Markdown fence's body, whose first line is `---` (trailing blanks
allowed) opens YAML front matter, closed by the first later line of `---` or `...`. The delimiters are keywords, as
fence delimiters are, and the body is read by the YAML scanner. Without a closing line the opening `---` is a thematic
break and the document is Markdown. The search for the closer runs once per document, so the scan stays linear. TOML
front matter (`+++`) is not read.

Span bound (REQ-HL-001): `out` gives a line at most 500 spans. When a line reaches 499, the rest of the line becomes one
plain span, so the spans still join to the line's text, which the UI requires before it uses them. Scanning continues
over the rest of the line, so state that crosses it (a string or comment opened later on the line) stays correct for
the lines after. A minified line could otherwise make a span every byte or two, up to hundreds of thousands for one
line; the bound caps the reply's spans and the DOM nodes for such a line, and leaves ordinary code untouched. Measured on this
machine (executed observation, `BenchmarkLines`): no change against Q-55's figures (CSS 7.1 ms, SQL 7.6 ms, Go 6.2 ms
per 1 MiB side; same allocation counts).

Rejected:

- **Pierre's rule: a line over a length limit becomes one plain token.** It drops the highlighting a reviewer sees at
  the start of a long line, and a length limit does not bound spans: a 2,000-byte line of one-byte tokens still makes
  1,000. Bounding spans directly bounds the cost, and the highlighted prefix keeps the visible part useful.
- **Stopping the scan at the bound.** Skipping the rest of the line would lose a string or comment it opens, so the
  following lines would be classed wrongly.

### Q-57 — Change notice and refresh

Proposed on 2026-11-07 for contract revision 10, which the repository owner accepted on 2026-11-07. The owner asked for both a notice when the change under
review changes and a manual refresh from the page, for every source, and chose a comment's fate and the check's cadence,
2026-11-07.

The check (REQ-SES-010, REQ-SES-014, `source.Snapshot.Changed`) asks whether resolving the same source again could give
other trees, without building them: `HEAD` moved; the base ref's commit changed or the ref is gone; for uncommitted
sources, `git update-index --refresh` then `git diff-files --quiet` against the snapshot's private index, then
`git ls-files --others --exclude-standard` stopped after one path the index lacks. The private index already holds the
uncommitted tree with its stat cache, so an unchanged worktree costs a stat per file and hashes nothing; an edit hashes
only the touched files, writes no object, and changes nothing outside the private file. The page sends the visible flag
on its 5 s status poll; the server runs one check at a time, at most once per 10 s per snapshot, and skips it while a
refresh holds the lock, so the notice shows within about 15 s, inside the 20 s bound. A failed check counts as a check
and is logged once per snapshot. A found change is sticky until a refresh: an undone edit cannot be told from another.

The refresh (REQ-SES-013, REQ-DRF-006, `review.Session.Refresh`) resolves the source again. The same draft key keeps
the draft and the generation, so open pages keep working and the page says nothing changed (revision 10 wording; the
same key with another file list is carried over and advances the generation, see [Q-58](#q-58--listing-identity-on-refresh)). A new key opens and locks the
new draft, carries the draft over, moves aside any draft already under that key, deletes the old one, and moves the
server to the next generation, whose facts (line counts, generated and whitespace-only files, round facts) are derived
again. Line comments move only by the diff between the two versions of their side's file: an unchanged line follows
its shift, a changed line makes the comment a file comment, and a missing file makes it a review comment. Body and author
are kept, so the human or the agent still sees the point; the page lists what moved. Every bound request names its
generation in `Rvw-Generation` (REQ-SES-015); the refresh holds the server's lock exclusively, so no request runs
against a half-replaced snapshot, and a page left on an old generation is told to reload.

Known misses: a change to the index alone (staging without editing) and a change to ignore rules outside the worktree
(`core.excludesFile`, `.git/info/exclude`) are not detected; Refresh still picks them up.

Rejected:

- **Building the uncommitted tree on every check.** `git add -A` and `git write-tree` write objects each time, so a
  10 s check would fill the object database during a long review; this is why Q-17 ruled detection out.
- **Watching the filesystem (FSEvents).** It needs cgo or a resident watcher, sees writes to ignored and build output
  files that do not change the review, and still needs Git to decide whether a change matters.
- **Refreshing automatically.** Line numbers, open editors and the Finish dialog would change under the human; the
  notice leaves the moment to them.
- **Reattaching a changed line's comment by searching for its text.** A duplicated line would take it silently; a
  file comment loses the line but never points at the wrong code.
- **Restoring a draft already saved for the new snapshot.** It belongs to an earlier session; restoring it would drop
  this session's work, so it is moved aside as an unrestorable draft is.

### Q-59 — Delete all comments

Proposed on 2026-11-18 for contract revision 13. The owner asked for a way to delete all comments: they copy the review
without finishing, the agent addresses it, a refresh carries every comment over (REQ-DRF-006), and the addressed
comments then have to go one by one.

Decision: the comment list's header offers Delete all, or Delete agent comments under the Agent filter, as a quiet
link beside the count, behind a confirmation that names the count. It acts on the list, so it sits where the list and
its filter show which comments it deletes.

The dialog's controls are arranged by consequence, so no control or menu mixes outcomes: × (and Esc) leaves the dialog
and changes nothing; Delete all edits the draft; Copy (REQ-OUT-007) changes nothing; Send review delivers, and its menu
holds Copy and send (REQ-OUT-008, formerly Copy and finish), which also delivers; Discard review (REQ-SES-005, formerly
Cancel review) ends rvw without delivering and sits alone at the footer's left behind a confirmation that says the
agent is told the review was cancelled. The owner found Close and Cancel review indistinguishable, 2026-11-18; a
dialog-dismiss × and a verb naming the loss separate them by place and by name. The page sends `POST /api/comments/delete` with each shown comment's ID and version;
`review.Session.DeleteComments` deletes all or none in one draft write, under the per-comment rule of
[Q-27](#q-27--comment-order-file-index-and-save-preconditions): a comment saved since its version refuses the whole
delete (412), an absent ID succeeds, and a comment not listed is kept. `DeleteComment` is the one-comment case of it.
On a 412 the page reloads the comments and says nothing was deleted. The action is disabled while an editor is open in
the dialog, since its comment's text would go with the delete. The summary and viewed marks stay: each has its own
control, and a review whose comments were addressed may still keep its summary or marks.

Rejected:

- **A refresh that drops the comments.** Refresh means "show the current change"; mixing in deletion makes it
  destructive, and a refused refresh would leave which of the two happened unclear.
- **Treating Copy as a delivery, so copied comments become earlier comments.** Copy also serves tickets and chat, and
  recording a round without finishing changes the ledger and retention refs (REQ-RND-002) for a problem a delete solves.
- **One `DELETE /api/comments/{id}` per comment from the page.** Up to 4,096 draft writes, and a failure part-way leaves
  some deleted and some not.
- **One More actions menu for Copy and finish, Copy as Markdown, Delete all and Cancel review.** It hid the extra
  buttons but mixed a delivery, an export, a draft edit and a discard in one list; the owner found it unclear.
- **Grouping by verb: Close with Close and delete comments, Copy with Copy and finish.** Copy and finish delivers while
  Copy does not, so the Copy group still mixed outcomes.
- **Keeping Close and Cancel review as footer buttons.** Both read as "stop"; one is harmless and one ends the review.
- **Deleting every comment the server holds, without versions.** A second page's comment or edit this page never
  showed would go with it.

### Q-58 — Listing identity on refresh

Accepted on 2026-11-07 as contract revision 11.

Cause: in a partial clone, which blobs are present locally decides the listing. `source` lists without rename
detection when a blob is missing and with it otherwise, and `ChangedFile.Missing` is per file. A refresh after blobs
arrive gives the same trees, hence the same draft key (REQ-DRF-002), but another file list. Treating it as unchanged kept
the draft's file indexes while the new snapshot numbered files differently, so a comment quoted another file's lines and
viewed marks followed an index to another file.

Decision: `source.Snapshot.SameFiles` compares the file list, the raw records that pair the sides, the rename detection
mode and each file's `Missing`. `review.Session.Refresh` is the single decider: "unchanged" means the same draft key and
`SameFiles`. The same key with another listing is carried over in place into the current store (no move-aside, no
delete) and the server advances the generation; a new key opens its store through an opener passed to `Refresh`, which
closes it on failure. The server stores the snapshot `Refresh` installed. A blob arriving that completes a file's blobs advances the generation, even
when no rename pairing changes, because `Missing` changes what a file index can show.

The periodic check (REQ-SES-010, REQ-SES-014) notices blobs arriving: a snapshot listed with blobs missing keeps their
ids, and `Snapshot.Changed`, after the tree and private-index checks find nothing, asks one `cat-file --batch-check` run
whether they are now present, and reports a change when some file has none missing any more (one side of two arriving
changes no `Missing` flag, so it is not a change). Lazy fetching is off for every git run, so the question fetches nothing. A full listing has
no missing blob and pays nothing; a degraded one pays one process per check, at most every 10 s, with stdin bounded by
two ids per changed file.

The draft store has one owner, the session: `review.Start` takes the store and closes it if it fails, `Refresh` closes
the store it replaces, and `Session.Close` closes the current one and ends the session, so a refresh still carrying the
draft over then fails and closes the store it opened. `cmd/rvw` keeps no store of its own.

Rejected:

- **Adding the listing mode to the draft key.** It changes the accepted persisted identity (REQ-DRF-002) to fix an
  in-memory index problem, and it misses per-file `Missing` changes.
- **Reusing the previous snapshot's listing when the trees match.** It keeps the degraded listing and stale `Missing`
  flags after blobs arrive, and `Resolve` would depend on session history.
- **Leaving blob arrival to a manual refresh.** The page would keep serving a listing that resolving again no longer
  gives, with nothing to prompt the human; the extra check costs one `cat-file` run only for degraded listings.
- **Asking the long-lived `cat-file` reader one blob at a time.** It holds the reader's lock for up to two round trips per
  changed file, stalling content reads; one batch run holds nothing shared.
- **Returning the replaced and the opened stores to the caller.** `cmd/rvw` then kept a second copy of the current store
  to close at exit, two owners of one lock; it was safe only because refreshes run one at a time.

### Q-60 — The page's lifecycle is one mode

Describes the browser UI, which [Q-75](#q-75--terminal-ui-only) removes. The terminal UI has its own code for this.

Proposed on 2026-11-18, within contract revision 12; no requirement changes. The page held its lifecycle in three
fields, `ended`, `refreshing` and `supersededBanner`, and a refresh that moved the review called `location.reload()`
directly. The human can open Finish or a comment editor while a refresh is in flight, so text typed then was lost on
reload. The page's own refresh reply now follows the rule REQ-SES-015 sets for a refused request: reload, or offer to
reload while an editor or the Finish dialog is open.

Decision: one `PageMode` (live, refreshing, superseded, ended) with one writer, `setMode`; ended covers both a
reload and the end page, which no reader tells apart. Every move to a
new generation, whether by a 409, a status reply or the page's own refresh reply, goes through `superseded()`, which
reloads at once or offers a reload. The refresh's cleanup returns to live only from refreshing, so a sibling's refresh
that superseded the page meanwhile is not undone. Refresh is enabled only while live: a superseded page's refresh would
be refused anyway.

Rejected:

- **Refusing editors and Finish while a refresh is in flight.** It blocks reviewing for the length of a source
  resolve, and the refreshing state would then need a fourth reader in every host of an editor.
- **Converting the other implicit machines in the same change.** None has a reachable flag combination with a visible
  consequence, or a transition with two owners. The background facts' done flag and error (client, wire and server)
  are set together and never misread, and changing the wire costs most. `CommentEditor`'s base, lost request and save
  in flight are independent facts with one writer each (Q-37, Q-41). The one-transition gate in `FileView` and
  `FinishDialog` (Q-46) is the same rule in two hosts that differ in how they rebuild and close; a shared owner is
  warranted only when a third host appears. The palette's debounce timer and search, the line drag and its swallowed
  click, `factRuns`, `Repo.closed` and `cmd/rvw`'s signal sequence each have one owner that sets their fields
  together. The session phase, `Outcome`, `Fate`, round states and presence are already explicit.

### Q-61 — Agent review steps

Proposed on 2026-12-10 for contract revision 14, which the repository owner accepted on 2026-12-10, with TypeScript unit tests run by `node --test` in `make check`. The owner reviews large changes often, and the tree shows them by
directory, not by idea. In githubnext/projections a comparator, not the reader or the renderer, orders an extractor's
change graph into steps for understanding, with every change in exactly one step. Its default comparator layers only
added and removed entities by dependency and puts every modified one in a single `restructure` step; an order that
reads as a story comes from author-written rules. In rvw the agent that made the change knows its order, so it supplies
the steps.

Decision: the seed may hold `steps`, each a title, an optional one-line note and the displayed paths of the files it
covers (REQ-CMT-014). The review UI opens in Agent order: the steps, then "Other changes" for every file no step shows
(REQ-NAV-011). rvw's grouping wins over a step: a named vendored, generated, reviewed-unchanged or whitespace-only file
stays in its row under "Other changes". The human can switch to the tree, and the choice holds for the tab through a
refresh's reload (REQ-NAV-012). Every list and key that moves through files follows the order shown; the Finish dialog,
content search and the result keep the result order (REQ-NAV-013, REQ-OUT-003). Steps belong to the session: read from
the seed on every start, held with the snapshot's view in `internal/review`, placed by a refresh as file comments are
(REQ-SES-016), and never written to the draft (REQ-DRF-003). The session document carries each step's files as file
indexes, never as paths. When a draft is restored, the snapshot may have moved on since the seed was written, so step
paths are placed as a refresh places them instead of refusing the seed (REQ-CMT-014).

In the web UI one DOM-free pure function, `arrange(facts, steps, filter)` in `web/src/arrangement.ts`, returns both
the sections and the order. It applies group precedence as one ordered rule: vendored, reviewed-unchanged, generated,
whitespace-only, step, none. The tree is its case with no steps. It replaces `roundGroupOf`, `partition` and
`orderAll`, so the rows and keys (`rebuild`) and the strip and palette no longer build "main, then groups" twice and
cannot disagree (REQ-NAV-013). `FileTree` keeps directory shaping, collapse state, reveal and rendering.

The order is the author's account of its own change and can steer attention. Mitigations: every file stays in exactly
one step and reachable; Agent order is labelled as the agent's; one switch returns to the tree; viewed marks stay per
file; titles and notes are plain text. A misleading title or note is not preventable; the owner accepts that risk with
this decision.

Rejected:

- **rvw computing an order**, such as from Go imports. It parses content per language, needs a rule per ecosystem, and
  orders by structure, not by the change's story, which only the author knows. On `eec822a` (75 files, four features)
  import layering yields six steps that are the tree's own packages reordered, each feature spanning several, and 21
  of the 75 files are not Go. Checking agent steps against such a graph costs the same machinery for a hint.
- **Exhaustive steps**, every changed file named. An agent would have to list up to 1,000 files and track rvw's
  rename pairing; "Other changes" gives the same guarantee that nothing is hidden.
- **Steps derived from commits** (`git log` over base..head, commit subjects as titles). The owner's large changes
  are single commits (42, 67 and 19 files on recent branches); `rvw last` and `rvw uncommitted` have one commit or
  none; on multi-commit branches 20–53% of files are touched by more than one commit; and commits record the order of
  construction, not of reading. An agent with a commit series can still build its steps from it.
- **A server-side arrangement**, `Arrange(facts, steps)` sent on the wire and rendered generically. Generated and
  whitespace marks arrive by status poll, Hide whitespace regroups on the page, and filter and collapse are page state,
  so the server could own only membership and would re-send derived state on three paths.
- **Steps in the draft.** Every draft change rewrites the whole draft, up to about 2 MiB more with 500 steps; a draft
  key can hold another listing after a blob arrives (Q-58), so a stored step could name no file and the draft would be
  moved aside as invalid; and the seed is already read on every start.
- **Steps winning over rvw's grouping.** It would reopen vendored and already-reviewed files the owner chose to hide
  (Q-23, Q-49), and the agent cannot know a file's round state.
- **Steps in the result.** The agent wrote them; echoing them adds a second order to the output contract.
- **Keeping the order choice in localStorage.** The listener's port changes every session, so the origin, and the
  storage with it, does not carry over; a choice only for the page's life is lost on every refresh's reload.
- **Recommending an order only in the summary.** The human sees it but the list, keys and strip do not follow it, which
  leaves large reviews in directory order.

### Q-62 — Checking a seed without starting a review

Proposed on 2026-12-10 for contract revision 15, which the repository owner accepted on 2026-12-10. Today a seed is checked only when `rvw` starts a review: a valid
seed starts the review at once, so an agent cannot check a seed it is still building, and finds a mistake only when the
human is about to wait on it. The owner asked for a command that validates the seed.

Decision: `rvw validate --seed <file|-> <source>` resolves the source as a review would and runs the start's seed
validation with the fresh-start rules, then exits 0 or 1 with the same stderr message a start gives (REQ-CMT-015). It
takes no lock, reads no draft or ledger, serves nothing and writes nothing to stdout, so it is read-only, can run beside
a session on the same snapshot, and adds no output mode. When a draft file exists for the snapshot it also says that a
start would restore it and ignore the seed's comments (REQ-CMT-016). In `cmd/rvw` it shares the source resolution
and `review`'s seed validation with a start; `internal/review` gains a validation entry that needs no store.

Rejected:

- **An HTTP endpoint.** The server exists only while a review runs, so there is nothing to call before one starts, which
  is when an agent needs the check.
- **A `--check` flag on the source commands** (`rvw last --seed f --check`). It turns a blocking review command into a
  non-blocking one by a flag, so `rvw last` would no longer always mean a review; a verb keeps each command's meaning.
- **The seed as a positional argument** (`rvw validate seed.json last`). `--seed` already has parsing rules for stdin
  and values starting with `-` (Formats); a second spelling of the same input would need its own, and a file named
  `last` or `branch` would be ambiguous.
- **Checking the seed's shape alone, without a source.** Wrong paths and lines are the errors an agent makes, and step
  paths cannot be checked without the snapshot; a shape-only pass would succeed on seeds a start refuses.
- **The restored-draft rules when a draft exists.** They drop stale step paths instead of refusing them, so a seed
  could pass and then be refused once the draft is gone; the strict rules make a pass hold for every start.
- **Taking the session lock.** It would make validation fail beside a running session and gives the check nothing it
  needs: it reads neither the draft nor the ledger.
- **Errors as JSON.** The positional stderr lines are what a start prints; a second format would have to be kept in step
  with them, and stdout stays reserved for the review result.

### Q-63 — Agent diagrams of the change

[Q-75](#q-75--terminal-ui-only) removes the browser drawing with pele; the terminal UI draws with `github.com/jacoelho/lines` (Q-72).

Accepted by the repository owner on 2026-12-10 for contract revision 16. Review steps (Q-61) order the files, but a
reader of a large change also needs its shape: which parts exist, and what calls or feeds what. The owner asked for
diagrams, supplied by the agent in the seed, after dogfooding revision 14 on itself.

Decision: the seed may hold up to 10 diagrams, each a list of nodes and directed edges (REQ-CMT-017). A node has an ID,
a label, an optional note and optional changed files named as a step names them; an edge has two node IDs and an
optional label. The review UI writes each diagram as a Mermaid flowchart, every character of seed text as a character
entity, and draws it with pele, a dependency-free Mermaid renderer bundled into the UI, with links and images off
(REQ-NAV-015). It opens on the first diagram and lists diagrams above the file list in both orders (REQ-NAV-014); Q-67 superseded that place with a Diagrams view of the sidebar.
Activating a node, found by the node ID pele keeps in its drawing, shows its file or lists its files (REQ-NAV-016).
Diagrams belong to the session like steps: they are not in the draft or the result, they apply when a draft is
restored, and a refresh re-places their files (REQ-SES-017). Validation reuses the step path rules, so `rvw validate`
checks diagrams with no change of its own.

pele's flowchart renderer adds about 143 KB minified, 57 KB compressed, to a UI of about 200 KB. It is MIT-licensed, has
no runtime dependency, and is bundled, so the page still opens no connection. It escapes label text and drops script
callbacks; rvw relies on that only as a second guard, since the entity encoding already keeps seed text out of the
syntax. The layout is pele's, so a pele upgrade may move boxes; the version is pinned and upgraded deliberately.

Rejected:

- **Mermaid source in the seed.** Agents write Mermaid fluently, but rvw's Go side cannot parse it, so `rvw validate`
  and the seed check at start could not refuse a syntax error, an unknown node or a wrong path by position; the
  failure would first show in the browser, after the review started. JSON nodes and edges are what the Mermaid text
  describes, checked by the parser the seed already has, and rvw writes the Mermaid itself.
- **A layout rvw writes itself.** A layered layout with cycle breaking, crossing reduction and label placement is
  about 500 lines and their tests to own; pele already does it, tested against Mermaid's parser specs.
- **Mermaid.js.** Its bundle runs to megabytes and loads a layout engine and a DOM sanitiser of its own.
- **Agent-supplied SVG or HTML.** Arbitrary markup in the page is a script and style injection surface that a
  sanitiser must get exactly right, and a picture cannot link its parts to files.
- **Agent-supplied coordinates.** Agents place boxes poorly and cannot know the view's width; the layout would become
  the agent's bug in every diagram.
- **Diagrams rvw derives from the change**, such as an import or call graph. It needs per-language parsing, and a
  graph of every dependency is not an explanation; the owner chose agent-supplied diagrams on 2026-12-10. Q-61 already
  rejected checking steps against such a graph for its cost.
- **Nodes that name steps instead of files.** Steps are optional and may be absent; files are the unit the UI opens,
  and naming them reuses the step path rules, refresh placement included.
- **Opening on the first file, with diagrams one click away.** The diagram is the overview the agent wrote for the
  reader's first minute; opening on a file would skip it on every review.
- **Diagrams in the review result, or comments on a node.** The result is the human's review of the code; a node
  comment would need a new target kind, and a file comment covers the files a node names.
- **Clusters, node shapes and styles.** Labels and edges carry the meaning; each would add a format field, a drawing
  case and a test row for a gain no review has asked for yet.

## Q-64 — Interface changes and diagram change marks

Accepted by the repository owner on 2026-12-10 for contract revision 17. After dogfooding revision 16, the owner compared rvw with githubnext/projections, whose
graphs mark added, removed and modified parts and whose API view lists each declaration's old and new signature with
its status and compatibility, and asked for both, then for projections' extractor model to be weighed as a way to add
such views.

Decision: the seed may list interface changes (REQ-CMT-018): a name, an optional note and impact, and a line range on
the old side, the new side or both. rvw checks each range against the snapshot's patch: a one-sided range must hold only
removed (`old`) or added (`new`) lines, and a two-sided entry at least one of either. The status is derived from which
sides it anchors, so Added, Removed and Modified always describe lines the human can see quoted. The review UI lists
the entries in one view with counts of each status (REQ-NAV-017). Diagram nodes and edges may carry a change mark,
drawn in that change's style with a legend (REQ-NAV-018). Interface changes belong to the session, like steps and
diagrams: not in the draft or the result, applied when a draft is restored, and re-placed on refresh, where an entry
whose range no longer places or no longer covers changed lines is dropped and named (REQ-SES-018).

What is derived and what is claimed is kept apart on the page: counts, statuses and quoted lines come from the snapshot
and carry no agent label; names, notes, impacts, diagram marks and the list's completeness are the agent's and say so.
Checking a range needs which hunk lines are removed or added. `internal/source` already runs the file's patch to
validate seeded line comments and keeps only hunk headers, so it gains that fact from the same run, once per anchored
file (REQ-PERF-004). This revision narrows Q-63's rejection of node styles to the one style a change mark needs.

Rejected:

- **Agent-supplied extractions of both revisions, compared by rvw**, as projections' comparator compares extractor
  output. The agent would write both sides, so the derived status would rest on its own ID choices and buy no trust
  over a mark it states; a diagram node is a concept with no content to compare; and a second graph per diagram,
  identity matching and rename declarations would be a second model of the change beside the patch.
- **Extractor commands that rvw runs**, configured in the repository and read from the base revision, on the base and
  head trees. Only this makes the list complete rather than the agent's selection, but it runs repository code at review
  start, which needs trust flags, environment scrubbing, process timeouts and a loading state; its tools can open
  network connections and write the worktree (INV-PLAT-003, INV-PLAT-004); `rvw uncommitted` would need its snapshot
  materialised; and type-checking extractors take minutes on a cold cache. An agent can run any extractor itself and
  write its result into the seed, which `rvw validate` checks. Revisit it if a review shows an agent omitting a breaking
  change, and then for `rvw branch` alone, with configuration read from the base.
- **Reading projections' comparison documents.** It couples the seed to another tool's schema and versions.
- **Classifying impact by language rules**, as projections' `api-compatibility` comparator does. It needs a parser and
  a rule set per language; the impact stays the agent's claim.
- **A change field on an interface change.** A stated status could disagree with the ranges; deriving it leaves one
  source.
- **Diagram marks derived from node files.** Every node file is a changed file (REQ-CMT-017), so derivation would mark
  every node with files and bury the agent's meaning; a new concept in a modified file cannot be derived.
- **Showing interface changes inline in the file view.** The list is an overview to read before the files; inline it
  would scatter and repeat the diff.
- **Renames declared by previous IDs, ordered steps and animation.** A rename is one entry with both ranges, and review
  steps already order the change (Q-61).
- **The name "declarations".** The list holds CLI flags, HTTP routes and configuration keys as well as code
  declarations, so the seed key is `interface` and the term Interface change.

## Q-65 — Derived Go interface changes, their impact, and the extractor boundary

Proposed amendments and superseded choices for the candidate build are recorded in Q-69.

Accepted by the repository owner on 2026-12-10 for contract revision 18. After revision 17, the owner asked how rvw could obtain interface
facts itself, with gopls as the example, then asked for an extractor interface with one package per language. Offered
a syntax-only design that cannot tell breaking from additive changes, the owner chose type-aware derivation with
breaking-change detection.

Decision: for Go, rvw type-checks the changed packages on both sides and derives their interface changes and each
change's impact by Go's compatibility rules (REQ-API-001 to REQ-API-006). It writes the module trees from the snapshot
into a private temporary directory, runs the local `go` toolchain offline through `golang.org/x/tools/go/packages`,
and compares the exported objects with `golang.org/x/exp/apidiff`. The derived list is a projection of the snapshot:
the server generation computes it after the review UI is served, recomputes it on refresh, and never carries or stores
it (REQ-SES-019). The Interface changes view joins it with the agent's entries by overlapping ranges and shows where
the agent's impact disagrees (REQ-NAV-019). This is the owner's choice, not Q-64's revisit condition, which has not
been met. Q-64's rejection of extractor commands configured in the repository stands: rvw runs only the user's own
`go`, with settings it fixes, and no command the repository names.

Q-64's reasons against running a toolchain, answered:

- *It runs repository code.* `go list` with `CGO_ENABLED=0` and `GOTOOLCHAIN=local` compiles nothing from cgo and
  cannot switch to a toolchain the module names; `go:generate` directives and tests are not run.
- *Network and worktree writes.* `GOPROXY=off` forbids downloads and direct VCS fetches, so a module missing from
  the cache is a load error (REQ-API-006). The toolchain runs in a temporary directory, never in the worktree, and
  writes only to its own caches.
- *`uncommitted` needs materialising.* Every source has a snapshot tree; rvw writes it out from Git objects
  (REQ-API-002).
- *Minutes on a cold cache.* Still true. The work runs after the UI is served, is bounded at 120 s, and the view says
  when it ran out (REQ-API-005).

Structure: one capability module, `internal/iface`, owns the interface-change vocabulary (change, status, range,
impact, origin), the changed-line rule for the agent's entries, seed entry rules, the join and the counts. It defines the
consumer-owned `Extractor` interface: one call per derivation, given the two sides' trees and the changed paths,
returning derived changes or per-package failures. Comparison and impact are language rules, so they belong to the
language package: `internal/language/go/interfaces` (package `interfaces`) owns loading, comparison and the
`apidiff` mapping. `internal/language` owns path-to-language detection, moved from `internal/highlight`.
`internal/source` writes a snapshot tree to a directory, since it owns every Git read. `cmd/rvw` builds an explicit
set of extractors; there is no registry. (Superseded by Q-66: the set is `iface.NewExtractors`, each extractor naming
its own language, not a map from language to extractor.) With one implementation, the interface is justified as the
language boundary at the owner's direction rather than by two implementations.

Measured on this repository: loading two packages with type information takes 0.14 s with a warm build cache, 0.45 s
when also type-checking every dependency from source, and 3.8 s with an empty build cache. Comparing 8 packages with
`apidiff` takes 1.2 ms. `apidiff.Change` has a message and a compatibility flag but no position or object.

Rejected:

- **Syntax-only derivation from changed files.** No toolchain, cache or temporary tree, and fast. It cannot classify
  impact and misses changes through embedded types, aliases and build constraints; the owner wants breaking changes
  detected.
- **gopls as a child process.** The same toolchain needs, plus a long-lived language server whose lifecycle rvw would
  own and a protocol with no compatibility report.
- **Type-checking the worktree for the head side.** The worktree may differ from the snapshot, and the toolchain must not
  write in the repository.
- **`git archive` to write the trees.** `export-ignore` and `export-subst` attributes drop or rewrite files.
- **Rules of rvw's own for compatibility.** `apidiff` encodes Go's compatibility rules; a second copy would drift.
- **Marking any agent impact that differs from the derived one.** rvw derives only breaking or not, so every
  `compatible` claim would be marked against a derived `additive` with nothing wrong. Deriving `compatible` for a
  modified object instead would mark every `additive` claim, and would need rvw's own reading of `apidiff`'s
  messages. An entry disagrees when exactly one side is `breaking` (REQ-NAV-019).
- **Extractor commands configured in the repository.** Q-64's reasons are unchanged.
- **One package holding every language's extraction.** The owner rejected it: each language's rules would share a
  package and grow into one another.
- **A registry that language packages join on import.** That is hidden initialisation by import; the explicit set in
  `cmd/rvw` shows which languages are derived.

Risks, accepted:

- `apidiff` reports a message per change and no object, so the Go extractor maps each message to its object by the
  name that begins it. `golang.org/x/exp` promises no compatibility, so the version is pinned and a test over fixture
  modules fails if the format changes.
- A module with `replace` directives to paths outside the tree, a workspace (`go.work`), or cgo-only declarations
  loads differently or not at all; such packages are named as not derived.
- A changed module whose dependencies are not in the module cache is not derived until the user downloads them.
- `apidiff` judges compatibility for importers of a package; it does not see a change that breaks only reflection or
  a `go:linkname` user.

## Q-66 — Extension seams: one owner for derivation, placement, quoting and highlighted languages

Proposed amendments and superseded choices for the candidate build are recorded in Q-69.

Decided 2026-12-10 within contract revision 18; no requirement changes. A review of how rvw is extended found that
adding a language extractor, a highlighted language or a derived fact touched modules that do not own the change.

Decision:

- **`internal/iface` owns the derivation.** `Extractor` names its `Language` and its `Packages`, the names a timeout
  reports. `NewExtractors` builds the set and rejects two extractors of one language, where a map keyed by hand could
  pair an extractor with the wrong language. `Extractors.Eligible` selects each extractor's non-vendored changed
  files, and `Eligible.Derive` runs them in language order. `Derive` owns the all-or-nothing failure policy, the
  120 s limit and the 2 GiB byte limit a side (passed in `Request.Limit`), and places the result. REQ-API-005's
  bounds therefore have one owner. The byte limit applies to each extractor, so two extractors could write 2 GiB a
  side each. The server keeps the slot, cancellation and publishing, and no longer knows that a Go package is a
  directory.
- **`internal/review` owns placement and quoting of ranges on the snapshot.** `review.Placer` and
  `review.QuoteDerived` use the path index, changed-line rule and quote rule that the agent's entries use; the
  server's copies are deleted. `iface.Placer` is one method, and the placer decides how many lines a mark covers.
- **`internal/highlight` owns which languages are highlighted.** `Supports` reads an exhaustive `scannerOf` switch;
  the server and the Markdown fence ask it. A language can exist for an extractor alone, and the lint still forces
  each new language to state whether it has a scanner. Path and fence detection stay in `internal/language`, whose
  tests move there.
- **A generation's background reads are one value**, `reads`, built, started, kept by an unchanged refresh and
  stopped as one.

Behaviour is unchanged, and tests written before the move pin it: the timeout report, the failure text, test-only
and vendored files, cancellation on refresh, and placement failure. Three deviations from the contract are kept, not
fixed, because fixing them changes behaviour: a change to Go test files alone makes rvw derive (REQ-NAV-019 reads
"Go packages"); the timeout report names test-only, `main` and renamed-away directories (REQ-API-001); and `.GO`
counts as Go for eligibility while the extractor and REQ-NAV-005 match `.go` case-sensitively. Q-68 accepts eligibility by old path into the contract.

Rejected:

- **A registry that extractors or scanners join from `init`.** Hidden initialisation; the explicit set and switch
  show what is derived and highlighted.
- **One package per language holding its scanner and its extractor.** Scanners share the output buffer and helpers
  and embed one another (Markdown fences, Go templates), and an extractor needs a toolchain a scanner must not import.
- **A default case in the scanner switch.** It would drop the exhaustive lint, so a new language would silently not
  be highlighted.
- **Moving fence words into `internal/highlight`.** A language's names would then be split across two packages.
- **A table-driven language row.** The four places are adjacent in one file, and rewriting `Of` risks its
  order-dependent name rules for little gain.
- **A generic published-once cell for every background fact.** Generated-file marks and line counts share one lock
  and an ordering rule, so the cell would serve two facts and add a type.
- **A uniform status wire for derived facts.** It changes the wire and the UI state for no behaviour gain; adding a
  fact still changes its status field and UI state.
- **Moving the generated and vendored rules out of `internal/source`.** They are Git facts the contract defines, and
  `source` must stay a leaf.
- **A byte budget shared by all extractors.** There is one extractor; the per-extractor limit is recorded above.

## Q-67 — Sidebar views

Describes the browser UI, which [Q-75](#q-75--terminal-ui-only) removes. The terminal UI has its own code for this.

Accepted by the repository owner on 2026-12-10 for contract revision 19. Dogfooding revision 18, the owner found that the Interface changes
entry did not read as something to click, and that the diagrams and the entry above the file list made it unclear
where each part started. Of three mocks (sections with the files folding open, tabs at the top of the sidebar, and an
icon rail beside a panel), the owner chose the rail.

Decision: while the session has diagrams or interface changes, the sidebar shows a rail of tabs, Diagrams, Interface
changes and Files, each with its icon and count, beside the chosen view's panel alone (REQ-NAV-020). The chosen tab
follows what the sheet shows, so the tab and the sheet never disagree: showing a file chooses Files, a diagram
Diagrams. The Files panel keeps the filter in the band level with the sheet's header, and the order switch under it.
The Interface changes panel lists every row by name and status, and activating a name shows and focuses its row; it is
a second virtual list over the view's rows, so it adds no fetch and stays bounded. Without diagrams or interface
changes there is no rail, and the sidebar holds the files as before.

The chosen tab and every chosen row take one neutral fill, a step above the hover fill; no accent tint or edge bar
marks chrome.

Rejected: folding sections in one column, because the diagrams and the entry stayed above the files and pushed them
down, the problem the owner raised; tabs across the top of the sidebar, because three labels and counts do not fit a
narrow sidebar without truncation, which the rail's icons avoid; and a rail independent of the sheet, because the
human could then read one view's list beside another view's content.

## Q-68 — Derivation as built

Proposed amendments and superseded choices for the candidate build are recorded in Q-69.

Accepted by the repository owner on 2026-12-10 for contract revision 20. The pre-PR review of revisions 18 to 19 found three places where the code and the accepted text of REQ-API-001, REQ-API-005 and REQ-API-006 differ. The owner chose to change the text, not the code.

Decision:

- **Eligibility by old or new path (REQ-API-001).** A Go file moved or renamed out of a package changes the package it left; its displayed path names only where it went, so the old package's removed exports would go unlisted.
- **A refresh stops derivation only with a new snapshot (REQ-API-005).** A refresh that finds nothing new keeps the same snapshot and trees, so stopping and restarting the derivation would repeat the same work.
- **A module whose files cannot be written is not derived (REQ-API-006).** `Tree.Write` creates each file exclusively, so on macOS's default case-insensitive volume two paths that differ only in case fail rather than one overwriting the other. Each package in that module root is reported with the write error; other modules still derive.

Rejected:

- **Following the accepted text.** Displayed paths miss a package a move empties; stopping on every refresh discards finished work on each refresh that finds nothing new.
- **Skipping one of two paths that differ only in case.** The toolchain would then type-check a package without a file it has, such as one a `//go:embed` names, and report a result for a tree that does not exist.
- **Deriving again after a refresh that finds nothing new.** It would retry a failure whose cause the human fixed, such as installing `go`, but no requirement asks for it, and the same snapshot usually gives the same result.

## Q-69 — Evidence for Go review

Proposed for revision 21. The accepted history through Q-68 remains intact.

- Amend Q-65. Compatibility can survive a declaration kind change. Use apidiff for the verdict
  and typed declarations for identity and explanation. An unmapped reason stays visible without
  a guessed source. Intersecting ranges establish location only. A broad claim may touch several
  symbols. Replace the omission and disagreement labels and the eager join in TestJoin and
  TestBrowserDerivedInterface with counted links and paged details.
- Amend Q-66. Replace the language registry and the split between selection and timeout enumeration
  with one Go candidate set and one tree writer. Repeating the tree allowance per extractor would
  multiply the disk budget. The file outline has no tree capability. A private child isolates
  non-interruptible type analysis and tool output from the review process and stdout. Disable
  package drivers and direct module lookup because inherited settings could bypass offline loading.
- Amend Q-68. Keep both paths, write failure reporting and reuse on unchanged refresh. Supersede
  TestDerivesTestOnlyChange and TestDerivedTimedOut expectations for tests and text destinations.
  A directory tracks work. Matching by directory alone would misreport a moved module, while a
  failed load treated as absence invents removals. One worker waits for cleanup outside refresh.
- Release the queue after the first session write attempt. Coupling each generation to a successful
  HTTP response strands it when the client disconnects or refreshes without fetching another session.
  A separate snapshot process owns cleanup because the second signal skips Go defers and waiting for
  a toolchain process to drain would delay the exit specified by Q-35.
- Let Go select active files and the module's vendor mode. Pre-parsing every Go file lets an
  ignored generator block a valid library. Forcing readonly mode on a vendored module requires a
  warm module cache even when all dependencies exist locally. Copy sibling replacements from the
  same snapshot under its original budget. Reading the worktree would mix revisions. A replacement
  by a parent directory copies the parent in place of the nested modules, because rejecting it left
  valid submodules such as `tools/` unchecked. If the parent cannot be written, the nested copies
  are restored and only the module that asked for the parent fails.
- Send each module path and preparation failure once, charging their expanded size before
  loading. A manifest size limit alone lets a single long path consume gigabytes across
  thousands of directories in the review process or Go toolchain.
- A package can fail type checking after its identity is known. Retain that identity so the
  failure blocks a false removal of the same package while preserving unrelated changes.
  Attribute method changes using the verdict, selected signatures and declaration origins.
  The same added method can break an interface and be compatible on an embedding struct.
  Matching a method name alone can assign a breaking override to a different type that
  independently gained the method. Equal signature text can also hide a changed alias target.
- Keep Q-47's search boundary and Q-63's separate agent diagrams. Parsing the requested file
  answers a narrower question about source edits even without a working toolchain. Wider roots,
  cross-file reads, persisted analysis and a new launch mode have no supporting trial yet.

## Q-70 — Hidden characters shown as marks

[Q-75](#q-75--terminal-ui-only) removes the page's copy of the rule; `internal/visible` is the only one.

Accepted by the repository owner on 2026-12-22 for contract revision 22 (REQ-DIFF-014). rvw displayed bidirectional controls and zero-width characters as the browser
does: reordered or not at all. A reviewer could approve code that reads differently from what the compiler sees.

`web/src/visible.ts` owns which characters are hidden and how a mark is written. `dom.ts` applies it to all text,
tooltips and accessible names, and `code.ts` to code, after highlighting and word changes are placed on the original
text. `web/scripts/check-text.mjs` fails lint when a view sets text, a tooltip or a name directly. The mark is plain text,
so copying from the page copies the mark. A line of the diff that holds a hidden character is also underlined, which
draws the eye and separates it from a line that contains the literal text `<U+202E>`. Elsewhere the two look the same.

Rejected:

- **Marking on the server.** The quoted code in the result and search positions would no longer match the file.
- **A styled element for each mark.** Tooltips, accessible names and diagram labels cannot hold elements, and a line of
  thousands of hidden characters would create thousands of elements.
- **A warning banner on the file.** It does not say where the character is, and misses paths and comments.
- **Marking every joiner and variation selector.** Emoji and text in several scripts would fill with marks. One variation
  selector after a visible character outside ASCII therefore stays unmarked, as does one joiner after that character or
  its selector, and can still make two such names look equal. One after an ASCII character is marked, which includes the
  variation selector of a keycap emoji.
- **Leaving every joiner and variation selector after a character outside ASCII unmarked.** They are outside ASCII
  themselves, so one accented letter would cover a run of any length, which can carry hidden data.
- **Marking text fields.** A field holds the text being edited, so a mark in it would be saved.

## Q-71 — A missing ignored file that comes back

Accepted by the repository owner on 2026-12-22 for contract revision 22; amends Q-57. When an ignored file is tracked by the index and missing from the worktree,
`git add -A` removes its entry from the private index. If the file came back, the check listed nothing, because the
file is ignored and the private index no longer held it. Resolving again still added it, because the real index
tracks it. rvw now lists the entries with a missing file just before `git add -A` and keeps them in a second private
index. The check asks `git diff-files --diff-filter=D` how many of their files are still missing. A submodule's empty directory counts as
present, as it does for `git add -A`.

`FuzzChangedAgreesWithResolve` found the case. It applies random edits before and after a snapshot and requires that
when the check finds no change, resolving again gives the same trees. It leaves out the known misses of Q-57.

Known misses: an ignored file that comes back is not noticed when its entry is unmerged and has no version from the
current branch, when a merge conflict left entries for both a file and a file below the same path and both are missing,
or when the file was deleted between the listing and `git add -A`.

Rejected:

- **Listing ignored files in the check.** It would walk directories such as `node_modules` every 10 s.
- **Testing the paths in Go.** Whether a path counts as present, such as one below a symlink, is Git's decision.
- **Comparing with the real index.** Staging a file would then change the answer.
- **Comparing a copy of the index from before `git add -A` with the written tree.** It has no gap between two commands,
  but it copies the whole index a second time for every snapshot and misses every unmerged entry.

## Q-72 — Terminal UI

[Q-75](#q-75--terminal-ui-only) removes the browser as the place a review opens when there is no terminal, and the refusal to open a comment that the text field would change.

Accepted by the repository owner on 2026-12-22 for contract revision 23. Agents run inside terminal
multiplexers such as Rex and herdr, where a browser window takes the human away from the agent. rvw therefore gets a
terminal UI for the same review.

Decision: the terminal UI is a second client of the loopback API that the page uses. `rvw` opens it in the terminal
where a human typed the command, or in a new pane beside the agent in Rex or herdr; otherwise, and with `--web`, it
opens the browser. `rvw attach` opens it on a running review. It is written in Go with
Bubble Tea, Bubbles and Lip Gloss.

It changes four earlier decisions:

- **Q-04** removed a terminal UI because two presentation stacks repeat work. That objection holds for rules, not for
  drawing, so the rules both clients need moved to the server, and each client only draws.
- **Q-42** keeps its rule that rvw has no heartbeat. The terminal UI holds a connection open instead of sending a close
  notice, so a killed terminal counts as closed.
- **Q-47** ranked file names in the page, because a round trip for each key press costs time. The server ranks them now,
  so the rule exists once. The owner accepted this move on 2026-12-22.
- **Q-61** arranged the file list in the page, because generated and whitespace-only marks arrive later and regroup it.
  The server arranges it now, and a version counter in the status tells clients when to read it again.

On 2026-12-25 the owner asked for `github.com/jacoelho/lines` 0.0.3 to lay out the diagrams of the terminal UI. It makes
the binary 0.4 MB larger, and each edge keeps its own line. It takes seconds for a diagram at the seed's limits, so rvw
lays diagrams out beside the program.

Rejected:

- **The terminal UI calling `review` and `source` directly.** A pane is another process, and the draft has one writer.
- **The review URL in the pane's command.** `ps` would show the token.
- **A shared interface for components.** Their data and results differ, so it would hide types and save no code.
- **Go and TypeScript types generated from one schema.** It adds a tool and a third description of the shapes.
- **A library for the diagrams (sketch).** rvw uses one layout of it, while the library and its modules made the binary
  about 5 MB larger.
- **rvw's own layout of diagrams.** Most drawings were wider than the panel, and edges shared their lines.
- **rvw's own text fields and styles instead of Bubbles and Lip Gloss.** The owner chose on 2026-12-22 to keep the
  libraries of the Bubble Tea authors. rvw refuses to open a comment in the terminal that Bubbles would change.
- **Terminal copies of the arrangement and ranking code.** Two copies of a rule drift apart.
- **Enter as the answer to a question that deletes or ends something.** It is pressed by habit; `y` is not.

## Q-73 — Package graph derived from imports

[Q-75](#q-75--terminal-ui-only) removes the browser's change graph; the drawing of one package stays.

Accepted with contract revision 24 on 2026-12-23. It narrows Q-63's rejection of diagrams that rvw derives from the
change. The owner asked on 2026-12-22 for a view of which package imports which, with the change marked on it, and on
2026-12-23 chose its two forms from mocks drawn over real commits of rvw and cockroach.

Decision: rvw reads the imports of the Go files in both trees through `git`, compares them, and marks packages and imports
as added, removed or changed. The browser draws the change graph: the changed packages, the ends of the changed imports, and
neighbours the human adds. The terminal draws one package with its importers and imports. Both read one graph from the
server.

Q-63 gave two reasons against a derived graph. The first, that it needs parsing for each language, holds, so the graph
covers Go alone, as Q-65 did for interface changes. The second, that a graph of every dependency is not an explanation, also
holds: neither form starts with every dependency. Agent diagrams stay, because an agent can explain concepts that are not packages.

A package that existed before the change is marked changed, not added, however many files the change adds to it.

Known limits: imports of every build variant are merged, so the graph can hold cycles that no build has; the browser and
the terminal must draw them. Imports made by test files are not shown. A changed `replace` directive is not shown.
Without a `go.mod`, an import joins a directory only when the first element of its path has a dot, such as
`github.com/x/y`; other paths name the standard library (contract revision 25). So a
repository without a `go.mod` shows no imports between its packages when their import paths are not their directories,
because the snapshot does not hold those paths.

Rejected:

- **A graph of all packages.** At 1,158 packages and 9,606 imports the names are unreadable until the human searches.
- **A graph of folders that open.** It shows the shape of a project, but it hides changes inside a closed folder, and the lines
  of 48 folders still overlap.
- **The change graph in the terminal.** 12 packages already need scrolling sideways and their lines are hard to follow.
- **The agent supplying the graph in the seed.** Imports are facts in the snapshot; an agent could miss one, and the seed's
  limit of 60 nodes and 150 edges for a diagram is too small to explore from.
- **`go list`.** It needs the toolchain and files on disk for both sides, and it reports one build variant.
- **Importers and imports outside the repository.** They multiply the packages, and `go.mod` already shows a new dependency.

## Q-74 — What changed since a file was viewed

Accepted with contract revision 26 on 2026-12-26. The owner marks files viewed between refreshes. A refresh cleared the mark of
each file that had changed, and the whole diff of that file came back, so the human read again what they had already read.

Decision: a viewed mark holds the file version it was set on, and a refresh keeps it. While that version is not the file's, the
mark is outdated: the file counts as not viewed, and it opens on the changes since that version, with the interdiff that review
rounds already had (Q-49). The previously viewed version is the outdated mark's, or the ledger's when there is none.

The states are fixed when a snapshot is served. If a new mark took effect at once, the diff under the cursor would become empty
the moment the human marked it.

Finish records only marks that are set. An outdated mark says what the human saw in an unfinished review, not what they
delivered as viewed. If the ledger recorded it, the next review would hide changes whose review was never delivered.

No ref keeps the blob of an outdated mark. Q-49 rejected relying on Git's two weeks before pruning for the ledger, which lives for 30 days. A
draft in use is much younger, and a lost blob only brings back the full diff, with a sentence that says so.

Known limits:

- The version is lost when the review ends before the file is marked again, and when `rvw` starts again after the code changed,
  because the draft belongs to one snapshot.
- A file that leaves the change for one refresh and comes back shows its whole diff again.
- Clearing a mark deletes its version, so a mark cleared by accident brings the whole file back after the next refresh.
- A file marked while whitespace was hidden does not show whitespace changes that were already there.
- An older `rvw` rejects a draft that holds an outdated mark and moves it aside.

Rejected:

- **A hash for each hunk.** It would carry marks for parts of a file, but it adds a second identity beside the file version, and
  hunks change when their context does.
- **The previous snapshot as the baseline for files never viewed.** It would show less than the human has to read.
- **A new version of the draft format.** Its member is optional and an old draft reads as before, so there is nothing to migrate.

## Q-75 — Terminal UI only

Accepted with contract revision 26 on 2026-12-26. The owner asked on 2026-12-26 to remove the browser UI and to keep the terminal UI.

Decision: delete `web/`, the page's routes, its Content Security Policy, its close notice and `--web`. The loopback server
stays, because the terminal UI is its client and a pane is another process (Q-72). No URL is printed any more, so the token
stands only in the private lock record.

Without a terminal or a pane, `rvw` keeps serving and says on stderr to run `rvw attach` in the worktree. A seed and the agent's
place in its work survive until the human attaches.

The text field of the terminal UI cannot hold control characters or more than 10,000 lines. The browser was the way to open such a comment.
The terminal UI now opens it reduced and says so, and saves nothing unless the human edits it.

What the browser had and the terminal UI does not: the change graph of all changed packages, the quoted code of each comment
in the Finish list, and a saved Wrap lines setting.

Rejected:

- **Ending the review when no terminal can open.** The agent would have to start again, and the human could not attach.
- **Calling `review` directly instead of HTTP.** Q-72's reason holds: a pane is another process, and the draft has one writer.
- **Keeping the browser UI without new work on it.** Each feature would still need two presentations or a rule for the difference.

## Q-76 — Questions from the agent

Accepted with contract revision 26 on 2026-12-26. An agent that settles something the task left open should ask about it where
the human reads the code. The skill tells it to seed at most five such questions as comments that begin with "Question:". For a
risky or large change another agent, which has not seen the author's reasoning, writes them.

On 2026-12-27 the owner asked for the five to be those where a wrong choice does the most damage. This changes only the skill text,
so the contract revision stays. Each question says whom a wrong choice affects, whether it can be undone and whether anyone would
notice. One line can hold such a choice, for example a permanent delete. Additions that the task did not ask for are ranked with
the other choices. One that can do serious damage and ranks among the first four gets its own question. One combined question, which
counts towards the five, lists the others with their place and the harm each can do.

After the questions are written, the agent checks each claim that something is lost, does not exist, is the only one, never happens,
goes unnoticed, cannot be undone or can be repaired. It looks at everything that the changed code writes, deletes or sends, at the rest
of the code and at its other comments. It calls something a repair only after it ran or traced the repair from the state that the
failure leaves. The human judges the damage from such claims, and the agent ranks its decisions by them. It therefore keeps the ranked
list of decisions it left out, also when another agent wrote the questions, and ranks them again when a correction changes the damage.
It checks the claims of the three ranked just below the questions, which a correction can turn into questions, and of up to five ranked
low because their damage is believed to be repaired, noticed, impossible or without anyone affected, which a wrong claim can hide. It
tells the human which decisions it left out because of an assumption, so that the human can judge the assumption. Checking every
decision was rejected: on a large change the work has no limit, and most of it cannot change a question. Rules that applied while the
agent wrote were not enough: in trials, questions still said that a record was lost while another file held it, or that a later run
repairs a deletion that no later run finds.

For a risky change, which includes one too large to read in one sitting, a fresh agent that wrote no part of the seed then tries to
prove it wrong before the review starts, and the author of the seed corrects what does not hold. It checks the whole seed, also when
there are no questions, because findings and notes make claims too. More rules for the writer had stopped helping: trials still found a
wrong count, or an "only" with an exception, in comments that their writer had checked. The step reduced such statements in trials but
did not remove them. With both helper agents, preparing a review took two to five times as long, so other changes go without it. The
agent runs once, plus one check of the questions that it caused to change.

A question left untouched is unanswered. The rule that a kept `agent` comment is accepted does not hold for it, because a human
who overlooks a question has not agreed to anything.

Rejected: **a question kind in the seed and the result.** Comments already carry a place, an author and an edit by the human. A new kind
would change the seed, the draft, the result and the UI before anyone has used it. Rejected: **choosing the questions whose other
answer would change the most code.** Large design choices then take the five places from short ones that do more damage. Rejected:
**an extra question for a dangerous addition without a rank.** The rule did not say which question gives way at the limit of five, and in
trials agents left the dangerous addition in the combined list.

## Q-77 — Diagrams as pictures

Decided by the repository owner on 2026-12-26. The contract leaves the drawing of diagrams open, so its revision stays. In
a terminal that shows pictures with the Kitty graphics protocol, the terminal UI draws a diagram as a picture, in the
background colour that the terminal reports. Boxes and lines are easier to read than line-drawing characters.

The diagram is text in every other terminal, when a label has a character that no built-in font has, such as Chinese, and when
the picture would be larger than 32 Mi pixels or its layout passes a limit of `lines`. It is also text inside herdr: version 0.9.5
accepts Kitty pictures even when the terminal around it shows none. A terminal draws pictures over the text, so none shows while a dialog is open.

A diagram that `lines` finds hard to read in places, for example because a box covers a label, is shown without a notice,
because its drawing is complete.

The largest diagrams take a few seconds, longer than as text. A diagram that turns out to need text is laid out twice.

Rejected:

- **Only pictures.** Many terminals and multiplexers show none.
- **Pictures by Sixel and the iTerm2 protocol.** They have no stored picture that a program can show a part of, so each step
  of scrolling would encode and send the pictures at the edges again. Sixel also cuts the height to a multiple of 6 pixels.
- **Half blocks where a terminal has no picture protocol.** Labels would be unreadable at two pixels for each cell.

## Q-78 — Generated files in a review step

Requested by the repository owner on 2026-12-27. Only the skill text changes, so the contract revision stays. rvw recognises
generated Go files alone (Q-24). The agent knows which other files a command made, so the skill tells it to put them in a step
of their own after their input, to run the command in a copy and compare, and to give the command and the result in the note. A
file that differs from the command's output stays out of that step. A comment repeats a mismatch or a command that could not run,
because the terminal UI shows a note only on the step's own row.

Snapshots and golden files stay with their tests. Regenerating them repeats a bug in the code, so a match proves nothing.

Rejected:

- **A field in the seed that marks a file as generated.** The mark would be the agent's claim, and a step's note already carries it.
- **rvw running the command.** rvw would execute a program that the agent names, and could change the worktree.
- **A step that wins over rvw's own group for generated Go files.** Q-61 rejects it.

## Q-79 — Changed symbols from language servers

Accepted with contract revision 27 on 2026-12-27. The repository owner asked for Changed symbols in Rust and TypeScript, which
they review often, suggested language servers, and decided that rvw need not check that the code compiles and that it expects the
servers on the system, without installing them or saying how to. The owner then asked for Go to use the same interface.

Decision: `internal/lsp` asks `gopls`, `rust-analyzer`, or `tsc --lsp` of TypeScript 7, for one file's declarations over the
language server protocol. For Changed symbols rvw sends the snapshot's text, never the worktree, and opens no workspace, so no build script,
procedural macro or plugin of the repository runs. One process answers one question for one side. `internal/outline` pairs and
compares the result by the same rules for every language.

- *Network and writes.* `tsc --lsp` runs `npm install types-registry@latest` when it opens a file. Declarations need no type
  definitions, so rvw turns that off with `automaticTypeAcquisition`. It does not confine a server otherwise: the repository owner decided that confining a server is the user's responsibility, so INV-PLAT-003 exempts these servers. A user who
  wants none of them starts the review with `--no-lsp`.
- *Broken source.* Servers recover from syntax errors and list what they find.
- *Parts.* The protocol gives a declaration's range and its name's, not its header, body or documentation, so an entry only says
  that it changed. rust-analyzer's range includes documentation and attributes; those of gopls and TypeScript do not include documentation, so
  a change to that alone is not listed, or is one of the class or interface around a member. `tsc` also leaves `export`, `const` and the value
  of a destructuring out of a variable's range, and lists imported and re-exported names as variables. rvw asks it for the
  `selectionRange` of each variable, which gives the statement, to compare that too and to drop those names. The other
  variables of the statement are left out of that comparison, except in an array or nested pattern, where a variable's place
  decides its value: a change to one of those is a change to all variables of the statement.
- *Go names.* gopls names a method with its receiver, so a method whose receiver changes from `T` to `*T` is listed as an old and a
  new one. It lists each variable of `var a, b = f()` with the whole statement, so an edit there is a change to all of them.
- *Positions.* gopls 0.24 counts positions in UTF-16 code units, the protocol's default, also when a client offers UTF-8. rvw reads both.
- *Repeated names.* Rust methods in two `#[cfg]` impl blocks share a name. The lines that introduce a declaration and those
  around it tell them apart. Identical copies still pair by count when those lines changed.
- *On request.* A server takes 30 to 330 ms per file, so the window asks for its symbols when it opens.

Measured on an M2 Max with rust-analyzer 1.101.0 and TypeScript 7.1.2: 440 changed files from recent commits of hyperswitch,
crates.io, tansu and goalert gave no error. The median was 33 to 36 ms for Rust and 88 ms for TypeScript, the maximum 97 ms. With gopls
0.24.0, 300 changed Go files of rvw gave no error, with a median of 123 ms and a maximum of 333 ms.

Rejected:

- **Parsers written in rvw.** They need no installation, but TypeScript's grammar is large, and a mistake lists a wrong
  declaration without a sign.
- **Go's own parser for Go files.** It needs no installation, takes no process, and tells header, body and documentation apart. It is a
  second route with its own rules, and the repository owner prefers one interface for every language.
- **Running servers under `sandbox-exec`.** It stops the downloads, but the user chose the program, and Apple deprecated the tool.
- **A tree-sitter runtime in Go.** `gotreesitter` 0.59.0 links GPL-3.0 scanners into its single-language packages (its issue 1938).
  Its accuracy and speed were not measured.
- **TypeScript's parser as a library.** Its Go packages are internal, and the public copy is an unofficial mirror.
- **A server that runs for the whole review.** It saves the start, but keeps 60 to 80 MB per language and adds a lifecycle.
- **`node_modules/.bin/tsc` of the repository.** The repository would choose the program that rvw runs (Q-64).

## Q-80 — Definitions and implementations

Accepted with contract revision 28 on 2026-12-27. The repository owner asked to go from a name in the diff to its definition and
implementations, suggested a window that shows the code, found a copy of the repository too expensive, and expects rvw to run
from the project's root. On the risk of running the servers there, the owner decided that the user already runs these tools.

Decision: `g` on a line of the diff starts the language server of the file with the worktree as its project, asks it about each
name on the line, and stops it. The nearest directory above the file with a `go.mod`, `Cargo.toml` or `tsconfig.json` is the project's root, or else
the worktree. Places are shown from the snapshot, so a window never shows text that is not under review.

- *Reviewed text.* The worktree can differ from the snapshot, always so for the old side. rvw finds those files with `git diff-index` and
  `git ls-files --others`, and sends their reviewed text to the server as open files. A file that only the worktree has is sent empty,
  so its declarations are not found. Files marked assume-unchanged or skip-worktree are not detected.
  The project's own files, such as `go.mod` and `tsconfig.json`, are always the worktree's, so names can be missing on the old side of a change to
  them. In a TypeScript file with a carriage return that no line feed follows, the marked line is too low.
- *Missing places.* A definition in the standard library, a dependency or a file that Git ignores is outside the review. Its text
  comes from the server, and rvw reads no file outside the snapshot.
- *Implementations.* For a Go type, gopls answers with the interfaces it implements, and for an interface with the types that implement it, so
  the window's title names both directions.
- *Programs that the repository names.* A project's configuration can make a server run them, such as `build.rustc-wrapper` in
  `.cargo/config.toml`. rvw turns off build scripts, procedural macros and `cargo check` in rust-analyzer because they are slow, not to confine it. `--no-lsp` starts no server.
- *Time.* A server loads the project for each question.
- *Slots.* Changed symbols and definitions have two slots of their own and do not hold up a refresh. In the file slots (Q-34), two
  questions stopped file loading, and through the requests that waited, the refresh too, for as long as the servers ran.

Runs on an M2 Max, with gopls 0.24.0, rust-analyzer 1.101.0 and TypeScript 7.1.2:

| Project | Time |
| --- | --- |
| goalert, Go, 1 file sent | 1.0 s |
| goalert, Go, 301 files sent | 2.0 s |
| goalert, Go, 914 files sent | 6.8 to 13.6 s |
| goalert, Go, empty gopls cache, busy machine | 23 s |
| TypeScript | 0.5 to 0.9 s |
| tansu, Rust, cache warm-up off | 21 s |
| tansu, Rust, cache warm-up on | 10.6 s |

Nearly all of the time is the server loading the project: the questions about the names take 0.2 s in goalert and 1.4 s in tansu. rust-analyzer's cache
warm-up is on because it does on all cores what the first question otherwise does on one. Some runs in tansu took 10 to 20 s longer, for a reason that
was not found. The limit is 2 minutes because the first question of a project fills the server's cache. Esc ends the wait.

Rejected:

- **A copy of the reviewed tree for the server.** It needs no list of differing files, but writes the whole repository for each review, and
  has no `node_modules` or build output.
- **A server that runs for the whole review.** Later questions are faster, but it keeps up to 700 MB and adds a lifecycle, and a refresh would have to
  change its files.
- **Text search for the declaration.** It needs no server, but cannot tell two names apart that are spelled the same, or find implementations.
- **Opening the user's editor.** It shows the worktree, not the reviewed version, and leaves the review.
- **Reading files outside the repository.** It would show the code of dependencies, but at paths that a server chooses.

## Q-81 — Typed HTTP handlers

Requested by the repository owner on 2026-12-27.

Decision: `internal/server` builds its handlers on `github.com/jacoelho/h`. A handler takes a decoded request and returns a value or
an error. The router decodes parameters and bodies, limits body size, checks the origin of writes with the standard library's
`http.CrossOriginProtection`, and writes the reply. The domain's errors become status codes in one place, `refused`.

- *Ended sessions.* The router sends no body when a request's context has ended, because it takes the client to be gone. The
  session's end cancels the requests of clients that still read, so `unlessEnded` turns those errors into a 503 with a reason.
- *Comments.* The body of a comment write has one of two shapes, chosen by its precondition header, so that handler reads the
  raw body. The headers are checked before the body.
- *Parameters.* A missing, empty or malformed parameter gets 400, and every wrong parameter is named. A file index that names no file gets 404, also when it is not a number.
- *Failed writes.* When a reply cannot be written, the router aborts the connection.
- *Panics.* The router answers a panic with a 500 that does not name the cause. The log has the cause and the stack.

Rejected:

- **Adapters written in this repository over `net/http`.** They repeat what the router does, and each handler decoded its own input.
- **A larger web framework.** The API needs a router, decoding and error mapping, and nothing else.

## Q-82 — Interface evidence and navigation

The existing quote endpoints prepare declaration rows lazily from patch positions. Equal text can occur in unrelated
files or at different points in one declaration. Matching the displayed text could merge distinct lines. Sending
complete rendered diffs would duplicate quoted code and couple the API to terminal layout.

The report window holds coverage and the analysis environment. Repeating them after every declaration made short
changes harder to scan. The details keep a link to the packages that could not be compared, so a partial or unavailable
analysis does not look complete. An omitted agent impact makes no assessment. The agent list can span several pages, so
navigation in seed order uses the full seed already supplied with the session. Fetching successive pages just to
find the next explicit breaking assessment would add requests and make navigation depend on page size.

## Q-83 — Line pairing

Implementation decision for REQ-DIFF-001 through REQ-DIFF-003 and Q-82. Git determines the hunks,
line numbers and unchanged context. Within each replacement block the server emits ordered change
rows. Every row contains a deletion, an addition or one of each. Reading either side alone must
reproduce that side exactly. File counts use patch lines, while the hidden whitespace count uses
change rows. Pairing has no effect on comment coordinates or the review result.

Pairing by offset let a single insertion shift all subsequent highlights. Matching arbitrary lines
across hunks would contradict Git's context. Comparing every possible pair with Myers would make
large rewrites expensive. Instead, `worddiff.Align` finds the highest scoring sequence of pairs in
source order within a block. It favours earlier matches on ties. Each line contributes up to 16
words at either end, counting distinct words and Unicode symbols in category So. A shared word
counts for every added line that contains it. Counting only the occurrences nearest the deleted
line's offset would be about four times as fast on the largest block, but many similar insertions
above a rewrite then hide its real peer. Whitespace and punctuation alone provide no evidence. A
pair normally needs 40% Dice similarity. Matching text through the second word, ignoring leading
whitespace, admits a score down to 33% without raising it. A rewritten call can then match its
original without outranking a closer match. When a blank line separates the competing offsets on the
longer prefix, a score below 67% also needs that matching prefix or a shared word present on at most
two added lines. Repeated field tags alone otherwise pair fields across declarations. Comparing
offsets locally avoids penalising every later paragraph after a blank line is inserted. A short run
rewritten below an insertion that contains a blank line can still stay unpaired. These are text
heuristics and do not identify declarations.

Split view puts the line numbers next to the centre gutter. Paired edits share a neutral background
and stronger neutral word highlights. Additions and deletions have green and muted red backgrounds,
respectively. A solid band joins paired runs at the same height, and only there, because it reads as
joining the lines level with each other. At different heights a path joins the first lines of both
runs, with small wedges and thin right angles. Joining the nearest edges would be shorter but would
point at two lines that are not a pair. Filled diagonals obscured nearby changes in dense hunks. A
one-sided run has a wedge at its start and an underline at its origin in the other pane. Overlapping
paths use ordered lanes. When the gutter runs out of room, keep the endpoints and omit the excess
paths. Connectors stand on the terminal's own background, so they take the colours of additions,
deletions and line numbers, which are stronger than the backgrounds of the lines they join. The
signs, wedges and paths remain in monochrome. Terminal cells keep these marks available without a
graphics protocol.

Each pane advances through its own lines and comments. An empty half for every one-sided change
would push actual code off the screen. This amends Q-51 for one-sided changes only. A wrapped pair
still takes the height of its taller half. A common logical scroll position keeps the panes
together, with each stopping at its own last page. A line at the same screen height in the other
pane may belong to a different change. Switching sides follows the server pair when present. From a
line that the other side does not have, the cursor goes to the next row there, and switching back
before the cursor moves returns to that line. Going to a hunk puts its header at the top unless both
panes show the whole hunk, because its changes may be on one side only. Moving to a row that its
pane already shows moves neither pane. When the rows change, the first logical row stays, because
the cursor's height does not say how far the other pane has scrolled. Focus does not rest on a side
without code, where the cursor could not reach the rest of an added or deleted file. The next file
shows the chosen side again, which only the human changes: going to a comment or a line on the other
side does not. Hiding the file list gives both panes more room. Focusing the list restores it.

Squaring the similarity percentage gives
strong matches more weight. Exclude pairs whose token counts already differ by more than the edit
limit. Only selected pairs incur the token edit search. If the search rejects a pair, recompute
the alignment once with rejected pairs excluded. This frees their peers for other matches and
bounds the cost even when many lines are similar rewrites.

A block of more than 4,096 deleted and added lines combined stays one-sided. This bounds the
traceback matrix to 4 MiB. Alignment considers up to 4,000 input bytes and 1,000 characters per line.
Lines outside those limits and pairs beyond the 256-token edit limit remain unpaired. Every line
is still shown. Alignment checks cancellation between lines and during traceback. No alignment
survives the request on the server.

Matching a clipped quote in isolation can select the wrong peer. For interface quotes, read each
requested file side once and include complete matching runs in request order, declaration before
cause. Charge each distinct block once against 4,096 extra lines per request. A block that does
not fit keeps its patch marks without word emphasis. Reads for alignment retain up to 4,001 bytes
per line to distinguish oversized input. Show word emphasis only when both peers appear in the
quote and clip it to the visible prefixes. The existing display limits still apply.
