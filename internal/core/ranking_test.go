package core_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// gigabytes returns a size in bytes.
func gigabytes(size float64) int64 {
	return int64(size * (1 << 30))
}

func TestDecideWeighsTheHealthOfATorrent(t *testing.T) {
	t.Parallel()

	torrent := func(seeders int) core.ReleaseInfo {
		return core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Protocol: core.DownloadTorrent, Seeders: seeders, SeedersKnown: true}
	}
	tests := []struct {
		name    string
		release core.ReleaseInfo
		want    core.SeedHealth
	}{
		{"no seeder is dead", torrent(0), core.HealthDead},
		{"one seeder is weak", torrent(1), core.HealthWeak},
		{"just below the healthy tier is weak", torrent(core.HealthySeeders - 1), core.HealthWeak},
		{"the healthy tier", torrent(core.HealthySeeders), core.HealthHealthy},
		{"five hundred seeders", torrent(500), core.HealthHealthy},
		{"a release that tells nothing of its seeders", core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Protocol: core.DownloadUsenet}, core.HealthUnknown},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := core.Decide(core.Target{Profile: hd(t)}, test.release).Health; got != test.want {
				t.Errorf("Health = %q, want %q", got, test.want)
			}
		})
	}
}

func TestDecideWeighsTheSizeAgainstTheIdealOfTheQuality(t *testing.T) {
	t.Parallel()

	preferred := withRules(t, hd(t), func(rules *core.ReleaseRules) {
		rules.SizeLimits = []core.SizeLimit{{Quality: core.QualityWebDL1080p, PreferredPerMinute: 100}}
	})
	webdl := func(size int64) core.ReleaseInfo {
		return core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Size: size}
	}
	tests := []struct {
		name    string
		profile core.QualityProfile
		release core.ReleaseInfo
		minutes int
		want    core.SizeFit
		ideal   float64
	}{
		{"an episode of the usual size", hd(t), webdl(gigabytes(2)), 45, core.SizeNear, 45},
		{"an episode four times too large", hd(t), webdl(gigabytes(8)), 45, core.SizeFar, 45},
		{"an episode far too small", hd(t), webdl(gigabytes(0.5)), 45, core.SizeFar, 45},
		{"the profile states its own ideal", preferred, webdl(gigabytes(4.4)), 45, core.SizeNear, 100},
		{"against the ideal of the profile, the usual size is far", preferred, webdl(gigabytes(2)), 45, core.SizeFar, 100},
		{"the length of the content is not known", hd(t), webdl(gigabytes(2)), 0, core.SizeUnknown, 0},
		{"the size is not known", hd(t), webdl(0), 45, core.SizeUnknown, 0},
		{"a quality without an ideal", hd(t), core.ReleaseInfo{Source: core.SourceCam, Revision: 1, Size: gigabytes(1)}, 90, core.SizeUnknown, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: test.profile, Minutes: test.minutes}, test.release)
			if decision.SizeFit != test.want || decision.IdealPerMinute != test.ideal {
				t.Errorf("SizeFit = %q (ideal %v MB/min), want %q (ideal %v)", decision.SizeFit, decision.IdealPerMinute, test.want, test.ideal)
			}
		})
	}
}

func TestDecideCarriesWhereTheReleaseComesFrom(t *testing.T) {
	t.Parallel()

	usenet := withRules(t, hd(t), func(rules *core.ReleaseRules) { rules.PreferredProtocol = core.DownloadUsenet })
	release := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Protocol: core.DownloadUsenet, IndexerPriority: 10}

	plain := core.Decide(core.Target{Profile: hd(t)}, release)
	if plain.IndexerPriority != 10 || plain.Protocol != core.DownloadUsenet || plain.ProtocolPreferred {
		t.Errorf("Decide = %+v, want the priority 10, usenet, and no preferred protocol", plain)
	}
	if preferred := core.Decide(core.Target{Profile: usenet}, release); !preferred.ProtocolPreferred {
		t.Errorf("Decide for a profile preferring usenet = %+v, want the protocol preferred", preferred)
	}
	release.Protocol = core.DownloadTorrent
	if torrent := core.Decide(core.Target{Profile: usenet}, release); torrent.ProtocolPreferred {
		t.Errorf("Decide of a torrent for a profile preferring usenet = %+v, want the protocol not preferred", torrent)
	}
}

func TestCompareDecisionsWithinAQuality(t *testing.T) {
	t.Parallel()

	// Two releases of the same quality, the first one better on one
	// criterion only: it must come first, and the order must hold whatever
	// the order they are given in.
	base := core.Decision{Accepted: true, Language: core.LanguageWanted, QualityRank: 1, QualityCount: 2, Revision: 1, Health: core.HealthHealthy}
	with := func(edit func(*core.Decision)) core.Decision {
		decision := base
		edit(&decision)

		return decision
	}
	tests := []struct {
		name          string
		better, worse core.Decision
	}{
		{
			// The case the order was changed for: a dying torrent is not
			// worth a point of score.
			name:   "five hundred seeders before one seeder that scores one more",
			better: base,
			worse:  with(func(d *core.Decision) { d.Health, d.FormatScore = core.HealthWeak, 1 }),
		},
		{
			name:   "a weak torrent before a dead one",
			better: with(func(d *core.Decision) { d.Health = core.HealthWeak }),
			worse:  with(func(d *core.Decision) { d.Health, d.FormatScore = core.HealthDead, 100 }),
		},
		{
			name:   "a usenet release stands with a healthy torrent: the score settles",
			better: with(func(d *core.Decision) { d.Health, d.FormatScore = core.HealthUnknown, 10 }),
			worse:  base,
		},
		{
			name:   "the quality still comes before the health",
			better: with(func(d *core.Decision) { d.Health = core.HealthDead }),
			worse:  with(func(d *core.Decision) { d.QualityRank = 2 }),
		},
		{
			name:   "the language still comes before the health",
			better: with(func(d *core.Decision) { d.Health = core.HealthDead }),
			worse:  with(func(d *core.Decision) { d.Language = core.LanguageOther }),
		},
		{
			name:   "at the same health, the score of the formats",
			better: with(func(d *core.Decision) { d.FormatScore = 10 }),
			worse:  with(func(d *core.Decision) { d.SizeFit = core.SizeNear }),
		},
		{
			name:   "at the same score, the revision",
			better: with(func(d *core.Decision) { d.Revision = 2 }),
			worse:  with(func(d *core.Decision) { d.SizeFit = core.SizeNear }),
		},
		{
			name:   "then a size near the ideal",
			better: with(func(d *core.Decision) { d.SizeFit = core.SizeNear }),
			worse:  with(func(d *core.Decision) { d.SizeFit = core.SizeUnknown; d.IndexerPriority = 1 }),
		},
		{
			name:   "an unknown size before one far from the ideal",
			better: with(func(d *core.Decision) { d.SizeFit = core.SizeUnknown }),
			worse:  with(func(d *core.Decision) { d.SizeFit = core.SizeFar; d.IndexerPriority = 1 }),
		},
		{
			name:   "then the indexer asked first",
			better: with(func(d *core.Decision) { d.IndexerPriority = 1 }),
			worse:  with(func(d *core.Decision) { d.IndexerPriority = 2; d.ProtocolPreferred = true }),
		},
		{
			name:   "an indexer without a priority stands at the default one",
			better: with(func(d *core.Decision) { d.IndexerPriority = core.DefaultIndexerPriority - 1 }),
			worse:  with(func(d *core.Decision) { d.IndexerPriority = 0 }),
		},
		{
			name:   "then the protocol the profile prefers",
			better: with(func(d *core.Decision) { d.ProtocolPreferred = true }),
			worse:  base,
		},
		{
			name:   "an episode before a season pack the profile ranks after the episodes",
			better: with(func(d *core.Decision) { d.QualityRank = 2; d.Health = core.HealthDead }),
			worse:  with(func(d *core.Decision) { d.AfterEpisodes = true }),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := core.CompareDecisions(test.better, test.worse); got >= 0 {
				t.Errorf("CompareDecisions(better, worse) = %d, want < 0", got)
			}
			if got := core.CompareDecisions(test.worse, test.better); got <= 0 {
				t.Errorf("CompareDecisions(worse, better) = %d, want > 0", got)
			}
		})
	}
}

func TestDecideSeasonPackForOneEpisode(t *testing.T) {
	t.Parallel()

	season, episode := 2, 5
	wanted := &core.Wanted{Kind: core.MediaKindSeries, Titles: []string{"Lantern Street"}, Season: &season, Episode: &episode}
	wholeSeason := &core.Wanted{Kind: core.MediaKindSeries, Titles: []string{"Lantern Street"}, Season: &season}
	pack := core.ReleaseInfo{Title: "Lantern Street", Seasons: []int{2}, Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	single := core.ReleaseInfo{Title: "Lantern Street", Seasons: []int{2}, Episodes: []int{5}, Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	profile := func(rule core.PackForEpisode) core.QualityProfile {
		return withRules(t, hd(t), func(rules *core.ReleaseRules) { rules.PackForEpisode = rule })
	}

	tests := []struct {
		name          string
		profile       core.QualityProfile
		wanted        *core.Wanted
		release       core.ReleaseInfo
		accepted      bool
		afterEpisodes bool
		reasons       []core.RejectionReason
	}{
		{"by default a pack is taken, after the episodes", hd(t), wanted, pack, true, true, []core.RejectionReason{}},
		{"a profile that accepts it ranks it as an episode", profile(core.PackAccepted), wanted, pack, true, false, []core.RejectionReason{}},
		{"a profile that ranks it after the episodes", profile(core.PackAfterEpisodes), wanted, pack, true, true, []core.RejectionReason{}},
		{"a profile that refuses it says why", profile(core.PackRejected), wanted, pack, false, false, []core.RejectionReason{core.RejectPackForEpisode}},
		{"the episode itself is not a pack", profile(core.PackRejected), wanted, single, true, false, []core.RejectionReason{}},
		{"a pack searched for its season is what is wanted", profile(core.PackRejected), wholeSeason, pack, true, false, []core.RejectionReason{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: test.profile, Wanted: test.wanted}, test.release)
			if decision.Accepted != test.accepted || decision.AfterEpisodes != test.afterEpisodes || !reflect.DeepEqual(reasons(decision), test.reasons) {
				t.Errorf("Decide = accepted %v, after episodes %v, %v; want %v, %v, %v",
					decision.Accepted, decision.AfterEpisodes, reasons(decision), test.accepted, test.afterEpisodes, test.reasons)
			}
		})
	}
}

func TestPackForEpisodeIsChecked(t *testing.T) {
	t.Parallel()

	for rule, ok := range map[core.PackForEpisode]bool{
		core.PackAccepted: true, core.PackAfterEpisodes: true, core.PackRejected: true, "": true, "sometimes": false,
	} {
		rules := core.DefaultReleaseRules()
		rules.PackForEpisode = rule
		if err := rules.Validate(); (err == nil) != ok {
			t.Errorf("Validate with pack rule %q: error %v, want ok=%v", rule, err, ok)
		}
	}
	if rules := core.DefaultReleaseRules(); rules.PackForEpisode != core.PackAfterEpisodes {
		t.Errorf("DefaultReleaseRules().PackForEpisode = %q, want %q", rules.PackForEpisode, core.PackAfterEpisodes)
	}
	// Rules that say nothing of it follow the default, said out loud.
	if profile := withRules(t, hd(t), func(rules *core.ReleaseRules) { rules.PackForEpisode = "" }); profile.Rules.PackForEpisode != core.PackAfterEpisodes {
		t.Errorf("WithRules without a pack rule = %q, want %q", profile.Rules.PackForEpisode, core.PackAfterEpisodes)
	}

	for protocol, ok := range map[core.DownloadProtocol]bool{"": true, core.DownloadTorrent: true, core.DownloadUsenet: true, "ftp": false} {
		rules := core.DefaultReleaseRules()
		rules.PreferredProtocol = protocol
		if err := rules.Validate(); (err == nil) != ok {
			t.Errorf("Validate with preferred protocol %q: error %v, want ok=%v", protocol, err, ok)
		}
	}
}

func TestCompareDecisionsSortsAWholeSearch(t *testing.T) {
	t.Parallel()

	profile := hd(t)
	target := core.Target{Profile: profile, Minutes: 45}
	release := func(seeders int, size float64) core.ReleaseInfo {
		return core.ReleaseInfo{
			Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Size: gigabytes(size),
			Protocol: core.DownloadTorrent, Seeders: seeders, SeedersKnown: true, IndexerPriority: core.DefaultIndexerPriority,
		}
	}
	dying := core.Decide(target, release(1, 2))
	bloated := core.Decide(target, release(500, 9))
	healthy := core.Decide(target, release(500, 2))
	dead := core.Decide(target, release(0, 2))

	got := []core.Decision{dead, dying, bloated, healthy}
	slices.SortStableFunc(got, core.CompareDecisions)
	if want := []core.Decision{healthy, bloated, dying, dead}; !reflect.DeepEqual(got, want) {
		t.Errorf("sorted = %+v\nwant %+v", got, want)
	}
}
