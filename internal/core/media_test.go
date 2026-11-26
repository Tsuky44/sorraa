package core_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestNewMedia(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	release := date(1999, 3, 31)
	defaultVersion := []core.Version{{Name: core.DefaultVersionName}}

	tests := []struct {
		name    string
		meta    core.TitleMetadata
		want    core.Media
		wantErr error
	}{
		{
			name: "a film becomes one monitored movie unit in the default version",
			meta: core.TitleMetadata{
				Kind: core.MediaKindMovie, TMDBID: 603, Title: " The Matrix ", OriginalTitle: "The Matrix", ReleaseDate: release,
			},
			want: core.Media{
				Kind: core.MediaKindMovie, Title: "The Matrix", OriginalTitle: "The Matrix", Year: 1999,
				TMDBID: 603, Monitored: true, AddedAt: now.UTC(),
				Units:    []core.Unit{{Kind: core.UnitKindMovie, Title: "The Matrix", ReleaseDate: release, Monitored: true}},
				Versions: defaultVersion,
			},
		},
		{
			name: "an unknown release date leaves the year at zero",
			meta: core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 1, Title: "Untitled"},
			want: core.Media{
				Kind: core.MediaKindMovie, Title: "Untitled", TMDBID: 1, Monitored: true, AddedAt: now.UTC(),
				Units:    []core.Unit{{Kind: core.UnitKindMovie, Title: "Untitled", Monitored: true}},
				Versions: defaultVersion,
			},
		},
		{
			name: "a series becomes its seasons, each followed by its episodes, in number order",
			meta: core.TitleMetadata{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: date(2008, 1, 20),
				Seasons: []core.SeasonMetadata{
					{Number: 2, Title: "Season 2", ReleaseDate: date(2009, 3, 8), Episodes: []core.EpisodeMetadata{
						{Number: 1, Title: "Seven Thirty-Seven", ReleaseDate: date(2009, 3, 8)},
					}},
					{Number: 1, Title: "Season 1", ReleaseDate: date(2008, 1, 20), Episodes: []core.EpisodeMetadata{
						{Number: 2, Title: "Cat's in the Bag...", ReleaseDate: date(2008, 1, 27)},
						{Number: 1, Title: "Pilot", ReleaseDate: date(2008, 1, 20)},
					}},
				},
			},
			want: core.Media{
				Kind: core.MediaKindSeries, Title: "Breaking Bad", Year: 2008, TMDBID: 1396, Monitored: true, AddedAt: now.UTC(),
				Units: []core.Unit{
					{Kind: core.UnitKindSeason, SeasonNumber: 1, Title: "Season 1", ReleaseDate: date(2008, 1, 20), Monitored: true},
					{Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1, Title: "Pilot", ReleaseDate: date(2008, 1, 20), Monitored: true},
					{Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "Cat's in the Bag...", ReleaseDate: date(2008, 1, 27), Monitored: true},
					{Kind: core.UnitKindSeason, SeasonNumber: 2, Title: "Season 2", ReleaseDate: date(2009, 3, 8), Monitored: true},
					{Kind: core.UnitKindEpisode, SeasonNumber: 2, EpisodeNumber: 1, Title: "Seven Thirty-Seven", ReleaseDate: date(2009, 3, 8), Monitored: true},
				},
				Versions: defaultVersion,
			},
		},
		{
			name: "the specials of a series (season 0) are kept but not monitored",
			meta: core.TitleMetadata{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad",
				Seasons: []core.SeasonMetadata{
					{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Good Cop / Bad Cop"}}},
				},
			},
			want: core.Media{
				Kind: core.MediaKindSeries, Title: "Breaking Bad", TMDBID: 1396, Monitored: true, AddedAt: now.UTC(),
				Units: []core.Unit{
					{Kind: core.UnitKindSeason, Title: "Specials"},
					{Kind: core.UnitKindEpisode, EpisodeNumber: 1, Title: "Good Cop / Bad Cop"},
				},
				Versions: defaultVersion,
			},
		},
		{
			name: "a series announced without any season yet has no unit",
			meta: core.TitleMetadata{Kind: core.MediaKindSeries, TMDBID: 9, Title: "Announced"},
			want: core.Media{
				Kind: core.MediaKindSeries, Title: "Announced", TMDBID: 9, Monitored: true, AddedAt: now.UTC(),
				Units: []core.Unit{}, Versions: defaultVersion,
			},
		},
		{
			name:    "a title without a title is refused",
			meta:    core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "  "},
			wantErr: core.ErrInvalid,
		},
		{
			name:    "a title without a TMDb id is refused",
			meta:    core.TitleMetadata{Kind: core.MediaKindMovie, Title: "The Matrix"},
			wantErr: core.ErrInvalid,
		},
		{
			name:    "an unknown kind is refused",
			meta:    core.TitleMetadata{Kind: "book", TMDBID: 1, Title: "Dune"},
			wantErr: core.ErrInvalid,
		},
		{
			name: "a film with seasons is refused",
			meta: core.TitleMetadata{
				Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", Seasons: []core.SeasonMetadata{{Number: 1}},
			},
			wantErr: core.ErrInvalid,
		},
		{
			name: "a season listed twice is refused",
			meta: core.TitleMetadata{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad",
				Seasons: []core.SeasonMetadata{{Number: 1}, {Number: 1}},
			},
			wantErr: core.ErrInvalid,
		},
		{
			name: "an episode listed twice in a season is refused",
			meta: core.TitleMetadata{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad",
				Seasons: []core.SeasonMetadata{{Number: 1, Episodes: []core.EpisodeMetadata{{Number: 3}, {Number: 3}}}},
			},
			wantErr: core.ErrInvalid,
		},
		{
			name: "a negative season number is refused",
			meta: core.TitleMetadata{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad",
				Seasons: []core.SeasonMetadata{{Number: -1}},
			},
			wantErr: core.ErrInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := core.NewMedia(tt.meta, now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewMedia() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if !equalMedia(got, tt.want) {
				t.Errorf("NewMedia() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestNewMediaLeavesItsInputUntouched(t *testing.T) {
	t.Parallel()

	meta := core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad",
		Seasons: []core.SeasonMetadata{{Number: 2}, {Number: 1}},
	}
	if _, err := core.NewMedia(meta, time.Now()); err != nil {
		t.Fatal(err)
	}
	if meta.Seasons[0].Number != 2 {
		t.Errorf("NewMedia() reordered the seasons of its input: %+v", meta.Seasons)
	}
}

func equalMedia(a, b core.Media) bool {
	if len(a.Units) != len(b.Units) || len(a.Versions) != len(b.Versions) {
		return false
	}
	for i := range a.Units {
		if a.Units[i] != b.Units[i] {
			return false
		}
	}
	for i := range a.Versions {
		if a.Versions[i] != b.Versions[i] {
			return false
		}
	}
	a.Units, b.Units, a.Versions, b.Versions = nil, nil, nil, nil

	return a.ID == b.ID && a.Kind == b.Kind && a.Title == b.Title && a.OriginalTitle == b.OriginalTitle &&
		a.Year == b.Year && a.Overview == b.Overview && a.PosterPath == b.PosterPath && a.TMDBID == b.TMDBID &&
		a.Monitored == b.Monitored && a.AddedAt.Equal(b.AddedAt)
}

func TestAbsolutePathPutsAFileUnderItsRootFolder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, root, path, want string
	}{
		{"a Unix root", "/media/tv", "Breaking Bad/Season 01/S01E01.mkv", "/media/tv/Breaking Bad/Season 01/S01E01.mkv"},
		{"a root with a trailing slash", "/media/tv/", "a.mkv", "/media/tv/a.mkv"},
		{"a Windows root keeps its backslashes", `D:\Series`, "Show/Season 01/a.mkv", `D:\Series\Show\Season 01\a.mkv`},
		{"no root folder, no absolute path", "", "a.mkv", ""},
		{"no path, no absolute path", "/media/tv", "", ""},
	}
	for _, tt := range tests {
		if got := (core.MediaFile{RootPath: tt.root, Path: tt.path}).AbsolutePath(); got != tt.want {
			t.Errorf("%s: AbsolutePath() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNewMediaKeepsTheStatusOfASeriesOnly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		kind   core.MediaKind
		status core.SeriesStatus
		want   core.SeriesStatus
	}{
		{name: "an ended series", kind: core.MediaKindSeries, status: core.SeriesStatusEnded, want: core.SeriesStatusEnded},
		{name: "a canceled series", kind: core.MediaKindSeries, status: core.SeriesStatusCanceled, want: core.SeriesStatusCanceled},
		{name: "a series that goes on", kind: core.MediaKindSeries, status: core.SeriesStatusContinuing, want: core.SeriesStatusContinuing},
		{name: "a series whose source does not say", kind: core.MediaKindSeries},
		{name: "a status the library does not know is none", kind: core.MediaKindSeries, status: "paused"},
		{name: "a film has none", kind: core.MediaKindMovie, status: core.SeriesStatusEnded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			media, err := core.NewMedia(core.TitleMetadata{Kind: tt.kind, TMDBID: 1, Title: "Title", SeriesStatus: tt.status}, date(2026, 11, 26))
			if err != nil {
				t.Fatalf("NewMedia() error = %v", err)
			}
			if media.SeriesStatus != tt.want {
				t.Errorf("NewMedia() series status = %q, want %q", media.SeriesStatus, tt.want)
			}
		})
	}
}
