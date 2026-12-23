package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// choice is a choice with something in every part, to see it kept whole.
func choice() core.Choice {
	held := core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, Languages: []string{"fr"}, FormatScore: 80}

	return core.Choice{
		Trigger: core.TriggerRetry,
		RetryOf: &core.GrabRef{ID: 7, ReleaseName: "Show.S03E236.VOF.1080p.WEB-BYOR"},
		Decision: core.Decision{
			Accepted: true, Upgrade: true, Quality: core.QualityWebDL1080p, QualityRank: 2, QualityCount: 8, Revision: 1,
			Language: core.LanguageWanted, FormatScore: 690, FileFormatScore: 650, Health: core.HealthHealthy, SizeFit: core.SizeNear,
			PerMinute: 28, IdealPerMinute: 30, IndexerPriority: 1, Protocol: core.DownloadTorrent, ProtocolPreferred: true,
			Formats: []core.FormatMatch{{ID: 3, Name: "0.5 to 1 GB", Score: 600, Ladder: "Size"}, {ID: 4, Name: "French", Score: 100}},
		},
		Profile: core.ProfileTerms{Name: "4K & HD", Cutoff: core.QualityBluray1080p, UpgradesAllowed: true, MinFormatScoreGain: 10, FormatScoreCutoff: 1000},
		Held:    &held,
		Gains:   []core.UpgradeGain{core.GainQuality, core.GainFormatScore},
		Weighed: 9, Accepted: 4,
		Others: []core.Alternative{
			{
				ReleaseName: "Show.S03E236.MULTi.720p.WEB", Indexer: "YGG", Size: 1 << 29, Seeders: 12, Behind: core.RankedByQuality,
				Decision: core.Decision{Accepted: true, Quality: core.QualityWebDL720p, QualityRank: 3, QualityCount: 8, FormatScore: 100, FileFormatScore: 100},
			},
			{ReleaseName: "Show.S03E236.VOF.1080p.WEB-BYOR", Indexer: "ALPHA", Decision: core.Decision{
				Quality: core.QualityWebDL1080p, Rejections: []core.Rejection{
					{Reason: core.RejectBlocklisted},
					{Reason: core.RejectUpgradePaused, Until: time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC), Pause: core.PauseDownloadFailed},
				},
			}},
		},
	}
}

func TestAGrabKeepsWhyItsReleaseWasTaken(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	why := choice()
	at := time.Date(2026, 11, 26, 19, 6, 0, 0, time.UTC)
	made, err := s.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, IndexerID: 1, Indexer: "BRAVO",
		DownloadClientID: 2, DownloadClient: "qBit", ReleaseName: "The.Matrix.1999.1080p", Protocol: core.DownloadTorrent,
		DownloadID: "0123456789abcdef0123456789abcdef01234567", Status: core.GrabSent, GrabbedAt: at, Choice: &why,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Grab(ctx, made.ID)
	if err != nil || got.Choice == nil || !reflect.DeepEqual(*got.Choice, why) {
		t.Fatalf("Grab().Choice = %+v, %v\nwant %+v", got.Choice, err, why)
	}

	// Its event keeps the same choice, and the other details.
	replaced := core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1}
	events := []core.Event{
		made.Event(core.EventGrabbed, "", at),
		{MediaID: film.ID, Kind: core.EventUpgraded, At: at, Replacement: &core.Replacement{
			File: core.HeldFile{Quality: core.QualityWebDL1080p, Revision: 1, FormatScore: 690}, Replaced: &replaced, Gains: []core.UpgradeGain{core.GainQuality},
		}},
		{MediaID: film.ID, Kind: core.EventDownloadFailed, At: at, Failure: &core.FailureOutcome{SearchedAgain: true}},
	}
	for _, event := range events {
		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := s.Events(ctx, film.ID, 0, 10)
	if err != nil || len(listed) != 3 {
		t.Fatalf("Events() = %+v, %v", listed, err)
	}
	if !reflect.DeepEqual(listed[2].Choice, &why) || listed[2].Replacement != nil || listed[2].Failure != nil {
		t.Errorf("grabbed event = %+v, want the choice alone", listed[2])
	}
	if !reflect.DeepEqual(listed[1].Replacement, events[1].Replacement) || listed[1].Choice != nil {
		t.Errorf("upgraded event = %+v, want its replacement", listed[1])
	}
	if !reflect.DeepEqual(listed[0].Failure, events[2].Failure) {
		t.Errorf("failed event = %+v, want what it led to", listed[0])
	}
}

func TestGrabsEventsAndBlockedReleasesCanBeRemoved(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 26, 19, 6, 0, 0, time.UTC)
	grab, err := s.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, VersionID: film.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA", DownloadClientID: 2, DownloadClient: "qBit",
		ReleaseName: "The.Matrix.1999.VOF.1080p", Protocol: core.DownloadTorrent,
		DownloadID: "0123456789ABCDEF0123456789ABCDEF01234567", Status: core.GrabFailed, GrabbedAt: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvent(ctx, grab.Event(core.EventGrabbed, "", at)); err != nil {
		t.Fatal(err)
	}

	// The blocklist entry of the grab goes by its download identifier even
	// when renamed; another release of the media stays.
	renamed := grab.Blocked(at)
	renamed.ReleaseName = "The.Matrix.1999.FRENCH.1080p"
	other := core.BlockedRelease{MediaID: film.ID, ReleaseName: "The.Matrix.1999.720p", Reason: "failed", BlockedAt: at}
	for _, blocked := range []core.BlockedRelease{renamed, other} {
		if err := s.BlockRelease(ctx, blocked); err != nil {
			t.Fatal(err)
		}
	}
	if gone, err := s.UnblockGrab(ctx, grab); err != nil || gone != 1 {
		t.Errorf("UnblockGrab() = %d, %v; want its entry", gone, err)
	}
	left, err := s.BlockedReleases(ctx, film.ID, 0, 10)
	if err != nil || len(left) != 1 || left[0].ReleaseName != other.ReleaseName {
		t.Fatalf("BlockedReleases() = %+v, %v; want the other one", left, err)
	}
	if gone, err := s.UnblockReleases(ctx, []int64{left[0].ID, 4242}); err != nil || gone != 1 {
		t.Errorf("UnblockReleases() = %d, %v; want one, the unknown passed over", gone, err)
	}

	// A grab forgotten is gone; its event stays.
	if err := s.ForgetGrab(ctx, grab.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Grab(ctx, grab.ID); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("Grab() after ForgetGrab() error = %v, want not found", err)
	}
	if err := s.ForgetGrab(ctx, grab.ID); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("ForgetGrab() again error = %v, want not found", err)
	}
	events, err := s.Events(ctx, film.ID, 0, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("Events() = %+v, %v; want the grab's event", events, err)
	}
	if gone, err := s.DeleteEvents(ctx, []int64{events[0].ID, 4242}); err != nil || gone != 1 {
		t.Errorf("DeleteEvents() = %d, %v; want one", gone, err)
	}
	if events, err := s.Events(ctx, film.ID, 0, 10); err != nil || len(events) != 0 {
		t.Errorf("Events() after DeleteEvents() = %+v, %v; want none", events, err)
	}
}
