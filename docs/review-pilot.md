# Local review trials

This record belongs to the browser UI, which
[Q-75](decisions.md#q-75--terminal-ui-only) removes. Its browser tests and page steps no longer exist; the pilot
needs a new protocol before it can run on the terminal UI.

Revision 20 remains accepted. The Go review candidate implements the amendments in
[Q-69](decisions.md#q-69--evidence-for-go-review). No human timing sample is available.
Keep consumer roots, reference and implementation scans, cross-file imports and module
comparisons gated. No host has demonstrated a need or a private route for suppressing launch.

## Baseline and answer key

The original binary and browser tests were built from `708e246`. These answers come from
the fixture edits. The baseline column records observations, including known wrong answers.

| Fixture | Correct source-linked answer and limit | Baseline observation |
| --- | --- | --- |
| `evidenceWorld` in `cmd/rvw/derive_browser_test.go` | `lib/api.go:2–3` adds string and integer parameters to B and A respectively. One compatible claim overlaps both breaks. It establishes no caller count. | Two breaking rows, both flagged as disagreeing with entry 0. |
| Same module | `Emb` at unchanged `lib/emb.go:2` lost `base.Extra` at old `lib/base.go:3`. The changed file provides the only jump. | Modified Emb with “base.Extra: removed” and no cause link. |
| Same module | `Count` returns −1 at `lib/api.go:4` instead of 1. Check Files even if no API change is shown. | No API row. |
| Same module | New `bad/y.go:1` is malformed. Go identifies that package as `example.org/e/bad`, so the independent deletion of X at old `lost/x.go:2` remains visible. | Both exports reported removed. No package failure. |
| `TestSideEvidence` in the extractor suite | A deleted sole source removes F. A syntax error leaves the new side unchecked. Missing Go makes comparison unavailable. | Malformed sole source looked deleted. The no-Go Chrome case listed the libraries. |
| `TestBrowserInterfaceChanges` | Only `a.txt` changes. The three placed entries are agent claims. Diagram landing, selection and quoting remain available. | Text-only Chrome case passed. |
| `8050366..81ec3fc` | `internal/source/repo.go` old 49, new 59. Branch parameter 2 changes from bool to Head. An internal source break establishes no CLI change. | Breaking, before and after function types. The candidate additionally isolated parameter 2 and reported 127 rows with no unchecked work. |

Reproduce the historical evidence in a disposable local checkout at `81ec3fc` with `rvw last`.
`git diff 8050366 81ec3fc -- internal/source/repo.go cmd/rvw/main.go .golangci.yml go.mod`
also shows the extractor import, the corresponding allowlist and two direct and two indirect
requirements. Those declarations cannot prove selected versions.
`git grep -n 'source.Branch(' 81ec3fc -- '*.go'` finds two production uses in
`cmd/rvw/args.go:203` and `cmd/rvw/main.go:465` and six test matches. These are text matches.
The API comparison does not examine those consumers.

## Matched pilot

Run `sh docs/review-fixtures.sh 1` once per participant, numbering them consecutively from
one. It prints the private parent of 16 disposable repositories and an `observations.csv`
sheet. Follow the order within each path. Use the row's `task-variant/repo` directory.
Keep this key away from participants. Use a baseline binary built from `708e246` and a
separate candidate. In each task's `repo` run
`rvw validate --seed ../seed.json uncommitted` then `rvw uncommitted --seed ../seed.json`.
Use an isolated home for each review. For the file path use a PATH containing git and open
without Go. Have the participant replace the seeded comment with the answer, cite a side and
line, and finish. Check the edit in the delivered result. Remove each private fixture after
reconciliation.

| Task | Question for the reviewer | Key for A / B |
| --- | --- | --- |
| api-range | Which functions now require callers to supply arguments? | Both functions gained arguments at api.go 2–3. Read and Write / Pull and Push. One range covers both. |
| api-embedded | Which exported host lost a method, and why? | Buffer lost Extra / Queue lost Flush at host.go 2, caused by base.go old 3. Local still defines its own method. |
| api-missing | Can you establish removal? | No. only.go new 1 has a malformed clause. No verdict for Read / Pull. |
| api-text | What changed in the settings? | settings.txt 2, attempts 3→4 / 7→8. No Go candidate. |
| file-command | Which function can make the output negative? | limit in main.go new 4 returns −3 / −7. No signature edit. |
| file-method | Which receiver changed behaviour? | Buffer.Read / Queue.Pull at methods.go new 5. Parser is unchanged. |
| file-test | Which expectation changed? | TestRead / TestPull at lib_test.go new 4 now expects −3 / −7. No test run is implied. |
| file-text | What changed in the settings? | settings.txt 2, capacity 30→35 / 70→75. No syntax finding. |

Measure API and file tasks separately. Recruit at least six reviewers per path. Each tackles
all four pairs, eight unseen reviews. Alternate first UI by reviewer and task, swap the A/B
assignment independently, and separate the two members of each pair. Use local observation
only. The sheet assigns both UIs to each task, four trials apart. For each group of six,
each UI goes first three times per task and sees each variant three times per task.
Start the clock when the task is shown with a usable page. Stop at the first correct answer
with its source. Record delivery separately. Leave times blank for unfinished tasks. Use one
row per observation with the following fields.

```csv
reviewer,path,task,variant,ui,order,seconds,correct_source,misses,false_claims,noticed_unavailable,edited_comment_delivered,failure,timeout
```

Count unfinished work as missed. Keep failures and timeouts separate. Report raw counts,
task mix and correctly answered paired denominator. For pairs correct on both, report
min, median, p95 and max per UI and median paired percentage time reduction. The provisional
gate requires all automated cases, no additional misses or false coverage claims, no ordinary
diff regression, and at least 20% lower median paired time. A missing sample defers expansion.
Even a pass requires observed difficulty with the specific next question before a separate
experiment against the preceding UI. Keep the correctness fixes.

## Engineering measurements

Measured locally on macOS arm64, Go 1.27.4. These measurements do not estimate human speed.

- `RVW_TEST_STRESS=1 CI=true go test ./cmd/rvw -run '^TestBrowserSymbolsStress$' -count=1 -v`
  exercises 1,000 files of 10,000 lines, 500 comments and 30 file switches. Reuse the stress
  fixture on the baseline. Each file side contains 119,993 bytes. Git can deduplicate identical
  blobs across paths. The outline adds no Git reads or scratch writes. The API loader does no
  work on this test-only change.
- The isolated outline trial measured baseline medians of 33.3 and 33.7 ms to usable diff
  versus 33.6 and 33.4 ms with parsing alongside highlighting. One integrated run measured
  819 vs 841 ms from launch, 33.30 vs 34.25 ms median and 35.5 vs 51.7 ms p95 per switch.
  The GET took 19.40 vs 25.55 ms median. Replies grew from 996 to 1,193 bytes. Both peaked
  at one file request and seven diff rows. DOM peaks were 1,494 vs 1,470 elements, retained
  JS heap 1.973 MiB each after GC.
- To reduce the extra wait, the candidate now parses the two sides concurrently within the
  file request. It checks cancellation before starting each side and joins both. Three trials
  after this change measured 33.3, 33.6 and 33.3 ms median to usable diff, with 35.6, 35.5 and
  33.8 ms p95. Median GETs took 21.9–22.4 ms. The first launch took 832 ms, later launches
  reused Chrome. Three separate baseline runs measured 51.1, 33.1 and 33.4 ms median and
  165.6, 47.0 and 35.3 ms p95. The first baseline run had a 484 ms outlier. Keep the outline
  in the pilot. These small, noisy runs show no consistent delay to a usable diff.
- The server does more work per file. On an M2 Max,
  `go test ./internal/server -run '^$' -bench '^BenchmarkGoFileReview$' -benchmem -benchtime=20x`
  measured 19.3 ms and 1.20 MB allocated per baseline request versus 22.6 ms and 7.26 MB
  with the outline. These are cumulative allocations per request. The parser discards the
  ASTs before replying. The baseline used the same benchmark and generation header.
- `TestBrowserInterfacePages` exercised 500 overlapping claims and 127 findings across packages.
  Peak concurrency was one page and one quote batch. The Agent page mounted 30 rows.
  `TestOverlappingEntries` covers 5,000 × 500 potential associations. `TestChangeBudget`
  cuts a real 5,001-change package whole. `TestManyUncheckedDirectories` pages 1,000 failures.
- `TestCancellationStopsGo` measured 1.24–3.64 ms from cancellation through cleanup across
  ten runs with a blocked tool. A separate shortened one-second deadline trial took 9.1 ms
  past expiry to finish cleanup. The tests check process disappearance and empty scratch.
  These probes do not bound third-party type checker memory.

## Local job handoff

The shared skill is a candidate pending a complete default-browser human trial. No in-app
route has passed. The table records only local observations. No launch records or review
contents belong here.

| Host and permissions | Default browser | Private in-app transfer |
| --- | --- | --- |
| Local Codex session on macOS 26.6.2, installed CLI 0.177.4, private temporary storage and approved loopback and opener | Partial. Tracked the original job, verified 0700 directory and two 0600 files. Interrupted and reaped with status 130, empty result and saved draft. No human changes. Time to usable diff, switches and completed human delivery unmeasured. | Untested |
| Other Codex CLI, IDE and desktop modes | Untested | Untested |
| Claude Code CLI and Claude Desktop | Untested | Untested |
| Local VS Code with Copilot and other local harnesses | Untested | Untested |

`TestPrivateHandoff` ran the real jobs with a denied test opener, a simultaneous lock conflict
and separate private captures. Verified exactly 3,841,434 Markdown and 3,843,767 JSON bytes
through the last comment, status 0 for each owner and 1 for contention. The process and Chrome
suites separately cover Cancel, reload, page closure, signal races, failed delivery and draft
recovery. Automated tests cannot verify a human-to-agent handoff.

For each host record version, mode, permissions, time to usable diff, manual steps, switches,
actual exit, completeness and draft recovery. Mark each route pass, fail or untested.

1. Run the shared skill in the main interactive session against a disposable change. Check
   tracked wait and interruption. With a private capture larger than host display limits,
   compare the saved bytes and last comment for Markdown and JSON separately. Check that
   a human edit wins over an incompatible agent comment, and every instruction is addressed.
2. Test confirmed Cancel separately. Reload within the ten-second close grace and check
   authenticated presence keeps the draft. Close the last page and verify exit 4 and recovery.
   Delay snapshot creation, deny opening silently, interrupt before attachment, stop the
   parent and race Finish. Verify lock release and cleanup after reconciliation.
3. Run distinct jobs concurrently and contend for one snapshot. Check for crossed navigation,
   result truncation and transcript disclosure. Never adopt a URL from a lock failure.
4. Only in a private human-controlled top-level tab on the same Mac, transfer the original
   launch record while the first page is still live. Verify the diff, authenticated saves,
   tab storage, reload, keyboard, selection, edits and refresh. Close the first page, wait
   through grace and edit again. Repeat with the survivor suspended. A delivered close
   notice and ten seconds without presence must preserve the draft and exit 4. Skip shared,
   forwarded, framed or automated surfaces. Keep default and transfer results separate.
