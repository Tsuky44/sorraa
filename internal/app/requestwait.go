package app

import (
	"context"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// WaitingRequests is the port to the requests of a media nothing served yet.
type WaitingRequests interface {
	// ListRequests returns at most limit requests the filter keeps, by id
	// after afterID.
	ListRequests(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) ([]core.Request, error)
	// RequestServedBefore reports whether an event before another said the
	// request was served.
	RequestServedBefore(ctx context.Context, request core.Request, eventID int64) (bool, error)
}

// waitingRequests returns the requests of a media made by a time and that no
// event before another said served.
func waitingRequests(ctx context.Context, store WaitingRequests, media core.Media, beforeEventID int64, at time.Time) ([]core.Request, error) {
	requests, err := store.ListRequests(ctx, core.RequestFilter{Kind: media.Kind, TMDBID: media.TMDBID}, 0, MaxPageSize)
	if err != nil {
		return nil, err
	}
	waiting := make([]core.Request, 0, len(requests))
	for _, request := range requests {
		if request.MediaID != media.ID || request.CreatedAt.After(at) {
			continue
		}
		served, err := store.RequestServedBefore(ctx, request, beforeEventID)
		if err != nil {
			return nil, err
		}
		if !served {
			waiting = append(waiting, request)
		}
	}

	return waiting, nil
}
