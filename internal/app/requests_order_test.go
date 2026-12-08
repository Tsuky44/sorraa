package app_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// splitShow is Blue Box at a smaller scale: TMDb airs one season of five
// episodes, which its "Seasons" group splits into three and two, as
// streaming platforms do (ADR 0070).
var splitShow = func() core.TitleMetadata {
	aired := time.Date(2024, 10, 3, 0, 0, 0, 0, time.UTC)
	season := core.SeasonMetadata{Number: 1, Title: "Season 1"}
	group := core.EpisodeGroup{ID: "seasons", Name: "Seasons"}
	for episode := 1; episode <= 5; episode++ {
		season.Episodes = append(season.Episodes, core.EpisodeMetadata{Number: episode, ReleaseDate: aired})
		number, inSeason := 1, episode
		if episode > 3 {
			number, inSeason = 2, episode-3
		}
		group.Entries = append(group.Entries, core.EpisodeMapping{GroupSeason: number, GroupEpisode: inSeason, Season: 1, Episode: episode})
	}

	return core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 207347, Title: "Blue Box",
		Seasons:       []core.SeasonMetadata{{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1}}}, season},
		EpisodeGroups: []core.EpisodeGroup{group}, EpisodeGroupsRead: true,
	}
}()

func splitGroup() *string {
	group := "seasons"

	return &group
}

func TestARequestInTheOrderOfAGroupAsksForTheEpisodesItPutsInTheSeason(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, created, err := f.requests.Create(ctx, app.NewRequest{
		Kind: core.MediaKindSeries, TMDBID: 207347, Seasons: []int{2}, EpisodeGroupID: splitGroup(), RequesterName: "Ana",
	})
	if err != nil || !created {
		t.Fatalf("Create() = %+v, %v, %v, want a new request", view, created, err)
	}

	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	if media.EpisodeGroupID != "seasons" {
		t.Errorf("episode order = %q, want the group the request numbered its seasons in", media.EpisodeGroupID)
	}
	// Season 2 of the group is the last two aired episodes, not the whole
	// aired season; the aired season is watched while one of them is.
	want := map[string]bool{"s0": false, "s0e1": false, "s1": true, "s1e1": false, "s1e2": false, "s1e3": false, "s1e4": true, "s1e5": true}
	if got := f.units(ctx, t, view.MediaID); !reflect.DeepEqual(got, want) {
		t.Errorf("monitoring = %v, want %v", got, want)
	}
	if want := []queuedJob{{app.JobSearchMedia, strconv.FormatInt(view.MediaID, 10) + ":2", now}}; !reflect.DeepEqual(f.queue.jobs, want) {
		t.Errorf("queued jobs = %v, want the search of season 2 only", f.queue.jobs)
	}
	if got := view.Progress.Seasons; len(got) != 1 || got[0].Season != 2 || got[0].Total != 2 || !got[0].Monitored {
		t.Errorf("progress = %+v, want season 2 of two monitored episodes", got)
	}

	t.Run("the availability numbers the seasons in the same order", func(t *testing.T) {
		got, err := f.requests.Availability(ctx, app.AvailabilityAsk{Kind: core.MediaKindSeries, Ref: core.TitleRef{TMDBID: 207347}})
		if err != nil {
			t.Fatal(err)
		}
		var numbers []int
		for _, season := range got.Seasons {
			numbers = append(numbers, season.Season)
		}
		if want := []int{0, 1, 2}; !slices.Equal(numbers, want) {
			t.Errorf("seasons = %v, want %v", numbers, want)
		}
		if got.Media == nil || got.Media.EpisodeGroupID != "seasons" {
			t.Errorf("media = %+v, want the series and the group it follows", got.Media)
		}
	})
}

func TestARequestWithoutAnOrderKeepsTheOneTheSeriesHas(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	// TMDb airs one season: without the group, there is no season 2.
	if _, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 207347, Seasons: []int{2}, RequesterName: "Ana"}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("Create() of season 2 in the aired order error = %v, want ErrInvalid", err)
	}
	first, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 207347, Seasons: []int{1}, EpisodeGroupID: splitGroup(), RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	// A later request that says no order keeps the group.
	second, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 207347, Seasons: []int{2}, RequesterName: "Bo"})
	if err != nil {
		t.Fatalf("Create() of season 2 once the series follows the group error = %v", err)
	}
	media, err := f.db.Media(ctx, first.MediaID)
	if err != nil || media.EpisodeGroupID != "seasons" || second.Progress.Seasons[0].Total != 2 {
		t.Errorf("media follows %q, season 2 = %+v, %v, want the group kept", media.EpisodeGroupID, second.Progress.Seasons, err)
	}
}

func TestARequestInAnOrderTheSeriesLacksIsInvalid(t *testing.T) {
	t.Parallel()
	f := newRequests(t)

	unknown := "dvd"
	_, _, err := f.requests.Create(context.Background(), app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 207347, Seasons: []int{1}, EpisodeGroupID: &unknown, RequesterName: "Ana"})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Create() in an unknown group error = %v, want ErrInvalid", err)
	}
}

func TestRemovingASeasonOfTheGroupLeavesTheOtherEpisodesOfTheAiredSeason(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 207347, Seasons: []int{1, 2}, EpisodeGroupID: splitGroup(), RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	removal := app.NewLibraryRemoval(f.db, &fakeRemover{})
	if _, err := removal.RemoveSeason(ctx, view.MediaID, 2, false); err != nil {
		t.Fatalf("RemoveSeason(2) error = %v", err)
	}

	want := map[string]bool{"s0": false, "s0e1": false, "s1": true, "s1e1": true, "s1e2": true, "s1e3": true, "s1e4": false, "s1e5": false}
	if got := f.units(ctx, t, view.MediaID); !reflect.DeepEqual(got, want) {
		t.Errorf("monitoring = %v, want %v", got, want)
	}
	if got, err := f.requests.Request(ctx, view.ID); err != nil || !slices.Equal(got.Seasons, []int{1}) {
		t.Errorf("Request() = %+v, %v, want the request without season 2", got.Seasons, err)
	}
}
