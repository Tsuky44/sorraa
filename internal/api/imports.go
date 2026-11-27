package api

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Importer is the port to the import use cases.
type Importer interface {
	Import(ctx context.Context, grabID int64) (app.ImportResult, error)
	Settings(ctx context.Context) (app.ImportSettings, error)
	SetSettings(ctx context.Context, settings app.ImportSettings) (app.ImportSettings, error)
}

// History is the port to the history use case.
type History interface {
	List(ctx context.Context, query app.EventQuery) (app.EventPage, error)
	Delete(ctx context.Context, ids []int64) (int, error)
}

func (s *server) ListEvents(ctx context.Context, request apigen.ListEventsRequestObject) (apigen.ListEventsResponseObject, error) {
	params := request.Params
	beforeID, err := decodeCursor(params.Cursor)
	if err != nil {
		return nil, err
	}
	criteria, err := toActivityCriteria(apigen.ActivityCriteria{
		Q: params.Q, Kind: params.Kind, MediaKind: params.MediaKind, Indexer: params.Indexer, DownloadClient: params.DownloadClient,
		Since: params.Since, Until: params.Until, WithinDays: params.WithinDays,
	})
	if err != nil {
		return nil, err
	}
	query := app.EventQuery{BeforeID: beforeID, Criteria: criteria}
	if params.MediaId != nil {
		query.MediaID = *params.MediaId
		if query.MediaID <= 0 {
			return nil, fmt.Errorf("%w: mediaId must be at least 1", core.ErrInvalid)
		}
	}
	if params.Limit != nil {
		query.Limit = *params.Limit
		if query.Limit == 0 {
			return nil, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
	}

	if params.UnitId != nil {
		query.UnitID = *params.UnitId
		if query.UnitID <= 0 {
			return nil, fmt.Errorf("%w: unitId must be at least 1", core.ErrInvalid)
		}
	}

	page, err := s.History.List(ctx, query)
	if err != nil {
		return nil, err
	}

	response := apigen.ListEvents200JSONResponse{Items: make([]apigen.Event, 0, len(page.Items))}
	if page.Counted {
		total := page.Total
		response.Total, response.Kinds = &total, kindCounts(page.Kinds)
	}
	for _, event := range page.Items {
		out := apigen.Event{
			Id:             event.ID,
			MediaId:        event.MediaID,
			MediaTitle:     event.MediaTitle,
			Kind:           apigen.EventKind(event.Kind),
			ReleaseName:    optional(event.ReleaseName),
			Quality:        optional(string(event.Quality)),
			Indexer:        optional(event.Indexer),
			DownloadClient: optional(event.DownloadClient),
			Message:        optional(event.Message),
			At:             event.At,
		}
		if event.UnitID != 0 {
			out.UnitId = &event.UnitID
		}
		withEventDetail(&out, event)
		response.Items = append(response.Items, out)
	}
	if page.NextBeforeID != 0 {
		cursor := encodeCursor(page.NextBeforeID)
		response.NextCursor = &cursor
	}

	return response, nil
}

// Calendar is the port to the calendar use case.
type Calendar interface {
	Between(ctx context.Context, from, to time.Time) (app.CalendarSpan, error)
	Feed(ctx context.Context) (string, error)
}

func (s *server) GetCalendar(ctx context.Context, request apigen.GetCalendarRequestObject) (apigen.GetCalendarResponseObject, error) {
	var from, to time.Time
	if request.Params.From != nil {
		from = request.Params.From.Time
	}
	if request.Params.To != nil {
		to = request.Params.To.Time
	}

	span, err := s.Calendar.Between(ctx, from, to)
	if err != nil {
		return nil, err
	}

	response := apigen.GetCalendar200JSONResponse{
		From:  openapi_types.Date{Time: span.From},
		To:    openapi_types.Date{Time: span.To},
		Items: make([]apigen.CalendarEntry, 0, len(span.Entries)),
	}
	for _, entry := range span.Entries {
		out := apigen.CalendarEntry{
			MediaId:    entry.MediaID,
			MediaTitle: entry.MediaTitle,
			MediaKind:  apigen.MediaKind(entry.MediaKind),
			TmdbId:     optionalID(entry.TMDBID),
			TvdbId:     optionalID(entry.TVDBID),
			ImdbId:     optional(entry.IMDBID),
			UnitId:     entry.UnitID,
			UnitKind:   apigen.UnitKind(entry.UnitKind),
			Title:      optional(entry.Title),
			Date:       openapi_types.Date{Time: entry.Date},
			Monitored:  entry.Monitored,
			Status:     apigen.UnitStatus(entry.Status),
		}
		if entry.UnitKind == core.UnitKindEpisode {
			out.SeasonNumber, out.EpisodeNumber = &entry.SeasonNumber, &entry.EpisodeNumber
		}
		response.Items = append(response.Items, out)
	}

	return response, nil
}

func (s *server) GetCalendarFeed(ctx context.Context, _ apigen.GetCalendarFeedRequestObject) (apigen.GetCalendarFeedResponseObject, error) {
	feed, err := s.Calendar.Feed(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetCalendarFeed200TextcalendarResponse{Body: strings.NewReader(feed), ContentLength: int64(len(feed))}, nil
}

// PathMappings is the port to the path mapping use cases.
type PathMappings interface {
	List(ctx context.Context) ([]core.PathMapping, error)
	Add(ctx context.Context, clientID int64, remote, local string, remoteShareID int64) (core.PathMapping, error)
	Replace(ctx context.Context, id, clientID int64, remote, local string, remoteShareID int64) (core.PathMapping, error)
	Remove(ctx context.Context, id int64) error
}

func (s *server) ImportGrab(ctx context.Context, request apigen.ImportGrabRequestObject) (apigen.ImportGrabResponseObject, error) {
	result, err := s.Importer.Import(ctx, request.GrabId)
	if err != nil {
		return nil, err
	}

	response := apigen.ImportGrab200JSONResponse{
		Grab:     toGrab(result.Grab),
		Imported: make([]apigen.ImportedFile, 0, len(result.Imported)),
		Skipped:  make([]apigen.SkippedFile, 0, len(result.Skipped)),
	}
	for _, imported := range result.Imported {
		out := apigen.ImportedFile{
			Path:         imported.Path,
			AbsolutePath: optional(core.AbsolutePath(imported.RootPath, imported.Path)),
			Kind:         apigen.ImportedFileKind(imported.Kind),
			UnitIds:      make([]int64, 0, len(imported.Units)),
			Replaced:     optional(imported.Replaced),
		}
		for _, unit := range imported.Units {
			out.UnitIds = append(out.UnitIds, unit.ID)
		}
		response.Imported = append(response.Imported, out)
	}
	for _, skipped := range result.Skipped {
		response.Skipped = append(response.Skipped, apigen.SkippedFile{Path: skipped.Path, Reason: apigen.SkippedFileReason(skipped.Reason)})
	}

	return response, nil
}

func (s *server) GetImportSettings(ctx context.Context, _ apigen.GetImportSettingsRequestObject) (apigen.GetImportSettingsResponseObject, error) {
	settings, err := s.Importer.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out, err := toImportSettings(settings)
	if err != nil {
		return nil, err
	}

	return apigen.GetImportSettings200JSONResponse(out), nil
}

func (s *server) SetImportSettings(ctx context.Context, request apigen.SetImportSettingsRequestObject) (apigen.SetImportSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	// What the draft leaves out stays as it is.
	settings, err := s.Importer.Settings(ctx)
	if err != nil {
		return nil, err
	}
	settings.Mode, settings.Naming = core.ImportMode(request.Body.Mode), toNaming(request.Body.Naming, settings.Naming)
	if request.Body.SeedMinRatio != nil {
		settings.Seed.MinRatio = float64(*request.Body.SeedMinRatio)
	}
	if request.Body.SeedMinHours != nil {
		settings.Seed.MinTime = time.Duration(*request.Body.SeedMinHours) * time.Hour
	}
	if request.Body.MinFreeGB != nil {
		settings.MinFreeGB = *request.Body.MinFreeGB
	}
	settings, err = s.Importer.SetSettings(ctx, settings)
	if err != nil {
		return nil, err
	}
	out, err := toImportSettings(settings)
	if err != nil {
		return nil, err
	}

	return apigen.SetImportSettings200JSONResponse(out), nil
}

func (s *server) PreviewNaming(_ context.Context, request apigen.PreviewNamingRequestObject) (apigen.PreviewNamingResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	examples, err := app.PreviewNaming(toNaming(*request.Body, core.DefaultNaming()))
	if err != nil {
		return nil, err
	}

	return apigen.PreviewNaming200JSONResponse(toExamples(examples)), nil
}

func (s *server) ListNamingTokens(_ context.Context, request apigen.ListNamingTokensRequestObject) (apigen.ListNamingTokensResponseObject, error) {
	separator := " "
	if request.Params.Separator != nil {
		separator = map[apigen.ListNamingTokensParamsSeparator]string{
			apigen.ListNamingTokensParamsSeparatorDot: ".", apigen.ListNamingTokensParamsSeparatorDash: "-", apigen.ListNamingTokensParamsSeparatorUnderscore: "_",
		}[*request.Params.Separator]
	}
	casing := core.NamingCaseDefault
	if request.Params.Case != nil && (*request.Params.Case == apigen.Upper || *request.Params.Case == apigen.Lower) {
		casing = core.NamingCase(*request.Params.Case)
	}

	tokens, presets := app.NamingTokenExamples(separator, casing)
	out := apigen.NamingTokenCatalog{Tokens: make([]apigen.NamingTokenEntry, 0, len(tokens)), Formats: make([]apigen.NamingPresetEntry, 0, len(presets))}
	for _, token := range tokens {
		entry := apigen.NamingTokenEntry{Token: token.Token, Group: apigen.NamingTokenEntryGroup(token.Group), Known: token.Known, Targets: make([]apigen.NamingTarget, 0, len(token.Targets))}
		for _, target := range token.Targets {
			entry.Targets = append(entry.Targets, apigen.NamingTarget(target))
		}
		if token.Movie != "" {
			entry.MovieExample = &token.Movie
		}
		if token.Series != "" {
			entry.SeriesExample = &token.Series
		}
		out.Tokens = append(out.Tokens, entry)
	}
	for _, preset := range presets {
		out.Formats = append(out.Formats, apigen.NamingPresetEntry{Target: apigen.NamingTarget(preset.Target), Template: preset.Template, Example: preset.Example})
	}

	return apigen.ListNamingTokens200JSONResponse(out), nil
}

func (s *server) ListPathMappings(ctx context.Context, _ apigen.ListPathMappingsRequestObject) (apigen.ListPathMappingsResponseObject, error) {
	mappings, err := s.PathMappings.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListPathMappings200JSONResponse{Items: make([]apigen.PathMapping, 0, len(mappings))}
	for _, mapping := range mappings {
		response.Items = append(response.Items, toPathMapping(mapping))
	}

	return response, nil
}

func (s *server) AddPathMapping(ctx context.Context, request apigen.AddPathMappingRequestObject) (apigen.AddPathMappingResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	var shareID int64
	if request.Body.RemoteShareId != nil {
		shareID = *request.Body.RemoteShareId
	}
	mapping, err := s.PathMappings.Add(ctx, request.Body.DownloadClientId, request.Body.RemotePath, request.Body.LocalPath, shareID)
	if err != nil {
		return nil, err
	}

	return apigen.AddPathMapping201JSONResponse(toPathMapping(mapping)), nil
}

func (s *server) ReplacePathMapping(ctx context.Context, request apigen.ReplacePathMappingRequestObject) (apigen.ReplacePathMappingResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	var shareID int64
	if request.Body.RemoteShareId != nil {
		shareID = *request.Body.RemoteShareId
	}
	mapping, err := s.PathMappings.Replace(ctx, request.PathMappingId, request.Body.DownloadClientId, request.Body.RemotePath, request.Body.LocalPath, shareID)
	if err != nil {
		return nil, err
	}

	return apigen.ReplacePathMapping200JSONResponse(toPathMapping(mapping)), nil
}

func (s *server) RemovePathMapping(ctx context.Context, request apigen.RemovePathMappingRequestObject) (apigen.RemovePathMappingResponseObject, error) {
	if err := s.PathMappings.Remove(ctx, request.PathMappingId); err != nil {
		return nil, err
	}

	return apigen.RemovePathMapping204Response{}, nil
}

func toPathMapping(mapping core.PathMapping) apigen.PathMapping {
	out := apigen.PathMapping{Id: mapping.ID, DownloadClientId: mapping.DownloadClientID, RemotePath: mapping.Remote, LocalPath: mapping.Local}
	if mapping.RemoteShareID != 0 {
		out.RemoteShareId = &mapping.RemoteShareID
	}

	return out
}

// toNaming reads templates sent by a client; an option it leaves out keeps
// its value in base.
func toNaming(naming apigen.NamingTemplates, base core.NamingTemplates) core.NamingTemplates {
	out := core.NamingTemplates{
		MovieFile:      naming.MovieFile,
		SeriesFolder:   naming.SeriesFolder,
		SeasonFolder:   naming.SeasonFolder,
		SpecialsFolder: core.DefaultSpecialsFolder,
		EpisodeFile:    naming.EpisodeFile,
		Movies:         base.Movies,
		Series:         base.Series,
		MultiEpisode:   base.MultiEpisode,
	}
	if naming.MovieRename != nil {
		out.Movies.KeepNames = !*naming.MovieRename
	}
	if naming.MovieReplaceIllegal != nil {
		out.Movies.DropIllegal = !*naming.MovieReplaceIllegal
	}
	if naming.MovieColon != nil {
		out.Movies.Colon = core.ColonReplacement(*naming.MovieColon)
	}
	if naming.SeriesRename != nil {
		out.Series.KeepNames = !*naming.SeriesRename
	}
	if naming.SeriesReplaceIllegal != nil {
		out.Series.DropIllegal = !*naming.SeriesReplaceIllegal
	}
	if naming.SeriesColon != nil {
		out.Series.Colon = core.ColonReplacement(*naming.SeriesColon)
	}
	if naming.MultiEpisodeStyle != nil {
		out.MultiEpisode = core.MultiEpisodeStyle(*naming.MultiEpisodeStyle)
	}
	if naming.MovieFolder != nil {
		out.MovieFolder = *naming.MovieFolder
	}
	// A client written before the folder of the specials could be chosen
	// does not send it.
	if naming.SpecialsFolder != nil {
		out.SpecialsFolder = *naming.SpecialsFolder
	}

	return out
}

func toExamples(examples app.NamingExamples) apigen.NamingExamples {
	return apigen.NamingExamples{Movie: examples.Movie, Episode: examples.Episode, MultiEpisode: examples.MultiEpisode, Special: &examples.Special}
}

func toImportSettings(settings app.ImportSettings) (apigen.ImportSettings, error) {
	examples, err := app.PreviewNaming(settings.Naming)
	if err != nil {
		return apigen.ImportSettings{}, err
	}

	names := core.NamingTokens()
	tokens := make([]apigen.NamingToken, 0, len(names))
	for _, name := range names {
		tokens = append(tokens, apigen.NamingToken(name))
	}

	seedRatio, seedHours := float32(settings.Seed.MinRatio), int(settings.Seed.MinTime.Hours())

	return apigen.ImportSettings{
		Mode:         apigen.ImportMode(settings.Mode),
		Naming:       fromNaming(settings.Naming),
		SeedMinRatio: &seedRatio,
		SeedMinHours: &seedHours,
		MinFreeGB:    &settings.MinFreeGB,
		Examples:     toExamples(examples),
		Tokens:       &tokens,
	}, nil
}

func fromNaming(naming core.NamingTemplates) apigen.NamingTemplates {
	movieRename, seriesRename := !naming.Movies.KeepNames, !naming.Series.KeepNames
	movieIllegal, seriesIllegal := !naming.Movies.DropIllegal, !naming.Series.DropIllegal
	movieColon := apigen.ColonReplacement(cmp.Or(naming.Movies.Colon, core.ColonSpaceDash))
	seriesColon := apigen.ColonReplacement(cmp.Or(naming.Series.Colon, core.ColonSpaceDash))
	style := apigen.MultiEpisodeStyle(cmp.Or(naming.MultiEpisode, core.MultiEpisodeScene))

	return apigen.NamingTemplates{
		MovieFolder:          &naming.MovieFolder,
		MovieFile:            naming.MovieFile,
		SeriesFolder:         naming.SeriesFolder,
		SeasonFolder:         naming.SeasonFolder,
		SpecialsFolder:       &naming.SpecialsFolder,
		EpisodeFile:          naming.EpisodeFile,
		MovieRename:          &movieRename,
		MovieReplaceIllegal:  &movieIllegal,
		MovieColon:           &movieColon,
		SeriesRename:         &seriesRename,
		SeriesReplaceIllegal: &seriesIllegal,
		SeriesColon:          &seriesColon,
		MultiEpisodeStyle:    &style,
	}
}
