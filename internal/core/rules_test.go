package core_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func reasons(decision core.Decision) []core.RejectionReason {
	out := []core.RejectionReason{}
	for _, rejection := range decision.Rejections {
		out = append(out, rejection.Reason)
	}

	return out
}

func heldEpisode(episode int, quality core.Quality, languages ...string) core.HeldEpisode {
	return core.HeldEpisode{Episode: episode, File: core.HeldFile{Quality: quality, Revision: 1, Languages: languages}}
}

func withRules(t *testing.T, profile core.QualityProfile, edit func(*core.ReleaseRules)) core.QualityProfile {
	t.Helper()

	rules := core.DefaultReleaseRules()
	edit(&rules)
	profile, err := profile.WithRules(rules)
	if err != nil {
		t.Fatal(err)
	}

	return profile
}

func TestDecideSeasonPackAgainstHeldEpisodes(t *testing.T) {
	t.Parallel()

	pack := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Seasons: []int{1}}
	threshold := func(n int) core.QualityProfile {
		return withRules(t, hd(t), func(r *core.ReleaseRules) { r.PackUpgradeMinEpisodes = n })
	}
	french, err := hd(t).WithLanguages([]string{"fr"}, false)
	if err != nil {
		t.Fatal(err)
	}
	frozen := hd(t)
	frozen.UpgradesAllowed = false

	tests := []struct {
		name     string
		profile  core.QualityProfile
		held     []core.HeldEpisode
		accepted bool
		reasons  []core.RejectionReason
		changes  []core.EpisodeChange
	}{
		{
			name: "enough episodes improve", profile: threshold(2),
			held:     []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p), heldEpisode(2, core.QualityWebDL720p), heldEpisode(3, core.QualityWebDL1080p)},
			accepted: true, changes: []core.EpisodeChange{core.EpisodeUpgraded, core.EpisodeUpgraded, core.EpisodeUnchanged},
		},
		{
			name: "too few episodes improve", profile: threshold(2),
			held:    []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p), heldEpisode(2, core.QualityWebDL1080p), heldEpisode(3, core.QualityWebDL1080p)},
			reasons: []core.RejectionReason{core.RejectPackNotEnoughUpgrades},
			changes: []core.EpisodeChange{core.EpisodeUpgraded, core.EpisodeUnchanged, core.EpisodeUnchanged},
		},
		{
			name: "a threshold above what is held leaves the season to its episodes", profile: threshold(10),
			held:    []core.HeldEpisode{heldEpisode(2, core.QualityWebDL720p), heldEpisode(1, core.QualityWebDL720p)},
			reasons: []core.RejectionReason{core.RejectPackNotEnoughUpgrades},
			changes: []core.EpisodeChange{core.EpisodeUpgraded, core.EpisodeUpgraded},
		},
		{
			name: "one lost language keeps the pack out", profile: withRules(t, french, func(r *core.ReleaseRules) { r.PackUpgradeMinEpisodes = 1 }),
			held:    []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p, "en"), heldEpisode(2, core.QualityWebDL720p, "fr")},
			reasons: []core.RejectionReason{core.RejectLanguageNotWanted},
			changes: []core.EpisodeChange{core.EpisodeUpgraded, core.EpisodeLanguageLost},
		},
		{
			name: "upgrades forbidden", profile: frozen,
			held:    []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p)},
			reasons: []core.RejectionReason{core.RejectUpgradesNotAllowed},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: tt.profile, HeldEpisodes: tt.held}, pack)
			if decision.Accepted != tt.accepted || decision.Upgrade != tt.accepted {
				t.Errorf("accepted = %v, upgrade = %v, want %v; rejections %v", decision.Accepted, decision.Upgrade, tt.accepted, decision.Rejections)
			}
			if got := reasons(decision); !slices.Equal(got, tt.reasons) && (len(got) > 0 || len(tt.reasons) > 0) {
				t.Errorf("reasons = %v, want %v", got, tt.reasons)
			}
			var changes []core.EpisodeChange
			for _, verdict := range decision.Episodes {
				changes = append(changes, verdict.Change)
			}
			if !slices.Equal(changes, tt.changes) {
				t.Errorf("per episode = %v, want %v", changes, tt.changes)
			}
		})
	}

	t.Run("the verdicts explain each episode", func(t *testing.T) {
		t.Parallel()

		target := core.Target{Profile: threshold(1), HeldEpisodes: []core.HeldEpisode{heldEpisode(4, core.QualityWebDL720p), heldEpisode(5, core.QualityWebDL1080p)}}
		decision := core.Decide(target, pack)
		want := []core.EpisodeVerdict{
			{Episode: 4, Change: core.EpisodeUpgraded, Held: core.QualityWebDL720p},
			{Episode: 5, Change: core.EpisodeUnchanged, Held: core.QualityWebDL1080p, Reason: core.RejectCutoffMet},
		}
		if !slices.Equal(decision.Episodes, want) {
			t.Errorf("episodes = %+v, want %+v", decision.Episodes, want)
		}
		if !decision.Accepted {
			t.Errorf("rejections = %+v", decision.Rejections)
		}
	})

	t.Run("the rejection says how many were needed", func(t *testing.T) {
		t.Parallel()

		target := core.Target{Profile: threshold(2), HeldEpisodes: []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p), heldEpisode(2, core.QualityWebDL1080p)}}
		decision := core.Decide(target, pack)
		if len(decision.Rejections) != 1 || decision.Rejections[0].Score != 1 || decision.Rejections[0].Minimum != 2 {
			t.Errorf("rejections = %+v", decision.Rejections)
		}
	})

	t.Run("the missing episodes it brings count with those it improves", func(t *testing.T) {
		t.Parallel()

		// Episode 1 held alone, the 25 others missing: what a pack is
		// for, though it improves a single held episode.
		missing := make([]int, 0, 25)
		for episode := 26; episode >= 2; episode-- {
			missing = append(missing, episode)
		}
		target := core.Target{Profile: threshold(2), HeldEpisodes: []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p)}, MissingEpisodes: missing}
		decision := core.Decide(target, pack)
		if !decision.Accepted || !decision.Upgrade {
			t.Fatalf("accepted = %v, upgrade = %v; rejections %+v", decision.Accepted, decision.Upgrade, decision.Rejections)
		}
		if !slices.IsSorted(decision.MissingEpisodes) || len(decision.MissingEpisodes) != 25 || decision.MissingEpisodes[0] != 2 {
			t.Errorf("missing episodes = %v, want 2 to 26 in order", decision.MissingEpisodes)
		}
		if len(decision.Episodes) != 1 || decision.Episodes[0].Change != core.EpisodeUpgraded {
			t.Errorf("episodes = %+v, want episode 1 upgraded", decision.Episodes)
		}

		// Nothing held is improved: the pack only fills the season.
		target.HeldEpisodes = []core.HeldEpisode{heldEpisode(1, core.QualityWebDL1080p)}
		decision = core.Decide(target, pack)
		if !decision.Accepted || decision.Upgrade {
			t.Errorf("accepted = %v, upgrade = %v, want a pack taken that replaces nothing; rejections %+v",
				decision.Accepted, decision.Upgrade, decision.Rejections)
		}

		// One missing and none improved is below the threshold.
		target.MissingEpisodes = []int{2}
		decision = core.Decide(target, pack)
		if decision.Accepted || len(decision.Rejections) != 1 || decision.Rejections[0].Reason != core.RejectPackNotEnoughUpgrades ||
			decision.Rejections[0].Score != 1 || decision.Rejections[0].Minimum != 2 {
			t.Errorf("rejections = %+v, want one episode brought of two", decision.Rejections)
		}
	})

	t.Run("an episode release is not a pack", func(t *testing.T) {
		t.Parallel()

		episode := pack
		episode.Episodes = []int{1}
		held := core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1}
		decision := core.Decide(core.Target{Profile: hd(t), Held: &held, HeldEpisodes: []core.HeldEpisode{heldEpisode(1, core.QualityWebDL1080p)}}, episode)
		if !decision.Accepted || len(decision.Episodes) != 0 {
			t.Errorf("decision = %+v", decision)
		}
	})
}

func TestDecideReleaseRules(t *testing.T) {
	t.Parallel()

	const mb = 1 << 20
	release := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	sized := func(size int64) core.ReleaseInfo {
		r := release
		r.Size = size

		return r
	}
	seeded := func(n int) core.ReleaseInfo {
		r := release
		r.Seeders, r.SeedersKnown = n, true

		return r
	}
	limit := func(min, max float64) func(*core.ReleaseRules) {
		return func(r *core.ReleaseRules) {
			r.SizeLimits = []core.SizeLimit{{Quality: core.QualityWebDL1080p, MinPerMinute: min, MaxPerMinute: max}}
		}
	}
	undersized := func(r *core.ReleaseRules) { r.RejectUndersized = true }
	seeders := func(r *core.ReleaseRules) { r.MinSeeders = 5 }

	tests := []struct {
		name    string
		edit    func(*core.ReleaseRules)
		release core.ReleaseInfo
		minutes int
		want    []core.RejectionReason
	}{
		{name: "within the limits", edit: limit(5, 50), release: sized(1000 * mb), minutes: 50},
		{name: "under the least size", edit: limit(5, 50), release: sized(100 * mb), minutes: 50, want: []core.RejectionReason{core.RejectSizeTooSmall}},
		{name: "over the largest size", edit: limit(5, 50), release: sized(5000 * mb), minutes: 50, want: []core.RejectionReason{core.RejectSizeTooLarge}},
		{
			name: "a limit on another quality does not count", release: sized(100 * mb), minutes: 50,
			edit: func(r *core.ReleaseRules) {
				r.SizeLimits = []core.SizeLimit{{Quality: core.QualityBluray1080p, MinPerMinute: 500}}
			},
		},
		{name: "an unknown length leaves the size rules out", edit: func(r *core.ReleaseRules) { limit(5, 50)(r); undersized(r) }, release: sized(1 * mb)},
		{name: "an unknown size leaves them out too", edit: limit(5, 50), release: release, minutes: 50},
		{name: "too small for a 1080p", edit: undersized, release: sized(100 * mb), minutes: 50, want: []core.RejectionReason{core.RejectUndersizedForQuality}},
		{name: "the floor is off by default", edit: func(*core.ReleaseRules) {}, release: sized(100 * mb), minutes: 50},
		{
			name: "an explicit least size is not said twice", edit: func(r *core.ReleaseRules) { limit(5, 0)(r); undersized(r) },
			release: sized(100 * mb), minutes: 50, want: []core.RejectionReason{core.RejectSizeTooSmall},
		},
		{name: "too few seeders", edit: seeders, release: seeded(2), want: []core.RejectionReason{core.RejectSeedersTooLow}},
		{name: "enough seeders", edit: seeders, release: seeded(5)},
		{name: "seeders that are not told pass", edit: seeders, release: release},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: withRules(t, hd(t), tt.edit), Minutes: tt.minutes}, tt.release)
			got := reasons(decision)
			if !slices.Equal(got, tt.want) && (len(got) > 0 || len(tt.want) > 0) {
				t.Errorf("reasons = %v, want %v (%+v)", got, tt.want, decision.Rejections)
			}
		})
	}

	t.Run("the rejection carries the measure", func(t *testing.T) {
		t.Parallel()

		target := core.Target{Profile: withRules(t, hd(t), limit(5, 0)), Minutes: 50}
		decision := core.Decide(target, sized(100*mb))
		if len(decision.Rejections) != 1 || decision.Rejections[0].Actual != 2 || decision.Rejections[0].Limit != 5 {
			t.Errorf("rejections = %+v", decision.Rejections)
		}
	})
}

func TestDecideUpgradePause(t *testing.T) {
	t.Parallel()

	until := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	pause := &core.PauseNotice{Reason: core.PauseMarginalGain, Until: until}
	better := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	held := &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1}

	paused := core.Decide(core.Target{Profile: hd(t), Held: held, Pause: pause}, better)
	if paused.Accepted || len(paused.Rejections) != 1 || paused.Rejections[0].Reason != core.RejectUpgradePaused ||
		!paused.Rejections[0].Until.Equal(until) || paused.Rejections[0].Pause != core.PauseMarginalGain {
		t.Errorf("a paused unit: %+v", paused)
	}

	if first := core.Decide(core.Target{Profile: hd(t), Pause: pause}, better); !first.Accepted {
		t.Errorf("a pause never holds back a first download: %+v", first.Rejections)
	}
}

func TestActivePause(t *testing.T) {
	t.Parallel()

	paused := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	pauses := []core.UpgradePause{{MediaID: 1, UnitID: 2, VersionID: 3, Reason: core.PauseImportFailed, PausedAt: paused}}
	rules := core.DefaultReleaseRules()

	if got := core.ActivePause(pauses, rules, 1, 2, 3, paused.Add(23*time.Hour)); got == nil || got.Reason != core.PauseImportFailed || !got.Until.Equal(paused.Add(24*time.Hour)) {
		t.Errorf("within the pause: %+v", got)
	}
	if got := core.ActivePause(pauses, rules, 1, 2, 3, paused.Add(24*time.Hour)); got != nil {
		t.Errorf("at the end of the pause: %+v", got)
	}
	if got := core.ActivePause(pauses, rules, 1, 9, 3, paused); got != nil {
		t.Errorf("another unit: %+v", got)
	}
	rules.UpgradePauseHours = 0
	if got := core.ActivePause(pauses, rules, 1, 2, 3, paused); got != nil {
		t.Errorf("a profile that does not pause: %+v", got)
	}
}

func TestReleaseRulesAreChecked(t *testing.T) {
	t.Parallel()

	bad := map[string]func(*core.ReleaseRules){
		"a quality the profile does not accept": func(r *core.ReleaseRules) {
			r.SizeLimits = []core.SizeLimit{{Quality: core.QualityDVD, MinPerMinute: 1}}
		},
		"an unknown quality": func(r *core.ReleaseRules) {
			r.SizeLimits = []core.SizeLimit{{Quality: "nope", MinPerMinute: 1}}
		},
		"a least above the largest": func(r *core.ReleaseRules) {
			r.SizeLimits = []core.SizeLimit{{Quality: core.QualityWebDL1080p, MinPerMinute: 9, MaxPerMinute: 3}}
		},
		"two limits for one quality": func(r *core.ReleaseRules) {
			r.SizeLimits = []core.SizeLimit{{Quality: core.QualityWebDL1080p, MinPerMinute: 1}, {Quality: core.QualityWebDL1080p, MaxPerMinute: 3}}
		},
		"a negative size": func(r *core.ReleaseRules) {
			r.SizeLimits = []core.SizeLimit{{Quality: core.QualityWebDL1080p, MinPerMinute: -1}}
		},
		"negative seeders":     func(r *core.ReleaseRules) { r.MinSeeders = -1 },
		"a pack asked for 0":   func(r *core.ReleaseRules) { r.PackUpgradeMinEpisodes = 0 },
		"a negative pause":     func(r *core.ReleaseRules) { r.UpgradePauseHours = -1 },
		"a pause of centuries": func(r *core.ReleaseRules) { r.UpgradePauseHours = 1 << 20 },
	}
	for name, edit := range bad {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rules := core.DefaultReleaseRules()
			edit(&rules)
			if _, err := hd(t).WithRules(rules); err == nil {
				t.Error("accepted")
			}
		})
	}
}

func TestDecideTheReleaseAFileCameFrom(t *testing.T) {
	t.Parallel()

	const name = "Show.S01.FRENCH.1080p.WEB.H264-GROUP"
	from := func(episode int, release string) core.HeldEpisode {
		held := heldEpisode(episode, core.QualityWebDL720p)
		held.File.ReleaseName = release

		return held
	}
	pack := core.ReleaseInfo{Name: name, Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Seasons: []int{1}}
	episode := core.ReleaseInfo{Name: "Show.S01E01.1080p.WEB.H264-GROUP", Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Seasons: []int{1}, Episodes: []int{1}}

	tests := []struct {
		name     string
		held     string
		release  core.ReleaseInfo
		accepted bool
	}{
		{name: "the file came from the release", held: episode.Name, release: episode},
		{name: "the name is read whatever its case", held: "show.s01e01.1080P.web.h264-group", release: episode},
		{name: "another release", held: "Show.S01E01.720p.WEB.H264-OTHER", release: episode, accepted: true},
		{name: "a file whose release is unknown", release: core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1}, accepted: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			held := from(1, tt.held).File
			decision := core.Decide(core.Target{Profile: hd(t), Held: &held}, tt.release)
			if decision.Accepted != tt.accepted {
				t.Errorf("accepted = %v, want %v; rejections %v", decision.Accepted, tt.accepted, decision.Rejections)
			}
			if !tt.accepted && !slices.Equal(reasons(decision), []core.RejectionReason{core.RejectNotAnUpgrade}) {
				t.Errorf("reasons = %v, want not_an_upgrade", reasons(decision))
			}
		})
	}

	t.Run("a season pack betters none of the episodes it gave", func(t *testing.T) {
		t.Parallel()

		profile := withRules(t, hd(t), func(r *core.ReleaseRules) { r.PackUpgradeMinEpisodes = 2 })
		target := core.Target{Profile: profile, HeldEpisodes: []core.HeldEpisode{from(1, name), from(2, name), from(3, "Show.S01E03.720p-OTHER")}}
		decision := core.Decide(target, pack)
		want := []core.EpisodeVerdict{
			{Episode: 1, Change: core.EpisodeUnchanged, Held: core.QualityWebDL720p, Reason: core.RejectNotAnUpgrade},
			{Episode: 2, Change: core.EpisodeUnchanged, Held: core.QualityWebDL720p, Reason: core.RejectNotAnUpgrade},
			{Episode: 3, Change: core.EpisodeUpgraded, Held: core.QualityWebDL720p},
		}
		if !slices.Equal(decision.Episodes, want) {
			t.Errorf("episodes = %+v, want %+v", decision.Episodes, want)
		}
		if decision.Accepted || !slices.Equal(reasons(decision), []core.RejectionReason{core.RejectPackNotEnoughUpgrades}) {
			t.Errorf("accepted = %v, reasons = %v", decision.Accepted, reasons(decision))
		}
	})

	// One Piece S01 on 2026-12-16: a pack of 8 episodes, imported on
	// 2026-12-04, was taken again for the 53 the season of the library still
	// missed. What it held, the library got: the episodes missing are not in it.
	t.Run("a season pack that gave its files brings none of the missing episodes", func(t *testing.T) {
		t.Parallel()

		profile := withRules(t, hd(t), func(r *core.ReleaseRules) { r.PackUpgradeMinEpisodes = 2 })
		target := core.Target{
			Profile: profile, HeldEpisodes: []core.HeldEpisode{from(1, name), from(2, strings.ToLower(name))}, MissingEpisodes: []int{3, 4, 5},
		}
		decision := core.Decide(target, pack)
		if decision.Accepted || len(decision.MissingEpisodes) != 0 || len(decision.Rejections) != 1 ||
			decision.Rejections[0].Reason != core.RejectPackNotEnoughUpgrades || decision.Rejections[0].Score != 0 {
			t.Errorf("decision = %+v; want the pack refused, bringing nothing", decision)
		}

		// Another pack of the season still brings them.
		other := pack
		other.Name = "Show.S01.MULTI.1080p.WEB.H264-OTHER"
		if decision := core.Decide(target, other); !decision.Accepted || !slices.Equal(decision.MissingEpisodes, []int{3, 4, 5}) {
			t.Errorf("another pack: accepted = %v, missing = %v; rejections %+v", decision.Accepted, decision.MissingEpisodes, decision.Rejections)
		}
	})

	t.Run("a file held tells the release it came from", func(t *testing.T) {
		t.Parallel()

		if got := (core.MediaFile{ReleaseName: name}).Held().ReleaseName; got != name {
			t.Errorf("release name = %q, want %q", got, name)
		}
	})
}
