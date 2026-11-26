package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxBlockedNames bounds the blocked releases of one media a decision is
// made with.
const maxBlockedNames = 5000

// BlockRelease puts a release on the blocklist of a media. A release that
// is already there stays as it is. It returns core.ErrMediaNotFound when
// the media is gone.
func (s *Store) BlockRelease(ctx context.Context, blocked core.BlockedRelease) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).InsertBlockedRelease(ctx, sqlcgen.InsertBlockedReleaseParams{
			MediaID:     blocked.MediaID,
			ReleaseName: blocked.ReleaseName,
			IndexerName: blocked.Indexer,
			DownloadID:  blocked.DownloadID,
			InfoHash:    blocked.InfoHash,
			Guid:        blocked.GUID,
			Reason:      blocked.Reason,
			BlockedAt:   blocked.BlockedAt.Unix(),
		})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert blocked release: %w", err)
		}

		return nil
	})
}

// BlockedReleases returns at most limit blocked releases, the latest
// first, older than beforeID (0: from the latest); mediaID 0 means of every
// media.
func (s *Store) BlockedReleases(ctx context.Context, mediaID, beforeID int64, limit int) ([]core.BlockedRelease, error) {
	return s.FindBlockedReleases(ctx, core.ActivitySelection{MediaID: mediaID}, beforeID, limit)
}

// CountBlockedReleases returns how many blocked releases the selection
// keeps.
func (s *Store) CountBlockedReleases(ctx context.Context, selection core.ActivitySelection) (int, error) {
	c := selection.Criteria
	count, err := s.reader().CountBlockedReleases(ctx, sqlcgen.CountBlockedReleasesParams{
		MediaID:   selection.MediaID,
		MediaKind: string(c.MediaKind),
		Indexers:  joinValues(c.Indexers),
		Since:     unixOrZero(c.Since),
		Until:     unixOrZero(c.Until),
		Search:    searchText(c.Search),
	})
	if err != nil {
		return 0, fmt.Errorf("count blocked releases: %w", err)
	}

	return int(count), nil
}

// FindBlockedReleases returns at most limit blocked releases the selection
// keeps, the latest first, older than beforeID (0: from the latest).
func (s *Store) FindBlockedReleases(ctx context.Context, selection core.ActivitySelection, beforeID int64, limit int) ([]core.BlockedRelease, error) {
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	c := selection.Criteria
	rows, err := s.reader().ListBlockedReleases(ctx, sqlcgen.ListBlockedReleasesParams{
		BeforeID:  beforeID,
		MediaID:   selection.MediaID,
		MediaKind: string(c.MediaKind),
		Indexers:  joinValues(c.Indexers),
		Since:     unixOrZero(c.Since),
		Until:     unixOrZero(c.Until),
		Search:    searchText(c.Search),
		PageSize:  int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select blocked releases: %w", err)
	}

	blocked := make([]core.BlockedRelease, 0, len(rows))
	for _, row := range rows {
		blocked = append(blocked, core.BlockedRelease{
			ID:          row.BlockedRelease.ID,
			MediaID:     row.BlockedRelease.MediaID,
			MediaTitle:  row.MediaTitle,
			ReleaseName: row.BlockedRelease.ReleaseName,
			Indexer:     row.BlockedRelease.IndexerName,
			DownloadID:  row.BlockedRelease.DownloadID,
			InfoHash:    row.BlockedRelease.InfoHash,
			GUID:        row.BlockedRelease.Guid,
			Reason:      row.BlockedRelease.Reason,
			BlockedAt:   time.Unix(row.BlockedRelease.BlockedAt, 0).UTC(),
		})
	}

	return blocked, nil
}

// BlockedIdentities returns what identifies the releases blocked for a
// media: their name, their indexer, their info hash and their GUID.
func (s *Store) BlockedIdentities(ctx context.Context, mediaID int64) ([]core.BlockedRelease, error) {
	rows, err := s.reader().ListBlockedIdentities(ctx, sqlcgen.ListBlockedIdentitiesParams{MediaID: mediaID, PageSize: maxBlockedNames})
	if err != nil {
		return nil, fmt.Errorf("select blocked releases of media %d: %w", mediaID, err)
	}
	blocked := make([]core.BlockedRelease, 0, len(rows))
	for _, row := range rows {
		blocked = append(blocked, core.BlockedRelease{
			MediaID: mediaID, ReleaseName: row.ReleaseName, Indexer: row.IndexerName, InfoHash: row.InfoHash, GUID: row.Guid,
		})
	}

	return blocked, nil
}

// UnblockRelease takes a release off the blocklist, or returns
// core.ErrBlockedReleaseNotFound.
func (s *Store) UnblockRelease(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteBlockedRelease(ctx, id)
		if err != nil {
			return fmt.Errorf("delete blocked release %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrBlockedReleaseNotFound
		}

		return nil
	})
}

// Grab returns one grab, or core.ErrGrabNotFound.
func (s *Store) Grab(ctx context.Context, id int64) (core.Grab, error) {
	row, err := s.reader().GetGrab(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Grab{}, core.ErrGrabNotFound
	}
	if err != nil {
		return core.Grab{}, fmt.Errorf("select grab %d: %w", id, err)
	}

	return toGrab(row.Grab, row.MediaTitle), nil
}

// UnblockReleases takes releases off the blocklist and returns how many
// there were; an unknown one is passed over.
func (s *Store) UnblockReleases(ctx context.Context, ids []int64) (int, error) {
	deleted := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		deleted = 0
		q := sqlcgen.New(tx)
		for _, id := range ids {
			rows, err := q.DeleteBlockedRelease(ctx, id)
			if err != nil {
				return fmt.Errorf("delete blocked release %d: %w", id, err)
			}
			deleted += int(rows)
		}

		return nil
	})

	return deleted, err
}

// UnblockGrab takes off the blocklist of its media what a failed grab put
// there, found by its name or its download identifier, and returns how many
// entries went.
func (s *Store) UnblockGrab(ctx context.Context, grab core.Grab) (int, error) {
	deleted := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := sqlcgen.New(tx).DeleteBlockedReleasesOfGrab(ctx, sqlcgen.DeleteBlockedReleasesOfGrabParams{
			MediaID: grab.MediaID, ReleaseName: grab.ReleaseName, DownloadID: grab.DownloadID,
		})
		if err != nil {
			return fmt.Errorf("unblock the release of grab %d: %w", grab.ID, err)
		}
		deleted = int(rows)

		return nil
	})

	return deleted, err
}
