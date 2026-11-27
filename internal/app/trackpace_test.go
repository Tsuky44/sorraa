package app_test

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// logRecords keeps the level and message of every line logged.
type logRecords struct {
	mu    sync.Mutex
	lines []logLine
}

type logLine struct {
	level   slog.Level
	message string
	status  string
}

func (r *logRecords) Enabled(context.Context, slog.Level) bool { return true }

func (r *logRecords) Handle(_ context.Context, record slog.Record) error {
	line := logLine{level: record.Level, message: record.Message}
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Key == "status" {
			line.status = attr.Value.String()
		}

		return true
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)

	return nil
}

func (r *logRecords) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *logRecords) WithGroup(string) slog.Handler      { return r }

// changes returns the "grab changed" lines logged at level, by status.
func (r *logRecords) changes(level slog.Level) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var statuses []string
	for _, line := range r.lines {
		if line.message == "grab changed" && line.level == level {
			statuses = append(statuses, line.status)
		}
	}

	return statuses
}

func TestTrackAsksAboutEachGrabAtThePaceOfItsStatus(t *testing.T) {
	t.Parallel()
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
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	for name, hash := range map[string]string{"Moving": "aaaa", "Stuck": "bbbb"} {
		if _, err := db.CreateGrab(ctx, core.Grab{
			MediaID: media.ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1, DownloadClient: "qBit",
			ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: hash, Status: core.GrabSent, GrabbedAt: noon,
		}); err != nil {
			t.Fatal(err)
		}
	}
	clients := &fakeClients{
		clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit"}},
		states: map[string]core.DownloadState{
			"aaaa": {ID: "aaaa", Status: core.GrabDownloading, Progress: 0.5},
			"bbbb": {ID: "bbbb", Status: core.GrabStalled, Progress: 0.1},
		},
	}
	now := &clock{at: noon.Add(time.Minute)}
	logs := &logRecords{}
	grabs := app.NewGrabs(&fakeFinder{}, nil, clients, db, db, storedLibrary{db}, now.now, slog.New(logs))

	// pass runs a pass d after the last one and returns the info hashes the
	// client was asked about, nil when it was not asked.
	pass := func(d time.Duration) []string {
		t.Helper()

		now.at = now.at.Add(d)
		clients.asked = nil
		if err := grabs.Track(ctx); err != nil {
			t.Fatalf("Track() error = %v", err)
		}
		if len(clients.asked) == 0 {
			return nil
		}
		asked := slices.Clone(clients.asked[0])
		slices.Sort(asked)

		return asked
	}

	// Never heard of: both are asked about.
	if got := pass(0); !slices.Equal(got, []string{"aaaa", "bbbb"}) {
		t.Fatalf("first pass asked %v, want both grabs", got)
	}
	// Within the pace of a download, nothing.
	if got := pass(app.TrackInterval); got != nil {
		t.Errorf("a pass %s later asked %v, want nothing", app.TrackInterval, got)
	}
	// At its pace, the download alone; the stalled one waits longer.
	if got := pass(core.FollowMoving - app.TrackInterval); !slices.Equal(got, []string{"aaaa"}) {
		t.Errorf("a pass %s after the first asked %v, want the download alone", core.FollowMoving, got)
	}
	if got := pass(core.FollowIdle - core.FollowMoving); !slices.Equal(got, []string{"aaaa", "bbbb"}) {
		t.Errorf("a pass %s after the first asked %v, want both again", core.FollowIdle, got)
	}

	// A client that stops answering is asked again after 30 s, then after
	// a minute, longer each time it stays silent.
	clients.down = true
	for i, step := range []struct {
		after time.Duration
		asked bool
	}{
		{after: core.FollowIdle, asked: true},
		{after: 10 * time.Second, asked: false},
		{after: 20 * time.Second, asked: true},
		{after: 50 * time.Second, asked: false},
		{after: 10 * time.Second, asked: true},
		{after: 90 * time.Second, asked: false},
		{after: 30 * time.Second, asked: true},
	} {
		if got := pass(step.after); (got != nil) != step.asked {
			t.Errorf("silent client, step %d (+%s): asked %v, want asked %v", i, step.after, got, step.asked)
		}
	}
	// Once it answers, it is asked at the pace of its grabs again.
	clients.down = false
	if got := pass(4 * time.Minute); got == nil {
		t.Fatal("the client was not asked again after its silence")
	}
	if got := pass(core.FollowMoving); !slices.Equal(got, []string{"aaaa"}) {
		t.Errorf("a pass after the client answered again asked %v, want the download at its pace", got)
	}

	// A download that stalls and moves again says so below the info level;
	// a grab that starts or ends says so at it.
	clients.states["aaaa"] = core.DownloadState{ID: "aaaa", Status: core.GrabStalled, Progress: 0.5}
	pass(core.FollowMoving)
	clients.states["aaaa"] = core.DownloadState{ID: "aaaa", Status: core.GrabDownloading, Progress: 0.6}
	pass(core.FollowIdle)
	if got := slices.Sorted(slices.Values(logs.changes(slog.LevelInfo))); !slices.Equal(got, []string{"downloading", "stalled"}) {
		t.Errorf("info lines of changes = %v, want the two grabs leaving sent", got)
	}
	if got := logs.changes(slog.LevelDebug); !slices.Equal(got, []string{"stalled", "downloading"}) {
		t.Errorf("debug lines of changes = %v, want the download stalling and moving again", got)
	}
}
