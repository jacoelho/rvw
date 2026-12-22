package tui

import (
	"slices"
	"strings"
)

const (
	keyCtrlC   = "ctrl+c"
	keyCtrlS   = "ctrl+s"
	keyEnter   = "enter"
	keyEsc     = "esc"
	keyTab     = "tab"
	keyUp      = "up"
	keyDown    = "down"
	keysUpDown = "↑ ↓"
	helpMove   = "move"
	helpQuit   = "quit"
	helpClose  = "close"
	helpLine   = "new line"
	hintKeep   = "keep"
	hintDelete = "delete"
)

// action is what a key does. The table below is the one place that ties keys to actions, so the bottom
// row and the keys window cannot disagree with what a key does.
type action uint8

const (
	actNone action = iota
	actUp
	actDown
	actPageUp
	actPageDown
	actHome
	actEnd
	actNextFile
	actPreviousFile
	actNextHunk
	actPreviousHunk
	actFold
	actNextPanel
	actGoToDiff
	actSplit
	actKeys
	actAskQuit
	actQuit
	actClose
	actChoose
	actNextComment
	actPreviousComment
	actComment
	actCommentFile
	actEditComment
	actAskDelete
	actDelete
	actSelect
	actEndSelection
	actSave
	actLeaveEditor
	actDropText
	actFinish
	actCloseFinish
	actSend
	actNextControl
	actPressButton
	actAgentOnly
	actCommentReview
	actAskDeleteAll
	actDeleteAll
	actDiscard
	actCopyLast
)

type binding struct {
	key  string // as tea.KeyPressMsg.String names it
	does action
}

// entry is one line of the keys window. It may hold two opposite keys, such as next and previous.
type entry struct {
	name     string // the keys as the user reads them
	help     string
	hint     string // for the bottom row; empty leaves the entry out of it
	bindings []binding
}

// mode says which entries hold. The most specific one wins: a dialog, then the editor, then the focused panel.
type mode uint8

const (
	modeList mode = iota
	modeListGroup
	modeDiff
	modeOldSide // of a diff that is side by side
	modeNewSide
	modeCard // a comment at the cursor of the diff
	modeOldCard
	modeSelecting
	modeEditor
	modeFinishSummary
	modeFinishComments
	modeFinishButtons
	modeDeleteAllQuestion
	modeDiscardQuestion
	modeNotDelivered
	modeLastWords
	modeQuitQuestion
	modeDropQuestion
	modeDeleteQuestion
	modeKeysWindow
	modeChooser
)

var (
	moving = []entry{
		{name: keysUpDown, help: helpMove, bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
		{name: "pgup pgdn", help: "move by a page", bindings: []binding{{"pgup", actPageUp}, {"pgdown", actPageDown}}},
		{name: "home end", help: "first, last row", bindings: []binding{{"home", actHome}, {"end", actEnd}}},
	}
	files        = entry{name: "j k", help: "next, previous file", hint: "file", bindings: []binding{{"j", actNextFile}, {"k", actPreviousFile}}}
	hunks        = entry{name: "n p", help: "next, previous hunk", hint: "hunk", bindings: []binding{{"n", actNextHunk}, {"p", actPreviousHunk}}}
	comments     = entry{name: "] [", help: "next, previous comment", hint: "comments", bindings: []binding{{"]", actNextComment}, {"[", actPreviousComment}}}
	comment      = entry{name: "c", help: "comment on the line", hint: "comment", bindings: []binding{{"c", actComment}}}
	commentToo   = entry{name: "c", help: "comment on the same lines", hint: "new comment", bindings: []binding{{"c", actComment}}}
	editCard     = entry{name: keyEnter, help: "edit the comment", hint: "edit", bindings: []binding{{keyEnter, actEditComment}}}
	deleteCard   = entry{name: "x", help: "delete the comment", hint: hintDelete, bindings: []binding{{"x", actAskDelete}}}
	selectLines  = entry{name: "V", help: "select lines to comment on", bindings: []binding{{"V", actSelect}}}
	commentFile  = entry{name: "C", help: "comment on the file", bindings: []binding{{"C", actCommentFile}}}
	split        = entry{name: "s", help: "show side by side", hint: "split", bindings: []binding{{"s", actSplit}}}
	unified      = entry{name: "s", help: "show unified", hint: "unified", bindings: []binding{{"s", actSplit}}}
	switchLayout = entry{name: "s", help: "side by side, unified", bindings: []binding{{"s", actSplit}}}
	toList       = entry{name: keyTab, help: "go to the list", hint: "list", bindings: []binding{{keyTab, actNextPanel}}}
	toNewSide    = entry{name: keyTab, help: "go to the new side", hint: "new side", bindings: []binding{{keyTab, actNextPanel}}}
	nextPanel    = entry{name: keyTab, help: "next panel", bindings: []binding{{keyTab, actNextPanel}}}
	quit         = entry{name: "q", help: helpQuit, hint: helpQuit, bindings: []binding{{"q", actAskQuit}, {keyCtrlC, actAskQuit}}}
	keysEntry    = entry{name: "?", help: "keys", hint: "keys", bindings: []binding{{"?", actKeys}}}
	quitAlso     = entry{name: keyCtrlC, help: helpQuit, bindings: []binding{{keyCtrlC, actAskQuit}}}
	finishKey    = entry{name: keyCtrlS, help: "finish the review", hint: "finish", bindings: []binding{{keyCtrlS, actFinish}}}
	sendKey      = entry{name: keyCtrlS, help: "send the review to the agent", hint: "send", bindings: []binding{{keyCtrlS, actSend}}}
	backToReview = entry{name: keyEsc, help: "back to the review", hint: "back to review", bindings: []binding{{keyEsc, actCloseFinish}}}
	stopKey      = entry{name: "q", help: helpClose, hint: helpClose, bindings: []binding{{"q", actQuit}, {keyEsc, actQuit}, {keyEnter, actQuit}, {keyCtrlC, actQuit}}}
	// ofDiff are the keys of the diff that also work while the list has the focus.
	ofDiff = unhinted([]entry{hunks, comments, switchLayout})
	// onLine are the keys of the diff away from a comment, after those that differ by side.
	onLine = []entry{files, hunks, comments}

	entries = map[mode][]entry{
		modeList: join([]entry{
			{name: keyEnter, help: "go to the diff", hint: "go to diff", bindings: []binding{{keyEnter, actGoToDiff}}},
			finishKey, nextPanel, files, quit,
		}, moving, ofDiff),
		modeListGroup: join([]entry{
			{name: keyEnter, help: "fold or unfold the group", hint: "fold", bindings: []binding{{keyEnter, actFold}}},
			finishKey, nextPanel, files, quit,
		}, moving, ofDiff),
		modeDiff:    join([]entry{comment, toList, finishKey}, onLine, []entry{split, quit, selectLines, commentFile}, moving),
		modeNewSide: join([]entry{comment, toList, finishKey}, onLine, []entry{unified, quit, selectLines, commentFile}, moving),
		modeOldSide: join([]entry{comment, toNewSide, finishKey}, onLine, []entry{unified, quit, selectLines, commentFile}, moving),
		modeCard:    join([]entry{editCard, deleteCard, toList, finishKey, comments, commentToo, files, hunks, switchLayout, quit, commentFile}, moving),
		modeOldCard: join([]entry{editCard, deleteCard, toNewSide, finishKey, comments, commentToo, files, hunks, switchLayout, quit, commentFile}, moving),
		modeSelecting: {
			{name: "c", help: "comment on the lines", hint: "comment", bindings: []binding{{"c", actComment}}},
			{name: keysUpDown, help: "extend the selection", hint: "extend", bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
			{name: keyEsc, help: "drop the selection", hint: "cancel", bindings: []binding{{keyEsc, actEndSelection}, {"V", actEndSelection}}},
			quit,
		},
		modeEditor: {
			{name: keyCtrlS, help: "save the comment", hint: "save", bindings: []binding{{keyCtrlS, actSave}}},
			{name: keyEnter, help: helpLine, hint: helpLine},
			{name: keyEsc, help: "close the editor", hint: helpClose, bindings: []binding{{keyEsc, actLeaveEditor}}},
			quitAlso,
		},
		modeFinishSummary: {
			sendKey,
			{name: keyTab, help: "go to the comments", hint: "comments", bindings: []binding{{keyTab, actNextControl}}},
			{name: keyEnter, help: helpLine, hint: helpLine},
			backToReview, quitAlso,
		},
		modeFinishComments: join([]entry{
			sendKey,
			{name: keyTab, help: "go to the buttons", hint: "buttons", bindings: []binding{{keyTab, actNextControl}}},
			editCard, deleteCard,
			{name: "X", help: "delete all comments shown", hint: "delete all", bindings: []binding{{"X", actAskDeleteAll}}},
			{name: "a", help: "only the agent's, all comments", hint: "agent only", bindings: []binding{{"a", actAgentOnly}}},
			{name: "c", help: "comment on the review", hint: "review comment", bindings: []binding{{"c", actCommentReview}}},
			backToReview,
		}, moving, []entry{quitAlso}),
		modeFinishButtons: {
			{name: keyEnter, help: "use the button", hint: "use", bindings: []binding{{keyEnter, actPressButton}}},
			{name: keyTab, help: "next button", hint: "next", bindings: []binding{{keyTab, actNextControl}}},
			sendKey, backToReview, quitAlso,
		},
		modeDeleteAllQuestion: {
			{name: "y", help: "delete the comments", hint: hintDelete, bindings: []binding{{"y", actDeleteAll}}},
			{name: "n", help: "keep the comments", hint: hintKeep, bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
		},
		modeDiscardQuestion: {
			{name: "y", help: "discard the review", hint: "discard", bindings: []binding{{"y", actDiscard}}},
			{name: "n", help: "keep the review", hint: hintKeep, bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
		},
		modeNotDelivered: {
			{name: "c", help: "copy the review", hint: "copy review", bindings: []binding{{"c", actCopyLast}}},
			stopKey,
		},
		modeLastWords: {stopKey},
		modeDropQuestion: {
			{name: "y", help: "drop the text", hint: "drop", bindings: []binding{{"y", actDropText}}},
			{name: "n", help: "go on writing", hint: "go on writing", bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
		},
		modeDeleteQuestion: {
			{name: "y", help: "delete the comment", hint: hintDelete, bindings: []binding{{"y", actDelete}}},
			{name: "n", help: "keep the comment", hint: hintKeep, bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
		},
		modeQuitQuestion: {
			{name: "y", help: helpQuit, hint: helpQuit, bindings: []binding{{"y", actQuit}}},
			{name: "n", help: "go on reviewing", hint: "go on reviewing", bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
		},
		modeKeysWindow: {
			{name: keyEsc, help: helpClose, hint: helpClose, bindings: []binding{{keyEsc, actClose}, {"?", actClose}, {"q", actClose}}},
			{name: keysUpDown, help: helpMove, hint: helpMove, bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
			quitAlso,
		},
		modeChooser: {
			{name: keyEnter, help: "open the review", hint: "open", bindings: []binding{{keyEnter, actChoose}}},
			{name: keysUpDown, help: helpMove, hint: helpMove, bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
			{name: "q", help: helpQuit, hint: helpQuit, bindings: []binding{{"q", actQuit}, {keyEsc, actQuit}, {keyCtrlC, actQuit}}},
		},
	}
)

func join(lists ...[]entry) []entry {
	var out []entry
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// unhinted leaves entries out of the bottom row.
func unhinted(list []entry) []entry {
	out := slices.Clone(list)
	for i := range out {
		out[i].hint = ""
	}
	return out
}

// alone reports whether m has only its own keys, without the one for the keys window.
func (m mode) alone() bool {
	switch m {
	case modeEditor, modeQuitQuestion, modeDropQuestion, modeDeleteQuestion, modeKeysWindow, modeChooser,
		modeFinishSummary, modeDeleteAllQuestion, modeDiscardQuestion, modeNotDelivered, modeLastWords:
		return true
	case modeList, modeListGroup, modeDiff, modeOldSide, modeNewSide, modeCard, modeOldCard, modeSelecting, modeFinishComments, modeFinishButtons:
	}
	return false
}

// available lists what the keys do in a mode, most used first.
func available(m mode) []entry {
	if m.alone() {
		return entries[m]
	}
	return append(slices.Clip(entries[m]), keysEntry)
}

func resolve(m mode, key string) action {
	for _, e := range available(m) {
		for _, b := range e.bindings {
			if b.key == key {
				return b.does
			}
		}
	}
	return actNone
}

// hints returns the bottom row in at most width cells. A hint that does not fit is left out whole, from
// the right, but the hint for the keys window always stays.
func hints(m mode, width int) string {
	const gap = "  "
	last := ""
	if !m.alone() {
		last = gap + keysEntry.name + " " + keysEntry.hint
	}
	var row strings.Builder
	used := len(last)
	for _, e := range entries[m] {
		if e.hint == "" {
			continue
		}
		text := e.name + " " + e.hint
		if row.Len() > 0 {
			text = gap + text
		}
		// The names in the bottom row hold arrows, which are one cell and three bytes.
		n := len([]rune(text))
		if used+n > width {
			break
		}
		row.WriteString(text)
		used += n
	}
	if row.Len() == 0 {
		return strings.TrimSpace(last)
	}
	return row.String() + last
}
