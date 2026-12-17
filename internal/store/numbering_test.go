package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func animeSeries(t *testing.T) core.Media {
	t.Helper()

	return newMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1429, Title: "Attack on Titan", OriginalTitle: "Shingeki no Kyojin",
		ReleaseDate:       time.Date(2013, 4, 7, 0, 0, 0, 0, time.UTC),
		AlternativeTitles: []string{"L'Attaque des Titans", "attack on titan", "AoT"},
		EpisodeGroups: []core.EpisodeGroup{{ID: "prod", Name: "Production order", Entries: []core.EpisodeMapping{
			{GroupSeason: 1, GroupEpisode: 1, Season: 1, Episode: 1},
			{GroupSeason: 2, GroupEpisode: 1, Season: 1, Episode: 2},
		}}},
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "To You"}, {Number: 2, Title: "That Day"}}}},
	})
}

func TestNumberingRoundTrips(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateMedia(ctx, animeSeries(t))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Media(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.EpisodeGroups, animeSeries(t).EpisodeGroups) || got.EpisodeGroupID != "" {
		t.Errorf("EpisodeGroups = %+v (chosen %q)", got.EpisodeGroups, got.EpisodeGroupID)
	}
}

func TestAliasesAddedByHandJoinTheTitlesReleasesAreRecognisedBy(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	created, err := s.CreateMedia(ctx, animeSeries(t))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.AddAlias(ctx, created.ID, "Titans"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAlias(ctx, created.ID, "titans"); err != nil {
		t.Fatalf("adding an alias twice: %v", err)
	}
	got, _ := s.Media(ctx, created.ID)
	if want := []string{"Titans"}; !reflect.DeepEqual(got.Aliases, want) {
		t.Errorf("Aliases = %v, want %v", got.Aliases, want)
	}
	titles, err := s.MediaTitles(ctx)
	if err != nil || len(titles) != 1 || !slices.Contains(titles[0].AlternativeTitles, "Titans") || !slices.Contains(titles[0].AlternativeTitles, "AoT") {
		t.Errorf("MediaTitles() = %+v, %v; want the alias beside the titles of the source", titles, err)
	}

	if removed, err := s.RemoveAlias(ctx, created.ID, "AoT"); err != nil || removed {
		t.Errorf("RemoveAlias(source title) = %v, %v; want it kept", removed, err)
	}
	if removed, err := s.RemoveAlias(ctx, created.ID, "titans"); err != nil || !removed {
		t.Errorf("RemoveAlias(by hand) = %v, %v", removed, err)
	}
	if err := s.AddAlias(ctx, 99, "x"); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("AddAlias(unknown media) error = %v", err)
	}
}

func TestEpisodeOrderIsKeptWhileTheSourceListsTheGroup(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	created, err := s.CreateMedia(ctx, animeSeries(t))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SetEpisodeOrder(ctx, created.ID, "nope"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetEpisodeOrder(unknown group) error = %v", err)
	}
	if err := s.SetEpisodeOrder(ctx, 99, ""); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("SetEpisodeOrder(unknown media) error = %v", err)
	}
	if err := s.SetEpisodeOrder(ctx, created.ID, "prod"); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceEpisodeGroups(ctx, created.ID, animeSeries(t).EpisodeGroups); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Media(ctx, created.ID); got.EpisodeGroupID != "prod" {
		t.Errorf("EpisodeGroupID = %q after a refresh that lists it, want prod", got.EpisodeGroupID)
	}

	// The source drops the group: the series is numbered as aired again.
	if err := s.ReplaceEpisodeGroups(ctx, created.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Media(ctx, created.ID); got.EpisodeGroupID != "" || len(got.EpisodeGroups) != 0 {
		t.Errorf("EpisodeGroupID = %q, groups %v after the group went", got.EpisodeGroupID, got.EpisodeGroups)
	}
}

func TestEpisodeJoinsAreKeptPerSeason(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	created, err := s.CreateMedia(ctx, animeSeries(t))
	if err != nil {
		t.Fatal(err)
	}

	// Evidence records a join; it never replaces what is recorded.
	if err := s.AddEpisodeJoins(ctx, created.ID, []core.JoinedSeason{{Season: 1, Per: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddEpisodeJoins(ctx, created.ID, []core.JoinedSeason{{Season: 1, Per: 3}, {Season: 2, Per: 2}}); err != nil {
		t.Fatal(err)
	}
	// The user takes a join back.
	if err := s.SetEpisodeJoin(ctx, created.ID, core.JoinedSeason{Season: 2, Per: 1}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Media(ctx, created.ID)
	if want := []core.JoinedSeason{{Season: 1, Per: 2}, {Season: 2, Per: 1}}; err != nil || !reflect.DeepEqual(got.Joins, want) {
		t.Errorf("Media().Joins = %+v, %v; want %+v", got.Joins, err, want)
	}

	if err := s.SetEpisodeJoin(ctx, 99, core.JoinedSeason{Season: 1, Per: 2}); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("SetEpisodeJoin(unknown media) error = %v, want %v", err, core.ErrMediaNotFound)
	}
}
