// Package app holds the use cases of the service. It orchestrates the pure
// domain (core) and the outside world, which it reaches only through the
// ports declared here.
package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Page sizes of a library listing.
const (
	DefaultPageSize = 50
	MaxPageSize     = 200
)

// MaxSearchQueryLength is the longest title search accepted, in characters.
const MaxSearchQueryLength = 200

// MetadataProvider is the port to a source of film and series metadata.
type MetadataProvider interface {
	// Title returns what the source knows about a film or a series, a series
	// with its seasons and episodes. It returns core.ErrTitleNotFound for an
	// id the source does not know.
	Title(ctx context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error)
	// Search returns the titles of one kind matching query, best match
	// first, without their seasons: a bounded list, one page of the source.
	Search(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error)
}

// MediaStore is the port to the persisted library.
type MediaStore interface {
	// CreateMedia stores a media with its units and versions and returns it
	// with its identifiers. It returns core.ErrMediaExists for a title that
	// is already in the library.
	CreateMedia(ctx context.Context, media core.Media) (core.Media, error)
	// Media returns one media with its units and versions, or
	// core.ErrMediaNotFound.
	Media(ctx context.Context, id int64) (core.Media, error)
	// ListMedia returns up to limit media whose id is above afterID, by id.
	// An empty kind lists every kind.
	ListMedia(ctx context.Context, kind core.MediaKind, afterID int64, limit int) ([]core.Media, error)
}

// Library is the use cases around the library's content.
type Library struct {
	metadata MetadataProvider
	store    MediaStore
	now      func() time.Time
}

// NewLibrary wires the library use cases to their ports. now is the clock.
func NewLibrary(metadata MetadataProvider, store MediaStore, now func() time.Time) *Library {
	return &Library{metadata: metadata, store: store, now: now}
}

// AddMedia adds the film or series with the given TMDb id to the library.
func (l *Library) AddMedia(ctx context.Context, kind core.MediaKind, tmdbID int64) (core.Media, error) {
	if !kind.Valid() {
		return core.Media{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	if tmdbID <= 0 {
		return core.Media{}, fmt.Errorf("%w: TMDb id must be positive, got %d", core.ErrInvalid, tmdbID)
	}
	// The metadata lookup is network I/O: it runs before, never inside, the
	// write transaction.
	meta, err := l.metadata.Title(ctx, kind, tmdbID)
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}
	media, err := core.NewMedia(meta, l.now())
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}
	created, err := l.store.CreateMedia(ctx, media)
	if err != nil {
		return core.Media{}, fmt.Errorf("add %s %d: %w", kind, tmdbID, err)
	}

	return created, nil
}

// SearchTitles looks for films or series by title in the metadata source.
func (l *Library) SearchTitles(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error) {
	query = strings.TrimSpace(query)
	if !kind.Valid() {
		return nil, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	if length := utf8.RuneCountInString(query); length == 0 || length > MaxSearchQueryLength {
		return nil, fmt.Errorf("%w: query must be 1 to %d characters long", core.ErrInvalid, MaxSearchQueryLength)
	}
	titles, err := l.metadata.Search(ctx, kind, query)
	if err != nil {
		return nil, fmt.Errorf("search %s titles: %w", kind, err)
	}

	return titles, nil
}

// Media returns one media of the library.
func (l *Library) Media(ctx context.Context, id int64) (core.Media, error) {
	media, err := l.store.Media(ctx, id)
	if err != nil {
		return core.Media{}, fmt.Errorf("media %d: %w", id, err)
	}

	return media, nil
}

// MediaPage is one page of a library listing.
type MediaPage struct {
	Items []core.Media
	// NextAfterID is the cursor of the following page, or 0 on the last one.
	NextAfterID int64
}

// ListMedia returns the page of the library that follows afterID, of one
// kind or, with an empty kind, of every kind. A limit of 0 means the default
// page size.
func (l *Library) ListMedia(ctx context.Context, kind core.MediaKind, afterID int64, limit int) (MediaPage, error) {
	if kind != "" && !kind.Valid() {
		return MediaPage{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	switch {
	case limit == 0:
		limit = DefaultPageSize
	case limit < 0 || limit > MaxPageSize:
		return MediaPage{}, fmt.Errorf("%w: limit must be between 1 and %d, got %d", core.ErrInvalid, MaxPageSize, limit)
	}
	if afterID < 0 {
		return MediaPage{}, fmt.Errorf("%w: cursor", core.ErrInvalid)
	}

	// One row more than asked tells whether another page follows.
	items, err := l.store.ListMedia(ctx, kind, afterID, limit+1)
	if err != nil {
		return MediaPage{}, fmt.Errorf("list media: %w", err)
	}
	page := MediaPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextAfterID = page.Items[limit-1].ID
	}

	return page, nil
}
