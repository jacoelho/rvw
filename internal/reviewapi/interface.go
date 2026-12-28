package reviewapi

import "github.com/jacoelho/rvw/internal/worddiff"

// InterfaceChange is an interface change of the agent (REQ-NAV-017). Status is derived from which
// ranges it has.
type InterfaceChange struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Name   string          `json:"name"`
	Status InterfaceStatus `json:"status"`
	Impact Impact          `json:"impact,omitzero"`
	Note   string          `json:"note,omitzero"`
	Old    *InterfaceRange `json:"old,omitzero"`
	New    *InterfaceRange `json:"new,omitzero"`
}

// InterfaceStatus says which sides an interface change has.
type InterfaceStatus string

// The interface statuses.
const (
	InterfaceAdded    InterfaceStatus = "added"
	InterfaceRemoved  InterfaceStatus = "removed"
	InterfaceModified InterfaceStatus = "modified"
)

// Impact is the agent's assessment of an interface change.
type Impact string

// The impacts.
const (
	ImpactBreaking   Impact = "breaking"
	ImpactAdditive   Impact = "additive"
	ImpactCompatible Impact = "compatible"
)

// InterfaceRange is one side's lines of an interface change in changed file File, which a derived
// range in a file the change does not touch does not have.
type InterfaceRange struct {
	File  *int   `json:"file,omitzero"`
	Path  string `json:"path"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// InterfaceQuote is the code of an interface change's ranges and of the lines that caused it; one
// without a range is absent.
type InterfaceQuote struct {
	Old       *Quote     `json:"old,omitzero"`
	New       *Quote     `json:"new,omitzero"`
	OldCause  *Quote     `json:"old_cause,omitzero"`
	NewCause  *Quote     `json:"new_cause,omitzero"`
	Rows      []QuoteRow `json:"rows,omitzero"`
	CauseRows []QuoteRow `json:"cause_rows,omitzero"`
}

// QuoteRow references the side quotes by source line number. A zero number means
// that side is absent from the row, even for context shown by only one range.
type QuoteRow struct {
	Words   []worddiff.Range `json:"words,omitzero"`
	Old     int              `json:"old,omitzero"`
	New     int              `json:"new,omitzero"`
	Changed bool             `json:"changed,omitzero"`
}

// ReportPage is the reply of GET /api/interface/derived: one page of the report's rows that match
// Filter, and the counts of the whole report.
type ReportPage struct {
	Next            *int            `json:"next"`
	State           DerivationState `json:"state"`
	Error           string          `json:"error,omitzero"`
	Scope           string          `json:"scope"`
	Filter          ReportFilter    `json:"filter"`
	Rows            []ReportRow     `json:"rows"`
	Compared        int             `json:"compared"`
	Unchecked       int             `json:"unchecked"`
	Excluded        int             `json:"excluded"`
	Symbols         int             `json:"symbols"`
	Diagnostics     int             `json:"diagnostics"`
	Agent           int             `json:"agent"`
	BreakingSymbols int             `json:"breaking_symbols"`
	Breaking        int             `json:"breaking"`
	All             int             `json:"all"`
	Offset          int             `json:"offset"`
	Total           int             `json:"total"`
}

// ReportRow is one row of the report. Kind says which members it has and which list Index is into.
type ReportRow struct {
	Old       *InterfaceRange `json:"old,omitzero"`
	New       *InterfaceRange `json:"new,omitzero"`
	OldCause  *InterfaceRange `json:"old_cause,omitzero"`
	NewCause  *InterfaceRange `json:"new_cause,omitzero"`
	Kind      RowKind         `json:"kind"`
	Package   string          `json:"package,omitzero"`
	Scope     ScopeKind       `json:"scope,omitzero"`
	Subject   string          `json:"subject,omitzero"`
	Reason    string          `json:"reason,omitzero"`
	Name      string          `json:"name,omitzero"`
	Status    InterfaceStatus `json:"status,omitzero"`
	Verdict   Verdict         `json:"verdict,omitzero"`
	Messages  []string        `json:"messages"`
	Index     int             `json:"index"`
	Matches   int             `json:"matches"`
	Different bool            `json:"different"`
}

// DerivationState is how far rvw's own comparison got.
type DerivationState string

// DerivationRunning is the only state that changes later.
const (
	DerivationNone        DerivationState = "none"
	DerivationRunning     DerivationState = "running"
	DerivationExcluded    DerivationState = "excluded"
	DerivationComplete    DerivationState = "complete"
	DerivationPartial     DerivationState = "partial"
	DerivationUnavailable DerivationState = "unavailable"
	DerivationFailed      DerivationState = "failed"
)

// ReportFilter selects the report's rows.
type ReportFilter string

// The report filters.
const (
	FilterAll       ReportFilter = "all"
	FilterBreaking  ReportFilter = "breaking"
	FilterAgent     ReportFilter = "agent"
	FilterUnchecked ReportFilter = "unchecked"
	FilterExcluded  ReportFilter = "excluded"
	FilterMatches   ReportFilter = "matches"
)

// RowKind is what a report row shows.
type RowKind string

// The row kinds.
const (
	RowDerived    RowKind = "derived"
	RowDiagnostic RowKind = "diagnostic"
	RowAgent      RowKind = "agent"
	RowMatch      RowKind = "match"
	RowUnchecked  RowKind = "unchecked"
	RowExcluded   RowKind = "excluded"
)

// ScopeKind is what an unchecked or excluded row names.
type ScopeKind string

// The scope kinds.
const (
	NotDerivedDirectory ScopeKind = "directory"
	NotDerivedPackage   ScopeKind = "package"
	NotDerivedSummary   ScopeKind = "summary"
)

// Verdict is rvw's judgement of a derived change.
type Verdict string

// The verdicts.
const (
	VerdictBreaking   Verdict = "breaking"
	VerdictCompatible Verdict = "compatible"
)
