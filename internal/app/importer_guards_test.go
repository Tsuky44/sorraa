package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// volumes is a DiskSpace with the room and the layout the test gives it.
type volumes struct {
	free int64
	same bool
}

func (v volumes) Free(string) (int64, error)           { return v.free, nil }
func (v volumes) SameVolume(_, _ string) (bool, error) { return v.same, nil }

// seeding is a SeedSource that always gives the same state.
type seeding struct {
	state core.SeedState
	known bool
	err   error
}

func (s seeding) SeedState(context.Context, core.Grab) (core.SeedState, bool, error) {
	return s.state, s.known, s.err
}

func (f importFixture) guard(space volumes, seed app.SeedSource) {
	guard := app.NewSpaceGuard(space, f.db, f.db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	f.importer.WithGuards(guard, seed)
}

func (f importFixture) mode(t *testing.T, mode core.ImportMode, seed core.SeedRules, minFreeGB int) {
	t.Helper()

	settings, err := f.importer.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Mode, settings.Seed, settings.MinFreeGB = mode, seed, minFreeGB
	if _, err := f.importer.SetSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
}

const matrixRelease = "The.Matrix.1999.1080p.BluRay.x264-GRP"

func (f importFixture) matrixGrab(t *testing.T) core.Grab {
	t.Helper()

	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	f.download(t, matrixRelease+"/the.matrixRelease.1999.1080p.bluray.x264-grp.mkv", 5000)

	return f.completed(t, film, film.Units[0].ID, matrixRelease, "/remote/"+matrixRelease)
}

func TestImportRefusesACopyThereIsNoRoomFor(t *testing.T) {
	t.Parallel()
	f := newImporter(t)
	f.guard(volumes{free: 4000}, nil)
	f.mode(t, core.ImportCopy, core.SeedRules{}, 0)
	grab := f.matrixGrab(t)

	result, err := f.importer.Import(context.Background(), grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if result.Grab.Status != core.GrabImportFailed || !strings.Contains(result.Grab.Message, "not enough room") || len(result.Imported) != 0 ||
		result.Grab.ImportFailure != core.ImportNoRoom {
		t.Errorf("Import() = %+v; want the grab import_failed for want of room, nothing imported", result)
	}
	if f.inLibrary("The Matrix (1999) Bluray-1080p.mkv") {
		t.Error("a file was written though there was no room")
	}

	// Once there is room, importing again goes through.
	f.guard(volumes{free: 6000}, nil)
	grab.Status = core.GrabCompleted
	if err := f.db.UpdateGrabState(context.Background(), grab); err != nil {
		t.Fatal(err)
	}
	if result, err = f.importer.Import(context.Background(), grab.ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Errorf("Import() with room = %+v, %v; want imported", result, err)
	}
}

func TestImportKeepsTheRoomItWasToldToKeepFree(t *testing.T) {
	t.Parallel()
	f := newImporter(t)
	// 5000 bytes needed, 1 GiB to keep, a little over that free.
	f.guard(volumes{free: 1<<30 + 4000}, nil)
	f.mode(t, core.ImportCopy, core.SeedRules{}, 1)
	grab := f.matrixGrab(t)

	result, err := f.importer.Import(context.Background(), grab.ID)
	if err != nil || result.Grab.Status != core.GrabImportFailed {
		t.Errorf("Import() = %+v, %v; want refused: it would leave less than 1 GiB free", result.Grab, err)
	}
}

func TestImportByHardLinkWithinAVolumeNeedsNoRoom(t *testing.T) {
	t.Parallel()
	f := newImporter(t)
	f.guard(volumes{free: 0, same: true}, nil)
	f.mode(t, core.ImportHardlink, core.SeedRules{}, 0)
	grab := f.matrixGrab(t)

	result, err := f.importer.Import(context.Background(), grab.ID)
	if err != nil || result.Grab.Status != core.GrabImported {
		t.Errorf("Import() = %+v, %v; want a link made on a full volume", result.Grab, err)
	}
}

func TestMoveWaitsForATorrentToSeed(t *testing.T) {
	t.Parallel()
	source := func(f importFixture) string {
		return filepath.Join(f.downloads, matrixRelease, "the.matrixRelease.1999.1080p.bluray.x264-grp.mkv")
	}

	tests := []struct {
		name      string
		seed      seeding
		wantMoved bool
	}{
		{"seeded enough", seeding{state: core.SeedState{Ratio: 2.5}, known: true}, true},
		{"seeded long enough", seeding{state: core.SeedState{Time: 100 * time.Hour}, known: true}, true},
		{"not seeded yet", seeding{state: core.SeedState{Ratio: 0.4, Time: time.Hour}, known: true}, false},
		{"the client does not say", seeding{err: errors.New("unreachable")}, false},
		{"the client no longer has it", seeding{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newImporter(t)
			f.guard(volumes{free: 1 << 40, same: true}, tt.seed)
			f.mode(t, core.ImportMove, core.SeedRules{MinRatio: 2, MinTime: 48 * time.Hour}, 0)
			grab := f.matrixGrab(t)

			result, err := f.importer.Import(context.Background(), grab.ID)
			if err != nil || result.Grab.Status != core.GrabImported {
				t.Fatalf("Import() = %+v, %v", result.Grab, err)
			}
			_, statErr := os.Stat(source(f))
			if moved := statErr != nil; moved != tt.wantMoved || result.Seeding == tt.wantMoved {
				t.Errorf("source moved %v, Seeding %v; want moved %v", moved, result.Seeding, tt.wantMoved)
			}
			if !f.inLibrary("The Matrix (1999) Bluray-1080p.mkv") {
				t.Error("the library does not hold the film")
			}
		})
	}
}

func TestMoveWithoutSeedRulesMovesAsBefore(t *testing.T) {
	t.Parallel()
	f := newImporter(t)
	f.guard(volumes{free: 1 << 40, same: true}, seeding{state: core.SeedState{}, known: true})
	f.mode(t, core.ImportMove, core.SeedRules{}, 0)
	grab := f.matrixGrab(t)

	result, err := f.importer.Import(context.Background(), grab.ID)
	if err != nil || result.Seeding {
		t.Fatalf("Import() = %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(f.downloads, matrixRelease, "the.matrixRelease.1999.1080p.bluray.x264-grp.mkv")); err == nil {
		t.Error("the file stayed in the download though no rule asks it to seed")
	}
}

func TestSeedAndSpaceSettingsRoundTrip(t *testing.T) {
	t.Parallel()
	f := newImporter(t)

	f.mode(t, core.ImportMove, core.SeedRules{MinRatio: 1.5, MinTime: 72 * time.Hour}, 20)
	got, err := f.importer.Settings(context.Background())
	if err != nil || got.Seed.MinRatio != 1.5 || got.Seed.MinTime != 72*time.Hour || got.MinFreeGB != 20 {
		t.Errorf("Settings() = %+v, %v", got, err)
	}
	got.Seed.MinRatio = -1
	if _, err := f.importer.SetSettings(context.Background(), got); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetSettings(negative ratio) error = %v, want ErrInvalid", err)
	}
}

func TestGrabRefusesAReleaseTheRootFolderHasNoRoomFor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"})
	const hash = "0123456789abcdef0123456789abcdef01234567"
	release := app.FoundRelease{
		ID: "big", MediaID: film.ID, MediaKind: core.MediaKindMovie, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, Indexer: "Tracker",
		Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "The.Matrix.1999.2160p-BIG", Size: 60 << 30, DownloadURL: "magnet:?xt=urn:btih:" + hash},
		Decision: core.Decision{Accepted: true},
	}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit"}}}
	finder := &fakeFinder{recent: []app.FoundRelease{release}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	grabs := app.NewGrabs(finder, magnets{}, clients, f.db, f.db, storedLibrary{f.db}, func() time.Time { return f.now }, logger)

	// With a guard and no room, the release is not taken and the client is
	// not handed it.
	grabs.WithSpaceGuard(app.NewSpaceGuard(volumes{free: 50 << 30}, f.db, f.db, logger))
	taken, err := grabs.SyncFeeds(ctx)
	if err != nil || len(taken) != 0 || len(clients.sent) != 0 {
		t.Fatalf("SyncFeeds() = %+v, %v with %d sent; want nothing taken for want of room", taken, err, len(clients.sent))
	}

	grabs.WithSpaceGuard(app.NewSpaceGuard(volumes{free: 70 << 30}, f.db, f.db, logger))
	taken, err = grabs.SyncFeeds(ctx)
	if err != nil || len(taken) != 1 || len(clients.sent) != 1 {
		t.Errorf("SyncFeeds() with room = %+v, %v with %d sent; want the release taken", taken, err, len(clients.sent))
	}
}
