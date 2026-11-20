package app_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/secret"
	"github.com/Tsuky44/sorraa/internal/store"
)

// numberedIndexer accepts IMDb numbers for films and answers only to the
// texts it knows; it remembers what it was asked.
type numberedIndexer struct {
	mu      sync.Mutex
	caps    int
	asked   []core.ReleaseQuery
	answers map[string][]core.Release
}

func (f *numberedIndexer) Caps(context.Context, core.Indexer) (core.IndexerCaps, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caps++

	return core.IndexerCaps{MovieSearch: true, MovieParams: []string{"q", "imdbid"}}, nil
}

func (f *numberedIndexer) Search(_ context.Context, _ core.Indexer, query core.ReleaseQuery) ([]core.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, query)

	return f.answers[query.IMDBID+query.Text], nil
}

func TestASearchTriesTheNumbersThenTheTitles(t *testing.T) {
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
	box, err := secret.NewBox(bytes.Repeat([]byte{3}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	found := []core.Release{{Name: "Le.Fabuleux.Destin.d.Amelie.Poulain.2001.1080p.BluRay.x264-GRP"}}
	remote := &numberedIndexer{answers: map[string][]core.Release{"Le Fabuleux Destin d Amelie Poulain 2001": found}}
	now := &clock{at: time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)}
	indexers := app.NewIndexers(db, remote, box, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	added, err := indexers.Add(ctx, app.IndexerSettings{Name: "Usenet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	query := core.ReleaseQuery{
		Kind: core.MediaKindMovie, Text: "Amelie 2001", IMDBID: "tt0211915",
		OtherTexts: []string{"Le Fabuleux Destin d Amelie Poulain 2001", "Die fabelhafte Welt der Amelie 2001"},
	}
	results, err := indexers.Search(ctx, query)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 1 || !reflect.DeepEqual(results[0].Releases, found) {
		t.Errorf("Search() = %+v, want what the original title found", results)
	}
	// By the number first, then the title, then the original title, which
	// answers: the last title is not asked.
	want := []core.ReleaseQuery{
		{Kind: core.MediaKindMovie, IMDBID: "tt0211915"},
		{Kind: core.MediaKindMovie, Text: "Amelie 2001"},
		{Kind: core.MediaKindMovie, Text: "Le Fabuleux Destin d Amelie Poulain 2001"},
	}
	if !reflect.DeepEqual(remote.asked, want) {
		t.Errorf("the indexer was asked %+v\nwant %+v", remote.asked, want)
	}
	// Each attempt is a call counted against the limits.
	status, err := db.Indexer(ctx, added.Indexer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status.Usage.Calls != 3 {
		t.Errorf("calls counted = %d, want 3", status.Usage.Calls)
	}

	// The capabilities are read once.
	if _, err := indexers.Search(ctx, query); err != nil {
		t.Fatal(err)
	}
	if remote.caps != 1 {
		t.Errorf("capabilities read %d times, want once", remote.caps)
	}

	// An indexer that must be left a while between calls is asked once.
	spaced := app.IndexerSettings{Name: "Usenet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", Enabled: true, MinInterval: time.Minute}
	if _, err := indexers.Replace(ctx, added.Indexer.ID, spaced); err != nil {
		t.Fatal(err)
	}
	now.at = now.at.Add(time.Hour)
	remote.asked = nil
	if _, err := indexers.Search(ctx, query); err != nil {
		t.Fatal(err)
	}
	if len(remote.asked) != 1 {
		t.Errorf("an indexer spaced out was asked %+v, want once", remote.asked)
	}
}
