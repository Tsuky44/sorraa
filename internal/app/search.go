package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// MaxFoundReleases bounds what a search returns: the best ones are kept.
const MaxFoundReleases = 500

const (
	// foundTTL is how long a found release can be taken after its search.
	foundTTL = 30 * time.Minute
	// maxRemembered bounds the found releases kept in memory.
	maxRemembered = 5000
)

// foundEntry is a found release and when it stops being known.
type foundEntry struct {
	release FoundRelease
	expires time.Time
}

// MediaReader is the port to one media of the library, its versions
// carrying the quality profile they follow.
type MediaReader interface {
	Media(ctx context.Context, id int64) (core.Media, error)
}

// DecisionMemory is the port to what earlier decisions left behind: the
// blocklist of a media (EF-15), the units resting after an upgrade went
// wrong, and when the releases a profile delays were first seen (EF-14).
type DecisionMemory interface {
	// BlockedIdentities returns the releases blocked for a media, by name
	// and by identity.
	BlockedIdentities(ctx context.Context, mediaID int64) ([]core.BlockedRelease, error)
	// UpgradePauses returns the units of a media resting after an upgrade
	// went wrong.
	UpgradePauses(ctx context.Context, mediaID int64) ([]core.UpgradePause, error)
	// SightReleases records that accepted releases were seen for units and
	// returns, for each, the first time one was (ADR 0035).
	SightReleases(ctx context.Context, sightings []core.ReleaseSighting) ([]core.ReleaseSighting, error)
}

// LibraryTitles is the port to what the releases of a feed are recognised
// against: the titles of the library, and what downloads are under way.
type LibraryTitles interface {
	MediaTitles(ctx context.Context) ([]core.MediaTitle, error)
	// Grabs returns the grabs of a media, the latest first.
	Grabs(ctx context.Context, mediaID, beforeID int64, activeOnly bool, limit int) ([]core.Grab, error)
}

// ReleaseSearcher is the port to the indexers.
type ReleaseSearcher interface {
	Search(ctx context.Context, query core.ReleaseQuery) ([]IndexerResult, error)
}

// ReleaseSearchRequest is what releases are looked for.
type ReleaseSearchRequest struct {
	MediaID int64
	// UnitID is the film, the season or the episode wanted; 0 means the
	// whole media.
	UnitID int64
	// VersionID is the version the releases are weighed for; 0 means the
	// first one.
	VersionID int64
}

// FoundRelease is a release an indexer offers, what its name says and what
// is decided of it.
type FoundRelease struct {
	// ID names the release for a while after its search: it is what a
	// grab is asked with, in place of the address the release is
	// downloaded from, which never leaves the server (ADR 0015).
	ID string
	// MediaID, MediaKind, UnitID and VersionID say what the release was
	// searched for; UnitID is 0 for the whole media.
	MediaID   int64
	MediaKind core.MediaKind
	UnitID    int64
	VersionID int64

	Release core.Release
	// Indexer is the name of the indexer that offers it.
	Indexer  string
	Info     core.ReleaseInfo
	Decision core.Decision
	// Weighed is what the release was weighed against: the profile, what
	// was held. A grab keeps it in its choice (ADR 0039).
	Weighed core.Target
}

// ReleaseSearch is the outcome of a search: what was asked, what each
// indexer answered, and every release with its decision, the one to prefer
// first.
type ReleaseSearch struct {
	Query    core.ReleaseQuery
	Indexers []IndexerResult
	Releases []FoundRelease
}

// Search asks the indexers for a media, or a part of it, and decides on
// each release they offer for one version (EF-13): nothing is hidden, a
// rejected release comes with every reason. Nothing is grabbed.
func (r *Releases) Search(ctx context.Context, request ReleaseSearchRequest) (ReleaseSearch, error) {
	media, err := r.media.Media(ctx, request.MediaID)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases: %w", err)
	}
	version, err := versionOf(media, request.VersionID)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: %w", media.ID, err)
	}
	wanted, err := wantedOf(media, request.UnitID)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: %w", media.ID, err)
	}
	wanted.Homonyms = r.homonymsOf(ctx, media)

	profile, err := r.profiles.QualityProfile(ctx, version.EffectiveQualityProfileID)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: quality profile: %w", media.ID, err)
	}
	formats, err := r.formats.CustomFormats(ctx)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: custom formats: %w", media.ID, err)
	}

	blocked, err := r.memory.BlockedIdentities(ctx, media.ID)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: blocklist: %w", media.ID, err)
	}

	pauses, err := r.memory.UpgradePauses(ctx, media.ID)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: upgrade pauses: %w", media.ID, err)
	}

	grabs, err := r.library.Grabs(ctx, media.ID, 0, false, maxTracked)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: grabs: %w", media.ID, err)
	}

	query := media.SearchQuery(wanted.Season, wanted.Episode)
	answers, err := r.indexers.Search(ctx, query)
	if err != nil {
		return ReleaseSearch{}, fmt.Errorf("search releases for media %d: %w", media.ID, err)
	}

	target := core.Target{
		Profile: profile, Formats: formats, OriginalLanguage: media.OriginalLanguage, Wanted: &wanted, Blocked: blocked,
		Held: heldFor(media, request.UnitID, version.ID), HeldEpisodes: heldEpisodesFor(media, request.UnitID, version.ID),
		MissingEpisodes: missingEpisodesFor(media, grabs, request.UnitID, version.ID, r.now()),
		Pause:           core.ActivePause(pauses, profile.Rules, media.ID, request.UnitID, version.ID, r.now()),
		Tried:           core.TriedReleases(grabs, version.ID),
	}
	search := ReleaseSearch{Query: query, Indexers: answers, Releases: []FoundRelease{}}
	for _, answer := range answers {
		for _, release := range answer.Releases {
			info := withOffer(ReadReleaseName(release.Name).FromIndexer(answer.Indexer), release)
			weighed := episodeTarget(target, media, request.UnitID, info, version.ID, pauses, r.now())
			weighed.Minutes, weighed.PackEpisodes = contentMinutes(media, info), packEpisodes(media, info)
			search.Releases = append(search.Releases, FoundRelease{
				ID:        rand.Text(),
				MediaID:   media.ID,
				MediaKind: media.Kind,
				UnitID:    request.UnitID,
				VersionID: version.ID,

				Release:  release,
				Indexer:  answer.Indexer.Name,
				Info:     info,
				Decision: core.Decide(weighed, info),
				Weighed:  weighed,
			})
		}
	}
	slices.SortStableFunc(search.Releases, func(a, b FoundRelease) int {
		return cmp.Or(
			core.CompareDecisions(a.Decision, b.Decision),
			cmp.Compare(b.Release.Seeders, a.Release.Seeders),
			b.Release.PublishedAt.Compare(a.Release.PublishedAt),
		)
	})
	search.Releases = search.Releases[:min(len(search.Releases), MaxFoundReleases)]
	r.remember(search.Releases)

	return search, nil
}

// remember keeps found releases for foundTTL, forgetting first those that
// expired, then the oldest ones when there are too many.
func (r *Releases) remember(releases []FoundRelease) {
	now := r.now()

	r.mu.Lock()
	defer r.mu.Unlock()

	for id, entry := range r.found {
		if !entry.expires.After(now) {
			delete(r.found, id)
		}
	}
	for _, release := range releases {
		r.found[release.ID] = foundEntry{release: release, expires: now.Add(foundTTL)}
	}
	if excess := len(r.found) - maxRemembered; excess > 0 {
		ids := make([]string, 0, len(r.found))
		for id := range r.found {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, func(a, b string) int { return r.found[a].expires.Compare(r.found[b].expires) })
		for _, id := range ids[:excess] {
			delete(r.found, id)
		}
	}
}

// Found returns a release a search found less than half an hour ago, or
// core.ErrReleaseExpired.
func (r *Releases) Found(id string) (FoundRelease, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, known := r.found[id]
	if !known || !entry.expires.After(r.now()) {
		return FoundRelease{}, core.ErrReleaseExpired
	}

	return entry.release, nil
}

// versionOf returns the version of a media a search is made for, with the
// profile it follows.
func versionOf(media core.Media, id int64) (core.Version, error) {
	for _, version := range media.Versions {
		if id != 0 && version.ID != id {
			continue
		}
		if version.EffectiveQualityProfileID == 0 {
			return core.Version{}, fmt.Errorf("%w: version %d follows none", core.ErrQualityProfileNotFound, version.ID)
		}

		return version, nil
	}

	return core.Version{}, fmt.Errorf("%w: version %d", core.ErrVersionNotFound, id)
}

// wantedOf says what releases have to be to serve a unit of a media, or
// the whole media for unit 0.
func wantedOf(media core.Media, unitID int64) (core.Wanted, error) {
	wanted := core.Wanted{
		Kind: media.Kind, Titles: media.Titles(), Year: media.Year,
		IMDBID: media.IMDBID, TMDBID: media.TMDBID, TVDBID: media.TVDBID,
	}
	if unitID == 0 {
		return wanted, nil
	}

	for _, unit := range media.Units {
		if unit.ID != unitID {
			continue
		}
		// Releases number a unit by the order the media is followed in, an
		// episode of a joined season by the run it is in (ADR 0080).
		season, episode := media.SearchNumbers(unit)
		if unit.Kind == core.UnitKindSeason {
			// A season pack is named by the number the order gives it
			// (ADR 0070): the aired one unless the group renumbers it.
			season = media.SeasonOf(unit)
		}
		if unit.Kind == core.UnitKindSeason || unit.Kind == core.UnitKindEpisode {
			wanted.Season = &season
		}
		if unit.Kind == core.UnitKindEpisode {
			wanted.Episode = &episode
			if absolute, ok := media.AbsoluteNumber(unit); ok {
				wanted.Absolute = &absolute
			}
		}

		return wanted, nil
	}

	return core.Wanted{}, fmt.Errorf("%w: unit %d", core.ErrUnitNotFound, unitID)
}

// heldFor returns what a version holds for the unit a search is for: the
// film of a movie, or the episode asked for. A season is weighed against
// its episodes one by one (see heldEpisodesFor), a whole series as if
// nothing were held.
func heldFor(media core.Media, unitID, versionID int64) *core.HeldFile {
	for _, unit := range media.Units {
		wanted := unit.ID == unitID && unit.Kind == core.UnitKindEpisode || unit.Kind == core.UnitKindMovie
		if !wanted {
			continue
		}
		if file, found := media.FileOf(unit.ID, versionID); found {
			held := file.Held()

			return &held
		}
	}

	return nil
}

// episodeTarget narrows the target of a season search to the episode a
// release of episodes is for: it is weighed against the file held for that
// episode, as the feeds weigh it, and not as a pack that fills the season.
// Any other target, or a release of a whole season, keeps the target.
func episodeTarget(target core.Target, media core.Media, unitID int64, info core.ReleaseInfo, versionID int64, pauses []core.UpgradePause, now time.Time) core.Target {
	if !slices.ContainsFunc(media.Units, func(unit core.Unit) bool { return unit.ID == unitID && unit.Kind == core.UnitKindSeason }) {
		return target
	}
	units := media.UnitsFor(info)
	if len(units) == 0 || units[0].Kind != core.UnitKindEpisode {
		return target
	}

	episode := units[0]
	target.Held = heldFor(media, episode.ID, versionID)
	target.HeldEpisodes, target.MissingEpisodes = nil, nil
	target.Pause = core.ActivePause(pauses, target.Profile.Rules, media.ID, episode.ID, versionID, now)

	return target
}

// Recent reads the feeds of the indexers and returns the releases worth
// taking (EF-10): those that are for a monitored film, season or episode
// of the library and that the engine accepts for one of its versions, each
// with its own profile, given what that version holds. The one to prefer comes first. What a download is already
// under way for is left out, and so is a whole season when the version
// already holds one of its episodes and the pack does not bring enough of
// them, improved or missing (ADR 0072).
func (r *Releases) Recent(ctx context.Context) ([]FoundRelease, error) {
	answers, err := r.indexers.Search(ctx, core.ReleaseQuery{Recent: true})
	if err != nil {
		return nil, fmt.Errorf("read feeds: %w", err)
	}
	r.watchFeeds(ctx, answers)
	titles, err := r.library.MediaTitles(ctx)
	if err != nil {
		return nil, fmt.Errorf("read feeds: %w", err)
	}
	index := core.NewLibraryIndex(titles)
	formats, err := r.formats.CustomFormats(ctx)
	if err != nil {
		return nil, fmt.Errorf("read feeds: custom formats: %w", err)
	}

	// What is read of each media a release is for, once per reading.
	known := map[int64]*feedMedia{}
	found := []FoundRelease{}
	for _, answer := range answers {
		for _, release := range answer.Releases {
			info := withOffer(ReadReleaseName(release.Name).FromIndexer(answer.Indexer), release)
			for _, title := range index.Match(info) {
				entry, err := r.feedMedia(ctx, known, title.ID)
				if err != nil {
					return nil, fmt.Errorf("read feeds: media %d: %w", title.ID, err)
				}
				if info.Year == 0 && len(entry.versions) > 0 && entry.homonyms == nil {
					homonyms := r.homonymsOf(ctx, entry.media)
					entry.homonyms = &homonyms
				}
				found = append(found, entry.weigh(release, answer.Indexer.Name, info, formats, r.now())...)
			}
		}
	}

	if found, err = r.withoutDelayed(ctx, found, known); err != nil {
		return nil, fmt.Errorf("read feeds: %w", err)
	}

	slices.SortStableFunc(found, func(a, b FoundRelease) int {
		return cmp.Or(
			core.CompareDecisions(a.Decision, b.Decision),
			cmp.Compare(b.Release.Seeders, a.Release.Seeders),
			b.Release.PublishedAt.Compare(a.Release.PublishedAt),
		)
	})
	found = found[:min(len(found), MaxFoundReleases)]
	r.remember(found)

	return found, nil
}

// withoutDelayed leaves out the releases a quality profile holds back (EF-14):
// those for a unit it waits to see a better release for. The delay counts
// from the first time an accepted release was seen for the unit, which is
// kept until a release is grabbed for it (ADR 0035): a release that leaves
// the page of the feed does not start it again. Once it is over the best
// release of the moment is among those kept.
func (r *Releases) withoutDelayed(ctx context.Context, found []FoundRelease, known map[int64]*feedMedia) ([]FoundRelease, error) {
	type unit struct{ mediaID, unitID, versionID int64 }
	candidates := map[unit][]core.DelayCandidate{}
	var order []unit
	for _, release := range found {
		key := unit{release.MediaID, release.UnitID, release.VersionID}
		if _, seen := candidates[key]; !seen {
			order = append(order, key)
		}
		candidates[key] = append(candidates[key], core.DelayCandidate{Decision: release.Decision, PublishedAt: release.Release.PublishedAt})
	}

	now := r.now()
	var sightings []core.ReleaseSighting
	for _, key := range order {
		if known[key.mediaID].profileOf(key.versionID).DelayHours > 0 {
			sightings = append(sightings, core.ReleaseSighting{
				MediaID: key.mediaID, UnitID: key.unitID, VersionID: key.versionID, SeenAt: core.FirstSeen(candidates[key], now),
			})
		}
	}
	firstSeen := map[unit]time.Time{}
	if len(sightings) > 0 {
		recorded, err := r.memory.SightReleases(ctx, sightings)
		if err != nil {
			return nil, fmt.Errorf("delays: %w", err)
		}
		for _, sighting := range recorded {
			firstSeen[unit{sighting.MediaID, sighting.UnitID, sighting.VersionID}] = sighting.SeenAt
		}
	}

	kept := found[:0]
	for _, release := range found {
		key := unit{release.MediaID, release.UnitID, release.VersionID}
		if until := known[release.MediaID].profileOf(release.VersionID).DelayUntil(candidates[key], firstSeen[key], now); !until.IsZero() {
			continue
		}
		kept = append(kept, release)
	}

	return kept, nil
}

// feedMedia is a media of the library as a feed is read against it.
type feedMedia struct {
	media    core.Media
	versions []feedVersion
	blocked  []core.BlockedRelease
	pauses   []core.UpgradePause
	grabs    []core.Grab
	// homonyms tells a film another film goes by the title of; it is read
	// only for a release that gives no year.
	homonyms *bool
}

// feedVersion is a version of a media something can be taken for: it follows
// a profile.
type feedVersion struct {
	version core.Version
	profile core.QualityProfile
	busy    []int64
	tried   []core.ReleaseIdentity
}

// profileOf returns the profile a version of the media follows.
func (m *feedMedia) profileOf(versionID int64) core.QualityProfile {
	for _, version := range m.versions {
		if version.version.ID == versionID {
			return version.profile
		}
	}

	return core.QualityProfile{}
}

// feedMedia reads a media for a feed, once per reading. Nothing is taken for
// a media that is not monitored, nor for a version that follows no profile.
func (r *Releases) feedMedia(ctx context.Context, known map[int64]*feedMedia, mediaID int64) (*feedMedia, error) {
	if entry, read := known[mediaID]; read {
		return entry, nil
	}
	entry := &feedMedia{}
	known[mediaID] = entry

	media, err := r.media.Media(ctx, mediaID)
	if errors.Is(err, core.ErrMediaNotFound) {
		return entry, nil
	}
	if err != nil {
		return nil, err
	}
	if !media.Monitored {
		return entry, nil
	}
	var versions []feedVersion
	for _, version := range media.Versions {
		if version.EffectiveQualityProfileID == 0 {
			continue
		}
		profile, err := r.profiles.QualityProfile(ctx, version.EffectiveQualityProfileID)
		if errors.Is(err, core.ErrQualityProfileNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		versions = append(versions, feedVersion{version: version, profile: profile})
	}
	if len(versions) == 0 {
		return entry, nil
	}
	if entry.blocked, err = r.memory.BlockedIdentities(ctx, mediaID); err != nil {
		return nil, err
	}
	if entry.pauses, err = r.memory.UpgradePauses(ctx, mediaID); err != nil {
		return nil, err
	}
	grabs, err := r.library.Grabs(ctx, mediaID, 0, false, maxTracked)
	if err != nil {
		return nil, err
	}
	for i := range versions {
		versions[i].busy = searchBusyUnitsOf(media, grabs, versions[i].version.ID, r.now())
		versions[i].tried = core.TriedReleases(grabs, versions[i].version.ID)
	}
	entry.media, entry.versions, entry.grabs = media, versions, grabs

	return entry, nil
}

// weigh decides, for each version of the media, whether a release of a feed
// is worth taking, and returns it once for each version that accepts it.
func (m *feedMedia) weigh(release core.Release, indexer string, info core.ReleaseInfo, formats []core.CustomFormat, now time.Time) []FoundRelease {
	if len(m.versions) == 0 {
		return nil
	}
	// A release of several episodes is for each of them: it is not taken
	// while one of them downloads, nor when none is monitored.
	units := m.media.UnitsFor(info)
	if len(units) == 0 || !slices.ContainsFunc(units, func(unit core.Unit) bool { return unit.Monitored }) {
		return nil
	}
	unit := units[0]
	wanted, err := wantedOf(m.media, unit.ID)
	if err != nil {
		return nil
	}
	wanted.Homonyms = m.homonyms != nil && *m.homonyms

	var found []FoundRelease
	for _, version := range m.versions {
		if slices.ContainsFunc(units, func(unit core.Unit) bool { return m.media.Busy(unit, version.busy) }) {
			continue
		}
		target := core.Target{
			Profile: version.profile, Formats: formats, OriginalLanguage: m.media.OriginalLanguage, Wanted: &wanted, Blocked: m.blocked,
			Held: heldFor(m.media, unit.ID, version.version.ID), HeldEpisodes: heldEpisodesFor(m.media, unit.ID, version.version.ID),
			MissingEpisodes: missingEpisodesFor(m.media, m.grabs, unit.ID, version.version.ID, now),
			Pause:           core.ActivePause(m.pauses, version.profile.Rules, m.media.ID, unit.ID, version.version.ID, now),
			Minutes:         contentMinutes(m.media, info), PackEpisodes: packEpisodes(m.media, info),
			Tried: version.tried,
		}
		decision := core.Decide(target, info)
		if !decision.Accepted {
			continue
		}
		found = append(found, FoundRelease{
			ID: rand.Text(), MediaID: m.media.ID, MediaKind: m.media.Kind, UnitID: unit.ID, VersionID: version.version.ID,
			Release: release, Indexer: indexer, Info: info, Decision: decision, Weighed: target,
		})
	}

	return found
}
