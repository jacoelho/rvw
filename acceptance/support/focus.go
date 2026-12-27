//go:build darwin

package support

import (
	"slices"
	"strings"
)

// Hints returns the key hints of the bottom row, which name the keys of the part with the focus.
func (s Screen) Hints() []string {
	rows := s.Rows()
	return strings.Split(strings.TrimSpace(rows[len(rows)-1]), "  ")
}

// Offers reports whether the bottom row has the key hint, such as "tab list".
func (s Screen) Offers(hint string) bool { return slices.Contains(s.Hints(), hint) }

// InList reports whether the list has the focus.
func InList(s Screen) bool { return s.Offers("enter go to diff") || s.Offers("enter fold") }

// InDiff reports whether the diff has the focus.
func InDiff(s Screen) bool { return s.Offers("tab list") }

// Editing reports whether a comment editor has the focus.
func Editing(s Screen) bool { return s.Offers("ctrl+s save") }

// Asking reports whether a question is open, which offers the keys y and n.
func Asking(s Screen) bool {
	offers := func(key string) bool {
		return slices.ContainsFunc(s.Hints(), func(hint string) bool { return strings.HasPrefix(hint, key+" ") })
	}
	return offers("y") && offers("n")
}

// FocusDiff moves the focus to the diff, from the list if that has it.
func (term *Terminal) FocusDiff() {
	term.t.Helper()
	if InDiff(term.WaitFor("the list or the diff with the focus", func(s Screen) bool { return InList(s) || InDiff(s) })) {
		return
	}
	term.Send(KeyTab)
	term.WaitFor("the diff with the focus", InDiff)
}

// CommentOn saves a comment on the line below the cursor of the list or the diff that holds text.
func (term *Terminal) CommentOn(text, comment string) {
	term.t.Helper()
	term.FocusDiff()
	term.MoveCursorDownTo(text)
	term.Send("c")
	term.WaitFor("an editor", Editing)
	term.Send(comment + KeyCtrlS)
	term.WaitFor("the saved comment", func(s Screen) bool { return s.Contains(comment) && s.Offers("? keys") && !Editing(s) })
}

// SendReview opens the Finish screen and sends the review.
func (term *Terminal) SendReview() {
	term.t.Helper()
	term.Send(KeyCtrlS)
	term.WaitFor("the Finish screen", ShowsAll("Finish review"))
	term.Send(KeyCtrlS)
}
