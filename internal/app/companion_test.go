package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// The tests of what a companion such as MediaHub needs of the API (API-04,
// ADR 0029): titles named by other numbers, the state of a title, and the
// requests that change without a download to say so.

func TestRequestNamesTheTitleByAnyOfItsNumbers(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	first, created, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TVDBID: 81189, RequesterName: "Ana", RequesterRef: "7"})
	if err != nil || !created || first.TMDBID != 1396 {
		t.Fatalf("Create(by TVDB number) = %+v, %v, %v, want a new request for TMDb 1396", first, created, err)
	}
	media, err := f.db.Media(ctx, first.MediaID)
	if err != nil || media.TVDBID != 81189 || media.IMDBID != "tt0903747" {
		t.Errorf("media = TVDB %d, IMDb %q, %v; want the numbers the source gave", media.TVDBID, media.IMDBID, err)
	}

	again, created, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, IMDBID: "tt0903747", RequesterName: "Ana", RequesterRef: "7"})
	if err != nil || created || again.ID != first.ID {
		t.Errorf("Create(by IMDb number, same requester) = %+v, %v, %v, want the first request", again, created, err)
	}

	for name, in := range map[string]app.NewRequest{
		"two numbers name nothing":      {Kind: core.MediaKindSeries, TMDBID: 1396, TVDBID: 81189, RequesterName: "Ana"},
		"no number names nothing":       {Kind: core.MediaKindSeries, RequesterName: "Ana"},
		"a TVDB number is for a series": {Kind: core.MediaKindMovie, TVDBID: 81189, RequesterName: "Ana"},
		"an IMDb number has a shape":    {Kind: core.MediaKindMovie, IMDBID: "603", RequesterName: "Ana"},
	} {
		if _, _, err := f.requests.Create(ctx, in); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("Create(%s) error = %v, want %v", name, err, core.ErrInvalid)
		}
	}
	if _, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TVDBID: 1, RequesterName: "Ana"}); !errors.Is(err, core.ErrTitleNotFound) {
		t.Errorf("Create(unknown TVDB number) error = %v, want %v", err, core.ErrTitleNotFound)
	}
}

func TestRequestWithAnUnknownQualityProfileAddsNothing(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	_, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, QualityProfileID: 99, RequesterName: "Ana"})
	if !errors.Is(err, core.ErrQualityProfileNotFound) {
		t.Fatalf("Create() error = %v, want %v", err, core.ErrQualityProfileNotFound)
	}
	if id, err := f.db.MediaIDByTMDB(ctx, core.MediaKindMovie, 603); err != nil || id != 0 {
		t.Errorf("the library holds media %d, %v after a refused request, want none", id, err)
	}
}

func TestRequestCountsTheEpisodesAndSumsUpTheDownloads(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{1, 2}, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Download != nil {
		t.Errorf("download = %+v before any grab, want none", view.Download)
	}
	want := []core.SeasonProgress{
		{Season: 1, State: core.RequestPending, Held: 0, Released: 2, Total: 2, Monitored: true},
		{Season: 2, State: core.RequestPending, Held: 0, Released: 1, Total: 1, Monitored: true},
	}
	if got := view.Progress.Seasons; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("seasons = %+v, want %+v", got, want)
	}

	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	var season1, season2 int64
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindSeason && unit.SeasonNumber == 1 {
			season1 = unit.ID
		}
		if unit.Kind == core.UnitKindSeason && unit.SeasonNumber == 2 {
			season2 = unit.ID
		}
	}
	for _, grab := range []core.Grab{
		{UnitID: season1, Size: 3000, Progress: 0.5, ETA: 600e9, DownloadID: "aaaa", Status: core.GrabDownloading},
		{UnitID: season2, Size: 1000, Progress: 1, DownloadID: "bbbb", Status: core.GrabCompleted},
	} {
		grab.MediaID, grab.VersionID, grab.IndexerID, grab.Indexer = media.ID, media.Versions[0].ID, 1, "Tracker"
		grab.DownloadClientID, grab.DownloadClient, grab.ReleaseName, grab.Protocol, grab.GrabbedAt = 1, "qBit", "Breaking.Bad", core.DownloadTorrent, now
		created, err := f.db.CreateGrab(ctx, grab)
		if err != nil {
			t.Fatal(err)
		}
		// What the client says of a grab is recorded as it is followed.
		created.Progress, created.ETA = grab.Progress, grab.ETA
		if err := f.db.UpdateGrabState(ctx, created); err != nil {
			t.Fatal(err)
		}
	}

	got, err := f.requests.Request(ctx, view.ID)
	if err != nil || got.Download == nil {
		t.Fatalf("Request() = %+v, %v, want a download", got, err)
	}
	// 1500 of 3000 bytes left on the first release, none on the second:
	// 1500 of 4000 bytes are still to come.
	if got.Download.Fraction != 0.625 || got.Download.ETA.Minutes() != 10 {
		t.Errorf("download = %+v, want 62.5%% and ten minutes left", got.Download)
	}
	if got.Progress.State != core.RequestProcessing {
		t.Errorf("state = %q, want processing", got.Progress.State)
	}

	t.Run("a request for the first season does not count the other season's download", func(t *testing.T) {
		only, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{2}, RequesterName: "Bo"})
		if err != nil || only.Download == nil || only.Download.Fraction != 1 {
			t.Errorf("Create(season 2) = %+v, %v, want the whole of the one download", only.Download, err)
		}
	})
}

func TestAvailabilityTellsWhereATitleStands(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	absent, err := f.requests.Availability(ctx, app.AvailabilityAsk{Kind: core.MediaKindSeries, Ref: core.TitleRef{TVDBID: 81189}})
	if err != nil || absent.State != app.AvailabilityAbsent || absent.Media != nil {
		t.Fatalf("Availability(not added) = %+v, %v, want absent", absent, err)
	}

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{1}, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []core.TitleRef{{TMDBID: 1396}, {TVDBID: 81189}, {IMDBID: "tt0903747"}} {
		got, err := f.requests.Availability(ctx, app.AvailabilityAsk{Kind: core.MediaKindSeries, Ref: ref})
		if err != nil || got.Media == nil || got.Media.ID != view.MediaID || got.State != string(core.RequestPending) {
			t.Errorf("Availability(%+v) = %+v, %v, want the pending series", ref, got, err)
		}
	}

	got, err := f.requests.Availability(ctx, app.AvailabilityAsk{Kind: core.MediaKindSeries, Ref: core.TitleRef{TMDBID: 1396}})
	if err != nil {
		t.Fatal(err)
	}
	// Specials and the unmonitored season 2 are listed, and left out of the state.
	if len(got.Seasons) != 3 || got.Seasons[0].Season != 0 || got.Seasons[0].Monitored || !got.Seasons[1].Monitored || got.Seasons[2].Monitored {
		t.Errorf("seasons = %+v, want 0 and 2 unmonitored, 1 monitored", got.Seasons)
	}

	t.Run("a film and a series of the same number are two titles", func(t *testing.T) {
		got, err := f.requests.Availability(ctx, app.AvailabilityAsk{Kind: core.MediaKindMovie, Ref: core.TitleRef{TMDBID: 1396}})
		if err != nil || got.State != app.AvailabilityAbsent {
			t.Errorf("Availability(film 1396) = %+v, %v, want absent", got, err)
		}
	})

	t.Run("a batch answers in the order asked", func(t *testing.T) {
		items, err := f.requests.AvailabilityOf(ctx, []app.AvailabilityAsk{
			{Kind: core.MediaKindMovie, Ref: core.TitleRef{TMDBID: 603}},
			{Kind: core.MediaKindSeries, Ref: core.TitleRef{TVDBID: 81189}},
		})
		if err != nil || len(items) != 2 || items[0].State != app.AvailabilityAbsent || items[1].Media == nil {
			t.Errorf("AvailabilityOf() = %+v, %v, want absent then the series", items, err)
		}
		if _, err := f.requests.AvailabilityOf(ctx, nil); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("AvailabilityOf(nothing) error = %v, want %v", err, core.ErrInvalid)
		}
		if _, err := f.requests.AvailabilityOf(ctx, []app.AvailabilityAsk{{Kind: core.MediaKindMovie}}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("AvailabilityOf(a title with no number) error = %v, want %v", err, core.ErrInvalid)
		}
	})
}

func TestARequestThatChangesWithoutADownloadIsTold(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{1}, RequesterName: "Ana", RequesterRef: "u-7"})
	if err != nil {
		t.Fatal(err)
	}
	f.add(t, core.EventRequestChanged)

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 0 {
		t.Fatalf("deliveries = %d with nothing changed, want none", len(f.receiver.deliveries))
	}

	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	var season1 int64
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindSeason && unit.SeasonNumber == 1 {
			season1 = unit.ID
		}
	}
	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: season1, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1, DownloadClient: "qBit",
		ReleaseName: "Breaking.Bad.S01", Protocol: core.DownloadTorrent, DownloadID: "aaaa", Status: core.GrabDownloading, Size: 1000, Progress: 0.25, GrabbedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	grab.Progress = 0.25
	if err := f.db.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 1 || f.receiver.deliveries[0].headers["X-Sorraa-Event"] != "request_changed" {
		t.Fatalf("deliveries = %+v, want one request_changed", f.receiver.deliveries)
	}
	var payload app.WebhookPayload
	if err := json.Unmarshal(f.receiver.deliveries[0].body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.RequestID != view.ID || payload.Media == nil || payload.Media.TVDBID != 81189 || payload.Media.IMDBID != "tt0903747" || len(payload.Requests) != 1 {
		t.Fatalf("payload = %+v, want the request and the numbers of its media", payload)
	}
	request := payload.Requests[0]
	if request.RequesterRef != "u-7" || request.State != core.RequestProcessing || request.Progress == nil || *request.Progress != 0.25 ||
		len(request.Seasons) != 1 || request.Seasons[0].EpisodesTotal != 2 || request.Seasons[0].EpisodesReleased != 2 {
		t.Errorf("request = %+v, want Ana's, processing at a quarter, with the episodes of its season counted", request)
	}

	t.Run("it is told once", func(t *testing.T) {
		if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
			t.Fatal(err)
		}
		if len(f.receiver.deliveries) != 1 {
			t.Errorf("deliveries = %d after a second pass, want still 1", len(f.receiver.deliveries))
		}
	})

	t.Run("a download that only advances is not a change", func(t *testing.T) {
		grab.Progress = 0.9
		if err := f.db.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
			t.Fatal(err)
		}
		if len(f.receiver.deliveries) != 1 {
			t.Errorf("deliveries = %d, want still 1", len(f.receiver.deliveries))
		}
	})

	t.Run("the download failing is", func(t *testing.T) {
		grab.Status = core.GrabFailed
		if err := f.db.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
			t.Fatal(err)
		}
		if len(f.receiver.deliveries) != 2 {
			t.Fatalf("deliveries = %d, want the request back to pending told", len(f.receiver.deliveries))
		}
		var payload app.WebhookPayload
		if err := json.Unmarshal(f.receiver.deliveries[1].body, &payload); err != nil || payload.Requests[0].State != core.RequestPending {
			t.Errorf("payload = %+v, %v, want pending", payload, err)
		}
	})

	t.Run("the history of the media does not list it", func(t *testing.T) {
		events, err := f.db.Events(ctx, media.ID, 0, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			if event.Kind == core.EventRequestChanged {
				t.Errorf("history lists %+v, want the change kept to the webhooks", event)
			}
		}
	})
}

func TestARequestMadeBeforeTheWatchIsRememberedNotTold(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	// What a request made by an earlier version looks like.
	if err := f.db.SetRequestDigest(ctx, view.ID, ""); err != nil {
		t.Fatal(err)
	}
	f.add(t, core.EventRequestChanged)

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 0 {
		t.Errorf("deliveries = %d for a request seen for the first time, want none", len(f.receiver.deliveries))
	}
	if got, err := f.db.Request(ctx, view.ID); err != nil || got.StateDigest == "" {
		t.Errorf("request = %+v, %v, want its state remembered", got, err)
	}
}

func TestAnImportedFileIsDeliveredWithItsPathAndNumbers(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{1}, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	f.add(t, core.EventImported)
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	var pilot int64
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && unit.SeasonNumber == 1 && unit.EpisodeNumber == 1 {
			pilot = unit.ID
		}
	}
	f.record(t, core.Event{MediaID: media.ID, UnitID: pilot, Kind: core.EventImported, Quality: core.QualityBluray1080p, Message: "Breaking Bad/Season 01/Breaking Bad - S01E01.mkv"})

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 1 {
		t.Fatalf("deliveries = %d, want 1", len(f.receiver.deliveries))
	}
	var payload app.WebhookPayload
	if err := json.Unmarshal(f.receiver.deliveries[0].body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Path != "Breaking Bad/Season 01/Breaking Bad - S01E01.mkv" || payload.Unit == nil || payload.Unit.Season != 1 || payload.Unit.Episode != 1 ||
		payload.Media == nil || payload.Media.TVDBID != 81189 || payload.Media.IMDBID != "tt0903747" {
		t.Errorf("payload = %+v, want the path, the episode and the numbers of the series", payload)
	}
}

func TestAnImportedFileIsDeliveredWithItsAbsolutePath(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	f.add(t, core.EventImported, core.EventUpgraded)
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := f.db.CreateRootFolder(ctx, core.RootFolder{Path: "/media/films"})
	if err != nil {
		t.Fatal(err)
	}
	const relative = "The Matrix (1999)/The Matrix (1999).mkv"
	if _, err := f.db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, RootFolderID: folder.ID, Path: relative, Quality: core.QualityBluray1080p,
	}); err != nil {
		t.Fatal(err)
	}
	f.record(t, core.Event{MediaID: media.ID, UnitID: media.Units[0].ID, Kind: core.EventImported, Message: relative})
	f.record(t, core.Event{MediaID: media.ID, UnitID: media.Units[0].ID, Kind: core.EventUpgraded, Message: "an/older/file.mkv"})

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(f.receiver.deliveries))
	}
	var imported, replaced app.WebhookPayload
	if err := json.Unmarshal(f.receiver.deliveries[0].body, &imported); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(f.receiver.deliveries[1].body, &replaced); err != nil {
		t.Fatal(err)
	}
	if imported.Path != relative || imported.AbsolutePath != "/media/films/"+relative {
		t.Errorf("imported = path %q, absolute %q; want both", imported.Path, imported.AbsolutePath)
	}
	if replaced.Path != "an/older/file.mkv" || replaced.AbsolutePath != "" {
		t.Errorf("a file the media no longer holds = path %q, absolute %q; want the relative path alone", replaced.Path, replaced.AbsolutePath)
	}
}
