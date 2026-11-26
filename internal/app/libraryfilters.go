package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// LibraryFilterStore is the port to the saved filters of the library.
type LibraryFilterStore interface {
	// ListLibraryFilters returns the saved filters, by name.
	ListLibraryFilters(ctx context.Context) ([]core.LibraryFilter, error)
	// AddLibraryFilter returns core.ErrLibraryFilterExists for a name
	// another filter has, whatever the case.
	AddLibraryFilter(ctx context.Context, filter core.LibraryFilter) (core.LibraryFilter, error)
	// ReplaceLibraryFilter returns core.ErrLibraryFilterNotFound or
	// core.ErrLibraryFilterExists.
	ReplaceLibraryFilter(ctx context.Context, filter core.LibraryFilter) (core.LibraryFilter, error)
	// RemoveLibraryFilter returns core.ErrLibraryFilterNotFound for an
	// unknown filter.
	RemoveLibraryFilter(ctx context.Context, id int64) error
}

// LibraryFilters are the use cases of the saved filters of the library
// (UI-03, ADR 0040): criteria kept under a name for every device.
type LibraryFilters struct {
	store LibraryFilterStore
}

// NewLibraryFilters wires the saved filters to their store.
func NewLibraryFilters(store LibraryFilterStore) *LibraryFilters {
	return &LibraryFilters{store: store}
}

// List returns the saved filters, by name.
func (f *LibraryFilters) List(ctx context.Context) ([]core.LibraryFilter, error) {
	filters, err := f.store.ListLibraryFilters(ctx)
	if err != nil {
		return nil, fmt.Errorf("list library filters: %w", err)
	}

	return filters, nil
}

// Add saves criteria under a name.
func (f *LibraryFilters) Add(ctx context.Context, name string, criteria core.LibraryCriteria) (core.LibraryFilter, error) {
	filter, err := core.NewLibraryFilter(name, criteria)
	if err != nil {
		return core.LibraryFilter{}, err
	}
	saved, err := f.store.AddLibraryFilter(ctx, filter)
	if err != nil {
		return core.LibraryFilter{}, fmt.Errorf("add library filter: %w", err)
	}

	return saved, nil
}

// Replace renames a saved filter and changes its criteria.
func (f *LibraryFilters) Replace(ctx context.Context, id int64, name string, criteria core.LibraryCriteria) (core.LibraryFilter, error) {
	filter, err := core.NewLibraryFilter(name, criteria)
	if err != nil {
		return core.LibraryFilter{}, err
	}
	filter.ID = id
	saved, err := f.store.ReplaceLibraryFilter(ctx, filter)
	if err != nil {
		return core.LibraryFilter{}, fmt.Errorf("replace library filter %d: %w", id, err)
	}

	return saved, nil
}

// Remove forgets a saved filter.
func (f *LibraryFilters) Remove(ctx context.Context, id int64) error {
	if err := f.store.RemoveLibraryFilter(ctx, id); err != nil {
		return fmt.Errorf("remove library filter %d: %w", id, err)
	}

	return nil
}
