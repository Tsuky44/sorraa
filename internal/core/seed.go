package core

import "time"

// SeedRules say how long a torrent has to keep seeding before what it holds
// may be taken away from it. Zero rules ask for nothing.
type SeedRules struct {
	// MinRatio is the upload ratio to reach; 0 asks for none.
	MinRatio float64
	// MinTime is how long to seed; 0 asks for none.
	MinTime time.Duration
}

// SeedState is how far a torrent has seeded.
type SeedState struct {
	Ratio float64
	Time  time.Duration
}

// Enabled tells whether the rules ask for anything.
func (r SeedRules) Enabled() bool {
	return r.MinRatio > 0 || r.MinTime > 0
}

// Met tells whether a torrent has seeded enough: it has reached the ratio or
// seeded for the time, whichever the rules give; with both set, either
// is enough, as download clients stop a seed on the first of them.
func (r SeedRules) Met(state SeedState) bool {
	if !r.Enabled() {
		return true
	}

	return r.MinRatio > 0 && state.Ratio >= r.MinRatio || r.MinTime > 0 && state.Time >= r.MinTime
}
