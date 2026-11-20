package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// SightReleases records that accepted releases were seen for units while
// their profile delays, and returns, for each, the first time one was: a
// sighting earlier than the one recorded replaces it (ADR 0035). It returns
// core.ErrMediaNotFound when a media, a unit or a version is gone.
func (s *Store) SightReleases(ctx context.Context, sightings []core.ReleaseSighting) ([]core.ReleaseSighting, error) {
	first := make([]core.ReleaseSighting, 0, len(sightings))
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		for _, sighting := range sightings {
			seenAt, err := q.SightRelease(ctx, sqlcgen.SightReleaseParams{
				MediaID: sighting.MediaID, UnitID: sighting.UnitID, VersionID: sighting.VersionID, FirstSeenAt: sighting.SeenAt.Unix(),
			})
			if isForeignKeyViolation(err) {
				return core.ErrMediaNotFound
			}
			if err != nil {
				return fmt.Errorf("record the sighting of unit %d: %w", sighting.UnitID, err)
			}
			sighting.SeenAt = time.Unix(seenAt, 0).UTC()
			first = append(first, sighting)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return first, nil
}
