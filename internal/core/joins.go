package core

import (
	"cmp"
	"slices"
	"time"
)

// JoinedSeason says that the releases of a season of a series number one
// episode for several consecutive episodes of the order the series follows:
// an airing of two segments the source lists apart (ADR 0080).
type JoinedSeason struct {
	// Season is the number of the season in the order the series follows.
	Season int
	// Per is how many episodes of the order one release episode holds; 1
	// keeps the numbering as it is, by the user's choice, and stops the
	// season from being joined by evidence.
	Per int
}

const (
	// MaxJoin is the most episodes of the order one release episode is read
	// to hold.
	MaxJoin = 4
	// minJoinFiles is the fewest files of a season pack that show a join.
	minJoinFiles = 3
)

// JoinOf returns how many episodes of the order one release episode of a
// season holds: 1 unless the season is joined.
func (m Media) JoinOf(season int) int {
	for _, join := range m.Joins {
		if join.Season == season && join.Per > 1 {
			return join.Per
		}
	}

	return 1
}

// decided tells whether a join, or the choice to keep the numbering, is
// recorded for a season.
func (m Media) decided(season int) bool {
	return slices.ContainsFunc(m.Joins, func(join JoinedSeason) bool { return join.Season == season })
}

// joinedBy returns the media with joins found for seasons it had none for.
func (m Media) joinedBy(joins []JoinedSeason) Media {
	if len(joins) == 0 {
		return m
	}
	m.Joins = append(slices.Clone(m.Joins), joins...)

	return m
}

// releaseEpisodes returns the numbers, in the order of the media, of the
// episodes a release episode of a season holds.
func (m Media) releaseEpisodes(season, number int) []int {
	per := m.JoinOf(season)
	if per == 1 {
		return []int{number}
	}
	numbers := make([]int, per)
	for i := range numbers {
		numbers[i] = per*(number-1) + i + 1
	}

	return numbers
}

// SearchNumbers returns the season and episode a release names an episode
// by: those of the order the media follows, the episode counted in release
// episodes in a joined season.
func (m Media) SearchNumbers(unit Unit) (season, episode int) {
	season, episode = m.ReleaseNumbers(unit)
	if per := m.JoinOf(season); unit.Kind == UnitKindEpisode && per > 1 && episode > 0 {
		episode = (episode-1)/per + 1
	}

	return season, episode
}

// EpisodesIn counts the episodes of a season in the order the media follows.
func (m Media) EpisodesIn(season int) int {
	count := 0
	for _, unit := range m.Units {
		if s, _ := m.ReleaseNumbers(unit); unit.Kind == UnitKindEpisode && s == season {
			count++
		}
	}

	return count
}

// orderEpisodes returns the episodes of a season of the order the media
// follows, by their number in it, and whether they are numbered 1 to their
// count.
func (m Media) orderEpisodes(season int) ([]Unit, bool) {
	type numbered struct {
		unit   Unit
		number int
	}
	var listed []numbered
	for _, unit := range m.Units {
		if unit.Kind != UnitKindEpisode {
			continue
		}
		if s, e := m.ReleaseNumbers(unit); s == season {
			listed = append(listed, numbered{unit: unit, number: e})
		}
	}
	slices.SortFunc(listed, func(a, b numbered) int { return cmp.Compare(a.number, b.number) })
	episodes := make([]Unit, len(listed))
	for i, entry := range listed {
		if entry.number != i+1 {
			return nil, false
		}
		episodes[i] = entry.unit
	}

	return episodes, len(episodes) > 0
}

// JoinRead tells whether the episode numbers a season pack gives a season,
// and the lengths in minutes of its files when they are known, show that its
// releases join episodes, and by how many (ADR 0080): the numbers run up to a
// count the season has a whole multiple of, each run of that many episodes
// came out on one day, most days saw exactly one run, and the files last a
// run. A season with a join or a choice recorded is not read again.
func (m Media) JoinRead(season int, numbers, minutes []int) (int, bool) {
	if season == 0 || m.Kind != MediaKindSeries || m.decided(season) {
		return 0, false
	}
	distinct := map[int]bool{}
	for _, number := range numbers {
		if number > 0 {
			distinct[number] = true
		}
	}
	if len(distinct) < minJoinFiles {
		return 0, false
	}
	highest := 0
	for number := range distinct {
		highest = max(highest, number)
	}
	if 2*len(distinct) < highest {
		return 0, false
	}
	episodes, numbered := m.orderEpisodes(season)
	if !numbered || len(episodes)%highest != 0 {
		return 0, false
	}
	per := len(episodes) / highest
	if per < 2 || per > MaxJoin || !airedInRuns(episodes, per) || !lastRuns(m.RuntimeMinutes, minutes, per) {
		return 0, false
	}

	return per, true
}

// airedInRuns tells whether each run of per episodes came out on one known
// day, and at least half the days of the season saw exactly per episodes: a
// weekly series has one a day, a season put out at once one day for all.
func airedInRuns(episodes []Unit, per int) bool {
	days := map[string]int{}
	for start := 0; start < len(episodes); start += per {
		first := episodes[start].ReleaseDate
		if first.IsZero() {
			return false
		}
		for _, episode := range episodes[start : start+per] {
			if !sameDay(episode.ReleaseDate, first) {
				return false
			}
		}
		days[first.UTC().Format("2006-01-02")] += per
	}
	exact := 0
	for _, count := range days {
		if count == per {
			exact++
		}
	}

	return 2*exact >= len(days)
}

func sameDay(a, b time.Time) bool {
	return !a.IsZero() && a.UTC().Format("2006-01-02") == b.UTC().Format("2006-01-02")
}

// lastRuns tells whether files that last the given minutes are runs of per
// episodes of the given length, within a quarter. Unknown lengths prove
// nothing either way.
func lastRuns(runtime int, minutes []int, per int) bool {
	var known []int
	for _, length := range minutes {
		if length > 0 {
			known = append(known, length)
		}
	}
	if runtime <= 0 || len(known) == 0 {
		return true
	}
	slices.Sort(known)
	median := float64(known[len(known)/2])
	expected := float64(runtime * per)

	return median >= expected*0.75 && median <= expected*1.25
}

// JoinsRead returns the joins the files of a download show for the seasons
// of a series it numbers (ADR 0080): what MatchFiles reads them by, for the
// import to record.
func JoinsRead(media Media, release ReleaseInfo, files []CandidateFile) []JoinedSeason {
	if media.Kind != MediaKindSeries {
		return nil
	}
	videos, _ := videosOf(files)
	readings := make([]episodeReading, len(videos))
	for i, video := range videos {
		readings[i] = readEpisode(video, release, len(videos) == 1)
	}

	return media.joinsIn(readings)
}

// joinsIn returns the joins the readings of the files of a download show for
// the seasons they number with their episodes.
func (m Media) joinsIn(readings []episodeReading) []JoinedSeason {
	numbers := map[int][]int{}
	for _, reading := range readings {
		if reading.seasoned && len(reading.episodes) == 1 {
			numbers[reading.season] = append(numbers[reading.season], reading.episodes[0])
		}
	}
	seasons := make([]int, 0, len(numbers))
	for season := range numbers {
		seasons = append(seasons, season)
	}
	slices.Sort(seasons)
	var joins []JoinedSeason
	for _, season := range seasons {
		if per, joined := m.JoinRead(season, numbers[season], nil); joined {
			joins = append(joins, JoinedSeason{Season: season, Per: per})
		}
	}

	return joins
}

// JoinHeld tells whether the files a version holds for a season, those that
// came from one season pack, show that its releases join episodes: the join
// the page of the series proposes (ADR 0080). fromPack tells a file that came
// from a season pack.
func (m Media) JoinHeld(season int, versionID int64, fromPack func(MediaFile) bool) (int, bool) {
	position := m.orderPositions(season)
	type evidence struct {
		numbers, minutes []int
	}
	packs := map[string]*evidence{}
	var names []string
	for _, held := range m.heldIn(versionID, position) {
		if len(held.numbers) != 1 || !fromPack(held.file) {
			continue
		}
		pack, listed := packs[held.file.ReleaseName]
		if !listed {
			pack = &evidence{}
			packs[held.file.ReleaseName] = pack
			names = append(names, held.file.ReleaseName)
		}
		pack.numbers = append(pack.numbers, held.numbers[0])
		pack.minutes = append(pack.minutes, held.file.MediaInfo.DurationSeconds/60)
	}
	// The pack the season holds the most files of speaks for it.
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(len(packs[b].numbers), len(packs[a].numbers)) })
	for _, name := range names {
		if per, joined := m.JoinRead(season, packs[name].numbers, packs[name].minutes); joined {
			return per, true
		}
	}

	return 0, false
}

// orderPositions maps each episode of a season of the order to its number
// in it; empty when the season is not numbered 1 to its count.
func (m Media) orderPositions(season int) map[int64]int {
	episodes, numbered := m.orderEpisodes(season)
	position := make(map[int64]int, len(episodes))
	if !numbered {
		return position
	}
	for i, episode := range episodes {
		position[episode.ID] = i + 1
	}

	return position
}

// heldFile is a file a version holds, once whatever the episodes it holds,
// with the numbers of those episodes in their season of the order.
type heldFile struct {
	file    MediaFile
	numbers []int
	units   []Unit
}

// heldIn returns the files a version holds for the episodes positioned, by
// path.
func (m Media) heldIn(versionID int64, position map[int64]int) []heldFile {
	type key struct {
		root int64
		path string
	}
	var (
		files []heldFile
		at    = map[key]int{}
	)
	for _, file := range m.Files {
		number, listed := position[file.UnitID]
		if file.VersionID != versionID || !listed {
			continue
		}
		unit, _ := unitByID(m, file.UnitID)
		k := key{root: file.RootFolderID, path: file.Path}
		if i, seen := at[k]; seen {
			files[i].numbers = append(files[i].numbers, number)
			files[i].units = append(files[i].units, unit)

			continue
		}
		at[k] = len(files)
		files = append(files, heldFile{file: file, numbers: []int{number}, units: []Unit{unit}})
	}
	for i := range files {
		slices.Sort(files[i].numbers)
		slices.SortFunc(files[i].units, func(a, b Unit) int { return cmp.Compare(position[a.ID], position[b.ID]) })
	}
	slices.SortFunc(files, func(a, b heldFile) int { return cmp.Compare(a.file.Path, b.file.Path) })

	return files
}

// JoinPlan is what joining a season does to the files a version holds for
// it (ADR 0080).
type JoinPlan struct {
	Season int
	Per    int
	// Links lists the files that come to hold another run of episodes.
	Links []JoinLink
	// Duplicates lists the files another file holds the same run better
	// than: they go to the trash.
	Duplicates []MediaFile
	// Kept lists the files not understood: while one is there, nothing of
	// the season moves.
	Kept []MediaFile
}

// Empty tells a plan that changes nothing.
func (p JoinPlan) Empty() bool {
	return len(p.Links) == 0 && len(p.Duplicates) == 0 && len(p.Kept) == 0
}

// JoinLink is a file that comes to hold another run of episodes.
type JoinLink struct {
	// File is one of the rows of the file.
	File MediaFile
	// From lists the episodes it is held for, To those it comes to hold;
	// FromNumbers and ToNumbers number them in their season of the order.
	From, To               []Unit
	FromNumbers, ToNumbers []int
}

// JoinPlan says what joining a season by per does to the files a version
// holds for it. A file from a season pack, held for episode n, holds the run
// n: its number was the release one. A file held for the first episode of a
// run, that lasts the run, holds the run. A file that holds a run already
// stays on it. When several files are meant for one run, the best stays (the
// quality the profile wants more, then the higher format score, then the one
// from a season pack, then the latest imported) and the others are
// duplicates. Any other file is not understood, and nothing moves while one
// is there. fromPack tells a file that came from a season pack.
func (m Media) JoinPlan(season, per int, versionID int64, profile QualityProfile, fromPack func(MediaFile) bool) JoinPlan {
	plan := JoinPlan{Season: season, Per: per}
	episodes, numbered := m.orderEpisodes(season)
	if per < 2 || !numbered || len(episodes)%per != 0 {
		return plan
	}
	runs := len(episodes) / per

	type candidate struct {
		held    heldFile
		inPlace bool
		pack    bool
	}
	meant := map[int][]candidate{}
	for _, held := range m.heldIn(versionID, m.orderPositions(season)) {
		first := held.numbers[0]
		pack := fromPack(held.file)
		lasts := m.lastsRun(held.file, per)
		switch {
		case isRun(held.numbers, per):
			meant[(first-1)/per+1] = append(meant[(first-1)/per+1], candidate{held: held, inPlace: true, pack: pack})
		case len(held.numbers) == 1 && pack && first <= runs && lasts != refuted:
			meant[first] = append(meant[first], candidate{held: held, pack: pack})
		case len(held.numbers) == 1 && (first-1)%per == 0 && lasts == confirmed:
			meant[(first-1)/per+1] = append(meant[(first-1)/per+1], candidate{held: held, pack: pack})
		default:
			plan.Kept = append(plan.Kept, held.file)
		}
	}
	if len(plan.Kept) > 0 {
		return plan
	}

	better := func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(profile.rank(a.held.file.Quality), profile.rank(b.held.file.Quality)),
			cmp.Compare(b.held.file.FormatScore, a.held.file.FormatScore),
			cmp.Compare(boolRank(b.pack), boolRank(a.pack)),
			b.held.file.ImportedAt.Compare(a.held.file.ImportedAt),
			cmp.Compare(a.held.file.ID, b.held.file.ID),
		)
	}
	for run := 1; run <= runs; run++ {
		candidates := meant[run]
		if len(candidates) == 0 {
			continue
		}
		slices.SortStableFunc(candidates, better)
		best := candidates[0]
		for _, other := range candidates[1:] {
			plan.Duplicates = append(plan.Duplicates, other.held.file)
		}
		if !best.inPlace {
			link := JoinLink{File: best.held.file, From: best.held.units, FromNumbers: best.held.numbers}
			link.To = slices.Clone(episodes[(run-1)*per : run*per])
			for number := (run-1)*per + 1; number <= run*per; number++ {
				link.ToNumbers = append(link.ToNumbers, number)
			}
			plan.Links = append(plan.Links, link)
		}
	}
	slices.SortFunc(plan.Duplicates, func(a, b MediaFile) int { return cmp.Compare(a.Path, b.Path) })

	return plan
}

// isRun tells whether sorted numbers are one whole run of per episodes.
func isRun(numbers []int, per int) bool {
	if len(numbers) != per || (numbers[0]-1)%per != 0 {
		return false
	}
	for i, number := range numbers {
		if number != numbers[0]+i {
			return false
		}
	}

	return true
}

// length is what the length of a file says of a run.
type length int

const (
	unknown length = iota
	confirmed
	refuted
)

// lastsRun tells whether a file lasts a run of per episodes of the media.
func (m Media) lastsRun(file MediaFile, per int) length {
	minutes := file.MediaInfo.DurationSeconds / 60
	if m.RuntimeMinutes <= 0 || minutes <= 0 {
		return unknown
	}
	if lastRuns(m.RuntimeMinutes, []int{minutes}, per) {
		return confirmed
	}

	return refuted
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}
