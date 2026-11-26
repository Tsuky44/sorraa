package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/secret"
	"github.com/Tsuky44/sorraa/internal/store"
)

// fakeIndexers stands for the indexers themselves: it answers by the name
// of the indexer asked, and remembers the keys it was called with.
type fakeIndexers struct {
	mu       sync.Mutex
	keys     map[string][]string
	failures map[string]error
}

func (f *fakeIndexers) called(indexer core.Indexer) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.keys == nil {
		f.keys = map[string][]string{}
	}
	f.keys[indexer.Name] = append(f.keys[indexer.Name], indexer.APIKey)

	return f.failures[indexer.Name]
}

func (f *fakeIndexers) calls(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.keys[name])
}

func (f *fakeIndexers) Caps(_ context.Context, indexer core.Indexer) (core.IndexerCaps, error) {
	if err := f.called(indexer); err != nil {
		return core.IndexerCaps{}, fmt.Errorf("caps: %w", err)
	}

	return core.IndexerCaps{Server: indexer.Name + " server", TVSearch: true}, nil
}

func (f *fakeIndexers) Search(_ context.Context, indexer core.Indexer, query core.ReleaseQuery) ([]core.Release, error) {
	if err := f.called(indexer); err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return []core.Release{{IndexerID: indexer.ID, Name: query.Text + " from " + indexer.Name}}, nil
}

// clock is a time the test moves.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

type indexerFixture struct {
	indexers *app.Indexers
	remote   *fakeIndexers
	db       *store.Store
	clock    *clock
	// box is a second box under the same key, to look at what was sealed.
	box *secret.Box
}

func newIndexers(t *testing.T) indexerFixture {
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
	box, err := secret.NewBox(bytes.Repeat([]byte{3}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	remote := &fakeIndexers{failures: map[string]error{}}
	now := &clock{at: time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return indexerFixture{indexers: app.NewIndexers(db, remote, box, now.now, logger), remote: remote, db: db, clock: now, box: box}
}

func key(text string) *string { return &text }

func TestAnIndexerKeepsItsKeySealed(t *testing.T) {
	t.Parallel()
	f := newIndexers(t)
	ctx := context.Background()

	added, err := f.indexers.Add(ctx, app.IndexerSettings{
		Name: "Usenet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", APIKey: key("clear-api-key"), Enabled: true,
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	stored, err := f.db.Indexer(ctx, added.Indexer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.APIKey, "clear-api-key") || added.Indexer.APIKey != stored.APIKey {
		t.Errorf("stored key %q, returned key %q: want the same sealed text", stored.APIKey, added.Indexer.APIKey)
	}
	if plain, err := f.box.Open(stored.APIKey); err != nil || plain != "clear-api-key" {
		t.Errorf("the stored key opens to %q, %v; want the key", plain, err)
	}

	// The connector, and only it, gets the key in clear.
	if test, err := f.indexers.Test(ctx, added.Indexer.ID); err != nil || test.Failure != "" || test.Caps.Server != "Usenet server" {
		t.Errorf("Test() = %+v, %v; want a success", test, err)
	}
	if got := f.remote.keys["Usenet"]; len(got) != 1 || got[0] != "clear-api-key" {
		t.Errorf("the indexer was called with keys %q, want the key in clear once", got)
	}

	// Settings that state no key keep the one there is.
	renamed, err := f.indexers.Replace(ctx, added.Indexer.ID, app.IndexerSettings{
		Name: "Usenet 2", Protocol: core.IndexerNewznab, URL: "https://nzb.example", Enabled: true, Priority: 5,
	})
	if err != nil || renamed.Indexer.APIKey != stored.APIKey || renamed.Indexer.Priority != 5 || renamed.Calls != 1 {
		t.Errorf("Replace() without a key = %+v, %v; want the same sealed key, priority 5 and the call still counted", renamed, err)
	}
	// An empty key removes it.
	cleared, err := f.indexers.Replace(ctx, added.Indexer.ID, app.IndexerSettings{
		Name: "Usenet 2", Protocol: core.IndexerNewznab, URL: "https://nzb.example", APIKey: key(""), Enabled: true,
	})
	if err != nil || cleared.Indexer.APIKey != "" {
		t.Errorf("Replace() with an empty key = %+v, %v; want no key", cleared, err)
	}

	if _, err := f.indexers.Add(ctx, app.IndexerSettings{Name: "usenet 2", Protocol: core.IndexerNewznab, URL: "https://x.example"}); !errors.Is(err, core.ErrIndexerExists) {
		t.Errorf("Add(taken name) error = %v, want %v", err, core.ErrIndexerExists)
	}
	if _, err := f.indexers.Add(ctx, app.IndexerSettings{Name: "Bad", Protocol: "rss", URL: "https://x.example"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Add(unknown protocol) error = %v, want %v", err, core.ErrInvalid)
	}
	if _, err := f.indexers.Test(ctx, 42); !errors.Is(err, core.ErrIndexerNotFound) {
		t.Errorf("Test(unknown) error = %v, want %v", err, core.ErrIndexerNotFound)
	}
	if err := f.indexers.Remove(ctx, added.Indexer.ID); err != nil {
		t.Errorf("Remove() error = %v", err)
	}
}

func TestATestNamesTheFailureOfAnIndexer(t *testing.T) {
	t.Parallel()
	f := newIndexers(t)
	ctx := context.Background()

	added, err := f.indexers.Add(ctx, app.IndexerSettings{Name: "Usenet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", APIKey: key("k"), Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	id := added.Indexer.ID

	f.remote.failures["Usenet"] = core.ErrIndexerUnauthorized
	if test, err := f.indexers.Test(ctx, id); err != nil || test.Failure != core.IndexerFailureUnauthorized || test.Detail == "" {
		t.Errorf("Test() = %+v, %v; want the unauthorized failure, explained", test, err)
	}

	// An indexer that says its limit is reached is left alone for as long
	// as it asks.
	f.remote.failures["Usenet"] = &core.IndexerLimitedError{RetryAfter: 10 * time.Minute}
	if test, err := f.indexers.Test(ctx, id); err != nil || test.Failure != core.IndexerFailureLimited {
		t.Errorf("Test() = %+v, %v; want the limited failure", test, err)
	}
	list, err := f.indexers.List(ctx)
	if err != nil || len(list) != 1 || !list[0].LimitedUntil.Equal(f.clock.at.Add(10*time.Minute)) || list[0].Calls != 2 {
		t.Errorf("List() = %+v, %v; want the indexer limited for 10 minutes after 2 calls", list, err)
	}

	// A key sealed under another secret key cannot be read any more: the
	// indexer is not called.
	other, err := secret.NewBox(bytes.Repeat([]byte{9}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	moved := app.NewIndexers(f.db, f.remote, other, f.clock.now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	before := f.remote.calls("Usenet")
	if test, err := moved.Test(ctx, id); err != nil || test.Failure != core.IndexerFailureKeyUnreadable {
		t.Errorf("Test() under another secret key = %+v, %v; want the key_unreadable failure", test, err)
	}
	if f.remote.calls("Usenet") != before {
		t.Error("the indexer was called although its key could not be read")
	}

	// What is not the indexer's doing is an error.
	f.remote.failures["Usenet"] = errors.New("out of memory")
	if _, err := f.indexers.Test(ctx, id); err == nil {
		t.Error("Test() with an unexpected error succeeded, want the error")
	}
}

func TestASearchAsksEnabledIndexersWithinTheirLimits(t *testing.T) {
	t.Parallel()
	f := newIndexers(t)
	ctx := context.Background()

	for _, settings := range []app.IndexerSettings{
		{Name: "Last", Protocol: core.IndexerTorznab, URL: "http://tracker.example", Enabled: true, Priority: 40},
		{Name: "First", Protocol: core.IndexerNewznab, URL: "https://nzb.example", APIKey: key("k"), Enabled: true, Priority: 1, DailyLimit: 2},
		{Name: "Paced", Protocol: core.IndexerNewznab, URL: "https://paced.example", Enabled: true, Priority: 20, MinInterval: time.Minute},
		{Name: "Off", Protocol: core.IndexerNewznab, URL: "https://off.example", Enabled: false, Priority: 2},
		{Name: "Broken", Protocol: core.IndexerNewznab, URL: "https://broken.example", Enabled: true, Priority: 30},
	} {
		if _, err := f.indexers.Add(ctx, settings); err != nil {
			t.Fatal(err)
		}
	}
	f.remote.failures["Broken"] = fmt.Errorf("%w: no answer", core.ErrIndexerUnreachable)
	query := core.ReleaseQuery{Kind: core.MediaKindSeries, Text: "breaking bad"}

	// outcome is "name: failure" or "name: N releases", in the order asked.
	outcome := func(results []app.IndexerResult) string {
		var parts []string
		for _, result := range results {
			if result.Failure != "" {
				parts = append(parts, result.Indexer.Name+": "+string(result.Failure))
			} else {
				parts = append(parts, fmt.Sprintf("%s: %d", result.Indexer.Name, len(result.Releases)))
			}
		}

		return strings.Join(parts, ", ")
	}

	first, err := f.indexers.Search(ctx, query)
	if got, want := outcome(first), "First: 1, Paced: 1, Broken: unreachable, Last: 1"; err != nil || got != want {
		t.Fatalf("Search() = %q, %v; want %q", got, err, want)
	}
	if first[0].Releases[0].Name != "breaking bad from First" {
		t.Errorf("first release = %+v, want the one of the first indexer", first[0].Releases[0])
	}

	// Ten seconds later Paced has to wait; First makes its second call.
	f.clock.at = f.clock.at.Add(10 * time.Second)
	second, err := f.indexers.Search(ctx, query)
	if got, want := outcome(second), "First: 1, Paced: limited, Broken: unreachable, Last: 1"; err != nil || got != want {
		t.Fatalf("second Search() = %q, %v; want %q", got, err, want)
	}
	if want := f.clock.at.Add(50 * time.Second); !second[1].RetryAt.Equal(want) {
		t.Errorf("Paced may be asked again at %s, want %s", second[1].RetryAt, want)
	}

	// Two minutes later First has used its two calls of the day.
	f.clock.at = f.clock.at.Add(2 * time.Minute)
	third, err := f.indexers.Search(ctx, query)
	if got, want := outcome(third), "First: limited, Paced: 1, Broken: unreachable, Last: 1"; err != nil || got != want {
		t.Fatalf("third Search() = %q, %v; want %q", got, err, want)
	}
	if got := f.remote.calls("First"); got != 2 {
		t.Errorf("First was called %d times, want 2: the third call is over its limit", got)
	}
	if got := f.remote.calls("Off"); got != 0 {
		t.Errorf("the disabled indexer was called %d times, want 0", got)
	}

	// A test is made whatever the limits say, and counted.
	firstID := third[0].Indexer.ID
	if test, err := f.indexers.Test(ctx, firstID); err != nil || test.Failure != "" {
		t.Errorf("Test() over the limit = %+v, %v; want a success", test, err)
	}
	// The day after, the count starts over.
	f.clock.at = f.clock.at.Add(24 * time.Hour)
	next, err := f.indexers.Search(ctx, query)
	if got, want := outcome(next), "First: 1, Paced: 1, Broken: unreachable, Last: 1"; err != nil || got != want {
		t.Errorf("Search() the day after = %q, %v; want %q", got, err, want)
	}
}

func TestSettingsOfAnIndexerAreTestedBeforeTheyAreSaved(t *testing.T) {
	t.Parallel()
	f := newIndexers(t)
	ctx := context.Background()

	// An indexer not declared yet is asked with the key typed, and nothing
	// is stored.
	test, err := f.indexers.TestSettings(ctx, 0, app.IndexerSettings{Name: "New", Protocol: core.IndexerTorznab, URL: "https://new.example", APIKey: key("typed")})
	if err != nil || test.Failure != "" || test.Caps.Server != "New server" {
		t.Errorf("TestSettings(new) = %+v, %v; want a success", test, err)
	}
	if got := f.remote.keys["New"]; len(got) != 1 || got[0] != "typed" {
		t.Errorf("the new indexer was called with keys %q, want the typed key once", got)
	}
	if list, err := f.indexers.List(ctx); err != nil || len(list) != 0 {
		t.Errorf("List() after a test = %+v, %v; want nothing stored", list, err)
	}

	// Settings of an indexer that state no key are tried with the stored
	// one; the call is counted, the settings are not saved.
	added, err := f.indexers.Add(ctx, app.IndexerSettings{Name: "Usenet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", APIKey: key("stored"), Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	id := added.Indexer.ID
	test, err = f.indexers.TestSettings(ctx, id, app.IndexerSettings{Name: "Renamed", Protocol: core.IndexerNewznab, URL: "https://other.example", Enabled: true})
	if err != nil || test.Failure != "" {
		t.Errorf("TestSettings(existing) = %+v, %v; want a success", test, err)
	}
	if got := f.remote.keys["Renamed"]; len(got) != 1 || got[0] != "stored" {
		t.Errorf("the settings were tried with keys %q, want the stored key once", got)
	}
	list, err := f.indexers.List(ctx)
	if err != nil || len(list) != 1 || list[0].Indexer.Name != "Usenet" || list[0].Indexer.URL != "https://nzb.example" || list[0].Calls != 1 {
		t.Errorf("List() = %+v, %v; want the indexer as it was, its call counted", list, err)
	}

	// A failure is named; settings that are not valid are an error.
	f.remote.failures["Renamed"] = core.ErrIndexerUnauthorized
	if test, err := f.indexers.TestSettings(ctx, id, app.IndexerSettings{Name: "Renamed", Protocol: core.IndexerNewznab, URL: "https://other.example", APIKey: key("wrong")}); err != nil || test.Failure != core.IndexerFailureUnauthorized {
		t.Errorf("TestSettings(refused key) = %+v, %v; want the unauthorized failure", test, err)
	}
	if _, err := f.indexers.TestSettings(ctx, 0, app.IndexerSettings{Name: "Bad", Protocol: "rss", URL: "https://x.example"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("TestSettings(unknown protocol) error = %v, want %v", err, core.ErrInvalid)
	}
	if _, err := f.indexers.TestSettings(ctx, 42, app.IndexerSettings{Name: "X", Protocol: core.IndexerNewznab, URL: "https://x.example"}); !errors.Is(err, core.ErrIndexerNotFound) {
		t.Errorf("TestSettings(unknown indexer) error = %v, want %v", err, core.ErrIndexerNotFound)
	}
}
