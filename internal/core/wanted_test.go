package core_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func number(n int) *int { return &n }

func TestDecideRejectsAReleaseThatIsNotWhatIsWanted(t *testing.T) {
	t.Parallel()

	film := core.Wanted{Kind: core.MediaKindMovie, Titles: []string{"Amélie", "Le Fabuleux Destin d'Amélie Poulain"}, Year: 2001}
	series := core.Wanted{Kind: core.MediaKindSeries, Titles: []string{"Marvel's Agents of S.H.I.E.L.D."}, Year: 2013}
	dubbed := core.Wanted{
		Kind: core.MediaKindSeries, Titles: []string{"The Simpsons", "The Simpsons", "Les Simpson"}, Year: 1989, Season: number(37),
	}
	remade := core.Wanted{Kind: core.MediaKindMovie, Titles: []string{"Dune"}, Year: 2021, Homonyms: true}
	numbered := remade
	numbered.IMDBID = "tt1160419"
	episode := series
	episode.Season, episode.Episode = number(2), number(5)
	season := series
	season.Season = number(2)
	anime := core.Wanted{Kind: core.MediaKindSeries, Titles: []string{"One Piece"}, Year: 1999, Season: number(1), Episode: number(8)}
	animeNumbered := anime
	animeNumbered.TVDBID = 81797

	tests := []struct {
		name    string
		wanted  core.Wanted
		release core.ReleaseInfo
		want    []core.RejectionReason
	}{
		{"the film, written without its accent", film, core.ReleaseInfo{Title: "Amelie", Year: 2001}, nil},
		{"the film under its original title", film, core.ReleaseInfo{Title: "Le Fabuleux Destin d Amelie Poulain"}, nil},
		{"the film dated a year off", film, core.ReleaseInfo{Title: "Amelie", Year: 2002}, nil},
		{"another film", film, core.ReleaseInfo{Title: "Amelie 2", Year: 2001}, []core.RejectionReason{core.RejectWrongTitle}},
		{"a name whose title could not be read", film, core.ReleaseInfo{}, []core.RejectionReason{core.RejectWrongTitle}},
		{"a film of the same title from another year", film, core.ReleaseInfo{Title: "Amélie", Year: 1987}, []core.RejectionReason{core.RejectWrongYear}},
		{"a film without a year, no other film of its title", film, core.ReleaseInfo{Title: "Amelie"}, nil},
		{"a film without a year, another film of its title", remade, core.ReleaseInfo{Title: "Dune"}, []core.RejectionReason{core.RejectYearUnknown}},
		{"a film with its year, another film of its title", remade, core.ReleaseInfo{Title: "Dune", Year: 2021}, nil},
		{"a film without a year the indexer numbers as the wanted one", numbered, core.ReleaseInfo{Title: "Dune", IMDBID: "tt1160419"}, nil},
		{"a film without a year the indexer numbers as another", numbered, core.ReleaseInfo{Title: "Dune", IMDBID: "tt0087182"}, []core.RejectionReason{core.RejectYearUnknown}},
		{
			"the other film of the title", remade,
			core.ReleaseInfo{Title: "Dune", Year: 1984},
			[]core.RejectionReason{core.RejectWrongYear},
		},
		{
			"an episode when a film is wanted", film,
			core.ReleaseInfo{Title: "Amelie", Seasons: []int{1}, Episodes: []int{1}},
			[]core.RejectionReason{core.RejectWrongUnit},
		},
		{
			"an episode numbered from the first of a series when a film is wanted", film,
			core.ReleaseInfo{Title: "Amelie", Absolute: []int{237}},
			[]core.RejectionReason{core.RejectWrongUnit},
		},
		{
			"a season under the title of another country, followed by the year", dubbed,
			core.ReleaseInfo{Title: "Les Simpson 1989", Seasons: []int{37}},
			nil,
		},

		{"the episode of the series of its year", anime, core.ReleaseInfo{Title: "One Piece", Year: 1999, Seasons: []int{1}, Episodes: []int{8}}, nil},
		{"the episode of a series dated a year off", anime, core.ReleaseInfo{Title: "One Piece", Year: 2000, Seasons: []int{1}, Episodes: []int{8}}, nil},
		{
			"the episode of another series of the same title", anime,
			core.ReleaseInfo{Title: "One Piece", Year: 2023, Seasons: []int{1}, Episodes: []int{8}},
			[]core.RejectionReason{core.RejectWrongYear},
		},
		{
			"another series of the same title the indexer numbers as the wanted one", animeNumbered,
			core.ReleaseInfo{Title: "One Piece", Year: 2023, Seasons: []int{1}, Episodes: []int{8}, TVDBID: 81797},
			nil,
		},
		{"the episode", episode, core.ReleaseInfo{Title: "Marvels Agents of S H I E L D", Seasons: []int{2}, Episodes: []int{5}}, nil},
		{"the episode, the title followed by the year", episode, core.ReleaseInfo{Title: "Marvels Agents of SHIELD 2013", Seasons: []int{2}, Episodes: []int{5}}, nil},
		{"the episode among several", episode, core.ReleaseInfo{Title: "Marvel's Agents of S.H.I.E.L.D.", Seasons: []int{2}, Episodes: []int{4, 5}}, nil},
		{"the whole season the episode is in", episode, core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{2}}, nil},
		{
			"another episode of the season", episode,
			core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{2}, Episodes: []int{6}},
			[]core.RejectionReason{core.RejectWrongUnit},
		},
		{
			"the same episode of another season", episode,
			core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{3}, Episodes: []int{5}},
			[]core.RejectionReason{core.RejectWrongUnit},
		},
		{"the season, as a pack", season, core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{2}}, nil},
		{"the season, among several", season, core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{1, 2, 3}}, nil},
		{"an episode of the season", season, core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{2}, Episodes: []int{1}}, nil},
		{"any part of the series", series, core.ReleaseInfo{Title: "Marvels Agents of SHIELD", Seasons: []int{6}, Episodes: []int{1}}, nil},
		{
			"a series release that names no season", series,
			core.ReleaseInfo{Title: "Marvels Agents of SHIELD"},
			[]core.RejectionReason{core.RejectWrongUnit},
		},
		{
			"another series, another episode", episode,
			core.ReleaseInfo{Title: "Agent Carter", Seasons: []int{1}, Episodes: []int{5}},
			[]core.RejectionReason{core.RejectWrongTitle, core.RejectWrongUnit},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			release := tt.release
			release.Source, release.Resolution, release.Revision = core.SourceWebDL, 1080, 1
			decision := core.Decide(core.Target{Profile: hd(t), Wanted: &tt.wanted}, release)

			var got []core.RejectionReason
			for _, rejection := range decision.Rejections {
				got = append(got, rejection.Reason)
			}
			if !reflect.DeepEqual(got, tt.want) || decision.Accepted != (len(tt.want) == 0) {
				t.Errorf("Decide() rejected for %v (accepted %v), want %v", got, decision.Accepted, tt.want)
			}
		})
	}
}

func TestDecideReadsATitleHoweverItIsSpelled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		title   string
		release string
		want    bool
	}{
		{"a macron dropped", "Shōgun", "Shogun", true},
		{"a letter of Latin Extended-A dropped", "Łódź Story", "Lodz Story", true},
		{"a Vietnamese letter dropped", "Đất Rừng Phương Nam", "Dat Rung Phuong Nam", true},
		{"an accent written as a combining mark", "Shōgun", "Shogun", true},
		{"a sequel numbered in Roman numerals", "Rocky II", "Rocky 2", true},
		{"a sequel numbered in Arabic numerals", "Rocky 2", "Rocky II", true},
		{"a Roman numeral in lower case", "Star Wars Episode IV A New Hope", "star wars episode iv a new hope", true},
		{"the first of a saga is not its sequel", "Rocky", "Rocky II", false},
		{"two sequels are not one another", "Rocky III", "Rocky II", false},
		{"a pronoun that reads as a numeral", "I, Robot", "I Robot", true},
		{"a letter that reads as a numeral", "V for Vendetta", "V for Vendetta", true},
		{"a word of Roman letters that is no numeral", "Vixen", "Vixen", true},
		{"an invalid numeral stays a word", "IIII", "4", false},
		{"and written as an ampersand", "Mr. & Mrs. Smith", "Mr and Mrs Smith", true},
		{"and written in French", "Mr. & Mrs. Smith", "Mr et Mrs Smith", true},
		{"and written in French in the title", "Bonnie et Clyde", "Bonnie and Clyde", true},
		{"the article left out of the release", "The Office", "Office", true},
		{"the article left out of the title", "Office", "The Office", true},
		{"a French article left out", "Les Misérables", "Miserables", true},
		{"an article is not a whole title", "The", "", false},
		{"another word left out is another title", "The Office Party", "Office", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wanted := core.Wanted{Kind: core.MediaKindMovie, Titles: []string{tt.title}}
			release := core.ReleaseInfo{Title: tt.release, Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
			decision := core.Decide(core.Target{Profile: hd(t), Wanted: &wanted}, release)
			if decision.Accepted != tt.want {
				t.Errorf("Decide(%q for %q) accepted %v, want %v (%v)", tt.release, tt.title, decision.Accepted, tt.want, decision.Rejections)
			}
		})
	}
}

func TestSearchText(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"The Matrix":                      "The Matrix",
		"Spider-Man: No Way Home":         "Spider Man No Way Home",
		"Amélie":                          "Amelie",
		"Marvel's Agents of S.H.I.E.L.D.": "Marvels Agents of S H I E L D",
		"  Mr. & Mrs. Smith ":             "Mr and Mrs Smith",
		"Cœur de pirate":                  "Coeur de pirate",
		"Shōgun":                          "Shogun",
		"Łódź Ćwiczy Żółw":                "Lodz Cwiczy Zolw",
		"Ærø Şişli Ğ Đặng Thị":            "Aero Sisli G Dang Thi",
		"Shōgun":                         "Shogun",
	}
	for title, want := range tests {
		if got := core.SearchText(title); got != want {
			t.Errorf("SearchText(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestCompareDecisionsOrdersTheBestFirst(t *testing.T) {
	t.Parallel()

	rejected := core.Decision{QualityRank: 1, FormatScore: 500}
	other := core.Decision{Accepted: true, Language: core.LanguageOther, QualityRank: 1}
	second := core.Decision{Accepted: true, Language: core.LanguageWanted, QualityRank: 2, FormatScore: 10, Revision: 1}
	scored := core.Decision{Accepted: true, Language: core.LanguageWanted, QualityRank: 1, FormatScore: 10, Revision: 1}
	plain := core.Decision{Accepted: true, Language: core.LanguageWanted, QualityRank: 1, Revision: 2}
	proper := core.Decision{Accepted: true, Language: core.LanguageWanted, QualityRank: 1, FormatScore: 10, Revision: 2}
	unranked := core.Decision{Language: core.LanguageWanted}

	// Accepted first; then the wanted language, the quality, the score of
	// the formats, the revision.
	want := []core.Decision{proper, scored, plain, second, other, rejected, unranked}
	got := []core.Decision{unranked, rejected, other, second, plain, scored, proper}
	slices.SortStableFunc(got, core.CompareDecisions)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sorted = %+v\nwant %+v", got, want)
	}
}

func TestDecideRejectsABlockedRelease(t *testing.T) {
	t.Parallel()

	target := core.Target{Profile: hd(t), Blocked: []core.BlockedRelease{{ReleaseName: "The.Matrix.1999.1080p.BluRay.x264-BAD"}, {ReleaseName: " Another.Release-GRP "}}}
	release := func(name string) core.ReleaseInfo {
		return core.ReleaseInfo{Name: name, Source: core.SourceBluray, Resolution: 1080, Revision: 1}
	}

	// The same name, however it is cased: it failed once, it is not taken
	// again.
	blocked := core.Decide(target, release("the.matrix.1999.1080p.bluray.x264-bad"))
	if want := []core.Rejection{{Reason: core.RejectBlocklisted}}; blocked.Accepted || !reflect.DeepEqual(blocked.Rejections, want) {
		t.Errorf("Decide(blocked) = %+v, want it rejected as blocklisted", blocked)
	}
	if other := core.Decide(target, release("The.Matrix.1999.1080p.BluRay.x264-GOOD")); !other.Accepted {
		t.Errorf("Decide(another release) = %+v, want it accepted", other)
	}
	if unnamed := core.Decide(target, release("")); !unnamed.Accepted {
		t.Errorf("Decide(a release without name) = %+v, want it accepted: nothing names it in the blocklist", unnamed)
	}
}

func TestHasHomonym(t *testing.T) {
	t.Parallel()

	dune := core.Media{Kind: core.MediaKindMovie, Title: "Dune", Year: 2021, TMDBID: 438631}
	tests := []struct {
		name  string
		media core.Media
		found []core.TitleMetadata
		want  bool
	}{
		{"nothing else found", dune, []core.TitleMetadata{{Kind: core.MediaKindMovie, TMDBID: 438631, Title: "Dune"}}, false},
		{
			"an earlier film of the same title", dune,
			[]core.TitleMetadata{{Kind: core.MediaKindMovie, TMDBID: 438631, Title: "Dune"}, {Kind: core.MediaKindMovie, TMDBID: 841, Title: "Dune"}},
			true,
		},
		{
			"a film whose original title is the same", dune,
			[]core.TitleMetadata{{Kind: core.MediaKindMovie, TMDBID: 9, Title: "Dune, le film", OriginalTitle: "Dune"}},
			true,
		},
		{
			"films whose titles only start the same", dune,
			[]core.TitleMetadata{{Kind: core.MediaKindMovie, TMDBID: 693134, Title: "Dune: Part Two"}, {Kind: core.MediaKindMovie, TMDBID: 7, Title: "Dune Drifter"}},
			false,
		},
		{
			"a series of the same title", dune,
			[]core.TitleMetadata{{Kind: core.MediaKindSeries, TMDBID: 5, Title: "Dune"}},
			false,
		},
		{
			"a series has no homonym to fear",
			core.Media{Kind: core.MediaKindSeries, Title: "Dune", TMDBID: 5},
			[]core.TitleMetadata{{Kind: core.MediaKindSeries, TMDBID: 6, Title: "Dune"}},
			false,
		},
	}
	for _, tt := range tests {
		if got := core.HasHomonym(tt.media, tt.found); got != tt.want {
			t.Errorf("%s: HasHomonym() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
