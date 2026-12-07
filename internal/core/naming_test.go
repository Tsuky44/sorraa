package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestDefaultNamingOfAFilm(t *testing.T) {
	t.Parallel()
	naming := core.DefaultNaming()

	tests := []struct {
		name  string
		media core.Media
		facts core.FileFacts
		want  string
	}{
		{
			"a film",
			core.Media{Kind: core.MediaKindMovie, Title: "The Matrix", Year: 1999},
			core.FileFacts{Quality: core.QualityBluray1080p, Extension: ".mkv"},
			"The Matrix (1999) Bluray-1080p.mkv",
		},
		{
			"a title a file system refuses",
			core.Media{Kind: core.MediaKindMovie, Title: `Mission: Impossible / "Fallout"?`, Year: 2018},
			core.FileFacts{Quality: core.QualityWebDL2160p, Extension: "MKV"},
			"Mission - Impossible - Fallout (2018) WEB-DL-2160p.mkv",
		},
		{
			"no year and no quality: nothing is left hanging",
			core.Media{Kind: core.MediaKindMovie, Title: "Untitled."},
			core.FileFacts{Extension: ".mp4"},
			"Untitled.mp4",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := naming.MoviePath(tt.media, tt.facts); got != tt.want {
				t.Errorf("MoviePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDefaultNamingOfEpisodes(t *testing.T) {
	t.Parallel()
	naming := core.DefaultNaming()
	series := core.Media{Kind: core.MediaKindSeries, Title: "Breaking Bad", Year: 2008}
	facts := core.FileFacts{Quality: core.QualityWebDL1080p, Extension: ".mkv"}
	episode := func(season, number int, title string) core.Unit {
		return core.Unit{Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number, Title: title}
	}

	tests := []struct {
		name     string
		episodes []core.Unit
		want     string
	}{
		{"an episode", []core.Unit{episode(1, 2, "Cat's in the Bag...")}, "Breaking Bad (2008)/Season 01/Breaking Bad - S01E02 - Cat's in the Bag WEB-DL-1080p.mkv"},
		{
			"two episodes in one file",
			[]core.Unit{episode(2, 12, "Phoenix"), episode(2, 13, "ABQ")},
			"Breaking Bad (2008)/Season 02/Breaking Bad - S02E12-E13 - Phoenix + ABQ WEB-DL-1080p.mkv",
		},
		{"a special", []core.Unit{episode(0, 1, "Good Cop / Bad Cop")}, "Breaking Bad (2008)/Specials/Breaking Bad - S00E01 - Good Cop - Bad Cop WEB-DL-1080p.mkv"},
		{"an episode without title", []core.Unit{episode(12, 104, "")}, "Breaking Bad (2008)/Season 12/Breaking Bad - S12E104 - Episode 104 WEB-DL-1080p.mkv"},
		{"an episode the source calls TBA", []core.Unit{episode(3, 1, "TBA")}, "Breaking Bad (2008)/Season 03/Breaking Bad - S03E01 - Episode 1 WEB-DL-1080p.mkv"},
		{"an episode the source calls Épisode 2", []core.Unit{episode(3, 2, "Épisode 2")}, "Breaking Bad (2008)/Season 03/Breaking Bad - S03E02 - Episode 2 WEB-DL-1080p.mkv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := naming.EpisodePath(series, tt.episodes, facts); got != tt.want {
				t.Errorf("EpisodePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNamingTemplatesOfTheUser(t *testing.T) {
	t.Parallel()

	naming := core.NamingTemplates{
		MovieFolder:    "{title}",
		MovieFile:      "{title}.{year}.{quality}-{group} [{edition}]",
		SeriesFolder:   "{title}",
		SeasonFolder:   "S{season}",
		SpecialsFolder: "Specials",
		EpisodeFile:    "{title} {season}x{episode:000} {release}",
	}
	if err := naming.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	film := core.Media{Kind: core.MediaKindMovie, Title: "Dune", Year: 2021}
	facts := core.FileFacts{Quality: core.QualityBluray2160p, Group: "FLUX", Edition: "extended", ReleaseName: "Dune.2021.2160p-FLUX", Extension: ".mkv"}
	if got, want := naming.MoviePath(film, facts), "Dune/Dune.2021.Bluray-2160p-FLUX [extended].mkv"; got != want {
		t.Errorf("MoviePath() = %q, want %q", got, want)
	}
	facts.Edition = ""
	if got, want := naming.MoviePath(film, facts), "Dune/Dune.2021.Bluray-2160p-FLUX.mkv"; got != want {
		t.Errorf("MoviePath() without edition = %q, want %q", got, want)
	}
	series := core.Media{Kind: core.MediaKindSeries, Title: "Dark"}
	episode := []core.Unit{{Kind: core.UnitKindEpisode, SeasonNumber: 3, EpisodeNumber: 7, Title: "Between the Time"}}
	if got, want := naming.EpisodePath(series, episode, facts), "Dark/S3/Dark 3x007 Dune.2021.2160p-FLUX.mkv"; got != want {
		t.Errorf("EpisodePath() = %q, want %q", got, want)
	}

	invalid := map[string]func(*core.NamingTemplates){
		"an unknown token":                   func(n *core.NamingTemplates) { n.MovieFile = "{title} {nope}" },
		"a film file without its title":      func(n *core.NamingTemplates) { n.MovieFile = "{quality}" },
		"an episode file without its number": func(n *core.NamingTemplates) { n.EpisodeFile = "{title} S{season}" },
		"an episode file without its season": func(n *core.NamingTemplates) { n.EpisodeFile = "{title} E{episode}" },
		"a specials folder with a path":      func(n *core.NamingTemplates) { n.SpecialsFolder = "Season 00/Specials" },
		"an empty folder":                    func(n *core.NamingTemplates) { n.SeriesFolder = "  " },
		"a path in a template":               func(n *core.NamingTemplates) { n.MovieFolder = "films/{title}" },
		"a brace never closed":               func(n *core.NamingTemplates) { n.SeasonFolder = "Season {season" },
		"a template too long":                func(n *core.NamingTemplates) { n.MovieFile = "{title}" + strings.Repeat("x", 300) },
	}
	for name, change := range invalid {
		changed := naming
		change(&changed)
		if err := changed.Validate(); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("Validate(%s) error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestANameNeverLeavesItsFolder(t *testing.T) {
	t.Parallel()
	naming := core.DefaultNaming()

	hostile := core.Media{Kind: core.MediaKindMovie, Title: `..\..\Windows/System32`, Year: 2000}
	got := naming.MoviePath(hostile, core.FileFacts{Extension: ".mkv/../../x"})
	if strings.Contains(got, "..") || strings.Contains(got, `\`) || strings.Contains(got, "/") {
		t.Errorf("MoviePath(hostile) = %q, want one file directly in root, without any way up", got)
	}
	namingWithFolder := naming
	namingWithFolder.MovieFolder = "{title} ({year})"
	gotWithFolder := namingWithFolder.MoviePath(hostile, core.FileFacts{Extension: ".mkv/../../x"})
	if strings.Contains(gotWithFolder, "..") || strings.Contains(gotWithFolder, `\`) || strings.Count(gotWithFolder, "/") != 1 {
		t.Errorf("MoviePath(hostile, with folder) = %q, want one folder and one file, without any way up", gotWithFolder)
	}

	reserved := core.Media{Kind: core.MediaKindMovie, Title: "CON"}
	if got := naming.MoviePath(reserved, core.FileFacts{Extension: ".mkv"}); got == "CON.mkv" {
		t.Errorf("MoviePath(reserved name) = %q, want a file name Windows accepts", got)
	}
	if got := namingWithFolder.MoviePath(reserved, core.FileFacts{Extension: ".mkv"}); strings.HasPrefix(got, "CON/") {
		t.Errorf("MoviePath(reserved name, with folder) = %q, want a folder Windows accepts", got)
	}

	long := core.Media{Kind: core.MediaKindMovie, Title: strings.Repeat("é", 400), Year: 2000}
	for _, part := range strings.Split(naming.MoviePath(long, core.FileFacts{Extension: ".mkv"}), "/") {
		if len(part) > 255 {
			t.Errorf("a part of the path is %d bytes long, want at most 255", len(part))
		}
	}
}

func TestNamingTokensOfWhatAFileIs(t *testing.T) {
	t.Parallel()

	naming := core.DefaultNaming()
	naming.MovieFolder = "{title} ({year}) [tmdb-{tmdb_id}]"
	naming.MovieFile = "{title} - {original_title} [{source} {resolution}][{hdr}][{video_codec} {audio_codec} {audio_channels}][{languages}][{formats}]-{group}"
	naming.SpecialsFolder = "Season {season:00} (specials)"
	naming.EpisodeFile = "{title} S{season:00}E{episode:00} {air_date} {resolution} {video_codec}"
	if err := naming.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	for _, name := range core.NamingTokens() {
		check := core.DefaultNaming()
		check.MovieFolder = "{title} {" + name + "}"
		if err := check.Validate(); err != nil {
			t.Errorf("Validate() with the listed token {%s}: %v", name, err)
		}
	}

	film := core.Media{Kind: core.MediaKindMovie, Title: "Amélie", OriginalTitle: "Le Fabuleux Destin d'Amélie Poulain", Year: 2001, TMDBID: 194}
	facts := core.FileFacts{
		Quality: core.QualityBluray2160p, Source: core.SourceBluray, Resolution: 2160, HDR: []string{"dv", "hdr10"},
		VideoCodec: "h265", AudioCodec: "truehd", AudioChannels: "7.1", Languages: []string{"fr", "en"}, Group: "GRP", Extension: ".mkv",
		Formats: []string{"MULTi", "x265"},
	}
	want := "Amélie (2001) [tmdb-194]/Amélie - Le Fabuleux Destin d'Amélie Poulain [Bluray 2160p][DV HDR10][H265 TrueHD 7.1][FR+EN][MULTi x265]-GRP.mkv"
	if got := naming.MoviePath(film, facts); got != want {
		t.Errorf("MoviePath() = %q, want %q", got, want)
	}
	// What the file does not say leaves nothing behind.
	if got, want := naming.MoviePath(core.Media{Kind: core.MediaKindMovie, Title: "Amélie", TMDBID: 194}, core.FileFacts{Extension: ".mkv"}), "Amélie [tmdb-194]/Amélie.mkv"; got != want {
		t.Errorf("MoviePath() of a file that says nothing = %q, want %q", got, want)
	}

	series := core.Media{Kind: core.MediaKindSeries, Title: "Dark", Year: 2017}
	aired := time.Date(2019, time.June, 21, 0, 0, 0, 0, time.UTC)
	special := []core.Unit{{Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 3, Title: "Extra", ReleaseDate: aired}}
	episodeFacts := core.FileFacts{Resolution: 1080, VideoCodec: "h264", Extension: ".mkv"}
	if got, want := naming.EpisodePath(series, special, episodeFacts), "Dark (2017)/Season 00 (specials)/Dark S00E03 2019-06-21 1080p H264.mkv"; got != want {
		t.Errorf("EpisodePath(special) = %q, want %q", got, want)
	}
}

func TestRenamedEpisodePath(t *testing.T) {
	t.Parallel()
	episode := func(number int, title string) core.Unit {
		return core.Unit{Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: number, Title: title}
	}

	tests := []struct {
		name          string
		current       string
		before, after []core.Unit
		want          string
		renamed       bool
	}{
		{
			"a title that arrives",
			"Show/Season 01/Show - S01E01 - Episode 1 WEB-DL-1080p.mkv",
			[]core.Unit{episode(1, "TBA")},
			[]core.Unit{episode(1, "Pilot")},
			"Show/Season 01/Show - S01E01 - Pilot WEB-DL-1080p.mkv", true,
		},
		{
			"two episodes in one file",
			"Show/Season 01/Show - S01E01-E02 - Episode 1 + Episode 2.mkv",
			[]core.Unit{episode(1, ""), episode(2, "")},
			[]core.Unit{episode(1, "Pilot"), episode(2, "Next")},
			"Show/Season 01/Show - S01E01-E02 - Pilot + Next.mkv", true,
		},
		{
			"one of two titles still missing",
			"Show/Season 01/Show - S01E01-E02 - Episode 1 + Episode 2.mkv",
			[]core.Unit{episode(1, ""), episode(2, "")},
			[]core.Unit{episode(1, "Pilot"), episode(2, "TBA")},
			"", false,
		},
		{
			"a title that was real already",
			"Show/Season 01/Show - S01E01 - Pilot.mkv",
			[]core.Unit{episode(1, "Pilot")},
			[]core.Unit{episode(1, "The Pilot")},
			"", false,
		},
		{
			"a file the user named otherwise",
			"Show/Season 01/my copy.mkv",
			[]core.Unit{episode(1, "")},
			[]core.Unit{episode(1, "Pilot")},
			"", false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, renamed := core.RenamedEpisodePath(tt.current, core.Media{}, tt.before, tt.after)
			if got != tt.want || renamed != tt.renamed {
				t.Errorf("RenamedEpisodePath() = %q, %v; want %q, %v", got, renamed, tt.want, tt.renamed)
			}
		})
	}
}

func TestFileFactsFrom(t *testing.T) {
	t.Parallel()

	file := core.MediaFile{
		Quality:     core.QualityBluray1080p,
		Languages:   []string{"fr", "en"},
		ReleaseName: "",
	}
	parsed := core.ReleaseInfo{
		VideoCodec:    "h265",
		AudioCodec:    "dts",
		AudioChannels: "5.1",
		Group:         "GRP",
	}
	facts := core.FileFactsFrom(file, parsed, ".mkv")
	if facts.Quality != core.QualityBluray1080p || facts.Source != core.SourceBluray || facts.Resolution != 1080 {
		t.Errorf("facts quality/source/res = %v/%v/%d; want bluray-1080p/bluray/1080", facts.Quality, facts.Source, facts.Resolution)
	}
	if !slices.Equal(facts.Languages, []string{"fr", "en"}) {
		t.Errorf("facts.Languages = %v; want [fr en]", facts.Languages)
	}
	if facts.VideoCodec != "h265" || facts.Group != "GRP" || facts.ReleaseName != "" || facts.Extension != ".mkv" {
		t.Errorf("facts = %+v; unexpected fields", facts)
	}
}
