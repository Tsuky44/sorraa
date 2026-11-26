package api

import (
	"context"
	"fmt"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// LibraryFilterBook is the port to the saved filters of the library.
type LibraryFilterBook interface {
	List(ctx context.Context) ([]core.LibraryFilter, error)
	Add(ctx context.Context, name string, criteria core.LibraryCriteria) (core.LibraryFilter, error)
	Replace(ctx context.Context, id int64, name string, criteria core.LibraryCriteria) (core.LibraryFilter, error)
	Remove(ctx context.Context, id int64) error
}

func (s *server) ListMedia(ctx context.Context, request apigen.ListMediaRequestObject) (apigen.ListMediaResponseObject, error) {
	params := request.Params
	afterID, err := decodeCursor(params.Cursor)
	if err != nil {
		return nil, err
	}
	query := app.LibraryQuery{AfterID: afterID}
	if params.Limit != nil {
		if *params.Limit == 0 {
			return nil, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
		query.Limit = *params.Limit
	}
	if params.Kind != nil && *params.Kind == "" {
		return nil, fmt.Errorf("%w: kind is empty", core.ErrInvalid)
	}
	query.Criteria = toCriteria(apigen.LibraryCriteria{
		Kind: params.Kind, Q: params.Q, Monitored: params.Monitored, State: params.State,
		QualityProfileId: params.QualityProfileId, Quality: params.Quality, RootFolderId: params.RootFolderId,
		SizeMin: params.SizeMin, SizeMax: params.SizeMax, YearFrom: params.YearFrom, YearTo: params.YearTo,
		OriginalLanguage: params.OriginalLanguage, AudioLanguage: params.AudioLanguage,
		AddedFrom: params.AddedFrom, AddedTo: params.AddedTo, AddedWithinDays: params.AddedWithinDays, RuntimeMin: params.RuntimeMin, RuntimeMax: params.RuntimeMax,
	})
	if params.TmdbId != nil {
		query.Criteria.TMDBID = *params.TmdbId
	}
	if params.TvdbId != nil {
		query.Criteria.TVDBID = *params.TvdbId
	}
	if params.ImdbId != nil {
		query.Criteria.IMDBID = *params.ImdbId
	}
	if params.Sort != nil {
		query.Sort.Field = core.LibrarySortField(*params.Sort)
	}
	if params.Order != nil {
		switch *params.Order {
		case apigen.Asc:
		case apigen.Desc:
			query.Sort.Descending = true
		default:
			return nil, fmt.Errorf("%w: unknown order %q", core.ErrInvalid, *params.Order)
		}
	}

	page, err := s.Library.Browse(ctx, query)
	if err != nil {
		return nil, err
	}
	total := page.Total
	response := apigen.ListMedia200JSONResponse{Items: make([]apigen.Media, 0, len(page.Items)), Total: &total}
	for i, media := range page.Items {
		item := toMedia(media)
		summary := toSummary(page.Summaries[i])
		item.Summary = &summary
		response.Items = append(response.Items, item)
	}
	if page.NextAfterID != 0 {
		cursor := encodeCursor(page.NextAfterID)
		response.NextCursor = &cursor
	}

	return response, nil
}

func toSummary(summary core.MediaSummary) apigen.MediaSummary {
	qualities := summary.Qualities()
	out := apigen.MediaSummary{
		Seasons:        summary.Seasons,
		Units:          summary.Units,
		Released:       summary.Released,
		Held:           summary.Held,
		Files:          summary.Files(),
		SizeOnDisk:     summary.SizeOnDisk(),
		Qualities:      make([]apigen.QualityCount, 0, len(qualities)),
		AudioLanguages: summary.AudioLanguages,
		BelowCutoff:    summary.BelowCutoff,
		NextRelease:    optionalDate(summary.NextRelease),
		LastRelease:    optionalDate(summary.LastRelease),
	}
	if out.AudioLanguages == nil {
		out.AudioLanguages = []string{}
	}
	for _, quality := range qualities {
		out.Qualities = append(out.Qualities, apigen.QualityCount{Quality: string(quality.Quality), Units: quality.Units})
	}
	if summary.RuntimeMinutes != 0 {
		runtime := summary.RuntimeMinutes
		out.RuntimeMinutes = &runtime
	}

	return out
}

func optionalDate(date time.Time) *openapi_types.Date {
	if date.IsZero() {
		return nil
	}

	return &openapi_types.Date{Time: date}
}

// toCriteria reads criteria as the contract writes them; Validate in the
// use case refuses what makes no sense.
func toCriteria(in apigen.LibraryCriteria) core.LibraryCriteria {
	out := core.LibraryCriteria{
		Monitored:  in.Monitored,
		SizeMin:    in.SizeMin,
		SizeMax:    in.SizeMax,
		RuntimeMin: in.RuntimeMin,
		RuntimeMax: in.RuntimeMax,
	}
	if in.Kind != nil {
		out.Kind = core.MediaKind(*in.Kind)
	}
	if in.Q != nil {
		out.Search = *in.Q
	}
	if in.State != nil {
		for _, state := range *in.State {
			out.States = append(out.States, core.LibraryState(state))
		}
	}
	if in.QualityProfileId != nil {
		out.QualityProfileIDs = *in.QualityProfileId
	}
	if in.Quality != nil {
		for _, quality := range *in.Quality {
			out.Qualities = append(out.Qualities, core.Quality(quality))
		}
	}
	if in.RootFolderId != nil {
		out.RootFolderIDs = *in.RootFolderId
	}
	if in.YearFrom != nil {
		out.YearFrom = *in.YearFrom
	}
	if in.YearTo != nil {
		out.YearTo = *in.YearTo
	}
	if in.OriginalLanguage != nil {
		out.OriginalLanguages = *in.OriginalLanguage
	}
	if in.AudioLanguage != nil {
		out.AudioLanguages = *in.AudioLanguage
	}
	if in.AddedFrom != nil {
		out.AddedFrom = in.AddedFrom.UTC()
	}
	if in.AddedTo != nil {
		out.AddedTo = in.AddedTo.UTC()
	}
	if in.AddedWithinDays != nil {
		out.AddedWithinDays = *in.AddedWithinDays
	}

	return out
}

func fromCriteria(in core.LibraryCriteria) apigen.LibraryCriteria {
	out := apigen.LibraryCriteria{
		Monitored:  in.Monitored,
		SizeMin:    in.SizeMin,
		SizeMax:    in.SizeMax,
		RuntimeMin: in.RuntimeMin,
		RuntimeMax: in.RuntimeMax,
	}
	if in.Kind != "" {
		kind := apigen.MediaKind(in.Kind)
		out.Kind = &kind
	}
	out.Q = optional(in.Search)
	if len(in.States) > 0 {
		states := make([]apigen.LibraryState, 0, len(in.States))
		for _, state := range in.States {
			states = append(states, apigen.LibraryState(state))
		}
		out.State = &states
	}
	if len(in.QualityProfileIDs) > 0 {
		out.QualityProfileId = &in.QualityProfileIDs
	}
	if len(in.Qualities) > 0 {
		qualities := make([]string, 0, len(in.Qualities))
		for _, quality := range in.Qualities {
			qualities = append(qualities, string(quality))
		}
		out.Quality = &qualities
	}
	if len(in.RootFolderIDs) > 0 {
		out.RootFolderId = &in.RootFolderIDs
	}
	if in.YearFrom != 0 {
		out.YearFrom = &in.YearFrom
	}
	if in.YearTo != 0 {
		out.YearTo = &in.YearTo
	}
	if len(in.OriginalLanguages) > 0 {
		out.OriginalLanguage = &in.OriginalLanguages
	}
	if len(in.AudioLanguages) > 0 {
		out.AudioLanguage = &in.AudioLanguages
	}
	if !in.AddedFrom.IsZero() {
		out.AddedFrom = &in.AddedFrom
	}
	if !in.AddedTo.IsZero() {
		out.AddedTo = &in.AddedTo
	}
	if in.AddedWithinDays != 0 {
		out.AddedWithinDays = &in.AddedWithinDays
	}

	return out
}

func toLibraryFilter(filter core.LibraryFilter) apigen.LibraryFilter {
	return apigen.LibraryFilter{Id: filter.ID, Name: filter.Name, Criteria: fromCriteria(filter.Criteria)}
}

func (s *server) ListLibraryFilters(ctx context.Context, _ apigen.ListLibraryFiltersRequestObject) (apigen.ListLibraryFiltersResponseObject, error) {
	filters, err := s.LibraryFilters.List(ctx)
	if err != nil {
		return nil, err
	}
	response := apigen.ListLibraryFilters200JSONResponse{Items: make([]apigen.LibraryFilter, 0, len(filters))}
	for _, filter := range filters {
		response.Items = append(response.Items, toLibraryFilter(filter))
	}

	return response, nil
}

func (s *server) AddLibraryFilter(ctx context.Context, request apigen.AddLibraryFilterRequestObject) (apigen.AddLibraryFilterResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	filter, err := s.LibraryFilters.Add(ctx, request.Body.Name, toCriteria(request.Body.Criteria))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/library-filters/" + strconv.FormatInt(filter.ID, 10)

	return apigen.AddLibraryFilter201JSONResponse{
		Body:    toLibraryFilter(filter),
		Headers: apigen.AddLibraryFilter201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceLibraryFilter(
	ctx context.Context, request apigen.ReplaceLibraryFilterRequestObject,
) (apigen.ReplaceLibraryFilterResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	filter, err := s.LibraryFilters.Replace(ctx, request.FilterId, request.Body.Name, toCriteria(request.Body.Criteria))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceLibraryFilter200JSONResponse(toLibraryFilter(filter)), nil
}

func (s *server) RemoveLibraryFilter(
	ctx context.Context, request apigen.RemoveLibraryFilterRequestObject,
) (apigen.RemoveLibraryFilterResponseObject, error) {
	if err := s.LibraryFilters.Remove(ctx, request.FilterId); err != nil {
		return nil, err
	}

	return apigen.RemoveLibraryFilter204Response{}, nil
}
