package reviewapi

// Status is the reply of GET /api/status.
type Status struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	// Generation is the review's current generation; a client showing another one loads the session again.
	Generation uint64 `json:"generation"`
	// Changed reports that the change under review has changed since the snapshot (REQ-SES-010).
	Changed        bool        `json:"changed"`
	Counts         []FileCount `json:"counts"`
	Next           int         `json:"next"`
	CountsDone     bool        `json:"counts_done"`
	CountsError    string      `json:"counts_error,omitzero"`
	Generated      []int       `json:"generated,omitzero"`
	GeneratedDone  bool        `json:"generated_done"`
	GeneratedError string      `json:"generated_error,omitzero"`
	// The whitespace-only marks, absent when the poll sent ws_known=1.
	Whitespace      []int  `json:"whitespace,omitzero"`
	WhitespaceDone  bool   `json:"whitespace_done,omitzero"`
	WhitespaceError string `json:"whitespace_error,omitzero"`
	// Derivation reports API comparison coverage (REQ-NAV-019).
	Derivation DerivationState `json:"derivation"`
	// Packages is the state of the package graph.
	Packages PackagesState `json:"packages"`
	// Arrangement rises when the arrangement may have changed; see Arrangement.Version.
	Arrangement uint64 `json:"arrangement"`
	// Draft rises when a client changes the draft; see Draft.
	Draft uint64 `json:"draft"`
}

// FileCount is the line counts of the changed file with index I.
type FileCount struct {
	I       int  `json:"i"`
	Added   int  `json:"added"`
	Deleted int  `json:"deleted"`
	Binary  bool `json:"binary,omitzero"`
}
