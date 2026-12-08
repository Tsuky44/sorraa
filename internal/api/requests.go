package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Requests is the port to the request use cases.
type Requests interface {
	Create(ctx context.Context, in app.NewRequest) (app.RequestView, bool, error)
	Request(ctx context.Context, id int64) (app.RequestView, error)
	List(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) (app.RequestPage, error)
	Withdraw(ctx context.Context, id int64, withdrawal app.Withdrawal) error
	Availability(ctx context.Context, ask app.AvailabilityAsk) (app.Availability, error)
	AvailabilityOf(ctx context.Context, asks []app.AvailabilityAsk) ([]app.Availability, error)
}

func (s *server) CreateRequest(ctx context.Context, request apigen.CreateRequestRequestObject) (apigen.CreateRequestResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	draft := request.Body
	in := app.NewRequest{Kind: core.MediaKind(draft.Kind), RequesterName: draft.Requester.Name}
	if draft.TmdbId != nil {
		in.TMDBID = *draft.TmdbId
	}
	if draft.TvdbId != nil {
		in.TVDBID = *draft.TvdbId
	}
	if draft.ImdbId != nil {
		in.IMDBID = *draft.ImdbId
	}
	if draft.RootFolderId != nil {
		in.RootFolderID = *draft.RootFolderId
	}
	if draft.QualityProfileId != nil {
		in.QualityProfileID = *draft.QualityProfileId
	}
	if draft.Seasons != nil {
		in.Seasons = *draft.Seasons
	}
	in.EpisodeGroupID = draft.EpisodeGroupId
	if draft.Requester.Ref != nil {
		in.RequesterRef = *draft.Requester.Ref
	}

	view, created, err := s.Requests.Create(ctx, in)
	if err != nil {
		return nil, err
	}
	if !created {
		return apigen.CreateRequest200JSONResponse(toRequest(view)), nil
	}
	location := BasePath + "/requests/" + strconv.FormatInt(view.ID, 10)

	return apigen.CreateRequest201JSONResponse{
		Body:    toRequest(view),
		Headers: apigen.CreateRequest201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ListRequests(ctx context.Context, request apigen.ListRequestsRequestObject) (apigen.ListRequestsResponseObject, error) {
	afterID, err := decodeCursor(request.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var (
		filter core.RequestFilter
		limit  int
	)
	if request.Params.Kind != nil {
		filter.Kind = core.MediaKind(*request.Params.Kind)
	}
	if request.Params.TmdbId != nil {
		filter.TMDBID = *request.Params.TmdbId
		if filter.TMDBID <= 0 {
			return nil, fmt.Errorf("%w: tmdbId must be at least 1", core.ErrInvalid)
		}
	}
	if request.Params.Requester != nil {
		filter.RequesterRef = *request.Params.Requester
	}
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
		if limit == 0 {
			return nil, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
	}

	page, err := s.Requests.List(ctx, filter, afterID, limit)
	if err != nil {
		return nil, err
	}

	response := apigen.ListRequests200JSONResponse{Items: make([]apigen.Request, 0, len(page.Items))}
	for _, view := range page.Items {
		response.Items = append(response.Items, toRequest(view))
	}
	if page.NextAfterID != 0 {
		cursor := encodeCursor(page.NextAfterID)
		response.NextCursor = &cursor
	}

	return response, nil
}

func (s *server) GetRequest(ctx context.Context, request apigen.GetRequestRequestObject) (apigen.GetRequestResponseObject, error) {
	view, err := s.Requests.Request(ctx, request.RequestId)
	if err != nil {
		return nil, err
	}

	return apigen.GetRequest200JSONResponse(toRequest(view)), nil
}

func (s *server) CancelRequest(ctx context.Context, request apigen.CancelRequestRequestObject) (apigen.CancelRequestResponseObject, error) {
	withdrawal := app.Withdrawal{}
	if request.Params.Seasons != nil {
		withdrawal.Seasons = *request.Params.Seasons
	}
	if request.Params.StopSearching != nil {
		withdrawal.StopSearching = *request.Params.StopSearching
	}
	if err := s.Requests.Withdraw(ctx, request.RequestId, withdrawal); err != nil {
		return nil, err
	}

	return apigen.CancelRequest204Response{}, nil
}

func toRequest(view app.RequestView) apigen.Request {
	requester := apigen.Requester{Name: view.RequesterName}
	if view.RequesterRef != "" {
		ref := view.RequesterRef
		requester.Ref = &ref
	}
	out := apigen.Request{
		Id:        view.ID,
		MediaId:   view.MediaID,
		Kind:      apigen.MediaKind(view.Kind),
		TmdbId:    view.TMDBID,
		Requester: requester,
		CreatedAt: view.CreatedAt,
		State:     apigen.RequestState(view.Progress.State),
	}
	if view.Kind == core.MediaKindSeries {
		seasons := make([]apigen.RequestSeason, 0, len(view.Progress.Seasons))
		for _, season := range view.Progress.Seasons {
			seasons = append(seasons, toRequestSeason(season, false))
		}
		out.Seasons = &seasons
	}
	out.Progress, out.EtaSeconds = toDownload(view.Download)

	if view.Waiting != nil {
		out.Waiting = &apigen.RequestWaiting{
			Reason:        view.Waiting.Reason,
			Attempts:      view.Waiting.Attempts,
			LastAttemptAt: view.Waiting.LastAttemptAt,
			NextAttemptAt: view.Waiting.NextAttemptAt,
		}
	}

	return out
}

// toRequestSeason is the state of a season; the film is a season 0. Only an
// availability says whether the season is monitored.
func toRequestSeason(season core.SeasonProgress, withMonitored bool) apigen.RequestSeason {
	out := apigen.RequestSeason{
		Number:           season.Season,
		State:            apigen.RequestState(season.State),
		EpisodesHeld:     season.Held,
		EpisodesReleased: season.Released,
		EpisodesTotal:    season.Total,
	}
	if withMonitored {
		monitored := season.Monitored
		out.Monitored = &monitored
	}

	return out
}

// toDownload is the progress and the time left of the downloads under way,
// both absent when none is.
func toDownload(download *core.DownloadSummary) (progress *float64, etaSeconds *int) {
	if download == nil {
		return nil, nil
	}
	fraction := download.Fraction
	progress = &fraction
	if eta := int(download.ETA.Seconds()); eta > 0 {
		etaSeconds = &eta
	}

	return progress, etaSeconds
}

func (s *server) GetAvailability(ctx context.Context, request apigen.GetAvailabilityRequestObject) (apigen.GetAvailabilityResponseObject, error) {
	ask := app.AvailabilityAsk{Kind: core.MediaKind(request.Params.Kind)}
	if request.Params.TmdbId != nil {
		ask.Ref.TMDBID = *request.Params.TmdbId
	}
	if request.Params.TvdbId != nil {
		ask.Ref.TVDBID = *request.Params.TvdbId
	}
	if request.Params.ImdbId != nil {
		ask.Ref.IMDBID = *request.Params.ImdbId
	}

	item, err := s.Requests.Availability(ctx, ask)
	if err != nil {
		return nil, err
	}

	return apigen.GetAvailability200JSONResponse(toAvailability(item)), nil
}

func (s *server) QueryAvailability(ctx context.Context, request apigen.QueryAvailabilityRequestObject) (apigen.QueryAvailabilityResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	asks := make([]app.AvailabilityAsk, 0, len(request.Body.Items))
	for _, ref := range request.Body.Items {
		ask := app.AvailabilityAsk{Kind: core.MediaKind(ref.Kind)}
		if ref.TmdbId != nil {
			ask.Ref.TMDBID = *ref.TmdbId
		}
		if ref.TvdbId != nil {
			ask.Ref.TVDBID = *ref.TvdbId
		}
		if ref.ImdbId != nil {
			ask.Ref.IMDBID = *ref.ImdbId
		}
		asks = append(asks, ask)
	}

	items, err := s.Requests.AvailabilityOf(ctx, asks)
	if err != nil {
		return nil, err
	}
	response := apigen.QueryAvailability200JSONResponse{Items: make([]apigen.Availability, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, toAvailability(item))
	}

	return response, nil
}

func toAvailability(item app.Availability) apigen.Availability {
	ref := apigen.TitleRef{Kind: apigen.MediaKind(item.Ask.Kind), TvdbId: optionalID(item.Ask.Ref.TVDBID), ImdbId: optional(item.Ask.Ref.IMDBID)}
	ref.TmdbId = optionalID(item.Ask.Ref.TMDBID)
	out := apigen.Availability{Ref: ref, State: apigen.AvailabilityState(item.State), InLibrary: item.Media != nil}
	if item.Media == nil {
		return out
	}

	media := item.Media
	out.MediaId, out.Title, out.Monitored = &media.ID, &media.Title, &media.Monitored
	out.TmdbId, out.TvdbId, out.ImdbId = &media.TMDBID, optionalID(media.TVDBID), optional(media.IMDBID)
	if media.Kind == core.MediaKindSeries {
		order := media.EpisodeGroupID
		out.EpisodeGroupId = &order
	}
	seasons := make([]apigen.RequestSeason, 0, len(item.Seasons))
	for _, season := range item.Seasons {
		seasons = append(seasons, toRequestSeason(season, true))
	}
	out.Seasons = &seasons
	out.Progress, out.EtaSeconds = toDownload(item.Download)
	if item.Waiting != nil {
		out.Waiting = &apigen.RequestWaiting{
			Reason:        item.Waiting.Reason,
			Attempts:      item.Waiting.Attempts,
			LastAttemptAt: item.Waiting.LastAttemptAt,
			NextAttemptAt: item.Waiting.NextAttemptAt,
		}
	}

	return out
}
