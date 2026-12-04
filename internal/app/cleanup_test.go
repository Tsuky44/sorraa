package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

const cleanupGiB = int64(1) << 30

var cleanupClock = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

// fakeSeedbox is a download client that holds torrents and removes the ones
// it is asked to.
type fakeSeedbox struct {
	free     int64
	torrents []core.ClientTorrent
	removed  [][]string
	refuse   error
	down     error
	// files are the files of the torrents, by hash; read counts the
	// readings, by hash.
	files map[string][]core.TorrentFile
	read  map[string]int
}

func (f *fakeSeedbox) Client(_ context.Context, id int64) (core.DownloadClient, error) {
	return core.DownloadClient{ID: id, Name: "Seedbox"}, nil
}

func (f *fakeSeedbox) Space(context.Context, core.DownloadClient) (core.ClientSpace, error) {
	if f.down != nil {
		return core.ClientSpace{}, f.down
	}

	return core.ClientSpace{FreeBytes: f.free, Torrents: f.torrents}, nil
}

func (f *fakeSeedbox) TorrentFiles(_ context.Context, _ core.DownloadClient, hash string) ([]core.TorrentFile, error) {
	if f.read == nil {
		f.read = map[string]int{}
	}
	f.read[hash]++

	return f.files[hash], nil
}

func (f *fakeSeedbox) RemoveTorrents(_ context.Context, _ core.DownloadClient, hashes []string) error {
	if f.refuse != nil {
		return f.refuse
	}
	f.removed = append(f.removed, hashes)

	return nil
}

type cleanupFixture struct {
	cleanups *app.Cleanups
	db       *store.Store
	seedbox  *fakeSeedbox
	queue    *fakeQueue
	client   core.DownloadClient
}

func newCleanups(t *testing.T) cleanupFixture {
	t.Helper()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	draft, err := core.NewDownloadClient(core.DownloadClientDraft{Name: "Seedbox", Kind: core.DownloadClientQBittorrent, URL: "https://seedbox.example"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := db.CreateDownloadClient(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	week := 7 * 24 * time.Hour
	seedbox := &fakeSeedbox{
		free: 400 * cleanupGiB,
		torrents: []core.ClientTorrent{
			{Hash: "old", Name: "Old film", Size: 300 * cleanupGiB, Complete: true, ContentPath: "/dl/old", AddedAt: cleanupClock.Add(-8 * week), CompletedAt: cleanupClock.Add(-8 * week), LastActivity: cleanupClock.Add(-6 * week)},
			{Hash: "oldx", Name: "Old film", Size: 300 * cleanupGiB, Complete: true, Tags: []string{"cross-seed"}, ContentPath: "/dl/old", AddedAt: cleanupClock.Add(-7 * week), CompletedAt: cleanupClock.Add(-7 * week), LastActivity: cleanupClock.Add(-time.Hour)},
			{Hash: "fresh", Name: "Fresh film", Size: 300 * cleanupGiB, Complete: true, ContentPath: "/dl/fresh", AddedAt: cleanupClock.Add(-time.Hour), CompletedAt: cleanupClock.Add(-time.Hour), LastActivity: cleanupClock},
			{Hash: "pending", Name: "Waiting for its import", Size: 300 * cleanupGiB, Complete: true, ContentPath: "/dl/pending", AddedAt: cleanupClock.Add(-9 * week), CompletedAt: cleanupClock.Add(-9 * week), LastActivity: cleanupClock.Add(-9 * week)},
		},
	}
	queue := &fakeQueue{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return cleanupFixture{
		cleanups: app.NewCleanups(db, seedbox, queue, func() time.Time { return cleanupClock }, logger),
		db:       db, seedbox: seedbox, queue: queue, client: client,
	}
}

func (f cleanupFixture) settings() app.CleanupRuleSettings {
	return app.CleanupRuleSettings{
		Name: "Seedbox", DownloadClientID: f.client.ID, Enabled: true, DryRun: true, IntervalMinutes: 60,
		FreeBelowGB: 500, FreeTargetGB: 600, MinAgeHours: 24 * 7, MinInactiveHours: 24 * 3, CrossSeedTag: "cross-seed",
	}
}

// keepAGrab makes the torrent "pending" a grab sorraa has not imported.
func (f cleanupFixture) keepAGrab(t *testing.T) {
	t.Helper()

	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, cleanupClock)
	if err != nil {
		t.Fatal(err)
	}
	show, err := f.db.CreateMedia(context.Background(), film)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.CreateGrab(context.Background(), core.Grab{
		MediaID: show.ID, VersionID: show.Versions[0].ID, Indexer: "i", DownloadClientID: f.client.ID, DownloadClient: "Seedbox",
		ReleaseName: "r", GUID: "g", Protocol: core.DownloadTorrent, DownloadID: "PENDING", Status: core.GrabCompleted, GrabbedAt: cleanupClock,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestACleanupRemovesTheBaseWithItsCrossSeedsAndSparesWhatSorraaStillNeeds(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	ctx := context.Background()
	f.keepAGrab(t)

	settings := f.settings()
	settings.DryRun = false
	rule, err := f.cleanups.Add(ctx, settings)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	run, err := f.cleanups.RunNow(ctx, rule.ID)
	if err != nil {
		t.Fatalf("RunNow() error = %v", err)
	}
	// 400 GiB free, 600 wanted: the idlest eligible group is the old film,
	// which frees 300 GiB at once; "pending" is a grab not imported.
	if want := [][]string{{"old", "oldx"}}; !reflect.DeepEqual(f.seedbox.removed, want) {
		t.Errorf("removed = %v, want %v", f.seedbox.removed, want)
	}
	if run.DryRun || !run.Triggered || !run.Reached || run.FreedBytes != 300*cleanupGiB || run.Error != "" {
		t.Errorf("run = %+v, want a real, triggered run that freed 300 GiB and reached its target", run)
	}
	if len(run.Items) != 1 || run.Items[0].CrossSeeds != 1 || run.Items[0].Name != "Old film" {
		t.Errorf("run items = %+v, want the old film with one cross-seed", run.Items)
	}

	runs, _, err := f.cleanups.Runs(ctx, rule.ID, 0)
	if err != nil || len(runs) != 1 || runs[0].ID != run.ID {
		t.Errorf("Runs() = %v, %v; want the run just made", runs, err)
	}
	if got, _ := f.db.CleanupRule(ctx, rule.ID); !got.LastRunAt.Equal(cleanupClock) {
		t.Errorf("LastRunAt = %v, want %v", got.LastRunAt, cleanupClock)
	}
}

func TestADryRunRemovesNothingAndTheRunSaysWhatItWould(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	ctx := context.Background()

	rule, err := f.cleanups.Add(ctx, f.settings())
	if err != nil {
		t.Fatal(err)
	}
	run, err := f.cleanups.RunNow(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.seedbox.removed) != 0 {
		t.Errorf("a dry run removed %v", f.seedbox.removed)
	}
	if !run.DryRun || len(run.Items) == 0 || run.FreedBytes == 0 {
		t.Errorf("run = %+v, want a dry run that lists what it would remove", run)
	}

	// The preview is a dry run whatever the mode, and records nothing.
	settings := f.settings()
	settings.DryRun = false
	if _, err := f.cleanups.Replace(ctx, rule.ID, settings); err != nil {
		t.Fatal(err)
	}
	plan, err := f.cleanups.Preview(ctx, rule.ID)
	if err != nil || len(plan.Items) == 0 || len(f.seedbox.removed) != 0 {
		t.Errorf("Preview() = %+v, %v with %v removed; want a plan and nothing removed", plan, err, f.seedbox.removed)
	}
	if runs, _, _ := f.cleanups.Runs(ctx, rule.ID, 0); len(runs) != 1 {
		t.Errorf("%d runs after a preview, want the one of RunNow", len(runs))
	}
}

func TestACleanupDoesNothingWhileThereIsRoom(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	f.seedbox.free = 900 * cleanupGiB
	settings := f.settings()
	settings.DryRun = false
	rule, err := f.cleanups.Add(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}

	run, err := f.cleanups.RunNow(context.Background(), rule.ID)
	if err != nil || run.Triggered || len(f.seedbox.removed) != 0 || len(run.Items) != 0 {
		t.Errorf("RunNow() = %+v, %v with %v removed; want a run that did not trigger", run, err, f.seedbox.removed)
	}
}

func TestACleanupThatCannotReachTheClientRemovesNothingAndSaysWhy(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	ctx := context.Background()
	f.seedbox.down = core.ErrDownloadClientUnreachable
	settings := f.settings()
	settings.DryRun = false
	rule, _ := f.cleanups.Add(ctx, settings)

	run, err := f.cleanups.RunNow(ctx, rule.ID)
	if err != nil {
		t.Fatalf("RunNow() error = %v, want the failure recorded in the run", err)
	}
	if run.Error == "" || len(f.seedbox.removed) != 0 {
		t.Errorf("run = %+v, removed %v; want an error and nothing removed", run, f.seedbox.removed)
	}

	// A client that refuses the removal stops the run where it stood.
	f.seedbox.down, f.seedbox.refuse = nil, core.ErrDownloadClientUnreachable
	run, err = f.cleanups.RunNow(ctx, rule.ID)
	if err != nil || run.Error == "" || run.FreedBytes != 0 || run.Reached {
		t.Errorf("RunNow() = %+v, %v; want a run that failed to remove and freed nothing", run, err)
	}
}

func TestTheDueRulesAreQueuedOnceAndTheJobRunsThem(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	ctx := context.Background()

	due, _ := f.cleanups.Add(ctx, f.settings())
	off := f.settings()
	off.Name, off.Enabled = "Off", false
	if _, err := f.cleanups.Add(ctx, off); err != nil {
		t.Fatal(err)
	}
	recent := f.settings()
	recent.Name = "Recent"
	recentRule, _ := f.cleanups.Add(ctx, recent)
	if err := f.db.TouchCleanupRule(ctx, recentRule.ID, cleanupClock.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}

	if err := f.cleanups.PlanJob(ctx, ""); err != nil {
		t.Fatalf("PlanJob() error = %v", err)
	}
	want := []queuedJob{{app.JobRunCleanup, strconv.FormatInt(due.ID, 10), cleanupClock}}
	if !reflect.DeepEqual(f.queue.jobs, want) {
		t.Errorf("queued = %v, want only the rule that is enabled and due: %v", f.queue.jobs, want)
	}

	if err := f.cleanups.RunJob(ctx, strconv.FormatInt(due.ID, 10)); err != nil {
		t.Fatalf("RunJob() error = %v", err)
	}
	if runs, _, _ := f.cleanups.Runs(ctx, due.ID, 0); len(runs) != 1 {
		t.Errorf("%d runs after the job, want 1", len(runs))
	}
	if err := f.cleanups.RunJob(ctx, "9999"); err != nil {
		t.Errorf("RunJob(a rule that is gone) error = %v, want none", err)
	}
	// Once it ran, the rule is not due again before its interval.
	f.queue.jobs = nil
	if err := f.cleanups.PlanJob(ctx, ""); err != nil || len(f.queue.jobs) != 0 {
		t.Errorf("PlanJob() queued %v after the run (%v), want nothing", f.queue.jobs, err)
	}
}

func TestACleanupRuleIsValidatedAndKeepsItsName(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	ctx := context.Background()

	bad := f.settings()
	bad.FreeTargetGB = 100
	if _, err := f.cleanups.Add(ctx, bad); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Add(a target below the threshold) error = %v, want %v", err, core.ErrInvalid)
	}
	if _, err := f.cleanups.Add(ctx, f.settings()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cleanups.Add(ctx, f.settings()); !errors.Is(err, core.ErrCleanupRuleExists) {
		t.Errorf("Add(a name used) error = %v, want %v", err, core.ErrCleanupRuleExists)
	}
	if err := f.cleanups.Remove(ctx, 9999); !errors.Is(err, core.ErrCleanupRuleNotFound) {
		t.Errorf("Remove(unknown) error = %v, want %v", err, core.ErrCleanupRuleNotFound)
	}
}

// cross-seed in link mode puts a cross-seed in another folder, its files
// links to those of the base under other names: it is told by its files,
// read only when the rule has to make room, once per torrent (ADR 0065).
func TestACleanupTellsALinkedCrossSeedByItsFiles(t *testing.T) {
	t.Parallel()
	f := newCleanups(t)
	ctx := context.Background()
	f.keepAGrab(t)
	film := core.TorrentFile{Path: "Old.Film.2020.1080p/Old.Film.2020.1080p.mkv", Size: 300*cleanupGiB - 77}
	f.seedbox.torrents[1].ContentPath = "/links/TrackerB/Old Film (2020)"
	f.seedbox.files = map[string][]core.TorrentFile{
		"old":     {film, {Path: "Old.Film.2020.1080p/old.nfo", Size: 4096}},
		"oldx":    {{Path: "Old Film (2020)/old film.mkv", Size: film.Size}},
		"fresh":   {{Path: "fresh.mkv", Size: 300 * cleanupGiB}},
		"pending": {{Path: "pending.mkv", Size: 300 * cleanupGiB}},
	}

	rule, err := f.cleanups.Add(ctx, f.settings())
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		plan, err := f.cleanups.Preview(ctx, rule.ID)
		if err != nil {
			t.Fatalf("Preview() error = %v", err)
		}
		if len(plan.Items) == 0 || plan.Items[0].Base.Hash != "old" || len(plan.Items[0].CrossSeeds) != 1 || plan.Items[0].CrossSeeds[0].Hash != "oldx" {
			t.Fatalf("Preview() items = %+v, want the old film with its linked cross-seed", plan.Items)
		}
	}
	if want := map[string]int{"old": 1, "oldx": 1, "fresh": 1, "pending": 1}; !reflect.DeepEqual(f.seedbox.read, want) {
		t.Errorf("files read %v, want each torrent once", f.seedbox.read)
	}

	// With room enough, nothing is read.
	f.seedbox.free, f.seedbox.read = 900*cleanupGiB, nil
	f.seedbox.torrents = append(f.seedbox.torrents, core.ClientTorrent{Hash: "new", Size: cleanupGiB, Complete: true, ContentPath: "/dl/new"})
	if _, err := f.cleanups.Preview(ctx, rule.ID); err != nil || len(f.seedbox.read) != 0 {
		t.Errorf("Preview() error = %v, files read %v; want none read with room enough", err, f.seedbox.read)
	}
}
