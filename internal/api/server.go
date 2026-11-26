// Package api exposes the use cases over HTTP under /api/v1.
//
// Handlers are thin adapters between the types generated from the contract
// (api/openapi.yaml, ADR 0007) and internal/app. Every failure is returned
// as an error and turned into a problem document in one place.
package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// BasePath is where version 1 of the API is mounted.
const BasePath = "/api/v1"

// apiVersion is raised only when the API breaks, which it does not under
// BasePath.
const apiVersion = 1

// capabilities name what this version offers beyond the first one, so that
// a companion can use what it finds (see System in the contract).
var capabilities = []string{
	"requests", "external-ids", "availability", "request-progress", "webhook-request-changed", "webhook-paths",
}

// Library is the port to the library use cases.
type Library interface {
	SearchTitles(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error)
	AddMediaWithProfile(ctx context.Context, kind core.MediaKind, tmdbID, rootFolderID, qualityProfileID int64) (core.Media, error)
	ResolveTMDB(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error)
	LookupTitle(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error)
	FindMedia(ctx context.Context, filter core.MediaFilter, afterID int64, limit int) (app.MediaPage, error)
	Media(ctx context.Context, id int64) (core.Media, error)
	SetMediaMonitored(ctx context.Context, id int64, monitored bool) (core.Media, error)
	SetUnitMonitored(ctx context.Context, mediaID, unitID int64, monitored bool) (core.Media, error)
	SetVersionQualityProfile(ctx context.Context, mediaID, versionID, profileID int64) (core.Media, error)
	SetVersionRootFolder(ctx context.Context, mediaID, versionID, rootFolderID int64) (core.Media, error)
	AddAlias(ctx context.Context, mediaID int64, title string) (core.Media, error)
	RemoveAlias(ctx context.Context, mediaID int64, title string) (core.Media, error)
	SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) (core.Media, error)
}

// Refresher is the port to the metadata refresh use case.
type Refresher interface {
	Refresh(ctx context.Context, mediaID int64) (app.Refresh, error)
}

// Posters is the port to the poster use case.
type Posters interface {
	Poster(ctx context.Context, file string) (app.Poster, error)
}

// posterCacheControl lets clients keep a poster for good: the metadata
// source never changes an image under the same name.
const posterCacheControl = "public, max-age=31536000, immutable"

// Services is the use cases the API exposes.
type Services struct {
	Library     Library
	Refresher   Refresher
	RootFolders RootFolders
	Posters     Posters
	// QualityProfiles is the profiles and the qualities they accept.
	QualityProfiles QualityProfiles
	Releases        Releases
	CustomFormats   CustomFormats
	FormatLadders   FormatLadders
	FormatImporter  FormatImporter
	Presets         Presets
	Indexers        Indexers
	DownloadClients DownloadClients
	Grabs           Grabs
	Blocklist       Blocklist
	Importer        Importer
	Metadata        MetadataConfig
	FolderImporter  FolderImporter
	PathMappings    PathMappings
	RemoteShares    RemoteShares
	History         History
	Calendar        Calendar
	Requests        Requests
	Webhooks        Webhooks
	Notifications   Notifications
	Cleanups        Cleanups
	Removal         Removal
	Trash           TrashBin
	Rescan          Rescan
	Tidy            LibraryTidy
	Renamer         LibraryRenamer
	APIKeys         KeyRing
	// Decisions, Wanted and Health are what lets a person see why the
	// library is as it is.
	Decisions UnitDecisions
	Wanted    WantedUnits
	Health    SystemHealth
	Accounts  SignIn
}

type server struct {
	Services

	version string
	logger  *slog.Logger
}

// NewHandler returns the handler of the API, to be mounted at the root of
// the service: its routes all start with BasePath.
func NewHandler(services Services, version string, logger *slog.Logger) http.Handler {
	onError := func(w http.ResponseWriter, r *http.Request, err error) {
		writeProblem(logger, w, r, err)
	}
	onBadRequest := func(w http.ResponseWriter, r *http.Request, err error) {
		writeProblem(logger, w, r, fmt.Errorf("%w: %w", errBadRequest, err))
	}

	strict := apigen.NewStrictHandlerWithOptions(
		&server{Services: services, version: version, logger: logger},
		nil,
		apigen.StrictHTTPServerOptions{RequestErrorHandlerFunc: onBadRequest, ResponseErrorHandlerFunc: onError},
	)

	return guard(services.APIKeys, services.Accounts, logger, apigen.HandlerWithOptions(strict, apigen.StdHTTPServerOptions{
		BaseURL:          BasePath,
		ErrorHandlerFunc: onBadRequest,
	}))
}

func (s *server) GetSystem(ctx context.Context, _ apigen.GetSystemRequestObject) (apigen.GetSystemResponseObject, error) {
	who := callerOf(ctx)
	if who.keyPresented && !who.keyValid {
		// A key that sorraa does not know is refused even where none is
		// needed: it is what proves that a companion was given the right one.
		return nil, core.ErrUnauthorized
	}
	enforced, err := s.APIKeys.Enforced(ctx)
	if err != nil {
		return nil, err
	}
	signedIn, err := s.Accounts.Authenticate(ctx, who.session)
	if err != nil {
		return nil, err
	}

	out := apigen.System{Version: s.version, ApiVersion: apiVersion, Capabilities: capabilities}
	out.Access.Required = enforced && !who.local
	out.Access.Authenticated = who.keyValid || signedIn
	switch {
	case who.keyValid:
		out.Access.Via, out.Access.KeyName = apigen.SystemAccessViaKey, optional(who.keyName)
	case signedIn:
		out.Access.Via = apigen.SystemAccessViaSession
	case who.local:
		out.Access.Via = apigen.SystemAccessViaLocal
	default:
		out.Access.Via = apigen.SystemAccessViaNone
	}

	return apigen.GetSystem200JSONResponse(out), nil
}

func (s *server) GetHealth(context.Context, apigen.GetHealthRequestObject) (apigen.GetHealthResponseObject, error) {
	return apigen.GetHealth200JSONResponse{Status: apigen.Ok, Version: s.version}, nil
}

func (s *server) SearchTitles(ctx context.Context, request apigen.SearchTitlesRequestObject) (apigen.SearchTitlesResponseObject, error) {
	kind := core.MediaKind(request.Params.Kind)
	ref := core.TitleRef{}
	if request.Params.TmdbId != nil {
		ref.TMDBID = *request.Params.TmdbId
	}
	if request.Params.TvdbId != nil {
		ref.TVDBID = *request.Params.TvdbId
	}
	if request.Params.ImdbId != nil {
		ref.IMDBID = *request.Params.ImdbId
	}

	var (
		titles []core.TitleMetadata
		err    error
	)
	switch {
	case ref != (core.TitleRef{}):
		if request.Params.Query != nil {
			return nil, fmt.Errorf("%w: ask by query or by number, not both", core.ErrInvalid)
		}
		var title core.TitleMetadata
		if title, err = s.Library.LookupTitle(ctx, kind, ref); err == nil {
			titles = []core.TitleMetadata{title}
		} else if errors.Is(err, core.ErrTitleNotFound) {
			err = nil
		}
	case request.Params.Query == nil:
		return nil, fmt.Errorf("%w: give a query, or one of tmdbId, tvdbId and imdbId", core.ErrInvalid)
	default:
		titles, err = s.Library.SearchTitles(ctx, kind, *request.Params.Query)
	}
	if err != nil {
		return nil, err
	}

	response := apigen.SearchTitles200JSONResponse{Items: make([]apigen.Title, 0, len(titles))}
	for _, title := range titles {
		response.Items = append(response.Items, toTitle(title))
	}

	return response, nil
}

func (s *server) GetPoster(ctx context.Context, request apigen.GetPosterRequestObject) (apigen.GetPosterResponseObject, error) {
	poster, err := s.Posters.Poster(ctx, request.File)
	if err != nil {
		return nil, err
	}
	cacheControl := posterCacheControl

	return apigen.GetPoster200ImageResponse{
		Body:          bytes.NewReader(poster.Data),
		Headers:       apigen.GetPoster200ResponseHeaders{CacheControl: &cacheControl},
		ContentType:   poster.ContentType,
		ContentLength: int64(len(poster.Data)),
	}, nil
}

func (s *server) AddMedia(ctx context.Context, request apigen.AddMediaRequestObject) (apigen.AddMediaResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	var rootFolderID int64
	if request.Body.RootFolderId != nil {
		rootFolderID = *request.Body.RootFolderId
	}

	var ref core.TitleRef
	if request.Body.TmdbId != nil {
		ref.TMDBID = *request.Body.TmdbId
	}
	if request.Body.TvdbId != nil {
		ref.TVDBID = *request.Body.TvdbId
	}
	if request.Body.ImdbId != nil {
		ref.IMDBID = *request.Body.ImdbId
	}
	var profileID int64
	if request.Body.QualityProfileId != nil {
		profileID = *request.Body.QualityProfileId
	}

	kind := core.MediaKind(request.Body.Kind)
	tmdbID, err := s.Library.ResolveTMDB(ctx, kind, ref)
	if err != nil {
		return nil, err
	}
	media, err := s.Library.AddMediaWithProfile(ctx, kind, tmdbID, rootFolderID, profileID)
	if err != nil {
		return nil, err
	}
	if request.Body.Search != nil && *request.Body.Search {
		// The title is added whatever becomes of the search.
		if err := s.Grabs.QueueSearch(ctx, media.ID); err != nil {
			s.logger.WarnContext(ctx, "search not queued", "media_id", media.ID, "error", err)
		}
	}
	location := BasePath + "/media/" + strconv.FormatInt(media.ID, 10)

	return apigen.AddMedia201JSONResponse{
		Body:    toMedia(media),
		Headers: apigen.AddMedia201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) GetMedia(ctx context.Context, request apigen.GetMediaRequestObject) (apigen.GetMediaResponseObject, error) {
	media, err := s.Library.Media(ctx, request.MediaId)
	if err != nil {
		return nil, err
	}

	return apigen.GetMedia200JSONResponse(toMedia(media)), nil
}

func (s *server) UpdateMedia(ctx context.Context, request apigen.UpdateMediaRequestObject) (apigen.UpdateMediaResponseObject, error) {
	if request.Body == nil || request.Body.Monitored == nil {
		return nil, fmt.Errorf("%w: nothing to change", core.ErrInvalid)
	}

	media, err := s.Library.SetMediaMonitored(ctx, request.MediaId, *request.Body.Monitored)
	if err != nil {
		return nil, err
	}

	return apigen.UpdateMedia200JSONResponse(toMedia(media)), nil
}

func (s *server) RefreshMedia(ctx context.Context, request apigen.RefreshMediaRequestObject) (apigen.RefreshMediaResponseObject, error) {
	refresh, err := s.Refresher.Refresh(ctx, request.MediaId)
	if err != nil {
		return nil, err
	}

	response := apigen.RefreshMedia200JSONResponse{
		Media:   toMedia(refresh.Media),
		Changes: make([]apigen.MetadataChange, 0, len(refresh.Changes)),
	}
	for _, change := range refresh.Changes {
		response.Changes = append(response.Changes, toChange(change))
	}

	return response, nil
}

func (s *server) UpdateUnit(ctx context.Context, request apigen.UpdateUnitRequestObject) (apigen.UpdateUnitResponseObject, error) {
	if request.Body == nil || request.Body.Monitored == nil {
		return nil, fmt.Errorf("%w: nothing to change", core.ErrInvalid)
	}

	media, err := s.Library.SetUnitMonitored(ctx, request.MediaId, request.UnitId, *request.Body.Monitored)
	if err != nil {
		return nil, err
	}

	return apigen.UpdateUnit200JSONResponse(toMedia(media)), nil
}

func (s *server) SetVersionQualityProfile(
	ctx context.Context, request apigen.SetVersionQualityProfileRequestObject,
) (apigen.SetVersionQualityProfileResponseObject, error) {
	if request.Body == nil || request.Body.QualityProfileId <= 0 {
		return nil, fmt.Errorf("%w: no quality profile", core.ErrInvalid)
	}

	media, err := s.Library.SetVersionQualityProfile(ctx, request.MediaId, request.VersionId, request.Body.QualityProfileId)
	if err != nil {
		return nil, err
	}

	return apigen.SetVersionQualityProfile200JSONResponse(toMedia(media)), nil
}

func (s *server) SetVersionRootFolder(
	ctx context.Context, request apigen.SetVersionRootFolderRequestObject,
) (apigen.SetVersionRootFolderResponseObject, error) {
	if request.Body == nil || request.Body.RootFolderId <= 0 {
		return nil, fmt.Errorf("%w: no root folder", core.ErrInvalid)
	}

	media, err := s.Library.SetVersionRootFolder(ctx, request.MediaId, request.VersionId, request.Body.RootFolderId)
	if err != nil {
		return nil, err
	}

	return apigen.SetVersionRootFolder200JSONResponse(toMedia(media)), nil
}

func (s *server) AddMediaAlias(ctx context.Context, request apigen.AddMediaAliasRequestObject) (apigen.AddMediaAliasResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no title", core.ErrInvalid)
	}
	media, err := s.Library.AddAlias(ctx, request.MediaId, request.Body.Title)
	if err != nil {
		return nil, err
	}

	return apigen.AddMediaAlias200JSONResponse(toMedia(media)), nil
}

func (s *server) RemoveMediaAlias(
	ctx context.Context, request apigen.RemoveMediaAliasRequestObject,
) (apigen.RemoveMediaAliasResponseObject, error) {
	media, err := s.Library.RemoveAlias(ctx, request.MediaId, request.Params.Title)
	if err != nil {
		return nil, err
	}

	return apigen.RemoveMediaAlias200JSONResponse(toMedia(media)), nil
}

func (s *server) SetEpisodeOrder(ctx context.Context, request apigen.SetEpisodeOrderRequestObject) (apigen.SetEpisodeOrderResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no episode group", core.ErrInvalid)
	}
	media, err := s.Library.SetEpisodeOrder(ctx, request.MediaId, request.Body.GroupId)
	if err != nil {
		return nil, err
	}

	return apigen.SetEpisodeOrder200JSONResponse(toMedia(media)), nil
}

func (s *server) ResetVersionQualityProfile(
	ctx context.Context, request apigen.ResetVersionQualityProfileRequestObject,
) (apigen.ResetVersionQualityProfileResponseObject, error) {
	media, err := s.Library.SetVersionQualityProfile(ctx, request.MediaId, request.VersionId, 0)
	if err != nil {
		return nil, err
	}

	return apigen.ResetVersionQualityProfile200JSONResponse(toMedia(media)), nil
}

func (s *server) ListMedia(ctx context.Context, request apigen.ListMediaRequestObject) (apigen.ListMediaResponseObject, error) {
	afterID, err := decodeCursor(request.Params.Cursor)
	if err != nil {
		return nil, err
	}
	limit := 0
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
		if limit == 0 {
			return nil, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
	}

	var kind core.MediaKind
	if request.Params.Kind != nil {
		kind = core.MediaKind(*request.Params.Kind)
		if kind == "" {
			return nil, fmt.Errorf("%w: kind is empty", core.ErrInvalid)
		}
	}

	var search string
	if request.Params.Q != nil {
		search = *request.Params.Q
	}

	filter := core.MediaFilter{Kind: kind, Search: search}
	if request.Params.TmdbId != nil {
		filter.TMDBID = *request.Params.TmdbId
	}
	if request.Params.TvdbId != nil {
		filter.TVDBID = *request.Params.TvdbId
	}
	if request.Params.ImdbId != nil {
		filter.IMDBID = *request.Params.ImdbId
	}
	page, err := s.Library.FindMedia(ctx, filter, afterID, limit)
	if err != nil {
		return nil, err
	}

	response := apigen.ListMedia200JSONResponse{Items: make([]apigen.Media, 0, len(page.Items))}
	for _, media := range page.Items {
		response.Items = append(response.Items, toMedia(media))
	}
	if page.NextAfterID != 0 {
		cursor := encodeCursor(page.NextAfterID)
		response.NextCursor = &cursor
	}

	return response, nil
}

// A cursor is opaque to clients: the id of the last media of a page, encoded.
func encodeCursor(afterID int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(afterID, 10)))
}

func decodeCursor(cursor *string) (int64, error) {
	if cursor == nil || *cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(*cursor)
	if err != nil {
		return 0, fmt.Errorf("%w: cursor", core.ErrInvalid)
	}
	afterID, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || afterID < 0 {
		return 0, fmt.Errorf("%w: cursor", core.ErrInvalid)
	}

	return afterID, nil
}

func toTitle(title core.TitleMetadata) apigen.Title {
	out := apigen.Title{
		Kind:          apigen.MediaKind(title.Kind),
		TmdbId:        title.TMDBID,
		Title:         title.Title,
		OriginalTitle: title.OriginalTitle,

		OriginalLanguage: optional(title.OriginalLanguage),
		Overview:         title.Overview,
		PosterPath:       title.PosterPath,
		TvdbId:           optionalID(title.TVDBID),
		ImdbId:           optional(title.IMDBID),
	}
	if !title.ReleaseDate.IsZero() {
		year := title.ReleaseDate.Year()
		out.Year = &year
		out.ReleaseDate = &openapi_types.Date{Time: title.ReleaseDate}
	}

	return out
}

func toMedia(media core.Media) apigen.Media {
	out := apigen.Media{
		Id:            media.ID,
		Kind:          apigen.MediaKind(media.Kind),
		Title:         media.Title,
		OriginalTitle: media.OriginalTitle,

		OriginalLanguage: optional(media.OriginalLanguage),
		Overview:         media.Overview,
		PosterPath:       media.PosterPath,
		TmdbId:           media.TMDBID,
		TvdbId:           optionalID(media.TVDBID),
		ImdbId:           optional(media.IMDBID),
		Monitored:        media.Monitored,
		AddedAt:          media.AddedAt,
		RefreshedAt:      media.RefreshedAt,
		Units:            make([]apigen.Unit, 0, len(media.Units)),
		Versions:         make([]apigen.Version, 0, len(media.Versions)),
	}
	if len(media.Files) > 0 {
		files := make([]apigen.MediaFile, 0, len(media.Files))
		for _, file := range media.Files {
			files = append(files, apigen.MediaFile{
				UnitId: file.UnitID, VersionId: file.VersionID, Path: file.Path, AbsolutePath: optional(file.AbsolutePath()), Size: file.Size,
				Quality: string(file.Quality), ReleaseName: file.ReleaseName, ImportedAt: file.ImportedAt,
			})
		}
		out.Files = &files
	}
	if media.Year != 0 {
		out.Year = &media.Year
	}
	if len(media.Aliases) > 0 {
		out.Aliases = &media.Aliases
	}
	if len(media.EpisodeGroups) > 0 {
		groups := make([]apigen.EpisodeGroup, 0, len(media.EpisodeGroups))
		for _, group := range media.EpisodeGroups {
			groups = append(groups, apigen.EpisodeGroup{Id: group.ID, Name: group.Name})
		}
		out.EpisodeGroups = &groups
	}
	if media.EpisodeGroupID != "" {
		out.EpisodeGroupId = &media.EpisodeGroupID
	}
	for _, unit := range media.Units {
		out.Units = append(out.Units, toUnit(unit))
	}
	for _, version := range media.Versions {
		out.Versions = append(out.Versions, toVersion(version))
	}

	return out
}

func toChange(change core.Change) apigen.MetadataChange {
	out := apigen.MetadataChange{Kind: apigen.MetadataChangeKind(change.Kind)}
	if change.UnitKind == "" {
		return out
	}

	unitKind := apigen.UnitKind(change.UnitKind)
	out.UnitKind = &unitKind
	out.Title = &change.Title
	if change.UnitKind == core.UnitKindSeason || change.UnitKind == core.UnitKindEpisode {
		out.SeasonNumber = &change.SeasonNumber
	}
	if change.UnitKind == core.UnitKindEpisode {
		out.EpisodeNumber = &change.EpisodeNumber
	}
	if !change.OldReleaseDate.IsZero() {
		out.OldReleaseDate = &openapi_types.Date{Time: change.OldReleaseDate}
	}
	if !change.NewReleaseDate.IsZero() {
		out.NewReleaseDate = &openapi_types.Date{Time: change.NewReleaseDate}
	}

	return out
}

func toVersion(version core.Version) apigen.Version {
	out := apigen.Version{Id: version.ID, Name: version.Name}
	if version.RootFolderID != 0 {
		out.RootFolderId = &version.RootFolderID
	}
	if version.QualityProfileID != 0 {
		out.QualityProfileId = &version.QualityProfileID
	}
	if version.EffectiveQualityProfileID != 0 {
		out.EffectiveQualityProfileId = &version.EffectiveQualityProfileID
	}

	return out
}

func toUnit(unit core.Unit) apigen.Unit {
	out := apigen.Unit{
		Id:        unit.ID,
		Kind:      apigen.UnitKind(unit.Kind),
		Title:     unit.Title,
		Monitored: unit.Monitored,
	}
	if unit.Kind == core.UnitKindSeason || unit.Kind == core.UnitKindEpisode {
		out.SeasonNumber = &unit.SeasonNumber
	}
	if unit.Kind == core.UnitKindEpisode {
		out.EpisodeNumber = &unit.EpisodeNumber
	}
	if !unit.ReleaseDate.IsZero() {
		out.ReleaseDate = &openapi_types.Date{Time: unit.ReleaseDate}
	}
	if unit.Status != "" {
		status := apigen.UnitStatus(unit.Status)
		out.Status = &status
	}

	return out
}
