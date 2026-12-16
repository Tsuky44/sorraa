package core

import (
	"fmt"
	"slices"
	"time"
)

// bytesPerMegabyte is the megabyte the size rules speak of.
const bytesPerMegabyte = 1 << 20

// Bounds and defaults of the release rules of a profile.
const (
	// MaxSizePerMinute bounds a size limit, in megabytes per minute.
	MaxSizePerMinute = 100_000
	// MaxMinSeeders bounds the least seeders a profile asks for.
	MaxMinSeeders = 100_000
	// MaxPackUpgradeMinEpisodes bounds the episodes a season pack has to
	// bring.
	MaxPackUpgradeMinEpisodes = 500
	// MaxUpgradePauseHours bounds the pause after a bad upgrade: 90 days.
	MaxUpgradePauseHours = 90 * 24

	// DefaultPackUpgradeMinEpisodes is the number of episodes a season pack
	// has to bring, improved or missing, to be worth downloading again.
	DefaultPackUpgradeMinEpisodes = 2
	// DefaultMinSeeders is the least seeders of a torrent a new profile asks
	// for: a release with fewer will hardly download (ADR 0066).
	DefaultMinSeeders = 2
	// DefaultUpgradePauseHours is how long a unit rests after an upgrade
	// that failed, could not be imported or gained next to nothing.
	DefaultUpgradePauseHours = 24
)

// SizeLimit bounds the size of the releases of one quality, per minute of
// content, in megabytes. A bound of 0 is not set.
type SizeLimit struct {
	Quality Quality
	// MinPerMinute and MaxPerMinute are in megabytes per minute.
	MinPerMinute float64
	MaxPerMinute float64
	// PreferredPerMinute is the size to prefer, in megabytes per minute,
	// in place of the usual one of the quality; 0 keeps the usual one.
	PreferredPerMinute float64
}

// ReleaseRules are the rules of a quality profile about the releases
// themselves: how big they are, how healthy, and how an upgrade is
// handled. Every one is off at its zero value but the pack threshold,
// which is at least one episode.
type ReleaseRules struct {
	// SizeLimits lists, by quality, the size a release may have per minute
	// of content. They are looked at only when the length of the content
	// is known.
	SizeLimits []SizeLimit
	// MinSeeders is the least seeders a torrent has to have; 0 asks for
	// none. A release that tells nothing of its seeders passes.
	MinSeeders int
	// RejectUndersized turns away the releases that are too small for the
	// quality they announce, whatever SizeLimits say: they are fakes or
	// re-encodes in disguise.
	RejectUndersized bool
	// PackUpgradeMinEpisodes is how many episodes of a season a season pack
	// has to bring to be taken (at least one): held ones it improves and
	// missing ones (ADR 0072).
	PackUpgradeMinEpisodes int
	// UpgradePauseHours is how long a unit is left alone after an upgrade
	// failed, could not be imported or gained next to nothing; 0 means no
	// pause.
	UpgradePauseHours int
	// PreferredProtocol is the protocol to prefer between two releases
	// that stand the same otherwise; empty prefers none.
	PreferredProtocol DownloadProtocol
	// PackForEpisode says what is done with a season pack when one
	// episode is wanted; empty stands for PackAfterEpisodes.
	PackForEpisode PackForEpisode
}

// DefaultReleaseRules are the rules of a profile that says nothing of them.
func DefaultReleaseRules() ReleaseRules {
	return ReleaseRules{
		SizeLimits:             []SizeLimit{},
		MinSeeders:             DefaultMinSeeders,
		PackUpgradeMinEpisodes: DefaultPackUpgradeMinEpisodes,
		UpgradePauseHours:      DefaultUpgradePauseHours,
		PackForEpisode:         PackAfterEpisodes,
	}
}

// Validate checks the rules.
func (r ReleaseRules) Validate() error {
	for i, limit := range r.SizeLimits {
		switch {
		case !limit.Quality.Valid():
			return fmt.Errorf("%w: size limit for unknown quality %q", ErrInvalid, limit.Quality)
		case slices.ContainsFunc(r.SizeLimits[:i], func(other SizeLimit) bool { return other.Quality == limit.Quality }):
			return fmt.Errorf("%w: quality %q has two size limits", ErrInvalid, limit.Quality)
		case limit.MinPerMinute < 0 || limit.MinPerMinute > MaxSizePerMinute || limit.MaxPerMinute < 0 || limit.MaxPerMinute > MaxSizePerMinute ||
			limit.PreferredPerMinute < 0 || limit.PreferredPerMinute > MaxSizePerMinute:
			return fmt.Errorf("%w: a size limit is between 0 and %d MB per minute", ErrInvalid, MaxSizePerMinute)
		case limit.MaxPerMinute > 0 && limit.MinPerMinute > limit.MaxPerMinute:
			return fmt.Errorf("%w: the least size of %q is above its largest", ErrInvalid, limit.Quality)
		}
	}
	if r.MinSeeders < 0 || r.MinSeeders > MaxMinSeeders {
		return fmt.Errorf("%w: the least seeders is between 0 and %d", ErrInvalid, MaxMinSeeders)
	}
	if r.PackUpgradeMinEpisodes < 1 || r.PackUpgradeMinEpisodes > MaxPackUpgradeMinEpisodes {
		return fmt.Errorf("%w: a season pack has to improve between 1 and %d episodes", ErrInvalid, MaxPackUpgradeMinEpisodes)
	}
	if r.UpgradePauseHours < 0 || r.UpgradePauseHours > MaxUpgradePauseHours {
		return fmt.Errorf("%w: the pause after an upgrade is between 0 and %d hours", ErrInvalid, MaxUpgradePauseHours)
	}
	if r.PreferredProtocol != "" && r.PreferredProtocol != DownloadTorrent && r.PreferredProtocol != DownloadUsenet {
		return fmt.Errorf("%w: unknown protocol %q", ErrInvalid, r.PreferredProtocol)
	}
	if r.PackForEpisode != "" && !r.PackForEpisode.Valid() {
		return fmt.Errorf("%w: a season pack for one episode is %q, %q or %q, not %q", ErrInvalid,
			PackAccepted, PackAfterEpisodes, PackRejected, r.PackForEpisode)
	}

	return nil
}

// WithRules returns the profile following the given release rules.
func (p QualityProfile) WithRules(rules ReleaseRules) (QualityProfile, error) {
	if err := rules.Validate(); err != nil {
		return QualityProfile{}, err
	}
	for _, limit := range rules.SizeLimits {
		if !p.Accepts(limit.Quality) {
			return QualityProfile{}, fmt.Errorf("%w: size limit for %q, which the profile does not accept", ErrInvalid, limit.Quality)
		}
	}
	if rules.PackForEpisode == "" {
		rules.PackForEpisode = PackAfterEpisodes
	}
	rules.SizeLimits = slices.Clone(rules.SizeLimits)
	if rules.SizeLimits == nil {
		rules.SizeLimits = []SizeLimit{}
	}
	p.Rules = rules

	return p, nil
}

// undersizedFloor is the least megabytes per minute below which a release
// cannot honestly be of a quality. The floors are deliberately low: only
// what no encoder produces falls under them.
func undersizedFloor(quality Quality) (float64, bool) {
	switch quality {
	case QualityRemux1080p:
		return 60, true
	case QualityRemux2160p:
		return 150, true
	case QualityBluray2160p, QualityWebDL2160p, QualityWebRip2160p, QualityHDTV2160p:
		return 12, true
	case QualityBluray1080p, QualityWebDL1080p, QualityWebRip1080p, QualityHDTV1080p:
		return 4, true
	case QualityBluray720p, QualityWebDL720p, QualityWebRip720p, QualityHDTV720p:
		return 2, true
	default:
		return 0, false
	}
}

// sizeRejections returns the reasons the health and the size of a release
// are not acceptable. minutes is the length of the content the release
// holds, or 0 when it is not known: the size rules are then left alone.
func (r ReleaseRules) sizeRejections(release ReleaseInfo, quality Quality, minutes int) []Rejection {
	var out []Rejection
	if r.MinSeeders > 0 && release.SeedersKnown && release.Seeders < r.MinSeeders {
		out = append(out, Rejection{Reason: RejectSeedersTooLow, Actual: float64(release.Seeders), Limit: float64(r.MinSeeders)})
	}
	if release.Size <= 0 || minutes <= 0 {
		return out
	}

	perMinute := float64(release.Size) / bytesPerMegabyte / float64(minutes)
	tooSmall := false
	for _, limit := range r.SizeLimits {
		if limit.Quality != quality {
			continue
		}
		if limit.MinPerMinute > 0 && perMinute < limit.MinPerMinute {
			out = append(out, Rejection{Reason: RejectSizeTooSmall, Quality: quality, Actual: perMinute, Limit: limit.MinPerMinute})
			tooSmall = true
		}
		if limit.MaxPerMinute > 0 && perMinute > limit.MaxPerMinute {
			out = append(out, Rejection{Reason: RejectSizeTooLarge, Quality: quality, Actual: perMinute, Limit: limit.MaxPerMinute})
		}
	}
	if floor, known := undersizedFloor(quality); r.RejectUndersized && known && !tooSmall && perMinute < floor {
		out = append(out, Rejection{Reason: RejectUndersizedForQuality, Quality: quality, Actual: perMinute, Limit: floor})
	}

	return out
}

// UpgradePause says that a unit is left alone for a while after an upgrade
// went wrong.
type UpgradePause struct {
	MediaID   int64
	UnitID    int64
	VersionID int64
	Reason    UpgradePauseReason
	// PausedAt is when the upgrade went wrong.
	PausedAt time.Time
}

// UpgradePauseReason says what made an upgrade rest.
type UpgradePauseReason string

// The reasons an upgrade rests; the values are stable, the API exposes them.
const (
	// PauseDownloadFailed: the download of the upgrade failed.
	PauseDownloadFailed UpgradePauseReason = "download_failed"
	// PauseImportFailed: the download of the upgrade could not be imported.
	PauseImportFailed UpgradePauseReason = "import_failed"
	// PauseMarginalGain: the upgrade was imported and is hardly better than
	// what it replaced.
	PauseMarginalGain UpgradePauseReason = "marginal_gain"
)

// Until returns when the pause ends under the rules, or the zero time when
// the rules do not pause.
func (p UpgradePause) Until(rules ReleaseRules) time.Time {
	if rules.UpgradePauseHours <= 0 {
		return time.Time{}
	}

	return p.PausedAt.Add(time.Duration(rules.UpgradePauseHours) * time.Hour)
}

// ActivePause returns the pause the unit is under at a moment, with the end
// that was worked out, or nil.
func ActivePause(pauses []UpgradePause, rules ReleaseRules, mediaID, unitID, versionID int64, now time.Time) *PauseNotice {
	for _, pause := range pauses {
		if pause.MediaID != mediaID || pause.UnitID != unitID || pause.VersionID != versionID {
			continue
		}
		if until := pause.Until(rules); now.Before(until) {
			return &PauseNotice{Reason: pause.Reason, Until: until}
		}
	}

	return nil
}

// PauseNotice is a pause still running, as the engine weighs it.
type PauseNotice struct {
	Reason UpgradePauseReason
	Until  time.Time
}

// isSeasonPack tells a release that holds whole seasons.
func isSeasonPack(release ReleaseInfo) bool {
	return len(release.Seasons) > 0 && len(release.Episodes) == 0
}

// packThreshold is how many episodes a pack has to bring, held ones it
// improves and missing ones (ADR 0072). A season with fewer is left to the
// releases of its episodes.
func (r ReleaseRules) packThreshold() int {
	return max(r.PackUpgradeMinEpisodes, 1)
}

// weighPack weighs a season pack against the episodes held of the season,
// one by one. It is taken when the held episodes it improves and the missing
// ones it brings reach the threshold of the profile, and none loses a wanted
// language. It returns what the pack does to each held episode, how many it
// improves, and the rejections, completed.
func weighPack(
	target Target, profile QualityProfile, againstHeld func(HeldFile) (Rejection, bool), rejections []Rejection,
) ([]EpisodeVerdict, int, []Rejection) {
	held := slices.SortedFunc(slices.Values(target.HeldEpisodes), func(a, b HeldEpisode) int { return a.Episode - b.Episode })
	verdicts := make([]EpisodeVerdict, 0, len(held))
	improved := 0
	var lost *Rejection
	for _, episode := range held {
		verdict := EpisodeVerdict{Episode: episode.Episode, Held: episode.File.Quality}
		rejection, rejected := againstHeld(episode.File)
		switch {
		case !rejected:
			verdict.Change = EpisodeUpgraded
			improved++
		case rejection.Reason == RejectUpgradesNotAllowed:
			// The profile forbids replacing anything: said once.
			return nil, 0, append(rejections, rejection)
		case rejection.Reason == RejectLanguageNotWanted || rejection.Reason == RejectMultilingualLost:
			verdict.Change, verdict.Reason = EpisodeLanguageLost, rejection.Reason
			if lost == nil {
				lost = &rejection
			}
		default:
			verdict.Change, verdict.Reason = EpisodeUnchanged, rejection.Reason
		}
		verdicts = append(verdicts, verdict)
	}

	if lost != nil {
		rejections = append(rejections, *lost)
	}
	brought := improved + len(target.MissingEpisodes)
	if minimum := profile.Rules.packThreshold(); brought < minimum {
		rejections = append(rejections, Rejection{Reason: RejectPackNotEnoughUpgrades, Score: brought, Minimum: minimum})
	}

	return verdicts, improved, rejections
}

// HoldsUnit tells whether a version holds something for a unit: its file
// for a film or an episode, a file of any of its episodes for a season.
func (m Media) HoldsUnit(unitID, versionID int64) bool {
	for _, unit := range m.Units {
		if unit.ID != unitID {
			continue
		}
		if unit.Kind == UnitKindSeason {
			return m.HoldsSeason(unit.SeasonNumber, versionID)
		}
		_, held := m.FileOf(unit.ID, versionID)

		return held
	}

	return false
}
