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
			Name:               client.Name,
			Kind:               string(client.Kind),
			Url:                client.URL,
			Username:           client.Username,
			Password:           client.Password,
			Enabled:            boolToInt(client.Enabled),
			Priority:           int64(client.Priority),
			MovieCategory:      client.MovieCategory,
			SeriesCategory:     client.SeriesCategory,
			MaxActiveDownloads: int64(client.MaxActiveDownloads),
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
			Name:               client.Name,
			Kind:               string(client.Kind),
			Url:                client.URL,
			Username:           client.Username,
			Password:           client.Password,
			Enabled:            boolToInt(client.Enabled),
			Priority:           int64(client.Priority),
			MovieCategory:      client.MovieCategory,
			SeriesCategory:     client.SeriesCategory,
			MaxActiveDownloads: int64(client.MaxActiveDownloads),
			ID:                 client.ID,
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
		ID:                 row.ID,
		Name:               row.Name,
		Kind:               core.DownloadClientKind(row.Kind),
		URL:                row.Url,
		Username:           row.Username,
		Password:           row.Password,
		Enabled:            row.Enabled != 0,
		Priority:           int(row.Priority),
		MovieCategory:      row.MovieCategory,
		SeriesCategory:     row.SeriesCategory,
		MaxActiveDownloads: int(row.MaxActiveDownloads),
	}
}

// DownloadsUnderWay counts the downloads a client has under way: sent,
// queued in the client or downloading (ADR 0055).
func (s *Store) DownloadsUnderWay(ctx context.Context, clientID int64) (int, error) {
	count, err := s.reader().CountDownloadsUnderWay(ctx, clientID)
	if err != nil {
		return 0, fmt.Errorf("count the downloads under way of client %d: %w", clientID, err)
	}

	return int(count), nil
}

// DownloadLoads returns the downloads under way of each enabled client that
// has a limit, the one used first first (ADR 0055).
func (s *Store) DownloadLoads(ctx context.Context) ([]core.DownloadLoad, error) {
	rows, err := s.reader().ListDownloadLoads(ctx, maxDownloadClients)
	if err != nil {
		return nil, fmt.Errorf("select the downloads under way: %w", err)
	}
	loads := make([]core.DownloadLoad, 0, len(rows))
	for _, row := range rows {
		loads = append(loads, core.DownloadLoad{ClientID: row.ID, Client: row.Name, UnderWay: int(row.UnderWay), Limit: int(row.MaxActiveDownloads)})
	}

	return loads, nil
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
			StatusSince:        grab.GrabbedAt.Unix(),
			RequestedAt:        unixOrZero(grab.RequestedAt),
		})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert grab: %w", err)
		}
		grab.ID, grab.StatusSince = id, grab.GrabbedAt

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
		BeforeID:  beforeID,
		MediaID:   selection.MediaID,
		Scope:     joinValues(selection.GrabScope()),
		Statuses:  joinValues(c.GrabStatuses),
		MediaKind: string(c.MediaKind),
		Indexers:  joinValues(c.Indexers),
		Clients:   joinValues(c.DownloadClients),
		Since:     unixOrZero(c.Since),
		Until:     unixOrZero(c.Until),
		Search:    searchText(c.Search),
		PageSize:  int64(limit),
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
		MediaID:   selection.MediaID,
		Scope:     joinValues(selection.GrabScope()),
		MediaKind: string(c.MediaKind),
		Indexers:  joinValues(c.Indexers),
		Clients:   joinValues(c.DownloadClients),
		Since:     unixOrZero(c.Since),
		Until:     unixOrZero(c.Until),
		Search:    searchText(c.Search),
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
		StatusSince:      timeOrZero(grab.StatusSince),
		DownloadedAt:     timeOrZero(grab.DownloadedAt),
		ImportStartedAt:  timeOrZero(grab.ImportStartedAt),
		RequestedAt:      timeOrZero(grab.RequestedAt),
		RelaunchedAt:     timeOrZero(grab.RelaunchedAt),
		ClientDetail:     core.ClientDetail(grab.ClientDetail),
		Swarm:            toSwarm(grab),
		LastActivity:     timeOrZero(grab.LastActivityAt),
		Import: core.ImportProgress{
			Files: int(grab.ImportFiles), FilesDone: int(grab.ImportFilesDone),
			Bytes: grab.ImportBytes, BytesDone: grab.ImportBytesDone, Current: grab.ImportCurrent,
		},
		ImportFailure: core.ImportFailure(grab.ImportFailure),
		Choice:        decodeChoice(grab.Choice),
	}
}

// toSwarm reads what the client said of the sources: -1 is what it did not
// count, and a swarm of which nothing is counted is not known.
func toSwarm(grab sqlcgen.Grab) core.Swarm {
	swarm := core.Swarm{
		Seeds: int(grab.Seeds), SwarmSeeds: int(grab.SwarmSeeds), Peers: int(grab.Peers), Availability: grab.Availability,
	}
	swarm.Known = swarm.Seeds >= 0 || swarm.SwarmSeeds >= 0 || swarm.Peers >= 0 || swarm.Availability >= 0
	if !swarm.Known {
		return core.Swarm{}
	}

	return swarm
}

// swarmColumns is the reverse of toSwarm: -1 for each count of a swarm not
// known.
func swarmColumns(swarm core.Swarm) (seeds, swarmSeeds, peers int64, availability float64) {
	if !swarm.Known {
		return -1, -1, -1, -1
	}

	return int64(swarm.Seeds), int64(swarm.SwarmSeeds), int64(swarm.Peers), swarm.Availability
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

// RelaunchGrab records that the user of a stuck grab asked for another
// release at at (ADR 0066); core.ErrGrabNotFound for an unknown grab.
func (s *Store) RelaunchGrab(ctx context.Context, id int64, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		updated, err := sqlcgen.New(tx).UpdateGrabRelaunched(ctx, sqlcgen.UpdateGrabRelaunchedParams{RelaunchedAt: at.Unix(), ID: id})
		if err != nil {
			return fmt.Errorf("relaunch grab %d: %w", id, err)
		}
		if updated == 0 {
			return core.ErrGrabNotFound
		}

		return nil
	})
}

// StartGrabImport records when the import of a grab begins to place files: an
// import that goes on after a restart keeps the start it had.
func (s *Store) StartGrabImport(ctx context.Context, grabID int64, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := sqlcgen.New(tx).UpdateGrabImportStarted(ctx, sqlcgen.UpdateGrabImportStartedParams{At: at.Unix(), ID: grabID}); err != nil {
			return fmt.Errorf("start the import of grab %d: %w", grabID, err)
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
// that is gone meanwhile is left gone. A change of status moves its
// StatusSince to its UpdatedAt (ADR 0054), and the first completion of its
// download sets its DownloadedAt to it (ADR 0064).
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
			seeds, swarmSeeds, peers, availability := swarmColumns(grab.Swarm)
			_, err := queries.UpdateGrabState(ctx, sqlcgen.UpdateGrabStateParams{
				Status:         string(grab.Status),
				ChangedAt:      unixOrZero(grab.UpdatedAt),
				Progress:       grab.Progress,
				LeftBytes:      grab.Left,
				Speed:          grab.Speed,
				EtaSeconds:     int64(grab.ETA / time.Second),
				DownloadPath:   grab.DownloadPath,
				Message:        grab.Message,
				UpdatedAt:      unixOrZero(grab.UpdatedAt),
				ClientDetail:   string(grab.ClientDetail),
				Seeds:          seeds,
				SwarmSeeds:     swarmSeeds,
				Peers:          peers,
				Availability:   availability,
				LastActivityAt: unixOrZero(grab.LastActivity),
				ImportFailure:  string(grab.ImportFailure),
				ID:             grab.ID,
			})
			if err != nil {
				return fmt.Errorf("update grab %d: %w", grab.ID, err)
			}
		}

		return nil
	})
}
