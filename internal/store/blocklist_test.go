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

func TestBlockedReleasesRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateMedia(ctx, movie(t, 604, "The Matrix Reloaded"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	block := func(mediaID int64, name, reason string) {
		t.Helper()

		err := s.BlockRelease(ctx, core.BlockedRelease{
			MediaID: mediaID, ReleaseName: name, Indexer: "Tracker", DownloadID: "abcd", InfoHash: "abcd", GUID: "guid-" + name, Reason: reason, BlockedAt: at,
		})
		if err != nil {
			t.Fatalf("BlockRelease(%s) error = %v", name, err)
		}
	}
	block(film.ID, "The.Matrix.1999.1080p-BAD", "error")
	block(film.ID, "The.Matrix.1999.720p-BAD", "stalled")
	block(other.ID, "The.Matrix.Reloaded.2003-BAD", "error")
	// Blocked once: the first reason stays.
	block(film.ID, "the.matrix.1999.1080p-bad", "another reason")

	identities, err := s.BlockedIdentities(ctx, film.ID)
	wantIdentities := []core.BlockedRelease{
		{MediaID: film.ID, ReleaseName: "The.Matrix.1999.1080p-BAD", Indexer: "Tracker", InfoHash: "abcd", GUID: "guid-The.Matrix.1999.1080p-BAD"},
		{MediaID: film.ID, ReleaseName: "The.Matrix.1999.720p-BAD", Indexer: "Tracker", InfoHash: "abcd", GUID: "guid-The.Matrix.1999.720p-BAD"},
	}
	if err != nil || !reflect.DeepEqual(identities, wantIdentities) {
		t.Errorf("BlockedIdentities(film) = %+v, %v; want its two releases with what identifies them", identities, err)
	}

	all, err := s.BlockedReleases(ctx, 0, 0, 10)
	if err != nil || len(all) != 3 {
		t.Fatalf("BlockedReleases() = %+v, %v; want three, latest first", all, err)
	}
	want := core.BlockedRelease{
		ID: all[2].ID, MediaID: film.ID, MediaTitle: "The Matrix", ReleaseName: "The.Matrix.1999.1080p-BAD",
		Indexer: "Tracker", DownloadID: "abcd", InfoHash: "abcd", GUID: "guid-The.Matrix.1999.1080p-BAD", Reason: "error", BlockedAt: at,
	}
	if all[0].MediaTitle != "The Matrix Reloaded" || all[2] != want {
		t.Errorf("BlockedReleases() = %+v\nwant the latest first, and last %+v", all, want)
	}
	if ofFilm, err := s.BlockedReleases(ctx, film.ID, all[1].ID, 10); err != nil || len(ofFilm) != 1 || ofFilm[0] != want {
		t.Errorf("BlockedReleases(film, before the second) = %+v, %v; want the first one", ofFilm, err)
	}

	if err := s.UnblockRelease(ctx, want.ID); err != nil {
		t.Fatalf("UnblockRelease() error = %v", err)
	}
	if err := s.UnblockRelease(ctx, want.ID); !errors.Is(err, core.ErrBlockedReleaseNotFound) {
		t.Errorf("UnblockRelease(again) error = %v, want %v", err, core.ErrBlockedReleaseNotFound)
	}
	if err := s.BlockRelease(ctx, core.BlockedRelease{MediaID: 4242, ReleaseName: "x", BlockedAt: at}); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("BlockRelease(unknown media) error = %v, want %v", err, core.ErrMediaNotFound)
	}

	// A grab is read back whole; an unknown one is said so.
	made, err := s.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, VersionID: film.Versions[0].ID, Indexer: "Tracker", DownloadClient: "qBit", ReleaseName: "The.Matrix.1999.1080p-GOOD",
		Protocol: core.DownloadTorrent, DownloadID: "ffff", Status: core.GrabSent, GrabbedAt: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	made.MediaTitle = "The Matrix"
	if got, err := s.Grab(ctx, made.ID); err != nil || got != made {
		t.Errorf("Grab() = %+v, %v; want %+v", got, err, made)
	}
	if _, err := s.Grab(ctx, 4242); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("Grab(unknown) error = %v, want %v", err, core.ErrGrabNotFound)
	}
}
