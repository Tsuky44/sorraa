package core_test

import (
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// A release tried before replaces no file held, whatever its name promises
// (ADR 0082).
func TestDecideAReleaseTriedBefore(t *testing.T) {
	t.Parallel()

	const hash = "0123456789abcdef0123456789abcdef01234567"
	tried := []core.ReleaseIdentity{{Name: "Film.2025.1080p.WEB.H264-LIAR", Indexer: "Tracker", InfoHash: hash, GUID: "t/1"}}
	release := func(name, indexer, infoHash, guid string) core.ReleaseInfo {
		return core.ReleaseInfo{Name: name, Indexer: indexer, InfoHash: infoHash, GUID: guid, Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	}
	lesser := &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, ReleaseName: "Film.2025.720p.WEB.H264-OTHER"}
	same := &core.HeldFile{Quality: core.QualityWebDL1080p, Revision: 1}

	tests := []struct {
		name    string
		held    *core.HeldFile
		release core.ReleaseInfo
		want    []core.RejectionReason
	}{
		{"the same name, however it is cased", lesser, release("film.2025.1080P.web.h264-liar", "", "", ""), []core.RejectionReason{core.RejectSuperseded}},
		{"the same torrent under another name", lesser, release("Film.RENAMED", "Other", hash, ""), []core.RejectionReason{core.RejectSuperseded}},
		{"the same identifier at the same indexer", lesser, release("Film.RENAMED", "Tracker", "", "t/1"), []core.RejectionReason{core.RejectSuperseded}},
		{"the same identifier at another indexer is another release", lesser, release("Film.RENAMED", "Other", "", "t/1"), nil},
		{"a release never tried", lesser, release("Film.2025.1080p.WEB.H264-NEW", "Tracker", "", "t/2"), nil},
		{"nothing is held any more", nil, release("Film.2025.1080p.WEB.H264-LIAR", "Tracker", hash, "t/1"), nil},
		{"another reason already keeps it out", same, release("Film.2025.1080p.WEB.H264-LIAR", "Tracker", hash, "t/1"), []core.RejectionReason{core.RejectCutoffMet}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: hd(t), Held: tt.held, Tried: tried}, tt.release)
			if !slices.Equal(reasons(decision), tt.want) || decision.Accepted != (len(tt.want) == 0) {
				t.Errorf("accepted = %v, reasons = %v; want %v", decision.Accepted, reasons(decision), tt.want)
			}
		})
	}
}

func TestDecideASeasonPackTriedBefore(t *testing.T) {
	t.Parallel()

	const name = "Show.S01.1080p.WEB.H264-LIAR"
	pack := core.ReleaseInfo{Name: name, Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Seasons: []int{1}}
	target := core.Target{
		Profile:         withRules(t, hd(t), func(r *core.ReleaseRules) { r.PackUpgradeMinEpisodes = 1 }),
		HeldEpisodes:    []core.HeldEpisode{heldEpisode(1, core.QualityWebDL720p), heldEpisode(2, core.QualityWebDL720p)},
		MissingEpisodes: []int{3, 4},
	}
	if decision := core.Decide(target, pack); !decision.Accepted {
		t.Fatalf("a pack never tried is refused: %v", reasons(decision))
	}

	target.Tried = []core.ReleaseIdentity{{Name: name}}
	decision := core.Decide(target, pack)
	want := []core.EpisodeVerdict{
		{Episode: 1, Change: core.EpisodeUnchanged, Held: core.QualityWebDL720p, Reason: core.RejectSuperseded},
		{Episode: 2, Change: core.EpisodeUnchanged, Held: core.QualityWebDL720p, Reason: core.RejectSuperseded},
	}
	if !slices.Equal(decision.Episodes, want) || len(decision.MissingEpisodes) != 0 {
		t.Errorf("episodes = %+v, missing = %v; want %+v and none", decision.Episodes, decision.MissingEpisodes, want)
	}
	if decision.Accepted || !slices.Equal(reasons(decision), []core.RejectionReason{core.RejectPackNotEnoughUpgrades}) {
		t.Errorf("accepted = %v, reasons = %v; want the pack to bring nothing", decision.Accepted, reasons(decision))
	}
}

func TestTheReleasesTriedForAVersion(t *testing.T) {
	t.Parallel()

	grab := func(name string, version int64, status core.GrabStatus, failure core.ImportFailure) core.Grab {
		return core.Grab{
			ReleaseName: name, VersionID: version, Status: status, ImportFailure: failure,
			Indexer: "Tracker", GUID: "guid " + name, Protocol: core.DownloadTorrent, DownloadID: "ABCDEF",
		}
	}
	got := core.TriedReleases([]core.Grab{
		grab("imported", 1, core.GrabImported, ""),
		grab("left out", 1, core.GrabImportFailed, core.ImportNotAnUpgrade),
		grab("no room", 1, core.GrabImportFailed, core.ImportNoRoom),
		grab("failed", 1, core.GrabFailed, ""),
		grab("under way", 1, core.GrabDownloading, ""),
		grab("another version", 2, core.GrabImported, ""),
		// The same release taken twice is told once.
		grab("imported", 1, core.GrabImported, ""),
	}, 1)
	want := []core.ReleaseIdentity{
		{Name: "imported", Indexer: "Tracker", InfoHash: "abcdef", GUID: "guid imported"},
		{Name: "left out", Indexer: "Tracker", InfoHash: "abcdef", GUID: "guid left out"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("TriedReleases() = %+v, want %+v", got, want)
	}
}
