package reviewapi

// Files is the reply of GET /api/files: the files that match, best first.
type Files struct {
	Files []RankedFile `json:"files"`
}

// RankedFile is one file that matches a file search.
type RankedFile struct {
	// Ranges are the matched parts of the new path, or of the old path when Old is set: UTF-16
	// offsets, each a start and an exclusive end. An empty query matches no part.
	Ranges [][2]int `json:"ranges"`
	// File is the index in Session.Files.
	File int  `json:"file"`
	Old  bool `json:"old,omitzero"`
}
