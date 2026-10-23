package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// DeleteMedia removes a media from the library with everything that hangs
// from it. It returns core.ErrMediaNotFound for an unknown media.
func (s *Store) DeleteMedia(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteMedia(ctx, id)
		if err != nil {
			return fmt.Errorf("delete media %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrMediaNotFound
		}

		return nil
	})
}

// DeleteMediaFile forgets a file of a media; the file on disk is the
// caller's business.
func (s *Store) DeleteMediaFile(ctx context.Context, mediaID, fileID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := sqlcgen.New(tx).DeleteMediaFile(ctx, sqlcgen.DeleteMediaFileParams{ID: fileID, MediaID: mediaID}); err != nil {
			return fmt.Errorf("delete file %d: %w", fileID, err)
		}

		return nil
	})
}

// RemoveRequestSeasons takes seasons out of a request, which goes with its
// last season. It returns core.ErrRequestNotFound for an unknown request.
func (s *Store) RemoveRequestSeasons(ctx context.Context, id int64, seasons []int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		for _, season := range seasons {
			if _, err := q.DeleteRequestSeason(ctx, sqlcgen.DeleteRequestSeasonParams{RequestID: id, SeasonNumber: int64(season)}); err != nil {
				return fmt.Errorf("delete season %d of request %d: %w", season, id, err)
			}
		}
		left, err := q.CountRequestSeasons(ctx, id)
		if err != nil {
			return fmt.Errorf("count seasons of request %d: %w", id, err)
		}
		if left > 0 {
			return nil
		}
		deleted, err := q.DeleteRequest(ctx, id)
		if err != nil {
			return fmt.Errorf("delete request %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrRequestNotFound
		}

		return nil
	})
}
