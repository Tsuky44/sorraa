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

// maxDownloadClients bounds the list of download clients.
const maxDownloadClients = 100

// CreateDownloadClient stores a download client. Its password is kept as
// given: the caller seals it (ADR 0014).
func (s *Store) CreateDownloadClient(ctx context.Context, client core.DownloadClient) (core.DownloadClient, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertDownloadClient(ctx, sqlcgen.InsertDownloadClientParams{
			Name:           client.Name,
			Kind:           string(client.Kind),
			Url:            client.URL,
			Username:       client.Username,
			Password:       client.Password,
			Enabled:        boolToInt(client.Enabled),
			Priority:       int64(client.Priority),
			MovieCategory:  client.MovieCategory,
			SeriesCategory: client.SeriesCategory,
		})
		if isUniqueViolation(err) {
			return core.ErrDownloadClientExists
		}
		if err != nil {
			return fmt.Errorf("insert download client: %w", err)
		}
		client.ID = id

		return nil
	})
	if err != nil {
		return core.DownloadClient{}, err
	}

	return client, nil
}

// UpdateDownloadClient replaces the settings of a download client.
func (s *Store) UpdateDownloadClient(ctx context.Context, client core.DownloadClient) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateDownloadClient(ctx, sqlcgen.UpdateDownloadClientParams{
			Name:           client.Name,
			Kind:           string(client.Kind),
			Url:            client.URL,
			Username:       client.Username,
			Password:       client.Password,
			Enabled:        boolToInt(client.Enabled),
			Priority:       int64(client.Priority),
			MovieCategory:  client.MovieCategory,
			SeriesCategory: client.SeriesCategory,
			ID:             client.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrDownloadClientExists
		}
		if err != nil {
			return fmt.Errorf("update download client %d: %w", client.ID, err)
		}
		if changed == 0 {
			return core.ErrDownloadClientNotFound
		}

		return nil
	})
}

// DownloadClient returns one download client, or
// core.ErrDownloadClientNotFound.
func (s *Store) DownloadClient(ctx context.Context, id int64) (core.DownloadClient, error) {
	row, err := s.reader().GetDownloadClient(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.DownloadClient{}, core.ErrDownloadClientNotFound
	}
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("select download client %d: %w", id, err)
	}

	return toDownloadClient(row), nil
}

// DownloadClients returns the download clients, the one to use first
// first.
func (s *Store) DownloadClients(ctx context.Context) ([]core.DownloadClient, error) {
	rows, err := s.reader().ListDownloadClients(ctx, maxDownloadClients)
	if err != nil {
		return nil, fmt.Errorf("select download clients: %w", err)
	}

	clients := make([]core.DownloadClient, 0, len(rows))
	for _, row := range rows {
		clients = append(clients, toDownloadClient(row))
	}

	return clients, nil
}

// DeleteDownloadClient forgets a download client; the grabs it was handed
// keep its name.
func (s *Store) DeleteDownloadClient(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteDownloadClient(ctx, id)
		if err != nil {
			return fmt.Errorf("delete download client %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrDownloadClientNotFound
		}

		return nil
	})
}

func toDownloadClient(row sqlcgen.DownloadClient) core.DownloadClient {
	return core.DownloadClient{
		ID:             row.ID,
		Name:           row.Name,
		Kind:           core.DownloadClientKind(row.Kind),
		URL:            row.Url,
		Username:       row.Username,
		Password:       row.Password,
		Enabled:        row.Enabled != 0,
		Priority:       int(row.Priority),
		MovieCategory:  row.MovieCategory,
		SeriesCategory: row.SeriesCategory,
	}
}

// CreateGrab records a release handed to a download client. It returns
// core.ErrMediaNotFound when the media is gone meanwhile.
func (s *Store) CreateGrab(ctx context.Context, grab core.Grab) (core.Grab, error) {
	grab.GrabbedAt = time.Unix(grab.GrabbedAt.Unix(), 0).UTC()
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertGrab(ctx, sqlcgen.InsertGrabParams{
			MediaID:            grab.MediaID,
			UnitID:             sql.NullInt64{Int64: grab.UnitID, Valid: grab.UnitID != 0},
			VersionID:          grab.VersionID,
			IndexerID:          grab.IndexerID,
			IndexerName:        grab.Indexer,
			DownloadClientID:   grab.DownloadClientID,
			DownloadClientName: grab.DownloadClient,
			ReleaseName:        grab.ReleaseName,
			Guid:               grab.GUID,
			Protocol:           string(grab.Protocol),
			Size:               grab.Size,
			DownloadID:         grab.DownloadID,
			Status:             string(grab.Status),
			GrabbedAt:          grab.GrabbedAt.Unix(),
		})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert grab: %w", err)
		}
		grab.ID = id

		return nil
	})
	if err != nil {
		return core.Grab{}, err
	}

	return grab, nil
}

// Grabs returns at most limit grabs, the latest first, older than the grab
// beforeID (0: from the latest); mediaID 0 means of every media.
func (s *Store) Grabs(ctx context.Context, mediaID, beforeID int64, limit int) ([]core.Grab, error) {
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}

	var (
		rows []sqlcgen.Grab
		err  error
	)
	if mediaID == 0 {
		rows, err = s.reader().ListGrabs(ctx, sqlcgen.ListGrabsParams{BeforeID: beforeID, PageSize: int64(limit)})
	} else {
		rows, err = s.reader().ListGrabsByMedia(ctx, sqlcgen.ListGrabsByMediaParams{MediaID: mediaID, BeforeID: beforeID, PageSize: int64(limit)})
	}
	if err != nil {
		return nil, fmt.Errorf("select grabs: %w", err)
	}

	grabs := make([]core.Grab, 0, len(rows))
	for _, row := range rows {
		grabs = append(grabs, core.Grab{
			ID:               row.ID,
			MediaID:          row.MediaID,
			UnitID:           row.UnitID.Int64,
			VersionID:        row.VersionID,
			IndexerID:        row.IndexerID,
			Indexer:          row.IndexerName,
			DownloadClientID: row.DownloadClientID,
			DownloadClient:   row.DownloadClientName,
			ReleaseName:      row.ReleaseName,
			GUID:             row.Guid,
			Protocol:         core.DownloadProtocol(row.Protocol),
			Size:             row.Size,
			DownloadID:       row.DownloadID,
			Status:           core.GrabStatus(row.Status),
			GrabbedAt:        time.Unix(row.GrabbedAt, 0).UTC(),
		})
	}

	return grabs, nil
}
