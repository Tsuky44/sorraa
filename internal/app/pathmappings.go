package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// PathMappingStore is the port to the persisted path mappings.
type PathMappingStore interface {
	// CreatePathMapping returns core.ErrPathMappingExists for a remote
	// path the client already maps, and core.ErrDownloadClientNotFound for
	// an unknown client., and
	// core.ErrRemoteShareNotFound for an unknown remote share.
	CreatePathMapping(ctx context.Context, mapping core.PathMapping) (core.PathMapping, error)
	PathMappings(ctx context.Context) ([]core.PathMapping, error)
	DeletePathMapping(ctx context.Context, id int64) error
}

// PathMappings is the use cases around what a download client calls a
// folder and what sorraa sees of it (EF-24).
type PathMappings struct {
	store PathMappingStore
}

// NewPathMappings wires the path mapping use cases to their port.
func NewPathMappings(store PathMappingStore) *PathMappings {
	return &PathMappings{store: store}
}

// List returns the path mappings, by client then remote path.
func (p *PathMappings) List(ctx context.Context) ([]core.PathMapping, error) {
	mappings, err := p.store.PathMappings(ctx)
	if err != nil {
		return nil, fmt.Errorf("list path mappings: %w", err)
	}

	return mappings, nil
}

// Add declares a path mapping for a download client.
func (p *PathMappings) Add(ctx context.Context, clientID int64, remote, local string, remoteShareID int64) (core.PathMapping, error) {
	mapping, err := core.NewPathMapping(clientID, remote, local)
	if err == nil && remoteShareID != 0 {
		mapping, err = mapping.OnShare(remoteShareID)
	}
	if err != nil {
		return core.PathMapping{}, fmt.Errorf("add path mapping: %w", err)
	}
	created, err := p.store.CreatePathMapping(ctx, mapping)
	if err != nil {
		return core.PathMapping{}, fmt.Errorf("add path mapping: %w", err)
	}

	return created, nil
}

// Remove forgets a path mapping.
func (p *PathMappings) Remove(ctx context.Context, id int64) error {
	if err := p.store.DeletePathMapping(ctx, id); err != nil {
		return fmt.Errorf("remove path mapping %d: %w", id, err)
	}

	return nil
}
