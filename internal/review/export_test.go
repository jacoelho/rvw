package review

// NewSeed builds a seed of well-formed comments without a document, for tests.
func NewSeed(comments ...SeedComment) Seed {
	s := Seed{comments: make([]entry[SeedComment], len(comments))}
	for k, c := range comments {
		s.comments[k].value = c
	}
	return s
}
