package core

import "math"

// SeedHealth is the tier the seeders of a torrent put it in: within a quality, a
// torrent that will hardly download comes after a healthy one, whatever the
// score of its custom formats (ADR 0034).
type SeedHealth string

// The tiers of health. The values are stable: the API exposes them.
const (
	// HealthUnknown: the release does not tell its seeders, as a usenet
	// release does not. It stands with the healthy ones.
	HealthUnknown SeedHealth = ""
	// HealthDead: no seeder.
	HealthDead SeedHealth = "dead"
	// HealthWeak: fewer seeders than HealthySeeders.
	HealthWeak SeedHealth = "weak"
	// HealthHealthy: at least HealthySeeders.
	HealthHealthy SeedHealth = "healthy"
)

// HealthySeeders is the least seeders of a healthy torrent.
const HealthySeeders = 5

// healthOf returns the tier of the seeders of a release.
func healthOf(release ReleaseInfo) SeedHealth {
	switch {
	case !release.SeedersKnown:
		return HealthUnknown
	case release.Seeders <= 0:
		return HealthDead
	case release.Seeders < HealthySeeders:
		return HealthWeak
	default:
		return HealthHealthy
	}
}

// healthPlace orders the tiers, the one to prefer first.
func healthPlace(health SeedHealth) int {
	switch health {
	case HealthWeak:
		return 1
	case HealthDead:
		return 2
	default:
		return 0
	}
}

// SizeFit says how the size of a release, per minute of content, stands
// against the ideal of its quality.
type SizeFit string

// How a size stands. The values are stable: the API exposes them.
const (
	// SizeUnknown: the size, the length of the content or the ideal of the
	// quality is not known.
	SizeUnknown SizeFit = ""
	// SizeNear: within sizeNearFactor of the ideal, either way.
	SizeNear SizeFit = "near"
	// SizeFar: further from the ideal.
	SizeFar SizeFit = "far"
)

// sizeNearFactor is how far from the ideal a size still counts as near it:
// from two thirds of it to one and a half times it.
const sizeNearFactor = 1.5

// sizePlace orders the fits, the one to prefer first: an unknown size is
// neither praised nor blamed.
func sizePlace(fit SizeFit) int {
	switch fit {
	case SizeNear:
		return 0
	case SizeFar:
		return 2
	default:
		return 1
	}
}

// idealPerMinute is the size, in megabytes per minute of content, a release
// of a quality usually has: what most of them weigh, neither starved nor
// bloated. A quality that is not listed has no ideal.
func idealPerMinute(quality Quality) (float64, bool) {
	switch quality {
	case QualityRemux2160p:
		return 500, true
	case QualityBluray2160p:
		return 200, true
	case QualityWebDL2160p:
		return 150, true
	case QualityWebRip2160p, QualityHDTV2160p:
		return 120, true
	case QualityRemux1080p:
		return 250, true
	case QualityBluray1080p:
		return 90, true
	case QualityWebDL1080p:
		return 45, true
	case QualityWebRip1080p, QualityHDTV1080p:
		return 35, true
	case QualityBluray720p:
		return 45, true
	case QualityWebDL720p:
		return 25, true
	case QualityWebRip720p, QualityHDTV720p:
		return 20, true
	case QualityBluray480p, QualityWebDL480p, QualityWebRip480p, QualityDVD:
		return 15, true
	case QualitySDTV:
		return 8, true
	default:
		return 0, false
	}
}

// sizeFit weighs the size of a release against the ideal of its quality:
// the one the profile states, else the usual one. minutes is the length of
// the content, 0 when unknown.
func (r ReleaseRules) sizeFit(release ReleaseInfo, quality Quality, minutes int) (fit SizeFit, perMinute, ideal float64) {
	ideal, known := idealPerMinute(quality)
	for _, limit := range r.SizeLimits {
		if limit.Quality == quality && limit.PreferredPerMinute > 0 {
			ideal, known = limit.PreferredPerMinute, true
		}
	}
	if !known || release.Size <= 0 || minutes <= 0 {
		return SizeUnknown, 0, 0
	}

	perMinute = float64(release.Size) / bytesPerMegabyte / float64(minutes)
	if math.Abs(math.Log(perMinute/ideal)) <= math.Log(sizeNearFactor) {
		return SizeNear, perMinute, ideal
	}

	return SizeFar, perMinute, ideal
}

// indexerPlace orders the priorities of indexers, 1 first; an unknown one
// stands at the default.
func indexerPlace(priority int) int {
	if priority <= 0 {
		return DefaultIndexerPriority
	}

	return priority
}

// PackForEpisode says what a profile does with a season pack when one
// episode is wanted.
type PackForEpisode string

// What is done with a season pack when one episode is wanted. The values
// are stable: the API exposes them.
const (
	// PackAccepted: the pack is taken like the episode, and ranked with it.
	PackAccepted PackForEpisode = "accept"
	// PackAfterEpisodes: the pack is taken, but every release of the
	// episode itself comes first.
	PackAfterEpisodes PackForEpisode = "after_episodes"
	// PackRejected: only the episode is taken (RejectPackForEpisode).
	PackRejected PackForEpisode = "reject"
)

// Valid reports whether the rule is one of the known ones.
func (p PackForEpisode) Valid() bool {
	return p == PackAccepted || p == PackAfterEpisodes || p == PackRejected
}

// packForEpisode weighs a season pack searched for one episode.
func (r ReleaseRules) packForEpisode(decision *Decision, wanted *Wanted, release ReleaseInfo) {
	if wanted == nil || wanted.Episode == nil || !isSeasonPack(release) {
		return
	}
	switch r.PackForEpisode {
	case PackAccepted:
	case PackRejected:
		decision.Rejections = append(decision.Rejections, Rejection{Reason: RejectPackForEpisode})
	default:
		decision.AfterEpisodes = true
	}
}
