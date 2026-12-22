package reviewapi

// Arrangement is the reply of GET /api/arrangement: the changed-file list, top to bottom.
type Arrangement struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	// Version is the status counter this reply reflects; a higher Status.Arrangement means it is out of date.
	Version uint64 `json:"version"`
	// Order is every file index in shown order, whatever the filter.
	Order []int `json:"order"`
	// Rows are the rows that the filter leaves, including those inside a collapsed row. A row
	// contains the deeper rows after it.
	Rows []ArrangementRow `json:"rows"`
}

// Order names how the changed files are ordered.
type Order string

// The orders. OrderAgent without review steps is the tree.
const (
	OrderAgent Order = "agent"
	OrderTree  Order = "tree"
)

// ArrangementRow is one row of the changed-file list.
type ArrangementRow struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Kind ArrangementRowKind `json:"kind"`
	// Key is opaque and unique among the rows. A row keeps it from one arrangement to the next.
	Key string `json:"key"`
	// Label is a step's title, a directory's or a group's name, or a file's name: its full path in a step.
	Label string `json:"label"`
	Depth int    `json:"depth"`
	// Count is the number of files in the row, at any depth.
	Count int `json:"count,omitzero"`
	// Collapsed reports that the row starts collapsed.
	Collapsed bool `json:"collapsed,omitzero"`
	// Step is a step row's index in Session.Steps, and nil on other rows.
	Step *int `json:"step,omitzero"`
	// File is a file row's index in Session.Files, and nil on other rows.
	File *int `json:"file,omitzero"`
}

// ArrangementRowKind says what a row is.
type ArrangementRowKind string

// The row kinds. ArrangementOther is a heading and contains nothing.
const (
	ArrangementStep      ArrangementRowKind = "step"
	ArrangementOther     ArrangementRowKind = "other"
	ArrangementDir       ArrangementRowKind = "dir"
	ArrangementVendored  ArrangementRowKind = "vendored"
	ArrangementGenerated ArrangementRowKind = "generated"
	ArrangementRound     ArrangementRowKind = "round"
	ArrangementFile      ArrangementRowKind = "file"
)
