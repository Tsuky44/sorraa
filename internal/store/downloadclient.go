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
	choice, err := encodeChoice(grab.Choice)
	if err != nil {
		return core.Grab{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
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
			Choice:             choice,
		})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert grab: %w", err)
		}
		grab.ID = id

		// What was waited for is taken: the delay of the unit is over
		// (ADR 0035).
		err = sqlcgen.New(tx).ForgetSightings(ctx, sqlcgen.ForgetSightingsParams{MediaID: grab.MediaID, VersionID: grab.VersionID, UnitID: grab.UnitID})
		if err != nil {
			return fmt.Errorf("forget the sightings of unit %d: %w", grab.UnitID, err)
		}

		return nil
	})
	if err != nil {
		return core.Grab{}, err
	}

	return grab, nil
}

// Grabs returns at most limit grabs, the latest first, older than the grab
// beforeID (0: from the latest). mediaID 0 means of every media; activeOnly
// keeps those still followed in their download client.
func (s *Store) Grabs(ctx context.Context, mediaID, beforeID int64, activeOnly bool, limit int) ([]core.Grab, error) {
	return s.FindGrabs(ctx, core.ActivitySelection{MediaID: mediaID, Active: activeOnly}, beforeID, limit)
}

// FindGrabs returns at most limit grabs the selection keeps, the latest
// first, older than the grab beforeID (0: from the latest). Its criteria
// are read as they are: WithinDays is for core.ActivityCriteria.At.
func (s *Store) FindGrabs(ctx context.Context, selection core.ActivitySelection, beforeID int64, limit int) ([]core.Grab, error) {
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	c := selection.Criteria
	rows, err := s.reader().ListGrabs(ctx, sqlcgen.ListGrabsParams{
		BeforeID:   beforeID,
		MediaID:    selection.MediaID,
		ActiveOnly: boolToInt(selection.Active),
		EndedOnly:  boolToInt(selection.Ended),
		Statuses:   joinValues(c.GrabStatuses),
		MediaKind:  string(c.MediaKind),
		Indexers:   joinValues(c.Indexers),
		Clients:    joinValues(c.DownloadClients),
		Since:      unixOrZero(c.Since),
		Until:      unixOrZero(c.Until),
		Search:     searchText(c.Search),
		PageSize:   int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select grabs: %w", err)
	}

	grabs := make([]core.Grab, 0, len(rows))
	for _, row := range rows {
		grabs = append(grabs, toGrab(row.Grab, row.MediaTitle))
	}

	return grabs, nil
}

// CountGrabStatuses returns how many grabs each status holds under the
// selection, whatever statuses its criteria ask for; a status with none is
// left out.
func (s *Store) CountGrabStatuses(ctx context.Context, selection core.ActivitySelection) (map[core.GrabStatus]int, error) {
	c := selection.Criteria
	rows, err := s.reader().CountGrabStatuses(ctx, sqlcgen.CountGrabStatusesParams{
		MediaID:    selection.MediaID,
		ActiveOnly: boolToInt(selection.Active),
		EndedOnly:  boolToInt(selection.Ended),
		MediaKind:  string(c.MediaKind),
		Indexers:   joinValues(c.Indexers),
		Clients:    joinValues(c.DownloadClients),
		Since:      unixOrZero(c.Since),
		Until:      unixOrZero(c.Until),
		Search:     searchText(c.Search),
	})
	if err != nil {
		return nil, fmt.Errorf("count grabs: %w", err)
	}
	counts := make(map[core.GrabStatus]int, len(rows))
	for _, row := range rows {
		counts[core.GrabStatus(row.Status)] = int(row.Grabs)
	}

	return counts, nil
}

func toGrab(grab sqlcgen.Grab, mediaTitle string) core.Grab {
	return core.Grab{
		ID:               grab.ID,
		MediaID:          grab.MediaID,
		MediaTitle:       mediaTitle,
		UnitID:           grab.UnitID.Int64,
		VersionID:        grab.VersionID,
		IndexerID:        grab.IndexerID,
		Indexer:          grab.IndexerName,
		DownloadClientID: grab.DownloadClientID,
		DownloadClient:   grab.DownloadClientName,
		ReleaseName:      grab.ReleaseName,
		GUID:             grab.Guid,
		Protocol:         core.DownloadProtocol(grab.Protocol),
		Size:             grab.Size,
		DownloadID:       grab.DownloadID,
		Status:           core.GrabStatus(grab.Status),
		GrabbedAt:        time.Unix(grab.GrabbedAt, 0).UTC(),
		Progress:         grab.Progress,
		Left:             grab.LeftBytes,
		Speed:            grab.Speed,
		ETA:              time.Duration(grab.EtaSeconds) * time.Second,
		DownloadPath:     grab.DownloadPath,
		Message:          grab.Message,
		UpdatedAt:        timeOrZero(grab.UpdatedAt),
		Import: core.ImportProgress{
			Files: int(grab.ImportFiles), FilesDone: int(grab.ImportFilesDone),
			Bytes: grab.ImportBytes, BytesDone: grab.ImportBytesDone, Current: grab.ImportCurrent,
		},
		Choice: decodeChoice(grab.Choice),
	}
}

// ForgetGrab removes a grab, or returns core.ErrGrabNotFound. Its events
// stay in the history (ADR 0039).
func (s *Store) ForgetGrab(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteGrab(ctx, id)
		if err != nil {
			return fmt.Errorf("delete grab %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrGrabNotFound
		}

		return nil
	})
}

// SaveImportProgress records how far the import of a grab has come.
func (s *Store) SaveImportProgress(ctx context.Context, grabID int64, progress core.ImportProgress) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := sqlcgen.New(tx).UpdateGrabImport(ctx, sqlcgen.UpdateGrabImportParams{
			ImportFiles: int64(progress.Files), ImportFilesDone: int64(progress.FilesDone),
			ImportBytes: progress.Bytes, ImportBytesDone: progress.BytesDone, ImportCurrent: progress.Current,
			ID: grabID,
		})
		if err != nil {
			return fmt.Errorf("save import progress of grab %d: %w", grabID, err)
		}

		return nil
	})
}

// UpdateGrabState records what the download client says of a grab. A grab
// that is gone meanwhile is left gone.
func (s *Store) UpdateGrabState(ctx context.Context, grab core.Grab) error {
	return s.UpdateGrabStates(ctx, []core.Grab{grab})
}

// UpdateGrabStates records what the download client says of several grabs,
// in one transaction: a pass over a queue of hundreds is one commit, not one
// per grab. A grab that is gone meanwhile is left gone.
func (s *Store) UpdateGrabStates(ctx context.Context, grabs []core.Grab) error {
	if len(grabs) == 0 {
		return nil
	}

	return s.inTx(ctx, func(tx *sql.Tx) error {
		queries := sqlcgen.New(tx)
		for _, grab := range grabs {
			_, err := queries.UpdateGrabState(ctx, sqlcgen.UpdateGrabStateParams{
				Status:       string(grab.Status),
				Progress:     grab.Progress,
				LeftBytes:    grab.Left,
				Speed:        grab.Speed,
				EtaSeconds:   int64(grab.ETA / time.Second),
				DownloadPath: grab.DownloadPath,
				Message:      grab.Message,
				UpdatedAt:    unixOrZero(grab.UpdatedAt),
				ID:           grab.ID,
			})
			if err != nil {
				return fmt.Errorf("update grab %d: %w", grab.ID, err)
			}
		}

		return nil
	})
}
