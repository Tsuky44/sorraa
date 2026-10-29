package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// RecordChanges writes down, in the history the webhooks follow, the
// requests that are served further or less than their companion was last told,
// without a grab or an import to say so: a file removed, a rescan that found
// or lost one, a season that came out (API-04, ADR 0029).
//
// A request seen for the first time, such as one made before this existed, is
// only remembered. A request that cannot be read is skipped with a warning:
// the others are still worth telling.
func (r *Requests) RecordChanges(ctx context.Context) error {
	var after int64
	for {
		requests, err := r.store.ListRequests(ctx, core.RequestFilter{}, after, MaxPageSize)
		if err != nil {
			return fmt.Errorf("watch requests: %w", err)
		}
		for _, request := range requests {
			after = request.ID
			if err := r.recordChange(ctx, request); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				r.logger.WarnContext(ctx, "request state not checked", "request_id", request.ID, "error", err)
			}
		}
		if len(requests) < MaxPageSize {
			return nil
		}
	}
}

func (r *Requests) recordChange(ctx context.Context, request core.Request) error {
	view, err := r.view(ctx, request)
	if err != nil {
		return err
	}
	digest := view.Progress.Digest()
	switch {
	case digest == request.StateDigest:
		return nil
	case request.StateDigest == "":
		return r.store.SetRequestDigest(ctx, request.ID, digest)
	}

	return r.store.RecordRequestChange(ctx, request.ID, digest, core.Event{
		MediaID:   request.MediaID,
		Kind:      core.EventRequestChanged,
		Message:   fmt.Sprintf("request %d is now %s", request.ID, view.Progress.State),
		At:        r.now().UTC(),
		RequestID: request.ID,
	})
}
