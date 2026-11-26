package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// usersFormats are the formats the user pasted from Radarr and Sonarr.
func usersFormats() core.NamingTemplates {
	naming := core.DefaultNaming()
	naming.MovieFolder = "{Movie Title} ({Release Year})"
	naming.MovieFile = "{Movie Title} ({Release Year}) {MediaInfo AudioLanguages} - {Quality Full}"
	naming.SeriesFolder = "{Series TitleYear}"
	naming.EpisodeFile = "{Series Title} - S{season:00} E{episode:00} {MediaInfo AudioLanguages} {Quality Full}"
	naming.Series.Colon = core.ColonSmart
	naming.MultiEpisode = core.MultiEpisodePrefixedRange

	return naming
}

func TestTheNamingOptionsAreKept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)

	changed := app.ImportSettings{Mode: core.ImportHardlink, Naming: usersFormats()}
	changed.Naming.Movies = core.NamingOptions{KeepNames: true, DropIllegal: true, Colon: core.ColonDelete}
	saved, err := f.importer.SetSettings(ctx, changed)
	if err != nil {
		t.Fatalf("SetSettings() error = %v", err)
	}
	got, err := f.importer.Settings(ctx)
	if err != nil || got.Naming != saved.Naming || got.Naming.Movies != changed.Naming.Movies ||
		got.Naming.Series.Colon != core.ColonSmart || got.Naming.MultiEpisode != core.MultiEpisodePrefixedRange {
		t.Errorf("Settings() = %+v, %v; want the options saved", got.Naming, err)
	}

	examples, err := app.PreviewNaming(got.Naming)
	if err != nil {
		t.Fatal(err)
	}
	want := app.NamingExamples{
		Movie:        "The Matrix (1999)/The.Matrix.1999.REMASTERED.MULTi.1080p.BluRay.DTS-HD.5.1.x264-GROUP.mkv",
		Episode:      "Breaking Bad (2008)/Season 02/Breaking Bad - S02 E12 [EN+FR] WEBDL-1080p.mkv",
		MultiEpisode: "Breaking Bad (2008)/Season 02/Breaking Bad - S02 E12- E13 [EN+FR] WEBDL-1080p.mkv",
		Special:      "Breaking Bad (2008)/Specials/Breaking Bad - S00 E01 [EN+FR] WEBDL-1080p.mkv",
	}
	if examples != want {
		t.Errorf("PreviewNaming() = %+v\nwant %+v", examples, want)
	}
}

func TestTheUsersFormatsAtImport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keep bool
		want string
	}{
		{"renamed", false, "The Matrix (1999)/The Matrix (1999) - Bluray-1080p.mkv"},
		{"not renamed: the release names the only video", true, "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newImporter(t)
			naming := usersFormats()
			naming.Movies.KeepNames = tt.keep
			if _, err := f.importer.SetSettings(ctx, app.ImportSettings{Mode: core.ImportHardlink, Naming: naming}); err != nil {
				t.Fatal(err)
			}
			film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
			const release = "The.Matrix.1999.1080p.BluRay.x264-GRP"
			f.download(t, release+"/the.matrix.1999.1080p.bluray.x264-grp.mkv", 5000)
			grab := f.completed(t, film, film.Units[0].ID, release, "/remote/"+release)

			result, err := f.importer.Import(ctx, grab.ID)
			if err != nil || len(result.Imported) != 1 || result.Imported[0].Path != tt.want {
				t.Fatalf("Import() = %+v, %v; want the film at %q", result.Imported, err, tt.want)
			}
			if !f.inLibrary(tt.want) {
				t.Errorf("the library does not hold %q", tt.want)
			}
		})
	}
}

func TestNamingTokenExamples(t *testing.T) {
	t.Parallel()
	tokens, presets := app.NamingTokenExamples(" ", core.NamingCaseDefault)

	want := map[string][2]string{
		"{Movie Title}":                     {"The Matrix", ""},
		"{Movie TitleThe}":                  {"Matrix, The", ""},
		"{Series TitleYear}":                {"", "Breaking Bad (2008)"},
		"{ImdbId}":                          {"tt0133093", "tt0903747"},
		"{absolute:000}":                    {"", "019"},
		"{Quality Full}":                    {"Bluray-1080p", "WEBDL-1080p"},
		"{MediaInfo AudioLanguages}":        {"[EN+FR]", "[EN+FR]"},
		"{Custom Formats}":                  {"MULTi VFF", "MULTi"},
		"{Movie Collection}":                {"", ""},
		"{season:00}":                       {"", "02"},
		"{MediaInfo VideoDynamicRangeType}": {"", ""},
		"{Original Title}":                  {"The.Matrix.1999.REMASTERED.MULTi.1080p.BluRay.DTS-HD.5.1.x264-GROUP", "Breaking.Bad.S02E12.MULTi.1080p.WEB-DL.DDP5.1.H264-GROUP"},
		"{title}":                           {"The Matrix", "Breaking Bad"},
		"{Custom Format:FormatName}":        {"", ""},
		"{MediaInfo SubtitleLanguagesAll}":  {"[FR]", ""},
		"{Episode CleanTitle}":              {"", "Phoenix"},
		"{Series CleanTitleTheWithoutYear}": {"", "Breaking Bad"},
		"{Movie CleanOriginalTitle}":        {"The Matrix", ""},
		"{MediaInfo Simple}":                {"h264 DTS-HD", "h264 EAC3"},
		"{Air-Date}":                        {"", "2009-05-24"},
		"{Release Year}":                    {"1999", ""},
		"{TvdbId}":                          {"", "81189"},
		"{Edition Tags}":                    {"Remastered", ""},
		"{MediaInfo AudioChannels}":         {"5.1", "5.1"},
		"{MediaInfo VideoCodec}":            {"h264", "h264"},
		"{Quality Title}":                   {"Bluray-1080p", "WEBDL-1080p"},
		"{Release Group}":                   {"GROUP", "GROUP"},
		"{Series Title}":                    {"", "Breaking Bad"},
		"{episode:00}":                      {"", "12"},
		"{MediaInfo AudioLanguagesAll}":     {"[EN+FR]", "[EN+FR]"},
		"{Movie TitleFirstCharacter}":       {"M", ""},
		"{TmdbId}":                          {"603", "1396"},
		"{Series Year}":                     {"", "2008"},
		"{MediaInfo Full}":                  {"h264 DTS-HD [EN+FR]", "h264 EAC3 [EN+FR]"},
		"{Quality Proper}":                  {"", ""},
		"{Episode Title}":                   {"", "Phoenix"},
		"{Original Filename}":               {"the.matrix.1999.remastered.multi.1080p.bluray.dts-hd.5.1.x264-group", "breaking.bad.s02e12.multi.1080p.web-dl.ddp5.1.h264-group"},
		"{Air Date}":                        {"", "2009 05 24"},
		"{Series TitleThe}":                 {"", "Breaking Bad"},
		"{MediaInfo VideoBitDepth}":         {"", ""},
		"{Release Hash}":                    {"", ""},
		"{season:0}":                        {"", "2"},
		"{MediaInfo AudioCodec}":            {"DTS-HD", "EAC3"},
		"{MediaInfo VideoDynamicRange}":     {"", ""},
		"{Series TitleFirstCharacter}":      {"", "B"},
		"{Movie OriginalTitle}":             {"The Matrix", ""},
		"{MediaInfo SubtitleLanguages}":     {"[FR]", ""},
		"{Movie CleanTitle}":                {"The Matrix", ""},
		"{Series CleanTitleYear}":           {"", "Breaking Bad 2008"},
		"{Series TitleWithoutYear}":         {"", "Breaking Bad"},
		"{Series CleanTitle}":               {"", "Breaking Bad"},
		"{Movie CleanTitleThe}":             {"Matrix, The", ""},
		"{Series CleanTitleWithoutYear}":    {"", "Breaking Bad"},
		"{Series TitleTheYear}":             {"", "Breaking Bad (2008)"},
		"{Series CleanTitleThe}":            {"", "Breaking Bad"},
		"{Series CleanTitleTheYear}":        {"", "Breaking Bad 2008"},
		"{Series TitleTheWithoutYear}":      {"", "Breaking Bad"},
		"{episode:0}":                       {"", "12"},
		"{Quality Real}":                    {"", ""},
		"{MediaInfo 3D}":                    {"", ""},
		"{Movie CollectionThe}":             {"", ""},
		"{Movie CleanCollectionThe}":        {"", ""},
		"{Movie Certification}":             {"", ""},
		"{TvMazeId}":                        {"", ""},
	}
	seen := map[string]bool{}
	for _, token := range tokens {
		expected, listed := want[token.Token]
		if !listed {
			continue
		}
		seen[token.Token] = true
		if token.Movie != expected[0] || token.Series != expected[1] {
			t.Errorf("%s gives %q on the film and %q on the episode, want %q and %q", token.Token, token.Movie, token.Series, expected[0], expected[1])
		}
	}
	for token := range want {
		if !seen[token] {
			t.Errorf("NamingTokenExamples() lists no %s", token)
		}
	}
	for _, preset := range presets {
		if preset.Example == "" {
			t.Errorf("the ready format %q gives nothing", preset.Template)
		}
	}
}
