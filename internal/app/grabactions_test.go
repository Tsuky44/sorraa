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
		MediaID: f.media.ID, UnitID: f.media.Units[0].ID, VersionID: f.media.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA",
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
		Indexer: "BRAVO", Decision: decision, Weighed: target,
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
			{ReleaseName: "The.Matrix.1999.FRENCH.1080p-FiFi", Indexer: "BRAVO", Seeders: 40, Decision: next, Behind: core.RankedByFormatScore},
			{ReleaseName: failed.ReleaseName, Indexer: "BRAVO", Seeders: 12, Decision: blocked},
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

	// One that brought nothing better can be asked for again as well (ADR 0084).
	unneeded := f.grab(t, "The.Matrix.1999.WEB", "eeee", core.GrabUnneeded)
	if err := f.grabs.QueueImport(ctx, unneeded.ID); err != nil {
		t.Errorf("QueueImport(unneeded) error = %v", err)
	}
	if relaunched, err := f.db.Grab(ctx, unneeded.ID); err != nil || relaunched.Status != core.GrabCompleted {
		t.Errorf("relaunched grab = %+v, %v; want it completed", relaunched, err)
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

// A grab that failed or went missing is followed again when its client
// still lists its download (ADR 0061).
func TestAGrabNoLongerFollowedIsFollowedAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newGrabFixture(t)
	follow := func(ids ...int64) []app.GrabActionOutcome {
		t.Helper()

		outcomes, err := f.grabs.Act(ctx, app.GrabAction{Kind: app.GrabActionFollow, IDs: ids})
		if err != nil || len(outcomes) != len(ids) {
			t.Fatalf("Act(follow) = %+v, %v; want one outcome per grab", outcomes, err)
		}

		return outcomes
	}
	stored := func(id int64) core.Grab {
		t.Helper()

		grab, err := f.db.Grab(ctx, id)
		if err != nil {
			t.Fatal(err)
		}

		return grab
	}

	// Stopped by its client on a full disk and taken for a failed release.
	stopped := f.grab(t, "The.Matrix.1999.1080p", "aaaa", core.GrabDownloading)
	if _, err := f.grabs.GiveUp(ctx, stopped.ID, app.GiveUpOptions{Blocklist: true}); err != nil {
		t.Fatal(err)
	}
	gone := f.grab(t, "The.Matrix.1999.720p", "bbbb", core.GrabMissing)
	dead := f.grab(t, "The.Matrix.1999.480p", "cccc", core.GrabFailed)
	imported := f.grab(t, "The.Matrix.1999.2160p", "dddd", core.GrabImported)
	complete := f.grab(t, "The.Matrix.1999.REMUX", "eeee", core.GrabFailed)
	f.clients.states = map[string]core.DownloadState{
		"aaaa": {ID: "aaaa", Status: core.GrabDownloading, Progress: 0.4, Left: 600},
		"cccc": {ID: "cccc", Status: core.GrabFailed, Message: "files missing"},
		"eeee": {ID: "eeee", Status: core.GrabCompleted, Progress: 1, Path: "/remote/The.Matrix.1999.REMUX"},
	}

	// The one its client still downloads is followed again, its release off
	// the blocklist; the others say why they are not.
	outcomes := follow(stopped.ID, gone.ID, dead.ID, imported.ID, 4242)
	for i, want := range []error{nil, core.ErrDownloadNotListed, core.ErrGrabNotFollowable, core.ErrGrabNotFollowable, core.ErrGrabNotFound} {
		if !errors.Is(outcomes[i].Err, want) || (want == nil) != (outcomes[i].Err == nil) {
			t.Errorf("outcome %d = %v, want %v", i, outcomes[i].Err, want)
		}
	}
	if grab := stored(stopped.ID); grab.Status != core.GrabDownloading || grab.Progress != 0.4 || grab.Message != "" || !grab.UpdatedAt.Equal(f.now.at) {
		t.Errorf("the grab followed again = %+v; want it downloading as its client says", grab)
	}
	if blocked, err := f.db.BlockedReleases(ctx, f.media.ID, 0, 10); err != nil || len(blocked) != 0 {
		t.Errorf("blocklist = %+v, %v; want its release off it", blocked, err)
	}
	if grab := stored(gone.ID); grab.Status != core.GrabMissing {
		t.Errorf("the grab its client no longer lists = %+v; want it left missing", grab)
	}
	if grab := stored(dead.ID); grab.Status != core.GrabFailed {
		t.Errorf("the grab its client reports failed = %+v; want it left failed", grab)
	}

	// Not while another grab is under way for the same film.
	if outcomes := follow(complete.ID); !errors.Is(outcomes[0].Err, core.ErrGrabUnderWay) {
		t.Errorf("following a second grab of the film = %v, want %v", outcomes[0].Err, core.ErrGrabUnderWay)
	}
	if job, err := f.db.NextDueJob(ctx, f.now.at); !errors.Is(err, store.ErrNoJob) {
		t.Errorf("queued job = %+v, %v; want none", job, err)
	}

	// Alone again and complete in its client: its import is queued.
	if err := f.grabs.Forget(ctx, stopped.ID); err != nil {
		t.Fatal(err)
	}
	if outcomes := follow(complete.ID); outcomes[0].Err != nil {
		t.Fatalf("following the complete download = %v", outcomes[0].Err)
	}
	if grab := stored(complete.ID); grab.Status != core.GrabCompleted || grab.DownloadPath != "/remote/The.Matrix.1999.REMUX" {
		t.Errorf("the complete download = %+v; want it completed, where its client says", grab)
	}
	if job, err := f.db.NextDueJob(ctx, f.now.at); err != nil || job.Kind != app.JobImportGrab || job.Key != strconv.FormatInt(complete.ID, 10) {
		t.Errorf("queued job = %+v, %v; want the import of the grab", job, err)
	}

	// A client that does not answer changes nothing.
	f.clients.down = true
	if outcomes := follow(gone.ID); !errors.Is(outcomes[0].Err, core.ErrDownloadClientUnreachable) {
		t.Errorf("following with the client down = %v, want %v", outcomes[0].Err, core.ErrDownloadClientUnreachable)
	}
}

// Two grabs are for the same thing when their releases hold an episode in
// common, whatever unit each was taken for (ADR 0063).
func TestAGrabIsNotFollowedAgainOverAnotherThatHoldsTheSame(t *testing.T) {
	t.Parallel()
	aired := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	episodes := func(count int) []core.EpisodeMetadata {
		out := make([]core.EpisodeMetadata, 0, count)
		for number := 1; number <= count; number++ {
			out = append(out, core.EpisodeMetadata{Number: number, Title: "Episode", ReleaseDate: aired})
		}

		return out
	}
	meta := core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1, Title: "Show", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{{Number: 1, Episodes: episodes(3)}, {Number: 2, Episodes: episodes(1)}},
	}

	const none = -1
	tests := []struct {
		name            string
		season, episode int
		release         string
		oSeason, oEp    int
		other           string
		status          core.GrabStatus
		want            error
	}{
		{"a season over one of its episodes", 1, 0, "Show.S01.1080p.WEB-A", 1, 2, "Show.S01E02.1080p.WEB-B", core.GrabStalled, core.ErrGrabUnderWay},
		{"an episode over its season", 1, 2, "Show.S01E02.1080p.WEB-A", 1, 0, "Show.S01.1080p.WEB-B", core.GrabQueued, core.ErrGrabUnderWay},
		{"an episode over its season that waits for its import", 1, 2, "Show.S01E02.1080p.WEB-A", 1, 0, "Show.S01.1080p.WEB-B", core.GrabCompleted, core.ErrGrabUnderWay},
		{"an episode over the second one of a double", 1, 2, "Show.S01E02.1080p.WEB-A", 1, 1, "Show.S01E01E02.1080p.WEB-B", core.GrabDownloading, core.ErrGrabUnderWay},
		{"an episode over the whole series", 1, 2, "Show.S01E02.1080p.WEB-A", none, 0, "Show.COMPLETE.1080p.WEB-B", core.GrabDownloading, core.ErrGrabUnderWay},
		{"the whole series over an episode", none, 0, "Show.COMPLETE.1080p.WEB-A", 1, 2, "Show.S01E02.1080p.WEB-B", core.GrabDownloading, core.ErrGrabUnderWay},
		{"a season over another season", 1, 0, "Show.S01.1080p.WEB-A", 2, 0, "Show.S02.1080p.WEB-B", core.GrabDownloading, nil},
		{"an episode over another episode", 1, 1, "Show.S01E01.1080p.WEB-A", 1, 2, "Show.S01E02.1080p.WEB-B", core.GrabDownloading, nil},
		{"a season over one of its episodes that ended", 1, 0, "Show.S01.1080p.WEB-A", 1, 2, "Show.S01E02.1080p.WEB-B", core.GrabImported, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newGrabFixture(t)
			show, err := f.db.CreateMedia(ctx, mustMedia(t, meta, f.now.at))
			if err != nil {
				t.Fatal(err)
			}
			unit := func(season, episode int) int64 {
				for _, u := range show.Units {
					if u.SeasonNumber == season && u.EpisodeNumber == episode && (episode == 0) == (u.Kind == core.UnitKindSeason) {
						return u.ID
					}
				}

				return 0
			}
			take := func(unitID int64, name, hash string, status core.GrabStatus) core.Grab {
				t.Helper()
				made, err := f.db.CreateGrab(ctx, core.Grab{
					MediaID: show.ID, UnitID: unitID, VersionID: show.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA", DownloadClientID: 1,
					DownloadClient: "qBit", ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: hash, Status: status, GrabbedAt: f.now.at,
				})
				if err != nil {
					t.Fatal(err)
				}

				return made
			}
			failed := take(unit(tt.season, tt.episode), tt.release, "aaaa", core.GrabFailed)
			take(unit(tt.oSeason, tt.oEp), tt.other, "bbbb", tt.status)
			f.clients.states = map[string]core.DownloadState{"aaaa": {ID: "aaaa", Status: core.GrabDownloading, Progress: 0.5}}

			_, err = f.grabs.Follow(ctx, failed.ID)
			if !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
				t.Errorf("Follow() error = %v, want %v", err, tt.want)
			}
			want := core.GrabFailed
			if tt.want == nil {
				want = core.GrabDownloading
			}
			if grab, err := f.db.Grab(ctx, failed.ID); err != nil || grab.Status != want {
				t.Errorf("the grab is %s, %v; want %s", grab.Status, err, want)
			}
		})
	}
}
