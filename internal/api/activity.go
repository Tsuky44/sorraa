package api

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/core"
)

// ActivityFilterBook is the port to the saved filters of the activity
// (ADR 0044).
type ActivityFilterBook interface {
	List(ctx context.Context, tab core.ActivityTab) ([]core.ActivityFilter, error)
	Add(ctx context.Context, tab core.ActivityTab, name string, criteria core.ActivityCriteria) (core.ActivityFilter, error)
	Replace(ctx context.Context, id int64, tab core.ActivityTab, name string, criteria core.ActivityCriteria) (core.ActivityFilter, error)
	Remove(ctx context.Context, id int64) error
}

// toActivityCriteria reads criteria as the contract writes them: a number
// of days given is at least 1, and the use case refuses the rest of what
// makes no sense.
func toActivityCriteria(in apigen.ActivityCriteria) (core.ActivityCriteria, error) {
	if in.WithinDays != nil && *in.WithinDays < 1 {
		return core.ActivityCriteria{}, fmt.Errorf("%w: withinDays must be at least 1", core.ErrInvalid)
	}
	out := core.ActivityCriteria{}
	if in.Q != nil {
		out.Search = *in.Q
	}
	if in.Kind != nil {
		for _, kind := range *in.Kind {
			out.EventKinds = append(out.EventKinds, core.EventKind(kind))
		}
	}
	if in.Status != nil {
		for _, status := range *in.Status {
			out.GrabStatuses = append(out.GrabStatuses, core.GrabStatus(status))
		}
	}
	if in.MediaKind != nil {
		out.MediaKind = core.MediaKind(*in.MediaKind)
	}
	if in.Indexer != nil {
		out.Indexers = *in.Indexer
	}
	if in.DownloadClient != nil {
		out.DownloadClients = *in.DownloadClient
	}
	if in.Since != nil {
		out.Since = in.Since.UTC()
	}
	if in.Until != nil {
		out.Until = in.Until.UTC()
	}
	if in.WithinDays != nil {
		out.WithinDays = *in.WithinDays
	}

	return out, nil
}

func fromActivityCriteria(in core.ActivityCriteria) apigen.ActivityCriteria {
	out := apigen.ActivityCriteria{Q: optional(in.Search)}
	if len(in.EventKinds) > 0 {
		kinds := make([]apigen.EventKind, 0, len(in.EventKinds))
		for _, kind := range in.EventKinds {
			kinds = append(kinds, apigen.EventKind(kind))
		}
		out.Kind = &kinds
	}
	if len(in.GrabStatuses) > 0 {
		statuses := make([]apigen.GrabStatus, 0, len(in.GrabStatuses))
		for _, status := range in.GrabStatuses {
			statuses = append(statuses, apigen.GrabStatus(status))
		}
		out.Status = &statuses
	}
	if in.MediaKind != "" {
		kind := apigen.MediaKind(in.MediaKind)
		out.MediaKind = &kind
	}
	if len(in.Indexers) > 0 {
		out.Indexer = &in.Indexers
	}
	if len(in.DownloadClients) > 0 {
		out.DownloadClient = &in.DownloadClients
	}
	if !in.Since.IsZero() {
		out.Since = &in.Since
	}
	if !in.Until.IsZero() {
		out.Until = &in.Until
	}
	if in.WithinDays != 0 {
		out.WithinDays = &in.WithinDays
	}

	return out
}

// kindCounts writes the counts of a page of the history in a stable order:
// the largest first, then by kind.
func kindCounts(counts map[core.EventKind]int) *[]apigen.EventKindCount {
	out := make([]apigen.EventKindCount, 0, len(counts))
	for _, kind := range slices.SortedFunc(maps.Keys(counts), func(a, b core.EventKind) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	}) {
		out = append(out, apigen.EventKindCount{Kind: apigen.EventKind(kind), Count: counts[kind]})
	}

	return &out
}

// statusCounts writes the counts of a page of grabs in a stable order: the
// largest first, then by status.
func statusCounts(counts map[core.GrabStatus]int) *[]apigen.GrabStatusCount {
	out := make([]apigen.GrabStatusCount, 0, len(counts))
	for _, status := range slices.SortedFunc(maps.Keys(counts), func(a, b core.GrabStatus) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	}) {
		out = append(out, apigen.GrabStatusCount{Status: apigen.GrabStatus(status), Count: counts[status]})
	}

	return &out
}

func toActivityFilter(filter core.ActivityFilter) apigen.ActivityFilter {
	return apigen.ActivityFilter{
		Id: filter.ID, Tab: apigen.ActivityTab(filter.Tab), Name: filter.Name, Criteria: fromActivityCriteria(filter.Criteria),
	}
}

func (s *server) ListActivityFilters(
	ctx context.Context, request apigen.ListActivityFiltersRequestObject,
) (apigen.ListActivityFiltersResponseObject, error) {
	var tab core.ActivityTab
	if request.Params.Tab != nil {
		tab = core.ActivityTab(*request.Params.Tab)
		if tab == "" {
			return nil, fmt.Errorf("%w: tab is empty", core.ErrInvalid)
		}
	}
	filters, err := s.ActivityFilters.List(ctx, tab)
	if err != nil {
		return nil, err
	}
	response := apigen.ListActivityFilters200JSONResponse{Items: make([]apigen.ActivityFilter, 0, len(filters))}
	for _, filter := range filters {
		response.Items = append(response.Items, toActivityFilter(filter))
	}

	return response, nil
}

func (s *server) AddActivityFilter(
	ctx context.Context, request apigen.AddActivityFilterRequestObject,
) (apigen.AddActivityFilterResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	body := request.Body
	criteria, err := toActivityCriteria(body.Criteria)
	if err != nil {
		return nil, err
	}
	filter, err := s.ActivityFilters.Add(ctx, core.ActivityTab(body.Tab), body.Name, criteria)
	if err != nil {
		return nil, err
	}
	location := BasePath + "/activity-filters/" + strconv.FormatInt(filter.ID, 10)

	return apigen.AddActivityFilter201JSONResponse{
		Body:    toActivityFilter(filter),
		Headers: apigen.AddActivityFilter201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceActivityFilter(
	ctx context.Context, request apigen.ReplaceActivityFilterRequestObject,
) (apigen.ReplaceActivityFilterResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	body := request.Body
	criteria, err := toActivityCriteria(body.Criteria)
	if err != nil {
		return nil, err
	}
	filter, err := s.ActivityFilters.Replace(ctx, request.ActivityFilterId, core.ActivityTab(body.Tab), body.Name, criteria)
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceActivityFilter200JSONResponse(toActivityFilter(filter)), nil
}

func (s *server) RemoveActivityFilter(
	ctx context.Context, request apigen.RemoveActivityFilterRequestObject,
) (apigen.RemoveActivityFilterResponseObject, error) {
	if err := s.ActivityFilters.Remove(ctx, request.ActivityFilterId); err != nil {
		return nil, err
	}

	return apigen.RemoveActivityFilter204Response{}, nil
}
