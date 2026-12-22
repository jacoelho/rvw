package reviewapi

// SearchLimits tells the palette the length rules of search text, so it sends only text the
// server accepts (REQ-NAV-007). source.NewSearchText owns them.
type SearchLimits struct {
	MinChars int   `json:"min_chars"`
	MaxBytes int64 `json:"max_bytes"`
}

// SearchResult is the reply of GET /api/search. Truncated reports that the search stopped at one of
// its bounds, so files may hold matches that are not listed.
type SearchResult struct {
	Matches   []SearchMatch `json:"matches"`
	Truncated bool          `json:"truncated"`
}

// SearchMatch is one matched line. File is the changed-file index, so no raw path crosses the wire.
// Before, Match and After are the window of the line around the match, valid UTF-8; Match is never
// empty. CutStart and CutEnd report that the line goes on before or after the window.
type SearchMatch struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	File     int    `json:"file"`
	Side     Side   `json:"side"`
	Line     int    `json:"line"`
	Before   string `json:"before"`
	Match    string `json:"match"`
	After    string `json:"after"`
	CutStart bool   `json:"cut_start"`
	CutEnd   bool   `json:"cut_end"`
}
