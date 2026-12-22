package textedit_test

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/textedit"
)

var (
	left      = tea.KeyPressMsg{Code: tea.KeyLeft}
	right     = tea.KeyPressMsg{Code: tea.KeyRight}
	backspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	del       = tea.KeyPressMsg{Code: tea.KeyDelete}
)

func with(k tea.KeyPressMsg, mod tea.KeyMod) tea.KeyPressMsg {
	k.Mod = mod
	return k
}

func ctrl(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }

func typed(s string) tea.KeyPressMsg { return tea.KeyPressMsg{Code: tea.KeyExtended, Text: s} }

const (
	family = "👨‍👩‍👧" // three people with joiners
	accent = "e\xcc\x81"
	flags  = "🇵🇹🇯🇵"
)

// at returns a text whose cursor stands at the bar.
func at(marked string) *textedit.Text {
	before, after, _ := strings.Cut(marked, "|")
	t := textedit.New(before+after, 1000)
	t.Go(len(before))
	return t
}

func marked(t *textedit.Text) string { return t.String()[:t.At()] + "|" + t.String()[t.At():] }

func TestKeysEditAtTheCursor(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		from string
		msg  tea.Msg
		want string
	}{
		{"a letter", "a|b", typed("x"), "ax|b"},
		{"a space", "a|b", tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, "a |b"},
		{"a composed character", "a|", typed("ção"), "ação|"},
		{"an accent joins the letter before it", "e|x", typed("\xcc\x81"), accent + "|x"},
		{"a character that joins the one after it", "|\xcc\x81x", typed("e"), accent + "|x"},
		{"an unknown key", "a|b", ctrl('k'), "a|b"},

		{"left", "ab|c", left, "a|bc"},
		{"left at the start", "|ab", left, "|ab"},
		{"left over an emoji sequence", "a" + family + "|", left, "a|" + family},
		{"left over an accent", accent + "|", left, "|" + accent},
		{"left over one of two flags", flags + "|", left, "🇵🇹|🇯🇵"},
		{"left over a line end of two bytes", "a\r\n|b", left, "a|\r\nb"},
		{"right", "a|bc", right, "ab|c"},
		{"right at the end", "ab|", right, "ab|"},
		{"right over a wide character", "|世界", right, "世|界"},
		{"right over an emoji sequence", "|" + family + "a", right, family + "|a"},

		{"word left", "one two|", with(left, tea.ModAlt), "one |two"},
		{"word left over spaces", "one  |", with(left, tea.ModAlt), "|one  "},
		{"word left over a line end", "one\n|two", with(left, tea.ModCtrl), "|one\ntwo"},
		{"word right", "|one two", with(right, tea.ModAlt), "one| two"},
		{"word right over spaces", "one|  two x", with(right, tea.ModCtrl), "one  two| x"},

		{"home", "one\ntw|o", ctrl('a'), "one\n|two"},
		{"end", "o|ne\ntwo", ctrl('e'), "one|\ntwo"},
		{"end before a line end of two bytes", "o|ne\r\ntwo", ctrl('e'), "one|\r\ntwo"},

		{"backspace", "ab|c", backspace, "a|c"},
		{"backspace at the start", "|ab", backspace, "|ab"},
		{"backspace joins lines", "a\n|b", backspace, "a|b"},
		{"backspace over an emoji sequence", "a" + family + "|b", backspace, "a|b"},
		{"backspace over an accent", "x" + accent + "|", backspace, "x|"},
		{"delete", "a|bc", del, "a|c"},
		{"delete at the end", "ab|", del, "ab|"},
		{"delete over a flag", "|" + flags, ctrl('d'), "|🇯🇵"},
		{"delete the word before", "one two |x", ctrl('w'), "one |x"},
		{"delete the word after", "one| two x", with(del, tea.ModAlt), "one| x"},
		{"delete the word before, at the start of a line", "one\n|two", ctrl('w'), "one|two"},
		{"delete the word before, after spaces at the start of a line", "one\n  |two", ctrl('w'), "one\n|two"},
		{"delete the word after, at the end of a line", "one|\n two", with(del, tea.ModAlt), "one| two"},
		{"delete the word after, before spaces at the end of a line", "one|  \ntwo", with(del, tea.ModAlt), "one|\ntwo"},
		{"delete to the start of the line", "one\ntwo|x", ctrl('u'), "one\n|x"},
		{"delete to the start of the line, at the start", "one\n|two", ctrl('u'), "one|two"},

		{"a paste", "a|b", tea.PasteMsg{Content: "x\ny\tz"}, "ax\ny\tz|b"},
		{"a paste with other line ends", "|", tea.PasteMsg{Content: "a\r\nb\rc"}, "a\nb\nc|"},
		{"a paste with control characters", "|", tea.PasteMsg{Content: "\x1b[31mred\x07\x00\x7f"}, "[31mred|"},
		{"a paste that is not UTF-8", "|", tea.PasteMsg{Content: "a\xffb"}, "a" + string(utf8.RuneError) + "b|"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			text := at(tt.from)
			text.Update(tt.msg)
			if got := marked(text); got != tt.want {
				t.Errorf("%q became %q, want %q", tt.from, got, tt.want)
			}
		})
	}
}

func TestTextStaysAsItWasOpened(t *testing.T) {
	t.Parallel()
	const opened = "\ttab\r\nred \x1b[31m\x00 \xff end"
	text := textedit.New(opened, 4)
	if text.String() != opened || text.At() != len(opened) {
		t.Errorf("a text opened as %q is %q with the cursor at %d", opened, text, text.At())
	}
	text.Update(typed("x"))
	if text.String() != opened {
		t.Errorf("a text over the limit became %q", text)
	}
	text.Update(backspace)
	if want := opened[:len(opened)-1]; text.String() != want {
		t.Errorf("backspace made %q, want %q", text, want)
	}
}

func TestLimitCutsAPasteBetweenCharacters(t *testing.T) {
	t.Parallel()
	text := textedit.New("ab", 2+len(family)+len("x")+2)
	text.Update(tea.PasteMsg{Content: family + "x" + family})
	if got, want := marked(text), "ab"+family+"x|"; got != want {
		t.Errorf("the text is %q, want %q", got, want)
	}
}

func TestCursorNeverStandsInsideACharacter(t *testing.T) {
	t.Parallel()
	msgs := []tea.Msg{
		left, right, with(left, tea.ModAlt), with(right, tea.ModAlt), backspace, del, ctrl('w'), ctrl('a'), ctrl('e'), ctrl('u'),
		typed("a"), typed(" "), typed("\xcc\x81"), typed("🇵"), typed("👨"), typed("\xe2\x80\x8d"), typed("世"), tea.PasteMsg{Content: "x\n" + family + accent},
	}
	for seed := range uint64(200) {
		r := rand.New(rand.NewPCG(seed, 0))
		text := textedit.New("a\r\n"+flags+" b", 200)
		for range 60 {
			msg := msgs[r.IntN(len(msgs))]
			was := marked(text)
			text.Update(msg)
			ends := map[int]bool{0: true}
			for end := 0; end < len(text.String()); {
				c, _ := ansi.FirstGraphemeCluster(text.String()[end:], ansi.GraphemeWidth)
				end += len(c)
				ends[end] = true
			}
			if !ends[text.At()] || len(text.String()) > 200 {
				t.Fatalf("seed %d: %#v on %q gives %q", seed, msg, was, marked(text))
			}
		}
	}
}
