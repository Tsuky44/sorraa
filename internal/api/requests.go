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
}

func (s *server) CreateRequest(ctx context.Context, request apigen.CreateRequestRequestObject) (apigen.CreateRequestResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	draft := request.Body
	in := app.NewRequest{Kind: core.MediaKind(draft.Kind), TMDBID: draft.TmdbId, RequesterName: draft.Requester.Name}
	if draft.Seasons != nil {
		in.Seasons = *draft.Seasons
	}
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
			seasons = append(seasons, apigen.RequestSeason{Number: season.Season, State: apigen.RequestState(season.State)})
		}
		out.Seasons = &seasons
	}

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
