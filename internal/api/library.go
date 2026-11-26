package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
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

// listing is what both listings of the library are asked: criteria, sort,
// page size and cursor.
type listing struct {
	criteria apigen.LibraryCriteria
	tmdbID   *int64
	tvdbID   *int64
	imdbID   *string
	sort     *apigen.LibrarySort
	order    *apigen.SortOrder
	limit    *int
	cursor   *string
}

func (l listing) query() (app.LibraryQuery, error) {
	afterID, err := decodeCursor(l.cursor)
	if err != nil {
		return app.LibraryQuery{}, err
	}
	query := app.LibraryQuery{AfterID: afterID}
	if l.limit != nil {
		if *l.limit == 0 {
			return app.LibraryQuery{}, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
		query.Limit = *l.limit
	}
	if l.criteria.Kind != nil && *l.criteria.Kind == "" {
		return app.LibraryQuery{}, fmt.Errorf("%w: kind is empty", core.ErrInvalid)
	}
	query.Criteria = toCriteria(l.criteria)
	if l.tmdbID != nil {
		query.Criteria.TMDBID = *l.tmdbID
	}
	if l.tvdbID != nil {
		query.Criteria.TVDBID = *l.tvdbID
	}
	if l.imdbID != nil {
		query.Criteria.IMDBID = *l.imdbID
	}
	if l.sort != nil {
		query.Sort.Field = core.LibrarySortField(*l.sort)
	}
	if l.order != nil {
		switch *l.order {
		case apigen.Asc:
		case apigen.Desc:
			query.Sort.Descending = true
		default:
			return app.LibraryQuery{}, fmt.Errorf("%w: unknown order %q", core.ErrInvalid, *l.order)
		}
	}

	return query, nil
}

func (s *server) ListMedia(ctx context.Context, request apigen.ListMediaRequestObject) (apigen.ListMediaResponseObject, error) {
	p := request.Params
	query, err := listing{
		criteria: apigen.LibraryCriteria{
			Kind: p.Kind, Q: p.Q, Monitored: p.Monitored, State: p.State,
			QualityProfileId: p.QualityProfileId, Quality: p.Quality, RootFolderId: p.RootFolderId,
			SizeMin: p.SizeMin, SizeMax: p.SizeMax, YearFrom: p.YearFrom, YearTo: p.YearTo,
			OriginalLanguage: p.OriginalLanguage, AudioLanguage: p.AudioLanguage,
			AddedFrom: p.AddedFrom, AddedTo: p.AddedTo, AddedWithinDays: p.AddedWithinDays, RuntimeMin: p.RuntimeMin, RuntimeMax: p.RuntimeMax,
		},
		tmdbID: p.TmdbId, tvdbID: p.TvdbId, imdbID: p.ImdbId, sort: p.Sort, order: p.Order, limit: p.Limit, cursor: p.Cursor,
	}.query()
	if err != nil {
		return nil, err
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

// libraryItemsCacheControl lets a browser keep a page of the listing and ask
// for it again with its tag every time (ADR 0044).
const libraryItemsCacheControl = "private, no-cache"

func (s *server) ListLibraryItems(
	ctx context.Context, request apigen.ListLibraryItemsRequestObject,
) (apigen.ListLibraryItemsResponseObject, error) {
	p := request.Params
	query, err := listing{
		criteria: apigen.LibraryCriteria{
			Kind: p.Kind, Q: p.Q, Monitored: p.Monitored, State: p.State,
			QualityProfileId: p.QualityProfileId, Quality: p.Quality, RootFolderId: p.RootFolderId,
			SizeMin: p.SizeMin, SizeMax: p.SizeMax, YearFrom: p.YearFrom, YearTo: p.YearTo,
			OriginalLanguage: p.OriginalLanguage, AudioLanguage: p.AudioLanguage,
			AddedFrom: p.AddedFrom, AddedTo: p.AddedTo, AddedWithinDays: p.AddedWithinDays, RuntimeMin: p.RuntimeMin, RuntimeMax: p.RuntimeMax,
		},
		tmdbID: p.TmdbId, tvdbID: p.TvdbId, imdbID: p.ImdbId, sort: p.Sort, order: p.Order, limit: p.Limit, cursor: p.Cursor,
	}.query()
	if err != nil {
		return nil, err
	}

	page, err := s.Library.Items(ctx, query)
	if err != nil {
		return nil, err
	}
	body := apigen.LibraryItemPage{Items: make([]apigen.LibraryItem, 0, len(page.Items)), Total: page.Total}
	for _, summary := range page.Items {
		body.Items = append(body.Items, toLibraryItem(summary))
	}
	if page.NextAfterID != 0 {
		cursor := encodeCursor(page.NextAfterID)
		body.NextCursor = &cursor
	}
	tag, err := weakTag(body)
	if err != nil {
		return nil, err
	}
	cacheControl := libraryItemsCacheControl
	if p.IfNoneMatch != nil && tagMatches(*p.IfNoneMatch, tag) {
		return apigen.ListLibraryItems304Response{
			Headers: apigen.ListLibraryItems304ResponseHeaders{ETag: &tag, CacheControl: &cacheControl},
		}, nil
	}

	return apigen.ListLibraryItems200JSONResponse{
		Body:    body,
		Headers: apigen.ListLibraryItems200ResponseHeaders{ETag: &tag, CacheControl: &cacheControl},
	}, nil
}

func toLibraryItem(summary core.MediaSummary) apigen.LibraryItem {
	out := apigen.LibraryItem{
		Id:               summary.MediaID,
		Kind:             apigen.MediaKind(summary.Kind),
		Title:            summary.Title,
		OriginalTitle:    summary.OriginalTitle,
		OriginalLanguage: optional(summary.OriginalLanguage),
		Overview:         summary.Overview,
		PosterPath:       summary.PosterPath,
		TmdbId:           summary.TMDBID,
		TvdbId:           optionalID(summary.TVDBID),
		ImdbId:           optional(summary.IMDBID),
		Monitored:        summary.Monitored,
		AddedAt:          summary.AddedAt,
		Versions:         make([]apigen.Version, 0, len(summary.Versions)),
		Summary:          toSummary(summary),
	}
	if summary.Year != 0 {
		year := summary.Year
		out.Year = &year
	}
	if summary.SeriesStatus != "" {
		status := apigen.SeriesStatus(summary.SeriesStatus)
		out.SeriesStatus = &status
	}
	for _, version := range summary.Versions {
		out.Versions = append(out.Versions, toVersion(core.Version(version)))
	}

	return out
}

// weakTag is the entity tag of a body: a digest of its JSON, weak since the
// same body may be sent compressed or not.
func weakTag(body any) (string, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("tag the response: %w", err)
	}
	digest := sha256.Sum256(encoded)

	return `W/"` + base64.RawURLEncoding.EncodeToString(digest[:16]) + `"`, nil
}

// tagMatches reports whether an If-None-Match header names tag, weakly
// compared as RFC 9110 asks for that header.
func tagMatches(header, tag string) bool {
	opaque := strings.TrimPrefix(tag, "W/")
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == opaque {
			return true
		}
	}

	return false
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
