package core

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// ReleaseInfo is what is known of a release from its name: the facts the
// decision is made on.
type ReleaseInfo struct {
	// Name is the name of the release, as given.
	Name  string
	Title string
	// Year is 0 when the name gives none.
	Year int
	// Seasons and Episodes are empty for a film; Episodes is empty for
	// whole seasons.
	Seasons  []int
	Episodes []int
	// Absolute lists the episodes the name numbers without a season:
	// counted from the first of the series, as anime releases do, or
	// within the season of a pack, as its files do. Empty when the name
	// gives none.
	Absolute []int
	// Leading is a number opening a name that says nothing else ("01 -
	// Pilot"): an episode only where a season folder says which season.
	Leading int
	// Counted is a number opening a name that gives its season and episode
	// as well ("0892 One Piece S21E001"): the episode counted from the first
	// of the series, or a word of the title (ADR 0083).
	Counted int

	Source Source
	// Remux tells an untouched copy of a disc.
	Remux bool
	// Light tells a small re-encode of a disc (HDLight, 4KLight, mHD): of
	// the quality of a Bluray encode, of less weight and detail. Custom
	// formats single it out (source "light").
	Light bool
	// Resolution is the number of lines, or 0 when unknown.
	Resolution int

	VideoCodec    string
	AudioCodec    string
	AudioChannels string
	HDR           []string
	// Languages lists the audio languages stated, as ISO 639-1 codes,
	// LanguageMulti and LanguageOriginal; for a release read from an
	// indexer, with what its MULTi holds (FromIndexer).
	Languages []string
	// SubtitleLanguages lists the languages of the subtitles stated, as
	// ISO 639-1 codes: they say nothing of the audio.
	SubtitleLanguages []string
	Edition           string
	Group             string
	// StreamingService is the service a web release was taken from, in
	// lower case as names write it ("amzn", "nf", "dsnp"); empty when the
	// name does not say.
	StreamingService string
	// BitDepth is the number of bits per colour the name states (10), or 0.
	BitDepth int
	// FrenchVariant tells which French dub a release states, when it does:
	// "vff" (France), "vfq" (Quebec), "vfi" (international) or "vf2" (both
	// France and Quebec). The language itself stays "fr" in Languages.
	FrenchVariant string

	Proper bool
	Repack bool
	// Revision is 1 for a first release, more for a proper or a repack.
	Revision int
	// UnknownWords lists the technical words of the name nothing
	// recognised: a decision on such a name is uncertain.
	UnknownWords []string

	// What the indexer says of the release, not its name: Size is in bytes,
	// 0 when unknown, and Seeders counts for torrents that told it.
	Size         int64
	Seeders      int
	SeedersKnown bool
	// IMDBID, TMDBID and TVDBID are the numbers of the title the indexer
	// says the release is for, not its name: empty and 0 when unknown.
	IMDBID string
	TMDBID int64
	TVDBID int64
	// Indexer is the name of the indexer that offers the release, and
	// IndexerPriority its priority, 1 asked first; 0 when unknown.
	Indexer         string
	IndexerPriority int
	// Flags lists what the indexer says of the release beyond its name:
	// FlagFreeleech. Empty when it says nothing.
	Flags []string
	// Protocol is how the release is downloaded; empty when unknown.
	Protocol DownloadProtocol
	// InfoHash and GUID identify the release, for the blocklist: the info
	// hash of a torrent, and the identifier the indexer gives it.
	InfoHash string
	GUID     string
}

// FromIndexer returns the release as read from an indexer: a release that
// says MULTi holds, besides its own languages, those the indexer says its
// MULTi holds (ADR 0032). The languages stay sorted.
func (r ReleaseInfo) FromIndexer(indexer Indexer) ReleaseInfo {
	if len(indexer.MultiLanguages) == 0 || !slices.Contains(r.Languages, LanguageMulti) {
		return r
	}
	languages := slices.Clone(r.Languages)
	for _, language := range indexer.MultiLanguages {
		if !slices.Contains(languages, language) {
			languages = append(languages, language)
		}
	}
	slices.Sort(languages)
	r.Languages = languages

	return r
}

// Quality names the quality of the release.
func (r ReleaseInfo) Quality() Quality {
	return QualityOf(r.Source, r.Resolution, r.Remux)
}

// HeldFile is what a version already holds for the unit a release is for.
type HeldFile struct {
	Quality  Quality
	Revision int
	// Languages lists the audio languages of the file, as ISO 639-1 codes
	// and LanguageMulti; empty when unknown.
	Languages []string
	// SubtitleLanguages lists the languages of the subtitles of the file,
	// as ISO 639-1 codes; empty when none or unknown.
	SubtitleLanguages []string
	// FormatScore is the score the custom formats of the file add up to.
	FormatScore int
	// ReleaseName is the name of the release the file came from; empty
	// when unknown.
	ReleaseName string
}

// HeldEpisode is the file a version holds for one episode of a season, as a
// season pack is weighed against it.
type HeldEpisode struct {
	Episode int
	File    HeldFile
}

// Target is what a release is weighed against: the profile of a version,
// the custom formats it scores, and what the version already holds.
type Target struct {
	Profile QualityProfile
	// Formats lists the custom formats that exist; the profile says which
	// of them count.
	Formats []CustomFormat
	// Held is what the version holds for the unit the release is for, or
	// nil when it holds nothing.
	Held *HeldFile
	// HeldEpisodes lists, for a season pack, the episodes of the season the
	// version already holds. The pack is weighed against them one by one;
	// Held is then not looked at.
	HeldEpisodes []HeldEpisode
	// MissingEpisodes lists, for a season pack, the episodes of the season
	// the version wants and holds no file for: monitored and out. A pack
	// brings them; they count with the held episodes it improves (ADR 0072),
	// unless a held episode came from that very pack.
	MissingEpisodes []int
	// Minutes is the length of the content the release holds, in minutes,
	// or 0 when the metadata do not say: the size rules are then ignored.
	Minutes int
	// PackEpisodes is how many episodes a season pack holds, or 0 when it
	// is not known: a ladder that counts per episode divides by it.
	PackEpisodes int
	// Pause is the pause the unit is under after an upgrade went wrong, or
	// nil. It keeps a held unit from being replaced meanwhile.
	Pause *PauseNotice
	// OriginalLanguage is the ISO 639-1 code of the language the title was
	// made in, or empty when unknown: a release or a file that states no
	// language is taken to be in it.
	OriginalLanguage string
	// Wanted is what the release is looked for, or nil when the release is
	// known to be for the right title and unit.
	Wanted *Wanted
	// Blocked lists the releases that failed for this media and are not to
	// be taken again (EF-15), by name and by identity.
	Blocked []BlockedRelease
	// Tried lists the releases whose files an import already weighed for the
	// version (see TriedReleases): they replace no file held (ADR 0082).
	Tried []ReleaseIdentity
}

// FormatMatch is a custom format a release has, with the score the profile
// gives it.
type FormatMatch struct {
	ID    int64
	Name  string
	Score int
	// Ladder is the name of the ladder the format is a tier of; empty for
	// a format on its own.
	Ladder string
	// Forbidden tells a format the profile forbids: the release is not
	// taken and Score is 0.
	Forbidden bool
}

// formatsOf returns the custom formats a release has and the profile scores
// or forbids, and the sum of their scores. The formats on their own come
// first, in their order, then one tier at most per ladder: the first of its
// tiers that matches, whether the profile counts it or not (ADR 0038).
func formatsOf(target Target, release ReleaseInfo) ([]FormatMatch, int) {
	profile := target.Profile
	var matches []FormatMatch
	score := 0
	for _, format := range matchedFormats(target.Formats, release, target.PackEpisodes) {
		match := FormatMatch{ID: format.ID, Name: format.Name, Ladder: format.LadderName}
		if slices.Contains(profile.ForbiddenFormats, format.ID) {
			match.Forbidden = true
		} else if points, scored := profile.FormatScores[format.ID]; scored {
			match.Score = points
		} else {
			continue
		}
		matches = append(matches, match)
		score += match.Score
	}

	return matches, score
}

// FilenameFormats names the custom formats a release has that ask to be
// written in the name of its file, in the order they are weighed.
func FilenameFormats(formats []CustomFormat, release ReleaseInfo) []string {
	var names []string
	for _, format := range matchedFormats(formats, release, 0) {
		if format.InFilename {
			names = append(names, format.Name)
		}
	}

	return names
}

// matchedFormats returns the custom formats a release has: those on their
// own first, in their order, then one tier at most per ladder, the first of
// its tiers that matches.
func matchedFormats(formats []CustomFormat, release ReleaseInfo, packEpisodes int) []CustomFormat {
	var matched, tiers []CustomFormat
	for _, format := range formats {
		if format.LadderID != 0 {
			tiers = append(tiers, format)

			continue
		}
		if format.Matches(release) {
			matched = append(matched, format)
		}
	}
	slices.SortStableFunc(tiers, func(a, b CustomFormat) int {
		return cmp.Or(cmp.Compare(a.LadderName, b.LadderName), cmp.Compare(a.LadderID, b.LadderID), a.Position-b.Position)
	})
	var settled int64
	for _, tier := range tiers {
		if tier.LadderID == settled {
			continue
		}
		weighed := release
		if tier.PerEpisode {
			weighed.Size /= int64(episodesHeld(release, packEpisodes))
		}
		if tier.matches(weighed, true) {
			settled = tier.LadderID
			matched = append(matched, tier)
		}
	}

	return matched
}

// episodesHeld returns how many episodes a release holds, by what is known:
// those of a season pack, counted by the library, or those its name lists;
// 1 when it is one episode or the count is unknown.
func episodesHeld(release ReleaseInfo, packEpisodes int) int {
	switch {
	case isSeasonPack(release) && packEpisodes > 1:
		return packEpisodes
	case len(release.Episodes) > 1:
		return len(release.Episodes)
	case len(release.Seasons) == 0 && len(release.Absolute) > 1:
		return len(release.Absolute)
	}

	return 1
}

// LanguageMatch says how the audio of a release stands against the languages
// a profile wants.
type LanguageMatch string

// How a release stands against the wanted languages. The empty value means
// that the profile does not look at languages.
const (
	// LanguageWanted: the release is in a wanted language.
	LanguageWanted LanguageMatch = "wanted"
	// LanguageOther: the release is in another language, or states none.
	LanguageOther LanguageMatch = "other"
)

// RejectionReason says why a release is not taken. The values are stable:
// the API exposes them as they are (EA-04).
type RejectionReason string

// The reasons a release is rejected for.
const (
	// RejectQualityNotAccepted: the profile does not list the quality of
	// the release. Rejection.Quality is that quality.
	RejectQualityNotAccepted RejectionReason = "quality_not_accepted"
	// RejectUpgradesNotAllowed: something is held and the profile forbids
	// replacing it. Rejection.Quality is the quality held.
	RejectUpgradesNotAllowed RejectionReason = "upgrades_not_allowed"
	// RejectCutoffMet: what is held already reaches the cutoff of the
	// profile. Rejection.Quality is the quality held.
	RejectCutoffMet RejectionReason = "cutoff_met"
	// RejectNotAnUpgrade: the release is not better than what is held.
	// Rejection.Quality is the quality held.
	RejectNotAnUpgrade RejectionReason = "not_an_upgrade"
	// RejectLanguageNotWanted: what is held is in a wanted language and the
	// release is not: taking it would lose that language.
	// Rejection.Quality is the quality held.
	RejectLanguageNotWanted RejectionReason = "language_not_wanted"
	// RejectMultilingualLost: what is held has several audio tracks, the
	// wanted language among them, and the release has fewer without being of
	// a better quality: taking it would lose the tracks for nothing. Rejection.Quality is the quality held.
	RejectMultilingualLost RejectionReason = "multilingual_lost"
	// RejectLanguageRequired: the profile waits for a wanted language and
	// the release is in none of them.
	RejectLanguageRequired RejectionReason = "language_required"
	// RejectFormatScoreTooLow: the custom formats of the release add up to
	// less than the profile asks for. Rejection.Score and Minimum say how
	// much.
	RejectFormatScoreTooLow RejectionReason = "format_score_too_low"
	// RejectWrongTitle: the release is for another title than the wanted
	// one, or its title could not be read.
	RejectWrongTitle RejectionReason = "wrong_title"
	// RejectWrongYear: the release is a film or a series of the wanted
	// title, from another year (ADR 0067).
	RejectWrongYear RejectionReason = "wrong_year"
	// RejectYearUnknown: the release names a film of the wanted title
	// without a year, and another film goes by that title (a remake, an
	// earlier adaptation): nothing tells which of the two it holds.
	//
	// It is the safe side of a choice. Most film releases give their year;
	// one that does not is taken when the title is the film's alone, and
	// waited past when a homonym makes a wrong grab plausible, since a wrong
	// film costs a download, an import and a removal while a release with
	// the year usually comes. The homonyms are the films a metadata source
	// lists under the same title (Wanted.Homonyms); when it cannot be asked,
	// one is taken to exist.
	RejectYearUnknown RejectionReason = "year_unknown"
	// RejectWrongUnit: the release does not hold the wanted film, season
	// or episode.
	RejectWrongUnit RejectionReason = "wrong_unit"
	// RejectBlocklisted: the release failed for this media before and is
	// on its blocklist.
	RejectBlocklisted RejectionReason = "blocklisted"
	// RejectSizeTooSmall: the release is smaller, per minute of content,
	// than the profile takes for its quality. Rejection.Actual and Limit
	// say how much, in megabytes per minute.
	RejectSizeTooSmall RejectionReason = "size_too_small"
	// RejectSizeTooLarge: the release is larger, per minute of content,
	// than the profile takes for its quality. Rejection.Actual and Limit
	// say how much, in megabytes per minute.
	RejectSizeTooLarge RejectionReason = "size_too_large"
	// RejectUndersizedForQuality: the release is too small to be of the
	// quality it announces. Rejection.Actual and Limit say how much, in
	// megabytes per minute.
	RejectUndersizedForQuality RejectionReason = "undersized_for_quality"
	// RejectSeedersTooLow: the torrent has fewer seeders than the profile
	// asks for. Rejection.Actual and Limit say how many.
	RejectSeedersTooLow RejectionReason = "seeders_too_low"
	// RejectPackNotEnoughUpgrades: the season pack brings fewer episodes
	// than the profile asks for, counting the held ones it improves and the
	// missing ones (ADR 0072). Rejection.Score is how many it brings and
	// Minimum how many it has to.
	RejectPackNotEnoughUpgrades RejectionReason = "pack_not_enough_upgrades"
	// RejectUpgradePaused: an upgrade of this unit went wrong a short
	// while ago and it is left alone until Rejection.Until, for
	// Rejection.Pause.
	RejectUpgradePaused RejectionReason = "upgrade_paused"
	// RejectPackForEpisode: the release is a season pack, one episode is
	// wanted, and the profile takes only the episode.
	RejectPackForEpisode RejectionReason = "pack_for_episode"
	// RejectFormatForbidden: the release has a custom format the profile
	// forbids. Rejection.Format names it.
	RejectFormatForbidden RejectionReason = "format_forbidden"
	// RejectFormatScoreCutoffReached: what is held, of the same quality,
	// already reaches the score the profile stops at. Rejection.Score is
	// the score held and Minimum that cutoff.
	RejectFormatScoreCutoffReached RejectionReason = "format_score_cutoff_reached"
	// RejectFormatScoreGainTooLow: the release scores better than what is
	// held, of the same quality, by less than the profile asks for.
	// Rejection.Score is its score as a file (Decision.FileFormatScore) and
	// Minimum the least that replaces.
	RejectFormatScoreGainTooLow RejectionReason = "format_score_gain_too_low"
	// RejectSuperseded: the release was imported for this version before and
	// another file has taken its place, or its import found the file held
	// better. Taken again, it would be replaced again (ADR 0082).
	// Rejection.Quality is the quality held.
	RejectSuperseded RejectionReason = "superseded"
)

// Rejection is one reason a release is not taken, with the facts behind it.
type Rejection struct {
	Reason RejectionReason
	// Quality is the quality the reason is about: see each reason.
	Quality Quality
	// Cutoff is the cutoff of the profile, for RejectCutoffMet.
	Cutoff Quality
	// Score and Minimum are the score of the release and the least the
	// profile takes, for RejectFormatScoreTooLow.
	Score   int
	Minimum int
	// Format names the custom format, for RejectFormatForbidden.
	Format string
	// Actual and Limit are what was measured and the bound it crossed, for
	// the size and the seeders reasons.
	Actual float64
	Limit  float64
	// Until and Pause say when a paused upgrade can be tried again and
	// why it rests, for RejectUpgradePaused.
	Until time.Time
	Pause UpgradePauseReason
}

// EpisodeChange says what a season pack brings for one episode the version
// holds.
type EpisodeChange string

// What a season pack does to a held episode.
const (
	// EpisodeUpgraded: the pack's episode replaces the held one.
	EpisodeUpgraded EpisodeChange = "upgraded"
	// EpisodeUnchanged: the held episode stays; Reason says why.
	EpisodeUnchanged EpisodeChange = "unchanged"
	// EpisodeLanguageLost: the pack would lose a wanted language the held
	// episode has.
	EpisodeLanguageLost EpisodeChange = "language_lost"
)

// EpisodeVerdict is the outcome of a season pack for one held episode.
type EpisodeVerdict struct {
	Episode int
	Change  EpisodeChange
	// Held is the quality of the episode held.
	Held Quality
	// Reason is why an unchanged or degraded episode is not replaced.
	Reason RejectionReason
}

// Decision is what the engine concludes about one release, with everything
// it weighed: nothing is decided that is not written here (EA-04).
type Decision struct {
	// Accepted tells whether the release may be taken.
	Accepted bool
	// Upgrade tells an accepted release that replaces a held file.
	Upgrade bool
	// Quality is the quality read in the release.
	Quality Quality
	// QualityRank is the place of that quality among the QualityCount the
	// profile accepts, 1 for the most wanted; 0 when it is not accepted.
	QualityRank  int
	QualityCount int
	// Revision is the revision of the release: it settles between two
	// releases of the same quality.
	Revision int
	// Language says how the release stands against the languages the
	// profile wants; empty when it wants none.
	Language LanguageMatch
	// Multilingual tells a release with several audio tracks, the wanted
	// language among them: it comes before one in the wanted language alone.
	// It is never set for a profile that wants no language.
	Multilingual bool
	// Formats lists the custom formats the release has and the profile
	// scores, in the order of the formats; FormatScore is their sum. It
	// settles between two releases of the same quality, before the
	// revision.
	Formats     []FormatMatch
	FormatScore int
	// FileFormatScore is what the release scores as the file it would
	// become: without what is its indexer's, a flag or the name of the
	// indexer (ADR 0060). It is what is compared with the score of a file
	// held; FormatScore ranks the release among the others.
	FileFormatScore int
	// AfterEpisodes tells a season pack weighed for one episode, which the
	// profile ranks after the releases of the episode itself, whatever
	// their quality.
	AfterEpisodes bool
	// Health is the tier of the seeders of a torrent; HealthUnknown for a
	// release that does not tell them. Within a quality, it comes before
	// the score of the custom formats.
	Health SeedHealth
	// SizeFit says how the size of the release, per minute of content,
	// stands against the ideal of its quality, IdealPerMinute (megabytes
	// per minute, 0 when there is none); PerMinute is the size measured.
	// It settles after the revision.
	SizeFit        SizeFit
	PerMinute      float64
	IdealPerMinute float64
	// IndexerPriority is the priority of the indexer that offers the
	// release, 1 asked first, 0 when unknown; it settles after the size.
	IndexerPriority int
	// Protocol is how the release is downloaded, and ProtocolPreferred
	// tells the one the profile prefers; it settles last.
	Protocol          DownloadProtocol
	ProtocolPreferred bool
	// Episodes tells, for a season pack weighed against held episodes,
	// what it does to each of them, in episode order; empty otherwise.
	Episodes []EpisodeVerdict
	// MissingEpisodes lists, for a season pack weighed against held
	// episodes, the episodes of the season it brings that the version lacks,
	// in order; empty otherwise.
	MissingEpisodes []int
	// Rejections lists every reason not to take the release; empty when
	// it is accepted.
	Rejections []Rejection
}

// Decide weighs a release against a target: a quality profile and what the
// version already holds for the same unit. Every reason for a rejection is
// reported, not only the first one.
//
// The wanted language comes before the quality: a release in a wanted
// language replaces a file that is not, whatever their qualities, and a file
// in a wanted language is never replaced by a release that is not. Several
// audio tracks, the wanted language among them, come above the wanted language
// alone: they replace it at a quality that is not lower, and are given up for
// it only for a better quality. Between two that stand the same, the quality decides; between two of the same
// quality, the score of their custom formats, then their revision.
func Decide(target Target, release ReleaseInfo) Decision {
	profile, held, originalLanguage := target.Profile, target.Held, target.OriginalLanguage
	// spoken returns the languages to go by: those stated, the original
	// one for LanguageOriginal, or the original one when none is stated.
	spoken := func(stated []string) []string {
		return withOriginal(stated, originalLanguage)
	}

	quality := release.Quality()
	decision := Decision{
		Quality:      quality,
		QualityCount: len(profile.Qualities),
		Revision:     release.Revision,
	}
	reject := func(rejection Rejection) {
		decision.Rejections = append(decision.Rejections, rejection)
	}
	if target.Wanted != nil {
		decision.Rejections = target.Wanted.rejections(release)
	}
	for _, blocked := range target.Blocked {
		if blocked.Blocks(release) {
			reject(Rejection{Reason: RejectBlocklisted})

			break
		}
	}

	accepted := profile.Accepts(quality)
	if accepted {
		decision.QualityRank = profile.rank(quality) + 1
	} else {
		reject(Rejection{Reason: RejectQualityNotAccepted, Quality: quality})
	}

	decision.Formats, decision.FormatScore = formatsOf(target, release)
	decision.FileFormatScore = decision.FormatScore
	if len(release.Flags) > 0 || release.Indexer != "" {
		_, decision.FileFormatScore = formatsOf(target, release.asFile())
	}
	for _, match := range decision.Formats {
		if match.Forbidden {
			reject(Rejection{Reason: RejectFormatForbidden, Format: match.Name})
		}
	}
	if decision.FormatScore < profile.MinFormatScore {
		reject(Rejection{Reason: RejectFormatScoreTooLow, Score: decision.FormatScore, Minimum: profile.MinFormatScore})
	}

	// What ranks a release within its quality (ADR 0034).
	decision.Health = healthOf(release)
	decision.SizeFit, decision.PerMinute, decision.IdealPerMinute = profile.Rules.sizeFit(release, quality, target.Minutes)
	decision.IndexerPriority = release.IndexerPriority
	decision.Protocol = release.Protocol
	decision.ProtocolPreferred = release.Protocol != "" && release.Protocol == profile.Rules.PreferredProtocol
	profile.Rules.packForEpisode(&decision, target.Wanted, release)

	tier := profile.languageTier(spoken(release.Languages), release.SubtitleLanguages)
	wanted := tier > tierOtherLanguage
	decision.Multilingual = tier == tierSeveralTracks
	if len(profile.Languages) > 0 || len(profile.SubtitleLanguages) > 0 {
		decision.Language = LanguageOther
		if wanted {
			decision.Language = LanguageWanted
		}
	}

	// A profile that waits for its language takes nothing else, whatever is
	// held: that reason says it all.
	if !wanted && profile.LanguageRequired {
		reject(Rejection{Reason: RejectLanguageRequired})
		held = nil
	}

	// bettered says why a release does not better a held file, by what the
	// two say of themselves, if it does not.
	bettered := func(held HeldFile) (Rejection, bool) {
		// The release a file came from betters it in nothing, whatever an
		// estimate of its score says: a season pack weighs its size by the
		// episodes the library counts, the file by its own.
		if held.ReleaseName != "" && strings.EqualFold(held.ReleaseName, release.Name) {
			return Rejection{Reason: RejectNotAnUpgrade, Quality: held.Quality}, true
		}
		// Of the quality held, a better score replaces the file; at the
		// same score, a proper or a repack does.
		// A better score has to be worth it: the held one under the
		// cutoff of the profile, and passed by the gain it asks for.
		// The score is that of the file the release would become: what
		// is its indexer's betters no file (ADR 0060).
		score := decision.FileFormatScore
		revised := quality == held.Quality && score == held.FormatScore && release.Revision > held.Revision
		var unworthy *Rejection
		if quality == held.Quality && score > held.FormatScore {
			switch {
			case profile.FormatScoreCutoff > 0 && held.FormatScore >= profile.FormatScoreCutoff:
				unworthy = &Rejection{
					Reason: RejectFormatScoreCutoffReached, Quality: held.Quality,
					Score: held.FormatScore, Minimum: profile.FormatScoreCutoff,
				}
			case score-held.FormatScore < profile.formatGain():
				unworthy = &Rejection{
					Reason: RejectFormatScoreGainTooLow, Quality: held.Quality,
					Score: score, Minimum: held.FormatScore + profile.formatGain(),
				}
			default:
				revised = true
			}
		}
		heldTier := profile.languageTier(spoken(held.Languages), held.SubtitleLanguages)
		// Several tracks replace one wanted language at a quality that is not
		// lower, past the cutoff too.
		moreTracks := tier > heldTier && heldTier > tierOtherLanguage
		switch {
		case !profile.UpgradesAllowed:
			return Rejection{Reason: RejectUpgradesNotAllowed, Quality: held.Quality}, true
		case tier > heldTier && heldTier == tierOtherLanguage:
			// The language alone is worth the replacement.
		case tier == tierOtherLanguage && heldTier > tierOtherLanguage:
			return Rejection{Reason: RejectLanguageNotWanted, Quality: held.Quality}, true
		case tier < heldTier && (!accepted || profile.rank(quality) >= profile.rank(held.Quality)):
			// Fewer tracks are given up only for a better quality.
			return Rejection{Reason: RejectMultilingualLost, Quality: held.Quality}, true
		case moreTracks && accepted && profile.rank(quality) <= profile.rank(held.Quality):
			// The tracks are worth the replacement.
		case moreTracks:
			return Rejection{Reason: RejectNotAnUpgrade, Quality: held.Quality}, true
		case revised:
		case unworthy != nil:
			return *unworthy, true
		case profile.CutoffMet(held.Quality):
			return Rejection{Reason: RejectCutoffMet, Quality: held.Quality, Cutoff: profile.Cutoff}, true
		case accepted && profile.rank(quality) >= profile.rank(held.Quality):
			return Rejection{Reason: RejectNotAnUpgrade, Quality: held.Quality}, true
		}

		return Rejection{}, false
	}
	// againstHeld says why a release does not replace a held file, if it
	// does not. The files of a release tried before already lost their place
	// to another, whatever its name promises (ADR 0082).
	tried := target.tried(release)
	againstHeld := func(held HeldFile) (Rejection, bool) {
		rejection, rejected := bettered(held)
		if !rejected && tried {
			return Rejection{Reason: RejectSuperseded, Quality: held.Quality}, true
		}

		return rejection, rejected
	}

	for _, rejection := range profile.Rules.sizeRejections(release, quality, target.Minutes) {
		reject(rejection)
	}

	replaces := held != nil
	pack := held == nil && isSeasonPack(release) && len(target.HeldEpisodes) > 0
	switch {
	case held != nil:
		if rejection, rejected := againstHeld(*held); rejected {
			reject(rejection)
		}
	case pack:
		// A pack a held episode came from, or one tried before, was imported
		// already: what it held, the library got, and the episodes still
		// missing are not in it (a pack of 8 episodes for a season of 61).
		if tried || target.gave(release) {
			target.MissingEpisodes = nil
		}
		// A pack that improves no held episode replaces nothing: it fills
		// the season.
		var improved int
		decision.Episodes, improved, decision.Rejections = weighPack(target, profile, againstHeld, decision.Rejections)
		decision.MissingEpisodes = slices.Sorted(slices.Values(target.MissingEpisodes))
		replaces = improved > 0
	}
	if replaces && target.Pause != nil {
		reject(Rejection{Reason: RejectUpgradePaused, Until: target.Pause.Until, Pause: target.Pause.Reason})
	}

	decision.Accepted = len(decision.Rejections) == 0
	decision.Upgrade = decision.Accepted && replaces

	return decision
}

// tried tells whether an import already weighed the files of the release for
// the version.
func (t Target) tried(release ReleaseInfo) bool {
	return slices.ContainsFunc(t.Tried, func(identity ReleaseIdentity) bool { return identity.Is(release) })
}

// gave tells whether a held episode came from the release, by its name
// whatever its case.
func (t Target) gave(release ReleaseInfo) bool {
	return release.Name != "" && slices.ContainsFunc(t.HeldEpisodes, func(episode HeldEpisode) bool {
		return strings.EqualFold(episode.File.ReleaseName, release.Name)
	})
}

// asFile is the release as the file it would become: without what is its
// indexer's, the flags and the name of the indexer (ADR 0060).
func (r ReleaseInfo) asFile() ReleaseInfo {
	r.Flags, r.Indexer = nil, ""

	return r
}

// Same reports two held files that are worth the same to a profile: their
// quality, revision, languages and score.
func (h HeldFile) Same(other HeldFile) bool {
	return h.Quality == other.Quality && max(h.Revision, 1) == max(other.Revision, 1) && h.FormatScore == other.FormatScore &&
		SameLanguages(h.Languages, other.Languages) && SameLanguages(h.SubtitleLanguages, other.SubtitleLanguages)
}
