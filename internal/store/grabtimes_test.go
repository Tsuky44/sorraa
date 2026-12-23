package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The moments of a grab are kept on it (ADR 0086): when what it brings was
// asked for, and when its import began.
func TestTheTimesOfAGrabAreKept(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	taken := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	grab, err := s.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, Indexer: "i", DownloadClientID: 1, DownloadClient: "c",
		ReleaseName: "r", Protocol: core.DownloadTorrent, DownloadID: "a", Status: core.GrabDownloading, GrabbedAt: taken, RequestedAt: taken.Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	started := func(at, want time.Time) {
		t.Helper()

		if err := s.StartGrabImport(ctx, grab.ID, at); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Grab(ctx, grab.ID); err != nil || !got.ImportStartedAt.Equal(want) || !got.RequestedAt.Equal(taken.Add(-time.Hour)) {
			t.Errorf("Grab() = asked for at %s, import started at %s, %v; want %s", got.RequestedAt, got.ImportStartedAt, err, want)
		}
	}
	status := func(status core.GrabStatus, at time.Time) {
		t.Helper()

		grab.Status, grab.UpdatedAt = status, at
		if err := s.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
	}
	status(core.GrabCompleted, taken.Add(time.Hour))
	first := taken.Add(2 * time.Hour)
	started(first, first)
	// It goes on after a restart, then fails and is asked for again.
	started(first.Add(time.Minute), first)
	status(core.GrabImportFailed, first.Add(2*time.Minute))
	status(core.GrabCompleted, first.Add(time.Hour))
	started(first.Add(2*time.Hour), first.Add(2*time.Hour))
}

// The grabs made before their moments were kept get them from the history.
func TestTheTimesOfTheGrabsMadeBeforeAreReadFromTheHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	s := open(t, path)
	noon := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	ask := func(media core.Media, at time.Time, seasons ...int) core.Request {
		t.Helper()

		request, err := s.CreateRequest(ctx, core.Request{MediaID: media.ID, RequesterName: "Vico", Seasons: seasons, CreatedAt: at})
		if err != nil {
			t.Fatal(err)
		}

		return request
	}
	take := func(media core.Media, unit core.Unit, name string, at time.Time, choice *core.Choice) core.Grab {
		t.Helper()

		grab, err := s.CreateGrab(ctx, core.Grab{
			MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, Indexer: "i", DownloadClientID: 1, DownloadClient: "c",
			ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: name, Status: core.GrabImported, GrabbedAt: at, Choice: choice,
		})
		if err != nil {
			t.Fatal(err)
		}

		return grab
	}
	record := func(event core.Event) {
		t.Helper()

		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	// The film is asked for, taken, served, then taken again.
	asked := ask(film, noon)
	first := take(film, film.Units[0], "first", noon.Add(time.Hour), nil)
	record(first.Event(core.EventImportStarted, "", noon.Add(2*time.Hour)))
	record(core.Event{
		MediaID: film.ID, Kind: core.EventRequestChanged, Message: core.RequestChangeMessage(asked.ID, core.RequestAvailable),
		RequestID: asked.ID, At: noon.Add(3 * time.Hour),
	})
	again := take(film, film.Units[0], "again", noon.Add(4*time.Hour), nil)
	// Of the series, season 1 is asked for: its pilot is out, and one of its
	// grabs improves a file held; season 2 was not asked for.
	ask(show, noon, 1)
	pilot := take(show, show.Units[3], "pilot", noon.Add(time.Hour), nil)
	better := take(show, show.Units[3], "better", noon.Add(2*time.Hour), &core.Choice{Trigger: core.TriggerFeed, Held: &core.HeldFile{Quality: core.QualityHDTV720p}})
	other := take(show, show.Units[5], "other", noon.Add(time.Hour), nil)

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`ALTER TABLE grabs DROP COLUMN requested_at`, `ALTER TABLE grabs DROP COLUMN import_started_at`,
		`DELETE FROM schema_migrations WHERE name = '0060_grab_times.sql'`,
		`UPDATE grabs SET status = 'import_failed', import_failure = 'not_an_upgrade' WHERE release_name = 'other'`,
		`UPDATE grabs SET status = 'import_failed', import_failure = 'no_room' WHERE release_name = 'pilot'`,
		`DELETE FROM schema_migrations WHERE name = '0059_grab_unneeded.sql'`,
	} {
		if _, err := raw.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	migrated := open(t, path)
	for _, tc := range []struct {
		grab               core.Grab
		requested, started time.Time
		status             core.GrabStatus
	}{
		{grab: first, requested: noon, started: noon.Add(2 * time.Hour), status: core.GrabImported},
		{grab: again, status: core.GrabImported},
		{grab: pilot, requested: noon, status: core.GrabImportFailed},
		{grab: better, status: core.GrabImported},
		{grab: other, status: core.GrabUnneeded},
	} {
		got, err := migrated.Grab(ctx, tc.grab.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !got.RequestedAt.Equal(tc.requested) || !got.ImportStartedAt.Equal(tc.started) || got.Status != tc.status {
			t.Errorf("%s: asked for at %s, import started at %s, %s; want %s, %s, %s",
				tc.grab.ReleaseName, got.RequestedAt, got.ImportStartedAt, got.Status, tc.requested, tc.started, tc.status)
		}
	}
}
