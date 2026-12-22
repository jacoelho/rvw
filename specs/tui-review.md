# TUI review screen

## TUR-1 Scope of the first version

Rule: The TUI does everything the web UI does.
Case: a change with review steps, Go interface changes, earlier comments and 40 files is opened in the TUI.

## TUR-2 Diagrams

Rule: The TUI draws the diagram with box characters.
Case: the agent's seed has one diagram of 12 nodes and 15 edges.
Rejected: The TUI lists each diagram's nodes and edges as text, and a node opens its files. | The TUI says how many diagrams there are and names the key that opens the browser.

## TUR-3 Who can reuse the components

Rule: The components are internal packages that only rvw can import.
Case: another of your Go programs wants rvw's file tree and diff pane.
Rejected: The components are public packages in the rvw module. | The components are a separate Go module with its own releases.

## TUR-4 File order

Rule: The server computes the file order and groups, and the TUI and the web UI both show them.
Case: a change with review steps, one vendored directory and one generated Go file.

## TUR-5 Keys

Rule: Every key without ⌘ in the README's browser key list does the same thing in the TUI.
Case: the human presses `v` on a file in the TUI.

## TUR-15 Keys that use ⌘ in the browser

Rule: The TUI uses Ctrl+K for ⌘K and Ctrl+S for ⌘↵.
Case: the human saves a comment in a terminal that never passes ⌘ on.

## TUR-6 Mouse

Rule: The TUI supports clicking, wheel scrolling and dragging across line numbers to select a range.
Case: the human drags from line 40 to line 44.

## TUR-7 Writing a comment

Rule: A comment is written in a multi-line editor inside the TUI, under its line.
Case: the human starts a comment on line 40.

## TUR-8 Side-by-side view in a narrow pane

Rule: The TUI shows the unified view while the diff area is narrower than 100 columns, and keeps the side-by-side choice.
Case: side by side is chosen, and the pane is resized to 90 columns.

## TUR-9 File list in a narrow pane

Rule: Below 100 columns the TUI shows either the file list or the diff, and a key switches.
Case: the TUI opens in an 80-column pane.

## TUR-10 Terminal too small

Rule: Below 40 columns or 10 rows the TUI shows only the size it needs.
Case: the pane is resized to 30 columns.

## TUR-11 Colours

Rule: The TUI uses a light or dark palette to match the terminal's background.
Case: the terminal reports a white background.

## TUR-12 No colour

Rule: With NO_COLOR set, added and removed lines and the cursor are still told apart by signs and text style.
Case: `NO_COLOR=1 rvw attach`.

## TUR-13 Control characters in reviewed code

Rule: Escape sequences and hidden characters in code show as visible marks and never reach the terminal raw.
Case: a changed line contains an escape sequence that sets the window title.

## TUR-14 Copy

Rule: Copy puts the Markdown review on the macOS clipboard.
Case: the human chooses Copy in the Finish screen.

## TUR-16 Diagram wider than the pane

Rule: The diagram keeps its full size, and the view scrolls in both directions.
Case: a diagram of 60 nodes and 150 edges needs 854 columns in a 100-column pane.

## TUR-17 Diagram nodes

Rule: Nodes are selected in a list beside the drawing, and Enter opens the node's file or lists its files.
Case: a node names three files.

## TUR-18 Change marks in a diagram

Rule: Added, removed and modified parts carry the signs +, - and ~ in the drawing, without colour.
Case: the agent marked an edge as removed.

## TUR-19 Quitting with unsaved text

Rule: The quit question says that unsaved comment text will be lost.
Case: the human presses Ctrl+C with a half-written comment on line 40.

## TUR-20 Tabs in an edited comment

Rule: Editing a comment in the TUI turns each tab in it into four spaces.
Case: the human edits an agent comment that quotes tab-indented Go code.

## TUR-21 Files grouped by their comments

Rule: The file stays in the group in every client until the review starts again or refreshes.
Case: a comment is added to a reviewed, unchanged file, and the browser page is reloaded.
Rejected: The file leaves the group for the client that opens or reloads after the comment.

## TUR-22 File-name ranking

Rule: The server ranks file names for the file search, and the TUI and the web UI both show its order.
Case: the human types `apits` in the file search, and both `web/src/api.ts` and `internal/api/tests.go` match.

## TUR-23 Keys on the screen

Rule: The bottom row shows the keys of the focused panel.
Case: the human moves from the file list to a comment in the diff.

## TUR-24 Key hints in a narrow pane

Rule: Key hints that do not fit are left out whole, and `? keys` always stays.
Case: the diff is focused in a 40-column pane.

## TUR-25 All keys

Rule: `?` lists every key, those of the focused panel first.
Case: the human presses `?` in the diff.

## TUR-26 Keys for the views

Rule: `1`, `2` and `3` show the files, the diagrams and the interface changes.
Case: the human presses `3` while a diagram is shown.

## TUR-27 Moving in the file list

Rule: Moving the cursor in the file list shows the file at the cursor.
Case: the human presses Down twice in the file list.

## TUR-28 Deleting a comment

Rule: `x` on a comment asks before it deletes the comment.
Case: the cursor is on an agent comment.

## TUR-29 Selecting lines

Rule: `V` starts a selection that Up and Down extend, and `c` comments on it.
Case: the human wants one comment on lines 40 to 44 without a mouse.

## TUR-30 Commenting on the old side

Rule: In the side-by-side view, Tab moves between the old and the new side, and `c` comments on the focused side.
Case: the human wants to comment on a removed line.

## TUR-31 Esc in the editor

Rule: Esc asks before it drops text that is not saved.
Case: the human presses Esc after typing three lines.

## TUR-32 Viewed marks on a heading

Rule: `v` on a step or group heading marks all its files viewed.
Case: the cursor is on a step with three files.

## TUR-33 Files not viewed

Rule: Finish shows how many files are not viewed, and still sends.
Case: 16 of 23 files are not viewed.

## TUR-34 Number of files in the file search

Rule: The server returns at most 50 files.
Case: 60 changed files match the text.

## TUR-35 Empty file search

Rule: An empty search returns the first 50 files in the shown order.
Case: the human opens the search and types nothing.

## TUR-36 Unknown file order

Rule: The server answers 400 to an unknown `order`.
Case: `GET /api/arrangement?order=x`.

## TUR-37 Focus at the start

Rule: The file list has the focus when the TUI opens.
Case: the human opens the TUI and presses Down.

## TUR-38 Key table

Rule: The keys are those in the Panels section of docs/tui-design.md.
Case: the human presses `t` in the file list.

## TUR-39 Bottom row at 40 columns

Rule: The bottom row of the diff is `c comment  tab list  ? keys`.
Case: the diff is focused in a 40-column pane.

## TUR-40 Keys of dialogs in the key window

Rule: `?` also lists the keys of dialogs.
Case: `X` deletes all comments in Finish.

## TUR-41 Cursor line without colour

Rule: The cursor line has a text style besides its `▸` sign.
Case: `NO_COLOR=1 rvw attach`.

## TUR-42 Order of equal search results

Assumed: Equal results and an empty search follow the file order the human chose.
Case: a change with review steps, and the human has switched the file list to Tree.

## TUR-43 Focus when the TUI opens

Assumed: The file list has the focus.
Case: the human runs `rvw attach` and presses Down.

## TUR-44 Contrast of text

Assumed: Text has a contrast of at least 4.5 to 1 with its background, on a black and on a white terminal.
Case: a comment in green on an added line.

## TUR-45 Terminal that does not name its background

Assumed: The TUI uses its colours for a dark background.
Case: a terminal that never answers the question for its background colour.

## TUR-46 Comment changed elsewhere during an edit

Assumed: The save is refused with the reason, the text stays, and a second save replaces the other edit.
Case: the human edits a comment in the TUI while the browser saves another text for it.

## TUR-47 Comment deleted elsewhere during an edit

Assumed: The save is refused with the reason, the text stays, and a second save adds it as a new comment.
Case: the human edits a comment in the TUI while the browser deletes it.

## TUR-48 Saving an empty comment

Assumed: Nothing is saved, and the editor stays open and asks for text.
Case: the human types one space and presses Ctrl+S.

## TUR-49 Comment that the terminal editor cannot keep

Assumed: The editor does not open, and the bottom row tells the human to edit the comment in the browser.
Case: an agent comment that contains a terminal escape character.

## TUR-50 Next comment after the last one of a file

Assumed: `]` goes to the first comment of the next file that has one, and stops at the last comment.
Case: comments in the first and the third file, and the cursor is on the one in the first.

## TUR-51 Quitting while a comment is being saved

Assumed: The TUI waits up to 2 seconds for the save before it exits.
Case: the human presses Ctrl+S, then at once Ctrl+C and `y`.

## TUR-52 When the summary is saved

Assumed: The summary is saved when Finish closes, copies or sends, and Finish stays open when that fails.
Case: the human types a summary and presses Esc.

## TUR-53 Review that changed between copying and sending

Assumed: Copy and send puts the review that was sent on the clipboard.
Case: the browser saves a comment between the copy and the send.

## TUR-54 Copy that fails

Assumed: Copy and send does not send, and Finish shows the reason.
Case: `pbcopy` exits 1.

## TUR-55 Delete all with a filter

Assumed: Only the comments that the filter shows are deleted, after a question that gives their number.
Case: the human shows only the agent's comments and presses `X`.

## TUR-56 Delete all over another client's change

Assumed: Nothing is deleted, and Finish shows the current comments and asks to try again.
Case: the browser edited one of the comments a second earlier.

## TUR-57 Holding Ctrl+S

Assumed: Where the terminal reports key repeats, a repeated Ctrl+S does nothing.
Case: the human holds Ctrl+S in the diff.

## TUR-58 First screen of a review with diagrams

Assumed: The TUI opens on the first diagram.
Case: the agent's seed has two diagrams.

## TUR-59 Diagram node with several files

Assumed: `Enter` shows the node's files in the order of the file list, and the human chooses one.
Case: a node names three files in another order than the review steps.

## TUR-60 Diagram node without files

Assumed: `Enter` does nothing, and the bottom row does not offer it.
Case: a node for a service outside the repository.

## TUR-61 Refresh that removes the diagrams

Assumed: The TUI shows the files, and the diagram keys are gone.
Case: the human reads a diagram while another client refreshes to a review without any.

## TUR-62 Mouse wheel

Assumed: The wheel scrolls the panel under the pointer by 3 rows and does not change the file that is shown.
Case: the diff has the focus and the human turns the wheel over the file list.

## TUR-63 Mouse while a question or an editor is open

Assumed: Clicks outside the editor or the question do nothing.
Case: the human clicks another file while a comment has unsaved text.

## TUR-64 Clicks in lists

Assumed: One click selects a file or a diagram node, and a click on the selected node opens it.
Case: the human clicks the same diagram node twice.

## TUR-65 Dragging over the text of a diff

Assumed: Only a drag that starts on a line number selects lines.
Case: the human drags over the code of three lines.

## TUR-66 Viewed on a heading

Assumed: `v` marks every file under the heading viewed, or none of them when all are viewed already.
Case: a directory with three files, one of them viewed.

## TUR-67 Focus after marking a file viewed

Assumed: The diff shows the next file that is not viewed, and the focus stays in its panel.
Case: the human presses `v` while the diff has the focus.

## TUR-68 Viewed mark that is not saved

Assumed: The file stays not viewed, and the bottom row says why.
Case: the disk is full when the human presses `v`.

## TUR-69 Several notices at once

Assumed: One shows at a time: outdated change, moved comments, limited rename detection, then the last round.
Case: a refresh moved a comment and Git found only exact renames.

## TUR-70 Closing the notice of an outdated change

Assumed: It stays until the review is refreshed.
Case: the human presses `Esc` after the agent committed again.

## TUR-71 Escape among the files

Assumed: Each press takes one step: close the notice, go from the diff to the list, clear the filter.
Case: a notice shows while the human reads the diff of a filtered list.

## TUR-72 Old line of a file that shows changes since the last review

Assumed: The TUI changes to all changes and goes to the line there.
Case: the human opens an interface change whose code is on the old side.

## TUR-73 Opening a file that the filter hides

Assumed: The filter is cleared.
Case: the list shows only tests and a search result is another file.

## TUR-74 Search window during a refresh

Assumed: It stays open and searches the new snapshot for the same text.
Case: another client refreshes while the human types a search.

## TUR-75 Earlier comments without a file

Assumed: The Finish screen lists them after the comments, only to read.
Case: the last review commented on a file that has left the change.

## TUR-76 First check for a newer change

Assumed: It starts after the line counts are complete.
Case: a review with 1,000 files opens.

## TUR-77 Selected node in the drawing

Assumed: Its box has a heavy border.
Case: the cursor of the node list is on the third node.

## TUR-78 Selected node outside the visible part

Assumed: The drawing scrolls until the box of the node is visible.
Case: the human moves the cursor to a node at the far right of a wide diagram.

## TUR-79 Path that does not fit

Assumed: It is cut at its start, so the file name stays visible.
Case: the agent order shows full paths in a list of 32 columns.

## TUR-80 Hidden whitespace in the header

Assumed: The header says "whitespace hidden" while the setting is on and there is room.
Case: the human pressed `h` and then moved to another file.
