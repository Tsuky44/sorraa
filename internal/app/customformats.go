package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// CustomFormatStore is the port to the persisted custom formats.
type CustomFormatStore interface {
	// CreateCustomFormat returns core.ErrCustomFormatExists for a name
	// another format has.
	CreateCustomFormat(ctx context.Context, format core.CustomFormat) (core.CustomFormat, error)
	CustomFormats(ctx context.Context) ([]core.CustomFormat, error)
	// UpdateCustomFormat replaces the name and the conditions of a format.
	UpdateCustomFormat(ctx context.Context, format core.CustomFormat) error
	// DeleteCustomFormat forgets a format and the scores profiles gave it.
	DeleteCustomFormat(ctx context.Context, id int64) error
}

// CustomFormats is the use cases around custom formats (EF-12): one set of
// formats, shared by every media (EA-01); each profile scores them.
type CustomFormats struct {
	store CustomFormatStore
}

// NewCustomFormats wires the custom format use cases to their port.
func NewCustomFormats(store CustomFormatStore) *CustomFormats {
	return &CustomFormats{store: store}
}

// List returns the custom formats, by name.
func (c *CustomFormats) List(ctx context.Context) ([]core.CustomFormat, error) {
	formats, err := c.store.CustomFormats(ctx)
	if err != nil {
		return nil, fmt.Errorf("list custom formats: %w", err)
	}

	return formats, nil
}

// Add creates a custom format.
func (c *CustomFormats) Add(ctx context.Context, name string, conditions []core.Condition) (core.CustomFormat, error) {
	format, err := core.NewCustomFormat(name, conditions)
	if err != nil {
		return core.CustomFormat{}, fmt.Errorf("add custom format: %w", err)
	}
	created, err := c.store.CreateCustomFormat(ctx, format)
	if err != nil {
		return core.CustomFormat{}, fmt.Errorf("add custom format %q: %w", format.Name, err)
	}

	return created, nil
}

// Replace gives a custom format another name and other conditions; the
// scores profiles give it stay.
func (c *CustomFormats) Replace(ctx context.Context, id int64, name string, conditions []core.Condition) (core.CustomFormat, error) {
	format, err := core.NewCustomFormat(name, conditions)
	if err != nil {
		return core.CustomFormat{}, fmt.Errorf("replace custom format %d: %w", id, err)
	}
	format.ID = id
	if err := c.store.UpdateCustomFormat(ctx, format); err != nil {
		return core.CustomFormat{}, fmt.Errorf("replace custom format %d: %w", id, err)
	}

	return format, nil
}

// Remove forgets a custom format and the scores profiles gave it.
func (c *CustomFormats) Remove(ctx context.Context, id int64) error {
	if err := c.store.DeleteCustomFormat(ctx, id); err != nil {
		return fmt.Errorf("remove custom format %d: %w", id, err)
	}

	return nil
}
