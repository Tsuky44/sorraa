package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The tests of what a companion needs of the store (API-04, ADR 0029).

func TestMediaIsFoundByAnyOfItsNumbers(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, newMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, IMDBID: "tt0133093", Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}))
	if err != nil {
		t.Fatal(err)
	}
	show := series(t)
	show.TVDBID, show.IMDBID = 81189, "tt0903747"
	show, err = s.CreateMedia(ctx, show)
	if err != nil {
		t.Fatal(err)
	}

	for name, tt := range map[string]struct {
		kind core.MediaKind
		ref  core.TitleRef
		want int64
	}{
		"film by TMDb":           {core.MediaKindMovie, core.TitleRef{TMDBID: 603}, film.ID},
		"film by IMDb":           {core.MediaKindMovie, core.TitleRef{IMDBID: "tt0133093"}, film.ID},
		"film by IMDb, any case": {core.MediaKindMovie, core.TitleRef{IMDBID: "TT0133093"}, film.ID},
		"series by TVDB":         {core.MediaKindSeries, core.TitleRef{TVDBID: 81189}, show.ID},
		"series by IMDb":         {core.MediaKindSeries, core.TitleRef{IMDBID: "tt0903747"}, show.ID},
		"the other kind":         {core.MediaKindMovie, core.TitleRef{IMDBID: "tt0903747"}, 0},
		"an unknown number":      {core.MediaKindSeries, core.TitleRef{TVDBID: 1}, 0},
	} {
		if got, err := s.MediaIDByRef(ctx, tt.kind, tt.ref); err != nil || got != tt.want {
			t.Errorf("MediaIDByRef(%s) = %d, %v; want %d", name, got, err, tt.want)
		}
	}

	t.Run("the list is filtered by number", func(t *testing.T) {
		for name, tt := range map[string]struct {
			filter core.MediaFilter
			want   []int64
		}{
			"by TVDB":              {core.MediaFilter{TVDBID: 81189}, []int64{show.ID}},
			"by IMDb":              {core.MediaFilter{IMDBID: "tt0133093"}, []int64{film.ID}},
			"by TMDb and kind":     {core.MediaFilter{Kind: core.MediaKindSeries, TMDBID: 603}, nil},
			"by TMDb, both kinds":  {core.MediaFilter{TMDBID: 603}, []int64{film.ID}},
			"by nothing in common": {core.MediaFilter{TVDBID: 81189, IMDBID: "tt0133093"}, nil},
		} {
			got, err := s.ListMediaFiltered(ctx, tt.filter, 0, 10)
			if err != nil {
				t.Fatalf("%s: ListMediaFiltered() error = %v", name, err)
			}
			var ids []int64
			for _, media := range got {
				ids = append(ids, media.ID)
			}
			if len(ids) != len(tt.want) || (len(ids) == 1 && ids[0] != tt.want[0]) {
				t.Errorf("%s: ListMediaFiltered() = %v, want %v", name, ids, tt.want)
			}
		}
	})

	t.Run("a refresh brings in the numbers a media lacked", func(t *testing.T) {
		old := series(t)
		old.TMDBID = 77
		old, err := s.CreateMedia(ctx, old)
		if err != nil {
			t.Fatal(err)
		}
		refreshed, changes, err := old.Refresh(core.TitleMetadata{
			Kind: core.MediaKindSeries, TMDBID: 77, TVDBID: 70, IMDBID: "tt0000077", Title: "Breaking Bad",
			ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC), Seasons: []core.SeasonMetadata{
				{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Good Cop / Bad Cop"}}},
				{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
					{Number: 1, Title: "Pilot", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)},
					{Number: 2, Title: "Cat's in the Bag..."},
				}},
				{Number: 2, Title: "Season 2", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Seven Thirty-Seven"}}},
			},
		})
		if err != nil || len(changes) != 1 || changes[0].Kind != core.ChangeDetailsUpdated {
			t.Fatalf("Refresh() = %+v, %v; want the details updated and nothing else", changes, err)
		}
		if _, err := s.UpdateMedia(ctx, refreshed); err != nil {
			t.Fatal(err)
		}
		if got, err := s.MediaIDByRef(ctx, core.MediaKindSeries, core.TitleRef{TVDBID: 70}); err != nil || got != old.ID {
			t.Errorf("MediaIDByRef(the new TVDB number) = %d, %v; want %d", got, err, old.ID)
		}
	})
}

func TestARequestChangeIsRecordedWithItsDigestAndKeptOutOfTheHistory(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	request, err := s.CreateRequest(ctx, core.Request{MediaID: film.ID, RequesterName: "Ana", RequesterRef: "7", CreatedAt: time.Now()})
	if err != nil || request.StateDigest != "" {
		t.Fatalf("CreateRequest() = %+v, %v; want no digest yet", request, err)
	}
	if err := s.SetRequestDigest(ctx, request.ID, "pending;0=pending"); err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC)
	err = s.RecordRequestChange(ctx, request.ID, "available;0=available", core.Event{
		MediaID: film.ID, Kind: core.EventRequestChanged, Message: core.RequestChangeMessage(request.ID, core.RequestAvailable), At: at, RequestID: request.ID,
	})
	if err != nil {
		t.Fatalf("RecordRequestChange() error = %v", err)
	}

	if got, err := s.Request(ctx, request.ID); err != nil || got.StateDigest != "available;0=available" {
		t.Errorf("Request() = %+v, %v; want the new digest", got, err)
	}
	after, err := s.EventsAfter(ctx, 0, 10)
	if err != nil || len(after) != 2 || after[0].Kind != core.EventRequested || after[0].RequesterName != "Ana" {
		t.Fatalf("EventsAfter() = %+v, %v; want the request made first, with who made it", after, err)
	}
	for before, want := range map[int64]bool{after[1].ID: false, after[1].ID + 1: true} {
		if served, err := s.RequestServedBefore(ctx, request, before); err != nil || served != want {
			t.Errorf("RequestServedBefore(%d) = %t, %v; want %t", before, served, err, want)
		}
	}
	if change := after[1]; change.Kind != core.EventRequestChanged || change.RequestID != request.ID || change.TMDBID != 603 || change.RequesterName != "Ana" {
		t.Fatalf("EventsAfter() = %+v; want the change, with its request and the media's number", change)
	}
	if listed, err := s.Events(ctx, film.ID, 0, 10); err != nil || len(listed) != 0 {
		t.Errorf("Events() = %+v, %v; want the history of the media to leave the change out", listed, err)
	}
}

func TestAHeldFileKnowsItsRootFolderPath(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	folder, err := s.CreateRootFolder(ctx, core.RootFolder{Path: "/media/films"})
	if err != nil {
		t.Fatal(err)
	}
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveMediaFile(ctx, core.MediaFile{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, RootFolderID: folder.ID,
		Path: "The Matrix (1999)/The Matrix (1999).mkv", Quality: core.QualityUnknown,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := s.Media(ctx, film.ID)
	if err != nil || len(got.Files) != 1 {
		t.Fatalf("Media() = %+v, %v; want the one file", got, err)
	}
	if want := "/media/films/The Matrix (1999)/The Matrix (1999).mkv"; got.Files[0].AbsolutePath() != want {
		t.Errorf("AbsolutePath() = %q, want %q", got.Files[0].AbsolutePath(), want)
	}
}
