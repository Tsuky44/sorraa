package core_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The formats the user pasted from Radarr and Sonarr, with their options.
func usersNaming() core.NamingTemplates {
	naming := core.DefaultNaming()
	naming.MovieFolder = "{Movie Title} ({Release Year})"
	naming.MovieFile = "{Movie Title} ({Release Year}) {MediaInfo AudioLanguages} - {Quality Full}"
	naming.Movies = core.NamingOptions{Colon: core.ColonSpaceDash}
	naming.SeriesFolder = "{Series TitleYear}"
	naming.SeasonFolder = "Season {season:00}"
	naming.EpisodeFile = "{Series Title} - S{season:00} E{episode:00} {MediaInfo AudioLanguages} {Quality Full}"
	naming.Series = core.NamingOptions{Colon: core.ColonSmart}
	naming.MultiEpisode = core.MultiEpisodePrefixedRange

	return naming
}

func matrix() core.Media {
	return core.Media{Kind: core.MediaKindMovie, Title: "The Matrix", OriginalTitle: "The Matrix", Year: 1999, TMDBID: 603, IMDBID: "tt0133093"}
}

func matrixFacts() core.FileFacts {
	return core.FileFacts{
		Quality: core.QualityBluray1080p, Group: "GROUP", Edition: "remastered", VideoCodec: "x264", AudioCodec: "dts-hd", AudioChannels: "5.1",
		Languages: []string{"en", "fr"}, SubtitleLanguages: []string{"fr"}, Formats: []string{"MULTi", "VFF"},
		ReleaseName:  "The.Matrix.1999.REMASTERED.MULTi.1080p.BluRay.DTS-HD.5.1.x264-GROUP",
		OriginalName: "the.matrix.1999.remastered.multi.1080p.bluray.x264-group",
		Extension:    ".mkv",
	}
}

// breakingBad holds its first two seasons, for absolute numbers.
func breakingBad() core.Media {
	media := core.Media{Kind: core.MediaKindSeries, Title: "Breaking Bad", OriginalTitle: "Breaking Bad", Year: 2008, TMDBID: 1396, TVDBID: 81189, IMDBID: "tt0903747"}
	for season, count := range map[int]int{1: 7, 2: 13} {
		for number := 1; number <= count; number++ {
			media.Units = append(media.Units, core.Unit{Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number})
		}
	}

	return media
}

func episodeOf(season, number int, title string, aired time.Time) core.Unit {
	return core.Unit{Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number, Title: title, ReleaseDate: aired}
}

var (
	mandala = episodeOf(2, 11, "Mandala", time.Date(2009, time.May, 17, 0, 0, 0, 0, time.UTC))
	phoenix = episodeOf(2, 12, "Phoenix", time.Date(2009, time.May, 24, 0, 0, 0, 0, time.UTC))
	abq     = episodeOf(2, 13, "ABQ", time.Date(2009, time.May, 31, 0, 0, 0, 0, time.UTC))
)

func TestTheUsersFormatsNameAFilmAsRadarrDid(t *testing.T) {
	t.Parallel()
	naming := usersNaming()
	if err := naming.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}

	tests := []struct {
		name  string
		media core.Media
		facts core.FileFacts
		want  string
	}{
		{
			"a remux with two languages",
			core.Media{Kind: core.MediaKindMovie, Title: "17 Again", Year: 2009},
			core.FileFacts{Quality: core.QualityRemux1080p, Languages: []string{"en", "fr"}, Extension: ".mkv"},
			"17 Again (2009)/17 Again (2009) [EN+FR] - Remux-1080p.mkv",
		},
		{
			"a French film",
			core.Media{Kind: core.MediaKindMovie, Title: "A Good Doctor", Year: 2019},
			core.FileFacts{Quality: core.QualityBluray1080p, Languages: []string{"fr"}, Extension: ".mkv"},
			"A Good Doctor (2019)/A Good Doctor (2019) [FR] - Bluray-1080p.mkv",
		},
		{
			"a 4K encode",
			core.Media{Kind: core.MediaKindMovie, Title: "2 Fast 2 Furious", Year: 2003},
			core.FileFacts{Quality: core.QualityBluray2160p, Languages: []string{"fr", "en"}, Extension: ".mkv"},
			"2 Fast 2 Furious (2003)/2 Fast 2 Furious (2003) [FR+EN] - Bluray-2160p.mkv",
		},
		{
			"English alone is not written",
			core.Media{Kind: core.MediaKindMovie, Title: "Heat", Year: 1995},
			core.FileFacts{Quality: core.QualityWebDL1080p, Languages: []string{"en"}, Extension: ".mkv"},
			"Heat (1995)/Heat (1995) - WEBDL-1080p.mkv",
		},
		{
			"a colon becomes a space and a dash",
			core.Media{Kind: core.MediaKindMovie, Title: "Mission: Impossible", Year: 1996},
			core.FileFacts{Quality: core.QualityBluray720p, Extension: ".mkv"},
			"Mission - Impossible (1996)/Mission - Impossible (1996) - Bluray-720p.mkv",
		},
		{
			"nothing known of the file",
			core.Media{Kind: core.MediaKindMovie, Title: "Untitled"},
			core.FileFacts{Extension: ".mp4"},
			"Untitled/Untitled.mp4",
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

func TestTheUsersFormatsNameEpisodesAsSonarrDid(t *testing.T) {
	t.Parallel()
	naming := usersNaming()
	if err := naming.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	threeBody := core.Media{Kind: core.MediaKindSeries, Title: "3 Body Problem", Year: 2024}
	facts := core.FileFacts{Quality: core.QualityWebDL2160p, Languages: []string{"fr", "en"}, Extension: ".mkv"}

	tests := []struct {
		name     string
		media    core.Media
		episodes []core.Unit
		facts    core.FileFacts
		want     string
	}{
		{"an episode", threeBody, []core.Unit{episodeOf(1, 1, "Countdown", time.Time{})}, facts, "3 Body Problem (2024)/Season 01/3 Body Problem - S01 E01 [FR+EN] WEBDL-2160p.mkv"},
		{
			"two episodes in a prefixed range",
			threeBody,
			[]core.Unit{episodeOf(1, 1, "Countdown", time.Time{}), episodeOf(1, 2, "Red Coast", time.Time{})},
			facts,
			"3 Body Problem (2024)/Season 01/3 Body Problem - S01 E01- E02 [FR+EN] WEBDL-2160p.mkv",
		},
		{
			"no language known",
			core.Media{Kind: core.MediaKindSeries, Title: "One Day in America", Year: 2021},
			[]core.Unit{episodeOf(1, 2, "", time.Time{})},
			core.FileFacts{Quality: core.QualityWebDL1080p, Extension: ".mkv"},
			"One Day in America (2021)/Season 01/One Day in America - S01 E02 WEBDL-1080p.mkv",
		},
		{
			"a colon followed by a space, smartly replaced",
			core.Media{Kind: core.MediaKindSeries, Title: "13 novembre: Fluctuat nec mergitur", Year: 2018},
			[]core.Unit{episodeOf(1, 1, "", time.Time{})},
			core.FileFacts{Quality: core.QualityWebDL1080p, Languages: []string{"fr"}, Extension: ".mkv"},
			"13 novembre - Fluctuat nec mergitur (2018)/Season 01/13 novembre - Fluctuat nec mergitur - S01 E01 [FR] WEBDL-1080p.mkv",
		},
		{
			"a remux of a series is written as Sonarr does",
			breakingBad(),
			[]core.Unit{phoenix},
			core.FileFacts{Quality: core.QualityRemux1080p, Languages: []string{"en"}, Extension: ".mkv"},
			"Breaking Bad (2008)/Season 02/Breaking Bad - S02 E12 Bluray-1080p Remux.mkv",
		},
		{"a special", breakingBad(), []core.Unit{episodeOf(0, 1, "Good Cop / Bad Cop", time.Time{})}, facts, "Breaking Bad (2008)/Specials/Breaking Bad - S00 E01 [FR+EN] WEBDL-2160p.mkv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := naming.EpisodePath(tt.media, tt.episodes, tt.facts); got != tt.want {
				t.Errorf("EpisodePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTokensOfAFilm(t *testing.T) {
	t.Parallel()
	proper := matrixFacts()
	proper.Proper = true
	english := matrixFacts()
	english.Languages = []string{"en"}
	noIDs := matrix()
	noIDs.IMDBID = ""

	tests := []struct {
		name     string
		template string
		media    core.Media
		facts    core.FileFacts
		want     string
	}{
		{"words joined by dots", "{Movie.CleanTitle}{.Release.Year}{.Edition.Tags}{.Custom.Formats}{.Quality.Full}{-Release Group}", matrix(), matrixFacts(), "The.Matrix.1999.Remastered.MULTi.VFF.Bluray-1080p-GROUP"},
		{"text inside the braces", "{Movie Title} ({Release Year}) - {Edition Tags }{[Custom Formats]}{[Quality Full]}{-Release Group}", matrix(), matrixFacts(), "The Matrix (1999) - Remastered [MULTi VFF][Bluray-1080p]-GROUP"},
		{"text inside the braces of a token without value", "{Movie Title} {[MediaInfo VideoDynamicRangeType]}{-Release Group}", matrix(), core.FileFacts{Extension: ".mkv"}, "The Matrix"},
		{"the article at the end", "{Movie TitleThe} ({Release Year})", matrix(), matrixFacts(), "Matrix, The (1999)"},
		{"first character", "{Movie TitleFirstCharacter}", matrix(), matrixFacts(), "M"},
		{"capitals", "{MOVIE TITLE}", matrix(), matrixFacts(), "THE MATRIX"},
		{"lower case and dashes", "{movie-title}", matrix(), matrixFacts(), "the-matrix"},
		{"any case and no separator in the name", "{Movie Title} {Mediainfo AudioCodec} {MediaInfoVideoCodec}", matrix(), matrixFacts(), "The Matrix DTS-HD x264"},
		{"truncated from the start", "{Movie Title:8}", matrix(), matrixFacts(), "The M…"},
		{"truncated from the end", "{Movie Title:-9}", matrix(), matrixFacts(), "…Matrix"},
		{"a title in another language is the title", "{Movie Title:DE}", matrix(), matrixFacts(), "The Matrix"},
		{"identifiers", "{Movie CleanTitle} ({Release Year}) [tmdbid-{TmdbId}] {ImdbId}", matrix(), matrixFacts(), "The Matrix (1999) [tmdbid-603] tt0133093"},
		{"Plex identifier inside braces", "{Movie Title} {imdb-{ImdbId}}", matrix(), matrixFacts(), "The Matrix {imdb-tt0133093}"},
		{"Plex identifier left out when unknown", "{Movie Title} {imdb-{ImdbId}}", noIDs, matrixFacts(), "The Matrix"},
		{"edition between braces", "{Movie Title} - {{Edition Tags}}", matrix(), matrixFacts(), "The Matrix - {Remastered}"},
		{"formats left out by name", "{Movie Title} {Custom Formats:-VFF}", matrix(), matrixFacts(), "The Matrix MULTi"},
		{"formats kept by name", "{Movie Title} {Custom Formats:VFF}", matrix(), matrixFacts(), "The Matrix VFF"},
		{"one format by name", "{Movie Title} {Custom Format:VFF}", matrix(), matrixFacts(), "The Matrix VFF"},
		{"one format the file does not have", "{Movie Title} {Custom Format:AMZN}", matrix(), matrixFacts(), "The Matrix"},
		{"media info", "{MediaInfo Simple} {MediaInfo Full} {MediaInfo AudioChannels}", matrix(), matrixFacts(), "x264 DTS-HD x264 DTS-HD [EN+FR] 5.1"},
		{"languages kept by name", "{MediaInfo AudioLanguages:FR}", matrix(), matrixFacts(), "[FR]"},
		{"languages left out by name", "{MediaInfo AudioLanguages:-FR}", matrix(), matrixFacts(), "[EN]"},
		{"languages left out, said", "{MediaInfo AudioLanguages:FR+}", matrix(), matrixFacts(), "[FR+--]"},
		{"no language kept, said", "{MediaInfo AudioLanguages:DE+}", matrix(), matrixFacts(), "[--]"},
		{"English alone in all languages", "{MediaInfo AudioLanguages}{MediaInfo AudioLanguagesAll}", matrix(), english, "[EN]"},
		{"subtitles", "{MediaInfo SubtitleLanguages}", matrix(), matrixFacts(), "[FR]"},
		{"a proper", "{Quality Full} {Quality Title} {Quality Proper}", matrix(), proper, "Bluray-1080p Proper Bluray-1080p Proper"},
		{"original title and file name", "{Original Title} {Original Filename}", matrix(), matrixFacts(), "The.Matrix.1999.REMASTERED.MULTi.1080p.BluRay.DTS-HD.5.1.x264-GROUP the.matrix.1999.remastered.multi.1080p.bluray.x264-group"},
		{"tokens without a value yet", "{Movie Title} {Movie Collection} {Movie Certification} {Release Hash}", matrix(), matrixFacts(), "The Matrix"},
		{"sorraa's tokens beside theirs", "{title} ({year}) {Quality Full} {languages}", matrix(), matrixFacts(), "The Matrix (1999) Bluray-1080p EN+FR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// A folder needs no title token: every case validates there.
			naming := core.DefaultNaming()
			naming.MovieFolder = tt.template
			if err := naming.Validate(); err != nil {
				t.Fatalf("Validate() = %v", err)
			}

			if got := naming.RenderTemplate(tt.template, tt.media, nil, tt.facts); got != tt.want {
				t.Errorf("RenderTemplate() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCleanTitles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		title, want string
	}{
		{"The Series Name's Title!", "The Series Names Title!"},
		{"Mission: Impossible - Dead Reckoning Part One", "Mission Impossible Dead Reckoning Part One"},
		{"Tom & Jerry", "Tom and Jerry"},
		{"What If...?", "What If"},
		{"Hello, World (Redux)", "Hello World Redux"},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			t.Parallel()
			naming := core.DefaultNaming()
			naming.MovieFile = "{Movie CleanTitle}"
			media := core.Media{Kind: core.MediaKindMovie, Title: tt.title}

			if got := naming.MoviePath(media, core.FileFacts{}); got != tt.want {
				t.Errorf("MoviePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestColonsAndIllegalCharacters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		options core.NamingOptions
		title   string
		want    string
	}{
		{"delete", core.NamingOptions{Colon: core.ColonDelete}, "Mission: Impossible", "Mission Impossible"},
		{"dash", core.NamingOptions{Colon: core.ColonDash}, "Mission: Impossible", "Mission- Impossible"},
		{"space dash", core.NamingOptions{Colon: core.ColonSpaceDash}, "Mission: Impossible", "Mission - Impossible"},
		{"space dash space", core.NamingOptions{Colon: core.ColonSpaceDashSpace}, "Mission: Impossible", "Mission - Impossible"},
		{"smart before a space", core.NamingOptions{Colon: core.ColonSmart}, "Mission: Impossible", "Mission - Impossible"},
		{"smart between digits", core.NamingOptions{Colon: core.ColonSmart}, "Ratio 12:30", "Ratio 12-30"},
		{"dash between digits", core.NamingOptions{Colon: core.ColonDash}, "Ratio 12:30", "Ratio 12-30"},
		{"space dash between digits", core.NamingOptions{Colon: core.ColonSpaceDash}, "Ratio 12:30", "Ratio 12 -30"},
		{"delete between digits", core.NamingOptions{Colon: core.ColonDelete}, "Ratio 12:30", "Ratio 1230"},
		{"the default is a space and a dash", core.NamingOptions{}, "Ratio 12:30", "Ratio 12 -30"},
		{"replaced", core.NamingOptions{}, `Mission: Impossible / "Fallout"?`, "Mission - Impossible - Fallout"},
		{"removed", core.NamingOptions{DropIllegal: true, Colon: core.ColonSmart}, `Mission: Impossible / "Fallout"?`, "Mission Impossible Fallout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			naming := core.DefaultNaming()
			naming.MovieFile = "{Movie Title}"
			naming.Movies = tt.options
			media := core.Media{Kind: core.MediaKindMovie, Title: tt.title}

			if got := naming.MoviePath(media, core.FileFacts{}); got != tt.want {
				t.Errorf("MoviePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTokensOfAnEpisode(t *testing.T) {
	t.Parallel()
	facts := core.FileFacts{Quality: core.QualityWebDL1080p, Languages: []string{"fr", "en"}, Group: "GROUP", Extension: ".mkv"}
	doctorWho := core.Media{Kind: core.MediaKindSeries, Title: "Doctor Who (2005)", Year: 2005}

	tests := []struct {
		name     string
		template string
		media    core.Media
		want     string
	}{
		{"Sonarr's first format", "{Series TitleYear} - S{season:00}E{episode:00} - {Episode CleanTitle} {Quality Full}", breakingBad(), "Breaking Bad (2008) - S02E12 - Phoenix WEBDL-1080p"},
		{"season by x", "{Series TitleYear} - {season:0}x{episode:00} - {Episode CleanTitle} {Quality Full}", breakingBad(), "Breaking Bad (2008) - 2x12 - Phoenix WEBDL-1080p"},
		{"dotted", "{Series.CleanTitleYear}.S{season:00}E{episode:00}.{Episode.CleanTitle}.{Quality.Full}", breakingBad(), "Breaking.Bad.2008.S02E12.Phoenix.WEBDL-1080p"},
		{"air date with dashes", "{Series Title} - {Air-Date} - S{season:00}E{episode:00} - {Episode Title}", breakingBad(), "Breaking Bad - 2009-05-24 - S02E12 - Phoenix"},
		{"air date with spaces", "{Series Title} {Air Date} S{season:00}E{episode:00}", breakingBad(), "Breaking Bad 2009 05 24 S02E12"},
		{"absolute number", "{Series Title} - {absolute:000} - S{season:00}E{episode:00}", breakingBad(), "Breaking Bad - 019 - S02E12"},
		{"identifiers", "{Series Title} S{season:00}E{episode:00} {TvdbId} {TmdbId} {ImdbId}", breakingBad(), "Breaking Bad S02E12 81189 1396 tt0903747"},
		{"a title that holds its year", "{Series TitleYear} {Series TitleWithoutYear} {Series CleanTitleYear} S{season:00}E{episode:00}", doctorWho, "Doctor Who (2005) Doctor Who Doctor Who 2005 S02E12"},
		{"first character", "{Series TitleFirstCharacter} {Series Year} S{season:00}E{episode:00}", breakingBad(), "B 2008 S02E12"},
		{"languages and group", "{Series Title} S{season:00}E{episode:00} {MediaInfo AudioLanguagesAll}{-Release Group}", breakingBad(), "Breaking Bad S02E12 [FR+EN]-GROUP"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			naming := core.DefaultNaming()
			naming.EpisodeFile = tt.template
			if err := naming.Validate(); err != nil {
				t.Fatalf("Validate() = %v", err)
			}

			got := naming.EpisodePath(tt.media, []core.Unit{phoenix}, facts)
			if file := got[strings.LastIndex(got, "/")+1:]; file != tt.want+".mkv" {
				t.Errorf("EpisodePath() file = %q, want %q", file, tt.want+".mkv")
			}
		})
	}
}

func TestMultiEpisodeStyles(t *testing.T) {
	t.Parallel()
	facts := core.FileFacts{Extension: ".mkv"}
	three := []core.Unit{mandala, phoenix, abq}

	tests := []struct {
		style    core.MultiEpisodeStyle
		template string
		want     string
	}{
		{core.MultiEpisodeExtend, "{Series Title} - S{season:00}E{episode:00} - {Episode Title}", "Breaking Bad - S02E11-12-13 - Mandala + Phoenix + ABQ"},
		{core.MultiEpisodeDuplicate, "{Series Title} - S{season:00}E{episode:00}", "Breaking Bad - S02E11.S02E12.S02E13"},
		{core.MultiEpisodeRepeat, "{Series Title} - S{season:00}E{episode:00}", "Breaking Bad - S02E11E12E13"},
		{core.MultiEpisodeScene, "{Series Title} - S{season:00}E{episode:00}", "Breaking Bad - S02E11-E12-E13"},
		{core.MultiEpisodeRange, "{Series Title} - S{season:00}E{episode:00}", "Breaking Bad - S02E11-13"},
		{core.MultiEpisodePrefixedRange, "{Series Title} - S{season:00}E{episode:00}", "Breaking Bad - S02E11-E13"},
		{core.MultiEpisodePrefixedRange, "{Series Title} - S{season:00} E{episode:00}", "Breaking Bad - S02 E11- E13"},
		{core.MultiEpisodeRange, "{title} - S{season:00}E{episode:00} - {episode_title}", "Breaking Bad - S02E11-13 - Mandala + Phoenix + ABQ"},
		{"", "{title} - S{season:00}E{episode:00}", "Breaking Bad - S02E11-E12-E13"},
	}
	for _, tt := range tests {
		t.Run(string(tt.style)+" "+tt.template, func(t *testing.T) {
			t.Parallel()
			naming := core.DefaultNaming()
			naming.EpisodeFile = tt.template
			naming.MultiEpisode = tt.style
			if err := naming.Validate(); err != nil {
				t.Fatalf("Validate() = %v", err)
			}

			got := naming.EpisodePath(breakingBad(), three, facts)
			if file := got[strings.LastIndex(got, "/")+1:]; file != tt.want+".mkv" {
				t.Errorf("EpisodePath() file = %q, want %q", file, tt.want+".mkv")
			}
		})
	}
}

func TestRenamingOffKeepsTheNameOfTheFile(t *testing.T) {
	t.Parallel()
	naming := usersNaming()
	naming.Movies.KeepNames = true
	naming.Series.KeepNames = true
	facts := matrixFacts()
	facts.KeptName = facts.ReleaseName

	if got, want := naming.MoviePath(matrix(), facts), "The Matrix (1999)/The.Matrix.1999.REMASTERED.MULTi.1080p.BluRay.DTS-HD.5.1.x264-GROUP.mkv"; got != want {
		t.Errorf("MoviePath() = %q, want %q", got, want)
	}
	episode := core.FileFacts{KeptName: "Breaking.Bad.S02E12.1080p.WEB-DL", Extension: ".mkv"}
	if got, want := naming.EpisodePath(breakingBad(), []core.Unit{phoenix}, episode), "Breaking Bad (2008)/Season 02/Breaking.Bad.S02E12.1080p.WEB-DL.mkv"; got != want {
		t.Errorf("EpisodePath() = %q, want %q", got, want)
	}
	// Without a name to keep, the template names the file.
	if got, want := naming.MoviePath(matrix(), matrixFacts()), "The Matrix (1999)/The Matrix (1999) [EN+FR] - Bluray-1080p.mkv"; got != want {
		t.Errorf("MoviePath() without a kept name = %q, want %q", got, want)
	}
}

func TestValidateTokensOfSonarrAndRadarr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*core.NamingTemplates)
		wantIn string
	}{
		{"an unknown token", func(n *core.NamingTemplates) { n.MovieFile = "{Movie Title} {Foo Bar}" }, "{Foo Bar}"},
		{"a token of series in the name of a film", func(n *core.NamingTemplates) { n.MovieFile = "{Series Title}" }, "{Series Title}"},
		{"an episode token in the folder of a film", func(n *core.NamingTemplates) { n.MovieFolder = "{Movie Title} {Episode Title}" }, "{Episode Title}"},
		{"a film without a title", func(n *core.NamingTemplates) { n.MovieFile = "{Release Year} {Quality Full}" }, "title"},
		{"an episode without its number", func(n *core.NamingTemplates) { n.EpisodeFile = "{Series Title} - {Episode Title}" }, "{episode"},
		{"a brace left open", func(n *core.NamingTemplates) { n.MovieFile = "{Movie Title} {imdb-{ImdbId}" }, "brace"},
		{"braces three deep", func(n *core.NamingTemplates) { n.MovieFile = "{Movie Title} {a{b{ImdbId}}}" }, "brace"},
		{"an unknown colon replacement", func(n *core.NamingTemplates) { n.Movies.Colon = "semicolon" }, "colon"},
		{"an unknown multi-episode style", func(n *core.NamingTemplates) { n.MultiEpisode = "zigzag" }, "multi-episode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			naming := usersNaming()
			tt.change(&naming)

			err := naming.Validate()
			if !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("Validate() = %v, want ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), tt.wantIn) {
				t.Errorf("Validate() = %q, want it to name %q", err, tt.wantIn)
			}
		})
	}
}

func TestEveryListedTokenFitsTheTemplatesItIsListedFor(t *testing.T) {
	t.Parallel()

	for _, separator := range []string{" ", ".", "-", "_"} {
		for _, casing := range []core.NamingCase{core.NamingCaseDefault, core.NamingCaseUpper, core.NamingCaseLower} {
			for _, token := range core.NamingTokenCatalog(separator, casing) {
				for _, target := range token.Targets {
					naming := core.DefaultNaming()
					switch target {
					case core.NamingTargetMovieFile:
						naming.MovieFile = "{title} " + token.Token
					case core.NamingTargetMovieFolder:
						naming.MovieFolder = token.Token
					case core.NamingTargetSeriesFolder:
						naming.SeriesFolder = token.Token
					case core.NamingTargetSeasonFolder:
						naming.SeasonFolder = token.Token
					case core.NamingTargetEpisodeFile:
						naming.EpisodeFile = "{title} S{season:00}E{episode:00} " + token.Token
					}
					if err := naming.Validate(); err != nil {
						t.Errorf("%s in %s: Validate() = %v", token.Token, target, err)
					}
				}
			}
		}
	}
}

func TestTheCatalogWritesTokensWithTheSeparatorAndCaseAsked(t *testing.T) {
	t.Parallel()
	listed := map[string]bool{}
	for _, token := range core.NamingTokenCatalog(".", core.NamingCaseUpper) {
		listed[token.Token] = true
	}

	for _, want := range []string{"{MOVIE.TITLE}", "{SERIES.CLEANTITLEYEAR}", "{season:00}", "{AIR.DATE}", "{title}"} {
		if !listed[want] {
			t.Errorf("NamingTokenCatalog(\".\", upper) lists no %s", want)
		}
	}
	for _, preset := range core.NamingPresets() {
		naming := core.DefaultNaming()
		switch preset.Target {
		case core.NamingTargetMovieFile:
			naming.MovieFile = preset.Template
		case core.NamingTargetMovieFolder:
			naming.MovieFolder = preset.Template
		case core.NamingTargetSeriesFolder:
			naming.SeriesFolder = preset.Template
		case core.NamingTargetSeasonFolder:
			naming.SeasonFolder = preset.Template
		case core.NamingTargetEpisodeFile:
			naming.EpisodeFile = preset.Template
		}
		if err := naming.Validate(); err != nil {
			t.Errorf("preset %q: Validate() = %v", preset.Template, err)
		}
	}
}

func TestRenderTemplate(t *testing.T) {
	t.Parallel()
	naming := core.DefaultNaming()

	if got, want := naming.RenderTemplate("{Movie TitleThe}", matrix(), nil, matrixFacts()), "Matrix, The"; got != want {
		t.Errorf("RenderTemplate() = %q, want %q", got, want)
	}
	if got := naming.RenderTemplate("{Movie Collection}", matrix(), nil, matrixFacts()); got != "" {
		t.Errorf("RenderTemplate() of a token without value = %q, want nothing", got)
	}
	if got, want := naming.RenderTemplate("{Episode Title}", breakingBad(), []core.Unit{phoenix, abq}, core.FileFacts{}), "Phoenix + ABQ"; got != want {
		t.Errorf("RenderTemplate() = %q, want %q", got, want)
	}
}
