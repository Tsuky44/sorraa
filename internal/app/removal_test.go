package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// fakeRemover records the files deleted and those sent to the trash.
type fakeRemover struct{ deleted, trashed []string }

func (f *fakeRemover) Trash(_ context.Context, root, relative string) (string, error) {
	f.trashed = append(f.trashed, root+"|"+relative)

	return ".trash/" + relative, nil
}

func (f *fakeRemover) Delete(_ context.Context, root, relative string) error {
	f.deleted = append(f.deleted, root+"|"+relative)

	return nil
}

func askForShow(t *testing.T, f requestsFixture, requester string, seasons ...int) app.RequestView {
	t.Helper()

	view, _, err := f.requests.Create(context.Background(), app.NewRequest{
		Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: seasons, RequesterName: requester, RequesterRef: requester,
	})
	if err != nil {
		t.Fatal(err)
	}

	return view
}

func TestWithdrawingASeasonKeepsTheRestOfTheRequest(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	view := askForShow(t, f, "Ana", 1, 2)

	if err := f.requests.Withdraw(ctx, view.ID, app.Withdrawal{Seasons: []int{2}, StopSearching: true}); err != nil {
		t.Fatalf("Withdraw() error = %v", err)
	}

	got, err := f.requests.Request(ctx, view.ID)
	if err != nil || !slices.Equal(got.Seasons, []int{1}) {
		t.Fatalf("Request() = %+v, %v, want the request left with season 1", got.Seasons, err)
	}
	if units := f.units(ctx, t, view.MediaID); !units["s1"] || !units["s1e1"] || units["s2"] || units["s2e1"] {
		t.Errorf("monitored = %v, want season 1 followed and season 2 no longer searched for", units)
	}
}

func TestWithdrawingTheLastSeasonRemovesTheRequest(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	view := askForShow(t, f, "Ana", 1)

	if err := f.requests.Withdraw(ctx, view.ID, app.Withdrawal{Seasons: []int{1}}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.requests.Request(ctx, view.ID); !errors.Is(err, core.ErrRequestNotFound) {
		t.Errorf("Request() error = %v, want the request gone with its last season", err)
	}
	if units := f.units(ctx, t, view.MediaID); !units["s1"] {
		t.Errorf("monitored = %v, want the search left alone without stopSearching", units)
	}
}

func TestWithdrawingDoesNotStopWhatAnotherRequestAsksFor(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	ana := askForShow(t, f, "Ana", 1, 2)
	askForShow(t, f, "Bob", 2)

	if err := f.requests.Withdraw(ctx, ana.ID, app.Withdrawal{StopSearching: true}); err != nil {
		t.Fatal(err)
	}

	if units := f.units(ctx, t, ana.MediaID); units["s1"] || !units["s2"] {
		t.Errorf("monitored = %v, want season 1 dropped and season 2 kept for Bob", units)
	}
}

func TestWithdrawingAFilmStopsTheSearchForIt(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}

	if err := f.requests.Withdraw(ctx, view.ID, app.Withdrawal{StopSearching: true}); err != nil {
		t.Fatal(err)
	}

	if units := f.units(ctx, t, view.MediaID); units["movie"] {
		t.Errorf("monitored = %v, want the film no longer searched for", units)
	}
}

func TestWithdrawingASeasonTheRequestLacksIsInvalid(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	view := askForShow(t, f, "Ana", 1)

	err := f.requests.Withdraw(context.Background(), view.ID, app.Withdrawal{Seasons: []int{2}})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Withdraw() error = %v, want ErrInvalid", err)
	}
}

// heldShow asks for both seasons and gives each season a file.
func heldShow(t *testing.T, f requestsFixture) (app.RequestView, core.Media) {
	t.Helper()
	ctx := context.Background()

	view := askForShow(t, f, "Ana", 1, 2)
	root, err := f.db.CreateRootFolder(ctx, core.RootFolder{Path: "/library/tv"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range media.Units {
		if unit.Kind != core.UnitKindEpisode || unit.SeasonNumber == 0 || unit.EpisodeNumber != 1 {
			continue
		}
		if _, err := f.db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, RootFolderID: root.ID,
			Path: "Breaking Bad/S0" + string(rune('0'+unit.SeasonNumber)) + "E01.mkv", Size: 10, Quality: core.QualityBluray1080p, ImportedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	return view, media
}

func TestRemovingASeasonDeletesItsFilesAndLeavesTheRest(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	view, media := heldShow(t, f)
	remover := &fakeRemover{}
	removal := app.NewLibraryRemoval(f.db, remover).WithEvents(f.db, func() time.Time { return now })

	updated, err := removal.RemoveSeason(ctx, media.ID, 2, true)
	if err != nil {
		t.Fatalf("RemoveSeason() error = %v", err)
	}

	if want := []string{"/library/tv|Breaking Bad/S02E01.mkv"}; !slices.Equal(remover.deleted, want) {
		t.Errorf("deleted = %v, want %v", remover.deleted, want)
	}
	if len(updated.Files) != 1 {
		t.Errorf("files = %d, want the file of season 1 only", len(updated.Files))
	}
	if units := f.units(ctx, t, media.ID); !units["s1"] || units["s2"] {
		t.Errorf("monitored = %v, want season 1 kept and season 2 dropped", units)
	}
	if got, err := f.requests.Request(ctx, view.ID); err != nil || !slices.Equal(got.Seasons, []int{1}) {
		t.Errorf("Request() = %+v, %v, want the request without season 2", got.Seasons, err)
	}
	// The history says the season was taken out, with its files (ADR 0043).
	history, err := f.db.Events(ctx, media.ID, 0, 10)
	if err != nil || len(history) != 1 || history[0].Kind != core.EventDeleted || history[0].Message != core.DeletedWithFiles {
		t.Errorf("history = %+v, %v, want one deleted event, files deleted", history, err)
	}

	if _, err := removal.RemoveSeason(ctx, media.ID, 9, false); !errors.Is(err, core.ErrUnitNotFound) {
		t.Errorf("RemoveSeason() of a missing season error = %v, want ErrUnitNotFound", err)
	}
}

func TestRemovingAFileSendsItToTheTrash(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	_, media := heldShow(t, f)
	remover := &fakeRemover{}
	removal := app.NewLibraryRemoval(f.db, remover).WithEvents(f.db, func() time.Time { return now })
	media, err := f.db.Media(ctx, media.ID)
	if err != nil {
		t.Fatal(err)
	}
	var wrong core.MediaFile
	for _, file := range media.Files {
		if file.Path == "Breaking Bad/S02E01.mkv" {
			wrong = file
		}
	}

	updated, err := removal.RemoveFile(ctx, media.ID, wrong.ID)
	if err != nil {
		t.Fatalf("RemoveFile() error = %v", err)
	}
	// To the trash, not deleted for good: it can come back until the trash is emptied.
	if want := []string{"/library/tv|Breaking Bad/S02E01.mkv"}; !slices.Equal(remover.trashed, want) || len(remover.deleted) != 0 {
		t.Errorf("trashed %v, deleted %v; want the file in the trash only", remover.trashed, remover.deleted)
	}
	if len(updated.Files) != 1 || updated.Files[0].ID == wrong.ID {
		t.Errorf("files = %+v, want the other file only", updated.Files)
	}
	// Its episode is still looked for.
	if units := f.units(ctx, t, media.ID); !units["s2"] || !units["s2e1"] {
		t.Errorf("monitored = %v, want season 2 still looked for", units)
	}
	history, err := f.db.Events(ctx, media.ID, 0, 10)
	if err != nil || len(history) != 1 || history[0].Kind != core.EventDeleted || history[0].UnitID != wrong.UnitID || history[0].Message != wrong.Path {
		t.Errorf("history = %+v, %v; want one deleted event for the episode, naming the file", history, err)
	}

	if _, err := removal.RemoveFile(ctx, media.ID, wrong.ID); !errors.Is(err, core.ErrMediaFileNotFound) {
		t.Errorf("RemoveFile() twice error = %v, want %v", err, core.ErrMediaFileNotFound)
	}
	if _, err := removal.RemoveFile(ctx, 4242, wrong.ID); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("RemoveFile() of an unknown media error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestRemovingAMediaTakesItsRequestsWithIt(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	view, media := heldShow(t, f)
	remover := &fakeRemover{}
	removal := app.NewLibraryRemoval(f.db, remover)

	if err := removal.RemoveMedia(ctx, media.ID, false); err != nil {
		t.Fatalf("RemoveMedia() error = %v", err)
	}

	if len(remover.deleted) != 0 {
		t.Errorf("deleted = %v, want the files left alone without deleteFiles", remover.deleted)
	}
	if _, err := f.db.Media(ctx, media.ID); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("Media() error = %v, want the media gone", err)
	}
	if _, err := f.requests.Request(ctx, view.ID); !errors.Is(err, core.ErrRequestNotFound) {
		t.Errorf("Request() error = %v, want the request gone with its media", err)
	}
	if err := removal.RemoveMedia(ctx, media.ID, false); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("RemoveMedia() twice error = %v, want ErrMediaNotFound", err)
	}
}

func TestRemovingAMediaWithItsFilesDeletesThemForGood(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	_, held := heldShow(t, f)
	files := &fakeRemover{}

	if err := app.NewLibraryRemoval(f.db, files).RemoveMedia(context.Background(), held.ID, true); err != nil {
		t.Fatal(err)
	}

	if len(files.deleted) != 2 {
		t.Errorf("deleted = %v, want both files deleted", files.deleted)
	}
}
