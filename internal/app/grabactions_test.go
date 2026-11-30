package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// grabFixture is a film in a real store, with a download client.
type grabFixture struct {
	db      *store.Store
	media   core.Media
	finder  *fakeFinder
	clients *fakeClients
	now     *clock
	grabs   *app.Grabs
}

func newGrabFixture(t *testing.T) *grabFixture {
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
	noon := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	f := &grabFixture{
		db: db, media: media, finder: &fakeFinder{}, now: &clock{at: noon},
		clients: &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit"}}},
	}
	f.grabs = app.NewGrabs(f.finder, magnets{}, f.clients, db, db, storedLibrary{db}, f.now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return f
}

// grab records a grab of the film in the state given.
func (f *grabFixture) grab(t *testing.T, name, hash string, status core.GrabStatus) core.Grab {
	t.Helper()

	made, err := f.db.CreateGrab(context.Background(), core.Grab{
		MediaID: f.media.ID, UnitID: f.media.Units[0].ID, VersionID: f.media.Versions[0].ID, IndexerID: 1, Indexer: "C411",
		DownloadClientID: 1, DownloadClient: "qBit", ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: hash,
		Status: status, GrabbedAt: f.now.at,
	})
	if err != nil {
		t.Fatal(err)
	}

	return made
}

// found is a release a search found for the film.
func (f *grabFixture) found(id, name string, seeders int, decision core.Decision, target core.Target) app.FoundRelease {
	return app.FoundRelease{
		ID: id, MediaID: f.media.ID, MediaKind: core.MediaKindMovie, UnitID: f.media.Units[0].ID, VersionID: f.media.Versions[0].ID,
		Indexer: "TR4KER", Decision: decision, Weighed: target,
		Release: core.Release{
			IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, Seeders: seeders,
			DownloadURL: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef0123456" + id,
		},
	}
}

func TestAGrabKeepsWhyItsReleaseWasTaken(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newGrabFixture(t)

	failed := f.grab(t, "The.Matrix.1999.VOF.1080p-BYOR", "aaaa", core.GrabFailed)
	profile := core.QualityProfile{
		Name: "4K & HD", Qualities: []core.Quality{core.QualityBluray1080p, core.QualityWebDL1080p, core.QualityWebDL720p},
		Cutoff: core.QualityBluray1080p, UpgradesAllowed: true, MinFormatScoreGain: 10,
	}
	held := core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, FormatScore: 80}
	target := core.Target{Profile: profile, Held: &held}
	// Its indexer adds 40 to what it scores as a file (ADR 0060).
	best := core.Decision{
		Accepted: true, Upgrade: true, Quality: core.QualityWebDL1080p, QualityRank: 2, QualityCount: 3, FormatScore: 690, FileFormatScore: 650,
	}
	next := best
	next.FormatScore, next.FileFormatScore = 600, 600
	blocked := core.Decision{Quality: core.QualityWebDL1080p, Rejections: []core.Rejection{{Reason: core.RejectBlocklisted}}}
	f.finder.search = app.ReleaseSearch{Releases: []app.FoundRelease{
		f.found("1", "The.Matrix.1999.FRENCH.1080p-BYOR", 38, best, target),
		f.found("2", "The.Matrix.1999.FRENCH.1080p-FiFi", 40, next, target),
		f.found("3", failed.ReleaseName, 12, blocked, target),
	}}

	if err := f.grabs.RetryJob(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	page, err := f.grabs.List(ctx, app.GrabQuery{ActiveOnly: true})
	if err != nil || len(page.Items) != 1 || page.Items[0].Choice == nil {
		t.Fatalf("queue = %+v, %v; want the grab with its choice", page.Items, err)
	}
	choice := *page.Items[0].Choice
	want := core.Choice{
		Trigger:  core.TriggerRetry,
		RetryOf:  &core.GrabRef{ID: failed.ID, ReleaseName: failed.ReleaseName},
		Decision: best,
		Profile: core.ProfileTerms{
			Name: "4K & HD", Cutoff: core.QualityBluray1080p, UpgradesAllowed: true, MinFormatScoreGain: 10,
		},
		Held:     &held,
		Gains:    []core.UpgradeGain{core.GainQuality, core.GainFormatScore},
		Weighed:  3,
		Accepted: 2,
		Others: []core.Alternative{
			{ReleaseName: "The.Matrix.1999.FRENCH.1080p-FiFi", Indexer: "TR4KER", Seeders: 40, Decision: next, Behind: core.RankedByFormatScore},
			{ReleaseName: failed.ReleaseName, Indexer: "TR4KER", Seeders: 12, Decision: blocked},
		},
	}
	if !reflect.DeepEqual(choice, want) {
		t.Errorf("Choice = %+v\nwant %+v", choice, want)
	}

	// The history tells it too.
	events, err := f.db.Events(ctx, f.media.ID, 0, 10)
	if err != nil || len(events) != 1 || events[0].Kind != core.EventGrabbed || !reflect.DeepEqual(events[0].Choice, &want) {
		t.Errorf("Events() = %+v, %v; want the grab with its choice", events, err)
	}
}

func TestGivingUpCanSpareTheBlocklistAndTheSearch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newGrabFixture(t)

	downloading := f.grab(t, "The.Matrix.1999.1080p", "aaaa", core.GrabDownloading)
	if _, err := f.grabs.GiveUp(ctx, downloading.ID, app.GiveUpOptions{}); err != nil {
		t.Fatal(err)
	}
	if blocked, err := f.db.BlockedReleases(ctx, f.media.ID, 0, 10); err != nil || len(blocked) != 0 {
		t.Errorf("blocklist = %+v, %v; want nothing", blocked, err)
	}
	if job, err := f.db.NextDueJob(ctx, f.now.at); err == nil {
		t.Errorf("queued job = %+v, want none", job)
	}
	events, err := f.db.Events(ctx, f.media.ID, 0, 10)
	if err != nil || len(events) != 1 || events[0].Failure == nil || *events[0].Failure != (core.FailureOutcome{}) {
		t.Errorf("Events() = %+v, %v; want the failure, neither blocked nor searched again", events, err)
	}
}

func TestABatchActsOnEachGrabOnItsOwn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newGrabFixture(t)

	downloading := f.grab(t, "The.Matrix.1999.1080p", "aaaa", core.GrabDownloading)
	stalled := f.grab(t, "The.Matrix.1999.720p", "bbbb", core.GrabStalled)
	imported := f.grab(t, "The.Matrix.1999.2160p", "cccc", core.GrabImported)
	importFailed := f.grab(t, "The.Matrix.1999.REMUX", "dddd", core.GrabImportFailed)

	// Giving up: the two under way, both blocked and searched again; the
	// ended one and an unknown one are said so.
	outcomes, err := f.grabs.Act(ctx, app.GrabAction{
		Kind: app.GrabActionFail, IDs: []int64{downloading.ID, stalled.ID, imported.ID, 4242, downloading.ID},
		GiveUp: app.GiveUpOptions{Blocklist: true, SearchAgain: true},
	})
	if err != nil || len(outcomes) != 4 {
		t.Fatalf("Act(fail) = %+v, %v; want one outcome per grab", outcomes, err)
	}
	for i, want := range []error{nil, nil, core.ErrGrabNotActive, core.ErrGrabNotFound} {
		if !errors.Is(outcomes[i].Err, want) || (want == nil) != (outcomes[i].Err == nil) {
			t.Errorf("outcome %d = %v, want %v", i, outcomes[i].Err, want)
		}
	}
	if blocked, err := f.db.BlockedReleases(ctx, f.media.ID, 0, 10); err != nil || len(blocked) != 2 {
		t.Errorf("blocklist = %+v, %v; want both releases given up on", blocked, err)
	}

	// Their releases taken off the blocklist again.
	outcomes, err = f.grabs.Act(ctx, app.GrabAction{Kind: app.GrabActionUnblock, IDs: []int64{downloading.ID, stalled.ID, imported.ID}})
	if err != nil || outcomes[0].Err != nil || outcomes[1].Err != nil || !errors.Is(outcomes[2].Err, core.ErrBlockedReleaseNotFound) {
		t.Errorf("Act(unblock) = %+v, %v; want the two blocked, the third not blocked", outcomes, err)
	}
	if blocked, err := f.db.BlockedReleases(ctx, f.media.ID, 0, 10); err != nil || len(blocked) != 0 {
		t.Errorf("blocklist after unblocking = %+v, %v; want nothing", blocked, err)
	}

	// The import of a failed import is queued; an imported grab has none.
	outcomes, err = f.grabs.Act(ctx, app.GrabAction{Kind: app.GrabActionImport, IDs: []int64{importFailed.ID, imported.ID}})
	if err != nil || outcomes[0].Err != nil || !errors.Is(outcomes[1].Err, core.ErrGrabNotImportable) {
		t.Errorf("Act(import) = %+v, %v; want the failed import queued alone", outcomes, err)
	}
	// Relaunched, it is a downloaded grab that waits for its import again (ADR 0057).
	if relaunched, err := f.db.Grab(ctx, importFailed.ID); err != nil || relaunched.Status != core.GrabCompleted || relaunched.ImportFailure != "" {
		t.Errorf("relaunched grab = %+v, %v; want it completed, its failure gone", relaunched, err)
	}

	// Forgetting removes the grabs, the events stay.
	outcomes, err = f.grabs.Act(ctx, app.GrabAction{Kind: app.GrabActionForget, IDs: []int64{downloading.ID, imported.ID}})
	if err != nil || outcomes[0].Err != nil || outcomes[1].Err != nil {
		t.Fatalf("Act(forget) = %+v, %v", outcomes, err)
	}
	if _, err := f.db.Grab(ctx, imported.ID); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("Grab(forgotten) error = %v, want not found", err)
	}
	if events, err := f.db.Events(ctx, f.media.ID, 0, 10); err != nil || len(events) == 0 {
		t.Errorf("Events() = %+v, %v; want the failures kept", events, err)
	}

	// A batch is bounded, and its action known.
	if _, err := f.grabs.Act(ctx, app.GrabAction{Kind: app.GrabActionForget}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Act(no grab) error = %v, want %v", err, core.ErrInvalid)
	}
	if _, err := f.grabs.Act(ctx, app.GrabAction{Kind: "explode", IDs: []int64{1}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Act(unknown) error = %v, want %v", err, core.ErrInvalid)
	}
}

func TestAGrabBeingImportedIsNotForgotten(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newGrabFixture(t)

	completed := f.grab(t, "The.Matrix.1999.1080p", "aaaa", core.GrabCompleted)
	if err := f.db.SaveImportProgress(ctx, completed.ID, core.ImportProgress{Files: 1, Bytes: 10}); err != nil {
		t.Fatal(err)
	}
	if err := f.grabs.Forget(ctx, completed.ID); !errors.Is(err, core.ErrGrabImporting) {
		t.Errorf("Forget() error = %v, want %v", err, core.ErrGrabImporting)
	}
}
