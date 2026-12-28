// Package comparison classifies a file against its previously viewed version.
package comparison

// State records which sides changed before applying the Hide whitespace setting.
type State string

// The round states on the wire. An unreviewed file omits the entire round.
const (
	Unreviewed     State = ""
	Same           State = "same"
	Changed        State = "changed"
	BaseChanged    State = "base"
	ChangedAndBase State = "changed_base"
)

// Changed reports whether the new side differs.
func (s State) Changed() bool { return s == Changed || s == ChangedAndBase }

// Unchanged reports whether the file counts as reviewed unchanged under the current setting.
func (s State) Unchanged(reviewedWs, hide bool) bool {
	return s == Same && (!reviewedWs || hide)
}
