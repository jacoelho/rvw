package tui

import (
	"slices"
	"strings"
)

const (
	keyCtrlC   = "ctrl+c"
	keyEnter   = "enter"
	keyEsc     = "esc"
	keyTab     = "tab"
	keyUp      = "up"
	keyDown    = "down"
	keysUpDown = "↑ ↓"
	helpMove   = "move"
	helpQuit   = "quit"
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

// mode says which entries hold. The most specific one wins: a dialog, then the focused panel.
type mode uint8

const (
	modeList mode = iota
	modeListGroup
	modeDiff
	modeOldSide // of a diff that is side by side
	modeNewSide
	modeQuitQuestion
	modeKeysWindow
	modeChooser
)

var (
	moving = []entry{
		{name: keysUpDown, help: helpMove, bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
		{name: "pgup pgdn", help: "move by a page", bindings: []binding{{"pgup", actPageUp}, {"pgdown", actPageDown}}},
		{name: "home end", help: "first, last row", bindings: []binding{{"home", actHome}, {"end", actEnd}}},
	}
	hunks   = entry{name: "n p", help: "next, previous hunk", hint: "hunk", bindings: []binding{{"n", actNextHunk}, {"p", actPreviousHunk}}}
	split   = entry{name: "s", help: "show side by side", hint: "split", bindings: []binding{{"s", actSplit}}}
	unified = entry{name: "s", help: "show unified", hint: "unified", bindings: []binding{{"s", actSplit}}}
	toList  = entry{name: keyTab, help: "go to the list", hint: "list", bindings: []binding{{keyTab, actNextPanel}}}
	// ofDiff are the keys of the diff that also work while the list has the focus.
	ofDiff = unhinted([]entry{
		hunks,
		{name: "s", help: "side by side, unified", bindings: []binding{{"s", actSplit}}},
	})
	everywhere = []entry{
		{name: "j k", help: "next, previous file", hint: "file", bindings: []binding{{"j", actNextFile}, {"k", actPreviousFile}}},
		{name: "q", help: helpQuit, hint: helpQuit, bindings: []binding{{"q", actAskQuit}, {keyCtrlC, actAskQuit}}},
	}
	keysEntry = entry{name: "?", help: "keys", hint: "keys", bindings: []binding{{"?", actKeys}}}
	quitAlso  = entry{name: keyCtrlC, help: helpQuit, bindings: []binding{{keyCtrlC, actAskQuit}}}

	entries = map[mode][]entry{
		modeList: join([]entry{
			{name: keyEnter, help: "go to the diff", hint: "go to diff", bindings: []binding{{keyEnter, actGoToDiff}}},
			{name: keyTab, help: "next panel", bindings: []binding{{keyTab, actNextPanel}}},
		}, everywhere, moving, ofDiff),
		modeListGroup: join([]entry{
			{name: keyEnter, help: "fold or unfold the group", hint: "fold", bindings: []binding{{keyEnter, actFold}}},
			{name: keyTab, help: "next panel", bindings: []binding{{keyTab, actNextPanel}}},
		}, everywhere, moving, ofDiff),
		modeDiff:    join([]entry{toList, hunks, split}, everywhere, moving),
		modeNewSide: join([]entry{toList, hunks, unified}, everywhere, moving),
		modeOldSide: join([]entry{
			{name: keyTab, help: "go to the new side", hint: "new side", bindings: []binding{{keyTab, actNextPanel}}},
			hunks, unified,
		}, everywhere, moving),
		modeQuitQuestion: {
			{name: "y", help: helpQuit, hint: helpQuit, bindings: []binding{{"y", actQuit}}},
			{name: "n", help: "go on reviewing", hint: "go on reviewing", bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
		},
		modeKeysWindow: {
			{name: keyEsc, help: "close", hint: "close", bindings: []binding{{keyEsc, actClose}, {"?", actClose}, {"q", actClose}}},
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

// dialog reports whether m has only its own keys, without the keys window.
func (m mode) dialog() bool { return m == modeQuitQuestion || m == modeKeysWindow || m == modeChooser }

// available lists what the keys do in a mode, most used first.
func available(m mode) []entry {
	if m.dialog() {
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
	if !m.dialog() {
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
