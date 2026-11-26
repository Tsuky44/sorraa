package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ActivityFilterStore is the port to the saved filters of the activity.
type ActivityFilterStore interface {
	// ListActivityFilters returns the saved filters of a tab, or of every
	// tab for "", by tab then by name.
	ListActivityFilters(ctx context.Context, tab core.ActivityTab) ([]core.ActivityFilter, error)
	// AddActivityFilter returns core.ErrActivityFilterExists for a name
	// another filter of the tab has, whatever the case.
	AddActivityFilter(ctx context.Context, filter core.ActivityFilter) (core.ActivityFilter, error)
	// ReplaceActivityFilter returns core.ErrActivityFilterNotFound or
	// core.ErrActivityFilterExists.
	ReplaceActivityFilter(ctx context.Context, filter core.ActivityFilter) (core.ActivityFilter, error)
	// RemoveActivityFilter returns core.ErrActivityFilterNotFound for an
	// unknown filter.
	RemoveActivityFilter(ctx context.Context, id int64) error
}

// ActivityFilters are the use cases of the saved filters of the activity
// (ADR 0044): criteria of one tab kept under a name for every device.
type ActivityFilters struct {
	store ActivityFilterStore
}

// NewActivityFilters wires the saved filters of the activity to their
// store.
func NewActivityFilters(store ActivityFilterStore) *ActivityFilters {
	return &ActivityFilters{store: store}
}

// List returns the saved filters of a tab, or of every tab for "".
func (f *ActivityFilters) List(ctx context.Context, tab core.ActivityTab) ([]core.ActivityFilter, error) {
	if tab != "" && !tab.Valid() {
		return nil, fmt.Errorf("%w: unknown tab %q", core.ErrInvalid, tab)
	}
	filters, err := f.store.ListActivityFilters(ctx, tab)
	if err != nil {
		return nil, fmt.Errorf("list activity filters: %w", err)
	}

	return filters, nil
}

// Add saves criteria of a tab under a name.
func (f *ActivityFilters) Add(ctx context.Context, tab core.ActivityTab, name string, criteria core.ActivityCriteria) (core.ActivityFilter, error) {
	filter, err := core.NewActivityFilter(tab, name, criteria)
	if err != nil {
		return core.ActivityFilter{}, err
	}
	saved, err := f.store.AddActivityFilter(ctx, filter)
	if err != nil {
		return core.ActivityFilter{}, fmt.Errorf("add activity filter: %w", err)
	}

	return saved, nil
}

// Replace changes the tab, the name and the criteria of a saved filter.
func (f *ActivityFilters) Replace(
	ctx context.Context, id int64, tab core.ActivityTab, name string, criteria core.ActivityCriteria,
) (core.ActivityFilter, error) {
	filter, err := core.NewActivityFilter(tab, name, criteria)
	if err != nil {
		return core.ActivityFilter{}, err
	}
	filter.ID = id
	saved, err := f.store.ReplaceActivityFilter(ctx, filter)
	if err != nil {
		return core.ActivityFilter{}, fmt.Errorf("replace activity filter %d: %w", id, err)
	}

	return saved, nil
}

// Remove forgets a saved filter.
func (f *ActivityFilters) Remove(ctx context.Context, id int64) error {
	if err := f.store.RemoveActivityFilter(ctx, id); err != nil {
		return fmt.Errorf("remove activity filter %d: %w", id, err)
	}

	return nil
}
