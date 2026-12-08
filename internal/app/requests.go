package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Limits on what a request carries.
const (
	maxRequesterNameLength = 100
	maxRequesterRefLength  = 200
)

// RequestStore is the port to the persisted requests, and to what a request
// changes in the library.
type RequestStore interface {
	MonitoringStore
	CreateRequest(ctx context.Context, request core.Request) (core.Request, error)
	// Request returns core.ErrRequestNotFound for an unknown request.
	Request(ctx context.Context, id int64) (core.Request, error)
	// ListRequests returns up to limit requests whose id is above afterID,
	// by id; a zero filter field keeps every request.
	ListRequests(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) ([]core.Request, error)
	DeleteRequest(ctx context.Context, id int64) error
	// RemoveRequestSeasons takes seasons out of a request, which goes with
	// its last one.
	RemoveRequestSeasons(ctx context.Context, id int64, seasons []int) error
	// MediaIDByTMDB returns 0 for a title the library does not have.
	MediaIDByTMDB(ctx context.Context, kind core.MediaKind, tmdbID int64) (int64, error)
	// MediaIDByRef is MediaIDByTMDB for a title named by any of its numbers.
	MediaIDByRef(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error)
	// SetRequestDigest records the digest of the state a request is known
	// in.
	SetRequestDigest(ctx context.Context, id int64, digest string) error
	// RecordRequestChange records a change of state in the history and the
	// digest the request is now known by, together.
	RecordRequestChange(ctx context.Context, id int64, digest string, event core.Event) error
	// Grabs is the port of GrabStore that tells what is being downloaded.
	Grabs(ctx context.Context, mediaID, beforeID int64, activeOnly bool, limit int) ([]core.Grab, error)
	// UnitSearches returns what the active search remembers of the units of
	// a media.
	UnitSearches(ctx context.Context, mediaID int64) (map[int64]core.UnitSearch, error)
}

// RequestLibrary is the port to the library a request is served from.
type RequestLibrary interface {
	// AddMediaWithProfile adds a title under a root folder and with a
	// quality profile; 0 for the default of its kind.
	AddMediaWithProfile(ctx context.Context, kind core.MediaKind, tmdbID, rootFolderID, qualityProfileID int64) (core.Media, error)
	Media(ctx context.Context, id int64) (core.Media, error)
	// ResolveTMDB returns the TMDb number of the title a reference names.
	ResolveTMDB(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error)
	// SetEpisodeOrder chooses an episode group of a series, or the aired
	// order with an empty id; core.ErrInvalid for a group it does not have.
	SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) (core.Media, error)
}

// SearchQueue is the port to the automatic search of a media.
type SearchQueue interface {
	QueueSeasonsSearch(ctx context.Context, mediaID int64, seasons []int) error
}

// NewRequest is what someone asks for.
type NewRequest struct {
	Kind core.MediaKind
	// TMDBID, TVDBID and IMDBID name the title; exactly one is set.
	TMDBID int64
	TVDBID int64
	IMDBID string
	// RootFolderID and QualityProfileID say where and how a title the
	// request adds is kept; 0 for the defaults of its kind. A title the
	// library already holds keeps what it has.
	RootFolderID     int64
	QualityProfileID int64
	// Seasons are the seasons of a series asked for; none means all of
	// them, specials left out. A film takes none. They are numbered in the
	// order the series follows: EpisodeGroupID when set, else its own.
	Seasons []int
	// EpisodeGroupID is the order the asker numbers the seasons in, and the
	// one the series follows from then on (ADR 0070): an episode group of
	// the series, or "" for the aired order. nil keeps the order the series
	// has.
	EpisodeGroupID *string
	// RequesterName is how the requester is shown; RequesterRef is what
	// the calling application knows them by, and may be empty.
	RequesterName string
	RequesterRef  string
}

// RequestView is a request with how far it is served at the time of the
// call.
type RequestView struct {
	core.Request
	Progress core.Progress
	// Download sums up the downloads under way for the request; nil when
	// none is.
	Download *core.DownloadSummary
	// Waiting says why the request is not being downloaded, when searches
	// found no release for it; nil otherwise.
	Waiting *RequestWaiting
}

// RequestWaiting is why a request waits: searches found no release the
// profile accepts, and the next one is planned.
type RequestWaiting struct {
	Reason        string
	Attempts      int
	LastAttemptAt time.Time
	NextAttemptAt time.Time
}

// RequestPage is one page of requests.
type RequestPage struct {
	Items []RequestView
	// NextAfterID is the cursor of the following page, or 0 on the last one.
	NextAfterID int64
}

// Requests is the use cases around what people ask for (EA-06, ADR 0017).
type Requests struct {
	store   RequestStore
	library RequestLibrary
	search  SearchQueue
	now     func() time.Time
	logger  *slog.Logger
}

// NewRequests wires the request use cases to their ports.
func NewRequests(store RequestStore, library RequestLibrary, search SearchQueue, now func() time.Time, logger *slog.Logger) *Requests {
	return &Requests{store: store, library: library, search: search, now: now, logger: logger}
}

// Create records a request, after doing what it asks of the library: the
// title is added when the library lacks it, the seasons asked for are
// monitored, and a search is queued. Asking again for what the same
// requester already asked is not an error: it returns the existing request
// and false.
func (r *Requests) Create(ctx context.Context, in NewRequest) (RequestView, bool, error) {
	in, err := cleanRequest(in)
	if err != nil {
		return RequestView{}, false, err
	}
	if in.TMDBID, err = r.library.ResolveTMDB(ctx, in.Kind, core.TitleRef{TMDBID: in.TMDBID, TVDBID: in.TVDBID, IMDBID: in.IMDBID}); err != nil {
		return RequestView{}, false, fmt.Errorf("request %s: %w", in.Kind, err)
	}

	media, added, err := r.mediaFor(ctx, in)
	if err != nil {
		return RequestView{}, false, err
	}
	if media, err = r.followOrder(ctx, media, in.EpisodeGroupID); err != nil {
		return RequestView{}, false, fmt.Errorf("request %s %d: %w", in.Kind, in.TMDBID, err)
	}
	seasons, err := seasonsAsked(media, in.Seasons)
	if err != nil {
		return RequestView{}, false, fmt.Errorf("request %s %d: %w", in.Kind, in.TMDBID, err)
	}

	existing, err := r.store.ListRequests(ctx, core.RequestFilter{Kind: in.Kind, TMDBID: in.TMDBID}, 0, MaxPageSize)
	if err != nil {
		return RequestView{}, false, fmt.Errorf("request %s %d: %w", in.Kind, in.TMDBID, err)
	}
	for _, request := range existing {
		if sameRequester(request, in) && coversSeasons(request.Seasons, seasons) {
			view, err := r.view(ctx, request)

			return view, false, err
		}
	}

	if err := r.monitor(ctx, media, seasons, added); err != nil {
		return RequestView{}, false, fmt.Errorf("request %s %d: %w", in.Kind, in.TMDBID, err)
	}
	request, err := r.store.CreateRequest(ctx, core.Request{
		MediaID: media.ID, Kind: in.Kind, TMDBID: in.TMDBID, Seasons: seasons,
		RequesterName: in.RequesterName, RequesterRef: in.RequesterRef, CreatedAt: r.now().UTC(),
	})
	if err != nil {
		return RequestView{}, false, fmt.Errorf("request %s %d: %w", in.Kind, in.TMDBID, err)
	}
	// The request stands whatever becomes of the search.
	if err := r.search.QueueSeasonsSearch(ctx, media.ID, seasons); err != nil {
		r.logger.WarnContext(ctx, "search not queued", "media_id", media.ID, "error", err)
	}

	view, err := r.view(ctx, request)
	if err != nil {
		return RequestView{}, true, err
	}
	// A companion that just asked knows how far the request is served.
	if err := r.store.SetRequestDigest(ctx, request.ID, view.Progress.Digest()); err != nil {
		r.logger.WarnContext(ctx, "request state not remembered", "request_id", request.ID, "error", err)
	}

	return view, true, nil
}

// followOrder makes a series follow the order a request numbers its seasons
// in (ADR 0070). The asker showed the seasons in that order: asking for
// season 2 of Blue Box split as streaming platforms split it is asking for
// its last 12 episodes, not for a season TMDb does not have. Files already
// held keep their names until the library is renamed (ADR 0069).
func (r *Requests) followOrder(ctx context.Context, media core.Media, groupID *string) (core.Media, error) {
	if groupID == nil || media.Kind != core.MediaKindSeries || *groupID == media.EpisodeGroupID {
		return media, nil
	}
	followed, err := r.library.SetEpisodeOrder(ctx, media.ID, *groupID)
	if err != nil {
		return core.Media{}, err
	}
	r.logger.InfoContext(ctx, "series follows the order of a request", "media_id", media.ID, "episode_group_id", *groupID)

	return followed, nil
}

// Request returns one request. It returns core.ErrRequestNotFound for an
// unknown one.
func (r *Requests) Request(ctx context.Context, id int64) (RequestView, error) {
	request, err := r.store.Request(ctx, id)
	if err != nil {
		return RequestView{}, fmt.Errorf("request %d: %w", id, err)
	}

	return r.view(ctx, request)
}

// List returns the page of requests that follows afterID. A limit of 0
// means the default page size.
func (r *Requests) List(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) (RequestPage, error) {
	if filter.Kind != "" && !filter.Kind.Valid() {
		return RequestPage{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, filter.Kind)
	}
	switch {
	case limit == 0:
		limit = DefaultPageSize
	case limit < 0 || limit > MaxPageSize:
		return RequestPage{}, fmt.Errorf("%w: limit must be between 1 and %d, got %d", core.ErrInvalid, MaxPageSize, limit)
	}
	if afterID < 0 || filter.TMDBID < 0 {
		return RequestPage{}, fmt.Errorf("%w: cursor or TMDb id", core.ErrInvalid)
	}

	// One more than asked tells whether another page follows.
	requests, err := r.store.ListRequests(ctx, filter, afterID, limit+1)
	if err != nil {
		return RequestPage{}, fmt.Errorf("list requests: %w", err)
	}
	var page RequestPage
	if len(requests) > limit {
		requests = requests[:limit]
		page.NextAfterID = requests[limit-1].ID
	}
	for _, request := range requests {
		view, err := r.view(ctx, request)
		if err != nil {
			return RequestPage{}, err
		}
		page.Items = append(page.Items, view)
	}

	return page, nil
}

// Cancel withdraws a request. The media stays in the library, monitored as
// it is. It returns core.ErrRequestNotFound for an unknown request.
func (r *Requests) Cancel(ctx context.Context, id int64) error {
	return r.Withdraw(ctx, id, Withdrawal{})
}

// Withdrawal says how much of a request is withdrawn and what becomes of
// the search for it.
type Withdrawal struct {
	// Seasons are the seasons of a series to withdraw; none withdraws the
	// whole request.
	Seasons []int
	// StopSearching stops the library from looking for what was withdrawn,
	// unless another request still asks for it. The media stays in the
	// library, and what it holds stays.
	StopSearching bool
}

// Withdraw withdraws a request, or some of its seasons, and with
// StopSearching the search for what nobody else asks for. It returns
// core.ErrRequestNotFound for an unknown request and core.ErrInvalid for a
// season the request does not hold.
func (r *Requests) Withdraw(ctx context.Context, id int64, w Withdrawal) error {
	request, err := r.store.Request(ctx, id)
	if err != nil {
		return fmt.Errorf("withdraw request %d: %w", id, err)
	}

	gone := request.Seasons
	if len(w.Seasons) > 0 {
		gone = slices.Compact(slices.Sorted(slices.Values(w.Seasons)))
		for _, season := range gone {
			if !slices.Contains(request.Seasons, season) {
				return fmt.Errorf("withdraw request %d: %w: season %d is not in the request", id, core.ErrInvalid, season)
			}
		}
	}

	if len(gone) == len(request.Seasons) {
		err = r.store.DeleteRequest(ctx, id)
	} else {
		err = r.store.RemoveRequestSeasons(ctx, id, gone)
	}
	if err != nil {
		return fmt.Errorf("withdraw request %d: %w", id, err)
	}
	if !w.StopSearching {
		return nil
	}
	if err := r.stopSearching(ctx, request, gone); err != nil {
		return fmt.Errorf("withdraw request %d: %w", id, err)
	}

	return nil
}

// stopSearching unmonitors the seasons (or the film) a withdrawn request
// asked for, except those another request still asks for.
func (r *Requests) stopSearching(ctx context.Context, request core.Request, gone []int) error {
	others, err := r.store.ListRequests(ctx, core.RequestFilter{Kind: request.Kind, TMDBID: request.TMDBID}, 0, MaxPageSize)
	if err != nil {
		return err
	}
	if request.Kind == core.MediaKindMovie && len(others) > 0 {
		return nil
	}
	wanted := map[int]bool{}
	for _, other := range others {
		for _, season := range other.Seasons {
			wanted[season] = true
		}
	}

	media, err := r.library.Media(ctx, request.MediaID)
	if err != nil {
		return err
	}
	var unwanted []int64
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindMovie {
			unwanted = append(unwanted, unit.ID)
		}
	}
	for _, season := range gone {
		if !wanted[season] {
			unwanted = append(unwanted, media.SeasonScope(season)...)
		}
	}
	if len(unwanted) == 0 {
		return nil
	}

	return r.store.SetUnitsMonitored(ctx, media.ID, unwanted, false)
}

// mediaFor returns the media a request is about, adding it to the library
// when it is not there, and whether it was added.
func (r *Requests) mediaFor(ctx context.Context, in NewRequest) (core.Media, bool, error) {
	id, err := r.store.MediaIDByTMDB(ctx, in.Kind, in.TMDBID)
	if err != nil {
		return core.Media{}, false, fmt.Errorf("request %s %d: %w", in.Kind, in.TMDBID, err)
	}
	if id != 0 {
		media, err := r.library.Media(ctx, id)

		return media, false, err
	}

	media, err := r.library.AddMediaWithProfile(ctx, in.Kind, in.TMDBID, in.RootFolderID, in.QualityProfileID)
	if errors.Is(err, core.ErrMediaExists) {
		// Added by someone else since the lookup.
		if id, lookupErr := r.store.MediaIDByTMDB(ctx, in.Kind, in.TMDBID); lookupErr == nil && id != 0 {
			media, err = r.library.Media(ctx, id)

			return media, false, err
		}
	}

	return media, true, err
}

// monitor makes the library watch what the request asks for. Seasons the
// request did not ask for are left as they are, except in a series that was
// just added for it: only the seasons asked for are wanted there.
func (r *Requests) monitor(ctx context.Context, media core.Media, seasons []int, added bool) error {
	if !media.Monitored {
		if err := r.store.SetMediaMonitored(ctx, media.ID, true); err != nil {
			return err
		}
	}

	var wanted, unwanted []int64
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindMovie {
			wanted = append(wanted, unit.ID)
		}
	}
	// The seasons are those of the order the series follows (ADR 0070).
	for _, season := range media.Seasons() {
		switch {
		case slices.Contains(seasons, season):
			wanted = append(wanted, media.SeasonScope(season)...)
		case added:
			unwanted = append(unwanted, media.SeasonScope(season)...)
		}
	}
	// A season of the aired order the group spreads is in no season of the
	// group: it is watched while one of its episodes is.
	for _, unit := range media.Units {
		if !media.SpreadSeason(unit) {
			continue
		}
		switch {
		case slices.ContainsFunc(media.Units, func(episode core.Unit) bool {
			return episode.Kind == core.UnitKindEpisode && episode.SeasonNumber == unit.SeasonNumber && slices.Contains(wanted, episode.ID)
		}):
			wanted = append(wanted, unit.ID)
		case added:
			unwanted = append(unwanted, unit.ID)
		}
	}
	if len(unwanted) > 0 {
		if err := r.store.SetUnitsMonitored(ctx, media.ID, unwanted, false); err != nil {
			return err
		}
	}
	if len(wanted) > 0 {
		if err := r.store.SetUnitsMonitored(ctx, media.ID, wanted, true); err != nil {
			return err
		}
	}

	return nil
}

// view completes a request with how far its media serves it.
func (r *Requests) view(ctx context.Context, request core.Request) (RequestView, error) {
	media, err := r.library.Media(ctx, request.MediaID)
	if err != nil {
		return RequestView{}, fmt.Errorf("request %d: %w", request.ID, err)
	}
	grabs, err := r.store.Grabs(ctx, request.MediaID, 0, false, maxTracked)
	if err != nil {
		return RequestView{}, fmt.Errorf("request %d: %w", request.ID, err)
	}
	progress, err := core.RequestProgress(request, media, busyUnitsOf(media, grabs, 0))
	if err != nil {
		return RequestView{}, fmt.Errorf("request %d: %w", request.ID, err)
	}

	view := RequestView{Request: request, Progress: progress}
	if download, ok := core.SummariseDownloads(media, requestSeasons(request), grabs); ok {
		view.Download = &download
	}
	if progress.State == core.RequestPending || progress.State == core.RequestPartial {
		view.Waiting, err = r.waiting(ctx, request, media)
		if err != nil {
			return RequestView{}, fmt.Errorf("request %d: %w", request.ID, err)
		}
	}

	return view, nil
}

// waiting tells why the units a request asks for are not being looked after:
// the searches made for them that found nothing. It is nil when none did.
func (r *Requests) waiting(ctx context.Context, request core.Request, media core.Media) (*RequestWaiting, error) {
	searches, err := r.store.UnitSearches(ctx, request.MediaID)
	if err != nil {
		return nil, err
	}
	var waiting *RequestWaiting
	for _, unit := range media.Units {
		if request.Kind == core.MediaKindSeries && !slices.Contains(request.Seasons, media.SeasonOf(unit)) {
			continue
		}
		search, ok := searches[unit.ID]
		if !ok || search.Attempts == 0 {
			continue
		}
		if waiting == nil {
			waiting = &RequestWaiting{Reason: core.ReleaseUnavailable, NextAttemptAt: search.NextAt}
		}
		waiting.Attempts = max(waiting.Attempts, search.Attempts)
		if search.LastAt.After(waiting.LastAttemptAt) {
			waiting.LastAttemptAt = search.LastAt
		}
		if search.NextAt.Before(waiting.NextAttemptAt) {
			waiting.NextAttemptAt = search.NextAt
		}
	}

	return waiting, nil
}

// requestSeasons are the seasons whose downloads serve a request: those it
// asked for, or none in particular for a film.
func requestSeasons(request core.Request) []int {
	if request.Kind == core.MediaKindMovie {
		return nil
	}

	return request.Seasons
}

func cleanRequest(in NewRequest) (NewRequest, error) {
	in.RequesterName = strings.TrimSpace(in.RequesterName)
	in.RequesterRef = strings.TrimSpace(in.RequesterRef)
	ref, err := core.TitleRef{TMDBID: in.TMDBID, TVDBID: in.TVDBID, IMDBID: in.IMDBID}.Normalize(in.Kind)
	if err != nil {
		return NewRequest{}, err
	}
	in.TMDBID, in.TVDBID, in.IMDBID = ref.TMDBID, ref.TVDBID, ref.IMDBID
	switch {
	case in.RootFolderID < 0 || in.QualityProfileID < 0:
		return NewRequest{}, fmt.Errorf("%w: root folder or quality profile", core.ErrInvalid)
	case in.RequesterName == "" || utf8.RuneCountInString(in.RequesterName) > maxRequesterNameLength:
		return NewRequest{}, fmt.Errorf("%w: the requester name must be 1 to %d characters long", core.ErrInvalid, maxRequesterNameLength)
	case utf8.RuneCountInString(in.RequesterRef) > maxRequesterRefLength:
		return NewRequest{}, fmt.Errorf("%w: the requester reference is at most %d characters long", core.ErrInvalid, maxRequesterRefLength)
	case in.Kind == core.MediaKindMovie && len(in.Seasons) > 0:
		return NewRequest{}, fmt.Errorf("%w: a film has no seasons", core.ErrInvalid)
	}
	for _, season := range in.Seasons {
		if season < 0 {
			return NewRequest{}, fmt.Errorf("%w: season %d", core.ErrInvalid, season)
		}
	}
	in.Seasons = slices.Compact(slices.Sorted(slices.Values(in.Seasons)))

	return in, nil
}

// seasonsAsked returns the seasons a request is for: the ones asked, which
// the media must have, or, when none was named, every season but the
// specials. A film has none.
func seasonsAsked(media core.Media, asked []int) ([]int, error) {
	if media.Kind == core.MediaKindMovie {
		return nil, nil
	}

	// The seasons of the order the series follows (ADR 0070).
	known := media.Seasons()
	if len(asked) == 0 {
		known = slices.DeleteFunc(known, func(number int) bool { return number == 0 })
		if len(known) == 0 {
			return nil, fmt.Errorf("%w: the series has no season to ask for", core.ErrInvalid)
		}
		slices.Sort(known)

		return known, nil
	}
	for _, number := range asked {
		if !slices.Contains(known, number) {
			return nil, fmt.Errorf("%w: the series has no season %d", core.ErrInvalid, number)
		}
	}

	return asked, nil
}

// sameRequester tells whether a request was made by the person in: by their
// reference when they have one, by their name otherwise.
func sameRequester(request core.Request, in NewRequest) bool {
	if in.RequesterRef != "" {
		return request.RequesterRef == in.RequesterRef
	}

	return request.RequesterRef == "" && request.RequesterName == in.RequesterName
}

func coversSeasons(have, want []int) bool {
	for _, season := range want {
		if !slices.Contains(have, season) {
			return false
		}
	}

	return true
}
