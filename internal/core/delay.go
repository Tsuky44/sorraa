package core

import (
	"fmt"
	"time"
)

// MaxDelayHours bounds how long a profile may wait for something better: 30
// days.
const MaxDelayHours = 720

// WithDelay returns the profile waiting the given number of hours before it
// takes a release, to let a release in a wanted language or of a better
// quality come out (EF-11). 0 takes the first release that is accepted.
func (p QualityProfile) WithDelay(hours int) (QualityProfile, error) {
	if hours < 0 || hours > MaxDelayHours {
		return QualityProfile{}, fmt.Errorf("%w: a delay is between 0 and %d hours, not %d", ErrInvalid, MaxDelayHours, hours)
	}
	p.DelayHours = hours

	return p, nil
}

// DelayCandidate is an accepted release for one unit, with when it came out.
type DelayCandidate struct {
	Decision Decision
	// PublishedAt is when the indexer published the release; zero when it
	// does not say, in which case the release counts as just published.
	PublishedAt time.Time
}

// Settled tells whether a decision needs no waiting: the release already
// reaches the cutoff and, when the profile wants languages, is in one of
// them.
func (p QualityProfile) Settled(decision Decision) bool {
	return p.CutoffMet(decision.Quality) && decision.Language != LanguageOther
}

// DelayUntil says until when the releases accepted for one unit are held
// back. It returns the zero time when one of them may be taken now: the
// profile has no delay, one of the releases is settled, or the delay is over.
// The delay counts from the first time an accepted release was seen for the
// unit, firstSeen (zero when unknown), or from the oldest of the candidates
// if one is older: a release that leaves the feed does not start it again
// (ADR 0035). The caller then takes the best release available at that
// moment, so a better release that came out meanwhile wins.
func (p QualityProfile) DelayUntil(candidates []DelayCandidate, firstSeen, now time.Time) time.Time {
	if p.DelayHours <= 0 || len(candidates) == 0 {
		return time.Time{}
	}
	oldest := now
	if !firstSeen.IsZero() && firstSeen.Before(oldest) {
		oldest = firstSeen
	}
	for _, candidate := range candidates {
		if p.Settled(candidate.Decision) {
			return time.Time{}
		}
		if !candidate.PublishedAt.IsZero() && candidate.PublishedAt.Before(oldest) {
			oldest = candidate.PublishedAt
		}
	}
	until := oldest.Add(time.Duration(p.DelayHours) * time.Hour)
	if !now.Before(until) {
		return time.Time{}
	}

	return until
}

// ReleaseSighting is when an accepted release was first seen for a unit of
// a version, while its profile delays (EF-14): the delay counts from it, and
// it is forgotten when a release is grabbed for the unit.
type ReleaseSighting struct {
	MediaID   int64
	UnitID    int64
	VersionID int64
	SeenAt    time.Time
}

// FirstSeen returns when the releases a profile delays were first seen for
// a unit: the oldest moment one of them came out, or now.
func FirstSeen(candidates []DelayCandidate, now time.Time) time.Time {
	first := now
	for _, candidate := range candidates {
		if !candidate.PublishedAt.IsZero() && candidate.PublishedAt.Before(first) {
			first = candidate.PublishedAt
		}
	}

	return first
}
