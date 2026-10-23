package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func newMetadataConfig(t *testing.T) (*app.MetadataConfig, *store.Store, *fakeQueue) {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	queue := &fakeQueue{}

	return app.NewMetadataConfig(db, db, queue, func() time.Time { return now }), db, queue
}

func TestTheMetadataLanguageIsEnglishUntilChosen(t *testing.T) {
	t.Parallel()
	config, _, _ := newMetadataConfig(t)
	ctx := context.Background()

	if language, err := config.Language(ctx); err != nil || language != "en-US" {
		t.Fatalf("Language() = %q, %v; want en-US", language, err)
	}
	saved, err := config.SetSettings(ctx, app.MetadataSettings{Language: "fr-FR"})
	if err != nil || saved.Language != "fr-FR" {
		t.Fatalf("SetSettings() = %v, %v; want fr-FR", saved, err)
	}
	if language, _ := config.Language(ctx); language != "fr-FR" {
		t.Errorf("Language() after the change = %q, want fr-FR", language)
	}
}

func TestOnlyALanguageCodeIsAccepted(t *testing.T) {
	t.Parallel()
	config, _, queue := newMetadataConfig(t)

	for _, language := range []string{"", "french", "fr_FR", "FR-fr", "fr-FR-x"} {
		if _, err := config.SetSettings(context.Background(), app.MetadataSettings{Language: language}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("SetSettings(%q) error = %v, want core.ErrInvalid", language, err)
		}
	}
	if len(queue.jobs) != 0 {
		t.Errorf("a refused language queued %d jobs", len(queue.jobs))
	}
}

func TestChangingTheLanguageQueuesARefreshOfEveryMedia(t *testing.T) {
	t.Parallel()
	config, db, queue := newMetadataConfig(t)
	ctx := context.Background()
	for id, title := range map[int64]string{603: "The Matrix", 1396: "Breaking Bad"} {
		kind := core.MediaKindMovie
		if id == 1396 {
			kind = core.MediaKindSeries
		}
		media, err := core.NewMedia(core.TitleMetadata{Kind: kind, TMDBID: id, Title: title}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.CreateMedia(ctx, media); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := config.SetSettings(ctx, app.MetadataSettings{Language: "fr-FR"}); err != nil {
		t.Fatalf("SetSettings() error = %v", err)
	}
	if len(queue.jobs) != 2 || queue.jobs[0].kind != app.JobRefreshMedia {
		t.Fatalf("queued %v, want a refresh of each of the two media", queue.jobs)
	}

	// Saying the same again changes nothing: nothing is queued twice.
	if _, err := config.SetSettings(ctx, app.MetadataSettings{Language: "fr-FR"}); err != nil {
		t.Fatalf("SetSettings() error = %v", err)
	}
	if len(queue.jobs) != 2 {
		t.Errorf("an unchanged language queued %d more jobs", len(queue.jobs)-2)
	}
}
