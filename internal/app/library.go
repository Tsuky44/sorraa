// Package app holds the use cases of the service. It orchestrates the pure
// domain (core) and the outside world, which it reaches only through the
// ports declared here.
package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Page sizes of a library listing: of media in full, and of the items of
// the listing (ADR 0044).
const (
	DefaultPageSize     = 50
	MaxPageSize         = 200
	DefaultItemPageSize = 100
	MaxItemPageSize     = 500
)

// MaxSearchQueryLength is the longest title search accepted, in characters.
const MaxSearchQueryLength = 200

// MetadataProvider is the port to a source of film and series metadata.
type MetadataProvider interface {
	// Title returns what the source knows about a film or a series, a series
	// with its seasons and episodes. It returns core.ErrTitleNotFound for an
	// id the source does not know.
	Title(ctx context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error)
	// Search returns the titles of one kind matching query, best match
	// first, without their seasons: a bounded list, one page of the source.
	Search(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error)
	// Resolve returns the number the source gives a title named by one of
	// the numbers of another source. It returns core.ErrTitleNotFound when
	// the source has no such title.
	Resolve(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error)
	// Lookup returns what the source knows about a title named by one of
	// its numbers, without the seasons of a series.
	Lookup(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error)
}

// MediaStore is the port to the persisted library.
type MediaStore interface {
	// CreateMedia stores a media with its units and versions and returns it
	// with its identifiers. It returns core.ErrMediaExists for a title that
	// is already in the library.
	CreateMedia(ctx context.Context, media core.Media) (core.Media, error)
	// Media returns one media with its units and versions, or
	// core.ErrMediaNotFound.
	Media(ctx context.Context, id int64) (core.Media, error)
	// ListMedia returns up to limit media whose id is above afterID, by id.
	// An empty kind lists every kind.
	ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error)
	// MediaSummaries returns a summary of every media, by id, its units
	// counted as out when released on the day of now or before; what
	// depends on the quality profiles is left out (ADR 0040).
	MediaSummaries(ctx context.Context, now time.Time) ([]core.MediaSummary, error)
	// LibraryRevision returns a number that moves with every change of what
	// MediaSummaries reads, the quality profiles included (ADR 0044).
	LibraryRevision(ctx context.Context) (int64, error)
	// MediaSummariesSince returns the media changed since a revision and the
	// summaries of those still in the library, or All when the quality
	// profiles changed (ADR 0049).
	MediaSummariesSince(ctx context.Context, now time.Time, revision int64) (core.LibraryChanges, error)
	// MediaIDByRef returns 0 for a title the library does not have.
	MediaIDByRef(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error)
}

// MonitoringStore is the port to what the library is asked to watch.
type MonitoringStore interface {
	// SetMediaMonitored returns core.ErrMediaNotFound for an unknown media.
	SetMediaMonitored(ctx context.Context, mediaID int64, monitored bool) error
	// SetUnitsMonitored changes all the given units of a media, or none.
	SetUnitsMonitored(ctx context.Context, mediaID int64, unitIDs []int64, monitored bool) error
}

// VersionStore is the port to what the versions of a media are given.
type VersionStore interface {
	// SetVersionQualityProfile gives a version a profile of its own, or
	// none with profileID 0. It returns core.ErrQualityProfileNotFound for
	// a profile that does not exist.
	SetVersionQualityProfile(ctx context.Context, mediaID, versionID, profileID int64) error
	// SetVersionRootFolder keeps a version in a root folder. It returns
	// core.ErrRootFolderNotFound for a root folder that does not exist.
	SetVersionRootFolder(ctx context.Context, mediaID, versionID, rootFolderID int64) error
}

// NumberingStore is the port to the titles and the episode order releases
// are recognised by (EF-05).
type NumberingStore interface {
	// AddAlias returns core.ErrMediaNotFound for an unknown media.
	AddAlias(ctx context.Context, mediaID int64, title string) error
	// RemoveAlias removes an alias added by hand and reports whether the
	// media had it.
	RemoveAlias(ctx context.Context, mediaID int64, title string) (bool, error)
	// SetEpisodeOrder chooses an episode group, or the aired order with an
	// empty id. It returns core.ErrInvalid for a group the media does not
	// have.
	SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) error
}

// LibraryStore is everything the library use cases persist.
type LibraryStore interface {
	MediaStore
	MonitoringStore
	VersionStore
	NumberingStore
}

// ProfileLister is the port to the quality profiles a media may use.
type ProfileLister interface {
	QualityProfiles(ctx context.Context) ([]core.QualityProfile, error)
}

// mediaView completes media read from the store with what is derived and
// never stored: the status of their units at the time of the call, and the
// quality profile that applies to each version.
type mediaView struct {
	profiles ProfileLister
	now      func() time.Time
}

// complete completes every media of items, in place.
func (v mediaView) complete(ctx context.Context, items []core.Media) error {
	profiles, err := v.profiles.QualityProfiles(ctx)
	if err != nil {
		return fmt.Errorf("quality profiles: %w", err)
	}
	now := v.now()
	for i := range items {
		items[i] = items[i].Evaluate(now).WithProfiles(profiles)
	}

	return nil
}

// one completes a single media.
func (v mediaView) one(ctx context.Context, media core.Media) (core.Media, error) {
	items := []core.Media{media}
	if err := v.complete(ctx, items); err != nil {
		return core.Media{}, err
	}

	return items[0], nil
}

// RootFolderChooser is the port to where a new media is kept.
type RootFolderChooser interface {
	// Choose returns the root folder asked for, the default of the kind
	// when requested is 0, or 0 when the kind has no default. It returns
	// core.ErrRootFolderNotFound for a requested folder that is not declared.
	Choose(ctx context.Context, kind core.MediaKind, requested int64) (int64, error)
}

// Library is the use cases around the library's content.
type Library struct {
	metadata MetadataProvider
	store    LibraryStore
	folders  RootFolderChooser
	view     mediaView
	now      func() time.Time
	cache    summaryCache
}

// summaryCache keeps the summaries of the library, profiles applied, for
// one revision of the library and one day (ADR 0044). Its lock is held
// while they are read, so that the requests arriving meanwhile wait for
// that read instead of making their own. After a change, only the media
// changed are read again, weighed against the profiles kept with the
// summaries (ADR 0049): a change of the profiles has every media read
// again.
type summaryCache struct {
	mu        sync.Mutex
	filled    bool
	revision  int64
	day       string
	profiles  []core.QualityProfile
	summaries []core.MediaSummary
}

// NewLibrary wires the library use cases to their ports. now is the clock.
func NewLibrary(
	metadata MetadataProvider, store LibraryStore, folders RootFolderChooser, profiles ProfileLister, now func() time.Time,
) *Library {
	return &Library{metadata: metadata, store: store, folders: folders, view: mediaView{profiles: profiles, now: now}, now: now}
}

// AddMedia adds the film or series with the given TMDb id to the library,
// under the root folder asked for or, when rootFolderID is 0, under the
// default one of its kind.
func (l *Library) AddMedia(ctx context.Context, kind core.MediaKind, tmdbID, rootFolderID int64) (core.Media, error) {
	return l.AddMediaWithProfile(ctx, kind, tmdbID, rootFolderID, 0)
}

// AddMediaWithProfile is AddMedia that also gives the new media the quality
// profile asked for, when qualityProfileID is not 0, instead of the default
// of its kind. An unknown profile is refused before anything is added.
func (l *Library) AddMediaWithProfile(
	ctx context.Context, kind core.MediaKind, tmdbID, rootFolderID, qualityProfileID int64,
) (core.Media, error) {
	if !kind.Valid() {
		return core.Media{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	if tmdbID <= 0 {
		return core.Media{}, fmt.Errorf("%w: TMDb id must be positive, got %d", core.ErrInvalid, tmdbID)
	}
	// A wrong folder is refused before the metadata source is asked anything.
	rootFolderID, err := l.folders.Choose(ctx, kind, rootFolderID)
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}
	if qualityProfileID != 0 {
		profiles, err := l.view.profiles.QualityProfiles(ctx)
		if err != nil {
			return core.Media{}, fmt.Errorf("add %s %d: quality profiles: %w", kind, tmdbID, err)
		}
		if !slices.ContainsFunc(profiles, func(p core.QualityProfile) bool { return p.ID == qualityProfileID }) {
			return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, core.ErrQualityProfileNotFound)
		}
	}
	// The metadata lookup is network I/O: it runs before, never inside, the
	// write transaction.
	meta, err := l.metadata.Title(ctx, kind, tmdbID)
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}
	media, err := core.NewMedia(meta, l.now())
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}
	for i := range media.Versions {
		media.Versions[i].RootFolderID = rootFolderID
		media.Versions[i].QualityProfileID = qualityProfileID
	}
	created, err := l.store.CreateMedia(ctx, media)
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}

	return l.view.one(ctx, created)
}

// ResolveTMDB returns the TMDb number of the title a reference names. A
// title the library holds is answered from the library; the metadata source
// is asked otherwise, and core.ErrTitleNotFound is returned for a title it
// does not know.
func (l *Library) ResolveTMDB(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	ref, err := ref.Normalize(kind)
	if err != nil {
		return 0, err
	}
	if ref.TMDBID != 0 {
		return ref.TMDBID, nil
	}
	if id, err := l.store.MediaIDByRef(ctx, kind, ref); err != nil {
		return 0, fmt.Errorf("resolve %s: %w", kind, err)
	} else if id != 0 {
		media, err := l.store.Media(ctx, id)
		if err != nil {
			return 0, fmt.Errorf("resolve %s: %w", kind, err)
		}

		return media.TMDBID, nil
	}
	tmdbID, err := l.metadata.Resolve(ctx, kind, ref)
	if err != nil {
		return 0, fmt.Errorf("resolve %s: %w", kind, err)
	}

	return tmdbID, nil
}

// HeldMedia returns, for each of the titles the library already has, the
// media it is, by TMDb number: what a search for titles to add shows as
// already there.
func (l *Library) HeldMedia(ctx context.Context, titles []core.TitleMetadata) (map[int64]int64, error) {
	held := map[int64]int64{}
	for _, title := range titles {
		id, err := l.store.MediaIDByRef(ctx, title.Kind, core.TitleRef{TMDBID: title.TMDBID})
		if err != nil {
			return nil, fmt.Errorf("media of %s %d: %w", title.Kind, title.TMDBID, err)
		}
		if id != 0 {
			held[title.TMDBID] = id
		}
	}

	return held, nil
}

// LookupTitle returns the title a reference names as the metadata source
// describes it, with its TVDB and IMDb numbers when the source has them.
func (l *Library) LookupTitle(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error) {
	ref, err := ref.Normalize(kind)
	if err != nil {
		return core.TitleMetadata{}, err
	}
	meta, err := l.metadata.Lookup(ctx, kind, ref)
	if err != nil {
		return core.TitleMetadata{}, fmt.Errorf("look up %s title: %w", kind, err)
	}

	return meta, nil
}

// SearchTitles looks for films or series by title in the metadata source.
func (l *Library) SearchTitles(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error) {
	query = strings.TrimSpace(query)
	if !kind.Valid() {
		return nil, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	if length := utf8.RuneCountInString(query); length == 0 || length > MaxSearchQueryLength {
		return nil, fmt.Errorf("%w: query must be 1 to %d characters long", core.ErrInvalid, MaxSearchQueryLength)
	}
	titles, err := l.metadata.Search(ctx, kind, query)
	if err != nil {
		return nil, fmt.Errorf("search %s titles: %w", kind, err)
	}

	return titles, nil
}

// Media returns one media of the library.
func (l *Library) Media(ctx context.Context, id int64) (core.Media, error) {
	media, err := l.store.Media(ctx, id)
	if err != nil {
		return core.Media{}, fmt.Errorf("media %d: %w", id, err)
	}

	return l.view.one(ctx, media)
}

// SetVersionQualityProfile gives a version of a media a quality profile of
// its own or, with profileID 0, lets it follow the default of its kind.
func (l *Library) SetVersionQualityProfile(ctx context.Context, mediaID, versionID, profileID int64) (core.Media, error) {
	media, err := l.store.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("profile of version %d: media %d: %w", versionID, mediaID, err)
	}
	if !media.HasVersion(versionID) {
		return core.Media{}, fmt.Errorf("%w: version %d of media %d", core.ErrVersionNotFound, versionID, mediaID)
	}
	if err := l.store.SetVersionQualityProfile(ctx, mediaID, versionID, profileID); err != nil {
		return core.Media{}, fmt.Errorf("profile of version %d: %w", versionID, err)
	}

	return l.Media(ctx, mediaID)
}

// maxAliasLength bounds a title added by hand.
const maxAliasLength = 200

// AddAlias adds a title a media goes by, so that releases under it are
// recognised.
func (l *Library) AddAlias(ctx context.Context, mediaID int64, title string) (core.Media, error) {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || len(title) > maxAliasLength {
		return core.Media{}, fmt.Errorf("%w: a title of 1 to %d characters", core.ErrInvalid, maxAliasLength)
	}
	if err := l.store.AddAlias(ctx, mediaID, title); err != nil {
		return core.Media{}, fmt.Errorf("add alias to media %d: %w", mediaID, err)
	}

	return l.Media(ctx, mediaID)
}

// RemoveAlias removes a title added by hand. A title the media does not
// have by hand is core.ErrInvalid: those of the metadata source follow it.
func (l *Library) RemoveAlias(ctx context.Context, mediaID int64, title string) (core.Media, error) {
	removed, err := l.store.RemoveAlias(ctx, mediaID, strings.Join(strings.Fields(title), " "))
	if err != nil {
		return core.Media{}, fmt.Errorf("remove alias of media %d: %w", mediaID, err)
	}
	if !removed {
		return core.Media{}, fmt.Errorf("%w: media %d has no title %q added by hand", core.ErrInvalid, mediaID, title)
	}

	return l.Media(ctx, mediaID)
}

// SetEpisodeOrder chooses the order releases number the episodes of a
// series in: one of its episode groups, or the aired order with an empty id.
func (l *Library) SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) (core.Media, error) {
	if err := l.store.SetEpisodeOrder(ctx, mediaID, groupID); err != nil {
		return core.Media{}, fmt.Errorf("episode order of media %d: %w", mediaID, err)
	}

	return l.Media(ctx, mediaID)
}

// SetMediaMonitored changes whether a media is monitored. Its units keep
// their own monitoring: the media is the switch above them.
func (l *Library) SetMediaMonitored(ctx context.Context, id int64, monitored bool) (core.Media, error) {
	if err := l.store.SetMediaMonitored(ctx, id, monitored); err != nil {
		return core.Media{}, fmt.Errorf("monitor media %d: %w", id, err)
	}

	return l.Media(ctx, id)
}

// SetUnitMonitored changes whether a unit of a media is monitored; a season
// carries its episodes with it.
func (l *Library) SetUnitMonitored(ctx context.Context, mediaID, unitID int64, monitored bool) (core.Media, error) {
	media, err := l.store.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("monitor unit %d: media %d: %w", unitID, mediaID, err)
	}
	scope, err := media.MonitoringScope(unitID)
	if err != nil {
		return core.Media{}, fmt.Errorf("monitor unit %d: %w", unitID, err)
	}
	if err := l.store.SetUnitsMonitored(ctx, mediaID, scope, monitored); err != nil {
		return core.Media{}, fmt.Errorf("monitor unit %d: %w", unitID, err)
	}

	return l.Media(ctx, mediaID)
}

// MediaPage is one page of a library listing.
type MediaPage struct {
	Items []core.Media
	// NextAfterID is the cursor of the following page, or 0 on the last one.
	NextAfterID int64
}

// ListMedia returns the page of the library that follows afterID, of one
// kind or, with an empty kind, of every kind, and holding only the titles that
// contain search when it is not empty. A limit of 0 means the default page
// size.
func (l *Library) ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) (MediaPage, error) {
	if kind != "" && !kind.Valid() {
		return MediaPage{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	switch {
	case limit == 0:
		limit = DefaultPageSize
	case limit < 0 || limit > MaxPageSize:
		return MediaPage{}, fmt.Errorf("%w: limit must be between 1 and %d, got %d", core.ErrInvalid, MaxPageSize, limit)
	}
	if afterID < 0 {
		return MediaPage{}, fmt.Errorf("%w: cursor", core.ErrInvalid)
	}

	// One row more than asked tells whether another page follows.
	items, err := l.store.ListMedia(ctx, kind, search, afterID, limit+1)
	if err != nil {
		return MediaPage{}, fmt.Errorf("list media: %w", err)
	}
	if err := l.view.complete(ctx, items); err != nil {
		return MediaPage{}, fmt.Errorf("list media: %w", err)
	}
	page := MediaPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextAfterID = page.Items[limit-1].ID
	}

	return page, nil
}

// LibraryQuery asks for one page of the library: the media the criteria
// keep, in the order of the sort, after the media AfterID (0 for the first
// page). A Limit of 0 means the default page size.
type LibraryQuery struct {
	Criteria core.LibraryCriteria
	Sort     core.LibrarySort
	AfterID  int64
	Limit    int
}

// LibraryPage is one page of the library with the summary of each media.
type LibraryPage struct {
	Items     []core.Media
	Summaries []core.MediaSummary
	// NextAfterID is the cursor of the following page, or 0 on the last one.
	NextAfterID int64
	// Total counts the media the criteria keep, over every page.
	Total int
}

// ItemPage is one page of the listing of the library (ADR 0044): the
// summary of each media, without its units and files.
type ItemPage struct {
	Items []core.MediaSummary
	// NextAfterID is the cursor of the following page, or 0 on the last one.
	NextAfterID int64
	// Total counts the media the criteria keep, over every page.
	Total int
}

// Browse returns a page of the library (ADR 0040): every media is
// summarised, kept by the criteria and sorted, and only the media of the
// page are read in full. A cursor naming a media gone from the library is
// core.ErrInvalid, unless the page follows the order of addition.
func (l *Library) Browse(ctx context.Context, query LibraryQuery) (LibraryPage, error) {
	picked, err := l.pick(ctx, query, DefaultPageSize, MaxPageSize)
	if err != nil {
		return LibraryPage{}, err
	}

	page := LibraryPage{
		Items: make([]core.Media, 0, len(picked.Items)), Summaries: make([]core.MediaSummary, 0, len(picked.Items)),
		NextAfterID: picked.NextAfterID, Total: picked.Total,
	}
	for _, summary := range picked.Items {
		media, err := l.store.Media(ctx, summary.MediaID)
		if errors.Is(err, core.ErrMediaNotFound) {
			// Removed since it was summarised: it is simply not shown.
			continue
		}
		if err != nil {
			return LibraryPage{}, fmt.Errorf("browse library: %w", err)
		}
		page.Items = append(page.Items, media)
		page.Summaries = append(page.Summaries, summary)
	}
	if err := l.view.complete(ctx, page.Items); err != nil {
		return LibraryPage{}, fmt.Errorf("browse library: %w", err)
	}

	return page, nil
}

// Items returns a page of the listing of the library (ADR 0044): what
// Browse returns, the summaries only, read from memory while the library
// does not change.
func (l *Library) Items(ctx context.Context, query LibraryQuery) (ItemPage, error) {
	return l.pick(ctx, query, DefaultItemPageSize, MaxItemPageSize)
}

// pick returns the summaries of the page a query asks for: every summary
// kept by the criteria, sorted, cut after the cursor.
func (l *Library) pick(ctx context.Context, query LibraryQuery, defaultLimit, maxLimit int) (ItemPage, error) {
	limit, err := pageLimit(query.Limit, defaultLimit, maxLimit)
	if err != nil {
		return ItemPage{}, err
	}
	if err := query.Criteria.Validate(); err != nil {
		return ItemPage{}, err
	}
	if err := query.Sort.Validate(); err != nil {
		return ItemPage{}, err
	}
	if query.AfterID < 0 {
		return ItemPage{}, fmt.Errorf("%w: cursor", core.ErrInvalid)
	}

	now := l.now()
	all, err := l.summaries(ctx, now)
	if err != nil {
		return ItemPage{}, fmt.Errorf("library summaries: %w", err)
	}
	criteria := query.Criteria.At(now)
	kept := make([]core.MediaSummary, 0, len(all))
	var anchor *core.MediaSummary
	for i := range all {
		if all[i].MediaID == query.AfterID {
			found := all[i]
			anchor = &found
		}
		if criteria.Keep(all[i]) {
			kept = append(kept, all[i])
		}
	}
	kept = query.Sort.Sorted(kept)

	start := 0
	if query.AfterID != 0 {
		if anchor == nil {
			if query.Sort.Field != "" {
				return ItemPage{}, fmt.Errorf("%w: the cursor names a media no longer in the library", core.ErrInvalid)
			}
			// In the order of addition a missing media still has its place.
			anchor = &core.MediaSummary{MediaID: query.AfterID}
		}
		start = query.Sort.After(kept, *anchor)
	}
	end := min(start+limit, len(kept))

	page := ItemPage{Items: kept[start:end], Total: len(kept)}
	if end < len(kept) {
		page.NextAfterID = kept[end-1].MediaID
	}

	return page, nil
}

// summaries returns the summary of every media, by id, profiles applied
// (ADR 0044). They are read again only when the library moved or the day
// changed since the last read; the slice is shared, never to be changed.
func (l *Library) summaries(ctx context.Context, now time.Time) ([]core.MediaSummary, error) {
	// The revision is read before the summaries: a change made in between
	// is then in summaries kept under an older revision, read again at the
	// next request, never the other way round.
	revision, err := l.store.LibraryRevision(ctx)
	if err != nil {
		return nil, fmt.Errorf("library revision: %w", err)
	}
	day := now.UTC().Format(time.DateOnly)

	cache := &l.cache
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.filled && cache.revision == revision && cache.day == day {
		return cache.summaries, nil
	}
	if cache.filled && cache.day == day {
		changes, err := l.store.MediaSummariesSince(ctx, now, cache.revision)
		if err != nil {
			return nil, err
		}
		if !changes.All {
			for i := range changes.Summaries {
				changes.Summaries[i] = changes.Summaries[i].WithProfiles(cache.profiles)
			}
			// The changes read may go past revision: they are read again at
			// the next request, which gives the same summaries.
			cache.revision, cache.summaries = revision, changes.Merged(cache.summaries)

			return cache.summaries, nil
		}
	}

	profiles, err := l.view.profiles.QualityProfiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("quality profiles: %w", err)
	}
	all, err := l.store.MediaSummaries(ctx, now)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i] = all[i].WithProfiles(profiles)
	}
	cache.filled, cache.revision, cache.day, cache.profiles, cache.summaries = true, revision, day, profiles, all

	return all, nil
}

// Warm reads the summaries of the library ahead of the first listing
// (ADR 0049), so that the first page asked for is read from memory.
func (l *Library) Warm(ctx context.Context) error {
	if _, err := l.summaries(ctx, l.now()); err != nil {
		return fmt.Errorf("warm library summaries: %w", err)
	}

	return nil
}

// pageLimit reads the size asked for a page of the library, 0 for the
// default.
func pageLimit(limit, defaultLimit, maxLimit int) (int, error) {
	switch {
	case limit == 0:
		return defaultLimit, nil
	case limit < 0 || limit > maxLimit:
		return 0, fmt.Errorf("%w: limit must be between 1 and %d, got %d", core.ErrInvalid, maxLimit, limit)
	}

	return limit, nil
}

// SetVersionRootFolder keeps a version of a media in a root folder: what
// is imported for it from now on goes there. Files it already holds stay
// where they are.
func (l *Library) SetVersionRootFolder(ctx context.Context, mediaID, versionID, rootFolderID int64) (core.Media, error) {
	media, err := l.store.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("root folder of version %d: media %d: %w", versionID, mediaID, err)
	}
	if !media.HasVersion(versionID) {
		return core.Media{}, fmt.Errorf("%w: version %d of media %d", core.ErrVersionNotFound, versionID, mediaID)
	}
	if err := l.store.SetVersionRootFolder(ctx, mediaID, versionID, rootFolderID); err != nil {
		return core.Media{}, fmt.Errorf("root folder of version %d: %w", versionID, err)
	}

	return l.Media(ctx, mediaID)
}
