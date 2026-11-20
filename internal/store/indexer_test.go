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

func indexer(t *testing.T, draft core.IndexerDraft) core.Indexer {
	t.Helper()

	made, err := core.NewIndexer(draft)
	if err != nil {
		t.Fatal(err)
	}

	return made
}

func TestIndexersRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateIndexer(ctx, indexer(t, core.IndexerDraft{
		Name: "Tracker", Protocol: core.IndexerTorznab, URL: "http://localhost:9117/torznab", APIKey: "v1.sealed", Enabled: true,
		Priority: 30, DailyLimit: 100, MinInterval: 2 * time.Second, MultiLanguages: []string{"fr", "en"},
	}))
	if err != nil {
		t.Fatalf("CreateIndexer() error = %v", err)
	}
	got, err := s.Indexer(ctx, created.ID)
	if err != nil || created.ID == 0 || !reflect.DeepEqual(got, created) {
		t.Errorf("Indexer() = %+v, %v; want what was created: %+v", got, err, created)
	}

	// Asked first: its priority is lower.
	first, err := s.CreateIndexer(ctx, indexer(t, core.IndexerDraft{Name: "Usenet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", Priority: 10}))
	if err != nil {
		t.Fatal(err)
	}

	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	usage := core.IndexerUsage{WindowStart: noon, Calls: 3, LastCall: noon.Add(time.Minute), BlockedUntil: noon.Add(time.Hour)}
	if err := s.SetIndexerUsage(ctx, created.ID, usage); err != nil {
		t.Fatalf("SetIndexerUsage() error = %v", err)
	}

	changed := indexer(t, core.IndexerDraft{Name: "Private tracker", Protocol: core.IndexerTorznab, URL: "http://localhost:9117/other"})
	changed.ID = created.ID
	if err := s.UpdateIndexer(ctx, changed); err != nil {
		t.Fatalf("UpdateIndexer() error = %v", err)
	}
	// The settings changed, the counted calls did not.
	changed.Usage = usage

	all, err := s.Indexers(ctx)
	if err != nil || len(all) != 2 || !reflect.DeepEqual(all[0], first) || !reflect.DeepEqual(all[1], changed) {
		t.Errorf("Indexers() = %+v, %v\nwant %+v then %+v", all, err, first, changed)
	}

	if _, err := s.CreateIndexer(ctx, indexer(t, core.IndexerDraft{Name: "USENET", Protocol: core.IndexerNewznab, URL: "https://other.example"})); !errors.Is(err, core.ErrIndexerExists) {
		t.Errorf("CreateIndexer(taken name) error = %v, want %v", err, core.ErrIndexerExists)
	}
	taken := changed
	taken.Name = "Usenet"
	if err := s.UpdateIndexer(ctx, taken); !errors.Is(err, core.ErrIndexerExists) {
		t.Errorf("UpdateIndexer(taken name) error = %v, want %v", err, core.ErrIndexerExists)
	}

	if err := s.DeleteIndexer(ctx, first.ID); err != nil {
		t.Fatalf("DeleteIndexer() error = %v", err)
	}
	missing := changed
	missing.ID = first.ID
	for name, err := range map[string]error{
		"Indexer":         second(s.Indexer(ctx, first.ID)),
		"UpdateIndexer":   s.UpdateIndexer(ctx, missing),
		"SetIndexerUsage": s.SetIndexerUsage(ctx, first.ID, usage),
		"DeleteIndexer":   s.DeleteIndexer(ctx, first.ID),
	} {
		if !errors.Is(err, core.ErrIndexerNotFound) {
			t.Errorf("%s(removed) error = %v, want %v", name, err, core.ErrIndexerNotFound)
		}
	}
}

func second[T any](_ T, err error) error { return err }
