package core_test

import (
	"fmt"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// longSeries numbers its episodes from the first of the series in every
// season, as TMDb does for One Piece: season 1 holds 1 to 61, season 2 62 to
// 77, season 3 78 to 91.
func longSeries() core.Media {
	series := core.Media{Kind: core.MediaKindSeries, Title: "One Piece"}
	last := 0
	for season, count := range []int{61, 16, 14} {
		for range count {
			last++
			series.Units = append(series.Units, core.Unit{
				ID: int64(last), Kind: core.UnitKindEpisode, SeasonNumber: season + 1, EpisodeNumber: last,
			})
		}
	}

	return series
}

func TestMatchFilesReadsTheNumberCountedFromTheFirstEpisode(t *testing.T) {
	t.Parallel()

	file := func(name string, info core.ReleaseInfo) core.CandidateFile {
		return core.CandidateFile{Path: name + ".mkv", Size: 1 << 30, Info: info}
	}
	counted := func(number, season, episode int) core.CandidateFile {
		return file(fmt.Sprintf("%04d One Piece S%02dE%02d", number, season, episode),
			core.ReleaseInfo{Counted: number, Seasons: []int{season}, Episodes: []int{episode}})
	}
	alone := func(number int) core.CandidateFile {
		return file(fmt.Sprintf("One.Piece.E%d", number), core.ReleaseInfo{Absolute: []int{number}})
	}
	pack := func(season int) core.ReleaseInfo { return core.ReleaseInfo{Seasons: []int{season}} }

	tests := []struct {
		name    string
		release core.ReleaseInfo
		files   []core.CandidateFile
		// want lists the episode each file is, 0 for none.
		want []int64
	}{
		{
			// One.Piece.S21…-HazzAnim: "0892 One Piece S21E001".
			name: "a season the library numbers otherwise", release: pack(3),
			files: []core.CandidateFile{counted(78, 3, 1), counted(79, 3, 2), counted(91, 3, 14)},
			want:  []int64{78, 79, 91},
		},
		{
			// The release begins its season two episodes before the library.
			name: "a season that begins elsewhere", release: pack(2),
			files: []core.CandidateFile{counted(60, 2, 1), counted(61, 2, 2), counted(62, 2, 3)},
			want:  []int64{60, 61, 62},
		},
		{
			name: "one name out of step is left out", release: pack(3),
			files: []core.CandidateFile{counted(78, 3, 1), counted(79, 3, 2), counted(85, 3, 4)},
			want:  []int64{78, 79, 0},
		},
		{
			// A number that is the same in every name is a word of the title.
			name: "a title that opens with a number", release: pack(3),
			files: []core.CandidateFile{counted(24, 3, 1), counted(24, 3, 2)},
			want:  []int64{0, 0},
		},
		{
			name: "a file by itself shows nothing", release: core.ReleaseInfo{},
			files: []core.CandidateFile{counted(78, 3, 1), file("notes", core.ReleaseInfo{})},
			want:  []int64{0, 0},
		},
		{
			// The numbers of the season are those of the library: they are
			// what the file says.
			name: "a season the library knows", release: pack(1),
			files: []core.CandidateFile{counted(70, 1, 1), counted(71, 1, 2)},
			want:  []int64{1, 2},
		},
		{
			// One.Piece.S16…-AMB3R: its season 16 is E575 to E628, seasons 14
			// and 15 of the library.
			name: "numbers no season is long enough for", release: pack(1),
			files: []core.CandidateFile{alone(76), alone(77), alone(78)},
			want:  []int64{76, 77, 78},
		},
		{
			// 20 may be the twentieth episode of a season the library does
			// not have as such.
			name: "numbers a season could hold", release: pack(3),
			files: []core.CandidateFile{alone(20), alone(21)},
			want:  []int64{0, 0},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			matches, _ := core.MatchFiles(longSeries(), 0, test.release, test.files)
			got := map[string]int64{}
			for _, match := range matches {
				if len(match.Units) != 1 {
					t.Fatalf("%s holds %d episodes, want 1", match.File.Path, len(match.Units))
				}
				got[match.File.Path] = match.Units[0].ID
			}
			for i, candidate := range test.files {
				if got[candidate.Path] != test.want[i] {
					t.Errorf("%s is episode %d, want %d", candidate.Path, got[candidate.Path], test.want[i])
				}
			}
		})
	}
}
