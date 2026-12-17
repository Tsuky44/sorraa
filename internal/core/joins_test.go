package core_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// segmented is a series the source lists by segments: its season 1 has
// eight episodes of 12 minutes, aired two a day, which its releases number
// as four episodes of 24 minutes. Season 0 holds two specials.
func segmented() core.Media {
	day := func(n int) time.Time { return time.Date(2022, 8, 1+7*n, 0, 0, 0, 0, time.UTC) }
	units := []core.Unit{
		{ID: 1, Kind: core.UnitKindSeason, SeasonNumber: 0},
		{ID: 2, Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1, ReleaseDate: day(0)},
		{ID: 3, Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 2, ReleaseDate: day(0)},
		{ID: 10, Kind: core.UnitKindSeason, SeasonNumber: 1},
	}
	for episode := 1; episode <= 8; episode++ {
		units = append(units, core.Unit{
			ID: int64(10 + episode), Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: episode, ReleaseDate: day((episode - 1) / 2),
		})
	}

	return core.Media{ID: 7, Kind: core.MediaKindSeries, Title: "Spidey", RuntimeMinutes: 12, Units: units}
}

// packOf is the files of a season pack numbered 1 to n in season 1.
func packOf(n int) []core.CandidateFile {
	files := make([]core.CandidateFile, 0, n)
	for episode := 1; episode <= n; episode++ {
		files = append(files, core.CandidateFile{
			Path: "Spidey.S01/Spidey.S01E0" + string(rune('0'+episode)) + ".mkv", Size: 1 << 30,
			Info: core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{episode}},
		})
	}

	return files
}

// unitIDs lists the units each match holds.
func unitIDs(matches []core.FileMatch) [][]int64 {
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

func TestAJoinedSeasonReadsAReleaseEpisodeAsItsRun(t *testing.T) {
	t.Parallel()

	series := segmented()
	series.Joins = []core.JoinedSeason{{Season: 1, Per: 2}}

	matches, skipped := core.MatchFiles(series, 10, core.ReleaseInfo{Seasons: []int{1}}, packOf(4))
	if want := [][]int64{{11, 12}, {13, 14}, {15, 16}, {17, 18}}; len(skipped) != 0 || !reflect.DeepEqual(unitIDs(matches), want) {
		t.Errorf("MatchFiles(pack of 4) = %v, skipped %+v; want %v", unitIDs(matches), skipped, want)
	}

	var units []int64
	for _, unit := range series.UnitsFor(core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{2}}) {
		units = append(units, unit.ID)
	}
	if want := []int64{13, 14}; !reflect.DeepEqual(units, want) {
		t.Errorf("UnitsFor(S01E02) = %v, want %v", units, want)
	}

	for _, test := range []struct {
		unit        int64
		season, epi int
	}{
		{unit: 13, season: 1, epi: 2},
		{unit: 14, season: 1, epi: 2},
		{unit: 18, season: 1, epi: 4},
		{unit: 3, season: 0, epi: 2},
	} {
		if season, episode := series.SearchNumbers(unitOf(series, test.unit)); season != test.season || episode != test.epi {
			t.Errorf("SearchNumbers(unit %d) = S%02dE%02d, want S%02dE%02d", test.unit, season, episode, test.season, test.epi)
		}
	}
	// The names keep the numbers of the order.
	if season, episode := series.ReleaseNumbers(unitOf(series, 14)); season != 1 || episode != 4 {
		t.Errorf("ReleaseNumbers(unit 14) = S%02dE%02d, want S01E04", season, episode)
	}
}

func TestAPackShowsTheJoinOfItsSeason(t *testing.T) {
	t.Parallel()

	series := segmented()
	pack := packOf(4)
	if got, want := core.JoinsRead(series, core.ReleaseInfo{Seasons: []int{1}}, pack), []core.JoinedSeason{{Season: 1, Per: 2}}; !reflect.DeepEqual(got, want) {
		t.Errorf("JoinsRead(pack of 4 for 8 episodes) = %+v, want %+v", got, want)
	}
	// The files are read by the join found, before it is recorded.
	matches, _ := core.MatchFiles(series, 10, core.ReleaseInfo{Seasons: []int{1}}, pack)
	if want := [][]int64{{11, 12}, {13, 14}, {15, 16}, {17, 18}}; !reflect.DeepEqual(unitIDs(matches), want) {
		t.Errorf("MatchFiles(pack of 4) = %v, want %v", unitIDs(matches), want)
	}
}

func TestNoJoinWithoutEvidence(t *testing.T) {
	t.Parallel()

	weekly := segmented()
	for i := range weekly.Units {
		weekly.Units[i].ReleaseDate = time.Date(2022, 8, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*i)
	}
	atOnce := segmented()
	for i := range atOnce.Units {
		atOnce.Units[i].ReleaseDate = time.Date(2022, 8, 1, 0, 0, 0, 0, time.UTC)
	}
	kept := segmented()
	kept.Joins = []core.JoinedSeason{{Season: 1, Per: 1}}
	undated := segmented()
	for i := range undated.Units {
		undated.Units[i].ReleaseDate = time.Time{}
	}

	for _, test := range []struct {
		name   string
		media  core.Media
		files  []core.CandidateFile
		season int
	}{
		{name: "a whole pack", media: segmented(), files: packOf(8)},
		{name: "a weekly series", media: weekly, files: packOf(4)},
		{name: "a season put out at once", media: atOnce, files: packOf(4)},
		{name: "a season kept as numbered", media: kept, files: packOf(4)},
		{name: "dates unknown", media: undated, files: packOf(4)},
		{name: "too few files", media: segmented(), files: packOf(2)},
		{name: "numbers that do not divide", media: segmented(), files: packOf(3)},
	} {
		if got := core.JoinsRead(test.media, core.ReleaseInfo{Seasons: []int{1}}, test.files); len(got) != 0 {
			t.Errorf("%s: JoinsRead = %+v, want none", test.name, got)
		}
	}

	// Specials are never joined.
	specials := []core.CandidateFile{
		{Path: "Spidey.S00E01.mkv", Info: core.ReleaseInfo{Seasons: []int{0}, Episodes: []int{1}}},
	}
	if got := core.JoinsRead(segmented(), core.ReleaseInfo{Seasons: []int{0}}, specials); len(got) != 0 {
		t.Errorf("JoinsRead(specials) = %+v, want none", got)
	}
}

func TestTheLengthOfTheFilesConfirmsAJoin(t *testing.T) {
	t.Parallel()

	numbers := []int{1, 2, 3, 4}
	for _, test := range []struct {
		name    string
		runtime int
		minutes []int
		per     int
		joined  bool
	}{
		{name: "files of two episodes", runtime: 12, minutes: []int{24, 24, 25, 24}, per: 2, joined: true},
		{name: "files of one episode", runtime: 12, minutes: []int{12, 12, 12, 12}},
		{name: "lengths unknown", runtime: 12, per: 2, joined: true},
		{name: "episode length unknown", minutes: []int{12, 12, 12, 12}, per: 2, joined: true},
	} {
		series := segmented()
		series.RuntimeMinutes = test.runtime
		per, joined := series.JoinRead(1, numbers, test.minutes)
		if per != test.per || joined != test.joined {
			t.Errorf("%s: JoinRead = %d, %t; want %d, %t", test.name, per, joined, test.per, test.joined)
		}
	}
}

// heldFile is the row of a file a version holds for one unit.
func heldFile(id, unit int64, path, release string, score, minutes int) core.MediaFile {
	return core.MediaFile{
		ID: id, MediaID: 7, UnitID: unit, VersionID: 1, RootFolderID: 1, Path: path, Size: 1 << 30,
		Quality: core.QualityWebDL1080p, FormatScore: score, ReleaseName: release,
		MediaInfo: core.MediaInfo{DurationSeconds: minutes * 60},
	}
}

func TestJoiningASeasonRelinksItsFiles(t *testing.T) {
	t.Parallel()

	const pack = "Spidey.S01.MULTi.1080p.WEB-DL-GRP"
	fromPack := func(file core.MediaFile) bool { return file.ReleaseName == pack }
	profile := core.QualityProfile{Qualities: []core.Quality{core.QualityWebDL1080p}, Cutoff: core.QualityWebDL1080p}
	paths := func(files []core.MediaFile) []string {
		out := []string{}
		for _, file := range files {
			out = append(out, file.Path)
		}

		return out
	}
	links := func(plan core.JoinPlan) map[string][]int64 {
		out := map[string][]int64{}
		for _, link := range plan.Links {
			for _, unit := range link.To {
				out[link.File.Path] = append(out[link.File.Path], unit.ID)
			}
		}

		return out
	}

	// The pack was taken 1 for 1 on episodes 1, 2 and 4 (its third file was
	// no better than what was held); older files of two episodes each sit
	// on episodes 5 and 7.
	series := segmented()
	series.Files = []core.MediaFile{
		heldFile(1, 11, "S01E01.mkv", pack, 2300, 24),
		heldFile(2, 12, "S01E02.mkv", pack, 2300, 24),
		heldFile(3, 14, "S01E04.mkv", pack, 2300, 24),
		heldFile(4, 15, "old/S01E05.mkv", "", 1500, 24),
		heldFile(5, 17, "old/S01E07.mkv", "", 1500, 24),
	}
	plan := series.JoinPlan(1, 2, 1, profile, fromPack)
	wantLinks := map[string][]int64{
		"S01E01.mkv": {11, 12}, "S01E02.mkv": {13, 14}, "S01E04.mkv": {17, 18}, "old/S01E05.mkv": {15, 16},
	}
	if got := links(plan); !reflect.DeepEqual(got, wantLinks) {
		t.Errorf("JoinPlan links %v, want %v", got, wantLinks)
	}
	if got, want := paths(plan.Duplicates), []string{"old/S01E07.mkv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("JoinPlan duplicates %v, want %v", got, want)
	}
	if len(plan.Kept) != 0 {
		t.Errorf("JoinPlan kept %v, want none", paths(plan.Kept))
	}
	if per, proposed := series.JoinHeld(1, 1, fromPack); per != 2 || !proposed {
		t.Errorf("JoinHeld = %d, %t; want the files of the pack to propose a join by 2", per, proposed)
	}

	// A file of one episode on episode 6 is not understood: nothing of the
	// season moves while it is there, and the plan names it.
	series.Files = append(series.Files, heldFile(6, 16, "odd/S01E06.mkv", "", 1500, 12))
	plan = series.JoinPlan(1, 2, 1, profile, fromPack)
	if len(plan.Links)+len(plan.Duplicates) != 0 {
		t.Errorf("JoinPlan around a file not understood = %+v, want nothing moved", plan)
	}
	if got, want := paths(plan.Kept), []string{"odd/S01E06.mkv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("JoinPlan around a file not understood kept %v, want %v", got, want)
	}

	// A season already relinked has nothing left to do.
	series.Joins = []core.JoinedSeason{{Season: 1, Per: 2}}
	series.Files = []core.MediaFile{
		heldFile(1, 11, "S01E01-E02.mkv", pack, 2300, 24), heldFile(2, 12, "S01E01-E02.mkv", pack, 2300, 24),
	}
	if plan := series.JoinPlan(1, 2, 1, profile, fromPack); len(plan.Links)+len(plan.Duplicates)+len(plan.Kept) != 0 {
		t.Errorf("JoinPlan of a relinked season = %+v, want nothing to do", plan)
	}
}
