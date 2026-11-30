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

func TestUnitDecisionKeepsTheLastSearch(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	unit := film.Units[0].ID

	if _, err := s.UnitDecision(ctx, film.ID, unit); !errors.Is(err, core.ErrDecisionNotFound) {
		t.Fatalf("UnitDecision() of a unit never searched error = %v, want ErrDecisionNotFound", err)
	}

	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	nothing := core.UnitDecision{MediaID: film.ID, UnitID: unit, SearchedAt: at, Outcome: core.OutcomeNothingFound}
	if err := s.SaveUnitDecision(ctx, nothing); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UnitDecision(ctx, film.ID, unit); err != nil || !reflect.DeepEqual(got, nothing) {
		t.Errorf("UnitDecision() = %+v, %v; want %+v", got, err, nothing)
	}

	// The next search replaces the last one, reasons included.
	rejected := core.UnitDecision{
		MediaID: film.ID, UnitID: unit, SearchedAt: at.Add(time.Hour), Outcome: core.OutcomeRejected, Releases: 12,
		Candidate: &core.Candidate{
			ReleaseName: "The.Matrix.1999.720p-GRP", Indexer: "Tracker",
			Decision: core.Decision{
				Quality: core.QualityBluray720p, QualityRank: 2, QualityCount: 3, Revision: 1, Language: core.LanguageOther,
				Formats: []core.FormatMatch{{ID: 4, Name: "x265", Score: -10}}, FormatScore: -10, FileFormatScore: -10,
				Rejections: []core.Rejection{
					{Reason: core.RejectFormatScoreTooLow, Score: -10, Minimum: 0},
					{Reason: core.RejectCutoffMet, Quality: core.QualityBluray1080p, Cutoff: core.QualityBluray720p},
				},
			},
		},
	}
	if err := s.SaveUnitDecision(ctx, rejected); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UnitDecision(ctx, film.ID, unit); err != nil || !reflect.DeepEqual(got, rejected) {
		t.Errorf("UnitDecision() after a second search = %+v, %v\nwant %+v", got, err, rejected)
	}

	// A media that is gone has no decisions; one that is dropped is no error.
	if err := s.SaveUnitDecision(ctx, core.UnitDecision{MediaID: 4242, UnitID: 1, SearchedAt: at, Outcome: core.OutcomeNothingFound}); err != nil {
		t.Errorf("SaveUnitDecision() of a gone media error = %v, want nil", err)
	}
}

func TestQueuedJobAtSaysWhenASearchRuns(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	if _, queued, err := s.QueuedJobAt(ctx, "media.search", "1"); err != nil || queued {
		t.Fatalf("QueuedJobAt() with nothing queued = %v, %v; want false", queued, err)
	}
	if err := s.EnqueueJob(ctx, "media.search", "1", at); err != nil {
		t.Fatal(err)
	}
	if got, queued, err := s.QueuedJobAt(ctx, "media.search", "1"); err != nil || !queued || !got.Equal(at) {
		t.Errorf("QueuedJobAt() = %v, %v, %v; want %v", got, queued, err, at)
	}
	if _, queued, _ := s.QueuedJobAt(ctx, "media.search", "2"); queued {
		t.Error("QueuedJobAt() of another media = true, want false")
	}
}

func TestHealthIssuesAreReplacedAndKeepTheirFirstSighting(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	first := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	indexer := core.HealthIssue{
		Code: core.HealthIndexerFailing, Severity: core.HealthError, Detail: "unreachable",
		Subject: core.HealthSubject{Kind: core.SubjectIndexer, ID: 3, Name: "Tracker"}, Since: first,
	}
	space := core.HealthIssue{
		Code: core.HealthRootFolderLowSpace, Severity: core.HealthWarning, Detail: "4000 MiB free",
		Subject: core.HealthSubject{Kind: core.SubjectRootFolder, ID: 1, Name: "/media"}, Since: first,
	}
	if err := s.ReplaceHealthIssues(ctx, []core.HealthIssue{indexer, space}); err != nil {
		t.Fatal(err)
	}
	got, err := s.HealthIssues(ctx)
	if err != nil || len(got) != 2 {
		t.Fatalf("HealthIssues() = %+v, %v; want the two", got, err)
	}

	// A problem that lasts changes its detail but not the day it began; the
	// one that was solved goes.
	indexer.Detail, indexer.Since = "unauthorized", first.Add(24*time.Hour)
	if err := s.ReplaceHealthIssues(ctx, []core.HealthIssue{indexer}); err != nil {
		t.Fatal(err)
	}
	got, err = s.HealthIssues(ctx)
	indexer.Since = first
	if err != nil || !reflect.DeepEqual(got, []core.HealthIssue{indexer}) {
		t.Errorf("HealthIssues() = %+v, %v; want only the indexer, since the first sighting", got, err)
	}
}

func TestEventsOfNoMediaAreInTheHistoryWebhooksFollow(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvent(ctx, core.Event{MediaID: film.ID, Kind: core.EventGrabbed, At: at}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvent(ctx, core.Event{Kind: core.EventHealthDegraded, Message: "indexer_failing (Tracker)", At: at}); err != nil {
		t.Fatalf("RecordEvent() of an event about no media error = %v", err)
	}

	after, err := s.EventsAfter(ctx, 0, 10)
	if err != nil || len(after) != 2 {
		t.Fatalf("EventsAfter() = %+v, %v; want both events", after, err)
	}
	health := after[1]
	if health.Kind != core.EventHealthDegraded || health.MediaID != 0 || health.MediaTitle != "" || health.Message != "indexer_failing (Tracker)" {
		t.Errorf("the health event = %+v; want it about no media", health)
	}
	// The history of media does not carry it.
	if listed, err := s.Events(ctx, 0, 0, 10); err != nil || len(listed) != 1 || listed[0].Kind != core.EventGrabbed {
		t.Errorf("Events() = %+v, %v; want only the grab", listed, err)
	}
}

func TestWantedUnitsAreWhatNoFileHoldsAndWhatHoldsTooLittle(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	today := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	// Units of the series: the specials season, its episode, season 1, its
	// two episodes (only the pilot has aired), season 2 and its episode.
	pilot := show.Units[3]

	missing, err := s.MissingUnits(ctx, core.WantedFilter{}, today, 0, 0, 10)
	if err != nil || len(missing) != 2 {
		t.Fatalf("MissingUnits() = %+v, %v; want the film and the pilot", missing, err)
	}
	if missing[0].UnitID != film.Units[0].ID || missing[1].UnitID != pilot.ID || missing[1].Title != "Pilot" ||
		missing[0].VersionID != film.Versions[0].ID || missing[0].QualityProfileID == 0 {
		t.Errorf("MissingUnits() = %+v; want the film then the pilot, with version and profile", missing)
	}

	// A file held takes the unit out of the missing ones and puts it in the
	// held ones, with its quality.
	file, err := s.SaveMediaFile(ctx, core.MediaFile{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, RootFolderID: 1, Path: "The Matrix (1999)/The Matrix.mkv",
		Size: 1 << 30, Quality: core.QualityBluray720p, ImportedAt: today,
	})
	if err != nil {
		t.Fatal(err)
	}
	if missing, err = s.MissingUnits(ctx, core.WantedFilter{}, today, 0, 0, 10); err != nil || len(missing) != 1 || missing[0].UnitID != pilot.ID {
		t.Errorf("MissingUnits() after the film was imported = %+v, %v; want the pilot", missing, err)
	}
	held, err := s.HeldUnits(ctx, core.WantedFilter{}, 0, 10)
	if err != nil || len(held) != 1 || held[0].FileID != file.ID || held[0].Held != core.QualityBluray720p || held[0].MediaTitle != "The Matrix" {
		t.Errorf("HeldUnits() = %+v, %v; want the file of the film at 720p", held, err)
	}
	if held, err = s.HeldUnits(ctx, core.WantedFilter{Kind: core.MediaKindSeries}, 0, 10); err != nil || len(held) != 0 {
		t.Errorf("HeldUnits(series) = %+v, %v; want none", held, err)
	}
	if held, err = s.HeldUnits(ctx, core.WantedFilter{}, file.ID, 10); err != nil || len(held) != 0 {
		t.Errorf("HeldUnits() after the file = %+v, %v; want none", held, err)
	}

	// Not monitored, not wanted.
	if err := s.SetMediaMonitored(ctx, show.ID, false); err != nil {
		t.Fatal(err)
	}
	if missing, err = s.MissingUnits(ctx, core.WantedFilter{}, today, 0, 0, 10); err != nil || len(missing) != 0 {
		t.Errorf("MissingUnits() with the series unmonitored = %+v, %v; want none", missing, err)
	}

	// What the last search said comes with the unit.
	if err := s.SaveUnitDecision(ctx, core.UnitDecision{MediaID: show.ID, UnitID: pilot.ID, SearchedAt: today, Outcome: core.OutcomeRejected}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMediaMonitored(ctx, show.ID, true); err != nil {
		t.Fatal(err)
	}
	missing, err = s.MissingUnits(ctx, core.WantedFilter{MediaID: show.ID}, today, 0, 0, 10)
	if err != nil || len(missing) != 1 || missing[0].LastOutcome != core.OutcomeRejected || !missing[0].LastSearchAt.Equal(today) {
		t.Errorf("MissingUnits() = %+v, %v; want the pilot with its last search", missing, err)
	}
}
