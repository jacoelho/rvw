<!-- spec-lint: active -->
# rvw next: human review of agent changes

> The product contract for `rvw`. The repository owner accepted revision 1 on 2026-11-05 (SHA-256 of that revision's
> bytes: `3a24d829fd32f309c039a917f116426457e662d14fa76cb389ce0449b5a257d3`). It supersedes
> [the previous specification](https://github.com/jacoelho/rvw/blob/75309d2/docs/rvw-specification.md) and the TUI
> design. Decisions and their rejected alternatives live in [decisions.md](decisions.md); the architecture lives in
> [architecture.md](architecture.md).

Contract revision: 2, 2026-11-05, against workspace `main` at 75309d2. Proposed, not accepted: it adds vendored
directories (REQ-NAV-004, AC-NAV-001), generated Go files (REQ-NAV-005, AC-NAV-002) and unrestorable drafts
(REQ-DRF-005), counts a `vendor` directory as vendored only beside a `go.sum` (Q-23), removes the verdict (Q-31),
shows each comment's quoted code in the Finish dialog and edits it there (Q-32), moves the seed and result formats
from the former plan into [Formats](#formats), and changes REQ-OUT-001 (quoted bodies), REQ-DIFF-004 (context of a text file
with no hunks), REQ-DRF-003, REQ-CMT-003 and REQ-CMT-007 (format reference), AC-SES-001, AC-CMT-002, AC-DRF-001,
the viewed mark's key, the snapshot diff command (per-file hunks and counts from `git diff-pairs`, Q-33), and the
default base ref (Q-38: REQ-SRC-002, REQ-SRC-004, REQ-SES-009, AC-SRC-001, AC-SRC-003, the Base ref,
Snapshot and Unresolvable source definitions, and the JSON format), the cross-origin checks (Q-44: REQ-SEC-002,
AC-SEC-001), the page close (Q-42: new REQ-SES-012, and changes to REQ-SES-003, REQ-AGT-001 and AC-SES-001), and Copy
and finish (Q-43: new REQ-OUT-008, and a change to AC-CMT-002), line selection and a stable view (Q-48: new
REQ-CMT-008, REQ-DIFF-010, AC-CMT-003 and AC-DIFF-003), and the search palette (Q-47: new REQ-NAV-006,
REQ-NAV-007 and AC-NAV-003, a change to REQ-NAV-003 and the Excluded list, and **a change to REQ-PERF-003, which
revision 1 accepted: content search reads changed files' contents without a file request**), relative to revision 1. Revision 2 also raises
the minimum Git version from 2.44 to 2.50, which the repository owner accepted on 2026-11-05 (Q-33); the rest of
revision 2 remains proposed.

Contract revision: 3, 2026-11-06, against workspace `main` at 93f5edd. Proposed, not accepted: it adds review rounds
(Q-49): a review ledger and retention refs (REQ-RND-001 to REQ-RND-007), round states and pre-set viewed marks
(REQ-RND-008, REQ-RND-009), the Since last review view (REQ-RND-010 to REQ-RND-014), the reviewed-unchanged and
whitespace-only rows (REQ-NAV-008, REQ-NAV-009), earlier comments (REQ-CMT-009 to REQ-CMT-012), hiding whitespace
(REQ-DIFF-011, REQ-DIFF-012), viewed marks on rows that hold files (REQ-NAV-010), lazy round facts (REQ-PERF-005),
their acceptance checks (AC-RND-001 to AC-RND-003, AC-DIFF-004, AC-CMT-004, AC-NAV-004) and definitions; it changes
REQ-NAV-005, AC-SRC-002, AC-PERF-001, the Draft and Viewed mark definitions and the Excluded list. **It changes
INV-PLAT-004 and REQ-DIFF-001, which revision 1 accepted**: rvw may write refs under `refs/rvw/`, and a
shown diff may be an interdiff or omit whitespace-only hunks.

Contract revision: 4, 2026-11-06, against workspace `main` at 4e6e2bc. The repository owner accepted it on 2026-11-06: it adds line
wrapping (Q-51: new REQ-DIFF-013 and AC-DIFF-005, a change to REQ-PERF-001's basis and the Excluded list).

Contract revision: 5, 2026-11-07, against workspace `main` at 4e6e2bc. The repository owner accepted it on 2026-11-07:
it widens the highlighted languages to Go templates, JavaScript and JSX, TSX, Markdown with fenced code, Rust and
Terraform/HCL, and replaces Chroma with project-owned scanners (Q-52), changing REQ-HL-001 and AC-HL-001.

Contract revision: 6, 2026-11-07, against workspace `main` at 4e6e2bc. The repository owner accepted it on 2026-11-07:
it adds JSON (with comments), YAML and TOML to the highlighted languages (Q-53), changing REQ-HL-001 and AC-HL-001.

Contract revision: 7, 2026-11-07, against workspace `main` at 4e6e2bc. The repository owner accepted it on 2026-11-07:
it adds Python and Dockerfile to the highlighted languages (Q-54), changing REQ-HL-001 and AC-HL-001.

Contract revision: 8, 2026-11-07, against workspace `main` at 4e6e2bc. The repository owner accepted it on 2026-11-07:
it adds CSS and SQL to the highlighted languages (Q-55), changing REQ-HL-001 and AC-HL-001.

Contract revision: 9, 2026-11-07, against workspace `main` at 4e6e2bc. The repository owner accepted it on 2026-11-07:
it highlights Markdown YAML front matter as YAML and bounds a line's highlighting to 500 spans (Q-56), changing
REQ-HL-001 and AC-HL-001.

Contract revision: 10, 2026-11-07, against workspace `main` at ea63831. The repository owner accepted it on 2026-11-07: it adds a change
notice for worktree edits and a refresh from the page (Q-57): new REQ-SES-013 to REQ-SES-015, REQ-DRF-006 and
AC-SES-004, and a change to AC-SES-001. **It changes REQ-SES-010 and REQ-SRC-005, which revision 1 accepted**: the
notice also covers the base ref and uncommitted changes, within 20 s instead of 10 s, and the private index is kept
for the change check until the snapshot is released.

Contract revision: 11, 2026-11-07, against workspace `main` at 65abb56. The repository owner accepted it on 2026-11-07: a refresh that finds the
same trees but another changed-file list (a blob arriving in a partial clone changes rename pairing and which files are
readable) is no longer "unchanged": it carries the draft over and advances the generation, and the change notice shows
when such a blob arrives (Q-58). It changes REQ-SES-010, REQ-SES-013, REQ-SES-015 and AC-SES-004.

Contract revision: 12, 2026-11-07, against workspace `main` at 25d66e5. The repository owner accepted it on 2026-11-07: a request from the
page that sent the close notice, such as a poll it had in flight, no longer keeps the session (Q-42). It changes
REQ-SES-012, which revision 2 proposed; the rest of REQ-SES-012 remains proposed with revision 2.

Contract revision: 13, 2026-11-18, against workspace `main` at 507dfae. Proposed, not accepted: it adds deleting
every comment the Finish dialog shows in one confirmed change (Q-59): new REQ-CMT-013 and AC-CMT-005.
It also arranges the Finish dialog by consequence and renames its controls, without changing what any of them does:
Close becomes ×, Copy as Markdown becomes Copy, Copy and finish becomes Copy and send in Send review's menu, and Cancel
review becomes Discard review, apart at the footer's left (Q-59). REQ-OUT-008 is renamed with it.
Contract revision: 14, 2026-12-10, against workspace `main` at 8050366. The repository owner accepted it on 2026-12-10: it adds agent review
steps (Q-61): the seed may order the changed files into titled steps, and the review UI offers that order beside the
tree. New: REQ-CMT-014, REQ-NAV-011 to REQ-NAV-013, REQ-SES-016, AC-NAV-005, the Review step, Agent order and Shown order
definitions, and cases in AC-CMT-001, AC-SES-004 and AC-DRF-001. Changed: the Included list, Formats (seed),
REQ-DRF-003, REQ-NAV-006, REQ-NAV-010, AC-NAV-003 and AC-NAV-004. **It changes REQ-NAV-001, REQ-CMT-003 and REQ-CMT-004,
which revision 1 accepted**: the file list may show in Agent order, a seed may hold steps without comments, and an
invalid seed names each rejected step. Accepting it does not accept the revision 2 and 3 text it builds on (REQ-DRF-003, REQ-NAV-008 to REQ-NAV-010), which remains proposed.
Contract revision: 15, 2026-12-10, against workspace `main` at 8050366. The repository owner accepted it on 2026-12-10: it adds `rvw validate`, which checks a
seed against a source without starting a review (Q-62): new REQ-CMT-015, REQ-CMT-016 and AC-CMT-006. Changed: the Included
list, Formats (seed) and REQ-AGT-001. Accepting it does not accept the revision 2 text of REQ-AGT-001 it builds on (exit status 4), which remains proposed.
Contract revision: 16, 2026-12-10, against workspace `main` at 8050366. Accepted by the repository owner on 2026-12-10:
it adds agent diagrams (Q-63): the seed may hold diagrams of the change as nodes and edges, which the review UI draws with
the bundled pele renderer, each node linking to the changed files it names. New: REQ-CMT-017, REQ-SES-017, REQ-NAV-014 to REQ-NAV-016, AC-NAV-006, the
Diagram and Diagram node definitions, and cases in AC-CMT-001, AC-CMT-006 and AC-SES-004. Changed: the Included and
Excluded lists, Formats (seed), REQ-CMT-015, REQ-CMT-016 and REQ-DRF-003. **It changes REQ-CMT-003 and REQ-CMT-004,
which revision 1 accepted**: a seed may hold diagrams alone, and an invalid seed names each rejected diagram element.

Contract revision: 17, 2026-12-10, against workspace `main` at 8050366. Accepted by the repository owner on 2026-12-10:
it adds interface
changes and change marks on diagrams (Q-64). The seed may list interface changes: each is a name with line ranges that
the change removes, adds or both, which rvw checks against the snapshot's patch, quotes, and counts as Added, Removed or
Modified; it may also mark a diagram node or edge as added, removed or modified, which the review UI draws in that
change's style. New: REQ-CMT-018, REQ-SES-018, REQ-NAV-017, REQ-NAV-018, AC-NAV-007, the Interface change definition,
and cases in AC-CMT-001, AC-CMT-006 and AC-SES-004. Changed: the Included and Excluded lists, the Diagram node
definition, Formats (seed), REQ-CMT-015, REQ-CMT-016 and REQ-DRF-003. **It changes REQ-CMT-003 and REQ-CMT-004, which
revision 1 accepted, and REQ-CMT-017, which revision 16 accepted**: a seed may hold interface changes alone, an invalid
seed names each rejected interface change, and a diagram node or edge may carry a change mark.
Decision owner: repository owner (jacoelho)
Effective scope: target version only. No deployed contract, persisted data or compatibility promise binds this
replacement (Q-03 in [decisions.md](decisions.md)).

Contract revision: 18, 2026-12-10, against workspace `main` at 8050366. Accepted by the repository owner on 2026-12-10: rvw derives the
interface changes of Go code itself and classifies each as breaking or additive by Go's compatibility rules, by
type-checking the changed packages on both sides with the local Go toolchain, offline (Q-65). The Interface changes
view shows derived rows beside the agent's entries, joined by overlapping ranges, marks a derived row the agent did not
list and an impact claim that disagrees with it on whether callers break, and says which packages were not derived and why. New: REQ-API-001 to
REQ-API-006, REQ-SES-019, REQ-NAV-019, AC-API-001 and the Derived interface change definition. Changed: the Excluded
list (Q-64's exclusions of derived interface changes and of classifying them by language rules are narrowed to Go), and
**REQ-PERF-003, which is accepted: derivation
reads changed packages' module trees without a file request**.

Contract revision: 19, 2026-12-10, against workspace `main` at 8050366. Accepted by the repository owner on 2026-12-10: the sidebar shows one
view at a time, chosen from a rail of tabs, Diagrams, Interface changes and Files, and the Interface changes panel lists
each row by name (Q-67). New: REQ-NAV-020 and AC-NAV-008. **It changes REQ-NAV-014 and AC-NAV-006, which revision 16
accepted, and REQ-NAV-017 and AC-NAV-007, which revision 17 accepted**: diagrams and the Interface changes entry are no
longer listed above the file list, but in views of their own beside it.

Contract revision: 20, 2026-12-10, against workspace `main` at 8050366. Accepted by the repository owner on 2026-12-10: derivation matches what
rvw does where revision 18's text and the code differ (Q-68). **It changes REQ-API-001, REQ-API-005 and REQ-API-006,
which revision 18 accepted**: a package is eligible through a changed file's old or new path, a refresh stops a running
derivation only when it serves a new snapshot, and a module whose files cannot be written is a reason a package is not
derived.

**Proposed revision 21 against 708e246** (Q-69). It is not accepted; revision 22, accepted later, does not include it.
The amendments below describe the candidate build. They replace only the named clauses for this
proposal. Earlier acceptance and proposal statuses, including the separate clauses in REQ-PERF-003,
are unchanged. REQ-CMT-018, REQ-SES-018/019 and REQ-NAV-020 continue to apply.

Contract revision: 22, 2026-12-22, against workspace `main` at 6118731. Accepted by the repository owner on 2026-12-22: it adds hidden
characters shown as marks (Q-70: new REQ-DIFF-014 and AC-DIFF-006) and the notice when a missing ignored file that the
index tracks comes back (Q-71). **It changes REQ-SRC-005, REQ-SES-010 and AC-SES-004, which earlier revisions
accepted.** It leaves revision 21 proposed.

Contract revision: 23, 2026-12-22, against workspace `main` at 02641da. Accepted by the repository owner on 2026-12-22: it adds a terminal UI as
a second client of the review (Q-72): new REQ-SES-020 to REQ-SES-024, REQ-NAV-022, REQ-SEC-004 and AC-SES-005, and
moves the terminal UI from the Excluded list to the Included one. **It changes REQ-SES-001, which revision 1 accepted**: the
browser opens only when REQ-SES-020 chooses it. REQ-SES-012, which remains proposed with revision 2, also counts a
terminal UI as a review page (REQ-SES-023).

Contract revision: 24, 2026-12-23, against workspace `main` at 0f1340c. Accepted by the repository owner on 2026-12-23: it adds a package graph that rvw
derives from Go imports and shows with the change marked on it (Q-73). New: REQ-PKG-001 to REQ-PKG-007, AC-PKG-001, AC-PKG-002
and the Package graph, Go package and Package import definitions. **It changes the Excluded list and REQ-NAV-020, REQ-NAV-022
and REQ-PERF-003 as the amendments below them state**: Q-63's exclusion of derived diagrams is narrowed, the sidebar gains a
Packages view, and derivation reads the Go files of both trees after the review UI is served.

Contract revision: 25, 2026-12-23, against workspace `main` at 59d9ce9. Accepted by the repository owner on 2026-12-23: **it changes the
Go package definition, which revision 24 accepted**. Without a `go.mod`, a directory stands in for its import path only when its first
element has a dot, because other import paths name the standard library (Q-73, AC-PKG-001).

Contract revision: 26, 2026-12-26, against workspace `main` at 49b9224. Accepted by the repository owner on
2026-12-26: it makes the terminal UI the only review UI (Q-75), lets a file that changed after the human viewed it
show only what changed since (Q-74), and tells the agent to ask questions (Q-76). Removed: REQ-SES-002, REQ-SES-012,
REQ-SEC-003, REQ-PKG-005, AC-SES-002 and the `--web` option. New: AC-RND-004 and the Review UI, Outdated mark and
Previously viewed version definitions. **It changes these clauses, which earlier revisions accepted**: REQ-SES-001,
REQ-SES-008, REQ-SES-010, REQ-SES-014, REQ-SES-015, REQ-SES-020, REQ-SES-021, REQ-SES-023, REQ-OUT-005, REQ-CMT-015,
REQ-DRF-006, REQ-DIFF-007, REQ-NAV-011, REQ-NAV-012, REQ-NAV-013, REQ-NAV-014, REQ-NAV-015, REQ-NAV-017, REQ-NAV-018,
REQ-NAV-020, REQ-NAV-022, REQ-PKG-004, REQ-PKG-006, REQ-PKG-007, REQ-PERF-001, REQ-SEC-001. It also changes clauses
that revisions 2, 3 and 13 proposed, and accepts those clauses as they stand now. The other clauses of those
revisions, and revision 21, remain proposed.

Contract revision: 27, 2026-12-27, against workspace `main` at dd80292. Accepted by the repository owner on 2026-12-27: it extends
Changed symbols to Rust and TypeScript, and reads them for Go too, by running the user's language server (Q-79; new INV-PLAT-006), on request
instead of with each file. **It changes INV-PLAT-003, which revision 1 accepted**: the network rule does not cover those language
servers. The owner added `--no-lsp` to this revision the same day, and chose language servers for Go as well. It amends REQ-NAV-021 and the revision 21 amendment of REQ-PERF-002, and accepts only its own amendments there.
Revision 21 remains proposed.

Contract revision: 28, 2026-12-27, against workspace `main` at fbbb58a. Accepted by the repository owner on 2026-12-27: it shows where the names on a
line of the diff are defined and implemented, by running the user's language server in the worktree (Q-80). New: REQ-NAV-023 and
AC-NAV-009. **It changes INV-PLAT-003 and INV-PLAT-006, which revisions 1 and 27 accepted**: a language server that rvw starts for
this reads the repository, and can run programs that the repository's configuration names. It amends INV-PLAT-004, REQ-PERF-002 and REQ-PERF-003, and accepts only its own amendments there.

## Intent and boundary

A coding agent finishes a change and needs a human decision before it continues. The agent runs one `rvw` command.
The human reviews the change in a terminal, leaves line, range, file and summary comments, and finishes the review.
The command then exits and prints the review on stdout, so the agent can act on it. Usefulness is observed as an agent
receiving a complete, machine-readable review from a single blocking command.

Included:

- three review sources: the last commit, the commits on the current branch since a base ref, by default origin/HEAD's
  target, and uncommitted changes, alone or on top of the branch commits;
- an immutable snapshot of the reviewed change;
- a terminal UI with a project-owned diff renderer, file tree, comment editor and syntax highlighting, and `rvw attach` to
  open it on a running review (Q-72);
- the review result on stdout, its exit status, and draft persistence across interruptions;
- seeding agent-authored comments, an agent's review steps that order the changed files, an agent's diagrams of the
  change, and an agent's list of interface changes anchored to the lines the change removes or adds, from a file or
  stdin;
- checking a seed against a source without starting a review (`rvw validate`);
- a rewritten agent skill that drives the loop.

Excluded:

- GitHub of any kind: pull requests, comments, publication, tokens (Q-02);
- staged-only review and arbitrary `A..B` ranges (Q-01);
- `--stdout`/`--json` diff outputs (Q-04);
- reloading a snapshot during a session (Q-17);
- placing an earlier comment by searching for its text, carrying comments for more than one round, and listing files
  reviewed earlier that are no longer changed (Q-49);
- treating formatting that moves code across lines, such as `gofmt` joining lines, as whitespace-only (Q-49);
- a browser UI (Q-75);
- Linux, Windows and WebAssembly (Q-14);
- an MCP server (Q-05);
- symbol search; regular-expression, fuzzy or Unicode case-folding content search; searching removed lines (Q-47);
- diagrams that rvw derives from the change, diagram markup languages such as Mermaid, agent-supplied graphics or
  coordinates, and comments on a diagram (Q-63); revision 24 permits the package graph of REQ-PKG-001 and no
  other derived diagram (Q-73);
- running extractor commands configured in the repository, and reading another tool's extraction or comparison documents
  (Q-64); deriving or classifying interface changes of languages other than Go (Q-65).

Preserved: none. Every current promise is replaceable (Q-03).

## Governing context and basis

Authorised decisions from the repository owner on 2026-11-04 and 2026-11-05 are recorded in [decisions.md](decisions.md).
The repository owner accepted every requirement on 2026-11-05; a `Basis` that says "proposed" names the decision-record
entry the acceptance adopted.

The workload target comes from [AGENTS.md](../AGENTS.md): at least 1,000 changed files of at least 10,000 lines
each, plus hundreds of comments.

`git` is the only Git implementation. The snapshot diff command (Definitions) is the oracle for changed files, hunks and
renames; `git add -A` is the oracle for ignore rules. Porcelain `git diff` is not an oracle, because user configuration
(`color.diff`, `diff.noprefix`, `diff.relative`, textconv and external diff drivers) changes its output. Executed
observation on Apple Git 2.54: each of these altered `git diff` output and not `diff-tree` with the flags below.
`diff-tree` still follows `diff.suppressBlankEmpty`, `core.quotePath` and `GIT_DIFF_OPTS`, so the command pins the first
two and INV-PLAT-005 clears the environment.

## Definitions

- **Repository**: the Git repository and worktree containing the current directory when `rvw` starts.
- **Tree ID**: a Git tree object ID.
- **Snapshot**: a pair of a base tree ID and a head tree ID, plus the source kind and the resolved source arguments that
  produced them: a defaulted base ref is recorded as the ref it resolved to. A snapshot never changes after the session
  starts.
- **Uncommitted tree**: the tree that `git write-tree` produces from a private copy of the repository index after
  `git add -A` has run against that copy. It includes tracked and untracked files and excludes ignored files.
- **Snapshot diff command**: `git -C <toplevel> --literal-pathspecs -c diff.suppressBlankEmpty=false -c core.quotePath=true
  diff-tree -r -z -M -l1000 --no-color --no-ext-diff --no-textconv --src-prefix=a/ --dst-prefix=b/ <base> <head>`,
  with `--raw` for the changed-file list. When any blob of the change is missing locally, `-M -l1000` is omitted
  (REQ-DIFF-009), because rename detection reads blob content. A changed file's hunks and line counts come from
  `git diff-pairs -z` with the same `-c` settings and output options, `-p` or `--numstat`, fed the file's raw record from
  the list, so Git never pairs a file's sides differently from the list.
- **Changed file**: one entry of the snapshot diff command's raw output. A changed file has an old path, a new path, or
  both when renamed.
- **Base ref**: the argument directly after `rvw branch` unless it is absent or one of rvw's options (`--uncommitted`,
  `--json`, `--no-lsp`, `--seed`, `--seed=…`, `-h`, `--help`), so another argument starting with `-` is a ref; a ref named like an
  option is written in full, such as `refs/heads/--json`. When absent, the base ref is the target of
  `refs/remotes/origin/HEAD` as `git symbolic-ref --short` names it. It is any revision that
  `git rev-parse --verify --end-of-options <arg>^{commit}` resolves, such as a branch, remote-tracking branch, tag or
  commit ID.
- **Commentable path**: a path that is valid UTF-8 and contains no control characters. Other paths are shown escaped
  and accept only review comments.
- **Vendored file**: a changed file whose displayed path has a directory, not its own name, that is named exactly
  `node_modules`, or named exactly `vendor` with a regular file `go.sum` beside it (a Go module's vendor directory).
  `go.sum` is looked up in the displayed side's tree. Its vendored directory is the outermost such directory, so each
  module's `vendor` directory is its own vendored directory. The displayed path is the new path, or the old path when
  deleted, so a file renamed out of a vendored directory is not vendored and one renamed into it is.
- **Generated Go file**: a changed file that is not vendored, whose displayed path ends in `.go`, whose displayed side
  is a regular file, and whose displayed side has a line matching `^// Code generated .* DO NOT EDIT\.$` (a trailing CR
  allowed) before its first line starting `package` and a space or tab (the Go convention, go.dev/s/generatedcode).
  The displayed side is the new side, or the old side when deleted. A file with a missing blob on either side is not
  generated.
- **Large file**: a changed file whose old or new side exceeds the large-file limit in REQ-PERF-002.
- **Comment**: a non-empty body attached to one target. The targets are:
  - *review*: no path;
  - *file*: one changed file;
  - *line*: one line number on the old or new side of one changed file;
  - *range*: an inclusive start and end line on one side of one changed file, with start before end.
- **Author**: either `human` or `agent`.
- **Review result**: an optional summary, every comment, and the snapshot that the comments refer to.
- **Draft**: the comments, summary, viewed marks and Hide whitespace setting of an unfinished session.
- **Unresolvable source**: any of these: the current directory is not inside a Git worktree; `git` is older than 2.50;
  the base ref is omitted and origin/HEAD is not set; the base ref does not resolve; no merge base exists; `HEAD` is unborn for a source that needs a commit; the snapshot has no changed files.
- **Session**: one run of `rvw` from start until exit.
- **Review UI**: the terminal UI, which `rvw` opens or `rvw attach` opens on a running review. Several can show one session.
- **Viewed mark**: a file's record that the human viewed it, set by the human or pre-set when a draft is created
  (REQ-RND-009). It holds the file version it was set on and whether whitespace was hidden then, and is keyed by the file's
  old and new paths, which are unique within the snapshot. It is *set* while its version is the file's version in the
  snapshot, and otherwise an **outdated mark**, which shows as not viewed. "The viewed mark is set" and "is clear" in this
  contract treat an outdated mark as clear.
- **File key**: a changed file's old path and new path, either absent for an added or deleted file.
- **File version**: a changed file's old mode and blob ID and new mode and blob ID, either side absent for an added or
  deleted file.
- **Review step**: a title, an optional note and a non-empty ordered list of changed files, from the seed (REQ-CMT-014).
  A file is named by its displayed path: the new path, or the old path when deleted.
- **Agent order**: the review steps in seed order, each holding the files it shows (REQ-NAV-011), then one step owned by
  rvw, "Other changes", holding every changed file no step shows, in tree order. Every changed file is in exactly one
  step.
- **Shown order**: the order of changed files in whichever of the tree and Agent order the review UI shows.
- **Diagram**: a title, an optional note, diagram nodes and directed edges between them, from the seed (REQ-CMT-017).
  An edge joins two nodes of its diagram and may carry a label.
- **Diagram node**: an ID unique within its diagram, a label, an optional note, an optional list of changed files
  named by displayed path, as a review step names them, and an optional change mark.
- **Interface change**: a name, an optional note and impact, and a line range on the old side, the new side or both,
  covering lines the change removes or adds, from the seed (REQ-CMT-018). Its status is Added when it has a new range
  alone, Removed when it has an old range alone, and Modified when it has both.
- **Go package**: a directory that directly holds a regular file whose name ends in `.go` and not
  `_test.go`, outside every directory named `vendor` or `testdata`, in the base tree or the head tree. Its module is that of
  the nearest `go.mod` at or above it, and its import path is the module path followed by its path below that `go.mod`.
  Without such a `go.mod` its directory stands in for its import path, if the first element of that directory has a dot;
  otherwise it has no import path and no package import leads to it.
- **Package import**: an ordered pair of two different Go packages of one tree, where a non-test Go file
  of the first imports the second's import path. Build constraints are not evaluated, so every build variant counts.
- **Package graph**: the Go packages and package imports of both trees of the snapshot. A package or
  import is added when only the head tree has it and removed when only the base tree has it. A package that both trees have
  is changed when a non-test Go file directly in its directory is a changed file, by its old or its new path.
- **Derived interface change** (proposed revision 21): a compatibility finding attributed uniquely to
  an affected Go declaration, with import path, symbol, status, verdict, reasons and declaration
  ranges. A package diagnostic has reasons and a verdict but no uniquely established declaration.
  A syntax edit describes physical source changes independently of compatibility.
- **Review ledger**: what the human has reviewed in one worktree, kept across sessions: per file key, the reviewed
  version; the earlier comments; and the Hide whitespace setting of the last recorded round.
- **Reviewed version**: for one file key, the file version whose viewed mark was set when a review result carrying it
  was delivered, with that mark's whitespace flag, the delivery time, and the snapshot's base and head tree IDs.
- **Previously viewed version**: for a changed file, fixed when the snapshot is served: the version and whitespace flag of its
  outdated mark if it has one whose version differs from the reviewed version, otherwise the reviewed version under its file key.
- **Round state**: a changed file's relation to its previously viewed version:
  - *unreviewed*: there is no previously viewed version;
  - *reviewed unchanged*: the file version equals the previously viewed version, and that version's whitespace flag is
    clear or whitespace is hidden;
  - *changed since previous view*: the new side's mode or blob ID differs from the previously viewed version's;
  - *base changed*: the new side equals the previously viewed version's and the old side differs;
  - *reviewed with whitespace hidden*: the file version equals the previously viewed version, that version's whitespace
    flag is set, and whitespace is shown.
  A file can be both changed since previous view and base changed when both sides differ.
- **Interdiff**: for a file changed since previous view whose current and previously viewed new sides both exist and are text that
  is not over a large-file limit, of one kind (both symbolic links or both files), the hunks that `git diff-pairs -z -p`, with the snapshot diff
  command's `-c` settings and output options, reports for a raw record pairing the previously viewed version's new side, as the
  old side, with the file's new side, under the file's new path.
- **Whitespace-only hunk**: a hunk of a shown diff none of whose added or deleted lines `git diff-pairs -w -p`, fed
  the same record, reports as added or deleted, matched by side and line number, in a diff where every line the `-w`
  patch adds or deletes is an added or deleted line of some hunk. In any other diff no hunk is whitespace-only,
  because the `-w` patch has paired lines differently.
- **Whitespace-only file**: a changed file that is not a rename, binary or submodule and has no side over 1 MiB, whose
  sides are both present with equal modes, whose `git diff-pairs --numstat` reports at least one added or deleted line and whose
  `git diff-pairs -w --numstat` reports none.
- **Earlier comment**: a comment of the last review result delivered from this worktree, read-only in later sessions.
  For a line or range target it also holds the blob ID of its side. Its ID is the first 16 hexadecimal digits of the
  SHA-256 of the delivery time in Unix nanoseconds, a NUL byte and the draft comment's ID, so the IDs of two deliveries
  differ.
- **Earlier comment status**: for a line or range earlier comment on a changed file, found by diffing its blob with the
  blob of the same side in the snapshot with `git diff-pairs -p -U0`:
  - *current*: the blobs are equal, or no hunk deletes a line of its target or adds a line between two of them; it is
    placed at the target's lines moved by the hunks before them;
  - *outdated*: a hunk deletes a line of its target or adds a line between two of them;
  - *unplaced*: its blob is missing or Git compares the two blobs as binary, or the blobs differ and either is over a
    large-file limit (REQ-PERF-002), or the side or file key no longer exists in the snapshot, or the side is a
    submodule, or one blob is a symlink's and the other a file's, or its placement could not be computed.
  A file or review earlier comment is current while its file key, if any, is a changed file.
- **Worktree ID**: the first 16 hexadecimal digits of the SHA-256 of the worktree's absolute path.
- **Retention ref**: a ref named `refs/rvw/<worktree ID>/<base tree ID>-<head tree ID>` for one delivered review,
  pointing at a commit whose tree holds that snapshot's base tree as `base` and head tree as `head`, so `git gc` run
  from any worktree keeps their objects.

## Contract

### Platform and boundaries

#### INV-PLAT-001 — macOS only

Status: accepted
Statement: The rvw command shall build and run only on macOS.
Basis: Repository owner, 2026-11-04 ("macs support only is ok") (Q-14).

#### INV-PLAT-002 — Git through the git executable only

Status: accepted
Statement: The rvw command shall obtain every Git fact by running the `git` executable with structured arguments and without a shell.
Basis: Proposed in the pre-rewrite analysis; this replaces the native reimplementation (Q-06).

#### INV-PLAT-005 — Git invocation environment

Status: accepted
Statement: The rvw command shall run every `git` command from the worktree top level with `--literal-pathspecs`, with `GIT_TERMINAL_PROMPT=0` and `GIT_NO_LAZY_FETCH=1` set, and with `GIT_DIFF_OPTS`, `GIT_EXTERNAL_DIFF`, `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE` and `GIT_CONFIG_PARAMETERS` removed from its environment except where rvw sets them itself.
Basis: Proposed (Q-06). A subdirectory start made root-relative pathspecs match nothing, glob characters in paths matched other files, and a partial clone would fetch missing objects over the network and might prompt for credentials. `git diff-pairs` (Definitions, snapshot diff command) sets the 2.50 floor, which also covers `GIT_NO_LAZY_FETCH` from 2.44. Executed observation: inherited `GIT_DIFF_OPTS=-u0` removed all context even with explicit `-U3`. The inherited Git location variables would point commands at another repository or index.

#### INV-PLAT-003 — No network beyond loopback

Status: accepted
Statement: The rvw command and its child processes shall not open network connections other than the rvw loopback listener and connections to that listener.
Basis: No GitHub, repository owner, 2026-11-05 (Q-02). Since the source no longer needs a remote, no other destination remains.

**Revision 27 amendment, accepted.** The rule does not cover the language servers of INV-PLAT-006, which are the user's own
programs. rvw itself still opens no other connection.
Basis: Accepted (Q-79).

**Revision 28 amendment, accepted.** The same holds for the language servers that rvw starts for definitions (REQ-NAV-023).
Basis: Accepted (Q-80).

#### INV-PLAT-006 — Language servers

Status: accepted
Statement: The rvw command shall run a language server only when the human opens Changed symbols, by a program name that rvw fixes, in an empty temporary directory and without naming the repository to it in a request, its working directory, `OLDPWD` or a `GIT_*` variable, and shall end its process group and delete that directory before it replies. It passes on every other inherited environment variable, which can hold a repository path, and does not restrict what the server reads, writes or fetches. When rvw starts with `--no-lsp`, it shall run no language server, and Changed symbols give that as the reason.
Basis: Accepted (Q-79). Executed observation: `tsc --lsp` 7.1.2 runs `npm install types-registry@latest` by itself, unless its automatic type acquisition is turned off, which rvw asks for because declarations need no types. The repository owner decided that confining a server is the user's responsibility.

**Revision 28 amendment, accepted.** The rvw command shall also run a language server when the human asks for the definitions of a line
(REQ-NAV-023), with the worktree as the project it reads. The rules about the empty temporary directory and about not naming the
repository then hold only for the server's working directory and environment. rvw asks `rust-analyzer` not to run build scripts, procedural macros or
`cargo check`, but the configuration of the project can still make a server run programs, as it does in an editor. `--no-lsp`
covers these servers too.
Basis: Accepted (Q-80). Executed observation: with those options, `rust-analyzer` 1.101.0 ran no build script and left `Cargo.lock` as it was, but ran the
`build.rustc-wrapper` of the repository's `.cargo/config.toml`.

#### INV-PLAT-004 — Repository left unchanged

Status: proposed
Statement: The rvw command shall not change the repository's index, worktree files, configuration or refs other than retention refs.
Basis: Proposed (Q-07). Revision 1 accepted this without the retention-ref exception; revision 3 adds it (Q-49). The allowed writes under the Git directory are loose objects for an uncommitted tree (REQ-SRC-005) and for retention-ref commits and trees, and the retention refs themselves (REQ-RND-005). Executed observation on Apple Git 2.54: a ref under `refs/rvw/` keeps its objects through `git gc --prune=now` run from any worktree, and `git push` and `git push --all` do not send it; `git push --mirror` sends it and `git log --all` shows it. A per-worktree ref under `refs/worktree/` was rejected: `git gc --prune=now` run from another worktree pruned its objects, after which `git for-each-ref` and `git gc` in the owning worktree failed on the missing object (Q-49).

**Revision 28 amendment, accepted.** The statement covers what rvw writes. rvw does not confine a language server that reads the worktree
(INV-PLAT-006), and asks for nothing that writes there.
Basis: Accepted (Q-80).

### Source selection

#### REQ-SRC-001 — Last commit

Status: accepted
Statement: When `rvw last` starts, the rvw command shall review a snapshot whose head is the tree of `HEAD` and whose base is the tree of `HEAD`'s first parent, or the empty tree when `HEAD` has no parent.
Basis: Reviewing the last commit is decided by the repository owner, 2026-11-05 (Q-01). Using the first parent for merges and the empty tree for a root commit is proposed in Q-08.

#### REQ-SRC-002 — Branch commits

Status: proposed
Statement: When `rvw branch [<base-ref>]` starts, the rvw command shall review a snapshot whose base is the tree of the merge base of the base ref and `HEAD` and whose head is the tree of `HEAD`.
Basis: Repository owner, 2026-11-05 (Q-01, Q-38).

#### REQ-SRC-003 — Uncommitted changes

Status: accepted
Statement: When `rvw uncommitted` starts, the rvw command shall review a snapshot whose base is the tree of `HEAD`, or the empty tree when `HEAD` is unborn, and whose head is the uncommitted tree.
Basis: Repository owner, 2026-11-05 (Q-01).

#### REQ-SRC-004 — Branch commits plus uncommitted changes

Status: proposed
Statement: When `rvw branch [<base-ref>] --uncommitted` starts, the rvw command shall review a snapshot whose base is the tree of the merge base of the base ref and `HEAD` and whose head is the uncommitted tree.
Basis: Repository owner, 2026-11-05 (Q-01, Q-38).

#### REQ-SRC-005 — Uncommitted tree construction

Status: accepted
Statement: When the rvw command builds an uncommitted tree, the rvw command shall copy the file named by `git rev-parse --git-path index` to a private file outside the worktree, or create a new private file when that index does not exist, run `git -c core.splitIndex=false add -A` and `git write-tree` against the private file only, keep in a second private file the entries of the copied index that `git add -A` removed because their worktree files were missing, and delete both when the snapshot is released or the rvw command exits.
Basis: Proposed (Q-07). Revision 1 accepted deleting the private file before serving; revision 10, which the owner accepted on 2026-11-07, keeps it for the change check (REQ-SES-010, Q-57), which compares the worktree against it without writing objects. Copying the index lets `git add -A` reuse its stat cache, so only changed files are hashed. Executed observation: on Apple Git 2.54 this left the real index unchanged and excluded ignored files. A copy placed inside the worktree was itself included in the tree, so the copy must live outside it. With `core.splitIndex=true`, the temp-index add wrote a `sharedindex` file into the real Git directory unless split index was disabled. `--git-path` resolves a linked worktree's own index; an unborn repository may have no index file. Revision 22, which the owner accepted on 2026-12-22, adds the second private file (Q-71).

#### REQ-SRC-007 — Unresolvable source

Status: accepted
Statement: If the requested source is unresolvable, then the rvw command shall exit with status 1 and a stderr message naming the condition, without serving the review UI.
Basis: Proposed (Q-08). An empty review gives the human nothing to decide.

### Session lifecycle

#### REQ-SES-001 — Serve and open

Status: accepted
Statement: When a snapshot is ready, the rvw command shall listen on a random port of 127.0.0.1, write the review's ID to stderr, and open the terminal UI as REQ-SES-020 states.
Basis: Proposed (Q-12). Revision 26 removes the browser UI (Q-75). The address and the token stand only in the running record, which the terminal UI reads.

#### REQ-SES-003 — Block until the human decides

Status: accepted
Statement: While a session has not been finished, cancelled, interrupted or ended by closing the last terminal UI, the rvw command shall keep running and write nothing to stdout.
Basis: Blocking return path, repository owner, 2026-11-05 (Q-05). Revision 2 adds the close (Q-42), which REQ-SES-023 states.

#### REQ-SES-004 — Finish

Status: proposed
Statement: When the human finishes the review, the rvw command shall write the review result to stdout, delete the draft, stop serving, and exit with status 0.
Basis: Writing the result and exiting on finish is decided by the repository owner, 2026-11-05 (Q-05). The exit status is proposed in Q-10. Revision 2 drops the verdict (Q-31).

#### REQ-SES-005 — Cancel

Status: accepted
Statement: When the human cancels the review and confirms the cancellation, the rvw command shall delete the draft, write nothing to stdout, stop serving, and exit with status 3.
Basis: Proposed (Q-10). The agent must be able to tell a cancelled review apart from a finished one.

#### REQ-SES-006 — Interruption

Status: accepted
Statement: When the rvw command receives SIGINT or SIGTERM before the review is finished or cancelled, the rvw command shall keep the draft, write nothing to stdout, and exit with status 130 for SIGINT or 143 for SIGTERM.
Basis: Proposed (Q-10). Shell convention for signal exits.

#### REQ-SES-007 — Result delivery failure

Status: accepted
Statement: If writing the review result to stdout fails, then the rvw command shall keep the draft, write the failure to stderr, and exit with status 1.
Basis: Proposed (Q-10). The human's work survives a broken pipe.

#### REQ-SES-008 — One session per snapshot

Status: accepted
Statement: If another session holds the draft lock of the same snapshot, then the rvw command shall exit with status 1 and say on stderr that `rvw attach` in the worktree opens the other session.
Basis: Proposed (Q-13). A draft has one writer.

#### REQ-SES-010 — Change notice

Status: accepted
Statement: While a session is open and a terminal UI shows it, the review UI shall show a notice within 20 seconds after `HEAD` resolves to a different commit than when the snapshot was taken, the base ref of a `branch` source resolves to a different commit or to none, or, for a source with uncommitted changes, a worktree file's content differs from the uncommitted tree or an untracked, unignored file is added, or a worktree file that the index tracked and that was missing when the snapshot was taken exists again, ignored or not, or a changed file that had a blob absent from the local object database when the snapshot was taken has every blob present, since the changed-file list then differs (REQ-SES-013).
Basis: Proposed (Q-17, Q-57). Revision 1 accepted a moved-`HEAD` notice within 10 s. Revision 10, which the owner accepted on 2026-11-07, adds the base ref and worktree edits, which the repository owner asked for on 2026-11-07, and widens the bound to fit a check that runs at most every 10 s (REQ-SES-014). A change to the index alone, or to ignore rules outside the worktree, is not detected (Q-57). Revision 11, which the owner accepted on 2026-11-07, adds a file's absent blobs all arriving (Q-58). Revision 22, which the owner accepted on 2026-12-22, adds a missing tracked file that comes back; one whose entry was unmerged with no version from the current branch, or that was deleted while the snapshot was being taken, is not detected (Q-71). Revision 26 removes the browser UI (Q-75).

#### REQ-SES-011 — Finish acknowledgement

Status: accepted
Statement: When the review UI requests finish, the rvw command shall write the review result to stdout and only then reply to that request, stating whether the write succeeded and, if it did, including the Markdown review result.
Basis: Proposed (Q-20). The human must not see "Review sent" when the agent got nothing (REQ-SES-007), and the screen after Finish needs the Markdown once the server has stopped. The server stops after this reply is flushed.

#### REQ-SES-013 — Refresh

Status: accepted
Statement: When the human asks the review UI to refresh, the rvw command shall resolve the session's source again as at start and, if the new snapshot's draft key or changed-file list differs, serve the review from the new snapshot with the draft carried over (REQ-DRF-006); otherwise the rvw command shall keep the snapshot's draft unchanged and the review UI shall say that nothing changed.
Basis: The repository owner asked for a notice and a manual refresh, for all sources, 2026-11-07 (Q-57). If the source cannot be resolved again, or another session holds the new snapshot's draft lock, the refresh is refused with the reason and the session keeps its snapshot. Round facts (REQ-RND-008 to REQ-RND-014) are derived again for the new snapshot. Revision 11, which the owner accepted on 2026-11-07, adds the changed-file list, which in a partial clone can differ for the same trees (Q-58). Revision 26 keeps outdated marks (REQ-DRF-006, Q-74).

#### REQ-SES-014 — Change check bounds

Status: accepted
Statement: The rvw command shall run the change check of REQ-SES-010 only for a status request that asks for it, at most one at a time, at most once per 10 seconds per snapshot, never while a refresh runs, and without writing objects or changing the repository; once the check finds a change, the rvw command shall report it until a refresh.
Basis: Proposed (Q-57). Without a terminal UI nobody asks, so waiting costs nothing; reporting a change until a refresh keeps the notice from flickering when an edit is undone, since the human cannot tell an undo from a different edit. Revision 26 removes the browser UI (Q-75).

#### REQ-SES-015 — Snapshot generation

Status: accepted
Statement: If a request that reads or changes the review names a different snapshot generation than the one served, then the rvw command shall refuse it and name the served generation, and the review UI shall reload, keeping the text of an open editor or the Finish screen.
Basis: Proposed (Q-57). File indices, line numbers and comment versions belong to one snapshot; a client showing another must not write against the current one. A refresh that finds the same trees and the same file list keeps the generation, so open clients keep working (Q-58). Revision 26 removes the browser UI (Q-75).

#### REQ-SES-016 — Review steps across a refresh

Status: accepted
Statement: When a refresh serves a new snapshot, the rvw command shall place each review step's files as REQ-DRF-006 places a file comment, keep a file in the first step that names it, and drop the files that place nowhere and the steps left with none.
Basis: Proposed (Q-61). One placement rule for comments and steps; "Other changes" then holds every changed file no step shows.

#### REQ-SES-017 — Diagrams across a refresh

Status: accepted
Statement: When a refresh serves a new snapshot, the rvw command shall place each diagram node's files as REQ-DRF-006 places a file comment, drop the files that place nowhere, and keep every diagram, node and edge.
Basis: Accepted (Q-63). One placement rule for comments, steps and diagram nodes; a node's label and edges still describe the change after its file moves on.

#### REQ-SES-018 — Interface changes across a refresh

Status: accepted
Statement: When a refresh serves a new snapshot, the rvw command shall place each range of each interface change as REQ-DRF-006 places a range comment's lines, apply REQ-CMT-018's changed-line rule to the placed ranges, drop each entry with a range that does not place or that fails the rule, keep the others in order, and name each dropped entry on stderr.
Basis: Accepted (Q-64). An interface change is a claim about specific lines; widening it to a file, as a moved comment is, would leave a status no quoted line supports, so it is dropped instead.

#### REQ-SES-019 — Derived interface changes across a refresh

Status: accepted
Statement: When a refresh serves a new snapshot, the rvw command shall discard the derived interface changes of the earlier snapshot and derive them again for the new one as REQ-API-001 to REQ-API-004 state, and shall not carry a derived change across the refresh.
Basis: Accepted (Q-65). Derived changes are a projection of the snapshot; recomputing them keeps one source, where carrying them would let a stale row outlive the lines it describes.

#### REQ-SES-020 — Where the review opens

Status: accepted
Statement: When the rvw command starts a review, it shall open the terminal UI in its controlling terminal if it runs in that terminal's foreground and the terminal can draw, and otherwise in a new pane to the right of the agent's pane if herdr or, failing that, Rex is around it, leaving the focus where it is; if neither holds, it shall keep serving and say on stderr that `rvw attach` in the worktree opens the review.
Basis: Repository owner, 2026-12-22 (Q-72). A terminal with TERM unset or `dumb` cannot draw. Revision 26 removes the browser UI (Q-75).

#### REQ-SES-021 — Pane that does not show the review

Status: accepted
Statement: If a pane cannot be opened, or no terminal UI is connected 10 seconds after it opened, then the rvw command shall keep serving and write to stderr the reason and that `rvw attach` in the worktree opens the review.
Basis: Proposed (Q-75). The agent sees the message in the diagnostics and can pass it on; ending the review would lose the seed and the agent's place.

#### REQ-SES-022 — Attach

Status: accepted
Statement: When `rvw attach` starts, the rvw command shall open the terminal UI on the review of the worktree that is running, let the human choose when several run, and exit with status 0 when the human sends the review or quits; if none runs, the named one does not run, or the review was started by a build of another commit, then it shall exit with status 1 and say so.
Basis: Repository owner, 2026-12-22 (Q-72). Both ends share no other version check.

#### REQ-SES-023 — Closing the last terminal UI

Status: accepted
Statement: When the last connected terminal UI has quit or lost its connection and none connects within 10 seconds, the rvw command shall keep the saved draft, write nothing to stdout, write to stderr that the review was closed and the saved draft changes are kept, and exit with status 4; before the first terminal UI connects, it shall wait without limit.
Basis: Proposed (Q-42, Q-72, Q-75). A human who closes the terminal has left the review; the agent should not wait until someone notices. A killed process cannot send a notice, so the lost connection is the notice. Revision 26 states here the close that revision 2 stated for a browser page.

#### REQ-SES-024 — Result in the terminal of the terminal UI

Status: accepted
Statement: While the terminal UI uses the rvw command's controlling terminal, the rvw command shall hold its messages, and a review result whose stdout is that terminal, until the terminal UI has closed.
Basis: Proposed (Q-72). Text written under a drawn screen is lost or damages it.

#### REQ-SES-009 — Usage errors

Status: proposed
Statement: If the command line is invalid or names no source, then the rvw command shall exit with status 2 and write usage help to stderr.
Basis: Proposed (Q-09, Q-10). There is no default source; the branch base ref defaults to origin/HEAD (Q-38).

### Review result output

#### REQ-OUT-001 — Markdown result

Status: proposed
Statement: When the rvw command writes a review result without `--json`, the rvw command shall write Markdown containing the source description, the summary, and every comment with its author, its target as `path:line` or `path:start-end` with side, the target's quoted code lines, and its body, with the summary and each body written as a block quote.
Basis: Proposed (Q-16). An agent reads Markdown directly as instructions. Quoting the code lines lets it act on a comment without re-reading the snapshot. Revision 2 quotes the summary and bodies, so a body holding a heading, list or fence cannot change the structure of what follows (Q-26), and drops the verdict (Q-31).

#### REQ-OUT-002 — JSON result

Status: proposed
Statement: When the rvw command writes a review result with `--json`, the rvw command shall write one JSON document containing the source kind and arguments, the base and head tree IDs, the summary, and every comment with its author, target, quoted code lines and body.
Basis: Proposed (Q-16). Revision 2 drops the verdict (Q-31).

#### REQ-OUT-006 — Quoted code limit

Status: accepted
Statement: When the rvw command quotes a target's code lines in a review result, the rvw command shall quote at most the first 20 lines, cut each quoted line after 500 bytes at a UTF-8 boundary, and state how many lines and bytes were omitted.
Basis: Proposed (Q-16). This bounds quoted code to about 10 KiB per comment and 40 MiB at the comment limit, and the body limits bound the rest. Agent harnesses truncate long command output, so the skill also writes stdout to a file.

#### REQ-OUT-003 — Comment order

Status: accepted
Statement: When the rvw command writes a review result, the rvw command shall order comments as review comments first, then by changed-file order, then by side with old before new, then by start line, then by creation time.
Basis: Proposed (Q-16). A deterministic order makes the output reproducible.

#### REQ-OUT-004 — Line numbers refer to the snapshot

Status: accepted
Statement: The rvw command shall report every line target's numbers against the snapshot side named by that target.
Basis: Proposed (Q-16). A new-side line matches the current files only if the agent has not changed them since the snapshot.

#### REQ-OUT-005 — Stderr carries everything else

Status: accepted
Statement: The rvw command shall write the chosen source description, the review's ID, progress and diagnostics to stderr only.
Basis: Proposed (Q-16). Stdout is reserved for the result an agent parses.

#### REQ-OUT-007 — Copy as Markdown

Status: proposed
Statement: When the human copies the review as Markdown, the review UI shall save every pending draft change and then put on the clipboard the Markdown review result for the saved draft, leaving stdout and the session unchanged.
Basis: Proposed (Q-20). The human gets a copy for a ticket or chat without a new output mode; the agent's format stays chosen by `--json`. Revision 2 drops the verdict that Copy waited for (Q-31).

#### REQ-OUT-008 — Copy and send

Status: accepted
Statement: When the human chooses Copy and send, the review UI shall save every pending draft change, put the Markdown review result for the saved draft on the clipboard, and only after the clipboard write succeeds finish the review (REQ-SES-004); if the clipboard write fails, the review UI shall not finish and shall show the failure; if saving fails, the review UI shall neither copy nor finish and shall show the save failure.
Basis: Proposed (Q-43). The human who wants a copy and a finished review gets both from one action, and never a finished review without the copy it promised.

### Comments

#### REQ-CMT-001 — Comment targets

Status: accepted
Statement: When the human submits a comment in the review UI, the rvw command shall accept it only if its body is non-empty after trimming whitespace and its target is a review, a changed file with a commentable path, a line that exists in the named side's file content, or a range whose start and end lines both exist in the same side's file content.
Basis: Proposed (Q-16). An old-side target names the old path and a new-side or file target names the new path, or the old path for a deleted file. A line outside the shown hunks is valid; the UI expands context to show it, except in a large file, where only lines inside hunks are valid.

#### REQ-CMT-002 — Comment editing

Status: accepted
Statement: While a session is open, the review UI shall let the human create, edit and delete any comment, whatever its author.
Basis: Proposed. The human curates agent comments (Q-18).

#### REQ-CMT-003 — Agent comment seeding

Status: accepted
Statement: When `rvw` starts with `--seed <file>`, the rvw command shall read at most 16 MiB from that file, or from stdin when the file is `-`, parse it as a seed document and add each comment with author `agent`; a seed document holds at least one of comments, review steps (REQ-CMT-014), diagrams (REQ-CMT-017) and interface changes (REQ-CMT-018).
Basis: Proposed (Q-18). An agent can review first and let the human curate. Revision 14 adds review steps to the seed (Q-61), changing this requirement, which revision 1 accepted; the repository owner accepted that change on 2026-12-10. Revision 16 adds diagrams (Q-63), changing it again; the repository owner accepted that change on 2026-12-10. Revision 17 adds interface changes (Q-64), changing it again; the repository owner accepted that change on 2026-12-10. An explicit flag avoids blocking on an inherited pipe that never closes. The seed document format is defined in [Formats](#formats).

#### REQ-CMT-004 — Invalid seed

Status: accepted
Statement: If the seed exceeds 16 MiB, is malformed, has a comment with an invalid target, would exceed the comment limits, or has review steps REQ-CMT-014 refuses, diagrams REQ-CMT-017 refuses or interface changes REQ-CMT-018 refuses, then the rvw command shall exit with status 1 and a stderr message naming each rejected comment, step, diagram, node, edge or interface change by its position, without serving the review UI.
Basis: Proposed (Q-18). This keeps the current all-or-nothing seed behaviour. Revision 14 adds review steps (Q-61), changing this requirement, which revision 1 accepted; the repository owner accepted that change on 2026-12-10. Revision 16 adds diagrams (Q-63), changing it again; the repository owner accepted that change on 2026-12-10. Revision 17 adds interface changes (Q-64), changing it again; the repository owner accepted that change on 2026-12-10.

#### REQ-CMT-005 — Comment limits

Status: accepted
Statement: If a comment would make the session exceed 4,096 comments, a body exceed 64 KiB, or all bodies together exceed 4 MiB, then the rvw command shall reject that comment and keep existing comments unchanged.
Basis: Proposed. These are the current product's limits, and they bound draft and result size.

#### REQ-CMT-006 — Comment overview

Status: accepted
Statement: When the human opens the Finish screen, the review UI shall list every comment in the result's comment order with its author, target and the first line of its body, offer a filter that shows only `agent` comments, and let the human edit or delete each one without leaving the screen.
Basis: Proposed (Q-20). Revision 2 shows the quoted code and edits in place instead of showing the comment in its file, which closed the dialog (Q-32). Agent and human comments, scattered across files, must be curated as a whole before the agent receives them. Revision 26: the list does not show the quoted code of REQ-OUT-006, which the browser UI showed (Q-75).

#### REQ-CMT-007 — Authorship on edit

Status: accepted
Statement: When the human saves an edit that changes the body of an `agent` comment, the rvw command shall set that comment's author to `human`.
Basis: Proposed (Q-18). The author tells the agent whose words a comment holds (REQ-AGT-001); an edited seed states the human's instruction. Bodies are compared after line endings are normalised to LF ([Formats](#formats)). Seed provenance is not kept in v1.

#### REQ-CMT-008 — Line selection

Status: accepted
Statement: When the human starts a comment, the review UI shall open a comment editor on the line at the cursor or on the selected lines; the human shall select lines of one side with the keyboard, or by dragging from a line number, which keeps the selection on the pressed side and scrolls the diff at its top and bottom edge.
Basis: The repository owner asked for drag-select for multi-line ranges, 2026-11-06 (Q-48). Revision 26 removes the browser UI (Q-75).

#### REQ-CMT-013 — Delete shown comments

Status: accepted
Statement: When the human confirms Delete all in the Finish screen, the rvw command shall delete, in one draft change, every comment the screen lists under its filter at the version it shows, or, if any of them was saved since, delete none and the review UI shall show the comments as stored.
Basis: The repository owner asked for a way to delete all comments after a review copied without finishing was addressed and the refresh carried its comments over, 2026-11-18 (Q-59). The summary, viewed marks and earlier comments are not comments of the draft's list and stay; the Agent filter narrows the delete to `agent` comments.

#### REQ-CMT-014 — Review steps in the seed

Status: accepted
Statement: When the seed has `steps`, the rvw command shall read it as a non-empty ordered list of at most 500 review steps, each with a `title` that is non-empty after trimming spaces, an optional `note`, both valid UTF-8 without control characters and at most 500 bytes, and `files`, a non-empty list of displayed paths each naming a changed file as a file comment's target does (REQ-CMT-001), and refuse the seed (REQ-CMT-004) when a step is malformed or over these limits or a changed file is named more than once across all steps; when no draft is restored, also refuse it when a path names no changed file or a file that cannot take a file comment, or is a renamed file's old path; when a draft is restored (REQ-DRF-003), instead place each path as REQ-SES-016 places a step's file, drop the paths that place nowhere and the steps left with none, and name the dropped paths on stderr.
Basis: Proposed (Q-61). Steps are optional and partial, so an agent need not list every file; "Other changes" keeps every file reachable. All-or-nothing, as for comments. A renamed file's old path is refused with a message naming its new path, because rvw's rename pairing may differ from the agent's. A restored draft means the snapshot may have moved on since the seed was written: a refresh saves the draft under the new snapshot's key (REQ-DRF-006), so restarting with the same seed after a stepped file was renamed or deleted must not exit 1. Its steps are then placed as a refresh places them, with the dropped paths named, as the seed's comments are ignored with a notice.

#### REQ-CMT-015 — Seed validation

Status: accepted
Statement: When `rvw validate --seed <file|-> <source>` starts, where `<source>` is any source form REQ-SRC-001 to REQ-SRC-004 accept, the rvw command shall resolve the snapshot as a review of that source would, validate the seed as REQ-CMT-003, REQ-CMT-004, REQ-CMT-014, REQ-CMT-017 and REQ-CMT-018 do when no draft is restored, and exit with status 0 when the seed is valid, or with status 1 and REQ-CMT-004's stderr message when it is not, without taking the session lock, reading or writing a draft, reading or writing the review ledger, listening on a port, opening a review or writing to stdout.
Basis: Proposed (Q-62). An agent can check a seed while it is still working and fix it before a human is waiting. The fresh-start rules are the strict ones, so a seed that passes is accepted by any start. Leaving out the lock, the draft and the ledger keeps the check read-only and lets it run beside a session on the same snapshot. Validating a seed costs what a start's validation costs (REQ-PERF-001). Revision 16 adds diagrams (Q-63); the repository owner accepted that change on 2026-12-10. Revision 17 adds interface changes (Q-64); the repository owner accepted that change on 2026-12-10.

#### REQ-CMT-016 — Validation with a saved draft

Status: accepted
Statement: If a draft file exists for the snapshot's draft key (REQ-DRF-002) when `rvw validate` runs, then the rvw command shall also write to stderr that a review of this source would restore that draft, ignore the seed's comments, drop step and diagram node paths that name no changed file, and drop interface changes whose ranges do not place or no longer cover removed or added lines, and keep the exit status REQ-CMT-015 gives.
Basis: Proposed (Q-62). The check answers whether the seed is valid, not what a start would do with it; the note tells the agent that its comments would not reach the human. It looks only for the file and does not read it, so a draft that cannot be restored is reported as existing. Revision 16 adds diagram node paths (Q-63); the repository owner accepted that change on 2026-12-10. Revision 17 adds interface changes (Q-64); the repository owner accepted that change on 2026-12-10.

#### REQ-CMT-017 — Diagrams in the seed

Status: accepted
Statement: When the seed has `diagrams`, the rvw command shall read it as a non-empty ordered list of at most 10 diagrams, each with a `title` and an optional `note` as a review step's (REQ-CMT-014), `nodes`, a non-empty list of at most 60 diagram nodes, and `edges`, a list of at most 150 edges; each node with an `id` of 1 to 64 ASCII letters, digits, `-` or `_` that no other node of its diagram has, a `label` that is non-empty after trimming spaces and at most 100 bytes, an optional `note` of at most 500 bytes, both valid UTF-8 without control characters, optional `files`, a list of at most 100 displayed paths naming changed files as a review step's do, none twice in one node, and an optional `change` of `added`, `removed` or `modified`; each edge with `from` and `to` naming two different nodes of its diagram, an optional `label` as a node's and an optional `change` of `added` or `removed`; and refuse the seed (REQ-CMT-004) when a diagram, node or edge is malformed or over these limits, or two edges of a diagram join the same `from` and `to`; node paths are refused, or placed and dropped when a draft is restored, as REQ-CMT-014 says for step paths, and a node left with no file stays.
Basis: Accepted (Q-63). Nodes and edges are data the seed's parser can check position by position, as it checks steps; rvw owns the layout (REQ-NAV-015), so the agent supplies meaning, not geometry. The limits keep a diagram readable at a glance and its layout cheap; a larger change takes several diagrams. A file may be in several nodes, because a diagram is a view of the change, not a partition of it as the steps are. A node keeps its place without files, since its label alone may carry the explanation. Revision 17 adds the change mark (Q-64), changing this requirement, which revision 16 accepted; the repository owner accepted that change on 2026-12-10. An edge has no `modified`, because an edge carries no content of its own to change beyond its label.

#### REQ-CMT-018 — Interface changes in the seed

Status: accepted
Statement: When the seed has `interface`, the rvw command shall read it as a non-empty ordered list of at most 500 interface changes, each with a `name` that is non-empty after trimming spaces, at most 200 bytes, valid UTF-8 without control characters and held by no other entry, an optional `note` as a review step's (REQ-CMT-014), an optional `impact` of `breaking`, `additive` or `compatible`, and at least one of `old` and `new`, each a range with `path`, `start` and `end` on that side, `start` at most `end` and at most 20 lines, naming lines as a range comment's target does (REQ-CMT-001); and refuse the seed (REQ-CMT-004) when an entry is malformed or over these limits, has `impact` `additive` without `new`, has one range holding a line the change does not remove (`old`) or add (`new`), or has two ranges holding no removed or added line between them; when a draft is restored (REQ-DRF-003), instead place each range as REQ-SES-018 does, drop the entries that fail, and name them on stderr.
Basis: Accepted (Q-64). The agent names what changed in the interface and where; rvw checks every range against the snapshot's patch, so Added, Removed and Modified describe quoted lines the human can see, not the agent's word. A one-sided range must be wholly removed or added lines, or context would read as a removal; a two-sided entry needs one changed line, so a signature that only loses a line is accepted. Checking reads the patch of each anchored file once, as seeded line comments already do (REQ-PERF-004). The name, note and impact stay the agent's claims. The limits bound quoting to 500 entries of two 20-line ranges.

#### REQ-CMT-009 — Earlier comments in a file

Status: proposed
Statement: When a changed file is shown, the review UI shall show each of its earlier comments read-only with its author, body and status, a current line or range comment at its placed lines while its side's snapshot lines are shown, an outdated one with its target's lines read from its blob and cut as REQ-OUT-006 states, and any other at the top of the file.
Basis: The repository owner asked to keep comments where they hold and mark the rest outdated, like GitHub, 2026-11-06 (Q-49). Placement follows Git's own diff between the comment's blob and the snapshot's (Earlier comment status), not a text search, so a comment is never placed on the wrong line. Under Since previous view the old side shown is the previously viewed version, so an old-side comment is shown at the top of the file.

#### REQ-CMT-010 — Earlier comments in the Finish screen

Status: accepted
Statement: When the human opens the Finish screen, the review UI shall list the earlier review comments and the earlier comments whose file key is not a changed file, read-only with their author, target, body and status, apart from the draft's comments.
Basis: Proposed (Q-49). These have no file to be shown in; listing them keeps them from vanishing silently.

#### REQ-CMT-011 — Still applies

Status: proposed
Statement: When the human chooses Still applies on an earlier comment that no draft comment was copied from, the rvw command shall add to the draft, subject to REQ-CMT-005, a comment with its body and author, recording the copied earlier comment's ID, targeting its placed lines when it is a current line or range comment and REQ-CMT-001 accepts them, its file when its file key is a changed file with a commentable path, and the review otherwise.
Basis: Proposed (Q-49). Earlier comments last one round: the next round shows only this round's delivered comments, so a point the agent has not addressed is carried by copying it. Recording the origin makes a repeated choice or a resent request add nothing. The ID is opaque: a draft whose copied-from ID names no earlier comment in the ledger, as after another delivery or expiry, restores normally and the ID is ignored (REQ-DRF-005 does not apply).

#### REQ-CMT-012 — Earlier comments outside the result

Status: proposed
Statement: The rvw command shall leave earlier comments out of the draft, apart from the copied-from IDs of REQ-CMT-011, and out of the comment limits and the review result.
Basis: Proposed (Q-49). The agent already received them; the output contract is unchanged. A copy made by Still applies is an ordinary comment.

#### REQ-DRF-001 — Draft persistence

Status: accepted
Statement: When the draft changes, the rvw command shall write the draft atomically to a file under `~/Library/Application Support/rvw/drafts` before acknowledging the change to the review UI.
Basis: Proposed (Q-13). An interruption or crash never loses acknowledged work.

#### REQ-DRF-002 — Draft identity

Status: accepted
Statement: The rvw command shall key each draft by the repository's common Git directory, the worktree path, the source kind, and the snapshot's base and head tree IDs.
Basis: Proposed (Q-13). The same change resumes its draft. Any different content starts a new review.

#### REQ-DRF-003 — Draft resume

Status: proposed
Statement: When a session starts for a snapshot that has a restorable draft, the rvw command shall restore that draft, ignore the seed's comments and say so on stderr; the seed's review steps, diagrams and interface changes apply whether or not a draft is restored, their paths placed as REQ-CMT-014 says and their ranges as REQ-CMT-018 says.
Basis: Proposed (Q-13). The draft already holds the earlier seed as curated by the human; merging would duplicate comments or restore deleted ones. Review steps, diagrams and interface changes are not curated by the human and belong to the session, not the draft (Q-61, Q-63, Q-64).

#### REQ-DRF-004 — Draft lock

Status: accepted
Statement: While a session is running, the rvw command shall hold an exclusive lock on a lock file beside its draft that is never renamed.
Basis: Proposed (Q-13). An atomic rename would replace a locked draft file, so the lock sits on a separate file.

#### REQ-DRF-006 — Draft carried over by a refresh

Status: accepted
Statement: When a refresh serves a new snapshot, the rvw command shall carry every comment over with its ID, author, body and order: a review comment as it is; a file comment to the file with the same path, else to the file with its new or old path, else to the review; a line or range comment to the same lines of the file with the same path on its side when the diff between the two versions of that side leaves them unchanged, else to that file as a file comment, else to the review; it shall keep the summary, the Hide whitespace setting and each viewed mark, with the version it was set on, whose file has the same paths, save the draft under the new key, moving any draft already there aside as REQ-DRF-005 does, delete the replaced draft, and list the comments moved to a wider target in the review UI until the human dismisses the list.
Basis: The repository owner chose that a comment whose lines changed becomes a file comment, or a review comment if its file left the change, keeping body and author, and that the review UI lists the moved comments, 2026-11-07 (Q-57). Nothing the human wrote is lost or silently reattached to different code. The draft already under the new key belonged to an earlier session; restoring it (REQ-DRF-003) would drop this session's work, so it is moved aside. Revision 26 keeps the mark of a file that changed, as an outdated mark, so the file shows what changed since the human viewed it; a mark whose version comes back is set again (Q-74).

#### REQ-DRF-005 — Unrestorable draft

Status: proposed
Statement: When a session starts for a snapshot whose draft is unreadable, of another format version, or holds a comment, summary, viewed mark or limit that is invalid for the snapshot, the rvw command shall move the draft aside under a name that does not match any snapshot's key, name its new path and the reason on stderr, start as if no draft existed, and delete the moved file once it is 30 days old.
Basis: Proposed (Q-25). Failing every start would strand the human on that snapshot until they find and delete the file; silently discarding it would lose their work. Moving it aside keeps the work recoverable by hand and lets the review continue. A Git or file system error while restoring is not a property of the draft and still fails the start.

### Review rounds

#### REQ-RND-001 — Review ledger identity

Status: proposed
Statement: The rvw command shall keep one review ledger per repository common Git directory and worktree path, in a file under `~/Library/Application Support/rvw/ledgers`.
Basis: The repository owner asked to hide what was already reviewed and show what changed since, mainly for `rvw branch --uncommitted`, 2026-11-06 (Q-49). Every agent edit makes a new snapshot and so a new draft (REQ-DRF-002); the ledger is what carries over. It is not keyed by source kind or snapshot: blob IDs make a reviewed version comparable across sources.

#### REQ-RND-002 — Recording a round

Status: proposed
Statement: When the review result has been written to stdout, the rvw command shall record in the review ledger before exiting the file version of each changed file whose viewed mark is set as its file key's reviewed version, the result's comments as the earlier comments in place of the ledger's, and the draft's Hide whitespace setting.
Basis: The repository owner chose "files marked viewed" as what counts as reviewed, 2026-11-06 (Q-49). Recording only a delivered result means a cancelled, interrupted, closed or undelivered review records nothing, and a mark cleared before Finish does not count. A file whose mark is clear or outdated keeps its earlier reviewed version, so the next round compares against what the human last delivered as viewed (Q-74). Copy and send delivers through the same finish (REQ-OUT-008).

#### REQ-RND-003 — Ledger lock and merge

Status: proposed
Statement: While the rvw command reads or writes a review ledger, the rvw command shall hold an exclusive lock on a lock file beside the ledger that is never renamed, taken within 2 seconds or not at all, and write the ledger atomically after applying its changes to the content read under that lock.
Basis: Proposed (Q-49). Sessions for different snapshots of one worktree can run at once, so each write merges into the latest content instead of overwriting it; per file key, the later delivery wins. The lock is held only for one read or one write, never for a session.

#### REQ-RND-004 — Ledger bounds

Status: proposed
Statement: When the rvw command reads or writes a review ledger, the rvw command shall drop the reviewed versions and earlier comments delivered more than 30 days before the time of the read or write, then keep only the reviewed versions of the 256 most recently delivered snapshots and, of those, at most the 20,000 most recently delivered.
Basis: Proposed (Q-49). The 256 snapshots bound the retention refs; 20,000 reviewed versions bound the ledger to a few MiB. Earlier comments are already bounded by REQ-CMT-005. Only reviewed versions and earlier comments expire: the Hide whitespace setting and the last review time name no snapshot (REQ-DIFF-012 takes the setting from the last recorded round with no age limit). A write that would make the ledger larger than 64 MiB, which a read rejects, fails the recording and leaves the ledger as it was.

#### REQ-RND-005 — Retention refs

Status: proposed
Statement: When the rvw command records a round, the rvw command shall under the ledger lock first point the delivered snapshot's retention ref at a new commit dated at the delivery time, then write the ledger, and only after that write succeeds delete each ref under `refs/rvw/<worktree ID>/` that the ledger no longer names and each ref under `refs/rvw/` whose commit is more than 30 days old, without running Git hooks, signing a commit or writing a reflog.
Basis: The repository owner chose an untracked ref over keeping refs unchanged, 2026-11-06 ("if is not tracked seems the cleanest?") (Q-49). An uncommitted snapshot's blobs are unreachable and `git gc` may prune them (Q-07); the Since view and earlier comment statuses need them. Executed observation on Apple Git 2.54: `update-ref` ran a `reference-transaction` hook unless `-c core.hooksPath=/dev/null` was given, and `commit-tree --no-gpg-sign` succeeded with `commit.gpgSign=true` and a failing `gpg.program`. A new commit per delivery keeps the ref's age equal to the newest delivery the ledger records for that snapshot. The commit's author and committer names, emails and dates are set explicitly in `commit-tree`'s environment (`rvw <rvw@localhost>`, the ledger's clock), so neither user identity nor inherited `GIT_*_DATE` variables apply, and `-c core.logAllRefUpdates=false` keeps `always` from writing a reflog. The order keeps every ref the ledger on disk names: a crash after the ref write leaves an extra ref that the next recording deletes. A ledger as read names no snapshot delivered more than 30 days ago (REQ-RND-004), so a ref older than that is named by no ledger and the age rule also removes the refs of a removed worktree. Each ref write and delete names the commit it expects the ref to hold, so a session of another worktree that re-dated a ref after the listing keeps it, and restoring a ref after a failed ledger write returns it to the commit it held rather than one recomputed from the ledger, whose newest naming delivery can be older than the ref's.

#### REQ-RND-006 — Ledger failure

Status: proposed
Statement: If locking, reading or writing the review ledger, or writing or deleting a retention ref, fails, then the rvw command shall write the failure to stderr, keep the session's outcome and exit status, continue as if the ledger were empty when the failure happens at session start, and leave the ledger and every retention ref unchanged when a lock, read, ref write or ledger write for recording a round fails.
Basis: Proposed (Q-49). The ledger serves the human's next round; it must never cost the agent a delivered review or block a start. Recording over a ledger it could not read would erase other sessions' reviewed versions and delete their refs.

#### REQ-RND-007 — Invalid ledger

Status: proposed
Statement: If a session starts with a review ledger that is unreadable, of another format version or invalid, then the rvw command shall move it aside under a name no worktree's ledger uses, name its new path and the reason on stderr, continue as if the ledger were empty, and delete the moved file once it is 30 days old.
Basis: Proposed (Q-49), following unrestorable drafts (REQ-DRF-005).

#### REQ-RND-008 — Round states

Status: accepted
Statement: When a session starts or a refresh serves a new snapshot, the rvw command shall give each changed file its round state from the review ledger, the draft's outdated marks and the changed-file list, without reading file contents, and keep it until the next new snapshot.
Basis: Proposed (Q-49). The changed-file list already carries every file's modes and blob IDs, so the comparison costs no Git work (REQ-PERF-004). Revision 26 adds the outdated marks and fixes the states per snapshot, so marking a file viewed changes no shown diff (Q-74).

#### REQ-RND-009 — Pre-set viewed marks

Status: proposed
Statement: When a session starts without a restorable draft, the rvw command shall set in the new draft the viewed mark of each reviewed-unchanged file, with its reviewed version's whitespace flag.
Basis: Proposed (Q-49). GitHub's "Viewed" semantics: a mark stays until the file changes. Finishing again records the file again, which renews it within REQ-RND-004's 30 days.

#### REQ-RND-010 — Since previous view

Status: accepted
Statement: While at least one changed file is changed since previous view, the review UI shall offer a choice between All changes and Since previous view, starting at Since previous view, under which each such file that has an interdiff is shown as its interdiff, with context expansion as REQ-DIFF-004 states, its old-side draft comments at the top of the file, and only its new-side lines that REQ-CMT-001 accepts as targets offering a comment.
Basis: The repository owner asked to see what changed since the last review as a subset, through a toggle or dropdown, 2026-11-06 (Q-49). The interdiff's new side is the snapshot's new side, so its comments are ordinary snapshot targets (REQ-OUT-004); its old side is the previously viewed version, which is not in the snapshot. Other files, including a file deleted since the review or added since a review of its deletion, show their snapshot hunks under either choice; a file changed since previous view whose versions are binary, large or of different kinds does so with a note that its changes since the previous view cannot be shown as lines. The choice is transient UI state, not part of the draft. Revision 26 compares with the previously viewed version, not the reviewed version alone, and names the choice after it (Q-74).

#### REQ-RND-011 — Round labels

Status: accepted
Statement: The review UI shall label each file changed since previous view, each base-changed file and each file reviewed with whitespace hidden as such in the file tree and in its diff header.
Basis: Proposed (Q-49). After a rebase onto a moved base, an interdiff can include upstream edits; the base-changed label says so.

#### REQ-RND-012 — Previously viewed version unavailable

Status: accepted
Statement: If the previously viewed version's new-side blob of a file changed since previous view is missing from the local object database, then the review UI shall show that file's snapshot hunks under Since previous view and state that the previously viewed version is unavailable.
Basis: Proposed (Q-49). A retention ref can fail to be written (REQ-RND-006) or be deleted by hand, and `git gc` then prunes the blob. No ref keeps the version of an outdated mark; Git prunes an unreachable object only after two weeks by default, and the review falls back to the whole diff (Q-74).

#### REQ-RND-013 — Changes since previous view in All changes

Status: accepted
Statement: While All changes is chosen, the review UI shall mark each new-side line of a shown file changed since previous view that the file's interdiff reports as added.
Basis: Proposed (Q-49), after lgtm's mark: the full diff stays, and the lines new since the review stand out. A failed computation marks no lines.

#### REQ-RND-014 — Old-side navigation under Since previous view

Status: accepted
Statement: While Since previous view is chosen, when a navigation targets an old-side line or old-side comment of a file shown as its interdiff, the review UI shall switch to All changes and then show the target.
Basis: Proposed (Q-49). The interdiff's old side is the previously viewed version, so the snapshot's old-side lines are not in it; next and previous comment, the Finish screen, the search palette and content search can all target them.

### Diff presentation

#### REQ-DIFF-001 — Git patch is the diff

Status: proposed
Statement: The review UI shall present each shown diff's hunks exactly as `git` reports them: the snapshot diff command's for a changed file, and `git diff-pairs` for an interdiff (REQ-RND-010), less the whitespace-only hunks hidden under REQ-DIFF-011.
Basis: Proposed (Q-06). Git is the reference users compare against, so there is no second diff engine. Revision 1 accepted this for the snapshot diff only; revision 3 adds the interdiff and hidden whitespace-only hunks (Q-49). A `-w` patch is never shown: its context lines carry new-side text on both sides, so old-side line text and quoted code would disagree with the snapshot.

#### REQ-DIFF-002 — Unified and split views

Status: accepted
Statement: When the human toggles the diff view, the review UI shall switch between a unified view and a side-by-side split view while keeping the same file and the nearest line in view.
Basis: Proposed (Q-04).

#### REQ-DIFF-003 — Word-level changes

Status: accepted
Statement: Where a hunk pairs deleted and added lines that are each at most 1,000 characters long, the review UI shall highlight the changed words within each pair.
Basis: Proposed (Q-11). The length cap bounds per-line work.

#### REQ-DIFF-004 — Context expansion

Status: proposed
Statement: When the human expands the context of a file that is not a large file, the review UI shall show additional unchanged lines from the snapshot's file contents between or around hunks, or from anywhere in a text file with no hunks, such as a pure rename.
Basis: Proposed (Q-11). Revision 2 adds a text file with no hunks, whose whole content is context.

#### REQ-DIFF-005 — Non-text changes

Status: accepted
Statement: When a changed file is binary, a submodule, or changes only its mode, the review UI shall show its status, paths and modes without a line diff.
Basis: Proposed.

#### REQ-DIFF-006 — Large files

Status: accepted
Statement: When a large file is selected, the review UI shall show its hunks without syntax highlighting or context expansion, and state that the file is large.
Basis: Proposed (Q-12).

#### REQ-DIFF-008 — Missing objects

Status: accepted
Statement: If a changed file's blob is missing from the local object database, then the review UI shall show that file as unavailable without a line diff.
Basis: Proposed (Q-06). Partial clones may lack blobs, and INV-PLAT-005 forbids fetching them.

#### REQ-DIFF-009 — Renames without local blobs

Status: accepted
Statement: If any blob of the snapshot's changed files is missing from the local object database, then the rvw command shall build the changed-file list without rename detection and report in the review UI that renames were not detected.
Basis: Proposed (Q-06). Executed observation by the critic review on Apple Git 2.54: in a blobless clone with `GIT_NO_LAZY_FETCH=1`, `diff-tree -M --raw` failed with exit 128, while the same command without `-M` succeeded. Missing blobs are found with `git cat-file --batch-check` over the raw list.

#### REQ-DIFF-007 — Viewed marks

Status: accepted
Statement: When the human marks a file as viewed, the review UI shall show the mark in the file tree and the diff header until the human clears it or a refresh serves another version of the file; clearing it shall delete the mark, and nothing in the review UI shall clear an outdated mark except setting it again.
Basis: Proposed. The mark is part of the draft (REQ-DRF-001). Revision 26 adds outdated marks (Q-74).

#### REQ-DIFF-010 — Stable view

Status: proposed
Statement: When the diff's rows change while a file stays shown, such as a comment deleted, an editor saved into its comment, a draft moved or context shown, the review UI shall keep the topmost row in view that is still shown at the same place on screen, unless the change itself reveals a row the human asked for: an opened comment editor, a toggled view (REQ-DIFF-002) or a revealed line; when another file is shown, it shall show that file from its first row, unless the navigation targets a line or a comment in it, which is then revealed; and when the open comment editor has the focus, a re-render the human did not start in that editor shall leave its focus, text, caret and selection unchanged.
Basis: The repository owner asked to fix the scroll jump, 2026-11-06 (Q-48). A shifting view loses the human's place, and an editor losing focus sends the next keys to the shortcuts.

#### REQ-DIFF-011 — Hide whitespace

Status: proposed
Statement: While whitespace is hidden, the review UI shall show, in place of each whitespace-only hunk of a shown diff whose lines carry no comment or earlier comment, one row saying that a whitespace-only change is hidden, which shows the hunk when the human activates it or a navigation targets one of its lines.
Basis: The repository owner asked to hide whitespace changes, 2026-11-06 (Q-49). Executed observation on Apple Git 2.54: `git diff-pairs -w -p` drops whitespace-only line changes, and lines moved across line breaks are not whitespace-only. Hiding whole hunks of the normal patch keeps every shown line's text and number equal to the snapshot (REQ-DIFF-001). A hunk mixing whitespace and other changes is shown whole.

#### REQ-DIFF-012 — Hide whitespace setting

Status: proposed
Statement: The review UI shall offer a Hide whitespace setting, kept in the draft, which a new draft takes from the review ledger's last recorded round, or off when there is none.
Basis: Proposed (Q-49). The human who hides whitespace in one round usually wants it hidden in the next.

#### REQ-DIFF-013 — Line wrapping

Status: accepted
Statement: The review UI shall offer a Wrap lines setting which, while on, wraps each shown line's code text within its column in the unified and split views, shows its line number and change mark on its first visual line only, and keeps the same file and the nearest line in view when it is toggled.
Basis: The repository owner asked for wrapping after comparing rvw with diffshub, 2026-11-06 (Q-51). Q-11 deferred wrapping until rows could be measured; the virtual list has measured rows since the comments of the Finish screen needed them. The setting is a presentation choice, like the diff view, and not part of the draft. The browser UI that kept the setting is gone (Q-75); the terminal UI starts each time with wrapping off.

#### REQ-DIFF-014 — Hidden characters

Status: accepted
Statement: Wherever the review UI displays text from the snapshot, a comment or a seed, other than in a text field, the review UI shall show each hidden character as its code point in the form `<U+202E>`, where a hidden character is a Unicode default-ignorable code point, a bidirectional control, a line or paragraph separator, an interlinear annotation character or a control character other than tab and line feed; it shall leave unmarked a carriage return that ends a line, a variation selector directly after a visible character outside ASCII, and a joiner directly after such a character or after that character's variation selector. In the diff, it shall also underline each line of code that holds a hidden character. The review result, search and comment targets shall use the original text.
Basis: Accepted in revision 22 (Q-70). A bidirectional control can make code read differently from what the compiler sees, and a zero-width character can make two different names look equal. The human approves what the review UI shows. Emoji and several scripts need joiners and variation selectors, but never a run of them, which could carry hidden data.

### File navigation

#### REQ-NAV-001 — File tree

Status: accepted
Statement: The review UI shall show every changed file in a tree with single-child directories collapsed into one row, or in Agent order (REQ-NAV-011), each file showing its status, viewed mark, comment count and, once computed, its line counts.
Basis: Proposed (Q-04). Revision 14 adds Agent order (Q-61), changing this requirement, which revision 1 accepted; the repository owner accepted that change on 2026-12-10.

#### REQ-NAV-002 — File filter

Status: accepted
Statement: When the human types in the file filter, the review UI shall show only changed files whose path contains the filter text, ignoring case.
Basis: Proposed (Q-04).

#### REQ-NAV-003 — Keyboard operation

Status: proposed
Statement: The review UI shall support moving to the next and previous file, next and previous hunk, next and previous comment, starting a comment on the current line, toggling the viewed mark, toggling the diff view, focusing the file filter, opening the search palette and finishing the review from the keyboard.
Basis: Proposed (Q-04). Opening the search palette is proposed in revision 2 (Q-47). The key list is in [the README](../README.md#in-the-terminal).

#### REQ-NAV-004 — Vendored directories

Status: proposed
Statement: The review UI shall show each vendored directory as its own tree row marked vendored with the number of files below it, collapsed until the human expands it, and expanded whenever the file filter changes to non-empty text until the human collapses it; it shall show no line counts for vendored files, in place of REQ-NAV-001's line counts, and leave them out of the line-count totals; moving to the next or previous file shall skip files in a collapsed vendored directory, and selecting such a file by any other means shall expand its directories.
Basis: The repository owner asked that `vendor/` and `node_modules/` not dominate the review and chose "collapse, skip counts", 2026-11-05 (Q-23). Vendored files stay in the file list, the comment targets and the review result.

#### REQ-NAV-005 — Generated Go files

Status: proposed
Statement: The review UI shall show the generated Go files outside the reviewed-unchanged row directly in each directory under one tree row in that directory, marked generated with their number, collapsed until the human expands it, and expanded whenever the file filter changes to non-empty text until the human collapses it, with no line counts for generated Go files, in place of REQ-NAV-001's line counts, and none in the line-count totals, and skip files in a collapsed generated row when moving to the next or previous file, and expand that row when such a file is selected by any other means.
Basis: The repository owner asked that well-formed generated Go files be hidden like vendored ones and chose "group per directory", 2026-11-05 (Q-24). Revision 3 leaves files in the reviewed-unchanged row (REQ-NAV-008) out of the generated rows and rewrites the statement as one obligation. Generated files stay in the file list, the comment targets and the review result. Finding them reads changed files' content, so, like line counts under REQ-PERF-004, it runs after the UI is served: rows may regroup after the first paint, a file the human selected or interacted with stays shown, a generated file shown only because it was first, and not yet interacted with, is replaced by the first file outside a collapsed group (if any), and until then generated files have no line counts. If they cannot be found, no file is grouped, every file that is not vendored gets line counts, and the UI says generated files are not grouped.

#### REQ-NAV-006 — Search palette

Status: accepted
Statement: When the human presses Ctrl+K outside a comment editor or text field, the review UI shall open a search palette, which lists changed files regardless of the file filter, in which: empty input lists the first 50 changed files in shown order; other text lists up to 50 changed files whose path, or old path of a rename, fuzzy-matches it, best first; `<path>:<n>`, with n a positive decimal without leading zeros, opens the best-matching file at line n of its new side, or of its old side for a deleted file, so a path ending in `:<digits>` is read as a line; `:<n>` goes to line n of the shown file without reloading it; a line between hunks is shown by expanding context, and a line that cannot be shown opens the file with a notice saying so; choosing a result first leaves the open comment editor as any other navigation does (Q-46), and goes nowhere if that is refused; and Enter while results for a newer query are pending is ignored.
Basis: The repository owner asked for a search palette for files, lines and text, 2026-11-05/06 (Q-47). Its query and results are transient UI state, not part of the draft.

#### REQ-NAV-007 — Content search

Status: proposed
Statement: When the palette's input starts with `#`, the review UI shall search the rest as text in each changed file's shown version, as stored in the snapshot (the new version, or the old version of a deleted file), and list the matching lines, one per line, in changed-file order then line order; the text must be valid UTF-8 of at least 3 characters and at most 256 bytes, with no NUL, CR or line feed, and the rvw command shall refuse other text; the match is a fixed string, ignoring ASCII case unless the text holds an ASCII uppercase letter; binary sides, symlink sides, regular files that change only their mode, missing blobs, submodules and sides over 1 MiB are not searched; the search keeps at most 500 lines and stops after 2 seconds or 16 MiB of `git grep` output, and when it stops early the UI says some files may not be listed, the kept matches being those found first (changed files with a new side in order, then deleted files in order); choosing a line shows it as in REQ-NAV-006.
Basis: The repository owner asked for text search in the palette, 2026-11-05/06 (Q-47). The bounds keep one search within one file slot's work; ASCII-only case folding gives `git` and rvw one rule in every locale.

#### REQ-NAV-008 — Reviewed-unchanged row

Status: proposed
Statement: The review UI shall show the reviewed-unchanged files that are not vendored and had no comment or earlier comment when the session started under one tree row after every other row except the whitespace-only row, marked reviewed unchanged with their number and holding their directories, collapsed, expanded and skipped as REQ-NAV-005 states for a generated row.
Basis: The repository owner asked to hide what was already reviewed and has not changed, 2026-11-06 (Q-49). The files stay in the file list, the comment targets and the review result, as vendored and generated files do. A file that carries a comment stays in view, because the comment may still need its context. Membership is fixed at start apart from whitespace being shown or hidden (round state definition), so the tree does not move under the human as comments are added.

#### REQ-NAV-009 — Whitespace-only row

Status: proposed
Statement: While whitespace is hidden, the review UI shall show the whitespace-only files that are not vendored, generated or in the reviewed-unchanged row and had no comment or earlier comment when the session started under one tree row after the reviewed-unchanged row, marked whitespace only with their number and holding their directories, collapsed, expanded, skipped and regrouped as REQ-NAV-005 states for a generated row.
Basis: Proposed (Q-49). Finding whitespace-only files runs one `git diff-pairs -w --numstat` over the candidate files (differing text blobs always count a changed line without `-w`), so, like generated files, it runs after the UI is served. If they cannot be found, no file is grouped and the UI says whitespace-only files are not grouped. Executed observation on Apple Git 2.54: a whitespace-only rename and a mode-only change both report no lines under `-w`, which is why renames and unequal modes are excluded by definition.

#### REQ-NAV-010 — Viewed marks on rows that hold files

Status: proposed
Statement: When the human toggles the viewed mark of a directory row or of a vendored, generated, reviewed-unchanged, whitespace-only or review step row, the review UI shall set the viewed mark of every changed file the tree shows below it if any of them is clear, or otherwise clear all of them, in one draft change, and show the row as viewed while every file it shows below it is viewed.
Basis: The repository owner asked for an easier way to mark files reviewed, "perhaps per directory", 2026-11-06 (Q-49). One draft change keeps a thousand marks to one atomic write (REQ-DRF-001). Under a filter only the files shown are marked, so no file is marked reviewed unseen. The marks record the current Hide whitespace setting. Revision 14 adds review step rows (Q-61).

#### REQ-NAV-011 — Agent order

Status: accepted
Statement: While the session has review steps, the review UI shall be able to show the changed files in Agent order, labelled as chosen by the agent, with each step as a row bearing its title, its note, and the files it shows in the step's order, each by its full displayed path with the facts REQ-NAV-001 lists; a step shows only the files it names that the tree shows outside a vendored, generated, reviewed-unchanged or whitespace-only row, those files staying in such rows under "Other changes"; a step that shows no file is not shown; step rows do not collapse; and under a file filter a step shows its matching files and is not shown when none match.
Basis: Proposed (Q-61). Vendored and reviewed-unchanged files are hidden by the owner's decisions (Q-23, Q-49), and the agent cannot know round state, so rvw's grouping wins over a step. Generated and whitespace-only marks arrive after the UI is served (REQ-NAV-005, REQ-NAV-009), so a named file may leave its step then, as files regroup in the tree. Titles and notes are set as text; "Other changes" is told apart from an agent's step by its mark, not its title.

#### REQ-NAV-012 — Order choice

Status: accepted
Statement: While the session has review steps, the review UI shall open in Agent order, let the human switch between Agent order and the tree, and keep the choice across refreshes until the terminal UI closes.
Basis: Proposed (Q-61). Losing the choice at a refresh would undo the human's switch to the tree, the main check on an order that steers attention. Revision 26 removes the browser UI (Q-75).

#### REQ-NAV-013 — Navigation follows the shown order

Status: accepted
Statement: Wherever the review UI lists or moves through changed files in tree order, namely the first file shown, moving to the next or previous file, to the next unviewed file or to the next or previous comment in another file, and the search palette's empty list and ties, it shall use the shown order; the Finish screen and content search keep the result order (REQ-OUT-003).
Basis: Proposed (Q-61). One order per review UI, so the keys move through files as the list shows them.

#### REQ-NAV-014 — Diagram view

Status: accepted
Statement: While the session has diagrams, the review UI shall offer a Diagrams view (REQ-NAV-020), labelled as drawn by the agent, open on the first diagram, show a selected diagram with its title and note, and let the human reach each diagram and return to the file last shown from the keyboard.
Basis: Accepted (Q-63, Q-67). A diagram is the change's overview, so the review opens on it. The agent's mark tells the human that the picture is the agent's account of the change, not a fact rvw checked. Revision 26 removes the browser UI (Q-75).

#### REQ-NAV-015 — Diagram drawing

Status: accepted
Statement: The review UI shall draw each diagram from its nodes and edges alone, from left to right where its panel is wide enough and downward or scrolling otherwise, beside a list of its nodes: each node with files showing their count, each edge drawn from its `from` node to its `to` node with an arrowhead and its label, an edge that closes a cycle drawn, and the selected node's note shown; seed text is never read as terminal control sequences or as markup.
Basis: Accepted (Q-63, Q-72). rvw, not the agent, owns the layout, so diagrams look alike and a seed cannot misplace a box. REQ-CMT-017's limits bound the drawing work. Revision 26 removes the browser UI (Q-75).

#### REQ-NAV-016 — Diagram nodes open files

Status: accepted
Statement: When the human activates a diagram node that names one changed file, the review UI shall show that file; when it names several, it shall list them by full displayed path in shown order, each showing its file when activated; a node that names no file does nothing when activated.
Basis: Accepted (Q-63). The diagram is a map into the review, not a picture beside it; listing a multi-file node's files avoids guessing which one the human meant.

#### REQ-NAV-017 — Interface changes view

Status: accepted
Statement: While the session has interface changes, the review UI shall offer an Interface changes view (REQ-NAV-020), labelled as the agent's list, with one row per interface change by name and status in seed order; it shall show for the selected one its name, its status as a word, each range's lines quoted from the snapshot with the patch's removed and added marks, and its impact and note labelled as the agent's; it shall state the number of entries and how many are breaking, labelled as the agent's; and it shall let the human open the file at each range. A row's quotes are read only when the row is shown.
Basis: Accepted (Q-64, Q-67). One list answers what changed for the code's callers before the human reads the files. Counts and quotes come from the snapshot and carry no agent label; the name, note, impact and the list's completeness are the agent's claims and say so. Status is a word and a line mark, never colour alone. Revision 26 removes the browser UI (Q-75).

**Proposed revision 21 amendment.** Keep the seed order and claims in Agent, including during analysis or failure.
Count each entry once. Retain the initial landing view. Name agent-authored diagrams, steps and
notes as such. Neither reading a finding nor navigating its evidence marks a file viewed, resolves
comments or changes the delivered review.

#### REQ-NAV-018 — Diagram change marks

Status: accepted
Statement: When a diagram node or edge has a `change`, the review UI shall draw it in that change's style, give a changed node a sign besides its colour, and show under the diagram a legend of the styles that diagram uses.
Basis: Accepted (Q-64). A diagram of a change reads faster when its new and removed parts stand out. A node is a concept, not a file, so the mark is the agent's claim; the node's files and their statuses remain the facts rvw shows. Revision 26 removes the browser UI (Q-75).

#### REQ-NAV-020 — Views

Status: accepted
Statement: While the session has diagrams or interface changes, the review UI shall offer the views Diagrams, Interface changes and Files, name the shown one and the key of each, and show one at a time; choosing Diagrams shows the diagram shown last, Interface changes its view, and Files the file shown last, or the first file when none was.
Basis: Accepted (Q-67). One view at a time gives each list the full height. Revision 26 removes the browser UI (Q-75).

**Revision 24 amendment.** Packages (REQ-PKG-004) is a fourth view, between Interface changes and Files, and the
views are also offered while that view is. The view the session opens on does not change.

#### REQ-NAV-019 — Derived rows in the Interface changes view

Status: accepted
Statement: While the session has eligible packages (REQ-API-001), the Interface changes view (REQ-NAV-017) shall list each derived change as one row showing its impact and Go's description labelled as rvw's, with the agent entries whose range overlaps one of its ranges on the same file and side; mark a derived row with no such entry as not in the agent's list, and an agent entry that claims an impact as disagreeing when exactly one of that impact and the derived one is `breaking`; list each agent entry that overlaps no derived change as REQ-NAV-017 does; count statuses over derived rows plus those agent entries; show while derivation runs that it is running; and name each package not derived with its reason.
Basis: Accepted (Q-65). The entry's presence follows the changed-file list, so it does not appear partway through the session. An agent entry may name a flag or a route that no Go object matches, so unmatched entries stay; joining by name would hide them. Go's compatibility rules tell a breaking change from one that is not and nothing finer, so the agent's `additive` and `compatible` both agree with a derived `additive`.

**Proposed revision 21 amendment.** Replace the join and counts. All lists symbols by package and name, then
package diagnostics, then unattached entries in seed order. Breaking includes every breaking symbol
and diagnostic. Count symbols, diagnostics and agent entries separately. Filter the index and
details together by package or impact with stable rail totals, previous and next breaking navigation
and unchecked work above every filter. Show overlapping agent range with match count, no overlapping
range or declaration outside changed files. Match only intersecting lines in the same changed file
and side of the affected declaration. Different impact requires an explicit claim and exactly one
breaking assessment. Infer no omission or agreement. Use generation, kind and original index for
paged details, associations and lazy quotes. Keep focus on publication. Offer source jumps at
available ranges, location text otherwise, disclose quote cuts and restore filter, focus and scroll
on return. Discard stale deliveries. Offer manual retry of a failed read.

#### REQ-NAV-022 — Terminal UI

Status: accepted
Statement: The review UI shall offer everything it offers by the keys in [the README](../README.md#in-the-terminal), show each comment saved in another terminal UI within 5 seconds, and tell every state apart without colour.
Basis: Repository owner, 2026-12-22 (Q-72). Revision 26 removes the browser UI (Q-75).

#### REQ-NAV-021 — Changed symbols

Status: proposed (revision 21)
Statement: Offer Changed symbols for regular non-vendored Go text in All, including tests, commands
and build-constrained files. In Since offer Show all first. Distinguish header, body and attached
documentation byte changes, including formatting, independently of build selection. Pair by package
and name or receiver base and method within this Git file pair. Keep shared initialisers grouped and
ambiguous edits unpaired. Subtract identical copies of ambiguous declarations in the same package
by count before reporting unmatched locations. Offer physical signature and first changed body locations and return
to the list. Reject partial syntax or unsupported pairs with a reason. Preserve real single-sided
files. Never infer compatibility, coverage or test status.
Basis: Proposed (Q-69). This uses the existing file read and adds no repository search.

**Revision 27 amendment, accepted.** Offer Changed symbols for Go, Rust, TypeScript and TSX files, from the declarations that
`gopls`, `rust-analyzer` or `tsc` 7 or later on the user's `PATH` reports for each side's text. For Go this replaces the parts, the
pairing, the grouping of shared initialisers and the refusal of partial syntax in the statement above. List members of modules, namespaces,
classes, interfaces, traits and impl blocks on their own. Say that a declaration changed, not which part. Source with syntax
errors is not refused: list what the language server reports. Pair by name; when a name is not unique, pair by name and by
the lines that introduce the declaration and those around it. Files of a rename pair only when one server reads both. When the
server is missing, fails or does not answer within 10 seconds, give the reason and, if it is missing or too old, name the
program that rvw expects on `PATH`. rvw never installs one. The window says that imports and other top-level lines are not listed.
Basis: Accepted (Q-79).

#### REQ-NAV-023 — Definitions

Status: accepted
Statement: When the human asks for the definitions of a line of a Go, Rust, TypeScript or TSX file in the diff, the review UI shall show what the language server of INV-PLAT-006 says of the names in that line's code, leaving out keywords, strings, comments, numbers and the blank name `_`. When the line has several names, it lists them first. For one name it shows, in a window over the diff, the file of the definition as it is in the reviewed version, or in the old version for a removed line, scrolled to the definition, which it marks. The human can go from there to the implementations and through them, can open a place in the diff when its file is one of the changed files, and returns to the same line of the diff on closing. A place outside the reviewed version's files is not opened: the window gives the server's text about the name instead. The answer is about the reviewed text, not the worktree's: rvw sends the server the text of each file of that server's languages that differs between the two, JavaScript among TypeScript's, and an empty text for one that only the worktree has. When there is no answer, the window gives the reason. When rust-analyzer reports that it could not load the whole project, the window says that the implementations may be incomplete; the other servers do not report it.
Basis: Accepted (Q-80).

### Syntax highlighting

#### REQ-HL-001 — Highlighted languages

Status: accepted
Statement: When a file that is not a large file and is Go, Go template, JavaScript or JSX, TypeScript or TSX, shell, Makefile, Markdown, Rust, Terraform/HCL, JSON (with comments), YAML, TOML, Python, Dockerfile, CSS or SQL source is shown, the review UI shall show syntax highlighting computed from the whole of each side's file content; in Markdown, a fenced code block naming one of these languages is highlighted as that language, and YAML front matter is highlighted as YAML. A line's highlighting has at most 500 spans; the rest of a line past that is shown unhighlighted.
Basis: The repository owner chose Go, TypeScript, shell and Makefile, 2026-11-05 (Q-19), which revision 1 accepted; revision 5, which the owner accepted on 2026-11-07, adds Go templates, JavaScript and JSX, TSX, Markdown, Rust and Terraform/HCL (Q-52). Revision 6, which the owner accepted on 2026-11-07, adds JSON, YAML and TOML (Q-53). Revision 7, which the owner accepted on 2026-11-07, adds Python and Dockerfile (Q-54). Revision 8, which the owner accepted on 2026-11-07, adds CSS and SQL (Q-55). Revision 9, which the owner accepted on 2026-11-07, adds Markdown front matter and the 500-span bound per line (Q-56). The bound keeps a minified line's reply and rendering work fixed. Tokenizing whole files keeps multi-line strings and comments correct. The project-owned scanners run in time linear in the file's size, so the 2 s budget holds at the large-file limit.

#### REQ-HL-002 — Highlighting never blocks review

Status: accepted
Statement: If highlighting a file fails or is unavailable for its language, then the review UI shall show the file without syntax highlighting.
Basis: Proposed (Q-19).

### Interface derivation

#### REQ-API-001 — Packages eligible for derivation

Status: accepted
Statement: After the review UI is served, the rvw command shall derive interface changes for each Go package directory that holds a changed file whose old or new path ends in `.go` and not `_test.go`, that is not in a vendored directory (REQ-NAV-004), and whose package is not `main` on a side where it exists.
Basis: Accepted (Q-65); the old path, accepted in revision 20 (Q-68). Type information can change through a file the change does not touch only via a changed package, so the changed packages are the ones to compare. Test files and `main` packages export nothing another package imports. A file moved or renamed out of a package changes the package it left, which its displayed path does not name.

**Proposed revision 21 amendment.** Use one sorted set of directories for scheduling, analysis and timeouts,
from each exact non-test Go path on either side of non-vendored changes. No manifest-only selection.
After the first session response write attempt, determine package kind. A changed refresh queues
the replacement immediately once that attempt has happened. A confirmed command excludes
the pair. Compare successfully loaded libraries by unique import path across candidate directories,
including moves. Duplicate identities leave all involved directories unchecked. Compare against
an empty package only on proven absence of that identity, including an established path change.
Suppress unmatched findings where an unresolved candidate could supply the other side. A failed
load with a known import path blocks only that identity. A directory reused for a different
library can still supply one side of a comparison.

#### REQ-API-002 — Trees to type-check

Status: accepted
Statement: For each side, the rvw command shall write the files of each Go module root holding an eligible package, read from that side's snapshot tree through `git ls-tree` and object reads, into a new directory that only the current user can read, outside the repository, and remove it when derivation ends, is cancelled, or the session exits.
Basis: Accepted (Q-65). `uncommitted` has a snapshot tree too (Definitions), so every source works. `git archive` is not used: `export-ignore` and `export-subst` attributes drop or rewrite files. The worktree is never type-checked: it may differ from the head tree, and the toolchain must not write in the repository.

**Proposed revision 21 amendment.** Materialise overlapping module roots once per side, load each selected
module at most once per side and retain no tool or syntax data after comparison. Include in-tree
local replacements under the same byte limit. A replacement that targets an ancestor of a copied root
copies the ancestor once in place of the nested copies, charging its files once. If the ancestor
cannot be written, restore the nested copies and fail only the requesting module. Reject escapes and
manifests over 16 MiB before loading.
Allow 16 MiB per side for import paths and module preparation errors counted across candidate
directories. In module-root order, report a module that would exceed the remaining allowance
as unchecked and continue with the remaining allowance.
Attribute source only inside that side.

#### REQ-API-003 — Offline toolchain

Status: accepted
Statement: The rvw command shall type-check the eligible packages by running the `go` executable found on `PATH` in each side's module root with `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`, `GOWORK=off` and `CGO_ENABLED=0`, using the user's module and build caches, and with no other change to the environment.
Basis: Accepted (Q-65). These settings forbid module downloads, switching to a toolchain the module names, workspace files that point outside the tree, and cgo, so the toolchain opens no network connection (INV-PLAT-003), runs no repository code, and writes only to its caches. A module missing from the cache is a load error, not a download.

**Proposed revision 21 amendment.** Replace the restriction on further environment changes. Also enforce
`GOPACKAGESDRIVER=off`, `GONOPROXY=none`, `GOSUMDB=off` and `GO111MODULE=on`. For modules with a
`vendor` directory, use `GOFLAGS=-buildvcs=false` so Go selects vendoring according to the
module version and metadata. Direct Go telemetry to a private directory with mode off.
Show effective Go version, GOOS/GOARCH, cgo and workspace settings when available. Name exclusions
including tests, commands, vendored files, build selection and changes confined to manifests.

#### REQ-API-004 — Comparison and impact

Status: accepted
Statement: For each eligible package present on either side, the rvw command shall list a derived interface change for each exported object on the new side alone (Added), on the old side alone (Removed), or on both with a different type (Modified); its impact shall be `breaking` when Go's compatibility rules (`golang.org/x/exp/apidiff`) report an incompatible change for the object, and `additive` otherwise; its ranges shall be the object's declaration lines on each side, whether or not they hold changed lines.
Basis: Accepted (Q-65). A type can change through an embedded or aliased type declared in another file, so a derived change is anchored to the declaration it affects rather than to changed lines; REQ-CMT-018's changed-line rule stays a rule for the agent's entries.

**Proposed revision 21 amendment.** Replace the comparison and impact rule. Group apidiff reasons by
verified package name binding or owning named type and member within an import path. Any incompatible
reason makes the verdict breaking, otherwise use compatible by apidiff. Keep unlocated diagnostics
separate with their verdict and text. Added, removed and modified describe declaration presence.
Describe changes of kind, type, receiver, field, constraint, alias or constant value separately from
the verdict. A renamed parameter alone proves no break. Quote the original declaration through the
signature for a function. Keep the affected site separate from any cause. Link a promoted method
cause only when method sets and selection paths establish it. Match each reason to its direction,
verdict and selected signatures. Leave a change unlocated when several distinct hosts match the same reason.
Explain unresolved causes without a link.

#### REQ-API-005 — Bounds of derivation

Status: accepted
Statement: The rvw command shall run one derivation at a time, stop it and its child processes 120 seconds after it starts, write at most 2 GiB of files per side, retain only derived changes, keep at most 5,000 of them, and stop a derivation that is running when a refresh serves a new snapshot (REQ-SES-019) or the session ends.
Basis: Accepted (Q-65); stopping on a new snapshot alone, accepted in revision 20 (Q-68). A refresh that finds nothing new keeps the same snapshot, so its derivation would give the same result. Measured on this repository: loading two changed packages takes 0.14 s with a warm build cache and 3.8 s with an empty one; a repository with many dependencies and an empty cache takes minutes, so the budget bounds the wait and the view says when it ran out.

**Proposed revision 21 amendment.** Start the clock with analysis. Reject late results, cancel superseded work,
retain only the latest waiting generation and join children and clean scratch before the next run.
On a forced second signal, exit without waiting for cleanup. The private snapshot process monitors
the review's lifetime and remains responsible for stopping analysis and removing the temporary trees.
Count partial writes. Consume packages by import path, retaining complete packages only. Stop at
the first aggregate overflow and identify the omitted scope. Include diagnostics within the 5,000
changes and 16 MiB encoded report limits. Pages hold at most 100 rows and 256 KiB, with 4 KiB
reserved in each budget for summary and truncation information. Skip a package containing a row too
large for a fresh page, report why and continue. Every nonterminal page advances.

#### REQ-API-006 — Packages not derived

Status: accepted
Statement: If `go` is not on `PATH`, the files of a side's module root holding an eligible package cannot be written (REQ-API-002), a side of an eligible package does not load or type-check, or a limit of REQ-API-005 is reached, then the rvw command shall derive nothing for that package and report it as not derived with the write error, the toolchain's first error or the limit.
Basis: Accepted (Q-65); the write error, accepted in revision 20 (Q-68). On a case-insensitive volume, two tree paths that differ only in case cannot both be written, and dropping one would type-check a different package. Deriving from one side alone would list every object of the other side as Added or Removed. The toolchain's error names what to fix, such as a module missing from the cache.

**Proposed revision 21 amendment.** Report no candidates, running, all excluded with reasons, complete (at
least one comparison and no unchecked work), partial (both), unavailable (only unchecked work,
possibly alongside exclusions) or failed (infrastructure). Include side, path and first actionable
reason for missing module context with source, malformed clauses, unreadable input, ambiguous identity
and load failures. Use the first nonblank diagnostic and say when the tool returned no diagnostic
text. Distinguish directories, package import paths and truncation notices in unchecked results.
Keep independent successes. On cancellation discard provisional findings. On timeout discard all unpublished findings and
report the candidate directories as unchecked. Never infer deletion from failure.

### Package graph

#### REQ-PKG-001 — Package graph derivation

Status: accepted
Statement: After the review UI is served, if the snapshot has a changed Go package, an added one or a removed one, then the rvw command shall derive the package graph from both trees by reading Go files and `go.mod` files through `git`, without running the Go toolchain and without writing files.
Basis: Accepted (Q-73). The imports are text in the snapshot, so they need no type-checking, module cache or build. On five repositories of 30 to 1,160 packages, reading the imports took 0.06 s to 1.3 s.

#### REQ-PKG-002 — Bounds of package graph derivation

Status: accepted
Statement: The rvw command shall run one package graph derivation at a time, stop it and its child processes 30 seconds after it starts, keep at most 5,000 packages and 50,000 package imports, and, if a limit is reached or a read fails, show no graph and report the limit or the error in the Packages view.
Basis: Accepted (Q-73). A partial graph would show an import as added or removed only because the other side was cut. The largest measured repository has 1,160 packages and 9,618 imports.

#### REQ-PKG-003 — Package graph across a refresh

Status: accepted
Statement: When a refresh serves a new snapshot, the rvw command shall stop a running package graph derivation, discard the earlier graph and derive it again.
Basis: Accepted (Q-73). The graph is a projection of the snapshot, as derived interface changes are (REQ-SES-019).

#### REQ-PKG-004 — Packages view

Status: accepted
Statement: While the snapshot meets the condition of REQ-PKG-001, the review UI shall offer a Packages view that says while derivation runs that it is running, lists the changed, added and removed packages and the added and removed imports, labels the graph as derived by rvw, marks each listed or drawn package and import as added, removed or changed by a sign besides its colour, and describes the whole snapshot also while Since previous view is shown.
Basis: Accepted (Q-73). The label separates a fact that rvw derived from an agent diagram, which is a claim (REQ-NAV-018). Imports of one round alone would need a third tree.

#### REQ-PKG-006 — Drawing of one package

Status: accepted
Statement: The review UI shall list the changed, added and removed packages and both ends of each added or removed import, those with an added or removed import first; open on a package that has an added or removed import when there is one; and draw the selected package with its importers on the left and its imports on the right, at most 7 on each side, those with an added or removed import first, then changed packages, then the others by path; name the number of the others on that side; and let the human list all importers and imports of the selected package and select any of them.
Basis: Accepted (Q-73). The owner chose this form on 2026-12-23. A layered graph of 12 packages was already wider than a terminal of 197 columns, while this one stays the same size in a repository of any size. Revision 26 states the list here, which REQ-PKG-005 stated for the browser UI (Q-75).

#### REQ-PKG-007 — From a package to its files

Status: accepted
Statement: When the human opens a changed, added or removed package, the review UI shall show its changed file, or list its changed files, tests included, by full displayed path in shown order when it has several; a package without changed files opens nothing.
Basis: Accepted (Q-73). It is the rule of REQ-NAV-016, with the files taken from the snapshot instead of the seed.

### Performance

#### REQ-PERF-001 — Viewport-bounded rendering

Status: accepted
Statement: The review UI shall draw only the visible rows of a diff, a file tree and the Finish screen, and keep the rows of at most one file.
Basis: Proposed. AGENTS.md requires presentation work proportional to the viewport. Revision 26 removes the browser UI (Q-75).

**Proposed revision 21 amendment.** Apply the same bound to interface indexes, details, diagnostics,
expanded associations and Changed symbols. Keep one page of entries and one quote batch in flight per view.
Evict detached rows and quotes.

#### REQ-PERF-002 — Large-file limit

Status: accepted
Statement: The rvw command shall treat a changed file as large when either side exceeds 1 MiB or 20,000 lines.
Basis: Provisional value pending the measurement in Q-12.

**Proposed revision 21 amendment.** Apply both limits before outline parsing. Use only the current file
request's bytes and slot. Retain at most 500 entries and 256 KiB in source order, with visible
truncation. Check cancellation between sides and discard syntax before replying.

**Revision 27 amendment, accepted.** Changed symbols are a request of their own, made when the human opens their window. It reads
the file again and holds one request slot (Q-79). Revision 28 replaces that slot with one of the two for language servers.

**Revision 28 amendment, accepted.** At most two requests ask a language server at a time, for Changed symbols or for
definitions. They take no request slot, and a refresh does not wait for them. A question about definitions lasts at most 2 minutes, and closing the window ends it. It
covers the first 40 names of a line, at most 200 implementations of each, with the number left out, and 4 KiB of the server's text
about each. It is refused when more than 5,000 files differ, or when their text exceeds 32 MiB. A file over the limits of this
requirement is not shown in the window (Q-80).

#### REQ-PERF-003 — Lazy file content

Status: proposed
Statement: The rvw command shall read a changed file's patch and contents only when the review UI requests that file, or when a content search (REQ-NAV-007) reads the changed files' contents through `git grep`, and discard them after the response is sent.
Basis: Proposed. Server memory stays proportional to one request, not to the snapshot. Revision 2 adds the content-search clause to this requirement, which revision 1 accepted (Q-47); that change is proposed. Revision 18 adds a third reader, accepted: derivation of interface changes (REQ-API-002) reads the module trees of changed Go packages once per side, after the review UI is served, writes them to a private directory it removes, and keeps only its rows (Q-65).

**Revision 24 amendment.** Package graph derivation is a further reader: it reads the Go files and `go.mod`
files of both trees, unchanged ones included, after the review UI is served, and keeps only the package graph (REQ-PKG-001).

**Revision 28 amendment, accepted.** Definitions (REQ-NAV-023) are a further reader: a question reads the files that differ between the reviewed version and
the worktree, and the window reads the file it shows, unchanged ones included. Both are discarded after the reply (Q-80).

#### REQ-PERF-004 — Startup proportional to change

Status: accepted
Statement: When a session starts, the rvw command shall read file contents only for changed files and only as `git` itself does to build the snapshot and its changed-file list.
Basis: Proposed. Today's implementation copies every tracked worktree file at startup, as the pre-rewrite analysis found. Line counts need every changed file's content, so they are computed after the UI is served.

#### REQ-PERF-005 — Lazy round facts

Status: proposed
Statement: The rvw command shall compute a changed file's interdiff, whitespace-only hunks and earlier comment statuses only when the review UI requests that file, and find whitespace-only files only after the review UI is served.
Basis: Proposed (Q-49). Each costs `git diff-pairs` runs per file, so computing them at start would make startup proportional to the snapshot's content (REQ-PERF-004). An earlier comment on an unchanged blob is current without any Git work.

### Local security

#### REQ-SEC-001 — Session token

Status: accepted
Statement: When a session starts, the rvw command shall generate a 128-bit random token, write it only to the session's running record, a file only its user can read, and reject every request that lacks it as a bearer token.
Basis: Proposed (Q-12, Q-75). The terminal UI reads the record; stderr, command lines and logs never hold the token.

#### REQ-SEC-004 — Token of a pane

Status: accepted
Statement: The rvw command shall not put the session token in the command line or the environment of a pane.
Basis: Repository owner, 2026-12-22 (Q-72). Other processes of the user can read both.

#### REQ-SEC-002 — Host and origin checks

Status: proposed
Statement: If a request's Host header differs from the listener's address, or a state-changing request is marked as cross-site or cross-origin by its Sec-Fetch-Site header or, without Sec-Fetch-Site, carries an Origin header whose host differs from the listener's address, then the rvw command shall reject the request without effect.
Basis: Proposed (Q-12). This prevents DNS rebinding and cross-site request forgery. A web page open in the human's browser can still send requests to the loopback listener (Q-44). A request that carries neither header is accepted; the session token (REQ-SEC-001) blocks forged ones.

### Agent integration

#### REQ-AGT-001 — Agent skill

Status: accepted
Statement: The rvw repository shall provide one agent skill that tells an agent when to request human review, to name the source explicitly, to run `rvw` as a background command with stdout redirected to a file and wait for it to exit, to address every comment in the review result read from that file, treating `human` comments as the human's instructions and `agent` comments, apart from its questions, as its own findings that the human kept, to treat exit status 3 as a cancelled review, to treat exit status 4 as the review closed with the saved draft kept, to report each of its seeded questions that the human left unanswered instead of taking it as accepted, and to check a seed with `rvw validate` before starting the review.
Basis: Proposed (Q-05, Q-15). The Claude Code foreground Bash timeout is at most 10 minutes, so a blocking review must run in the background. Revision 2 adds exit status 4 (Q-42). Revision 15 adds the seed check (Q-62); the repository owner accepted that change on 2026-12-10. Revision 26 adds questions (Q-76).

### Formats

The agent-facing formats: the seed document REQ-CMT-003 reads and the results REQ-OUT-001 and REQ-OUT-002 write.
This section is normative.

#### Seed (`--seed <file|->`)

`--seed <file>`, `--seed=<file>` and `--seed -` (stdin) are accepted, once. An empty path, a repeated `--seed`, and
a separated value starting with `-` other than `-` itself (most likely a missing value, as in `--seed --json`) are
usage errors; `--seed=-x` or `--seed ./-x` names such a file. `rvw validate` takes `--seed` with the same rules and
requires it; `--json` or `--no-lsp` with `rvw validate` is a usage error (REQ-SES-009).

The [rvw-human-review](../skills/rvw-human-review/SKILL.md) skill documents it for agents:

```json
{"comments": [
  {"target": "review", "body": "..."},
  {"target": "file", "path": "a.go", "body": "..."},
  {"target": "line", "path": "a.go", "side": "new", "line": 12, "body": "..."},
  {"target": "range", "path": "a.go", "side": "old", "start": 3, "end": 9, "body": "..."}
 ],
 "steps": [
  {"title": "The new type", "note": "Everything else builds on it.", "files": ["a.go"]},
  {"title": "Callers", "files": ["b.go", "c_test.go"]}
 ],
 "diagrams": [
  {"title": "Request flow", "note": "What a request passes through.",
   "nodes": [
    {"id": "args", "label": "Parse the command line", "files": ["a.go"]},
    {"id": "run", "label": "Run the review", "note": "Blocks until the human finishes.", "files": ["b.go", "c_test.go"]},
    {"id": "human", "label": "The human"}
   ],
   "edges": [
    {"from": "args", "to": "run", "label": "command"},
    {"from": "run", "to": "human", "change": "added"}
   ]}
 ],
 "interface": [
  {"name": "rvw validate", "note": "A new subcommand.", "impact": "additive",
   "new": {"path": "cmd/rvw/args.go", "start": 40, "end": 44}},
  {"name": "Run(ctx, opts)", "impact": "breaking",
   "old": {"path": "a.go", "start": 12, "end": 12},
   "new": {"path": "a.go", "start": 12, "end": 13}}
 ]}
```

`comments`, `steps`, `diagrams` and `interface` are each optional, but a seed holds at least one of them. A step's
`note`, a diagram's `note`, a node's `note`, `files` and `change`, an edge's `label` and `change`, and an interface
change's `note` and `impact` are optional; `edges` may be empty; an interface change has `old`, `new` or both.

Unknown fields and trailing data are rejected, as are fields that do not belong to the comment's target: `path` on a
review comment, `side` or lines on a file comment, `start`/`end` on a line comment and `line` on a range comment. Input over 16 MiB is rejected. A malformed comment or step and one whose
target or path is wrong for the snapshot are reported together, each by its position; the seed is validated before any draft
is loaded, so an invalid seed fails even when it would be ignored. Step paths are the exception: whether they must name a
changed file depends on whether a draft is restored (REQ-CMT-014), and so does whether a diagram node's paths must
(REQ-CMT-017) and whether an interface change's ranges must place (REQ-CMT-018). Bodies are UTF-8 and checked against
REQ-CMT-005. The server normalises CRLF and CR to LF in every body, seeded or submitted, before storing it, so an editor
saved unchanged never counts as an edit (REQ-CMT-007).

#### Result (stdout, Markdown)

````markdown
# Review

Source: branch main..HEAD (base 1a2b3c4, head 5d6e7f8)

## Summary

> <summary text>

## Comments

### Review

(human)
> <body>

### `internal/source/git.go` (file)

(human)
> <body>

### `internal/source/git.go`:40-44 (new)

```
<code lines 40-44 of the new side, at most 20>
```

… 5 more lines; 12 bytes cut from long lines not shown

(agent)
> <body>
````

Comments are ordered as REQ-OUT-003 says; within one file, file comments come before line and range comments. The
omission note appears only when lines or bytes were cut (REQ-OUT-006). The summary and every body are block quotes:
each line is prefixed `> `, and an empty line is a bare `>`. A body therefore cannot end the comment early or open a
heading, list or fence that swallows what follows. Code fences carry no language tag. Code fences
and the path code span use more backticks than any run inside them.

#### Result (stdout, `--json`)

```json
{"source": {"kind": "branch", "branch": "main", "uncommitted": false},
 "base_tree": "…", "head_tree": "…",
 "summary": "…",
 "comments": [{"author": "human", "target": "range", "path": "internal/source/git.go",
               "side": "new", "start": 40, "end": 44, "code": ["…"],
               "code_omitted_lines": 5, "code_omitted_bytes": 12, "body": "…"}]}
```

`branch` is the resolved base ref: origin/HEAD's target when the base ref was omitted. `code`, `code_omitted_lines`
and `code_omitted_bytes` are present only for line and range comments, and the omission counts only when non-zero. Invalid UTF-8 in quoted code is replaced with U+FFFD.

## Acceptance

All acceptance checks are planned and none has been executed. Fixture repositories are built in tests by running `git`.
Repository-level results, such as the snapshot diff command's output for the same trees under an empty configuration
and environment, are the oracle.

### AC-SRC-001 — Sources resolve to the expected trees

Covers: REQ-SRC-001, REQ-SRC-002, REQ-SRC-003, REQ-SRC-004
Expected: For fixtures covering a linear history, a merge commit, a root commit, an unborn `HEAD`, a branch fork point, a tag and a remote-tracking branch as base ref, a linked worktree, untracked files and an ignored file, each source's base and head tree IDs equal the trees that the corresponding `git rev-parse`, `git merge-base` and temp-index `git write-tree` commands give. The ignored file is absent. `rvw branch --help` shows the help; `rvw branch -x` takes `-x` as a ref and fails with status 1 because it does not resolve. With origin/HEAD set, `rvw branch` reviews from the merge base with origin/HEAD's target; without it, the run exits 1 with a message saying origin/HEAD is not set and to name a base ref.
Verification: Planned Go integration test against fixture repositories.
Counterexample: Diffing the branch against its tip rather than the merge base fails the fork-point fixture.

### AC-SRC-002 — Uncommitted snapshot leaves the repository unchanged

Covers: REQ-SRC-005, INV-PLAT-004
Expected: The index file bytes, `git status --porcelain=v2` output, refs and config are identical before and after building the snapshot, including with `core.splitIndex=true` and in a linked worktree. Apart from loose objects, no file under the Git directory is added or changed, and no temporary file remains. After a full session that finishes, the only further changes are loose objects and refs under `refs/rvw/` (AC-RND-002).
Verification: Planned Go integration test.
Counterexample: Running `git add -A` against the real index fails the index-bytes comparison.

### AC-SRC-003 — Invalid sources fail before serving

Covers: REQ-SRC-007, REQ-SES-009
Expected: Each failure exits with the stated status and stderr message, and nothing listens on a port. The failures
include `rvw branch` without a base ref when origin/HEAD is not set.
Verification: Planned process test.

### AC-SES-001 — Exit status distinguishes the outcomes

Covers: REQ-SES-003, REQ-SES-004, REQ-SES-005, REQ-SES-006, REQ-SES-007, REQ-SES-010, REQ-SES-023
Expected: Finish exits 0 with the result on stdout. Cancel exits 3 with empty stdout. SIGINT exits 130 and SIGTERM 143, each with empty stdout and the draft kept. A closed stdout exits 1 and keeps the draft. Closing the only terminal UI exits 4 after the 10-second grace, with empty stdout, the closed line on stderr, and the saved draft resumed by a rerun. Attaching again within the grace, or closing one of two terminal UIs, keeps the session running. Before any of these, stdout is empty. A commit made during the session shows the notice within 20 seconds.
Verification: Planned process test that drives the HTTP API.
Counterexample: Exiting 0 on cancel fails.

### AC-SES-004 — Change notice and refresh

Covers: REQ-SES-010, REQ-SES-013, REQ-SES-014, REQ-SES-015, REQ-SES-016, REQ-SES-017, REQ-SES-018, REQ-DRF-006, REQ-SRC-005
Expected: For `rvw uncommitted`, editing a tracked file, adding an untracked file, deleting an untracked file or committing shows the notice within 20 seconds; touching a file without changing it, adding an ignored file or staging a file unchanged does not, and no check writes an object. A missing ignored file that the index tracks causes no notice while it stays missing, and shows it when the file exists again. After any worktree edits the fuzz test makes, a check that finds no change means that resolving again gives the same trees. For `rvw last` and `rvw branch`, only a new commit or a moved or deleted base ref shows it. A status request that does not ask for it never runs the check; a failing check leaves the status working and is logged once. After a worktree edit that inserts a line above a line comment and changes the line of another, Refresh moves the first down one line, makes the second a file comment with its body and author, lists it in the review UI, keeps the summary, saves the new draft and deletes the old one; a request naming the old generation is refused with the new one, and a second terminal UI reloads by itself. Refresh with nothing changed keeps the generation and the draft. After a refresh, Finish delivers the carried comments with the new snapshot's code. In a partial clone, the last missing blob of a changed file arriving shows the notice without fetching anything, and Refresh then advances the generation with the same trees, and comments keep their paths and quote their own file's lines. With review steps, a refresh after renaming a stepped file keeps it in its step, one after deleting it drops it, and a step left with no file is not shown. With a diagram, a refresh after renaming a node's file keeps it in its node, and one after deleting a node's only file keeps the node, its label and its edges, with no file. With interface changes, a refresh after inserting a line above one entry's range moves the range down one line and keeps the entry; one after reverting the lines of another entry's `new` range drops that entry and names it on stderr.
Verification: Go tests in `internal/source`, `internal/review` and `internal/server`; process tests in `cmd/rvw` and `acceptance`.
Counterexample: Moving a comment by searching for its original text reattaches it to a duplicated line and fails the line check.

### AC-SES-005 — Terminal UI

Covers: REQ-SES-001, REQ-SES-020, REQ-SES-021, REQ-SES-022, REQ-SES-023, REQ-SES-024, REQ-NAV-022, REQ-SEC-004
Expected: `rvw last` typed in a terminal shows the review there, and the result prints after it closes. Under a fake Rex and a fake herdr the pane command holds the review's id and not the token. Without a terminal, with a terminal that cannot draw, with a pane that cannot be split and with a pane whose command never runs, the review keeps serving and stderr names `rvw attach` and the worktree. `rvw attach` opens the one running review, lists several, and exits 1 when none runs. Killing the last terminal UI ends the session with status 4 and keeps the draft. A comment saved in one terminal UI shows in another within 5 seconds. A review with comments, viewed marks and a summary gives the result that the same calls to the HTTP API give.
Verification: Process tests with a pseudo-terminal in `acceptance`; unit tests in `internal/tui`.

### AC-SES-002B — Second session on the same snapshot

Covers: REQ-SES-008, REQ-DRF-004
Expected: While one session runs, a second start for the same snapshot exits 1 and names `rvw attach` and the worktree. A start for a different snapshot succeeds.
Verification: Planned process test.

### AC-OUT-001 — Result content

Covers: REQ-OUT-001, REQ-OUT-002, REQ-OUT-003, REQ-OUT-004, REQ-OUT-005, REQ-OUT-006
Expected: For a fixture review with each target type and both authors, the Markdown and JSON results contain every comment in the stated order, with the code lines that `git show <tree>:<path>` gives for each target. A 30-line range quotes 20 lines and states that 10 were omitted. A path containing a backtick renders inside a longer code span. Stderr holds the review's ID and source description.
Verification: Planned Go test with expectations written by hand from the fixture.

### AC-CMT-001 — Comment validation, seeding and limits

Covers: REQ-CMT-001, REQ-CMT-002, REQ-CMT-003, REQ-CMT-004, REQ-CMT-005, REQ-CMT-007, REQ-CMT-017, REQ-CMT-018
Expected: A whitespace-only body, a line beyond the side's file length, a line outside the hunks of a large file and a range with start not before end are rejected. A valid seed adds `agent` comments that the human can edit and delete. Editing an `agent` comment's body makes its author `human`; saving it unchanged keeps `agent`. An invalid or oversized seed fails before serving. A line comment outside the hunks is accepted and shown with expanded context. A file with a non-UTF-8 path accepts no file or line comment. The 4,097th comment is rejected and the existing 4,096 are unchanged. A seed holding only steps is accepted. A seed is refused with exit 1, each rejected step named by its position, for empty `steps`, a blank title, a title or note over 500 bytes or holding a CR, empty `files`, an unknown path, a renamed file's old path (the message names the new path), a path whose file cannot take a file comment, a file named in two steps, and 501 steps. A seed holding only diagrams is accepted. A seed is refused with exit 1, each rejected element named by its diagram's and its own position, for empty `diagrams`, empty `nodes`, 11 diagrams, 61 nodes, 151 edges, a node ID with a space or over 64 bytes, two nodes with one ID, a blank label, a label over 100 bytes, an edge naming an unknown node, an edge from a node to itself, two edges with the same `from` and `to`, a node naming one file twice, an unknown node path, and a node `change` or edge `change` outside its values, including an edge marked `modified`; a file named by two nodes is accepted. A seed holding only interface changes is accepted. A seed is refused with exit 1, each rejected interface change named by its position, for empty `interface`, 501 entries, a blank name, a name over 200 bytes, two entries with one name, an entry with neither `old` nor `new`, a range of 21 lines, a range with `start` after `end`, an unknown path, an `old` range alone holding a context line, a `new` range alone holding a context line, two ranges holding only context lines, `impact` `additive` without `new`, and an unknown `impact`; an entry whose `old` range loses one line and whose `new` range is unchanged context is accepted.
Verification: Go tests, the step cases as a table in `internal/review` and one process test; tests of editing in `internal/tui`.

### AC-CMT-002 — Comment overview and copy

Covers: REQ-CMT-006, REQ-OUT-007, REQ-OUT-008
Expected: For a draft with review, file, line and range comments by both authors, the Finish screen lists them in the order of AC-OUT-001. Editing or deleting one there changes the same comment in its file, and the draft, and leaves the screen open. Copying puts on the clipboard text equal to the stdout that finishing then produces without `--json`. The agent filter shows only `agent` comments. A summary typed but not yet saved appears in the copied text. Copying writes nothing to stdout and leaves the session open. Copy and send puts the same text on the clipboard and exits 0; a failed clipboard write or a failed save keeps the session open and shows the failure.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-CMT-003 — Line selection

Covers: REQ-CMT-008
Expected: Dragging across line numbers selects the lines from the pressed line to the line under the pointer, on the pressed side only; above and below the view the drag scrolls it. The keyboard selects the same ranges. A comment started on a selection takes its lines.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-CMT-004 — Earlier comments

Covers: REQ-CMT-009, REQ-CMT-010, REQ-CMT-011, REQ-CMT-012, REQ-PERF-005
Expected: Round 1 delivers a line comment on `a.go:10`, a range comment on `a.go:20-22`, an old-side comment, a file comment, a review comment and a line comment on `gone.go`. Before round 2 the agent inserts 3 lines above line 10, edits line 21, and reverts `gone.go`. Round 2 shows the line comment as current at line 13, the range comment as outdated with its round 1 lines, the old-side comment as current, and the file comment at the top of the file; the Finish screen lists the review comment as current and the `gone.go` comment as unplaced. None can be edited. With round 1's blob pruned, the line comment is unplaced. Still applies on the current line comment adds a draft comment at line 13 with the same author and body; on the outdated one, a file comment; choosing it again adds nothing. The round 2 result contains only the draft's comments. Round 3, after round 2 delivered only the copied comment, shows that one alone. Opening the session reads no blob for earlier comments; opening `a.go` runs the mapping.
Verification: Go tests for status and placement with expectations written by hand; tests of the terminal UI in `internal/tui`.
Counterexample: Placing by searching for the original text puts a comment on a duplicated line and fails the placement check.

### AC-CMT-005 — Delete shown comments

Covers: REQ-CMT-013
Expected: With two human comments, Delete all asks to delete 2 comments; confirming deletes both in one request, and the draft file holds neither. If another terminal UI edited one after this one loaded it, confirming deletes neither and the screen shows the edited text and says nothing was deleted. With the agent filter on, only `agent` comments are deleted. A comment the screen did not list is kept. The summary and viewed marks are unchanged.
Verification: Go tests in `internal/review`, `internal/server` and `internal/tui`.

### AC-CMT-006 — Seed validation

Covers: REQ-CMT-015, REQ-CMT-016, REQ-SES-009
Expected: For each of `last`, `branch` and `uncommitted`, a valid seed exits 0 with empty stdout, and an invalid one exits 1 with the same stderr lines a start with that seed gives, naming each rejected comment, step, diagram element and interface change; neither listens on a port nor opens a review. A step path, diagram node path or interface change range that names no changed line exits 1 even when a draft exists for the snapshot, and stderr then also says the draft would be restored and the seed's comments ignored. While a review session runs on the same snapshot, validation succeeds and leaves the session, its draft and its lock as they were. No draft file, ledger file or ref is created or changed, and for `uncommitted` the index and worktree are unchanged. An unresolvable source exits 1. `rvw validate` without `--seed`, without a source, or with `--json` exits 2.
Verification: Process tests in `cmd/rvw`.
Counterexample: Validating with the restored-draft rules passes a seed whose stale step path a fresh start refuses.

### AC-SES-003 — Finish acknowledgement

Covers: REQ-SES-011, REQ-SES-007
Expected: Finishing with stdout redirected to a file shows that the review was sent. Finishing with stdout closed shows that the result was not delivered and the draft was kept, offers to copy the review, and the process exits 1.
Verification: Process tests in `cmd/rvw`; tests of the terminal UI in `internal/tui`.

### AC-DRF-001 — Draft survives interruption

Covers: REQ-DRF-001, REQ-DRF-002, REQ-DRF-003, REQ-DRF-005
Expected: After SIGINT, restarting the same source on the unchanged repository restores all comments, the summary and the viewed marks, and a repeated seed's comments are ignored with a stderr notice while its review steps are shown; restarting with the same seed after a refresh renamed one stepped file and deleted another restores the draft, keeps the renamed file in its step, names the deleted file's path on stderr and does not exit 1; restarting without `--seed` shows no steps. After a further commit, the same command starts an empty draft. `rvw branch`, `rvw branch main` and `rvw branch origin/main` naming the same base commit share one draft. A draft file replaced by invalid JSON, or holding a comment on a line outside the file, is moved aside on the next start: stderr names the moved file, which keeps the old bytes, and the session starts with the seed applied.
Verification: Planned process test.

### AC-RND-001 — Recording rounds in the ledger

Covers: REQ-RND-001, REQ-RND-002, REQ-RND-003, REQ-RND-004, REQ-RND-006, REQ-RND-007
Expected: Finishing a review with two of three files marked viewed records exactly those two file versions, the result's comments and the Hide whitespace setting; Copy and send records the same. Cancel, SIGINT, a closed terminal and a closed stdout record nothing. A mark set and then cleared before Finish records nothing for that file, and a file whose mark is clear keeps its earlier reviewed version. Two sessions on different snapshots of one worktree that finish in turn both leave their reviewed versions, the later one winning for a shared file key, and the earlier comments are the later delivery's. A second worktree of the same repository sees an empty ledger. With a fixed clock, reviewed versions and earlier comments 31 days old are dropped when the ledger is next read or written, and the 257th snapshot's write drops the oldest snapshot's versions. A ledger directory that cannot be written gives a stderr line and exit 0 with the result delivered. A ledger replaced by invalid JSON is moved aside on the next start, stderr names the moved file, and the session starts with no round states.
Verification: Planned Go tests in the owning package and a process test driving the HTTP API.
Counterexample: Recording at the time a mark is set records the cleared mark and fails.

### AC-RND-002 — Retention refs

Covers: REQ-RND-005, INV-PLAT-004
Expected: After finishing `rvw branch --uncommitted` in a linked worktree with an untracked file marked viewed, `git for-each-ref refs/rvw/` lists one ref, under the worktree's ID and named by the snapshot's tree IDs, whose commit's tree has `base` and `head` equal to the snapshot's trees; `git gc --prune=now` run from the main worktree keeps the untracked file's blob; a round recorded in the main worktree leaves the linked worktree's ref; a ref under `refs/rvw/` whose commit is 31 days old is deleted by the next recording in any worktree, while a snapshot delivered on day 1 and again on day 29 keeps its ref through a recording in another worktree on day 31; inherited `GIT_COMMITTER_DATE` and `GIT_AUTHOR_NAME` do not change the commit's date or author; a ledger made unreadable before recording leaves every ref and the ledger unchanged; a `reference-transaction` hook that writes a file does not run; `commit.gpgSign=true` with `gpg.program=false` and no `user.name` still writes the ref; `core.logAllRefUpdates=always` writes no reflog for it. A later round whose ledger no longer names the first snapshot deletes its ref. No other ref, the index, the config and the worktree files change.
Verification: Planned Go integration test against fixture repositories.
Counterexample: Writing under `refs/worktree/rvw/` loses the blob to the main worktree's `git gc` and fails.

### AC-RND-003 — Round states and the Since view

Covers: REQ-RND-008, REQ-RND-009, REQ-RND-010, REQ-RND-011, REQ-RND-012, REQ-RND-013, REQ-RND-014, REQ-NAV-008, REQ-NAV-005
Expected: Round 1 marks files `a`, `b`, `c` and `g` (generated) viewed and finishes. Before round 2 the agent edits `a`, leaves `b`, `g` and `c` unchanged, and comments are on `c` from round 1. Round 2: `b` and `g` are in the reviewed-unchanged row, viewed, and `g` is in no generated row; `c` is outside the row; `a` is labelled changed since previous view, the view starts at Since previous view, and `a`'s hunks equal `git diff-pairs -p` fed a raw record from round 1's blob to round 2's, written by hand in the test. Commenting a new-side line in `a`'s interdiff gives a new-side target equal to the same line in All changes; old-side lines offer no comment; next comment onto an old-side draft comment of `a` switches to All changes and shows it. In All changes, the lines the agent added are marked. After the base ref moves to a commit that changes `b`'s old side only, `b` is labelled base changed and outside the row. With round 1's retention ref deleted and `git gc --prune=now` run, `a` shows its snapshot hunks with the unavailable notice. With no ledger, the choice is not offered.
Verification: Go tests for round states and the interdiff at the HTTP API; tests of the terminal UI in `internal/tui`.

### AC-RND-004 — Changed since previous view across a refresh

Covers: REQ-DRF-006, REQ-RND-002, REQ-RND-008, REQ-RND-010, REQ-RND-012, REQ-DIFF-007
Expected: The human marks `a` and `b` viewed; the agent edits `a`; Refresh. `b` stays viewed; `a` is not, is labelled changed since previous view, and its hunks are the agent's last edit alone. A second edit and refresh without marking `a` again shows both edits. Marking `a` viewed changes no shown line, and an unchanged refresh keeps the same diff. Undoing the edit and refreshing shows `a` viewed again. A restart on the same snapshot gives the same states. A review finished while `a` is outdated leaves `a`'s reviewed version in the ledger as it was. With the blob of the previously viewed version missing, `a` shows its snapshot hunks and says so. A draft whose outdated mark has an invalid blob ID, or a blob on a side the file does not have, is moved aside (REQ-DRF-005).
Verification: Go tests in `internal/round`, `internal/review` and `internal/server`; an end-to-end test of the terminal UI in `acceptance`.
Counterexample: Taking the marks at request time instead of when the snapshot is served empties the diff the moment the human marks it viewed.

### AC-DIFF-001 — Rendered hunks match git

Covers: REQ-DIFF-001, REQ-DIFF-005, REQ-DIFF-006, REQ-DIFF-008, REQ-DIFF-009, INV-PLAT-005
Expected: For fixtures covering a rename, a mode change, a binary file, a submodule, a file without a final newline, a path containing `[`, a large file and a blobless partial clone, started from a subdirectory with `color.diff=always`, `diff.noprefix`, `diff.relative`, `diff.suppressBlankEmpty`, `core.quotePath=false` and a textconv driver configured and `GIT_DIFF_OPTS=-u0` exported, the hunks and line numbers the UI's data API returns equal the snapshot diff command run under an empty configuration. The rename shows as a rename. The large file has no highlighting or expansion. In the blobless clone the session starts, renames are reported as not detected, the missing blob is shown as unavailable, and no fetch is attempted.
Verification: Planned Go test at the HTTP API.

### AC-DIFF-002 — Presentation behaviour

Covers: REQ-DIFF-002, REQ-DIFF-003, REQ-DIFF-004, REQ-DIFF-007, REQ-NAV-001, REQ-NAV-002, REQ-NAV-003
Expected: Toggling the view keeps the same line in view. A one-word edit highlights only that word. Expanding context shows lines that match the file contents. Each key in [the README](../README.md#in-the-terminal)'s key list performs its action. The filter `TEST` matches `pkg/test_util.go`.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-DIFF-003 — Stable view

Covers: REQ-DIFF-010
Expected: Deleting a comment above the view, showing context above it and saving an editor above it each keep the cursor on its line in view. Moving to another file shows it from its first row. A refresh of the shown rows while an editor is open leaves its text and cursor.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-DIFF-004 — Hidden whitespace

Covers: REQ-DIFF-001, REQ-DIFF-011, REQ-DIFF-012, REQ-NAV-009, REQ-RND-008
Expected: With whitespace hidden, a hunk that only reindents is replaced by one row that shows it when activated; a hunk mixing reindentation with a changed token is shown whole; a whitespace-only hunk with a comment on one of its lines is shown; a palette `path:n` into a hidden hunk shows it; in a file whose old side is an indented `x` followed by ten `x` lines and whose new side is ten `x` lines, no hunk is hidden; every shown line's text and numbers equal the snapshot diff command's. A file changed only in indentation is in the whitespace-only row once it is found; a whitespace-only rename, a mode change plus reindentation, a binary file and a file whose lines are joined by reformatting are not. Showing whitespace removes the row. A new draft takes the setting of the last recorded round. A file marked viewed with whitespace hidden is reviewed unchanged in the next round while whitespace is hidden, and reviewed with whitespace hidden, labelled so and outside the reviewed-unchanged row, while it is shown.
Verification: Go tests for whitespace-only hunks and files at the HTTP API; tests of the terminal UI in `internal/tui`.
Counterexample: Showing the `git diff-pairs -w -p` patch puts new-side text on old-side context lines and fails the line-text check.

### AC-DIFF-005 — Line wrapping

Covers: REQ-DIFF-013, REQ-PERF-001
Expected: With wrapping on, a 2,000-character line shows whole without sideways scrolling in the unified and split views, its number and change mark on its first visual line only, and a split row is as tall as its taller half. Toggling wrapping, and toggling the view while it is on, keeps the nearest line in view.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-DIFF-006 — Hidden characters

Covers: REQ-DIFF-014
Expected: A changed line holding U+202E, U+2066 and U+2069, a changed line holding U+200B, a path holding U+202E and a comment holding U+202E each show the marks, in the diff, the file list, the file header, search results and the Finish screen, and none of those characters reaches the terminal. In the diff, only the lines that hold a hidden character are underlined. The result holds the original characters and no mark. An emoji built with a joiner and a line ending in a carriage return show no mark. After a character outside ASCII, a second variation selector or joiner in a row is marked.
Verification: Unit tests in `internal/visible`; tests of the terminal UI in `internal/tui`.
Counterexample: Marking the text on the server puts the marks in the result's quoted code and fails the original-text check.

### AC-NAV-001 — Vendored directories

Covers: REQ-NAV-001, REQ-NAV-004
Expected: In a fixture with `vendor/` beside a `go.sum`, a second module's `vendor/` beside its own `go.sum`, a `vendor/` with no `go.sum` beside it, nested `node_modules/`, a file named `vendor` replacing a `vendor/` directory, renames into and out of `vendor/`, and an escaped path below a `vendor/` directory, the session lists every changed file, names each vendored file's vendored directory as a prefix of its displayed path, and reports line counts only for files that are not vendored, also with a blob missing. In the UI, the vendored rows start collapsed, expand on Enter and while filtering, and `j`/`k` skip their files.
Verification: Go HTTP tests for the session and counts; tests of the terminal UI in `internal/tui`.

### AC-NAV-002 — Generated Go files

Covers: REQ-NAV-001, REQ-NAV-005
Expected: In a fixture with Go files whose marker precedes the package clause (also after a `//go:build` line and with CRLF line ends), a marker after the package clause, a near-miss marker, a deleted generated file, a renamed generated file, a generated file under `vendor/`, a non-Go file carrying the marker and a missing blob, the server reports exactly the generated Go files that are not vendored, before any line count, and reports line counts only for files that are neither vendored nor generated. If finding them fails, it reports the failure, groups nothing and counts every file that is not vendored. In the UI, generated rows appear once the marks arrive, each directory's generated row starts collapsed, expands on Enter and while filtering, shows the number of comments on its hidden files while collapsed, `j`/`k` skip its files, a file the human selected or interacted with stays shown, and a generated file shown at load and not yet interacted with is replaced by the first file outside a collapsed group, or, when every file is folded, stays shown with its row revealed.
Verification: Go tests for detection and the status stream; tests of the terminal UI in `internal/tui`.

### AC-NAV-003 — Search palette

Covers: REQ-NAV-003, REQ-NAV-006, REQ-NAV-007, REQ-PERF-003
Expected: Ctrl+K opens the palette with its input focused, and does nothing in a comment editor; Esc closes it. `util` lists `internal/util.go` before `pkg/test_util.go` before `pkg/util/other.go`; a camelCase query finds its file; a rename is found and highlighted through its old path; equal scores keep the shown order; at most 50 rows show; a query matching nothing says so; an empty query lists the first files in shown order; a vendored or generated file opens with its group expanded; with the filter `long` applied, the empty palette lists the full tree order and a file hidden by the filter can be opened through it, and the filter is kept. `docs/a b:c.md` is a files query; `x:0`, `x:007`, `x:-1` and `x:1.5` are files queries; `long.txt:300` and `:12` are line queries. `long.txt:10` selects and centres the line; `long.txt:200` expands it as context; `long.txt:9999` and a large file's line outside its hunks open the file with a notice, also before the line counts arrive; `deleted.txt:3` selects the old side; an unknown path gives a message and Enter goes nowhere; `c` after a reveal comments on that line. `:N` in the shown file keeps context expanded earlier and does not reload the file. `#needle` rows each mark one match, and choosing a row shows its line, also outside hunks and on a deleted file's old side. Search requests wait 200 ms after the last keystroke, are aborted when superseded, and a superseded or late reply is never shown, nor is a reply after close-and-reopen or after switching to a files query; Enter while a reply is pending goes nowhere; short, over-long and files-mode queries send nothing; refused, unavailable, failed and malformed replies are shown inline and the palette stays usable. A search over a 600-line match file says it stopped early. On the server, a search reads the snapshot trees, not the worktree, skips binary, symlink, missing, submodule and over-1 MiB sides and regular files that change only their mode, so a mode-only file never uses up the 500-line cap, folds ASCII case only, replaces invalid UTF-8, never sends a raw path, takes a file slot after validating its text, and its `git` process stops when the client goes away or the session ends.
Verification: Go tests in `internal/source`, `internal/server` and `internal/tui`.

### AC-NAV-004 — Viewed marks on rows that hold files

Covers: REQ-NAV-010, REQ-DIFF-007
Expected: Toggling a directory with one of three files viewed marks all three in one draft write; toggling it again clears all three; the directory shows viewed exactly while all files below it are viewed, also after one is cleared from its own row. Toggling a collapsed vendored row marks its files without expanding it. Toggling a review step row marks the files it shows in one draft write. A directory of 1,000 files is marked by one request.
Verification: Go tests in `internal/review`, `internal/server` and `internal/tui`.

### AC-NAV-005 — Agent order

Covers: REQ-NAV-011, REQ-NAV-012, REQ-NAV-013
Expected: In a fixture of 9 changed files whose seed steps name 6 (a rename by its new path, a deletion by its old path, a vendored file and a generated Go file), with one generated and one vendored file not named, the review UI opens in Agent order labelled as the agent's; the steps show in seed order with their notes; the named vendored file shows in its vendored row under "Other changes", not in its step; once the generated marks arrive, the named generated file is in its generated row, its step shows the rest, and the selected file keeps its place; `j`/`k`, `v`, `]`/`[` into another file and the empty palette follow Agent order, also under a filter; a filter matching no file of a step hides that step; switching to the tree shows the tree and survives a refresh, and a new session opens in Agent order; a step titled "Other changes" still carries the agent's mark; without steps there is no other order.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-NAV-006 — Diagrams

Covers: REQ-NAV-014, REQ-NAV-015, REQ-NAV-016, REQ-SES-017
Expected: With a seed of two diagrams, the first with a cycle, a node with no file, a node naming one file and a node naming three files, and a label, note and edge label holding terminal control sequences, the review UI opens on the first diagram, labelled as the agent's; the control sequences show as marks and have no effect; every node and edge is drawn with its label, and the cycle's closing edge is drawn; activating the one-file node shows its file, the three-file node lists its files in shown order and each opens its file, and the no-file node does nothing; a diagram of 60 nodes and 150 edges does not hold up a key press; without diagrams no Diagrams view shows.
Verification: Tests of the terminal UI in `internal/tui` and `internal/tui/diagramview`.

### AC-NAV-007 — Interface changes and diagram marks

Covers: REQ-NAV-017, REQ-NAV-018
Expected: With a seed of three interface changes, one with a new range alone, one with an old range alone and one with both, the first `additive` and the last `breaking`, the Interface changes view is labelled as the agent's and lists the three names with their status; the selected one shows its quoted lines with `-` and `+` marks and its impact; activating a range shows its file at that range. With 500 entries, only the shown rows are drawn. A diagram whose nodes are marked added, removed and modified and whose edges are marked added and removed draws each in its style, gives each marked node a sign, and shows a legend; a diagram without marks shows no legend.
Verification: Tests of the terminal UI in `internal/tui`, `internal/tui/ifaceview` and `internal/tui/diagramview`; Go tests for the changed-line rule in `internal/source` and `internal/review`.

**Proposed revision 21 amendment.** A broad entry spanning two affected declarations yields two links and one entry. Opening the second filtered row reaches its original lines on either side. Returning restores the selection. Unchanged declarations have location text only.

### AC-NAV-008 — Sidebar views

Covers: REQ-NAV-020
Expected: With two diagrams and interface changes, the review UI names the views Diagrams, Interface changes and Files with their keys and shows Diagrams first; showing a file chooses Files; choosing Diagrams shows the diagram shown last; Esc goes back to the file; with neither diagrams nor interface changes no other view is offered.
Verification: Tests of the terminal UI in `internal/tui`.

### AC-NAV-009 — Definitions

Covers: REQ-NAV-023, INV-PLAT-004, INV-PLAT-006
Expected: After the reviewed change, the worktree moves a declaration to another line and gains an untracked file. A line that uses the declaration gives its place in the reviewed version, and the same line on the old side gives its place in the old version. The implementations of a Go interface, a Rust trait and a TypeScript interface are found. A definition in the standard library or in a file that Git ignores gives the server's text and no place, and a declaration that only the untracked file has is not found. A name that the server gives no implementations for gives the reason. With `--no-lsp`, with no server on `PATH` and in a Python file, the window gives the reason and no server runs. Closing the window returns to the same line. The worktree's files are the same afterwards.
Verification: Go tests against the real servers where they are installed (`internal/lsp`, `internal/symbols`), Go tests with a stand-in server (`internal/lsp`, `internal/symbols`), HTTP tests with a stand-in server (`internal/server`), and tests of the terminal UI in `internal/tui`.

### AC-API-001 — Derived Go interface changes

Covers: REQ-API-001 to REQ-API-006, REQ-SES-019, REQ-NAV-019
Expected: With a change that adds a parameter to an exported function, removes an exported method, adds an exported type, adds a method to a struct embedded from an unchanged file of the same package, edits only a function body, edits a `_test.go` file and a `main` package, and breaks the new side of a second package so it does not type-check, and a seed listing the edited function as `additive`, the added type as `compatible` and a CLI flag: the view lists the function Modified and breaking with the agent's entry on it marked as disagreeing, the method Removed and breaking, the type Added and additive with the agent's entry on it not marked as disagreeing, the embedding type Modified and additive at its declaration, each not in the agent's list where it is not, the flag as an agent entry, nothing for the body edit, the test file or the `main` package, and names the second package as not derived with the type error; with `go` absent from `PATH`, every package is named as not derived; after a refresh that reverts the parameter edit the function row is gone; no network connection is opened, no temporary directory remains, and the repository's index, worktree, configuration and refs are unchanged.
Verification: Go tests of the Go extractor over fixture modules, one with a `toolchain` line, a `go.work` and cgo files; process tests in `acceptance` that also check the repository's state and the temporary directory after the session.

**Proposed revision 21 amendment.** Replace additive derived labels with compatible by apidiff and disagreement and omission labels with the range and impact descriptions in REQ-NAV-019. A malformed sole source is unchecked, deletion is a removal and missing Go is unavailable. A test-only change schedules nothing. The main and test body edits remain navigable through Files. Finish with an edited comment also works on failure.

### AC-PKG-001 — Package graph derivation

Covers: REQ-PKG-001, REQ-PKG-002, REQ-PKG-003
Expected: For a change that adds a package, removes one, moves an import from one package to another, edits a function body in a third, and edits a `_test.go` file in a fourth, the graph has the added and removed packages, one added and one removed import for the move, the third package as changed and the fourth without a mark. An import in a test file, of the standard library, of another module's package outside the snapshot, or inside a comment adds nothing. In a repository with two modules, an import across them joins the right packages. Two packages that import each other under different build constraints give two imports. With `go` absent from `PATH` the graph is the same. A read that fails and a graph over a limit each show their reason and no graph. After a refresh that restores the moved import, both import marks are gone. The repository's index, worktree, configuration and refs are unchanged.
Verification: Go tests over fixture repositories (`internal/language/go/packages`, `internal/server/packages_test.go`).

### AC-PKG-002 — Packages view

Covers: REQ-PKG-004 to REQ-PKG-007, REQ-NAV-020, REQ-NAV-022
Expected: A change with an added and a removed import lists exactly the changed packages and the ends of those imports, each mark readable without colour. A package with 8 importers draws 7 and names 1 more, one with an added import is drawn among the 7, and selecting an importer shows that package. Opening a package with two changed files lists both, and one with a single changed file shows it. A change without non-test Go files offers no Packages view.
Verification: Tests of the terminal UI (`internal/tui/packages_internal_test.go`).

### AC-HL-001 — Highlighting

Covers: REQ-HL-001, REQ-HL-002
Expected: A Go file whose hunk sits inside a multi-line raw string highlights the hunk lines as string. A Go fence in a Markdown file highlights its keywords, and a Markdown file's YAML front matter highlights its keys apart from its values; without a closing `---` or `...` line, the opening `---` stays a thematic break. A JSON or YAML key, and a TOML key and table header, are classed apart from string values. A Python triple-quoted string highlights every line it spans as string. A Dockerfile `RUN` instruction highlights its shell command, here-document bodies included, as shell, and its exec form as JSON. A CSS property inside a nested rule is classed apart from the nested rule's selector. A SQL keyword is highlighted in any case, but not after a dot. A file in another language is shown without highlighting and without an error. A line with more tokens than the bound gets at most 500 spans, the last one the plain rest of the line, and the next line is highlighted afresh. For each language, an adversarial file just under the large-file size limit is highlighted within 2 s.
Verification: Go tests of the token API (`internal/highlight`).

### AC-PERF-001 — Bounded work at the target workload

Covers: REQ-PERF-001, REQ-PERF-002, REQ-PERF-003, REQ-PERF-004, REQ-PERF-005, REQ-RND-008
Expected: On a synthetic fixture of 1,000 changed files of 10,000 lines each, only the visible diff rows are drawn while scrolling. Server memory after viewing 100 files stays within a fixed bound. Startup reads no unchanged file content, also with a review ledger of 20,000 reviewed versions and 4,096 earlier comments, and runs no `git diff-pairs` before the UI is served. Latency figures are recorded as measurements, not pass/fail (Q-12).
Verification: Benchmarks and Go tests; startup reads checked with `fs_usage`.

### AC-SEC-001 — Local request protection

Covers: REQ-SEC-001, REQ-SEC-002, INV-PLAT-003
Expected: Requests without the token, with a foreign Host header, or with a foreign Origin on a state-changing request are rejected without effect. A state-changing request whose Sec-Fetch-Site is `cross-site` or `same-site` is rejected without effect, whatever its Origin. A state-changing request with the token and neither Sec-Fetch-Site nor Origin is accepted, and so is one whose Sec-Fetch-Site is `none`. The token is on neither stderr nor a command line. During a full session the process and its `git` children connect only to the rvw listener.
Verification: Planned Go HTTP tests. Network use checked manually with `nettop` across the process tree during a process test.

### AC-PLAT-001 — Platform and Git boundary

Covers: INV-PLAT-001, INV-PLAT-002
Expected: The build constraints exclude non-darwin targets. Code inspection finds no Git object parsing outside the `git` process boundary.
Verification: Planned build check and review inspection.

### AC-AGT-001 — Agent loop

Covers: REQ-AGT-001
Expected: An agent following the skill runs `rvw` in the background, receives the result after the human finishes, and addresses each comment, following a `human` comment where it conflicts with an `agent` one. Cancelling makes it stop and ask.
Verification: Planned manual run in Claude Code.

## Implementation discretion

- The HTTP API shape and the terminal UI's structure, as long as REQ-PERF-001 holds.
- The word-diff algorithm, within REQ-DIFF-003's cap.
- Visual design, colours and theme, provided both light and dark system appearances are readable.
- The review ledger's file format, provided it carries a format version, and the retention commit's message.
- The diagram layout module and the diagram view's keys and styling, within REQ-NAV-015.
