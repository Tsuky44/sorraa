package core

import (
	"reflect"
	"testing"
	"time"
)

func TestUnitSearchFailed(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	steps := []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour, 24 * time.Hour, 24 * time.Hour}

	var search UnitSearch
	if !search.Due(now) {
		t.Errorf("a unit never looked for is not due")
	}
	for i, wait := range steps {
		search = search.Failed(now)
		if search.Attempts != i+1 || !search.NextAt.Equal(now.Add(wait)) || !search.LastAt.Equal(now) {
			t.Fatalf("attempt %d: %+v, want next in %s", i+1, search, wait)
		}
		if search.Due(now.Add(wait - time.Second)) {
			t.Errorf("attempt %d: due a second early", i+1)
		}
		if !search.Due(now.Add(wait)) {
			t.Errorf("attempt %d: not due after %s", i+1, wait)
		}
		now = now.Add(wait)
	}
}

func TestActiveTargets(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-48*time.Hour), now.Add(48*time.Hour)
	profile := QualityProfile{Qualities: []Quality{"a", "b"}, Cutoff: "a", UpgradesAllowed: true}

	media := Media{Monitored: true, Versions: []Version{{ID: 7}}, Units: []Unit{
		{ID: 1, Kind: UnitKindSeason, Monitored: true, ReleaseDate: past},
		{ID: 2, Kind: UnitKindEpisode, Monitored: true, ReleaseDate: past},
		{ID: 3, Kind: UnitKindEpisode, Monitored: true, ReleaseDate: future},
		{ID: 4, Kind: UnitKindEpisode, Monitored: false, ReleaseDate: past},
		{ID: 5, Kind: UnitKindEpisode, Monitored: true, ReleaseDate: past},
		{ID: 6, Kind: UnitKindEpisode, Monitored: true, ReleaseDate: past},
		{ID: 8, Kind: UnitKindEpisode, Monitored: true},
		{ID: 9, Kind: UnitKindEpisode, Monitored: true, ReleaseDate: past},
	}, Files: []MediaFile{
		{UnitID: 5, VersionID: 7, Quality: "a"},
		{UnitID: 6, VersionID: 7, Quality: "b"},
	}}
	searches := map[int64]UnitSearch{
		2: {UnitID: 2, Attempts: 1, LastAt: now.Add(-30 * time.Minute), NextAt: now.Add(30 * time.Minute)},
		9: {UnitID: 9, Attempts: 2, LastAt: now.Add(-7 * time.Hour), NextAt: now.Add(-time.Hour)},
	}

	// 6 was never looked for and comes before 9; 2 waits, 3 is not out, 4
	// is not monitored, 5 reaches the cutoff, 8 has no date, 1 is a season.
	got := media.ActiveTargets(7, profile, nil, searches, now)
	want := []ActiveTarget{
		{UnitID: 6, Upgrade: true},
		{UnitID: 9, Attempts: 2, LastAt: now.Add(-7 * time.Hour)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ActiveTargets() = %+v\nwant %+v", got, want)
	}

	if got := media.ActiveTargets(7, profile, []int64{6}, searches, now); len(got) != 1 || got[0].UnitID != 9 {
		t.Errorf("a unit under way is looked for: %+v", got)
	}
	if got := media.ActiveTargets(7, profile, []int64{0}, searches, now); got != nil {
		t.Errorf("a media under way as a whole is looked for: %+v", got)
	}
	profile.UpgradesAllowed = false
	if got := media.ActiveTargets(7, profile, nil, searches, now); len(got) != 1 || got[0].UnitID != 9 {
		t.Errorf("without upgrades: %+v", got)
	}
}

func TestASeasonPackKeepsItsEpisodesBusy(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	past := now.Add(-48 * time.Hour)
	media := Media{Monitored: true, Versions: []Version{{ID: 7}}, Units: []Unit{
		{ID: 1, Kind: UnitKindSeason, SeasonNumber: 3, Monitored: true, ReleaseDate: past},
		{ID: 2, Kind: UnitKindEpisode, SeasonNumber: 3, Monitored: true, ReleaseDate: past},
		{ID: 3, Kind: UnitKindEpisode, SeasonNumber: 4, Monitored: true, ReleaseDate: past},
	}}

	got := media.ActiveTargets(7, QualityProfile{}, []int64{1}, nil, now)
	if want := []ActiveTarget{{UnitID: 3}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ActiveTargets() = %+v, want %+v: season 3 is being downloaded as a pack", got, want)
	}
	if got := media.SeasonEpisodes(3, 7, []int64{1}, now); len(got) != 0 {
		t.Errorf("SeasonEpisodes() = %+v, want none", got)
	}
}

func TestFeedGap(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 3, 1, h, 0, 0, 0, time.UTC) }
	feed := func(hours ...int) []Release {
		var releases []Release
		for _, h := range hours {
			releases = append(releases, Release{PublishedAt: at(h)})
		}

		return releases
	}

	tests := []struct {
		name     string
		cursor   time.Time
		releases []Release
		wantGap  bool
		wantNext time.Time
	}{
		{"first read", time.Time{}, feed(5, 4, 3), false, at(5)},
		{"full and oldest newer than cursor", at(2), feed(5, 4, 3), true, at(5)},
		{"full and oldest equals cursor", at(3), feed(5, 4, 3), false, at(5)},
		{"full and overlaps cursor", at(4), feed(5, 4, 3), false, at(5)},
		{"not full", at(1), feed(5, 4), false, at(5)},
		{"empty keeps the cursor", at(2), nil, false, at(2)},
		{"an older feed keeps the cursor", at(9), feed(5, 4, 3), false, at(9)},
		{"an undated release hides nothing known", at(1), append(feed(5, 4), Release{}), false, at(5)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gap, next := FeedGap(tt.cursor, tt.releases, 3)
			if gap != tt.wantGap || !next.Equal(tt.wantNext) {
				t.Errorf("FeedGap() = %v, %v; want %v, %v", gap, next, tt.wantGap, tt.wantNext)
			}
		})
	}
}
