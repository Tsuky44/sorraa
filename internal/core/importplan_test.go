package core_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestMapPath(t *testing.T) {
	t.Parallel()

	mappings := []core.PathMapping{
		{DownloadClientID: 1, Remote: "/downloads", Local: `D:\Torrents`},
		{DownloadClientID: 1, Remote: "/downloads/series", Local: `E:\Series`},
		{DownloadClientID: 2, Remote: `C:\Users\qbit\Downloads`, Local: "/mnt/seedbox"},
		{DownloadClientID: 3, Remote: "/data", Local: "/mnt/nas/data"},
	}
	tests := []struct {
		name     string
		clientID int64
		remote   string
		want     string
	}{
		{"a mapped folder", 1, "/downloads/The.Matrix.1999/file.mkv", `D:\Torrents\The.Matrix.1999\file.mkv`},
		{"the longest prefix wins", 1, "/downloads/series/Breaking.Bad.S01", `E:\Series\Breaking.Bad.S01`},
		{"the mapped folder itself", 1, "/downloads/", `D:\Torrents`},
		{"a prefix that is not a folder of the path", 1, "/downloads-old/x", "/downloads-old/x"},
		{"a client on Windows seen from Linux, whatever the case", 2, `c:\users\QBIT\downloads\Film\a.mkv`, "/mnt/seedbox/Film/a.mkv"},
		{"another client", 3, "/data/films/x.mkv", "/mnt/nas/data/films/x.mkv"},
		{"a client without mapping", 4, "/downloads/x", "/downloads/x"},
		{"a path outside every mapping", 3, "/elsewhere/x", "/elsewhere/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := core.MapPath(mappings, tt.clientID, tt.remote); got != tt.want {
				t.Errorf("MapPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewPathMapping(t *testing.T) {
	t.Parallel()

	got, err := core.NewPathMapping(1, " /downloads/ ", ` D:\Torrents\ `)
	if want := (core.PathMapping{DownloadClientID: 1, Remote: "/downloads", Local: `D:\Torrents`}); err != nil || got != want {
		t.Errorf("NewPathMapping() = %+v, %v; want %+v", got, err, want)
	}
	if root, err := core.NewPathMapping(1, "/", "/mnt"); err != nil || root.Remote != "/" {
		t.Errorf("NewPathMapping(root) = %+v, %v; want the root kept", root, err)
	}
	for name, args := range map[string][3]string{
		"no client":         {"0", "/downloads", "/mnt"},
		"no remote path":    {"1", " ", "/mnt"},
		"no local path":     {"1", "/downloads", ""},
		"a relative remote": {"1", "downloads", "/mnt"},
		"a relative local":  {"1", "/downloads", "mnt"},
	} {
		clientID := int64(1)
		if args[0] == "0" {
			clientID = 0
		}
		if _, err := core.NewPathMapping(clientID, args[1], args[2]); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("NewPathMapping(%s) error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestMatchFilesOfAFilm(t *testing.T) {
	t.Parallel()

	film := core.Media{Kind: core.MediaKindMovie, Title: "The Matrix", Units: []core.Unit{{ID: 10, Kind: core.UnitKindMovie}}}
	files := []core.CandidateFile{
		{Path: "The.Matrix.1999/sample/the.matrix.sample.mkv", Size: 40 << 20},
		{Path: "The.Matrix.1999/the.matrix.1999.1080p.mkv", Size: 8 << 30},
		{Path: "The.Matrix.1999/extras/making.of.mkv", Size: 1 << 30},
		{Path: "The.Matrix.1999/the.matrix.nfo", Size: 2 << 10},
		{Path: "The.Matrix.1999/Subs/french.srt", Size: 80 << 10},
	}

	matches, skipped := core.MatchFiles(film, 0, core.ReleaseInfo{}, files)
	if len(matches) != 1 || matches[0].File.Path != "The.Matrix.1999/the.matrix.1999.1080p.mkv" || len(matches[0].Units) != 1 || matches[0].Units[0].ID != 10 {
		t.Errorf("MatchFiles() = %+v, want the largest video as the film", matches)
	}
	want := []core.SkippedFile{
		{Path: "The.Matrix.1999/sample/the.matrix.sample.mkv", Reason: core.SkipSample},
		{Path: "The.Matrix.1999/extras/making.of.mkv", Reason: core.SkipExtra},
		{Path: "The.Matrix.1999/the.matrix.nfo", Reason: core.SkipNotVideo},
		{Path: "The.Matrix.1999/Subs/french.srt", Reason: core.SkipNotVideo},
	}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("MatchFiles() skipped %+v\nwant %+v", skipped, want)
	}

	if matches, skipped := core.MatchFiles(film, 0, core.ReleaseInfo{}, files[3:]); len(matches) != 0 || len(skipped) != 2 {
		t.Errorf("MatchFiles(no video) = %+v, %+v; want nothing matched", matches, skipped)
	}
}

func TestMatchFilesOfAFilmLeavesEpisodesAlone(t *testing.T) {
	t.Parallel()

	film := core.Media{Kind: core.MediaKindMovie, Title: "Serie noire", Units: []core.Unit{{ID: 10, Kind: core.UnitKindMovie}}}
	episodes := []core.CandidateFile{
		{Path: "Outer Banks/Outer Banks - S04E10.mkv", Size: 8 << 30, Info: core.ReleaseInfo{Seasons: []int{4}, Episodes: []int{10}}},
		{Path: "Outer Banks/Outer Banks - S04E11.mkv", Size: 7 << 30, Info: core.ReleaseInfo{Seasons: []int{4}, Episodes: []int{11}}},
	}

	matches, skipped := core.MatchFiles(film, 0, core.ReleaseInfo{}, episodes)
	if len(matches) != 0 {
		t.Errorf("MatchFiles() = %+v, want no episode taken for a film", matches)
	}
	if len(skipped) != 2 || skipped[0].Reason != core.SkipNoUnit {
		t.Errorf("MatchFiles() skipped %+v, want both episodes left out as %q", skipped, core.SkipNoUnit)
	}
}

func TestMatchFilesOfASeries(t *testing.T) {
	t.Parallel()

	episode := func(id int64, season, number int) core.Unit {
		return core.Unit{ID: id, Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number}
	}
	series := core.Media{Kind: core.MediaKindSeries, Title: "Breaking Bad", Units: []core.Unit{
		{ID: 1, Kind: core.UnitKindSeason, SeasonNumber: 1},
		episode(11, 1, 1), episode(12, 1, 2), episode(13, 1, 3),
	}}
	named := func(path string, seasons, episodes []int) core.CandidateFile {
		return core.CandidateFile{Path: path, Size: 1 << 30, Info: core.ReleaseInfo{Seasons: seasons, Episodes: episodes}}
	}
	ids := func(matches []core.FileMatch) [][]int64 {
		out := [][]int64{}
		for _, match := range matches {
			var units []int64
			for _, unit := range match.Units {
				units = append(units, unit.ID)
			}
			out = append(out, units)
		}

		return out
	}

	// A season pack: each file says which episode it is; one holds two.
	pack := []core.CandidateFile{
		named("Breaking.Bad.S01/Breaking.Bad.S01E01.mkv", []int{1}, []int{1}),
		named("Breaking.Bad.S01/Breaking.Bad.S01E02E03.mkv", []int{1}, []int{2, 3}),
		named("Breaking.Bad.S01/Breaking.Bad.S01E09.mkv", []int{1}, []int{9}),
		named("Breaking.Bad.S01/featurette.mkv", nil, nil),
	}
	matches, skipped := core.MatchFiles(series, 1, core.ReleaseInfo{Seasons: []int{1}}, pack)
	if got, want := ids(matches), [][]int64{{11}, {12, 13}}; !reflect.DeepEqual(got, want) {
		t.Errorf("MatchFiles(pack) matched units %v, want %v", got, want)
	}
	wantSkipped := []core.SkippedFile{
		{Path: "Breaking.Bad.S01/Breaking.Bad.S01E09.mkv", Reason: core.SkipNoUnit},
		{Path: "Breaking.Bad.S01/featurette.mkv", Reason: core.SkipNoUnit},
	}
	if !reflect.DeepEqual(skipped, wantSkipped) {
		t.Errorf("MatchFiles(pack) skipped %+v\nwant %+v", skipped, wantSkipped)
	}

	// One file whose own name says nothing: the release says which episode.
	single := []core.CandidateFile{named("bb.102.mkv", nil, nil)}
	matches, _ = core.MatchFiles(series, 12, core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{2}}, single)
	if got, want := ids(matches), [][]int64{{12}}; !reflect.DeepEqual(got, want) {
		t.Errorf("MatchFiles(one unnamed file) matched %v, want %v", got, want)
	}
	// Or, failing that, the episode it was grabbed for.
	matches, _ = core.MatchFiles(series, 13, core.ReleaseInfo{}, single)
	if got, want := ids(matches), [][]int64{{13}}; !reflect.DeepEqual(got, want) {
		t.Errorf("MatchFiles(one unnamed file, grabbed for an episode) matched %v, want %v", got, want)
	}
	// A whole season cannot be one unnamed file.
	if matches, skipped := core.MatchFiles(series, 1, core.ReleaseInfo{Seasons: []int{1}}, single); len(matches) != 0 || len(skipped) != 1 {
		t.Errorf("MatchFiles(one unnamed file for a season) = %+v, %+v; want it skipped", matches, skipped)
	}
}

func TestMatchFilesReadsEpisodesNamedWithoutTheirSeason(t *testing.T) {
	t.Parallel()

	episode := func(id int64, season, number int) core.Unit {
		return core.Unit{ID: id, Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number}
	}
	// Three episodes a season: counted from the first of the series, the
	// second season runs from 4 to 6.
	series := core.Media{Kind: core.MediaKindSeries, Title: "Dororo", Units: []core.Unit{
		episode(1, 0, 1),
		episode(11, 1, 1), episode(12, 1, 2), episode(13, 1, 3),
		episode(21, 2, 1), episode(22, 2, 2), episode(23, 2, 3),
	}}
	folder := func(name string, info core.ReleaseInfo) core.ReleaseInfo {
		info.Name = name

		return info
	}
	file := func(path string, info core.ReleaseInfo, folders ...core.ReleaseInfo) core.CandidateFile {
		return core.CandidateFile{Path: path, Size: 1 << 30, Info: info, Folders: folders}
	}
	pack := func(season int) core.ReleaseInfo { return core.ReleaseInfo{Seasons: []int{season}} }
	ids := func(matches []core.FileMatch) map[string][]int64 {
		out := map[string][]int64{}
		for _, match := range matches {
			for _, unit := range match.Units {
				out[match.File.Path] = append(out[match.File.Path], unit.ID)
			}
		}

		return out
	}

	tests := []struct {
		name    string
		media   core.Media
		release core.ReleaseInfo
		files   []core.CandidateFile
		want    map[string][]int64
		skipped []string
	}{
		{
			// Dororo.S01.VOSTFR.1080p.Bluray…-SubsJudas: the pack says the
			// season, each file only its episode.
			name: "the season of the pack", media: series, release: pack(1),
			files: []core.CandidateFile{
				file("Dororo.S01/Dororo.E01.mkv", core.ReleaseInfo{Absolute: []int{1}}, pack(1)),
				file("Dororo.S01/Dororo.E03.mkv", core.ReleaseInfo{Absolute: []int{3}}, pack(1)),
			},
			want: map[string][]int64{"Dororo.S01/Dororo.E01.mkv": {11}, "Dororo.S01/Dororo.E03.mkv": {13}},
		},
		{
			name: "a pack of a later season numbered within it", media: series, release: pack(2),
			files: []core.CandidateFile{
				file("Dororo - 01.mkv", core.ReleaseInfo{Absolute: []int{1}}),
				file("Dororo - 03.mkv", core.ReleaseInfo{Absolute: []int{3}}),
			},
			want: map[string][]int64{"Dororo - 01.mkv": {21}, "Dororo - 03.mkv": {23}},
		},
		{
			name: "a pack of a later season counted from the first episode", media: series, release: pack(2),
			files: []core.CandidateFile{
				file("Dororo - 04.mkv", core.ReleaseInfo{Absolute: []int{4}}),
				file("Dororo - 06.mkv", core.ReleaseInfo{Absolute: []int{6}}),
			},
			want: map[string][]int64{"Dororo - 04.mkv": {21}, "Dororo - 06.mkv": {23}},
		},
		{
			name: "season folders, deepest first", media: series, release: core.ReleaseInfo{Title: "Dororo"},
			files: []core.CandidateFile{
				file("Season 2/Dororo - E03.mkv", core.ReleaseInfo{Absolute: []int{3}}, folder("Season 2", pack(2))),
				file("Saison 1/01 - Pilote.mkv", core.ReleaseInfo{Leading: 1}, folder("Saison 1", pack(1))),
				file("Specials/Dororo - E01.mkv", core.ReleaseInfo{Absolute: []int{1}}, folder("Specials", core.ReleaseInfo{Title: "Specials"})),
				file("2/02.mkv", core.ReleaseInfo{Leading: 2}, folder("2", core.ReleaseInfo{Title: "2", Leading: 2})),
				file("Dororo.S01.1080p/Season 2/Dororo.E01.mkv", core.ReleaseInfo{Absolute: []int{1}}, pack(1), folder("Season 2", pack(2))),
			},
			want: map[string][]int64{
				"Season 2/Dororo - E03.mkv": {23}, "Saison 1/01 - Pilote.mkv": {11},
				"Specials/Dororo - E01.mkv": {1}, "2/02.mkv": {22},
				"Dororo.S01.1080p/Season 2/Dororo.E01.mkv": {21},
			},
		},
		{
			// A number alone, with no season anywhere, counts from the
			// first episode, as anime releases do; a number opening the
			// name is too weak a sign without a season folder.
			name: "no season anywhere", media: series, release: core.ReleaseInfo{Title: "Dororo"},
			files: []core.CandidateFile{
				file("[Judas] Dororo - 05.mkv", core.ReleaseInfo{Absolute: []int{5}}),
				file("01 - Pilote.mkv", core.ReleaseInfo{Leading: 1}),
			},
			want:    map[string][]int64{"[Judas] Dororo - 05.mkv": {22}},
			skipped: []string{"01 - Pilote.mkv"},
		},
		{
			name: "an unnamed file in the folder of its episode", media: series, release: pack(2),
			files: []core.CandidateFile{
				file("Dororo.S02E03.1080p/a8f7d0.mkv", core.ReleaseInfo{}, core.ReleaseInfo{Seasons: []int{2}, Episodes: []int{3}}),
				file("Dororo.S02E01.1080p/b1c2d3.mkv", core.ReleaseInfo{}, core.ReleaseInfo{Seasons: []int{2}, Episodes: []int{1}}),
			},
			want: map[string][]int64{"Dororo.S02E03.1080p/a8f7d0.mkv": {23}, "Dororo.S02E01.1080p/b1c2d3.mkv": {21}},
		},
		{
			name: "a number past the season", media: series, release: pack(1),
			files: []core.CandidateFile{
				file("Dororo.E09.mkv", core.ReleaseInfo{Absolute: []int{9}}),
				file("Dororo.E02.mkv", core.ReleaseInfo{Absolute: []int{2}}),
			},
			want:    map[string][]int64{"Dororo.E02.mkv": {12}},
			skipped: []string{"Dororo.E09.mkv"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			matches, skipped := core.MatchFiles(test.media, 0, test.release, test.files)
			if got := ids(matches); !reflect.DeepEqual(got, test.want) {
				t.Errorf("matched %v, want %v", got, test.want)
			}
			var gotSkipped []string
			for _, file := range skipped {
				gotSkipped = append(gotSkipped, file.Path)
			}
			if !reflect.DeepEqual(gotSkipped, test.skipped) {
				t.Errorf("skipped %v, want %v", gotSkipped, test.skipped)
			}
		})
	}
}

func TestMatchFilesFollowsTheOrderOfTheMedia(t *testing.T) {
	t.Parallel()

	// The source runs the series as one season of four; the order chosen
	// numbers it in two seasons of two, as the releases do.
	series := core.Media{
		Kind: core.MediaKindSeries, Title: "Blue Lock", EpisodeGroupID: "g",
		Units: []core.Unit{
			{ID: 11, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1},
			{ID: 12, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2},
			{ID: 13, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 3},
			{ID: 14, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 4},
		},
		EpisodeGroups: []core.EpisodeGroup{{ID: "g", Entries: []core.EpisodeMapping{
			{GroupSeason: 1, GroupEpisode: 1, Season: 1, Episode: 1},
			{GroupSeason: 1, GroupEpisode: 2, Season: 1, Episode: 2},
			{GroupSeason: 2, GroupEpisode: 1, Season: 1, Episode: 3},
			{GroupSeason: 2, GroupEpisode: 2, Season: 1, Episode: 4},
		}}},
	}
	files := []core.CandidateFile{
		{Path: "Blue.Lock.S02E01.mkv", Size: 1 << 30, Info: core.ReleaseInfo{Seasons: []int{2}, Episodes: []int{1}}},
		{Path: "Blue.Lock.S02E02.mkv", Size: 1 << 30, Info: core.ReleaseInfo{Seasons: []int{2}, Episodes: []int{2}}},
	}
	matches, skipped := core.MatchFiles(series, 0, core.ReleaseInfo{Seasons: []int{2}}, files)
	if len(skipped) != 0 || len(matches) != 2 || matches[0].Units[0].ID != 13 || matches[1].Units[0].ID != 14 {
		t.Errorf("MatchFiles = %+v, skipped %+v; want S02E01 and S02E02 to be the third and fourth episodes", matches, skipped)
	}
}
