package api

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// DownloadClients is the port to the download client use cases.
type DownloadClients interface {
	List(ctx context.Context) ([]core.DownloadClient, error)
	Add(ctx context.Context, settings app.DownloadClientSettings) (core.DownloadClient, error)
	Replace(ctx context.Context, id int64, settings app.DownloadClientSettings) (core.DownloadClient, error)
	Remove(ctx context.Context, id int64) error
	Test(ctx context.Context, id int64) (app.DownloadClientTest, error)
	// TestSettings tries settings not saved, of the client id or of a new
	// one when id is 0.
	TestSettings(ctx context.Context, id int64, settings app.DownloadClientSettings) (app.DownloadClientTest, error)
}

// Grabs is the port to the grab use cases.
type Grabs interface {
	Grab(ctx context.Context, releaseID string) (core.Grab, error)
	List(ctx context.Context, query app.GrabQuery) (app.GrabPage, error)
	Get(ctx context.Context, id int64, watch bool) (core.Grab, app.GrabNext, error)
	GiveUp(ctx context.Context, id int64, options app.GiveUpOptions) (core.Grab, error)
	Forget(ctx context.Context, id int64) error
	Act(ctx context.Context, action app.GrabAction) ([]app.GrabActionOutcome, error)
	QueueSearch(ctx context.Context, mediaID int64) error
}

// Blocklist is the port to the blocklist use cases.
type Blocklist interface {
	List(ctx context.Context, query app.BlocklistQuery) (app.BlocklistPage, error)
	Remove(ctx context.Context, id int64) error
	RemoveMany(ctx context.Context, ids []int64) (int, error)
}

func (s *server) SearchMedia(ctx context.Context, request apigen.SearchMediaRequestObject) (apigen.SearchMediaResponseObject, error) {
	if err := s.Grabs.QueueSearch(ctx, request.MediaId); err != nil {
		return nil, err
	}

	return apigen.SearchMedia202Response{}, nil
}

func (s *server) FailGrab(ctx context.Context, request apigen.FailGrabRequestObject) (apigen.FailGrabResponseObject, error) {
	options := app.GiveUpOptions{Blocklist: true, SearchAgain: true}
	if request.Body != nil {
		options.Blocklist = orTrue(request.Body.Blocklist)
		options.SearchAgain = orTrue(request.Body.SearchAgain)
	}
	grab, err := s.Grabs.GiveUp(ctx, request.GrabId, options)
	if err != nil {
		return nil, err
	}

	return apigen.FailGrab200JSONResponse(toGrab(grab)), nil
}

func (s *server) ListBlockedReleases(ctx context.Context, request apigen.ListBlockedReleasesRequestObject) (apigen.ListBlockedReleasesResponseObject, error) {
	params := request.Params
	beforeID, err := decodeCursor(params.Cursor)
	if err != nil {
		return nil, err
	}
	criteria, err := toActivityCriteria(apigen.ActivityCriteria{
		Q: params.Q, MediaKind: params.MediaKind, Indexer: params.Indexer, Since: params.Since, Until: params.Until, WithinDays: params.WithinDays,
	})
	if err != nil {
		return nil, err
	}
	query := app.BlocklistQuery{BeforeID: beforeID, Criteria: criteria}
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

	page, err := s.Blocklist.List(ctx, query)
	if err != nil {
		return nil, err
	}

	response := apigen.ListBlockedReleases200JSONResponse{Items: make([]apigen.BlockedRelease, 0, len(page.Items))}
	if page.Counted {
		total := page.Total
		response.Total = &total
	}
	for _, blocked := range page.Items {
		response.Items = append(response.Items, apigen.BlockedRelease{
			Id:          blocked.ID,
			MediaId:     blocked.MediaID,
			MediaTitle:  blocked.MediaTitle,
			ReleaseName: blocked.ReleaseName,
			Indexer:     optional(blocked.Indexer),
			InfoHash:    optional(blocked.InfoHash),
			Guid:        optional(blocked.GUID),
			Reason:      optional(blocked.Reason),
			BlockedAt:   blocked.BlockedAt,
		})
	}
	if page.NextBeforeID != 0 {
		cursor := encodeCursor(page.NextBeforeID)
		response.NextCursor = &cursor
	}

	return response, nil
}

func (s *server) UnblockRelease(ctx context.Context, request apigen.UnblockReleaseRequestObject) (apigen.UnblockReleaseResponseObject, error) {
	if err := s.Blocklist.Remove(ctx, request.BlockedReleaseId); err != nil {
		return nil, err
	}

	return apigen.UnblockRelease204Response{}, nil
}

func (s *server) ListDownloadClients(ctx context.Context, _ apigen.ListDownloadClientsRequestObject) (apigen.ListDownloadClientsResponseObject, error) {
	clients, err := s.DownloadClients.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListDownloadClients200JSONResponse{Items: make([]apigen.DownloadClient, 0, len(clients))}
	for _, client := range clients {
		response.Items = append(response.Items, toDownloadClient(client))
	}

	return response, nil
}

func (s *server) AddDownloadClient(ctx context.Context, request apigen.AddDownloadClientRequestObject) (apigen.AddDownloadClientResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	client, err := s.DownloadClients.Add(ctx, toDownloadClientSettings(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/download-clients/" + strconv.FormatInt(client.ID, 10)

	return apigen.AddDownloadClient201JSONResponse{
		Body:    toDownloadClient(client),
		Headers: apigen.AddDownloadClient201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceDownloadClient(
	ctx context.Context, request apigen.ReplaceDownloadClientRequestObject,
) (apigen.ReplaceDownloadClientResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	client, err := s.DownloadClients.Replace(ctx, request.DownloadClientId, toDownloadClientSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceDownloadClient200JSONResponse(toDownloadClient(client)), nil
}

func (s *server) RemoveDownloadClient(
	ctx context.Context, request apigen.RemoveDownloadClientRequestObject,
) (apigen.RemoveDownloadClientResponseObject, error) {
	if err := s.DownloadClients.Remove(ctx, request.DownloadClientId); err != nil {
		return nil, err
	}

	return apigen.RemoveDownloadClient204Response{}, nil
}

func (s *server) TestDownloadClient(ctx context.Context, request apigen.TestDownloadClientRequestObject) (apigen.TestDownloadClientResponseObject, error) {
	var test app.DownloadClientTest
	var err error
	if request.Body == nil {
		test, err = s.DownloadClients.Test(ctx, request.DownloadClientId)
	} else {
		test, err = s.DownloadClients.TestSettings(ctx, request.DownloadClientId, toDownloadClientSettings(*request.Body))
	}
	if err != nil {
		return nil, err
	}

	return apigen.TestDownloadClient200JSONResponse(toDownloadClientTest(test)), nil
}

func (s *server) TestDownloadClientSettings(ctx context.Context, request apigen.TestDownloadClientSettingsRequestObject) (apigen.TestDownloadClientSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	test, err := s.DownloadClients.TestSettings(ctx, 0, toDownloadClientSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.TestDownloadClientSettings200JSONResponse(toDownloadClientTest(test)), nil
}

func toDownloadClientTest(test app.DownloadClientTest) apigen.DownloadClientTest {
	if test.Failure != "" {
		failure := apigen.DownloadClientFailure(test.Failure)

		return apigen.DownloadClientTest{Ok: false, Failure: &failure, Detail: &test.Detail}
	}

	return apigen.DownloadClientTest{Ok: true, Version: optional(test.Version)}
}

func (s *server) GrabRelease(ctx context.Context, request apigen.GrabReleaseRequestObject) (apigen.GrabReleaseResponseObject, error) {
	if request.Body == nil || request.Body.ReleaseId == "" {
		return nil, fmt.Errorf("%w: no release", core.ErrInvalid)
	}

	grab, err := s.Grabs.Grab(ctx, request.Body.ReleaseId)
	if err != nil {
		return nil, err
	}

	return apigen.GrabRelease201JSONResponse(toGrab(grab)), nil
}

func (s *server) ListGrabs(ctx context.Context, request apigen.ListGrabsRequestObject) (apigen.ListGrabsResponseObject, error) {
	params := request.Params
	beforeID, err := decodeCursor(params.Cursor)
	if err != nil {
		return nil, err
	}
	criteria, err := toActivityCriteria(apigen.ActivityCriteria{
		Q: params.Q, Status: params.Status, MediaKind: params.MediaKind, Indexer: params.Indexer, DownloadClient: params.DownloadClient,
		Since: params.Since, Until: params.Until, WithinDays: params.WithinDays,
	})
	if err != nil {
		return nil, err
	}
	query := app.GrabQuery{
		BeforeID:   beforeID,
		ActiveOnly: params.Active != nil && *params.Active,
		EndedOnly:  params.Ended != nil && *params.Ended,
		Criteria:   criteria,
	}
	if params.Tab != nil {
		query.Tab = core.ActivityTab(*params.Tab)
	}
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

	page, err := s.Grabs.List(ctx, query)
	if err != nil {
		return nil, err
	}

	response := apigen.ListGrabs200JSONResponse{Items: make([]apigen.Grab, 0, len(page.Items))}
	if page.Counted {
		total := page.Total
		response.Total, response.Statuses = &total, statusCounts(page.Statuses)
		response.Imports = &apigen.ImportLoad{Running: page.Imports.Running, Waiting: page.Imports.Waiting, AtOnce: page.Imports.AtOnce}
		downloads := make([]apigen.DownloadLoad, 0, len(page.Downloads))
		for _, load := range page.Downloads {
			downloads = append(downloads, apigen.DownloadLoad{
				DownloadClientId: load.ClientID, DownloadClient: load.Client, UnderWay: load.UnderWay, Limit: load.Limit,
			})
		}
		response.Downloads = &downloads
	}
	for _, grab := range page.Items {
		response.Items = append(response.Items, toGrabWith(grab, page.Next[grab.ID]))
	}
	if page.NextBeforeID != 0 {
		cursor := encodeCursor(page.NextBeforeID)
		response.NextCursor = &cursor
	}

	return response, nil
}

func (s *server) GetGrab(ctx context.Context, request apigen.GetGrabRequestObject) (apigen.GetGrabResponseObject, error) {
	grab, next, err := s.Grabs.Get(ctx, request.GrabId, request.Params.Watch != nil && *request.Params.Watch)
	if err != nil {
		return nil, err
	}

	return apigen.GetGrab200JSONResponse(toGrabWith(grab, next)), nil
}

func toDownloadClientSettings(draft apigen.DownloadClientDraft) app.DownloadClientSettings {
	settings := app.DownloadClientSettings{
		Name:     draft.Name,
		Kind:     core.DownloadClientKind(draft.Kind),
		URL:      draft.Url,
		Password: draft.Password,
		Enabled:  draft.Enabled == nil || *draft.Enabled,
	}
	if draft.Username != nil {
		settings.Username = *draft.Username
	}
	if draft.Priority != nil {
		settings.Priority = *draft.Priority
		if settings.Priority == 0 {
			// 0 would mean "the default" further down: here it was stated.
			settings.Priority = -1
		}
	}
	if draft.MovieCategory != nil {
		settings.MovieCategory = *draft.MovieCategory
	}
	if draft.SeriesCategory != nil {
		settings.SeriesCategory = *draft.SeriesCategory
	}
	settings.MaxActiveDownloads = draft.MaxActiveDownloads

	return settings
}

// toDownloadClient never copies the password, sealed or not: only whether
// one is set.
func toDownloadClient(client core.DownloadClient) apigen.DownloadClient {
	return apigen.DownloadClient{
		Id:                 client.ID,
		Name:               client.Name,
		Kind:               apigen.DownloadClientKind(client.Kind),
		Protocol:           apigen.DownloadProtocol(client.Protocol()),
		Url:                client.URL,
		Username:           client.Username,
		HasPassword:        client.Password != "",
		Enabled:            client.Enabled,
		Priority:           client.Priority,
		MovieCategory:      client.MovieCategory,
		SeriesCategory:     client.SeriesCategory,
		MaxActiveDownloads: client.MaxActiveDownloads,
	}
}

func toGrab(grab core.Grab) apigen.Grab {
	return toGrabWith(grab, app.GrabNext{})
}

// toGrabWith is a grab with what it waits for next (ADR 0054).
func toGrabWith(grab core.Grab, next app.GrabNext) apigen.Grab {
	out := apigen.Grab{
		Id:               grab.ID,
		MediaId:          grab.MediaID,
		VersionId:        grab.VersionID,
		IndexerId:        grab.IndexerID,
		Indexer:          grab.Indexer,
		DownloadClientId: grab.DownloadClientID,
		DownloadClient:   grab.DownloadClient,
		ReleaseName:      grab.ReleaseName,
		Protocol:         apigen.DownloadProtocol(grab.Protocol),
		Size:             grab.Size,
		DownloadId:       grab.DownloadID,
		Status:           apigen.GrabStatus(grab.Status),
		GrabbedAt:        grab.GrabbedAt,
		Progress:         grab.Progress,
		SizeLeft:         grab.Left,
		Speed:            grab.Speed,
		MediaTitle:       optional(grab.MediaTitle),
		Message:          optional(grab.Message),
	}
	if grab.UnitID != 0 {
		out.UnitId = &grab.UnitID
	}
	if grab.ETA > 0 {
		eta := int(grab.ETA / time.Second)
		out.EtaSeconds = &eta
	}
	if !grab.UpdatedAt.IsZero() {
		out.UpdatedAt = &grab.UpdatedAt
	}
	if grab.Choice != nil {
		choice := toChoice(*grab.Choice)
		out.Choice = &choice
	}
	switch run := next.Run; {
	case run != nil:
		// Until it has chosen its files, an import tried again has nothing
		// to show: what the last one did is no longer it.
		if run.Begun() {
			out.ImportProgress = importRunOf(*run)
		}
	case grab.Import.Begun():
		out.ImportProgress = &apigen.ImportProgress{
			Files: grab.Import.Files, FilesDone: grab.Import.FilesDone, Bytes: grab.Import.Bytes, BytesDone: grab.Import.BytesDone,
			Current: optional(grab.Import.Current),
		}
	}
	addWhereItStands(&out, grab, next)

	return out
}

// addWhereItStands adds to a grab since when it is in its status, what its
// client says of the swarm, and what it waits for next (ADR 0054).
func addWhereItStands(out *apigen.Grab, grab core.Grab, next app.GrabNext) {
	out.StatusSince = optionalTime(grab.StatusSince)
	out.RequestedAt = optionalTime(grab.RequestedAt)
	out.DownloadedAt = optionalTime(grab.DownloadedAt)
	out.ImportStartedAt = optionalTime(grab.ImportStartedAt)
	out.LastActivityAt = optionalTime(grab.LastActivity)
	out.NextCheckAt = optionalTime(next.CheckAt)
	if grab.ClientDetail != "" {
		detail := apigen.GrabClientDetail(grab.ClientDetail)
		out.ClientDetail = &detail
	}
	if grab.ImportFailure != "" && grab.Status == core.GrabImportFailed {
		failure := apigen.ImportFailure(grab.ImportFailure)
		out.ImportFailure = &failure
	}
	if swarm := grab.Swarm; swarm.Known {
		out.Seeds, out.SwarmSeeds, out.Peers = counted(swarm.Seeds), counted(swarm.SwarmSeeds), counted(swarm.Peers)
		if swarm.Availability >= 0 {
			availability := swarm.Availability
			out.Availability = &availability
		}
	}
	if job := next.Import; job != nil {
		out.ImportJob = &apigen.ImportJob{
			State: apigen.ImportJobState(job.State), Attempts: job.Attempts, NextTryAt: optionalTime(job.NextTryAt), LastError: optional(job.LastError),
		}
	}
}

// importRunOf is how far an import that runs has come (ADR 0062).
func importRunOf(run core.ImportRun) *apigen.ImportProgress {
	step, speed, idle := apigen.ImportStep(run.Step), run.Speed, int(run.Idle/time.Second)
	out := &apigen.ImportProgress{
		Files: run.Files, FilesDone: run.FilesDone, Bytes: run.Bytes, BytesDone: run.BytesDone, Current: optional(run.Current),
		Step: &step, Speed: &speed, IdleSeconds: &idle,
	}
	if run.Current != "" {
		size, done := run.FileBytes, run.FileBytesDone
		out.CurrentBytes, out.CurrentBytesDone = &size, &done
	}
	if run.ETA > 0 {
		eta := int(run.ETA / time.Second)
		out.EtaSeconds = &eta
	}

	return out
}

// counted is a count a client gave, absent when it did not (-1).
func counted(count int) *int {
	if count < 0 {
		return nil
	}

	return &count
}

// optionalTime is a time, absent when it is zero.
func optionalTime(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}

	return &at
}
