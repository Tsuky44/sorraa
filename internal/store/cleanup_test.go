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

func cleanupRule(t *testing.T, clientID int64, name string) core.CleanupRule {
	t.Helper()

	rule, err := core.NewCleanupRule(core.CleanupRuleDraft{
		Name: name, DownloadClientID: clientID, Enabled: true, DryRun: true, IntervalMinutes: 60,
		FreeBelowGB: 500, FreeTargetGB: 800, MinAgeHours: 168, MinInactiveHours: 72,
		CrossSeedTag: "cross-seed", Categories: []string{"films", "series"}, KeepTags: []string{"keep"},
	})
	if err != nil {
		t.Fatal(err)
	}

	return rule
}

func TestCleanupRulesRoundTripAndGoWithTheirClient(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	client, err := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{Name: "Seedbox", Kind: core.DownloadClientQBittorrent, URL: "https://seedbox.example"}))
	if err != nil {
		t.Fatal(err)
	}

	created, err := s.CreateCleanupRule(ctx, cleanupRule(t, client.ID, "Seedbox"))
	if err != nil {
		t.Fatalf("CreateCleanupRule() error = %v", err)
	}
	got, err := s.CleanupRule(ctx, created.ID)
	if err != nil || !reflect.DeepEqual(got, created) {
		t.Fatalf("CleanupRule() = %+v, %v; want %+v", got, err, created)
	}

	if _, err := s.CreateCleanupRule(ctx, cleanupRule(t, client.ID, "seedbox")); !errors.Is(err, core.ErrCleanupRuleExists) {
		t.Errorf("a name already used: error = %v, want %v", err, core.ErrCleanupRuleExists)
	}
	if _, err := s.CreateCleanupRule(ctx, cleanupRule(t, 999, "Elsewhere")); !errors.Is(err, core.ErrDownloadClientNotFound) {
		t.Errorf("a client that does not exist: error = %v, want %v", err, core.ErrDownloadClientNotFound)
	}

	ranAt := time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)
	if err := s.TouchCleanupRule(ctx, created.ID, ranAt); err != nil {
		t.Fatal(err)
	}
	created.DryRun, created.FreeTargetGB = false, 900
	if err := s.UpdateCleanupRule(ctx, created); err != nil {
		t.Fatalf("UpdateCleanupRule() error = %v", err)
	}
	got, _ = s.CleanupRule(ctx, created.ID)
	if got.DryRun || got.FreeTargetGB != 900 || !got.LastRunAt.Equal(ranAt) {
		t.Errorf("after the update: dry run %v, target %d, last run %v; want a real rule of 900 GiB that kept its last run", got.DryRun, got.FreeTargetGB, got.LastRunAt)
	}

	// A rule goes with its client.
	if err := s.DeleteDownloadClient(ctx, client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CleanupRule(ctx, created.ID); !errors.Is(err, core.ErrCleanupRuleNotFound) {
		t.Errorf("after the client was removed: error = %v, want %v", err, core.ErrCleanupRuleNotFound)
	}
}

func TestCleanupRunsAreKeptByRuleAndPruned(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	client, _ := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{Name: "Seedbox", Kind: core.DownloadClientQBittorrent, URL: "https://seedbox.example"}))
	rule, err := s.CreateCleanupRule(ctx, cleanupRule(t, client.ID, "Seedbox"))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.CreateCleanupRule(ctx, cleanupRule(t, client.ID, "Other"))

	at := time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)
	for i := range 35 {
		run := core.CleanupRun{
			RuleID: rule.ID, RanAt: at.Add(time.Duration(i) * time.Hour), DryRun: true, Triggered: true,
			FreeBytes: 10, TargetBytes: 20, FreedBytes: 5, Reached: false,
			Items: []core.CleanupRunItem{{Name: "Film", Size: 5, Hashes: []string{"aaaa", "bbbb"}, CrossSeeds: 1}},
		}
		if _, err := s.SaveCleanupRun(ctx, run); err != nil {
			t.Fatalf("SaveCleanupRun() error = %v", err)
		}
	}
	if _, err := s.SaveCleanupRun(ctx, core.CleanupRun{RuleID: other.ID, RanAt: at}); err != nil {
		t.Fatal(err)
	}

	runs, err := s.CleanupRuns(ctx, rule.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 30 {
		t.Fatalf("%d runs kept, want 30", len(runs))
	}
	if !runs[0].RanAt.Equal(at.Add(34*time.Hour)) || runs[0].Items[0].Hashes[1] != "bbbb" || !runs[0].DryRun {
		t.Errorf("latest run = %+v, want the last one saved with its items", runs[0])
	}
	older, _ := s.CleanupRuns(ctx, rule.ID, runs[9].ID, 100)
	if len(older) != 20 || older[0].ID >= runs[9].ID {
		t.Errorf("page after the 10th run has %d runs, want the 20 older ones", len(older))
	}
	if others, _ := s.CleanupRuns(ctx, other.ID, 0, 100); len(others) != 1 {
		t.Errorf("%d runs for the other rule, want its own", len(others))
	}
}

func TestUnimportedDownloadIDsAreTheGrabsStillNeeded(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []core.GrabStatus{core.GrabDownloading, core.GrabCompleted, core.GrabImportFailed, core.GrabImported, core.GrabFailed, core.GrabMissing, core.GrabUnneeded} {
		_, err := s.CreateGrab(ctx, core.Grab{
			MediaID: show.ID, VersionID: show.Versions[0].ID, Indexer: "i", DownloadClientID: 1, DownloadClient: "c",
			ReleaseName: "r", GUID: string(rune('a' + i)), Protocol: core.DownloadTorrent, DownloadID: "HASH-" + string(status),
			Status: status, GrabbedAt: time.Now(),
		})
		if err != nil {
			t.Fatalf("CreateGrab(%s) error = %v", status, err)
		}
	}

	got, err := s.UnimportedDownloadIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"hash-downloading": true, "hash-completed": true, "hash-import_failed": true}
	if len(got) != len(want) {
		t.Fatalf("UnimportedDownloadIDs() = %v, want %v", got, want)
	}
	for _, id := range got {
		if !want[id] {
			t.Errorf("UnimportedDownloadIDs() has %q, which is not a grab still needed", id)
		}
	}
	if none, _ := s.UnimportedDownloadIDs(ctx, 2); len(none) != 0 {
		t.Errorf("UnimportedDownloadIDs(other client) = %v, want none", none)
	}
}
