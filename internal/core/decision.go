package core

// ReleaseInfo is what is known of a release from its name: the facts the
// decision is made on.
type ReleaseInfo struct {
	Title string
	// Year is 0 when the name gives none.
	Year int
	// Seasons and Episodes are empty for a film; Episodes is empty for
	// whole seasons.
	Seasons  []int
	Episodes []int

	Source Source
	// Remux tells an untouched copy of a disc.
	Remux bool
	// Resolution is the number of lines, or 0 when unknown.
	Resolution int

	VideoCodec    string
	AudioCodec    string
	AudioChannels string
	HDR           []string
	// Languages lists the audio languages stated, as ISO 639-1 codes.
	Languages []string
	Edition   string
	Group     string

	Proper bool
	Repack bool
	// Revision is 1 for a first release, more for a proper or a repack.
	Revision int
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
}

// LanguageMatch says how the audio of a release stands against the languages
// a profile wants.
type LanguageMatch string

// How a release stands against the wanted languages. The empty value means
// that the profile does not look at languages.
const (
	// LanguageWanted: the release is in a wanted language, or has several
	// audio tracks.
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
	// RejectLanguageRequired: the profile waits for a wanted language and
	// the release is in none of them.
	RejectLanguageRequired RejectionReason = "language_required"
)

// Rejection is one reason a release is not taken, with the facts behind it.
type Rejection struct {
	Reason RejectionReason
	// Quality is the quality the reason is about: see each reason.
	Quality Quality
	// Cutoff is the cutoff of the profile, for RejectCutoffMet.
	Cutoff Quality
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
	// Rejections lists every reason not to take the release; empty when
	// it is accepted.
	Rejections []Rejection
}

// Decide weighs a release against a quality profile and what the version
// already holds for the same unit; held is nil when it holds nothing. Every
// reason for a rejection is reported, not only the first one.
//
// The wanted language comes before the quality: a release in a wanted
// language replaces a file that is not, whatever their qualities, and a file
// in a wanted language is never replaced by a release that is not. Between
// two that stand the same, the quality decides.
//
// originalLanguage is the ISO 639-1 code of the language the title was made
// in, or empty when unknown: a release or a file that states no language is
// taken to be in it.
func Decide(profile QualityProfile, release ReleaseInfo, held *HeldFile, originalLanguage string) Decision {
	// spoken returns the languages to go by: those stated or, when none
	// is, the original one.
	spoken := func(stated []string) []string {
		if len(stated) == 0 && originalLanguage != "" {
			return []string{originalLanguage}
		}

		return stated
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

	accepted := profile.Accepts(quality)
	if accepted {
		decision.QualityRank = profile.rank(quality) + 1
	} else {
		reject(Rejection{Reason: RejectQualityNotAccepted, Quality: quality})
	}

	wanted := profile.wantsLanguages(spoken(release.Languages))
	if len(profile.Languages) > 0 {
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

	replaces := held != nil
	if held != nil {
		// A proper or a repack of the quality held replaces it.
		revised := quality == held.Quality && release.Revision > held.Revision
		heldWanted := profile.wantsLanguages(spoken(held.Languages))
		switch {
		case !profile.UpgradesAllowed:
			reject(Rejection{Reason: RejectUpgradesNotAllowed, Quality: held.Quality})
		case wanted && !heldWanted:
			// The language alone is worth the replacement.
		case !wanted && heldWanted:
			reject(Rejection{Reason: RejectLanguageNotWanted, Quality: held.Quality})
		case revised:
		case profile.CutoffMet(held.Quality):
			reject(Rejection{Reason: RejectCutoffMet, Quality: held.Quality, Cutoff: profile.Cutoff})
		case accepted && profile.rank(quality) >= profile.rank(held.Quality):
			reject(Rejection{Reason: RejectNotAnUpgrade, Quality: held.Quality})
		}
	}

	decision.Accepted = len(decision.Rejections) == 0
	decision.Upgrade = decision.Accepted && replaces

	return decision
}
