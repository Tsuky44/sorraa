package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func downloadClient(t *testing.T, draft core.DownloadClientDraft) core.DownloadClient {
	t.Helper()

	made, err := core.NewDownloadClient(draft)
	if err != nil {
		t.Fatal(err)
	}

	return made
}

func TestDownloadClientsRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{
		Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080", Username: "admin", Password: "v1.sealed", Enabled: true,
		Priority: 2, MovieCategory: "films",
	}))
	if err != nil {
		t.Fatalf("CreateDownloadClient() error = %v", err)
	}
	got, err := s.DownloadClient(ctx, created.ID)
	if err != nil || created.ID == 0 || got != created {
		t.Errorf("DownloadClient() = %+v, %v; want what was created: %+v", got, err, created)
	}

	first, err := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{Name: "Seedbox", Kind: core.DownloadClientQBittorrent, URL: "https://seedbox.example"}))
	if err != nil {
		t.Fatal(err)
	}
	changed := downloadClient(t, core.DownloadClientDraft{Name: "Local", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8081", Priority: 9})
	changed.ID = created.ID
	if err := s.UpdateDownloadClient(ctx, changed); err != nil {
		t.Fatalf("UpdateDownloadClient() error = %v", err)
	}
	all, err := s.DownloadClients(ctx)
	if err != nil || len(all) != 2 || all[0] != first || all[1] != changed {
		t.Errorf("DownloadClients() = %+v, %v\nwant %+v then %+v", all, err, first, changed)
	}

	taken := changed
	taken.Name = "seedbox"
	if err := s.UpdateDownloadClient(ctx, taken); !errors.Is(err, core.ErrDownloadClientExists) {
		t.Errorf("UpdateDownloadClient(taken name) error = %v, want %v", err, core.ErrDownloadClientExists)
	}
	if _, err := s.CreateDownloadClient(ctx, taken); !errors.Is(err, core.ErrDownloadClientExists) {
		t.Errorf("CreateDownloadClient(taken name) error = %v, want %v", err, core.ErrDownloadClientExists)
	}

	if err := s.DeleteDownloadClient(ctx, first.ID); err != nil {
		t.Fatalf("DeleteDownloadClient() error = %v", err)
	}
	missing := changed
	missing.ID = first.ID
	for name, err := range map[string]error{
		"DownloadClient":       second(s.DownloadClient(ctx, first.ID)),
		"UpdateDownloadClient": s.UpdateDownloadClient(ctx, missing),
		"DeleteDownloadClient": s.DeleteDownloadClient(ctx, first.ID),
	} {
		if !errors.Is(err, core.ErrDownloadClientNotFound) {
			t.Errorf("%s(removed) error = %v, want %v", name, err, core.ErrDownloadClientNotFound)
		}
	}
}

func TestGrabsAreListedLatestFirst(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 9, 12, 0, 0, 500, time.UTC)
	grab := func(media core.Media, unitID int64, name string) core.Grab {
		t.Helper()

		made, err := s.CreateGrab(ctx, core.Grab{
			MediaID: media.ID, UnitID: unitID, VersionID: media.Versions[0].ID,
			IndexerID: 1, Indexer: "Tracker", DownloadClientID: 2, DownloadClient: "qBit",
			ReleaseName: name, GUID: "guid-" + name, Protocol: core.DownloadTorrent, Size: 1 << 30,
			DownloadID: "0123456789abcdef0123456789abcdef01234567", Status: core.GrabSent, GrabbedAt: at,
		})
		if err != nil {
			t.Fatalf("CreateGrab(%s) error = %v", name, err)
		}
		// Listed grabs come with the title of their media.
		made.MediaTitle = media.Title

		return made
	}

	whole := grab(film, 0, "The.Matrix.1999.1080p")
	episode := grab(show, show.Units[1].ID, "Breaking.Bad.S00E01")
	again := grab(film, film.Units[0].ID, "The.Matrix.1999.2160p")
	if whole.ID == 0 || !whole.GrabbedAt.Equal(at.Truncate(time.Second)) {
		t.Errorf("CreateGrab() = %+v, want an id and the time to the second", whole)
	}

	all, err := s.Grabs(ctx, 0, 0, false, 10)
	if err != nil || !reflect.DeepEqual(all, []core.Grab{again, episode, whole}) {
		t.Errorf("Grabs() = %+v, %v\nwant the three, latest first", all, err)
	}
	ofFilm, err := s.Grabs(ctx, film.ID, 0, false, 10)
	if err != nil || !reflect.DeepEqual(ofFilm, []core.Grab{again, whole}) {
		t.Errorf("Grabs(film) = %+v, %v; want its two grabs", ofFilm, err)
	}
	page, err := s.Grabs(ctx, 0, again.ID, false, 1)
	if err != nil || !reflect.DeepEqual(page, []core.Grab{episode}) {
		t.Errorf("Grabs(before the latest, 1) = %+v, %v; want the one before", page, err)
	}

	// What the client says of a grab is kept; one that ended is no longer
	// among the active ones.
	episode.Status, episode.Progress, episode.Left, episode.Speed = core.GrabDownloading, 0.25, 3<<28, 1<<20
	episode.ETA, episode.DownloadPath, episode.UpdatedAt = 90*time.Second, "/downloads/Breaking.Bad.S00E01", at.Truncate(time.Second)
	again.Status, again.Progress, again.Message, again.UpdatedAt = core.GrabFailed, 0.5, "error", at.Truncate(time.Second)
	// A pass records its grabs together; one removed meanwhile stays gone.
	gone := core.Grab{ID: 4242, Status: core.GrabDownloading, UpdatedAt: at}
	if err := s.UpdateGrabStates(ctx, []core.Grab{episode, gone, again}); err != nil {
		t.Fatalf("UpdateGrabStates() error = %v", err)
	}
	if err := s.UpdateGrabStates(ctx, nil); err != nil {
		t.Errorf("UpdateGrabStates(none) error = %v", err)
	}
	active, err := s.Grabs(ctx, 0, 0, true, 10)
	if err != nil || !reflect.DeepEqual(active, []core.Grab{episode, whole}) {
		t.Errorf("Grabs(active) = %+v, %v\nwant the downloading one and the one just sent", active, err)
	}
	if all, err := s.Grabs(ctx, 0, 0, false, 10); err != nil || !reflect.DeepEqual(all, []core.Grab{again, episode, whole}) {
		t.Errorf("Grabs() after updates = %+v, %v; want the three with their state", all, err)
	}

	orphan := core.Grab{MediaID: 4242, VersionID: 1, ReleaseName: "x", Protocol: core.DownloadTorrent, Status: core.GrabSent, GrabbedAt: at}
	if _, err := s.CreateGrab(ctx, orphan); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("CreateGrab(unknown media) error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestAGrabKeepsWhereItStands(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	taken := time.Date(2026, 11, 27, 1, 4, 0, 0, time.UTC)
	grab, err := s.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, VersionID: film.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 2, DownloadClient: "qBit",
		ReleaseName: "The.Matrix.1999.1080p", Protocol: core.DownloadTorrent, DownloadID: "0123456789abcdef0123456789abcdef01234567",
		Status: core.GrabSent, GrabbedAt: taken,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !grab.StatusSince.Equal(taken) {
		t.Errorf("CreateGrab().StatusSince = %s, want the time it was taken", grab.StatusSince)
	}
	read := func() core.Grab {
		t.Helper()

		got, err := s.Grab(ctx, grab.ID)
		if err != nil {
			t.Fatal(err)
		}

		return got
	}

	// A change of status dates it; another write in the same status keeps the
	// date, while what the client says of the swarm follows each write.
	started := taken.Add(11 * time.Hour)
	moved := started.Add(-time.Minute)
	grab.Status, grab.UpdatedAt, grab.ClientDetail = core.GrabDownloading, started, core.ClientMetadata
	grab.Swarm = core.Swarm{Known: true, Seeds: 1, SwarmSeeds: 3, Peers: 4, Availability: 1.5}
	grab.LastActivity = moved
	if err := s.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	got := read()
	if !got.StatusSince.Equal(started) || got.ClientDetail != core.ClientMetadata || got.Swarm != grab.Swarm || !got.LastActivity.Equal(moved) {
		t.Errorf("Grab() after it started = since %s, detail %q, swarm %+v, activity %s; want %s, %q, %+v, %s",
			got.StatusSince, got.ClientDetail, got.Swarm, got.LastActivity, started, core.ClientMetadata, grab.Swarm, moved)
	}
	grab.UpdatedAt, grab.Swarm, grab.ClientDetail = started.Add(10*time.Second), core.Swarm{}, ""
	if err := s.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	if got := read(); !got.StatusSince.Equal(started) || got.Swarm.Known || got.ClientDetail != "" {
		t.Errorf("Grab() heard again = since %s, swarm %+v, detail %q; want still %s, no swarm, no detail", got.StatusSince, got.Swarm, got.ClientDetail, started)
	}

	// The reason an import failed is kept as its code.
	failed := started.Add(time.Hour)
	grab.Status, grab.Message, grab.ImportFailure, grab.UpdatedAt = core.GrabImportFailed, "nothing at /data/x", core.ImportPathNotFound, failed
	if err := s.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.ImportFailure != core.ImportPathNotFound || !got.StatusSince.Equal(failed) {
		t.Errorf("Grab() after its import failed = %q since %s, want %q since %s", got.ImportFailure, got.StatusSince, core.ImportPathNotFound, failed)
	}

	if got := read(); !got.DownloadedAt.IsZero() {
		t.Errorf("Grab().DownloadedAt = %s, want none: its download was not seen to complete", got.DownloadedAt)
	}
	// Relaunched, it is completed again, which is not when it was downloaded.
	write := func(status core.GrabStatus, at time.Time, want time.Time) {
		t.Helper()

		grab.Status, grab.UpdatedAt = status, at
		if err := s.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		if got := read(); !got.DownloadedAt.Equal(want) {
			t.Errorf("Grab().DownloadedAt once %s = %s, want %s", status, got.DownloadedAt, want)
		}
	}
	write(core.GrabCompleted, failed.Add(time.Minute), time.Time{})
	downloaded := failed.Add(2 * time.Hour)
	write(core.GrabDownloading, failed.Add(time.Hour), time.Time{})
	write(core.GrabCompleted, downloaded, downloaded)
	write(core.GrabCompleted, downloaded.Add(time.Minute), downloaded)
	write(core.GrabImportFailed, downloaded.Add(time.Hour), downloaded)
	write(core.GrabCompleted, downloaded.Add(2*time.Hour), downloaded)

	// The queue of the activity keeps it until it is imported; the ended
	// grabs then.
	inTab := func(tab core.ActivityTab) bool {
		t.Helper()

		grabs, err := s.FindGrabs(ctx, core.ActivitySelection{Tab: tab}, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		counts, err := s.CountGrabStatuses(ctx, core.ActivitySelection{Tab: tab})
		if err != nil {
			t.Fatal(err)
		}
		if (len(grabs) == 1) != (counts[grab.Status] == 1) {
			t.Errorf("tab %s lists %d grabs but counts %v", tab, len(grabs), counts)
		}

		return len(grabs) == 1
	}
	if !inTab(core.ActivityQueue) || inTab(core.ActivityEnded) {
		t.Error("a failed import is in the queue, not among the ended grabs")
	}
	grab.Status, grab.ImportFailure, grab.UpdatedAt = core.GrabImported, "", failed.Add(time.Minute)
	if err := s.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	if inTab(core.ActivityQueue) || !inTab(core.ActivityEnded) {
		t.Error("an imported grab is among the ended grabs, not in the queue")
	}
}

func TestTheJobsOfAKindAreListedInTheOrderTheyWereQueued(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	noon := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	for _, key := range []string{"7", "3"} {
		if err := s.EnqueueJob(ctx, "grab.import", key, noon); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnqueueJob(ctx, "media.search", "7", noon); err != nil {
		t.Fatal(err)
	}
	due, err := s.NextDueJob(ctx, noon)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RescheduleJob(ctx, due.ID, noon.Add(time.Minute), 1, "database is locked"); err != nil {
		t.Fatal(err)
	}

	jobs, err := s.QueuedJobs(ctx, "grab.import", 10)
	want := []core.QueuedJob{
		{Key: "7", RunAt: noon.Add(time.Minute), Attempts: 1, LastError: "database is locked"},
		{Key: "3", RunAt: noon},
	}
	if err != nil || !reflect.DeepEqual(jobs, want) {
		t.Errorf("QueuedJobs(grab.import) = %+v, %v; want %+v", jobs, err, want)
	}
}
