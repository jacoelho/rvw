package reviewapi

import "time"

// Session is the reply of GET /api/session: the review a client shows.
type Session struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Source          string          `json:"source"`
	RenameDetection RenameDetection `json:"rename_detection"`
	Files           []File          `json:"files"`
	Comments        []Comment       `json:"comments"`
	Summary         string          `json:"summary"`
	Viewed          []int           `json:"viewed"`
	Search          SearchLimits    `json:"search"`
	// StatusIntervalMs is how often a client polls GET /api/status, in milliseconds.
	StatusIntervalMs int64 `json:"status_interval_ms"`
	HideWhitespace   bool  `json:"hide_whitespace"`
	// LastReviewAt is when the last round was delivered; absent when the ledger has none.
	LastReviewAt time.Time        `json:"last_review_at,omitzero"`
	Earlier      []EarlierComment `json:"earlier"`
	// Generation is the generation this document shows; a client names it on every request.
	Generation uint64 `json:"generation"`
	// Moved lists the comments the refresh that made this generation moved (REQ-DRF-006).
	Moved []Moved `json:"moved"`
	// Steps are the agent's review steps (REQ-NAV-011); absent when the session has none.
	Steps []Step `json:"steps,omitzero"`
	// Diagrams are the agent's diagrams (REQ-NAV-014); absent when the session has none.
	Diagrams []Diagram `json:"diagrams,omitzero"`
	// Interface is the agent's interface changes (REQ-NAV-017); absent when the session has none.
	Interface []InterfaceChange `json:"interface,omitzero"`
	// Derives reports that rvw derives interface changes of this generation (REQ-NAV-019).
	Derives bool `json:"derives,omitzero"`
	// Packages reports that rvw derives the package graph of this generation (REQ-PKG-001).
	Packages bool `json:"packages,omitzero"`
}

// Draft is the reply of GET /api/draft: the part of a Session that the clients of a review change.
type Draft struct {
	Comments       []Comment `json:"comments"`
	Summary        string    `json:"summary"`
	Viewed         []int     `json:"viewed"`
	HideWhitespace bool      `json:"hide_whitespace"`
	// Draft is Status.Draft for this content.
	Draft uint64 `json:"draft"`
}

// RenameDetection says whether Git looked for every rename.
type RenameDetection string

// The rename detections.
const (
	RenameDetectionFull          RenameDetection = "full"
	RenameDetectionMissingBlobs  RenameDetection = "missing_blobs"
	RenameDetectionLimitExceeded RenameDetection = "limit_exceeded"
)

// File is a changed file. Its place in Session.Files is the file index other bodies use.
type File struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Status      FileStatus `json:"status"`
	OldPath     string     `json:"old_path,omitzero"`
	NewPath     string     `json:"new_path,omitzero"`
	OldMode     string     `json:"old_mode,omitzero"`
	NewMode     string     `json:"new_mode,omitzero"`
	VendoredDir string     `json:"vendored_dir,omitzero"`
	Commentable bool       `json:"commentable"`
	Round       Round      `json:"round,omitzero"`
}

// Path returns the path after the change, or the one before it for a deleted file.
func (f *File) Path() string {
	if f.NewPath != "" {
		return f.NewPath
	}
	return f.OldPath
}

// FileStatus is Git's status letter of a changed file.
type FileStatus string

// The file statuses.
const (
	FileAdded       FileStatus = "A"
	FileDeleted     FileStatus = "D"
	FileModified    FileStatus = "M"
	FileRenamed     FileStatus = "R"
	FileTypeChanged FileStatus = "T"
)

// Round is a reviewed file's round state; the zero value, omitted, is an unreviewed file's.
type Round struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	State      RoundState `json:"state"`
	ReviewedWs bool       `json:"reviewed_ws"`
	// ReviewedAt is when the version the state compares with was delivered; absent when it was
	// viewed only in the review in progress.
	ReviewedAt time.Time `json:"reviewed_at,omitzero"`
}

// RoundState says what changed in a file since it was reviewed.
type RoundState string

// The round states.
const (
	RoundSame           RoundState = "same"
	RoundChanged        RoundState = "changed"
	RoundBaseChanged    RoundState = "base"
	RoundChangedAndBase RoundState = "changed_base"
)

// Step is a review step. Files are file indexes in the step's order.
type Step struct {
	Title string `json:"title"`
	Note  string `json:"note,omitzero"`
	Files []int  `json:"files"`
}

// Diagram is a diagram. An edge's from and to are indexes into nodes; a node's files are file
// indexes in the seed's order.
type Diagram struct {
	Title string `json:"title"`
	Note  string `json:"note,omitzero"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Node is a diagram's node.
type Node struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Note   string `json:"note,omitzero"`
	Change string `json:"change,omitzero"`
	Files  []int  `json:"files"`
}

// Edge is a diagram's edge.
type Edge struct {
	Label  string `json:"label,omitzero"`
	Change string `json:"change,omitzero"`
	From   int    `json:"from"`
	To     int    `json:"to"`
}

// Refresh is the reply of POST /api/refresh. Unchanged reports that the generation shown stays
// valid.
type Refresh struct {
	Moved      []Moved `json:"moved"`
	Generation uint64  `json:"generation"`
	Unchanged  bool    `json:"unchanged"`
}

// SetViewed is the body of PUT /api/viewed.
type SetViewed struct {
	Files  []int `json:"files"`
	Viewed bool  `json:"viewed"`
}

// SetHideWhitespace is the body of PUT /api/hide-whitespace.
type SetHideWhitespace struct {
	Hide bool `json:"hide"`
}

// SetSummary is the body of PUT /api/summary.
type SetSummary struct {
	Summary string `json:"summary"`
}

// Delivery is the reply of POST /api/finish. Error says why the result was not delivered.
type Delivery struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Delivered bool   `json:"delivered"`
	Markdown  string `json:"markdown,omitzero"`
	Error     string `json:"error,omitzero"`
}
