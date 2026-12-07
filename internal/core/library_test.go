package core

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// summary is a series of ten episodes out, eight of them held in WEB-DL
// 1080p (5 GB), and two more to come, in version 7 under root folder 2.
func summary() MediaSummary {
	return MediaSummary{
		MediaID:          1,
		Kind:             MediaKindSeries,
		Title:            "Kaamelott",
		OriginalTitle:    "Kaamelott",
		Year:             2005,
		OriginalLanguage: "fr",
		RuntimeMinutes:   7,
		Monitored:        true,
		AddedAt:          time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
		TMDBID:           1408,
		Versions:         []VersionSummary{{ID: 7, RootFolderID: 2}},
		Seasons:          6,
		Units:            12,
		Released:         10,
		Held:             8,
		NextRelease:      time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		LastRelease:      time.Date(2009, 10, 31, 0, 0, 0, 0, time.UTC),
		FileGroups:       []FileGroup{{VersionID: 7, Quality: QualityWebDL1080p, Units: 8, Files: 8, Size: 5_000_000_000}},
		AudioLanguages:   []string{"fr"},
	}
}

func profile(t *testing.T, id int64, cutoff Quality, defaultFor ...MediaKind) QualityProfile {
	t.Helper()
	p, err := NewQualityProfile("profile", []Quality{QualityBluray2160p, QualityWebDL2160p, QualityBluray1080p, QualityWebDL1080p}, cutoff, true, defaultFor)
	if err != nil {
		t.Fatalf("NewQualityProfile() error = %v", err)
	}
	p.ID = id

	return p
}

func TestMediaSummaryStates(t *testing.T) {
	tests := []struct {
		name   string
		change func(*MediaSummary)
		in     []LibraryState
	}{
		{"episodes out missing, more to come", func(*MediaSummary) {}, []LibraryState{LibraryStateIncomplete, LibraryStateUpcoming}},
		{"everything out held, nothing to come", func(s *MediaSummary) { s.Held, s.Units = 10, 10 }, []LibraryState{LibraryStateComplete}},
		{"nothing held", func(s *MediaSummary) { s.Held, s.FileGroups = 0, nil }, []LibraryState{LibraryStateIncomplete, LibraryStateNoFile, LibraryStateUpcoming}},
		{"a film not out yet", func(s *MediaSummary) {
			s.Kind, s.Units, s.Released, s.Held, s.Seasons, s.FileGroups = MediaKindMovie, 1, 0, 0, 0, nil
		}, []LibraryState{LibraryStateNoFile, LibraryStateUpcoming}},
		{"held below the cutoff", func(s *MediaSummary) { s.Held, s.Units, s.BelowCutoff = 10, 10, 3 }, []LibraryState{LibraryStateComplete, LibraryStateCutoffUnmet}},
	}
	all := []LibraryState{LibraryStateComplete, LibraryStateIncomplete, LibraryStateNoFile, LibraryStateUpcoming, LibraryStateCutoffUnmet}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := summary()
			tt.change(&s)
			var in []LibraryState
			for _, state := range all {
				if s.In(state) {
					in = append(in, state)
				}
			}
			if !slices.Equal(in, tt.in) {
				t.Errorf("states = %v, want %v", in, tt.in)
			}
		})
	}
}

func TestMediaSummaryWithProfiles(t *testing.T) {
	s := summary()
	s.FileGroups = append(s.FileGroups, FileGroup{VersionID: 7, Quality: QualityWebDL2160p, Units: 2, Files: 1, Size: 9_000_000_000})

	t.Run("the default of the kind applies, and counts what is below its cutoff", func(t *testing.T) {
		got := s.WithProfiles([]QualityProfile{profile(t, 4, QualityBluray2160p, MediaKindMovie), profile(t, 5, QualityWebDL2160p, MediaKindSeries)})
		if got.Versions[0].EffectiveQualityProfileID != 5 {
			t.Errorf("effective profile = %d, want 5", got.Versions[0].EffectiveQualityProfileID)
		}
		if got.BelowCutoff != 8 {
			t.Errorf("below cutoff = %d, want the 8 episodes in 1080p", got.BelowCutoff)
		}
	})

	t.Run("the version's own profile wins", func(t *testing.T) {
		own := s
		own.Versions = []VersionSummary{{ID: 7, RootFolderID: 2, QualityProfileID: 4}}
		got := own.WithProfiles([]QualityProfile{profile(t, 4, QualityWebDL1080p), profile(t, 5, QualityBluray2160p, MediaKindSeries)})
		if got.Versions[0].EffectiveQualityProfileID != 4 || got.BelowCutoff != 0 {
			t.Errorf("profile %d, below cutoff %d, want 4 and 0", got.Versions[0].EffectiveQualityProfileID, got.BelowCutoff)
		}
	})

	t.Run("without a profile nothing is below a cutoff", func(t *testing.T) {
		if got := s.WithProfiles(nil); got.BelowCutoff != 0 || got.Versions[0].EffectiveQualityProfileID != 0 {
			t.Errorf("got %+v", got.Versions)
		}
	})

	t.Run("sizes, files and qualities add up, the best quality first", func(t *testing.T) {
		if s.SizeOnDisk() != 14_000_000_000 || s.Files() != 9 {
			t.Errorf("size %d, files %d", s.SizeOnDisk(), s.Files())
		}
		want := []QualityCount{{QualityWebDL2160p, 2}, {QualityWebDL1080p, 8}}
		if got := s.Qualities(); !slices.Equal(got, want) {
			t.Errorf("Qualities() = %v, want %v", got, want)
		}
	})
}

func TestLibraryCriteriaSearchLeavesOutAccentsAndApostrophes(t *testing.T) {
	summary := MediaSummary{Kind: MediaKindSeries, Title: "L'amour est dans le pré", OriginalTitle: "L'amour est dans le pré"}
	for search, keep := range map[string]bool{
		"L'amour est dans le pré": true,
		"L’amour est dans le pré": true,
		"amour est dans le pre":   true,
		"LAMOUR EST DANS LE PRÉ":  true,
		"l amour":                 true,
		"pré-":                    true,
		"l'amour est encore":      false,
	} {
		if got := (LibraryCriteria{Search: search}).Keep(summary); got != keep {
			t.Errorf("Keep(search %q) = %v, want %v", search, got, keep)
		}
	}
}

func TestLibraryCriteriaKeep(t *testing.T) {
	yes, no := true, false
	size := func(n int64) *int64 { return &n }
	minutes := func(n int) *int { return &n }
	tests := []struct {
		name     string
		criteria LibraryCriteria
		keep     bool
	}{
		{"no criteria", LibraryCriteria{}, true},
		{"its kind", LibraryCriteria{Kind: MediaKindSeries}, true},
		{"another kind", LibraryCriteria{Kind: MediaKindMovie}, false},
		{"its title, whatever the case", LibraryCriteria{Search: " kAAm "}, true},
		{"another title", LibraryCriteria{Search: "stargate"}, false},
		{"its TMDb number", LibraryCriteria{TMDBID: 1408}, true},
		{"another TMDb number", LibraryCriteria{TMDBID: 1}, false},
		{"monitored", LibraryCriteria{Monitored: &yes}, true},
		{"unmonitored", LibraryCriteria{Monitored: &no}, false},
		{"one of its states", LibraryCriteria{States: []LibraryState{LibraryStateComplete, LibraryStateIncomplete}}, true},
		{"none of its states", LibraryCriteria{States: []LibraryState{LibraryStateComplete, LibraryStateNoFile}}, false},
		{"its profile", LibraryCriteria{QualityProfileIDs: []int64{3, 5}}, true},
		{"another profile", LibraryCriteria{QualityProfileIDs: []int64{3}}, false},
		{"a quality it holds", LibraryCriteria{Qualities: []Quality{QualityRemux2160p, QualityWebDL1080p}}, true},
		{"a quality it lacks", LibraryCriteria{Qualities: []Quality{QualityRemux2160p}}, false},
		{"its root folder", LibraryCriteria{RootFolderIDs: []int64{2}}, true},
		{"another root folder", LibraryCriteria{RootFolderIDs: []int64{1}}, false},
		{"within the sizes", LibraryCriteria{SizeMin: size(5_000_000_000), SizeMax: size(5_000_000_000)}, true},
		{"too small", LibraryCriteria{SizeMin: size(5_000_000_001)}, false},
		{"too large", LibraryCriteria{SizeMax: size(4_999_999_999)}, false},
		{"within the years", LibraryCriteria{YearFrom: 2000, YearTo: 2005}, true},
		{"before the years", LibraryCriteria{YearFrom: 2006}, false},
		{"its language", LibraryCriteria{OriginalLanguages: []string{"en", "fr"}}, true},
		{"another language", LibraryCriteria{OriginalLanguages: []string{"en"}}, false},
		{"an audio track it has", LibraryCriteria{AudioLanguages: []string{"fr"}}, true},
		{"an audio track it lacks", LibraryCriteria{AudioLanguages: []string{"en"}}, false},
		{"added since", LibraryCriteria{AddedFrom: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}, true},
		{"added before the bound only", LibraryCriteria{AddedTo: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}, false},
		{"within the runtimes", LibraryCriteria{RuntimeMin: minutes(5), RuntimeMax: minutes(7)}, true},
		{"too short", LibraryCriteria{RuntimeMin: minutes(8)}, false},
		{"every criterion it meets", LibraryCriteria{Kind: MediaKindSeries, Monitored: &yes, RootFolderIDs: []int64{2}, YearFrom: 2005}, true},
		{"one criterion it misses", LibraryCriteria{Kind: MediaKindSeries, Monitored: &yes, RootFolderIDs: []int64{1}}, false},
	}
	s := summary()
	s.Versions[0].EffectiveQualityProfileID = 5
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.criteria.Keep(s); got != tt.keep {
				t.Errorf("Keep() = %v, want %v", got, tt.keep)
			}
		})
	}

	t.Run("an unknown year or runtime is left out by a bound", func(t *testing.T) {
		unknown := s
		unknown.Year, unknown.RuntimeMinutes = 0, 0
		if (LibraryCriteria{YearTo: 3000}).Keep(unknown) || (LibraryCriteria{RuntimeMax: minutes(10000)}).Keep(unknown) {
			t.Error("kept a media of unknown year or runtime")
		}
	})
}

func TestLibraryCriteriaValidate(t *testing.T) {
	size := func(n int64) *int64 { return &n }
	minutes := func(n int) *int { return &n }
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	bad := map[string]LibraryCriteria{
		"unknown kind":          {Kind: "book"},
		"unknown state":         {States: []LibraryState{"lost"}},
		"unknown quality":       {Qualities: []Quality{"vhs"}},
		"profile id 0":          {QualityProfileIDs: []int64{0}},
		"negative size":         {SizeMin: size(-1)},
		"sizes reversed":        {SizeMin: size(2), SizeMax: size(1)},
		"year out of range":     {YearFrom: 99},
		"years reversed":        {YearFrom: 2010, YearTo: 2000},
		"not a language code":   {AudioLanguages: []string{"fra"}},
		"added bounds reversed": {AddedFrom: day.AddDate(0, 0, 1), AddedTo: day},
		"runtimes reversed":     {RuntimeMin: minutes(90), RuntimeMax: minutes(60)},
		"runtime out of range":  {RuntimeMax: minutes(10001)},
	}
	for name, criteria := range bad {
		if err := criteria.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Validate() = %v, want ErrInvalid", name, err)
		}
	}
	good := LibraryCriteria{
		Kind: MediaKindMovie, States: []LibraryState{LibraryStateCutoffUnmet}, Qualities: []Quality{QualityRemux2160p},
		SizeMin: size(0), SizeMax: size(0), YearFrom: 1800, YearTo: 3000, OriginalLanguages: []string{"fr"},
		AddedFrom: day, AddedTo: day, RuntimeMin: minutes(0), RuntimeMax: minutes(10000),
	}
	if err := good.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestLibrarySortCompare(t *testing.T) {
	media := func(id int64, title string, change func(*MediaSummary)) MediaSummary {
		s := summary()
		s.MediaID, s.Title = id, title
		if change != nil {
			change(&s)
		}

		return s
	}
	ids := func(items []MediaSummary) []int64 {
		out := make([]int64, 0, len(items))
		for _, item := range items {
			out = append(out, item.MediaID)
		}

		return out
	}
	noYear := func(s *MediaSummary) { s.Year = 0 }
	nothingHeld := func(s *MediaSummary) { s.FileGroups, s.Held = nil, 0 }
	bluray := func(s *MediaSummary) {
		s.FileGroups = []FileGroup{{Quality: QualityBluray2160p, Units: 1, Files: 1, Size: 1}}
	}
	tests := []struct {
		name  string
		sort  LibrarySort
		items []MediaSummary
		want  []int64
	}{
		{"order of addition", LibrarySort{}, []MediaSummary{media(3, "c", nil), media(1, "a", nil), media(2, "b", nil)}, []int64{1, 2, 3}},
		{"order of addition, newest first", LibrarySort{Descending: true}, []MediaSummary{media(1, "a", nil), media(3, "c", nil), media(2, "b", nil)}, []int64{3, 2, 1}},
		{"title, accents and case aside", LibrarySort{Field: LibrarySortTitle}, []MediaSummary{media(1, "Zig", nil), media(2, "école", nil), media(3, "Dune", nil)}, []int64{3, 2, 1}},
		{"year, unknown last", LibrarySort{Field: LibrarySortYear}, []MediaSummary{media(1, "a", noYear), media(2, "b", func(s *MediaSummary) { s.Year = 2010 }), media(3, "c", nil)}, []int64{3, 2, 1}},
		{"year descending, unknown still last", LibrarySort{Field: LibrarySortYear, Descending: true}, []MediaSummary{media(1, "a", noYear), media(2, "b", func(s *MediaSummary) { s.Year = 2010 }), media(3, "c", nil)}, []int64{2, 3, 1}},
		{"ties by title then addition", LibrarySort{Field: LibrarySortYear}, []MediaSummary{media(3, "b", nil), media(2, "b", nil), media(1, "c", nil)}, []int64{2, 3, 1}},
		{"size", LibrarySort{Field: LibrarySortSize, Descending: true}, []MediaSummary{media(1, "a", nothingHeld), media(2, "b", nil), media(3, "c", bluray)}, []int64{2, 3, 1}},
		{"progress, nothing out last", LibrarySort{Field: LibrarySortProgress}, []MediaSummary{
			media(1, "a", func(s *MediaSummary) { s.Released, s.Held = 0, 0 }),
			media(2, "b", func(s *MediaSummary) { s.Released, s.Held = 4, 4 }),
			media(3, "c", func(s *MediaSummary) { s.Released, s.Held = 3, 1 }),
		}, []int64{3, 2, 1}},
		{"quality, from the worst, nothing held last", LibrarySort{Field: LibrarySortQuality}, []MediaSummary{media(1, "a", nothingHeld), media(2, "b", bluray), media(3, "c", nil)}, []int64{3, 2, 1}},
		{"next release, none last", LibrarySort{Field: LibrarySortNextRelease}, []MediaSummary{
			media(1, "a", func(s *MediaSummary) { s.NextRelease = time.Time{} }),
			media(2, "b", func(s *MediaSummary) { s.NextRelease = s.NextRelease.AddDate(0, 0, 1) }),
			media(3, "c", nil),
		}, []int64{3, 2, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.sort.Validate(); err != nil {
				t.Fatalf("Validate() = %v", err)
			}
			items := slices.Clone(tt.items)
			slices.SortFunc(items, tt.sort.Compare)
			if got := ids(items); !slices.Equal(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
			sorted := tt.sort.Sorted(tt.items)
			if got := ids(sorted); !slices.Equal(got, tt.want) {
				t.Errorf("Sorted() = %v, want %v", got, tt.want)
			}
			for i, item := range sorted {
				if after := tt.sort.After(sorted, item); after != i+1 {
					t.Errorf("After(media %d) = %d, want %d", item.MediaID, after, i+1)
				}
			}
		})
	}

	if err := (LibrarySort{Field: "rating"}).Validate(); !errors.Is(err, ErrInvalid) {
		t.Errorf("Validate(rating) = %v, want ErrInvalid", err)
	}
}

func TestNewLibraryFilter(t *testing.T) {
	filter, err := NewLibraryFilter("  Films 4K ", LibraryCriteria{Kind: MediaKindMovie})
	if err != nil || filter.Name != "Films 4K" || filter.Criteria.Kind != MediaKindMovie {
		t.Fatalf("NewLibraryFilter() = %+v, %v", filter, err)
	}
	for name, input := range map[string]struct {
		name     string
		criteria LibraryCriteria
	}{
		"blank name":       {"  ", LibraryCriteria{}},
		"name too long":    {string(make([]rune, 101)), LibraryCriteria{}},
		"invalid criteria": {"Bad", LibraryCriteria{Kind: "book"}},
	} {
		if _, err := NewLibraryFilter(input.name, input.criteria); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestLibraryCriteriaAt(t *testing.T) {
	now := time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC)
	week := LibraryCriteria{AddedWithinDays: 7}.At(now)
	if !week.AddedFrom.Equal(now.AddDate(0, 0, -7)) || week.AddedWithinDays != 0 {
		t.Errorf("At() = %+v, want added from a week ago", week)
	}
	later := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
	if got := (LibraryCriteria{AddedWithinDays: 7, AddedFrom: later}).At(now); !got.AddedFrom.Equal(later) {
		t.Errorf("At() kept %v, want the later bound %v", got.AddedFrom, later)
	}
	s := summary()
	if !week.Keep(s) || (LibraryCriteria{AddedWithinDays: 1}).At(now).Keep(s) {
		t.Error("a media added six days ago is in the last week and not in the last day")
	}
	if err := (LibraryCriteria{AddedWithinDays: 36501}).Validate(); !errors.Is(err, ErrInvalid) {
		t.Errorf("Validate(36501 days) = %v, want ErrInvalid", err)
	}
}
