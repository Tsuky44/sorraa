package app_test

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// rankedSearch is one search of ranking.txt.
type rankedSearch struct {
	header  string
	profile string
	minutes int
	// season and episode are the episode wanted; 0 when the search is not
	// for one episode.
	season, episode int
	releases        []core.ReleaseInfo
}

// readRanking reads ranking.txt.
func readRanking(t *testing.T) []rankedSearch {
	t.Helper()

	var (
		searches []rankedSearch
		current  *rankedSearch
	)
	finish := func() {
		if current != nil {
			searches = append(searches, *current)
			current = nil
		}
	}
	for _, raw := range readLines(t, "ranking.txt") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			finish()
		case strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "=="):
			finish()
			current = readRankingHeader(t, line)
		case current == nil:
			t.Fatalf("simulation: ranking.txt: %q is outside a search", raw)
		default:
			current.releases = append(current.releases, readRankedRelease(t, line))
		}
	}
	finish()

	return searches
}

func readRankingHeader(t *testing.T, line string) *rankedSearch {
	t.Helper()

	parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(line, "==")), "|")
	search := &rankedSearch{header: line, profile: strings.TrimSpace(parts[0])}
	for _, part := range parts[1:] {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "minutes":
			search.minutes = number(t, value)
		case "episode":
			season, episode, _ := strings.Cut(value, "x")
			search.season, search.episode = number(t, season), number(t, episode)
		default:
			t.Fatalf("simulation: ranking.txt: unknown key %q in %q", key, line)
		}
	}

	return search
}

func readRankedRelease(t *testing.T, line string) core.ReleaseInfo {
	t.Helper()

	parts := strings.Split(line, "|")
	release := app.ReadReleaseName(strings.TrimSpace(parts[0]))
	release.Protocol = core.DownloadTorrent
	for _, part := range parts[1:] {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "seeders":
			release.Seeders, release.SeedersKnown = number(t, value), true
		case "size":
			gigabytes, err := strconv.ParseFloat(value, 64)
			if err != nil {
				t.Fatalf("simulation: ranking.txt: size %q", value)
			}
			release.Size = int64(gigabytes * (1 << 30))
		case "priority":
			release.IndexerPriority = number(t, value)
		case "usenet":
			release.Protocol = core.DownloadUsenet
		default:
			t.Fatalf("simulation: ranking.txt: unknown key %q in %q", key, line)
		}
	}

	return release
}

// rank replays every search of ranking.txt and writes the releases in the
// order a search returns them: as core.CompareDecisions orders them, then the
// most seeded.
func rank(t *testing.T) string {
	t.Helper()

	formats, profiles := readProfiles(t)
	byName := map[string]core.QualityProfile{}
	for _, profile := range profiles {
		byName[profile.Name] = profile
	}

	var out strings.Builder
	out.WriteString("# Snapshot of the ranking bench: go test ./internal/app -run TestSimulation -update\n")
	for _, search := range readRanking(t) {
		profile, known := byName[search.profile]
		if !known {
			t.Fatalf("simulation: ranking.txt: unknown profile %q", search.profile)
		}
		target := core.Target{Profile: profile, Formats: formats, Minutes: search.minutes}
		if search.episode != 0 {
			target.Wanted = &core.Wanted{
				Kind: core.MediaKindSeries, Titles: []string{search.releases[0].Title}, Season: &search.season, Episode: &search.episode,
			}
		}
		type weighed struct {
			release  core.ReleaseInfo
			decision core.Decision
		}
		all := make([]weighed, 0, len(search.releases))
		for _, release := range search.releases {
			all = append(all, weighed{release, core.Decide(target, release)})
		}
		slices.SortStableFunc(all, func(a, b weighed) int {
			return cmp.Or(core.CompareDecisions(a.decision, b.decision), cmp.Compare(b.release.Seeders, a.release.Seeders))
		})

		fmt.Fprintf(&out, "\n%s\n", search.header)
		for at, entry := range all {
			fmt.Fprintf(&out, "%d. %s => %s\n", at+1, entry.release.Name, verdict(entry.decision))
		}
	}

	return out.String()
}

func TestSimulationRanking(t *testing.T) {
	t.Parallel()

	got := rank(t)
	golden := filepath.Join(simulationDir, "ranking-golden.txt")
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}

		return
	}

	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v: write the snapshot with go test ./internal/app -run TestSimulation -update", err)
	}
	if wantText := strings.ReplaceAll(string(want), "\r\n", "\n"); wantText != got {
		t.Errorf("the ranking moved: if that is intended, accept it with go test ./internal/app -run TestSimulation -update, and say why in the commit\nsnapshot:\n%s\nnow:\n%s", wantText, got)
	}
}
