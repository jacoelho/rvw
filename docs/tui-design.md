# TUI design

Status: built. Its lasting parts are in [architecture.md](architecture.md#terminal-ui-contract-revision-23-proposed) and
[decisions.md](decisions.md#q-72--terminal-ui); this file is deleted together with the specs of this task. It covers components, APIs and boundaries for the terminal client. What the
TUI must do is in [tui-launch](../specs/tui-launch.md) and [tui-review](../specs/tui-review.md); entry IDs below refer
to them.

**Visual thesis:** the diff is the screen; everything else is a quiet edge that says where you are and what is left.

## Decisions

1. The TUI is a second client of the loopback API. It never imports `internal/source`, or reads the draft file or Git.
2. The JSON shapes get one Go owner, `internal/reviewapi`, used by the server and the Go client.
3. File order, groups, filtering and file-name ranking move from `web/src` to the server (TUR-4).
4. Components are plain packages under `internal/tui`. They take data and return a typed action. They know neither the
   client, nor the root, nor each other.
5. A running review gets a record that `rvw attach` can find, with an ID that is not secret.

## Packages

```text
cmd/rvw ──▶ internal/pane          detect Rex or herdr, open a pane
   │  └───▶ internal/tui           root model, store, key routing, effects, layout
   │           ├─▶ filetree  diffview  composer  diagramview  ifaceview  palette  finish
   │           │        └─▶ rows, theme
   │           └─▶ internal/reviewclient ──▶ internal/reviewapi
   └──────▶ internal/server ──▶ internal/arrangement
                    └─────────────────────▶ internal/reviewapi
```

| Package | Owns | Must not import |
| --- | --- | --- |
| `internal/reviewapi` | Request and reply types, header names, enum values, the span encoding | `server`, `review`, `source`. It may import the leaf types of `highlight` and `worddiff`, so encoding copies nothing |
| `internal/reviewclient` | HTTP, the token, the page ID, status codes to errors, strict decoding, reply size limit | `tui`, `server`, Bubble Tea |
| `internal/arrangement` | Groups, shown order, tree rows, the filter, file-name ranking. Pure functions | `server`, HTTP |
| `internal/pane` | Which host wins, its command line, shell quoting | `review`, `tui` |
| `internal/review` (existing) | Adds the running-review record beside the lock it already owns | |
| `internal/tui` | The only `Update`, every effect, focus, overlays, layout, the confirmed review state | `server`, `source`, `review` |
| `internal/tui/<component>` | One region: its cursor, scroll and drawing | `reviewclient`, `tui`, other components |
| `internal/tui/rows` | Rows of different heights to screen rows | everything but the standard library |
| `internal/tui/theme` | Every style, by role: the dark and light palettes and the one without colour | everything but Lip Gloss, `cells` and the class names of `highlight` |

`depguard` allowlists in `.golangci.yml` enforce the table. Only `cmd/rvw` reads the environment.

## Wire API

All routes keep the existing authentication, Host check and generation header.

| Change | Shape | Reason |
| --- | --- | --- |
| New `GET /api/arrangement?order=agent\|tree&filter=` | `{"version":3,"order":[4,0,1],"rows":[{"kind":"vendored","key":"d:vendor","label":"vendor","depth":0,"count":2,"collapsed":true},{"kind":"file","key":"f:4","label":"api.go","depth":1,"file":4}]}` | One owner for order and groups. `order` ignores the filter. A row contains the deeper rows after it. `collapsed` is the starting state; a client keeps its own toggles by `key` |
| New `GET /api/files?q=` | `{"files":[{"file":4,"ranges":[[0,3]]}]}`, best first, at most 50, as the page shows today | One copy of the ranking rule |
| New `GET /api/draft` | The session's `comments`, `summary`, `viewed`, `hide_whitespace`, plus the counter `draft` | Reload after another client's write (TUL-12) without the whole session |
| New `GET /api/presence` | Reply headers at once, then no bytes until the session ends | A lost connection is that client's close notice (TUL-11) |
| `GET /api/status` gains `draft` and `arrangement` | Counters | Say when to reload each. `arrangement` rises when generated or whitespace-only marks land, or Hide whitespace changes |
| `maxStatusInterval` 5 s to 4 s | | At 5 s plus one request, TUL-12's 5 s limit fails |

`draft` is one counter in `review.Session`, raised under the lock that saves the draft. It starts at 1 for each
process and is not persisted. The reply of `/api/session` does not have it: a client starts from 0, and reads the draft
once when the first status names another value. A client's own write also raises it, so each write causes one more
read of the draft. A header with the counter on each write was rejected: it saves that one small read, and costs a
second rule for when a counter is current.

Files that already had a comment are grouped from the comments present when the generation started. Today each page
load decides this again, so two clients could show different orders (TUR-21).

## Go API

### Callers

```go
func attach(ctx context.Context, dir, worktree string, tty *os.File) error {
	running, err := review.RunningReviews(dir, worktree)
	if err != nil {
		return err
	}
	if len(running) == 0 {
		return errors.New("no review runs in this worktree")
	}
	client, err := reviewclient.New(running[0].URL) // several: tui.Choose first (TUL-8)
	if err != nil {
		return err
	}
	_, err = tui.Run(ctx, tui.Config{Client: client, Terminal: tui.Terminal{File: tty, Environ: os.Environ()}})
	return err
}

func (r *root) moveList(n int) tea.Cmd {
	r.tree.Move(n)
	if file, ok := r.tree.File(); ok {
		return r.wantFile(file)
	}
	return nil
}
```

### reviewclient

```go
// New parses the review URL that rvw printed. It does no I/O. Its error never contains the URL, which holds the token.
func New(reviewURL string) (*Client, error)

func (c *Client) Session(ctx context.Context) (reviewapi.Session, error)
func (c *Client) Status(ctx context.Context, countsFrom int) (reviewapi.Status, error)
func (c *Client) Refresh(ctx context.Context) (reviewapi.Refresh, error)
func (c *Client) Cancel(ctx context.Context) error

// Hold keeps this client counted as open until ctx ends. It returns ErrEnded when the review ends first.
func (c *Client) Hold(ctx context.Context) error

// At returns the calls that read or change generation id. It does no I/O.
func (c *Client) At(id uint64) Generation

func (g Generation) File(ctx context.Context, i int) (reviewapi.FileDiff, error)
func (g Generation) Arrangement(ctx context.Context, o reviewapi.Order, filter string) (reviewapi.Arrangement, error)
func (g Generation) Draft(ctx context.Context) (reviewapi.Draft, error)
func (g Generation) CreateComment(ctx context.Context, id string, at reviewapi.Placement, body string) (reviewapi.Comment, error)
func (g Generation) UpdateComment(ctx context.Context, id string, version int64, body string) (reviewapi.Comment, error)
func (g Generation) Finish(ctx context.Context) (reviewapi.Delivery, error)
```

The other generation-bound routes follow the same form: context, quotes, search, derived report, delete, viewed,
hide whitespace, earlier copy, summary and result.

- A generation-bound call without a generation does not compile, because those methods exist only on `Generation`.
- `Client` is safe for concurrent use. Results belong to the caller. There is no `Close`.
- Callers can test for `ErrSuperseded` (409 with a generation: load the session again), `ErrStaleEdit` (412: load the
  draft again), `ErrEnded` (410) and `*RefusedError` (status and the server's reason). Other errors are transport errors.
- The client never retries. A retried create uses the same comment ID, so a lost reply gives `ErrStaleEdit` and not a
  second comment.
- Replies over 256 MiB and unknown members are errors. A *missing* member is not detected and decodes as zero. The
  record's build check (below) is what keeps both ends equal.

### pane, review and tui

```go
// Detect returns the innermost pane host that the environment names, and false when there is none.
func Detect(getenv func(string) string) (Host, bool)

// Open runs argv in a new pane to the right, in directory dir. The focus stays where it is.
// It returns when the host accepted the command, which does not show that argv started.
func (h Host) Open(ctx context.Context, dir string, argv []string) error

// RunningReviews returns the live reviews of worktree whose records are in dir, oldest first.
func RunningReviews(dir, worktree string) ([]Running, error)

// Choose asks which of several running reviews to open. It is false when the user quits instead.
func Choose(ctx context.Context, terminal Terminal, choices []Choice) (index int, chosen bool, err error)

// Run shows the review until the user quits, the review ends or ctx ends. It restores Terminal before it returns.
func Run(ctx context.Context, c Config) (Outcome, error)
```

`tui.Config` holds the client, the terminal file and two functions, `OpenBrowser` and `Copy`, so tests start no
process. `Run` uses the terminal it is given for input and output, because stdin may carry the seed and stdout the
result.

### The running-review record

The lock file holds the URL alone today, so no command can find "this worktree's reviews". It becomes
`{id, url, worktree, source, started, build}`, still mode 0600. A record is live only while its lock is held; a killed
rvw leaves its record behind. The pane runs `rvw attach <id>`: the ID is random, grants nothing, and survives a
refresh, which changes the draft key. The token is only in the file (TUL-6). Without an ID, `rvw attach` asks which of
several reviews of the worktree to open.

## Components

Every component is a concrete struct field of the root. There is no shared component interface, registry or message
bus. The list of running reviews is not a component: it runs before there is a client, as a small program of its own in
`internal/tui`. The root turns a key into an action through its one table and calls the component's method for it, such as `Move`
or `Fold`. A component therefore knows no key, and the root reads the result, such as the selected file, instead of
receiving a message. The column "What the user can ask" lists what each component offers.

| Component | Its own state | Data given to it | What the user can ask |
| --- | --- | --- | --- |
| `filetree` | selected file, toggles by row key, scroll, filter text | arrangement rows, viewed marks, counts | show file, go to diff, toggle viewed for a file or group, order changed, filter changed |
| `diffview` | cursor line, range, scroll both ways, wrap, open gaps | one file's diff, its comments | comment on target, edit, delete, still applies, expand gap, toggle viewed, changed symbols |
| `composer` | text, cursor | starting text | save, discard |
| `diagramview` | `Nodes`: the selected node. `Drawing`: scroll both ways | one diagram | the files of the selected node |
| `ifaceview` | selected row, filter | one report page | next page, package filter, scope details, open file at line |
| `palette` | query, selected result | ranked files, content matches | query changed, open file at line |
| `finish` | selected part and button, comment at the cursor, agent-only filter | comments, the drawn summary and editor boxes, a note | next part or button, agent only, the comment or the button that is selected |

```go
// SetRows replaces the rows. The selected file and the collapsed groups stay, matched by file and row key.
// Model keeps rows, so the caller must not change them.
func (m *Model) SetRows(rows []reviewapi.ArrangementRow)
func (m *Model) Move(n int)
func (m *Model) File() (int, bool)
func (m *Model) Resize(height int)
func (m *Model) View(t theme.Theme, f Facts, width int, cursor theme.Cursor) string
```

Contracts that the signatures do not show:

- **The editor under a line.** `diffview.SetInset` keeps rows free below a line or in place of a comment, and
  `InsetAt` says where they are. The root draws `composer` there, so the two never import each other. While the editor
  is open, the diff scrolls with the text cursor.
- **One write at a time.** The root sends the changes of the draft, and the reads of it, from one queue of at most 64.
  So a reply never shows an older draft than the reply before it. After the human quits, the queue has 2 s to finish.
  Copying and sending go through the same queue, so they include every change before them.
- **The end of a send.** The server stops right after it answers a send. While the root waits for that answer, the end of
  the connection does not close the program. A review that did not reach the agent is shown until the human closes it.
- **The root alone changes review state**, and only after the server saved it, as `State` does on the web.
- **Copies share memory.** A kept copy of a `composer.Model` changes when the current one is edited, because Bubbles'
  text area shares its buffer. Keep `Text()`, never an old model.
- **Text the editor alters.** Bubbles turns a tab into four spaces, a CRLF into two line ends, drops control
  characters and cuts at 10,000 lines. Bodies are already stored with LF. Saving untouched text sends nothing. A
  comment that would lose anything but its tabs does not open, and the bottom row names the browser instead.
- **Word ranges** are UTF-16 offsets on the wire. One function in `worddiff` converts them to byte offsets.
- **Hidden characters** become marks in the TUI, as on the web; Q-70 rejects doing it on the server. The Go port and
  `visible.ts` are tested against one shared file of cases.
- **Diagrams.** `tuios.dev/sketch` v0.4.0 gives no cell positions and ignores node styles in text. The drawing is
  therefore a picture, and a node list beside it holds the selection (TUR-17). A diagram that cannot be drawn shows its
  list and the reason.

## Keys, focus and layout

One key goes to one owner, in this order: open dialog, focused editor, active region, global. Ctrl+C, Ctrl+K and Ctrl+S
are checked before the editor; the text area's own Ctrl+K binding is off. One table of bindings feeds matching,
the bottom row and the `?` window. Esc goes back one level and never quits. `q` and Ctrl+C open the quit question (TUL-24).

How focus, cursor and keys look is in [Panels](#panels).

| Pane size | Layout |
| --- | --- |
| under 40x10 | the size needed |
| 40 to 99 columns | file list or diff, with a key to switch |
| 100 columns or more | list of 32 columns, then the diff |
| diff area of 100 or more (pane of 133) | side by side, when chosen |

## Mouse

The TUI asks the terminal for clicks, drags and the wheel, so the terminal's own text selection needs its modifier key,
usually Option or Shift. A click moves the focus and the cursor, a drag over line numbers selects lines, and the wheel
scrolls what is under the pointer. Views, buttons and comments in Finish take clicks too. A key can do everything the
mouse can.

## Panels

The mockups below were drawn from one key table by a throwaway script. Colour is not shown; every state must read without it.

### Frame

- **Header:** the source, the views with their number key and count, viewed files, comments. The shown view is in brackets. A view with no content is left out, and so is its key.
- **Panel:** a title row over a rule, with one line between panels and no boxes. The focused panel has a bold title and a heavy rule (`━`). Its cursor is `▸`; the cursor of the other panel is `·`.
- **Notice row:** present only while something needs the human, always with its key: the change moved on (`r`), a save failed (`ctrl+s`), comments were moved by a refresh (`esc`).
- **Bottom row:** a short message when there is one, then the keys of the focused panel, most used first. A hint that does not fit is left out whole, from the right. `? keys` always stays, except in dialogs and editors, which have no `?`.
- **Dialog:** a box over the review. It takes every key, and the bottom row shows only its keys.

### Files

```text
 rvw  branch main..HEAD  [1 Files 23] 2 Diagrams 1  3 Interface 22          7/23 viewed  3 comments
 Files  agent order          23 │ M internal/iface/derive.go  +143 -19                   not viewed
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┼───────────────────────────────────────────────────────────────────
 ▾ Which languages are h…   1/3 │            @@ -3,16 +3,146 @@ package iface
  ✓ M language.go           +12 │     9   14   )
    A language_test.go      +74 │    10   15
    M highlight.go   ●1 +37 -24 │    11      - // Request is what an extractor derives from: the c…
 ▾ iface owns derivation    0/3 │    12      - // tree.
▸   M derive.go     ●2 +143 -19 │         16 + // MaxTreeBytes bounds the bytes an extractor write…
    A derive_test.go       +174 │         17 + const MaxTreeBytes = 2 << 30
    M iface_test.go     +10 -13 │            ╭ You  new 17
 ▾ Not in a step           6/12 │            │ Why 2 GiB? The contract says 1 GiB for one side.
  ✓ M README.md           +4 -1 │            ╰
  ✓ R docs/keys.md        +2 -2 │         18 +
 ▸ Generated                0/2 │         19 + // timeout bounds one derivation.
 ▸ Reviewed, unchanged      3/3 │         20 + const timeout = 120 * time.Second
                                │    13   21
                                │    14   22   type Extractor interface {
                                │         23 +     Language() language.ID
 enter go to diff  v viewed, next  / filter  ctrl+s finish  j k file  ctrl+k search  t order  ? keys
```

Moving in the list shows the file at the cursor. On a step or group heading the right panel shows the step's description and files, and `v` marks all its files.

```text
 rvw  branch main..HEAD  [1 Files 23] 2 Diagrams 1  3 Interface 22          7/23 viewed  3 comments
 Files  agent order          23 │ Step 2 of 2  iface owns derivation                     0/3 viewed
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┼───────────────────────────────────────────────────────────────────
 ▾ Which languages are h…   1/3 │ The iface package derives the Go API report on its own.
  ✓ M language.go           +12 │ Read derive.go first; the tests follow the same order.
    A language_test.go      +74 │
    M highlight.go   ●1 +37 -24 │ M derive.go           +143 -19
▸▾ iface owns derivation    0/3 │ A derive_test.go      +174
    M derive.go     ●2 +143 -19 │ M iface_test.go       +10  -13
    A derive_test.go       +174 │
    M iface_test.go     +10 -13 │
 ▾ Not in a step           6/12 │
  ✓ M README.md           +4 -1 │
  ✓ R docs/keys.md        +2 -2 │
 ▸ Generated                0/2 │
 ▸ Reviewed, unchanged      3/3 │
                                │
                                │
                                │
 enter fold  v all viewed  / filter  ctrl+s finish  j k file  t order  q quit  ? keys
```

On a comment, the bottom row changes to what can be done with it.

```text
 rvw  branch main..HEAD  [1 Files 23] 2 Diagrams 1  3 Interface 22          7/23 viewed  3 comments
 Files  agent order          23 │ M internal/iface/derive.go  +143 -19                   not viewed
────────────────────────────────┼━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
 ▾ Which languages are h…   1/3 │            @@ -3,16 +3,146 @@ package iface
  ✓ M language.go           +12 │     9   14   )
    A language_test.go      +74 │    10   15
    M highlight.go   ●1 +37 -24 │    11      - // Request is what an extractor derives from: the c…
 ▾ iface owns derivation    0/3 │    12      - // tree.
·   M derive.go     ●2 +143 -19 │         16 + // MaxTreeBytes bounds the bytes an extractor write…
    A derive_test.go       +174 │         17 + const MaxTreeBytes = 2 << 30
    M iface_test.go     +10 -13 │▸           ┏ You  new 17
 ▾ Not in a step           6/12 │            ┃ Why 2 GiB? The contract says 1 GiB for one side.
  ✓ M README.md           +4 -1 │            ┗
  ✓ R docs/keys.md        +2 -2 │         18 +
 ▸ Generated                0/2 │         19 + // timeout bounds one derivation.
 ▸ Reviewed, unchanged      3/3 │         20 + const timeout = 120 * time.Second
                                │    13   21
                                │    14   22   type Extractor interface {
                                │         23 +     Language() language.ID
 enter edit  x delete  tab list  ctrl+s finish  ] [ comments  c new comment  v viewed, next  ? keys
```

Side by side, each side is a panel of its own, so `c` always has one target.

```text
 rvw  branch main..HEAD  [1 Files 23] 2 Diagrams 1  3 Interface 22                                                  7/23 viewed  3 comments
 Files  agent order          23 │ M internal/iface/derive.go  +143 -19                                                           not viewed
────────────────────────────────┼─ Old ───────────────────────────────────────────────┼━ New ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
 ▾ Which languages are h…   1/3 │        @@ -3,16 +3,146 @@ package iface             │
  ✓ M language.go           +12 │    9   )                                            │   14   )
    A language_test.go      +74 │   10                                                │   15
    M highlight.go   ●1 +37 -24 │   11 - // Request is what an extractor derives      │   16 + // MaxTreeBytes bounds the bytes an
 ▾ iface owns derivation    0/3 │   12 - // tree.                                     │▸  17 + const MaxTreeBytes = 2 << 30
·   M derive.go     ●2 +143 -19 │       ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌  │   18 +
    A derive_test.go       +174 │       ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌  │   19 + // timeout bounds one derivation.
    M iface_test.go     +10 -13 │       ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌  │   20 + const timeout = 120 * time.Second
 ▾ Not in a step           6/12 │   13                                                │   21
  ✓ M README.md           +4 -1 │   14   type Extractor interface {                   │   22   type Extractor interface {
  ✓ R docs/keys.md        +2 -2 │       ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌  │   23 +     Language() language.ID
 ▸ Generated                0/2 │       ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌  │   24 +     Packages(files []File) []string
 ▸ Reviewed, unchanged      3/3 │   18   }                                            │   26   }
                                │                                                     │
                                │                                                     │
                                │                                                     │
 c comment  tab list  ctrl+s finish  v viewed, next  j k file  n p hunk  ] [ comments  V select  w wrap  s unified  q quit  ? keys
```

Under 100 columns one panel fills the screen, and `tab` switches.

```text
[1 Files] 2 Diagrams  3 Interface   7/23
 M internal/iface/derive.…   not viewed
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
            @@ -3,16 +3,146 @@ package i
     9   14   )
    10   15
    11      - // Request is what an ex…
    12      - // tree.
▸        16 + // MaxTreeBytes bounds t…
 c comment  tab list  ? keys
```

### Writing a comment

```text
[1 Files 23] 2 Diagrams 1  3 Interface 22               7/23 viewed  3 comments
 M internal/iface/derive.go  +143 -19                                not viewed
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
            @@ -3,16 +3,146 @@ package iface
     9   14   )
    10   15
    11      - // Request is what an extractor derives from: the changed files
    12      - // tree.
         16 + // MaxTreeBytes bounds the bytes an extractor writes for one sid…
         17 + const MaxTreeBytes = 2 << 30
            ╭ New comment  new 17 ─────────────────────────────────────────────
            │ Why 2 GiB? The contract says
            │ 1 GiB for one side.▏
            │
            ╰──────────────────────────────────────────────────────────────────
         18 +
         19 + // timeout bounds one derivation.
 ctrl+s save  enter new line  esc close
```

`esc` closes the editor. When the text is not saved it asks first: `y` drops the text, `n` or `esc` goes on writing.

### Diagrams

```text
 rvw  branch main..HEAD   1 Files 23 [2 Diagrams 1] 3 Interface 22          7/23 viewed  3 comments
 Nodes                        4 │ Who owns an interface derivation                   diagram 1 of 1
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┼───────────────────────────────────────────────────────────────────
  ~ cmd/rvw: NewExtrac…  1 file │
▸ ~ server: reads + sl… 2 files │ ╭──────────────────────────╮            ╭────────────────────── ›
  ~ iface: Eligible.De…  1 file │ │ ~ cmd/rvw: NewExtractors ├─Extractors─▶ ~ server: reads + slo ›
  + language: ID, Of     1 file │ ╰──────────────────────────╯            ╰───────────┬────────── ›
                                │                                                     │ Derive
                                │                                         ╭───────────▼────────── ›
                                │                                         │ ~ iface: Eligible.Der ›
                                │                                         ╰───────────┬────────── ›
                                │                                                   + │ Of
                                │                                         ╭───────────▼────────── ›
                                │                                         │ + language: ID, Of    ›
                                │                                         ╰────────────────────── ›
                                │
                                │
                                │ + added  - removed  ~ modified   › more to the right
                                │
 enter open file  esc back to file  ctrl+s finish  tab drawing  d D diagram  q quit  ? keys
```

The drawing has square boxes, because sketch marks nothing in text itself: rvw puts the signs into the labels. The
legend below it also names the sides that go on (`more ← → ↑ ↓`). A node with several files shows them in a dialog.

### Interface changes

```text
 rvw  branch main..HEAD   1 Files 23  2 Diagrams 1 [3 Interface 22]         7/23 viewed  3 comments
 Changes  all                22 │ Place  modified, breaking                                  1 of 4
────────────────────────────────┼━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  + Supports                    │  changed from func(context.Context, Placer, []Extracted, int)
  + Eligible                    │  to func(context.Context, Placer, []Extracted)
· ~ Place              breaking │
  - Placer.ChangedFile breaking │▸ Before  internal/iface/derive.go:76
  - Placer.ChangedLin… breaking │  - func Place(ctx context.Context, p Placer,
  + Placer.Marks       breaking │        extracted []Extracted, maxLines int) error {
  + Request.Limit               │
                                │  After   internal/iface/derive.go:206
                                │  + func Place(ctx context.Context, p Placer, extracted []Extra…
                                │
                                │  Only package internal/iface
                                │  2 packages not checked
                                │
                                │
                                │
                                │
 enter open  tab changes  f filter  b B breaking  esc back to file  ctrl+s finish  q quit  ? keys
```

In the details, `↑↓` moves between the parts that `enter` can open: the declaration before and after, linked causes, "only this package", packages not checked, and more rows. Everything the browser offers as a button here is such a row, so it needs no key of its own.

### Finish

```text
[1 Files 23] 2 Diagrams 1  3 Interface 22               7/23 viewed  3 comments
 ╭─ Finish review ────────────────────────────────────────────────────────────╮
─│ Summary (optional)                                                         │─
 │ │ The limit needs a reason. The rest is good.                              │
 │ │                                                                          │
 │                                                                            │
 │ Comments  3                                                      show: all │
 │ ▸ You   internal/iface/derive.go:17                                        │
 │         Why 2 GiB? The contract says 1 GiB…                                │
 │   Agent internal/iface/derive.go:23                                        │
 │         Renamed on purpose, see step 2.                                    │
 │   Agent highlight.go:40-44                                                 │
 │         This branch has no test.                                           │
 │                                                                            │
 │ 16 of 23 files not viewed                                                  │
 │ Discard review                     Copy   Copy and send   Send review      │
 │                                                                            │
 ╰────────────────────────────────────────────────────────────────────────────╯
    18   26   }
 ctrl+s send  tab buttons  enter edit  x delete  X delete all  a agent only
```

`ctrl+s` saves in an editor, opens Finish elsewhere and sends in Finish, as `⌘↵` does in the browser. The line above the buttons says how many files are not viewed. Where the terminal reports key repeats, a repeated `ctrl+s` is ignored.

### Notices

```text
 rvw  branch main..HEAD  [1 Files 23] 2 Diagrams 1  3 Interface 22          7/23 viewed  3 comments
 Files  agent order          23 │ M internal/iface/derive.go  +143 -19                   not viewed
────────────────────────────────┼━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
 ▾ Which languages are h…   1/3 │            @@ -3,16 +3,146 @@ package iface
  ✓ M language.go           +12 │     9   14   )
    A language_test.go      +74 │    10   15
    M highlight.go   ●1 +37 -24 │    11      - // Request is what an extractor derives from: the c…
 ▾ iface owns derivation    0/3 │▸   12      - // tree.
·   M derive.go     ●2 +143 -19 │         16 + // MaxTreeBytes bounds the bytes an extractor write…
    A derive_test.go       +174 │         17 + const MaxTreeBytes = 2 << 30
    M iface_test.go     +10 -13 │            ╭ You  new 17
 ▾ Not in a step           6/12 │            │ Why 2 GiB? The contract says 1 GiB for one side.
 ! The changes under review have changed since this snapshot was taken.  r refresh
 c comment  tab list  ctrl+s finish  v viewed, next  j k file  n p hunk  ] [ comments  ? keys
```

| State | What the panel shows |
| --- | --- |
| A file is loading for more than 200 ms | `Loading…` in the panel; the keys keep working |
| Binary, submodule or too large file | The reason, and `C` comment on file |
| The filter matches nothing | `No file matches "x"`, and `esc` clear |
| No interface changes match the filter | `No matching changes`, and `f` filter |
| A diagram cannot be drawn | The node list and the reason |
| A save failed | The text stays in the editor, with the reason |
| The review moved to a new snapshot in another client | The TUI loads it and keeps the shown file when it still exists |
| The agent did not get the result | What happened, `c` copy review, `q` close |

### Keys

These hold wherever no dialog or editor is open:

| Key | Action |
| --- | --- |
| `1 2 3` | files, diagrams, interface |
| `tab` | next panel |
| `j k` | next, previous file |
| `d D` | next, previous diagram |
| `/` | filter files |
| `ctrl+k` | search |
| `ctrl+s` | finish review |
| `r` | refresh |
| `h` | hide whitespace |
| `o` | open in browser |
| `esc` | back |
| `?` | keys |
| `q ctrl+c` | quit |

`ctrl+c` also works in dialogs and editors. Panels add their own keys; `↑↓`, `pgup pgdn`, `home end` move in all of them:

| Panel | Keys |
| --- | --- |
| File list | `enter` go to diff, or fold a group; `v` viewed, or all in the group; `t` agent order or tree |
| Diff | `← →` sideways, `n p` next, previous hunk, `]` `[` next, previous comment, `c C` comment on line, on file, `V` select lines, `enter` edit comment, show lines, `x` delete comment, `v` viewed, next unviewed file, `s w` split, wrap, `S` changed symbols |
| Earlier comment | `enter` still applies: copies it into this review |
| Selecting lines | `c` comment on the lines, `↑↓` extend, `esc` cancel |
| Comment editor | `ctrl+s` save, `enter` new line, `esc` close |
| File filter | `enter` keep filter, `↑↓` move, `esc` clear |
| Diagram nodes | `enter` open file, `tab` drawing |
| Diagram drawing | `↑↓←→` scroll, `tab` nodes |
| Interface changes | `enter` open, `f` all, breaking or agent, `b` `B` next or previous breaking, `tab` details |
| Search | `enter` open, `↑↓` move, `esc` close |
| Changed symbols | `enter` open, `tab` before or after, `a` show all, `esc` close |
| Finish, summary | `ctrl+s` send, `tab` comments, `enter` new line, `esc` back to review |
| Finish, comments | `ctrl+s` send, `tab` buttons, `enter` edit, `x` delete, `X` delete all, `a` agent only, `c` review comment, `esc` back |
| Finish, buttons | `enter` use, `tab` next, `ctrl+s` send, `esc` back to review |
| Question | `y` does it, `n` or `esc` does not. `enter` does nothing |
| Running reviews | `enter` open, `↑↓` move, `q` quit |

`x`, `X`, Discard review and quitting ask first and say what is lost.

### Taken from other tools

| Source | Taken | Not taken |
| --- | --- | --- |
| [rednafi/rexdiff](https://github.com/rednafi/rexdiff) | Numbered views in the header, title rows without boxes, a bottom row that follows the focus, one key table for matching and help | Comment list window, resizing the list, sending to an agent: the web UI has none of these |
| [victorvf/rexdiff](https://github.com/victorvf/rexdiff) | Counts in the header, position such as "1–29 of 29", questions with `y` | Results in the bottom row |
| [reviewr.nvim](https://github.com/paul-enz/reviewr.nvim) | A window with all keys, a quit question that counts what is lost | Enter confirms: too easy to press by habit |

## Lifecycle, failure and bounds

- **Start in a terminal:** rvw shows the TUI in its controlling terminal when it runs in the foreground there and TERM
  names a terminal that can draw. Its messages wait until the TUI has closed, and so does a result that goes to a
  terminal; a redirected result is written at once, so the TUI can still say that the write failed.
- **Start by an agent:** rvw listens, writes the record, opens the pane and waits. When no TUI holds a presence connection after
  10 s, it opens the browser (TUL-22). `server.Held` tells it that one does. herdr types the command into a shell, so
  the command replaces that shell with `exec`, and the pane closes with it. rvw keeps signal handling; Bubble Tea's own handler is off.
- **Presence:** a lost connection starts the existing 10 s grace. The client connects again at once, which stops it.
  The browser keeps its close notice.
- **Work:** one slot each for file, context, search, quotes and report. A new request cancels the old one, and a late
  reply is dropped by generation and request number. Writes run one at a time in order; at most 64 wait, then input
  that writes is refused with a message.
- **Stop:** cancel reads, restore the terminal, then wait up to 2 s for a write in flight. Log lines are held until
  the terminal is restored.
- **Drawing:** only visible rows are built. One file is kept in memory.

## Rejected

- **The TUI calls `review` and `source` directly.** A pane is another process, and the draft has one writer.
- **A shared `Component` interface.** Regions need different data and return different actions, so it would hide types
  and save no code.
- **Generated Go and TypeScript types from an OpenAPI file.** It adds a tool and a third description of the shapes.
- **Porting `arrangement.ts` and `fuzzy.ts` to Go beside the originals.** Two copies of a rule would drift.
- **Heartbeats from the TUI.** The operating system already reports a dead process by closing its connection.
- **A pane command with the URL.** `ps` would show the token.

## Accepted decisions this changes

| Decision | Change |
| --- | --- |
| Q-04 | A second client, in a terminal |
| Q-42 | Still no heartbeat, but the TUI is noticed by its connection |
| Q-47 | File-name ranking moves to the server (accepted by the repository owner on 2026-12-22, TUR-22). Its objection, a round trip for each key press, was about cost; here it buys one copy of the rule |
| Q-61 | Arrangement moves to the server. Its objection was that marks arrive later and regroup the page; the version counter covers that |

These need a contract revision that the repository owner accepts.

## Tests

Behaviour each package's tests check: reply bytes unchanged by the move to `reviewapi`; arrangement cases taken from
`web/test/arrangement.test.mjs`; every binding in help resolves to the action it names, in every mode; views at 39, 40,
99, 100, 132 and 133 columns, with and without colour, in light and dark, with wide characters; `kill -9` on the TUI ends
the review with status 4; a PTY test that the terminal is restored after quit, error and panic.
