package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// defaultIndexerBlock is how long an indexer that reports its limit reached
// is left alone when it does not say for how long.
const defaultIndexerBlock = time.Hour

const (
	// capsTTL is how long what an indexer accepts is kept (ADR 0033);
	// capsRetry how long one that could not be read is asked by text only.
	capsTTL   = 24 * time.Hour
	capsRetry = time.Hour
)

// knownCaps is what an indexer said it accepts, and until when it holds.
type knownCaps struct {
	caps  core.IndexerCaps
	until time.Time
}

// IndexerStore is the port to the persisted indexers.
type IndexerStore interface {
	// CreateIndexer returns core.ErrIndexerExists for a name another
	// indexer has.
	CreateIndexer(ctx context.Context, indexer core.Indexer) (core.Indexer, error)
	Indexer(ctx context.Context, id int64) (core.Indexer, error)
	// Indexers returns the indexers, the one to ask first first.
	Indexers(ctx context.Context) ([]core.Indexer, error)
	// UpdateIndexer replaces the settings of an indexer, not its usage.
	UpdateIndexer(ctx context.Context, indexer core.Indexer) error
	SetIndexerUsage(ctx context.Context, id int64, usage core.IndexerUsage) error
	DeleteIndexer(ctx context.Context, id int64) error
}

// IndexerClient is the port to the indexers themselves. The indexer it is
// given carries its API key in clear.
type IndexerClient interface {
	Caps(ctx context.Context, indexer core.Indexer) (core.IndexerCaps, error)
	Search(ctx context.Context, indexer core.Indexer, query core.ReleaseQuery) ([]core.Release, error)
}

// SecretBox is the port to what seals secrets at rest (NF-05, ADR 0014).
type SecretBox interface {
	Seal(plain string) (string, error)
	Open(sealed string) (string, error)
}

// IndexerSettings is what an administrator states of an indexer.
type IndexerSettings struct {
	Name     string
	Protocol core.IndexerProtocol
	URL      string
	// APIKey is the key in clear; nil keeps the one the indexer has.
	APIKey      *string
	Enabled     bool
	Priority    int
	DailyLimit  int
	MinInterval time.Duration
	// MultiLanguages lists what MULTi holds on the indexer.
	MultiLanguages []string
}

// IndexerStatus is an indexer and where it stands against its call limits.
// The API key it carries is sealed.
type IndexerStatus struct {
	Indexer core.Indexer
	// Calls is the calls counted against the daily limit.
	Calls int
	// LimitedUntil is when the indexer may be called again; zero when it
	// may be now.
	LimitedUntil time.Time
}

// IndexerTest is the outcome of asking an indexer what it is.
type IndexerTest struct {
	// Failure is empty when the indexer answered as its protocol says.
	Failure core.IndexerFailure
	// Detail explains a failure.
	Detail string
	Caps   core.IndexerCaps
}

// IndexerResult is what one indexer answered to a search.
type IndexerResult struct {
	Indexer  core.Indexer
	Releases []core.Release
	// Failure is empty when the indexer answered.
	Failure core.IndexerFailure
	Detail  string
	// RetryAt is when an indexer that is limited may be asked again.
	RetryAt time.Time
}

// Indexers is the use cases around indexers (EF-20): one set of indexers,
// shared by every media (EA-01), each asked within its call limits.
type Indexers struct {
	store   IndexerStore
	client  IndexerClient
	secrets SecretBox
	now     func() time.Time
	logger  *slog.Logger

	// calls serialises the check of the limits and the count of a call.
	calls sync.Mutex

	// caps holds, by indexer, what it accepts besides a text.
	capsMu sync.Mutex
	caps   map[int64]knownCaps
}

// NewIndexers wires the indexer use cases to their ports.
func NewIndexers(store IndexerStore, client IndexerClient, secrets SecretBox, now func() time.Time, logger *slog.Logger) *Indexers {
	return &Indexers{store: store, client: client, secrets: secrets, now: now, logger: logger, caps: map[int64]knownCaps{}}
}

// rememberCaps keeps what an indexer accepts, or forgets it for a zero
// duration.
func (i *Indexers) rememberCaps(id int64, caps core.IndexerCaps, valid time.Duration) {
	i.capsMu.Lock()
	defer i.capsMu.Unlock()

	if valid <= 0 {
		delete(i.caps, id)

		return
	}
	i.caps[id] = knownCaps{caps: caps, until: i.now().Add(valid)}
}

// capsFor returns what an indexer accepts, when a query has numbers to ask
// it by: read once a day, outside its limits (ADR 0033). An indexer whose
// capabilities cannot be read is asked by text.
func (i *Indexers) capsFor(ctx context.Context, indexer core.Indexer, query core.ReleaseQuery) core.IndexerCaps {
	if query.Recent || query.IMDBID == "" && query.TMDBID == 0 && query.TVDBID == 0 {
		return core.IndexerCaps{}
	}
	i.capsMu.Lock()
	known, found := i.caps[indexer.ID]
	i.capsMu.Unlock()
	if found && known.until.After(i.now()) {
		return known.caps
	}

	caps, err := i.client.Caps(ctx, indexer)
	if err != nil {
		i.logger.WarnContext(ctx, "indexer capabilities not read, asked by text", "indexer_id", indexer.ID, "error", err)
		i.rememberCaps(indexer.ID, core.IndexerCaps{}, capsRetry)

		return core.IndexerCaps{}
	}
	i.rememberCaps(indexer.ID, caps, capsTTL)

	return caps
}

// List returns the indexers, the one asked first first.
func (i *Indexers) List(ctx context.Context) ([]IndexerStatus, error) {
	indexers, err := i.store.Indexers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list indexers: %w", err)
	}

	now := i.now()
	statuses := make([]IndexerStatus, 0, len(indexers))
	for _, indexer := range indexers {
		statuses = append(statuses, statusOf(indexer, now))
	}

	return statuses, nil
}

// Add declares an indexer.
func (i *Indexers) Add(ctx context.Context, settings IndexerSettings) (IndexerStatus, error) {
	indexer, err := i.build(settings, "")
	if err != nil {
		return IndexerStatus{}, fmt.Errorf("add indexer: %w", err)
	}
	created, err := i.store.CreateIndexer(ctx, indexer)
	if err != nil {
		return IndexerStatus{}, fmt.Errorf("add indexer %q: %w", indexer.Name, err)
	}

	return statusOf(created, i.now()), nil
}

// Replace changes the settings of an indexer. Its API key stays unless
// another one is stated; what is counted against its limits stays too.
func (i *Indexers) Replace(ctx context.Context, id int64, settings IndexerSettings) (IndexerStatus, error) {
	current, err := i.store.Indexer(ctx, id)
	if err != nil {
		return IndexerStatus{}, fmt.Errorf("replace indexer %d: %w", id, err)
	}
	indexer, err := i.build(settings, current.APIKey)
	if err != nil {
		return IndexerStatus{}, fmt.Errorf("replace indexer %d: %w", id, err)
	}
	indexer.ID = id
	indexer.Usage = current.Usage
	if err := i.store.UpdateIndexer(ctx, indexer); err != nil {
		return IndexerStatus{}, fmt.Errorf("replace indexer %d: %w", id, err)
	}
	// Another address may accept other things.
	i.rememberCaps(id, core.IndexerCaps{}, 0)

	return statusOf(indexer, i.now()), nil
}

// Remove forgets an indexer.
func (i *Indexers) Remove(ctx context.Context, id int64) error {
	if err := i.store.DeleteIndexer(ctx, id); err != nil {
		return fmt.Errorf("remove indexer %d: %w", id, err)
	}
	i.rememberCaps(id, core.IndexerCaps{}, 0)

	return nil
}

// Test asks an indexer what it is, which proves its address and its key.
// The call is counted against its limits, but made whatever they say: it is
// the administrator asking.
//
// An indexer that fails the test is an outcome, not an error.
func (i *Indexers) Test(ctx context.Context, id int64) (IndexerTest, error) {
	indexer, _, err := i.reserve(ctx, id, true)
	if err != nil {
		return IndexerTest{}, fmt.Errorf("test indexer %d: %w", id, err)
	}

	var caps core.IndexerCaps
	opened, err := i.opened(indexer)
	if err == nil {
		caps, err = i.client.Caps(ctx, opened)
	}
	if err != nil {
		failure, failed := i.failed(ctx, indexer, err)
		if !failed {
			return IndexerTest{}, fmt.Errorf("test indexer %d: %w", id, err)
		}

		return IndexerTest{Failure: failure, Detail: err.Error()}, nil
	}
	i.rememberCaps(id, caps, capsTTL)

	return IndexerTest{Caps: caps}, nil
}

// TestSettings asks an indexer what it is with settings not saved yet:
// those of the indexer id, or of one to declare when id is 0. Settings that
// state no key are tried with the stored one; the call is counted against
// the limits of the indexer id. Nothing of the settings is saved.
func (i *Indexers) TestSettings(ctx context.Context, id int64, settings IndexerSettings) (IndexerTest, error) {
	var sealedKey string
	if id != 0 {
		stored, err := i.store.Indexer(ctx, id)
		if err != nil {
			return IndexerTest{}, fmt.Errorf("test settings of indexer %d: %w", id, err)
		}
		sealedKey = stored.APIKey
	}
	indexer, err := i.build(settings, sealedKey)
	if err != nil {
		return IndexerTest{}, fmt.Errorf("test indexer settings: %w", err)
	}
	indexer.ID = id
	// Settings that are not valid make no call, so none is counted.
	if id != 0 {
		if _, _, err := i.reserve(ctx, id, true); err != nil {
			return IndexerTest{}, fmt.Errorf("test settings of indexer %d: %w", id, err)
		}
	}

	var caps core.IndexerCaps
	opened, err := i.opened(indexer)
	if err == nil {
		caps, err = i.client.Caps(ctx, opened)
	}
	if err != nil {
		failure := core.IndexerFailureOf(err)
		if id != 0 {
			// The limit the indexer reports is its own, whatever is typed.
			failure, _ = i.failed(ctx, indexer, err)
		}
		if failure == "" {
			return IndexerTest{}, fmt.Errorf("test indexer settings: %w", err)
		}

		return IndexerTest{Failure: failure, Detail: err.Error()}, nil
	}

	return IndexerTest{Caps: caps}, nil
}

// Search asks every enabled indexer for a query, all at once, and returns
// what each answered, the indexer asked first first. An indexer whose
// limits forbid a call now is not asked: its result says until when.
func (i *Indexers) Search(ctx context.Context, query core.ReleaseQuery) ([]IndexerResult, error) {
	all, err := i.store.Indexers(ctx)
	if err != nil {
		return nil, fmt.Errorf("search indexers: %w", err)
	}
	enabled := make([]core.Indexer, 0, len(all))
	for _, indexer := range all {
		if indexer.Enabled {
			enabled = append(enabled, indexer)
		}
	}

	results := make([]IndexerResult, len(enabled))
	var wait sync.WaitGroup
	for at, indexer := range enabled {
		wait.Go(func() { results[at] = i.searchOne(ctx, indexer.ID, query) })
	}
	wait.Wait()

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("search indexers: %w", err)
	}

	return results, nil
}

func (i *Indexers) searchOne(ctx context.Context, id int64, query core.ReleaseQuery) IndexerResult {
	indexer, retryAt, err := i.reserve(ctx, id, false)
	if err != nil {
		result := IndexerResult{Indexer: indexer, Failure: core.IndexerFailureOf(err), Detail: err.Error(), RetryAt: retryAt}
		if result.Failure == "" {
			// Not the indexer: the store. Said, and reported as no answer.
			i.logger.WarnContext(ctx, "indexer not asked", "indexer_id", id, "error", err)
			result.Failure = core.IndexerFailureUnreachable
		}

		return result
	}

	opened, err := i.opened(indexer)
	if err != nil {
		return i.failure(ctx, indexer, err)
	}

	// The numbers of the title first, then its titles: the first attempt
	// that brings releases is the answer (ADR 0033).
	attempts := query.Attempts(i.capsFor(ctx, opened, query))
	if len(attempts) == 0 {
		attempts = []core.ReleaseQuery{query}
	}
	var releases []core.Release
	for n, attempt := range attempts {
		if n > 0 {
			if _, _, err := i.reserve(ctx, id, false); err != nil {
				// The limits forbid another call: nothing was found.
				break
			}
		}
		releases, err = i.client.Search(ctx, opened, attempt)
		if err != nil {
			return i.failure(ctx, indexer, err)
		}
		if len(releases) > 0 {
			break
		}
	}
	for at := range releases {
		releases[at].IndexerName, releases[at].IndexerPriority = indexer.Name, indexer.Priority
	}

	return IndexerResult{Indexer: indexer, Releases: releases}
}

// failure is the result of a search an indexer failed.
func (i *Indexers) failure(ctx context.Context, indexer core.Indexer, err error) IndexerResult {
	failure, failed := i.failed(ctx, indexer, err)
	if !failed {
		failure = core.IndexerFailureUnreachable
	}

	return IndexerResult{Indexer: indexer, Failure: failure, Detail: err.Error()}
}

// build validates settings and seals the key they state; without one the
// indexer keeps sealedKey.
func (i *Indexers) build(settings IndexerSettings, sealedKey string) (core.Indexer, error) {
	draft := core.IndexerDraft{
		Name:        settings.Name,
		Protocol:    settings.Protocol,
		URL:         settings.URL,
		Enabled:     settings.Enabled,
		Priority:    settings.Priority,
		DailyLimit:  settings.DailyLimit,
		MinInterval: settings.MinInterval,

		MultiLanguages: settings.MultiLanguages,
	}
	if settings.APIKey != nil {
		draft.APIKey = *settings.APIKey
	}
	indexer, err := core.NewIndexer(draft)
	if err != nil {
		return core.Indexer{}, err
	}

	switch {
	case settings.APIKey == nil:
		indexer.APIKey = sealedKey
	case indexer.APIKey != "":
		sealed, err := i.secrets.Seal(indexer.APIKey)
		if err != nil {
			return core.Indexer{}, fmt.Errorf("seal the API key: %w", err)
		}
		indexer.APIKey = sealed
	}

	return indexer, nil
}

// opened returns the indexer with its API key in clear, for the connector
// and nothing else.
func (i *Indexers) opened(indexer core.Indexer) (core.Indexer, error) {
	if indexer.APIKey == "" {
		return indexer, nil
	}
	plain, err := i.secrets.Open(indexer.APIKey)
	if err != nil {
		// The cause is dropped: it says nothing more, and must never
		// quote what it failed to open.
		return core.Indexer{}, core.ErrIndexerKeyUnreadable
	}
	indexer.APIKey = plain

	return indexer, nil
}

// reserve counts a call to an indexer made now, when its limits allow one
// or force is set. Otherwise it returns core.ErrIndexerLimited and when the
// next call is allowed.
func (i *Indexers) reserve(ctx context.Context, id int64, force bool) (core.Indexer, time.Time, error) {
	i.calls.Lock()
	defer i.calls.Unlock()

	indexer, err := i.store.Indexer(ctx, id)
	if err != nil {
		return core.Indexer{ID: id}, time.Time{}, err
	}
	now := i.now()
	if next := indexer.NextCall(now); next.After(now) && !force {
		return indexer, next, fmt.Errorf("%w: indexer %q may be asked again at %s",
			core.ErrIndexerLimited, indexer.Name, next.UTC().Format(time.RFC3339))
	}

	indexer.Usage = indexer.Usage.Counted(now)
	if err := i.store.SetIndexerUsage(ctx, id, indexer.Usage); err != nil {
		return indexer, time.Time{}, err
	}

	return indexer, time.Time{}, nil
}

// failed names the failure of a call to an indexer, and leaves alone for a
// while an indexer that reported its limit reached. It reports false for
// an error that is not the indexer's.
func (i *Indexers) failed(ctx context.Context, indexer core.Indexer, err error) (core.IndexerFailure, bool) {
	failure := core.IndexerFailureOf(err)
	if failure == "" {
		return "", false
	}
	if failure != core.IndexerFailureLimited {
		return failure, true
	}

	block := defaultIndexerBlock
	var limited *core.IndexerLimitedError
	if errors.As(err, &limited) && limited.RetryAfter > 0 {
		block = limited.RetryAfter
	}

	i.calls.Lock()
	defer i.calls.Unlock()

	// Read again: other calls were counted meanwhile.
	current, readErr := i.store.Indexer(ctx, indexer.ID)
	if readErr == nil {
		current.Usage.BlockedUntil = i.now().Add(block)
		readErr = i.store.SetIndexerUsage(ctx, indexer.ID, current.Usage)
	}
	if readErr != nil {
		i.logger.WarnContext(ctx, "indexer limit not recorded", "indexer_id", indexer.ID, "error", readErr)
	}

	return failure, true
}

func statusOf(indexer core.Indexer, now time.Time) IndexerStatus {
	status := IndexerStatus{Indexer: indexer, Calls: indexer.Usage.CallsInWindow(now)}
	if next := indexer.NextCall(now); next.After(now) {
		status.LimitedUntil = next
	}

	return status
}
