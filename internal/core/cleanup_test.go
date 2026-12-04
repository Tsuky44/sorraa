package core_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

const gib = int64(1) << 30

var cleanupNow = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

// torrentIdle builds a complete torrent that finished and was last active
// the given number of hours ago.
func torrentIdle(hash, path string, sizeGiB int64, completedHoursAgo, idleHoursAgo int, tags ...string) core.ClientTorrent {
	return core.ClientTorrent{
		Hash:         hash,
		Name:         "name-" + hash,
		Size:         sizeGiB * gib,
		Complete:     true,
		Tags:         tags,
		ContentPath:  path,
		AddedAt:      cleanupNow.Add(-time.Duration(completedHoursAgo+1) * time.Hour),
		CompletedAt:  cleanupNow.Add(-time.Duration(completedHoursAgo) * time.Hour),
		LastActivity: cleanupNow.Add(-time.Duration(idleHoursAgo) * time.Hour),
	}
}

// withFiles gives a torrent the files it holds.
func withFiles(torrent core.ClientTorrent, files ...core.TorrentFile) core.ClientTorrent {
	torrent.Files = files

	return torrent
}

func cleanupRule() core.CleanupRule {
	return core.CleanupRule{
		Enabled:          true,
		DownloadClientID: 1,
		IntervalMinutes:  60,
		FreeBelowGB:      500,
		FreeTargetGB:     800,
		MinAgeHours:      24 * 7,
		MinInactiveHours: 24 * 3,
		CrossSeedTag:     "cross-seed",
	}
}

func hashesOf(plan core.CleanupPlan) [][]string {
	var out [][]string
	for _, item := range plan.Items {
		hashes := []string{item.Base.Hash}
		for _, seed := range item.CrossSeeds {
			hashes = append(hashes, seed.Hash)
		}
		out = append(out, hashes)
	}

	return out
}

func equalGroups(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}

	return true
}

func TestPlanCleanup(t *testing.T) {
	t.Parallel()

	week := 24 * 7
	tests := []struct {
		name      string
		edit      func(*core.CleanupRule)
		free      int64
		torrents  []core.ClientTorrent
		protected map[string]bool
		want      [][]string
		triggered bool
		reached   bool
		skipped   map[core.CleanupSkip]int
	}{
		{
			name:      "enough room: nothing is touched",
			free:      600 * gib,
			torrents:  []core.ClientTorrent{torrentIdle("a", "/d/a", 50, 2*week, 2*week)},
			triggered: false,
		},
		{
			name:      "short of room: the idlest goes first, until the target is reached",
			free:      400 * gib,
			triggered: true,
			reached:   true,
			torrents: []core.ClientTorrent{
				torrentIdle("a", "/d/a", 200, 2*week, 3*week),
				torrentIdle("b", "/d/b", 200, 2*week, 4*week),
				torrentIdle("c", "/d/c", 200, 2*week, 5*week),
			},
			want: [][]string{{"c"}, {"b"}},
		},
		{
			name:      "the target is out of reach: everything eligible goes and the run says so",
			free:      100 * gib,
			triggered: true,
			reached:   false,
			torrents:  []core.ClientTorrent{torrentIdle("a", "/d/a", 50, 2*week, 3*week)},
			want:      [][]string{{"a"}},
		},
		{
			name:      "a cross-seed leaves with its base, and its size is not counted twice",
			free:      400 * gib,
			triggered: true,
			reached:   false,
			torrents: []core.ClientTorrent{
				torrentIdle("base", "/d/film", 100, 3*week, 3*week),
				torrentIdle("x1", "/d/film", 100, 2*week, 1, "cross-seed"),
				torrentIdle("x2", "/d/film", 100, 2*week, 1, "cross-seed"),
			},
			want: [][]string{{"base", "x1", "x2"}},
		},
		{
			// cross-seed in link mode: the files of x1 are links in another
			// folder, under other names, to those of the base.
			name:      "a cross-seed linked elsewhere leaves with the base whose files it shares",
			free:      400 * gib,
			triggered: true,
			torrents: []core.ClientTorrent{
				withFiles(torrentIdle("base", "/data/sorraa-films/Film.2024.1080p", 100, 3*week, 3*week),
					core.TorrentFile{Path: "Film.2024.1080p/Film.2024.1080p.mkv", Size: 100*gib + 4321}, core.TorrentFile{Path: "Film.2024.1080p/Film.nfo", Size: 2048}),
				withFiles(torrentIdle("x1", "/links/TrackerB/Film (2024) 1080p", 100, 2*week, 1, "cross-seed"),
					core.TorrentFile{Path: "Film (2024) 1080p/film.2024.mkv", Size: 100*gib + 4321}),
			},
			want: [][]string{{"base", "x1"}},
		},
		{
			name:      "torrents not marked as cross-seeds stay apart, a file of the same size or not",
			free:      400 * gib,
			triggered: true,
			reached:   true,
			torrents: []core.ClientTorrent{
				withFiles(torrentIdle("a", "/d/a", 200, 2*week, 3*week), core.TorrentFile{Path: "a.mkv", Size: 200 * gib}),
				withFiles(torrentIdle("b", "/d/b", 200, 2*week, 4*week), core.TorrentFile{Path: "b.mkv", Size: 200 * gib}),
			},
			want: [][]string{{"b"}, {"a"}},
		},
		{
			name:      "a small file of the same size does not tie a cross-seed to a torrent",
			free:      400 * gib,
			triggered: true,
			torrents: []core.ClientTorrent{
				withFiles(torrentIdle("a", "/d/a", 100, 3*week, 3*week), core.TorrentFile{Path: "a.mkv", Size: 100 * gib}, core.TorrentFile{Path: "a.nfo", Size: 2048}),
				withFiles(torrentIdle("x1", "/links/x1", 1, 2*week, 1, "cross-seed"), core.TorrentFile{Path: "x1.nfo", Size: 2048}),
			},
			want:    [][]string{{"a"}},
			skipped: map[core.CleanupSkip]int{core.CleanupSkipCrossSeedOnly: 1},
		},
		{
			name:      "a cross-seed alone is never a candidate",
			free:      400 * gib,
			triggered: true,
			torrents:  []core.ClientTorrent{torrentIdle("x1", "/d/film", 100, 3*week, 3*week, "cross-seed")},
			skipped:   map[core.CleanupSkip]int{core.CleanupSkipCrossSeedOnly: 1},
		},
		{
			name:      "the base is judged alone: an active cross-seed does not keep it",
			free:      400 * gib,
			triggered: true,
			torrents: []core.ClientTorrent{
				torrentIdle("base", "/d/film", 100, 3*week, 3*week),
				torrentIdle("x1", "/d/film", 100, 2*week, 0, "cross-seed"),
			},
			want: [][]string{{"base", "x1"}},
		},
		{
			name:      "a protecting tag on any member keeps the group",
			free:      400 * gib,
			triggered: true,
			torrents: []core.ClientTorrent{
				torrentIdle("base", "/d/film", 100, 3*week, 3*week),
				torrentIdle("x1", "/d/film", 100, 3*week, 3*week, "cross-seed", "keep"),
			},
			edit:    func(r *core.CleanupRule) { r.KeepTags = []string{"KEEP"} },
			skipped: map[core.CleanupSkip]int{core.CleanupSkipKept: 1},
		},
		{
			name:      "too recent",
			free:      400 * gib,
			triggered: true,
			torrents:  []core.ClientTorrent{torrentIdle("a", "/d/a", 100, 2, 3*week)},
			skipped:   map[core.CleanupSkip]int{core.CleanupSkipRecent: 1},
		},
		{
			name:      "still active",
			free:      400 * gib,
			triggered: true,
			torrents:  []core.ClientTorrent{torrentIdle("a", "/d/a", 100, 2*week, 5)},
			skipped:   map[core.CleanupSkip]int{core.CleanupSkipActive: 1},
		},
		{
			name:      "not complete",
			free:      400 * gib,
			triggered: true,
			torrents: []core.ClientTorrent{func() core.ClientTorrent {
				torrent := torrentIdle("a", "/d/a", 100, 2*week, 3*week)
				torrent.Complete = false

				return torrent
			}()},
			skipped: map[core.CleanupSkip]int{core.CleanupSkipIncomplete: 1},
		},
		{
			name:      "outside the categories of the rule",
			free:      400 * gib,
			triggered: true,
			edit:      func(r *core.CleanupRule) { r.Categories = []string{"films"} },
			torrents: []core.ClientTorrent{func() core.ClientTorrent {
				torrent := torrentIdle("a", "/d/a", 100, 2*week, 3*week)
				torrent.Category = "musique"

				return torrent
			}()},
			skipped: map[core.CleanupSkip]int{core.CleanupSkipCategory: 1},
		},
		{
			name:      "a grab sorraa has not imported is not removed",
			free:      400 * gib,
			triggered: true,
			protected: map[string]bool{"a": true},
			torrents:  []core.ClientTorrent{torrentIdle("a", "/d/a", 100, 2*week, 3*week)},
			skipped:   map[core.CleanupSkip]int{core.CleanupSkipPendingImport: 1},
		},
		{
			name:      "without a cross-seed tag the oldest of a group is its base",
			free:      400 * gib,
			triggered: true,
			edit:      func(r *core.CleanupRule) { r.CrossSeedTag = "" },
			torrents: []core.ClientTorrent{
				torrentIdle("young", "/d/film", 100, 2*week, 3*week),
				torrentIdle("old", "/d/film", 100, 4*week, 3*week),
			},
			want: [][]string{{"old", "young"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rule := cleanupRule()
			if tt.edit != nil {
				tt.edit(&rule)
			}
			plan := core.PlanCleanup(rule, tt.free, tt.torrents, tt.protected, cleanupNow)

			if plan.Triggered != tt.triggered {
				t.Errorf("Triggered = %v, want %v", plan.Triggered, tt.triggered)
			}
			if got := hashesOf(plan); !equalGroups(got, tt.want) {
				t.Errorf("removed = %v, want %v", got, tt.want)
			}
			if tt.name != "enough room: nothing is touched" && tt.skipped == nil && tt.want != nil && plan.Reached != tt.reached {
				t.Errorf("Reached = %v, want %v", plan.Reached, tt.reached)
			}
			for reason, count := range tt.skipped {
				if plan.Skipped[reason] != count {
					t.Errorf("Skipped[%s] = %d, want %d", reason, plan.Skipped[reason], count)
				}
			}
		})
	}
}

func TestPlanCleanupFreed(t *testing.T) {
	t.Parallel()

	rule := cleanupRule()
	week := 24 * 7
	plan := core.PlanCleanup(rule, 400*gib, []core.ClientTorrent{
		torrentIdle("base", "/d/film", 100, 3*week, 3*week),
		torrentIdle("x1", "/d/film", 100, 2*week, 1, "cross-seed"),
	}, nil, cleanupNow)

	if plan.Freed != 100*gib {
		t.Errorf("Freed = %d GiB, want 100", plan.Freed/gib)
	}
	if plan.FreeBytes != 400*gib || plan.TargetBytes != 800*gib || plan.BelowBytes != 500*gib {
		t.Errorf("free, below and target = %d, %d, %d GiB", plan.FreeBytes/gib, plan.BelowBytes/gib, plan.TargetBytes/gib)
	}
}

func TestNewCleanupRule(t *testing.T) {
	t.Parallel()

	valid := core.CleanupRuleDraft{
		Name: " Seedbox ", DownloadClientID: 1, Enabled: true, DryRun: true, IntervalMinutes: 60,
		FreeBelowGB: 500, FreeTargetGB: 800, MinAgeHours: 168, MinInactiveHours: 72,
		CrossSeedTag: " cross-seed ", Categories: []string{" films ", "films", ""}, KeepTags: []string{"keep"},
	}
	tests := []struct {
		name   string
		edit   func(*core.CleanupRuleDraft)
		wantOK bool
	}{
		{"a complete rule", func(*core.CleanupRuleDraft) {}, true},
		{"no name", func(d *core.CleanupRuleDraft) { d.Name = " " }, false},
		{"no download client", func(d *core.CleanupRuleDraft) { d.DownloadClientID = 0 }, false},
		{"an interval shorter than five minutes", func(d *core.CleanupRuleDraft) { d.IntervalMinutes = 1 }, false},
		{"no threshold", func(d *core.CleanupRuleDraft) { d.FreeBelowGB = 0 }, false},
		{"a target below the threshold", func(d *core.CleanupRuleDraft) { d.FreeTargetGB = 400 }, false},
		{"a negative age", func(d *core.CleanupRuleDraft) { d.MinAgeHours = -1 }, false},
		{"a tag with a comma", func(d *core.CleanupRuleDraft) { d.CrossSeedTag = "a,b" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			draft := valid
			tt.edit(&draft)
			rule, err := core.NewCleanupRule(draft)
			if tt.wantOK != (err == nil) {
				t.Fatalf("NewCleanupRule() error = %v, want ok = %v", err, tt.wantOK)
			}
			if err != nil {
				if !errors.Is(err, core.ErrInvalid) {
					t.Errorf("error = %v, want %v", err, core.ErrInvalid)
				}

				return
			}
			if rule.Name != "Seedbox" || rule.CrossSeedTag != "cross-seed" {
				t.Errorf("name and tag = %q, %q, want them trimmed", rule.Name, rule.CrossSeedTag)
			}
			if len(rule.Categories) != 1 || rule.Categories[0] != "films" {
				t.Errorf("Categories = %v, want [films]", rule.Categories)
			}
		})
	}
}
