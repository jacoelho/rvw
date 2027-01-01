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
	helpPanel  = "next panel"
	helpLayout = "side by side, unified"
	helpClose  = "close"
	helpScroll = "scroll"
	hintSides  = "importers, imports"
	helpLine   = "new line"
	hintKeep   = "keep"
	hintOpen   = "open"
	hintDelete = "delete"
	hintShow   = "show"
)

// action is what a key does. Only the table of entries may tie a key to one: the bottom row and the keys
// window are made from that table.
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
	actToggleTree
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
	actShowFiles
	actShowDiagrams
	actNextDiagram
	actPreviousDiagram
	actOpenNode
	actOpenFile
	actShowPackages
	actOpenPackage
	actNeighbours
	actOtherNeighbours
	actOpenNeighbour
	actLeft
	actRight
	actShowInterface
	actNextChanges
	actReport
	actUnchecked
	actExcluded
	actNextBreaking
	actPreviousBreaking
	actOpenChange
	actOpenPart
	actBack
	actViewed
	actRefresh
	actWhitespace
	actOrder
	actScope
	actWrap
	actUnfold
	actCopyEarlier
	actFilter
	actKeepFilter
	actClearFilter
	actSearch
	actOpenFound
	actSymbols
	actOpenSymbol
	actOtherSide
	actDefinitions
	actOpenName
	actOtherPlaces
	actNextPlace
	actPreviousPlace
	actOpenPlace
	actShowMoved
)

// content is what a review may have and some keys need.
type content uint16

const (
	hasDiagrams content = 1 << iota
	hasSeveralDiagrams
	hasInterface
	hasViews // besides the files
	hasRound // files that changed since their previous view
	hasMoved // comments that a refresh moved, which the human has not dismissed
	hasPackages
	hasPackageGraph // rvw has derived it
	hasNames        // whose definitions the window can show
	hasOtherPlaces  // of the shown name
	hasPlaceInDiff
	hasUnchecked // packages that rvw could not compare
	hasExcluded  // directories left out of the comparison
)

type binding struct {
	key  string
	does action
}

// entry is one line of the keys window. It may hold two opposite keys, such as next and previous.
type entry struct {
	name     string
	help     string
	hint     string // for the bottom row and notices; empty leaves the entry out of the row
	bindings []binding
	needs    content // what the review must have for the entry to hold
}

func (e entry) label() string { return e.name + " " + e.hint }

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
	modeEarlier // a comment of an earlier review there
	modeOldEarlier
	modeGap // lines that the diff leaves out
	modeOldGap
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
	modeNode // of a diagram, that names files
	modeNodeWithoutFiles
	modeDrawing
	modeFiles
	modePackage // that has changed files
	modePackageWithoutFiles
	modePackageDrawing
	modeNeighbours // the importers or imports of a package
	modeFilter
	modeSearch
	modeSymbols
	modeNamesOnLine
	modeCode
	modeMoved
	modeReport
	modeChanges // the list of interface changes
	modeDetails // of one
)

var (
	leftRight = []binding{{"left", actLeft}, {"right", actRight}}
	moving    = []entry{
		{name: keysUpDown, help: helpMove, bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
		{name: "pgup pgdn", help: "move by a page", bindings: []binding{{"pgup", actPageUp}, {"pgdown", actPageDown}}},
		{name: "home end", help: "first, last row", bindings: []binding{{"home", actHome}, {"end", actEnd}}},
	}
	files           = entry{name: "j k", help: "next, previous file", hint: "file", bindings: []binding{{"j", actNextFile}, {"k", actPreviousFile}}}
	hunks           = entry{name: "n p", help: "next, previous hunk", hint: "hunk", bindings: []binding{{"n", actNextHunk}, {"p", actPreviousHunk}}}
	comments        = entry{name: "] [", help: "next, previous comment", hint: "comments", bindings: []binding{{"]", actNextComment}, {"[", actPreviousComment}}}
	comment         = entry{name: "c", help: "comment on the line", hint: "comment", bindings: []binding{{"c", actComment}}}
	commentToo      = entry{name: "c", help: "comment on the same lines", hint: "new comment", bindings: []binding{{"c", actComment}}}
	editCard        = entry{name: keyEnter, help: "on a comment: edit it", hint: "edit", bindings: []binding{{keyEnter, actEditComment}}}
	deleteCard      = entry{name: "x", help: "delete the comment", hint: hintDelete, bindings: []binding{{"x", actAskDelete}}}
	selectLines     = entry{name: "V", help: "select lines to comment on", hint: "select", bindings: []binding{{"V", actSelect}}}
	copyEarlier     = entry{name: keyEnter, help: "on an earlier comment: copy it", hint: "still applies", bindings: []binding{{keyEnter, actCopyEarlier}}}
	showLines       = entry{name: keyEnter, help: "on lines left out: show them", hint: "show lines", bindings: []binding{{keyEnter, actUnfold}}}
	scope           = entry{name: "a", help: "since the previous view, all changes", needs: hasRound, bindings: []binding{{"a", actScope}}}
	symbols         = entry{name: "S", help: "changed symbols", bindings: []binding{{"S", actSymbols}}}
	definitions     = entry{name: "g", help: "go to definition, implementations", hint: "definition", bindings: []binding{{"g", actDefinitions}}}
	diffSideways    = entry{name: "← →", help: "scroll sideways", bindings: leftRight}
	commentFile     = entry{name: "C", help: "comment on the file", bindings: []binding{{"C", actCommentFile}}}
	split           = entry{name: "s", help: helpLayout, hint: "split", bindings: []binding{{"s", actSplit}}}
	unified         = entry{name: "s", help: helpLayout, hint: "unified", bindings: []binding{{"s", actSplit}}}
	switchLayout    = entry{name: "s", help: helpLayout, bindings: []binding{{"s", actSplit}}}
	toggleTree      = entry{name: "T", help: "hide or show the file list", bindings: []binding{{"T", actToggleTree}}}
	wrap            = entry{name: "w", help: "wrap long lines", hint: "wrap", bindings: []binding{{"w", actWrap}}}
	toList          = entry{name: keyTab, help: helpPanel, hint: "list", bindings: []binding{{keyTab, actNextPanel}}}
	toNewSide       = entry{name: keyTab, help: helpPanel, hint: "new side", bindings: []binding{{keyTab, actNextPanel}}}
	nextPanel       = entry{name: keyTab, help: helpPanel, bindings: []binding{{keyTab, actNextPanel}}}
	quit            = entry{name: "q", help: helpQuit, hint: helpQuit, bindings: []binding{{"q", actAskQuit}}}
	keysEntry       = entry{name: "?", help: "keys", hint: "keys", bindings: []binding{{"?", actKeys}}}
	quitAlso        = entry{name: keyCtrlC, help: helpQuit, bindings: []binding{{keyCtrlC, actAskQuit}}}
	finishKey       = entry{name: keyCtrlS, help: "finish the review", hint: "finish", bindings: []binding{{keyCtrlS, actFinish}}}
	sendKey         = entry{name: keyCtrlS, help: "send the review to the agent", hint: "send", bindings: []binding{{keyCtrlS, actSend}}}
	backToReview    = entry{name: keyEsc, help: "back to the review", hint: "back to review", bindings: []binding{{keyEsc, actCloseFinish}}}
	stopKey         = entry{name: "q", help: helpClose, hint: helpClose, bindings: []binding{{"q", actQuit}, {keyEsc, actQuit}, {keyEnter, actQuit}, {keyCtrlC, actQuit}}}
	backToFile      = entry{name: keyEsc, help: "back to the file", hint: "back to file", bindings: []binding{{keyEsc, actShowFiles}}}
	toDrawing       = entry{name: keyTab, help: helpPanel, hint: "drawing", bindings: []binding{{keyTab, actNextPanel}}}
	toPackage       = entry{name: keyTab, help: helpPanel, hint: "drawing", needs: hasPackageGraph, bindings: []binding{{keyTab, actNextPanel}}}
	toPackages      = entry{name: keyTab, help: helpPanel, hint: "packages", bindings: []binding{{keyTab, actNextPanel}}}
	neighbours      = entry{name: "i", help: "list all importers, imports", hint: hintSides, needs: hasPackageGraph, bindings: []binding{{"i", actNeighbours}}}
	packageSideways = entry{name: "← →", help: "scroll sideways", needs: hasPackageGraph, bindings: leftRight}
	toNodes         = entry{name: keyTab, help: helpPanel, hint: "nodes", bindings: []binding{{keyTab, actNextPanel}}}
	diagrams        = entry{name: "d D", help: "next, previous diagram", hint: "diagram", needs: hasSeveralDiagrams, bindings: []binding{{"d", actNextDiagram}, {"D", actPreviousDiagram}}}
	viewed          = entry{name: "v", help: "mark viewed, go to the next file", hint: "viewed, next", bindings: []binding{{"v", actViewed}}}
	filterFiles     = entry{name: "/", help: "filter the files", hint: "filter", bindings: []binding{{"/", actFilter}}}
	search          = entry{name: "ctrl+k", help: "search files and their text", hint: "search", bindings: []binding{{"ctrl+k", actSearch}}}
	order           = entry{name: "t", help: "agent order, tree order", hint: "order", bindings: []binding{{"t", actOrder}}}
	reportKey       = entry{name: "i", help: "interface report and analysis scope", hint: "report", bindings: []binding{{"i", actReport}}}
	filterFacts     = entry{name: "f", help: "all, breaking or the agent's", hint: "filter", bindings: []binding{{"f", actNextChanges}}}
	breaking        = entry{name: "b B", help: "next, previous breaking", hint: "breaking", bindings: []binding{{"b", actNextBreaking}, {"B", actPreviousBreaking}}}
	choosing        = entry{name: keysUpDown, help: helpMove, hint: helpMove, bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}}
	closeKey        = entry{name: keyEsc, help: helpClose, hint: helpClose, bindings: []binding{{keyEsc, actClose}}}

	refreshKey  = entry{name: "r", help: "refresh the review", hint: "refresh", bindings: []binding{{"r", actRefresh}}}
	showMoved   = entry{name: "m", help: "show the moved comments", hint: hintShow, needs: hasMoved, bindings: []binding{{"m", actShowMoved}}}
	closeNotice = entry{name: keyEsc, help: "close the notice, back", hint: helpClose, bindings: []binding{{keyEsc, actBack}}}

	showFiles     = entry{name: "1", help: "show the files", needs: hasViews, bindings: []binding{{"1", actShowFiles}}}
	showDiagrams  = entry{name: "2", help: "show the diagrams", needs: hasDiagrams, bindings: []binding{{"2", actShowDiagrams}}}
	showInterface = entry{name: "3", help: "show the interface changes", needs: hasInterface, bindings: []binding{{"3", actShowInterface}}}
	showPackages  = entry{name: "4", help: "show the packages", needs: hasPackages, bindings: []binding{{"4", actShowPackages}}}

	// everywhere are the keys that hold in each panel. A panel that has its own entry with one of the names keeps that.
	everywhere = unhinted(join([]entry{files, filterFiles, search, finishKey,
		refreshKey,
		{name: "h", help: "hide, show whitespace changes", bindings: []binding{{"h", actWhitespace}}},
		showMoved,
		showFiles, showDiagrams, showInterface, showPackages,
		{name: "d D", help: "show the diagrams", needs: hasDiagrams, bindings: []binding{{"d", actShowDiagrams}, {"D", actShowDiagrams}}},
		closeNotice,
		quit, quitAlso,
	}, moving))
	// ofDiff are the keys of the diff that also work while the list has the focus.
	ofDiff = unhinted([]entry{hunks, comments, switchLayout, toggleTree, scope})

	entries = map[mode][]entry{
		modeList: join([]entry{
			{name: keyEnter, help: "go to the diff", hint: "go to diff", bindings: []binding{{keyEnter, actGoToDiff}}},
			viewed, filterFiles, finishKey, files, search, order, quit, nextPanel,
		}, everywhere, ofDiff),
		modeListGroup: join([]entry{
			{name: keyEnter, help: "fold or unfold the group", hint: "fold", bindings: []binding{{keyEnter, actFold}}},
			{name: "v", help: "all files of the group viewed", hint: "all viewed", bindings: []binding{{"v", actViewed}}},
			filterFiles, finishKey, files, order, quit, nextPanel,
		}, everywhere, ofDiff),
		modeDiff:       inDiff([]entry{comment}, toList, split),
		modeNewSide:    inDiff([]entry{comment}, toList, unified),
		modeOldSide:    inDiff([]entry{comment}, toNewSide, unified),
		modeCard:       onCard(toList),
		modeOldCard:    onCard(toNewSide),
		modeEarlier:    inDiff([]entry{copyEarlier}, toList, switchLayout),
		modeOldEarlier: inDiff([]entry{copyEarlier}, toNewSide, switchLayout),
		modeGap:        inDiff([]entry{showLines}, toList, switchLayout),
		modeOldGap:     inDiff([]entry{showLines}, toNewSide, switchLayout),
		modeFilter: {
			{name: keyEnter, help: "keep the filter", hint: hintKeep, bindings: []binding{{keyEnter, actKeepFilter}}},
			choosing,
			{name: keyEsc, help: "clear the filter", hint: "clear", bindings: []binding{{keyEsc, actClearFilter}}},
			quitAlso,
		},
		modeSearch: {
			{name: keyEnter, help: "open the file or line", hint: hintOpen, bindings: []binding{{keyEnter, actOpenFound}}},
			choosing, closeKey, quitAlso,
		},
		modeSymbols: join([]entry{
			{name: keyEnter, help: "go to the symbol", hint: "go to", bindings: []binding{{keyEnter, actOpenSymbol}}},
			{name: keyTab, help: "lines before, after the change", hint: "before, after", bindings: []binding{{keyTab, actOtherSide}}},
			scope, closeKey, quitAlso,
		}, moving),
		modeNamesOnLine: join([]entry{
			{name: keyEnter, help: "show the definition", hint: hintShow, needs: hasNames, bindings: []binding{{keyEnter, actOpenName}}},
			{name: keysUpDown, help: helpMove, hint: helpMove, needs: hasNames, bindings: choosing.bindings}, closeKey, quitAlso,
		}, moving),
		modeCode: join([]entry{
			{name: keyTab, help: "definition, implementations", hint: "definition, implementations", bindings: []binding{{keyTab, actOtherPlaces}}},
			{name: "n p", help: "next, previous place", hint: "place", needs: hasOtherPlaces, bindings: []binding{{"n", actNextPlace}, {"p", actPreviousPlace}}},
			{name: keyEnter, help: "open a changed file in the diff", hint: "open in diff", needs: hasPlaceInDiff, bindings: []binding{{keyEnter, actOpenPlace}}},
			closeKey, diffSideways, quitAlso,
		}, moving),
		modeReport: join([]entry{
			{name: keyEsc, help: helpClose, hint: helpClose, bindings: []binding{{keyEsc, actClose}, {"i", actClose}, {"q", actClose}}},
			{name: "u", help: "unchecked packages", hint: "unchecked", needs: hasUnchecked, bindings: []binding{{"u", actUnchecked}}},
			{name: "x", help: "excluded directories", hint: "excluded", needs: hasExcluded, bindings: []binding{{"x", actExcluded}}},
			quitAlso,
		}, moving),
		modeMoved: join([]entry{closeKey, choosing, quitAlso}, moving),
		modeChanges: join([]entry{
			{name: keyEnter, help: "open the change", hint: hintOpen, bindings: []binding{{keyEnter, actOpenChange}}},
			{name: keyTab, help: helpPanel, hint: "details", bindings: []binding{{keyTab, actNextPanel}}},
			reportKey, filterFacts, breaking, backToFile, finishKey, quit,
		}, everywhere),
		modeDetails: join([]entry{
			{name: keyEnter, help: "open the part", hint: hintOpen, bindings: []binding{{keyEnter, actOpenPart}}},
			{name: keyTab, help: helpPanel, hint: "changes", bindings: []binding{{keyTab, actNextPanel}}},
			reportKey, filterFacts, breaking, backToFile, finishKey, quit,
		}, everywhere),
		modeSelecting: {
			{name: "c", help: "comment on the lines", hint: "comment", bindings: []binding{{"c", actComment}}},
			{name: keysUpDown, help: "extend the selection", hint: "extend", bindings: []binding{{keyUp, actUp}, {keyDown, actDown}}},
			{name: keyEsc, help: "drop the selection", hint: "cancel", bindings: []binding{{keyEsc, actEndSelection}, {"V", actEndSelection}}},
			quit, quitAlso,
		},
		modeNode: join([]entry{
			{name: keyEnter, help: "open the node's file", hint: "open file", bindings: []binding{{keyEnter, actOpenNode}}},
			toDrawing, backToFile, finishKey, diffSideways, diagrams, quit,
		}, everywhere),
		modeNodeWithoutFiles: join([]entry{toDrawing, backToFile, finishKey, diffSideways, diagrams, quit}, everywhere),
		modeDrawing: join([]entry{
			{name: "↑↓←→", help: helpScroll, hint: helpScroll, bindings: leftRight},
			toNodes, backToFile, finishKey, diagrams, quit,
		}, everywhere),
		modePackage: join([]entry{
			{name: keyEnter, help: "open the package's files", hint: "open files", bindings: []binding{{keyEnter, actOpenPackage}}},
			neighbours, toPackage, backToFile, finishKey, packageSideways, quit,
		}, everywhere),
		modePackageWithoutFiles: join([]entry{neighbours, toPackage, backToFile, finishKey, packageSideways, quit}, everywhere),
		modePackageDrawing: join([]entry{
			{name: "↑↓←→", help: helpScroll, hint: helpScroll, bindings: leftRight},
			neighbours, toPackages, backToFile, finishKey, quit,
		}, everywhere),
		modeNeighbours: join([]entry{
			{name: keyEnter, help: "show the package", hint: hintShow, bindings: []binding{{keyEnter, actOpenNeighbour}}},
			choosing,
			{name: keyTab, help: hintSides, hint: hintSides, bindings: []binding{{keyTab, actOtherNeighbours}}},
			closeKey, quitAlso,
		}, moving),
		modeFiles: {
			{name: keyEnter, help: "open the file", hint: hintOpen, bindings: []binding{{keyEnter, actOpenFile}}},
			choosing, closeKey, quitAlso,
		},
		modeEditor: {
			{name: keyCtrlS, help: "save the comment", hint: "save", bindings: []binding{{keyCtrlS, actSave}}},
			{name: keyEnter, help: helpLine, hint: helpLine},
			{name: keyEsc, help: "close the editor", hint: helpClose, bindings: []binding{{keyEsc, actLeaveEditor}}},
			quitAlso,
		},
		modeFinishSummary: {
			sendKey,
			backToReview,
			{name: keyTab, help: "go to the comments", hint: "comments", bindings: []binding{{keyTab, actNextControl}}},
			{name: keyEnter, help: helpLine, hint: helpLine},
			quitAlso,
		},
		modeFinishComments: join([]entry{
			sendKey, backToReview,
			{name: keyTab, help: "go to the buttons", hint: "buttons", bindings: []binding{{keyTab, actNextControl}}},
			editCard, deleteCard,
			{name: "X", help: "delete all comments shown", hint: "delete all", bindings: []binding{{"X", actAskDeleteAll}}},
			{name: "a", help: "only the agent's, all comments", hint: "agent only", bindings: []binding{{"a", actAgentOnly}}},
			{name: "c", help: "comment on the review", hint: "review comment", bindings: []binding{{"c", actCommentReview}}},
		}, moving, []entry{quitAlso}),
		modeFinishButtons: {
			{name: keyEnter, help: "use the button", hint: "use", bindings: []binding{{keyEnter, actPressButton}}},
			{name: keyTab, help: "next button", hint: "next", bindings: []binding{{keyTab, actNextControl}}},
			sendKey, backToReview, quitAlso,
		},
		modeDeleteAllQuestion: question(hintDelete, actDeleteAll, hintKeep),
		modeDiscardQuestion:   question("discard", actDiscard, hintKeep),
		modeNotDelivered: {
			{name: "c", help: "copy the review", hint: "copy review", bindings: []binding{{"c", actCopyLast}}},
			stopKey,
		},
		modeLastWords:      {stopKey},
		modeDropQuestion:   question("drop", actDropText, "go on writing"),
		modeDeleteQuestion: question(hintDelete, actDelete, hintKeep),
		modeQuitQuestion:   question(helpQuit, actQuit, "go on reviewing"),
		modeKeysWindow: join([]entry{
			{name: keyEsc, help: helpClose, hint: helpClose, bindings: []binding{{keyEsc, actClose}, {"?", actClose}, {"q", actClose}}},
			choosing, quitAlso,
		}, moving),
		modeChooser: {
			{name: keyEnter, help: "open the review", hint: hintOpen, bindings: []binding{{keyEnter, actChoose}}},
			choosing,
			{name: "q", help: helpQuit, hint: helpQuit, bindings: []binding{{"q", actQuit}, {keyEsc, actQuit}, {keyCtrlC, actQuit}}},
		},
	}
)

// question returns the keys of a question. Their help is the same for each, so the keys window lists them once.
func question(yes string, does action, no string) []entry {
	return []entry{
		{name: "y", help: "yes", hint: yes, bindings: []binding{{"y", does}}},
		{name: "n esc", help: "no", hint: no, bindings: []binding{{"n", actClose}, {keyEsc, actClose}}},
	}
}

// inDiff returns the keys of the diff: those of the row at the cursor, then those that differ by side and layout.
func inDiff(first []entry, tab, layout entry) []entry {
	return join(first, []entry{tab, finishKey, viewed, files, hunks, comments, selectLines, wrap, layout, toggleTree, quit, comment, definitions, commentFile, symbols, scope, diffSideways},
		everywhere)
}

func onCard(tab entry) []entry {
	return join([]entry{editCard, deleteCard, tab, finishKey, comments, commentToo, viewed}, inDiff(nil, tab, switchLayout))
}

// join leaves out an entry whose name is there already.
func join(lists ...[]entry) []entry {
	var out []entry
	for _, l := range lists {
		for _, e := range l {
			if !slices.ContainsFunc(out, func(other entry) bool { return other.name == e.name }) {
				out = append(out, e)
			}
		}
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
		modeFinishSummary, modeDeleteAllQuestion, modeDiscardQuestion, modeNotDelivered, modeLastWords, modeFiles, modeNeighbours,
		modeFilter, modeSearch, modeSymbols, modeNamesOnLine, modeCode, modeMoved, modeReport:
		return true
	case modeList, modeListGroup, modeDiff, modeOldSide, modeNewSide, modeCard, modeOldCard, modeSelecting, modeFinishComments, modeFinishButtons,
		modeNode, modeNodeWithoutFiles, modeDrawing, modePackage, modePackageWithoutFiles, modePackageDrawing, modeEarlier, modeOldEarlier, modeGap, modeOldGap, modeChanges, modeDetails:
	}
	return false
}

// available lists what the keys do in a mode of a review that has some content, most used first.
func available(m mode, has content) []entry {
	list := make([]entry, 0, len(entries[m])+1)
	for _, e := range entries[m] {
		if e.needs&^has == 0 {
			list = append(list, e)
		}
	}
	if !m.alone() {
		list = append(list, keysEntry)
	}
	return list
}

func resolve(m mode, has content, key string) action {
	for _, e := range available(m, has) {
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
func hints(m mode, has content, width int) string {
	const gap = "  "
	last := ""
	if !m.alone() {
		last = gap + keysEntry.label()
	}
	var row strings.Builder
	used := len(last)
	for _, e := range available(m, has) {
		if e.hint == "" || e.name == keysEntry.name {
			continue
		}
		text := e.label()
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

// section is a part of the keys window.
type section struct {
	title string
	keys  []entry
}

// sections lists every key of the review for the keys window: those of the shown panel, then what the others add.
func sections(shown mode, has content) []section {
	out := []section{{"", available(shown, has)}}
	add := func(title string, modes ...mode) {
		var keys []entry
		for _, m := range modes {
			for _, e := range available(m, has) {
				same := func(other entry) bool { return other.name == e.name && other.help == e.help }
				if !slices.ContainsFunc(out[0].keys, same) && !slices.ContainsFunc(keys, same) {
					keys = append(keys, e)
				}
			}
		}
		if len(keys) > 0 {
			out = append(out, section{title, keys})
		}
	}
	add("File list", modeList, modeListGroup)
	add("Filter", modeFilter)
	add("Diff", modeDiff, modeCard, modeEarlier, modeGap)
	add("Selecting lines", modeSelecting)
	add("Comment editor", modeEditor)
	if has&hasDiagrams != 0 {
		add("Diagrams", modeNode, modeDrawing)
	}
	if has&hasInterface != 0 {
		add("Interface changes", modeChanges, modeDetails)
		add("Interface report", modeReport)
	}
	if has&hasPackages != 0 {
		add("Packages", modePackage, modePackageDrawing)
		add("Importers and imports", modeNeighbours)
	}
	add("Search", modeSearch)
	add("Changed symbols", modeSymbols)
	add("Definitions", modeNamesOnLine, modeCode)
	add("Finish", modeFinishSummary, modeFinishComments, modeFinishButtons)
	add("Questions", modeQuitQuestion, modeDropQuestion, modeDeleteQuestion, modeDeleteAllQuestion, modeDiscardQuestion)
	add("Running reviews", modeChooser)
	return out
}
