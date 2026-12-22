// Package textedit is a text being edited in the terminal UI: the text, its cursor and the keys that change it.
// It draws nothing.
package textedit

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
)

// Text is a text and its cursor, which always stands between two characters as a reader sees them: an emoji
// sequence or a letter with its accents is one.
type Text struct {
	text  string
	at    int // the byte at the cursor
	limit int
}

// New returns text with the cursor at its end. Edits do not make it longer than limit bytes.
func New(text string, limit int) *Text { return &Text{text: text, at: len(text), limit: limit} }

// String returns the text.
func (t *Text) String() string { return t.text }

// At returns the byte at the cursor.
func (t *Text) At() int { return t.at }

// Go moves the cursor to a byte, or to the end of the character that the byte is part of.
func (t *Text) Go(at int) {
	t.at = 0
	for t.at < at && t.at < len(t.text) {
		t.at = t.after(t.at)
	}
}

// Update edits the text or moves the cursor within a line, with a key or a paste. It ignores any other key.
func (t *Text) Update(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		t.Insert(msg.Content)
	case tea.KeyPressMsg:
		t.press(msg)
	}
}

func (t *Text) press(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "left", "ctrl+b":
		t.at = t.before()
	case "right", "ctrl+f":
		t.at = t.after(t.at)
	case "alt+left", "ctrl+left", "alt+b":
		t.at = t.wordBefore()
	case "alt+right", "ctrl+right", "alt+f":
		t.at = t.wordAfter()
	case "home", "ctrl+a":
		t.at = t.lineStart()
	case "end", "ctrl+e":
		t.at = t.lineEnd()
	case "backspace", "shift+backspace", "ctrl+h":
		t.remove(t.before(), t.at)
	case "delete", "ctrl+d":
		t.remove(t.at, t.after(t.at))
	case "alt+backspace", "ctrl+backspace", "ctrl+w":
		t.remove(min(max(t.wordBefore(), t.lineStart()), t.before()), t.at)
	case "alt+delete", "ctrl+delete", "alt+d":
		t.remove(t.at, max(min(t.wordAfter(), t.lineEnd()), t.after(t.at)))
	case "ctrl+u":
		t.remove(min(t.lineStart(), t.before()), t.at)
	default:
		t.Insert(msg.Text)
	}
}

// Insert puts text at the cursor without its control characters, as far as the limit allows. Every line end
// becomes a line feed.
func (t *Text) Insert(text string) {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(text, string(utf8.RuneError)))
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
	if room := t.limit - len(t.text); len(text) > room {
		end := 0
		for next := len(cells.Character(text)); next <= room; next += len(cells.Character(text[end:])) {
			end = next
		}
		text = text[:end]
	}
	whole := t.text[:t.at] + text + t.text[t.at:]
	end := t.at + len(text)
	t.text = whole
	t.Go(end)
}

func (t *Text) remove(from, to int) {
	t.text = t.text[:from] + t.text[to:]
	t.Go(from)
}

func (t *Text) after(at int) int { return at + len(cells.Character(t.text[at:])) }

// starts returns where the characters before the cursor start.
func (t *Text) starts() []int {
	var out []int
	for at := 0; at < t.at; at = t.after(at) {
		out = append(out, at)
	}
	return out
}

func (t *Text) before() int {
	if s := t.starts(); len(s) > 0 {
		return s[len(s)-1]
	}
	return 0
}

func (t *Text) wordBefore() int {
	inWord := false
	for _, at := range slices.Backward(t.starts()) {
		space := t.space(at)
		if space && inWord {
			return t.after(at)
		}
		inWord = inWord || !space
	}
	return 0
}

func (t *Text) wordAfter() int {
	at, inWord := t.at, false
	for at < len(t.text) {
		space := t.space(at)
		if space && inWord {
			break
		}
		inWord = inWord || !space
		at = t.after(at)
	}
	return at
}

func (t *Text) space(at int) bool {
	r, _ := utf8.DecodeRuneInString(t.text[at:])
	return unicode.IsSpace(r)
}

func (t *Text) lineStart() int { return strings.LastIndexByte(t.text[:t.at], '\n') + 1 }

func (t *Text) lineEnd() int {
	end := strings.IndexByte(t.text[t.at:], '\n')
	if end < 0 {
		return len(t.text)
	}
	return t.at + len(strings.TrimSuffix(t.text[t.at:t.at+end], "\r"))
}
