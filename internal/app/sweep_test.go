package app_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// answeredSearch is the outcome of a search that an indexer answered.
func answeredSearch(releases ...app.FoundRelease) app.ReleaseSearch {
	return app.ReleaseSearch{Indexers: []app.IndexerResult{{}}, Releases: releases}
}

func TestSweepLooksForWhatIsOutWithBackoff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	released := mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: noon.AddDate(-1, 0, 0)}, noon)
	film, err := db.CreateMedia(ctx, released)
	if err != nil {
		t.Fatal(err)
	}
	unreleased, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 604, Title: "Soon", ReleaseDate: noon.AddDate(0, 1, 0)}, noon))
	if err != nil {
		t.Fatal(err)
	}
	unit, version := film.Units[0].ID, film.Versions[0].ID

	const hash = "1111111111111111111111111111111111111111"
	finder := &fakeFinder{search: answeredSearch()}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", MovieCategory: "films"}}}
	now := &clock{at: noon}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, logger)
	sweeper := app.NewSweeper(grabs, db, db, now.now, logger)

	sweep := func(wantAsked int, key string) {
		t.Helper()
		finder.asked = nil
		if err := sweeper.SweepJob(ctx, key); err != nil {
			t.Fatalf("SweepJob(%q) error = %v", key, err)
		}
		if len(finder.asked) != wantAsked {
			t.Fatalf("at %s: %d searches %+v, want %d", now.at.Format(time.RFC3339), len(finder.asked), finder.asked, wantAsked)
		}
	}
	state := func() core.UnitSearch {
		t.Helper()
		searches, err := db.UnitSearches(ctx, film.ID)
		if err != nil {
			t.Fatal(err)
		}

		return searches[unit]
	}

	// First pass: the film that is out is looked for, the one to come is not.
	sweep(1, "")
	if got := finder.asked[0]; got != (app.ReleaseSearchRequest{MediaID: film.ID, UnitID: unit, VersionID: version}) {
		t.Errorf("searched %+v, want the film", got)
	}
	if s := state(); s.Attempts != 1 || !s.NextAt.Equal(noon.Add(time.Hour)) {
		t.Errorf("after the first attempt: %+v, want 1 attempt and a wait of an hour", s)
	}
	events, err := db.Events(ctx, film.ID, 0, 10)
	if err != nil || len(events) != 1 || events[0].Kind != core.EventSearched || events[0].UnitID != unit ||
		!strings.HasPrefix(events[0].Message, "recherche planifiée, manquant (tentative 1)") ||
		!strings.Contains(events[0].Message, "release non disponible au téléchargement, nouvelle tentative après le "+noon.Add(time.Hour).UTC().Format(time.RFC3339)) {
		t.Fatalf("events = %+v, %v; want one search with its reason", events, err)
	}
	if untouched, err := db.UnitSearches(ctx, unreleased.ID); err != nil || len(untouched) != 0 {
		t.Errorf("a film not out has searches %+v, %v", untouched, err)
	}

	// The wait is kept, also by a new sweeper: it is in the database.
	now.at = noon.Add(59 * time.Minute)
	sweeper = app.NewSweeper(grabs, db, db, now.now, logger)
	sweep(0, "")

	// Then 6 hours, then a day.
	now.at = noon.Add(time.Hour)
	sweep(1, "")
	if s := state(); s.Attempts != 2 || !s.NextAt.Equal(now.at.Add(6*time.Hour)) {
		t.Errorf("after the second attempt: %+v", s)
	}

	// A feed that dropped releases ignores the waits.
	now.at = now.at.Add(time.Minute)
	sweep(0, "")
	sweep(1, app.SweepGapKey)
	events, _ = db.Events(ctx, film.ID, 0, 10)
	if len(events) != 3 || !strings.HasPrefix(events[0].Message, "trou dans le flux, manquant (tentative 3)") {
		t.Errorf("events = %+v; want the third attempt to say why it ran", events)
	}

	// Indexers that cannot be asked are no attempt of the unit's.
	finder.search = app.ReleaseSearch{Indexers: []app.IndexerResult{{Failure: core.IndexerFailureLimited}}}
	now.at = now.at.AddDate(0, 0, 3)
	sweep(1, "")
	if s := state(); s.Attempts != 3 {
		t.Errorf("a search nobody answered counted: %+v", s)
	}

	// Found: it is taken and the memory is cleared.
	finder.search = answeredSearch(app.FoundRelease{
		ID: "r", MediaID: film.ID, MediaKind: core.MediaKindMovie, UnitID: unit, VersionID: version, Indexer: "Tracker",
		Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "The.Matrix", DownloadURL: "magnet:?xt=urn:btih:" + hash},
		Decision: core.Decision{Accepted: true},
	})
	sweep(1, "")
	if s := state(); s.Attempts != 0 || len(clients.sent) != 1 {
		t.Errorf("after the find: %+v, %d sent; want a clean memory and one download", s, len(clients.sent))
	}

	// It is under way: no more searches.
	sweep(0, "")
}

// A season pack found by the search of one episode holds the others: they
// are not looked for again, in the same pass or the next ones, and the pack
// is not taken once per episode.
func TestSweepTakesASeasonPackOnceForAllItsEpisodes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	aired := noon.AddDate(-1, 0, 0)
	show, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1, Title: "Code Lyoko", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "One", ReleaseDate: aired},
			{Number: 2, Title: "Two", ReleaseDate: aired},
			{Number: 3, Title: "Three", ReleaseDate: aired},
		}}},
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	version := show.Versions[0].ID

	// Every episode, looked for, finds the pack of its season.
	const hash = "1111111111111111111111111111111111111111"
	byUnit := map[int64]app.ReleaseSearch{}
	var first int64
	for _, unit := range show.Units {
		if unit.Kind != core.UnitKindEpisode {
			continue
		}
		if first == 0 {
			first = unit.ID
		}
		byUnit[unit.ID] = answeredSearch(app.FoundRelease{
			ID: "pack", MediaID: show.ID, MediaKind: core.MediaKindSeries, UnitID: unit.ID, VersionID: version, Indexer: "Tracker",
			Release: core.Release{
				IndexerID: 1, Protocol: core.DownloadTorrent, Name: "Code.Lyoko.S01.Complete.1080p.WEB.H264-GRP",
				DownloadURL: "magnet:?xt=urn:btih:" + hash,
			},
			Decision: core.Decision{Accepted: true},
		})
	}
	finder := &fakeFinder{byUnit: byUnit}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", SeriesCategory: "series"}}}
	now := &clock{at: noon}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, logger)
	sweeper := app.NewSweeper(grabs, db, db, now.now, logger)

	// The first episode is looked for; the pack it finds holds the two
	// others, which the pass then leaves alone.
	if err := sweeper.SweepJob(ctx, ""); err != nil {
		t.Fatalf("SweepJob() error = %v", err)
	}
	if len(finder.asked) != 1 || finder.asked[0].UnitID != first || len(clients.sent) != 1 {
		t.Fatalf("first pass searched %+v and sent %d downloads; want the first episode looked for and the pack taken once",
			finder.asked, len(clients.sent))
	}

	// While the pack is under way, the next passes leave the season alone.
	finder.asked = nil
	now.at = now.at.Add(app.SweepInterval)
	if err := sweeper.SweepJob(ctx, ""); err != nil {
		t.Fatalf("SweepJob() error = %v", err)
	}
	if len(finder.asked) != 0 {
		t.Errorf("next pass searched %+v; want nothing, the pack holds every episode", finder.asked)
	}
	if active, err := db.Grabs(ctx, show.ID, 0, true, 10); err != nil || len(active) != 1 {
		t.Errorf("active grabs = %+v, %v; want the pack once", active, err)
	}
}

func TestSearchUnitJobLooksForANewEpisodeOnceOut(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	show, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1, Title: "Show", ReleaseDate: noon.AddDate(-1, 0, 0),
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "S1", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "One", ReleaseDate: noon.Add(-time.Hour)}}}},
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	episode := show.Units[1]

	finder := &fakeFinder{search: answeredSearch()}
	now := &clock{at: noon}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	grabs := app.NewGrabs(finder, magnets{}, &fakeClients{}, db, db, storedLibrary{db}, now.now, logger)
	sweeper := app.NewSweeper(grabs, db, db, now.now, logger)

	// Queued for a date still to come, it waits for it.
	if err := app.QueueUnitSearch(ctx, db, show.ID, episode.ID, noon.Add(2*time.Hour), noon); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NextDueJob(ctx, noon); err == nil {
		t.Errorf("the search of an episode not out is due")
	}
	job, err := db.NextDueJob(ctx, noon.Add(2*time.Hour))
	if err != nil || job.Kind != app.JobSearchUnit {
		t.Fatalf("job = %+v, %v; want the search of the unit", job, err)
	}

	for _, key := range []string{job.Key, "x", "1:x", "4242:1"} {
		if err := sweeper.SearchUnitJob(ctx, key); err != nil {
			t.Errorf("SearchUnitJob(%q) error = %v", key, err)
		}
	}
	if len(finder.asked) != 1 || finder.asked[0].UnitID != episode.ID {
		t.Errorf("searched %+v, want the episode once", finder.asked)
	}
	events, err := db.Events(ctx, show.ID, 0, 10)
	if err != nil || len(events) != 1 || !strings.HasPrefix(events[0].Message, "nouvel épisode, manquant (tentative 1)") {
		t.Errorf("events = %+v, %v; want the reason to be the new episode", events, err)
	}
}
