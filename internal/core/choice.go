package core

import "slices"

// RankCriterion names what sets one release before another (ADR 0034). The
// values are stable: the API exposes them as they are (ADR 0039).
type RankCriterion string

// The criteria releases are ranked by, in the order the engine weighs them,
// then those a search settles a tie with.
const (
	// RankedByAcceptance: one is accepted, the other is not.
	RankedByAcceptance RankCriterion = "acceptance"
	// RankedByLanguage: one is in a wanted language, the other is not.
	RankedByLanguage RankCriterion = "language"
	// RankedByTracks: one has several audio tracks, the wanted language
	// among them.
	RankedByTracks RankCriterion = "tracks"
	// RankedByPack: one is a season pack the profile ranks after the
	// episodes.
	RankedByPack RankCriterion = "pack"
	// RankedByQuality: one is of a quality the profile wants more.
	RankedByQuality RankCriterion = "quality"
	// RankedByHealth: one torrent is in a better tier of seeders.
	RankedByHealth RankCriterion = "health"
	// RankedByFormatScore: one scores better with the custom formats.
	RankedByFormatScore RankCriterion = "format_score"
	// RankedByRevision: one is a later revision (proper, repack).
	RankedByRevision RankCriterion = "revision"
	// RankedBySize: one is nearer the ideal size of its quality.
	RankedBySize RankCriterion = "size"
	// RankedByIndexer: one comes from an indexer asked first.
	RankedByIndexer RankCriterion = "indexer"
	// RankedByProtocol: one is downloaded the way the profile prefers.
	RankedByProtocol RankCriterion = "protocol"
	// RankedBySeeders: the engine ranks them alike; one has more seeders.
	RankedBySeeders RankCriterion = "seeders"
	// RankedByAge: the engine ranks them alike; one was published later.
	RankedByAge RankCriterion = "age"
	// RankedEqual: nothing tells them apart; the first offered came first.
	RankedEqual RankCriterion = "equal"
)

// GrabTrigger says what made sorraa take a release. The values are stable:
// the API exposes them as they are.
type GrabTrigger string

// What a grab is made for.
const (
	// TriggerManual: someone took the release from a search by hand.
	TriggerManual GrabTrigger = "manual"
	// TriggerSearch: a search of the media, asked for or queued, took it.
	TriggerSearch GrabTrigger = "search"
	// TriggerRetry: another grab of the unit failed; Choice.RetryOf names it.
	TriggerRetry GrabTrigger = "retry"
	// TriggerFeed: the release came in the feed of an indexer.
	TriggerFeed GrabTrigger = "feed"
	// TriggerScheduled: the active search looked for the unit again.
	TriggerScheduled GrabTrigger = "scheduled"
	// TriggerFeedGap: the active search looked for releases a feed missed.
	TriggerFeedGap GrabTrigger = "feed_gap"
	// TriggerNewUnit: the unit had just come out.
	TriggerNewUnit GrabTrigger = "new_unit"
)

// UpgradeGain names what a file gains over the one it replaces. The values
// are stable: the API exposes them as they are.
type UpgradeGain string

// What replacing a file gains, in the order the engine weighs them.
const (
	// GainLanguage: the new file is in a wanted language, the old one was not.
	GainLanguage UpgradeGain = "language"
	// GainTracks: the new file has several audio tracks, the wanted language
	// among them, and the old one had only that language.
	GainTracks UpgradeGain = "tracks"
	// GainQuality: the new file is of a quality the profile wants more.
	GainQuality UpgradeGain = "quality"
	// GainFormatScore: the new file scores better with the custom formats.
	GainFormatScore UpgradeGain = "format_score"
	// GainRevision: the new file is a later revision (proper, repack).
	GainRevision UpgradeGain = "revision"
)

// Gains lists what a file gains over the one it replaces, for a profile; the
// languages of a file that states none are the original one. Empty when it
// gains nothing the profile cares for.
func (p QualityProfile) Gains(from, to HeldFile, originalLanguage string) []UpgradeGain {
	var gains []UpgradeGain
	tierOf := func(file HeldFile) int {
		return p.languageTier(withOriginal(file.Languages, originalLanguage), file.SubtitleLanguages)
	}
	if wants := len(p.Languages) > 0 || len(p.SubtitleLanguages) > 0; wants {
		before, after := tierOf(from), tierOf(to)
		switch {
		case before == tierOtherLanguage && after > tierOtherLanguage:
			gains = append(gains, GainLanguage)
		case after > before:
			gains = append(gains, GainTracks)
		}
	}
	if p.Accepts(to.Quality) && p.rank(to.Quality) < p.rank(from.Quality) {
		gains = append(gains, GainQuality)
	}
	if to.FormatScore > from.FormatScore {
		gains = append(gains, GainFormatScore)
	}
	if to.Quality == from.Quality && max(to.Revision, 1) > max(from.Revision, 1) {
		gains = append(gains, GainRevision)
	}

	return gains
}

// Betters reports whether, by the profile, a file is better than the one a
// version holds, in the order Decide weighs a release: the wanted language,
// then the quality, then the score of the custom formats, then the
// revision. Several tracks are worth more than the wanted language alone at
// a quality that is not lower, and are given up only for a better quality.
//
// It knows neither the cutoff nor the gain a profile asks for: those say
// what is worth fetching, not which of two files to keep (ADR 0057).
func (p QualityProfile) Betters(held, file HeldFile, originalLanguage string) bool {
	tierOf := func(f HeldFile) int {
		return p.languageTier(withOriginal(f.Languages, originalLanguage), f.SubtitleLanguages)
	}
	before, after := tierOf(held), tierOf(file)
	// A quality the profile does not accept comes after all the others.
	wanted, wantedMore := p.rank(file.Quality) <= p.rank(held.Quality), p.rank(file.Quality) < p.rank(held.Quality)
	switch {
	case before == tierOtherLanguage && after > before:
		return true
	case after == tierOtherLanguage && before > after:
		return false
	case after < before:
		return wantedMore
	case after > before:
		return wanted
	case file.Quality != held.Quality:
		return wantedMore
	case file.FormatScore != held.FormatScore:
		return file.FormatScore > held.FormatScore
	}

	return max(file.Revision, 1) > max(held.Revision, 1)
}

// ProfileTerms is what a quality profile asked for when a release was taken:
// the thresholds an explanation names.
type ProfileTerms struct {
	Name            string
	Cutoff          Quality
	UpgradesAllowed bool
	MinFormatScore  int
	// FormatScoreCutoff is 0 when the profile has none.
	FormatScoreCutoff  int
	MinFormatScoreGain int
}

// Terms returns what the profile asks for, to keep with a choice.
func (p QualityProfile) Terms() ProfileTerms {
	return ProfileTerms{
		Name: p.Name, Cutoff: p.Cutoff, UpgradesAllowed: p.UpgradesAllowed, MinFormatScore: p.MinFormatScore,
		FormatScoreCutoff: p.FormatScoreCutoff, MinFormatScoreGain: p.formatGain(),
	}
}

// Alternative is a release weighed with the one taken, that was not taken.
type Alternative struct {
	ReleaseName string
	Indexer     string
	Size        int64
	Seeders     int
	Decision    Decision
	// Behind is what put an accepted release after the one taken; empty for
	// a refused one, whose Decision says why.
	Behind RankCriterion
}

// GrabRef names a grab another one refers to.
type GrabRef struct {
	ID          int64
	ReleaseName string
}

// Choice is why a release was taken, as it stood then (EA-04, ADR 0039):
// what started the grab, what the engine concluded of the release, what the
// profile asked for, what was held and what replacing it gains, and the
// releases that came closest.
type Choice struct {
	Trigger GrabTrigger
	// RetryOf is the grab whose failure this one follows, for TriggerRetry.
	RetryOf *GrabRef
	// Decision is what the engine concluded of the release taken.
	Decision Decision
	Profile  ProfileTerms
	// Held is what the version held for the unit, or nil.
	Held *HeldFile
	// Gains is what the release brings over Held.
	Gains []UpgradeGain
	// Weighed counts the releases weighed for the unit and Accepted those
	// the engine accepted, the one taken among them; 0 for a release taken
	// by hand.
	Weighed  int
	Accepted int
	// Others lists, at most MaxAlternatives, the releases that came after.
	Others []Alternative
}

// MaxAlternatives bounds the other releases a choice keeps.
const MaxAlternatives = 3

// Contender is one release among those a choice is made from, as the
// search found it.
type Contender struct {
	ReleaseName string
	Indexer     string
	Size        int64
	Seeders     int
	// Published orders two releases the engine ranks alike: Unix seconds,
	// the later first; 0 when unknown.
	Published int64
	Decision  Decision
}

// Alternatives returns the releases a choice keeps besides the one taken,
// among releases ordered the one to prefer first: the two that came next and
// the closest refused one, or the third that came next when no refused one
// is left. An accepted one says what put it after the one taken.
func Alternatives(taken Contender, others []Contender) []Alternative {
	keep := make([]int, 0, MaxAlternatives)
	for i := range others {
		if len(keep) == MaxAlternatives-1 {
			break
		}
		keep = append(keep, i)
	}
	closest := -1
	for i := range others {
		if others[i].Decision.Accepted || slices.Contains(keep, i) {
			continue
		}
		if closest < 0 || others[i].Decision.Distance() < others[closest].Decision.Distance() {
			closest = i
		}
	}
	if closest < 0 && len(others) > len(keep) {
		closest = len(keep)
	}
	if closest >= 0 {
		keep = append(keep, closest)
	}
	slices.Sort(keep)

	alternatives := make([]Alternative, 0, len(keep))
	for _, i := range keep {
		other := others[i]
		alternative := Alternative{
			ReleaseName: other.ReleaseName, Indexer: other.Indexer, Size: other.Size, Seeders: other.Seeders, Decision: other.Decision,
		}
		if other.Decision.Accepted {
			alternative.Behind = behind(taken, other)
		}
		alternatives = append(alternatives, alternative)
	}

	return alternatives
}

// behind says what put a release after the one taken: the criterion of the
// engine, then the seeders and the age a search settles a tie with.
func behind(taken, other Contender) RankCriterion {
	switch criterion := RankedBy(taken.Decision, other.Decision); {
	case criterion != RankedEqual:
		return criterion
	case taken.Seeders != other.Seeders:
		return RankedBySeeders
	case taken.Published != other.Published:
		return RankedByAge
	}

	return RankedEqual
}

// FailureOutcome says what a failed grab led to.
type FailureOutcome struct {
	// Blocklisted tells that its release went on the blocklist.
	Blocklisted bool
	// SearchedAgain tells that another release was looked for.
	SearchedAgain bool
}

// Replacement is what an import placed and the file it replaced.
type Replacement struct {
	File HeldFile
	// Replaced is the file the version held, or nil for a first file.
	Replaced *HeldFile
	// Gains is what File brings over Replaced.
	Gains []UpgradeGain
}
