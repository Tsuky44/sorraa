package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// unitSeparator stands between the values of a list criterion of the
// activity as its query reads them (ADR 0044); a name cannot hold it
// (core.ActivityCriteria.Validate).
const unitSeparator = "\x1f"

// joinValues writes a list criterion for the queries of the activity: each
// value between two separators, "" for an empty list, which keeps all.
func joinValues[T ~string](values []T) string {
	if len(values) == 0 {
		return ""
	}

	return unitSeparator + strings.Join(texts(values), unitSeparator) + unitSeparator
}

// searchText is the search of the criteria as the queries compare it: in
// lower case, as SQLite's lower writes the columns.
func searchText(search string) string {
	return strings.ToLower(strings.TrimSpace(search))
}

// ListActivityFilters returns the saved filters of a tab of the activity,
// or of every tab for "", by tab then by name.
func (s *Store) ListActivityFilters(ctx context.Context, tab core.ActivityTab) ([]core.ActivityFilter, error) {
	rows, err := s.reader().ListActivityFilters(ctx, sqlcgen.ListActivityFiltersParams{Tab: string(tab), PageSize: maxActivityFilters})
	if err != nil {
		return nil, fmt.Errorf("select activity filters: %w", err)
	}
	filters := make([]core.ActivityFilter, 0, len(rows))
	for _, row := range rows {
		filter, err := toActivityFilter(row)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	return filters, nil
}

// AddActivityFilter saves a filter and returns it with its id; a name
// another filter of the tab has, whatever the case, is
// core.ErrActivityFilterExists.
func (s *Store) AddActivityFilter(ctx context.Context, filter core.ActivityFilter) (core.ActivityFilter, error) {
	criteria, err := encodeActivityCriteria(filter.Criteria)
	if err != nil {
		return core.ActivityFilter{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := activityNameIsFree(ctx, q, filter, 0); err != nil {
			return err
		}
		id, err := q.InsertActivityFilter(ctx, sqlcgen.InsertActivityFilterParams{Tab: string(filter.Tab), Name: filter.Name, Criteria: criteria})
		if isUniqueViolation(err) {
			return core.ErrActivityFilterExists
		}
		if err != nil {
			return fmt.Errorf("insert activity filter: %w", err)
		}
		filter.ID = id

		return nil
	})

	return filter, err
}

// ReplaceActivityFilter changes the tab, the name and the criteria of a
// saved filter.
func (s *Store) ReplaceActivityFilter(ctx context.Context, filter core.ActivityFilter) (core.ActivityFilter, error) {
	criteria, err := encodeActivityCriteria(filter.Criteria)
	if err != nil {
		return core.ActivityFilter{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := activityNameIsFree(ctx, q, filter, filter.ID); err != nil {
			return err
		}
		changed, err := q.UpdateActivityFilter(ctx, sqlcgen.UpdateActivityFilterParams{
			Tab: string(filter.Tab), Name: filter.Name, Criteria: criteria, ID: filter.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrActivityFilterExists
		}
		if err != nil {
			return fmt.Errorf("update activity filter %d: %w", filter.ID, err)
		}
		if changed == 0 {
			return core.ErrActivityFilterNotFound
		}

		return nil
	})

	return filter, err
}

// RemoveActivityFilter forgets a saved filter.
func (s *Store) RemoveActivityFilter(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).DeleteActivityFilter(ctx, id)
		if err != nil {
			return fmt.Errorf("delete activity filter %d: %w", id, err)
		}
		if changed == 0 {
			return core.ErrActivityFilterNotFound
		}

		return nil
	})
}

// activityNameIsFree returns core.ErrActivityFilterExists when a filter of
// the same tab other than the one of id has the name, whatever the case:
// the NOCASE collation folds ASCII letters only.
func activityNameIsFree(ctx context.Context, q *sqlcgen.Queries, filter core.ActivityFilter, id int64) error {
	rows, err := q.ListActivityFilters(ctx, sqlcgen.ListActivityFiltersParams{Tab: string(filter.Tab), PageSize: maxActivityFilters})
	if err != nil {
		return fmt.Errorf("select activity filters: %w", err)
	}
	for _, row := range rows {
		if row.ID != id && strings.EqualFold(row.Name, filter.Name) {
			return core.ErrActivityFilterExists
		}
	}

	return nil
}

// maxActivityFilters bounds the listing of the saved filters.
const maxActivityFilters = 200

func toActivityFilter(row sqlcgen.ActivityFilter) (core.ActivityFilter, error) {
	criteria, err := decodeActivityCriteria(row.Criteria)
	if err != nil {
		return core.ActivityFilter{}, fmt.Errorf("activity filter %d: %w", row.ID, err)
	}

	return core.ActivityFilter{ID: row.ID, Tab: core.ActivityTab(row.Tab), Name: row.Name, Criteria: criteria}, nil
}

// activityRecord is how the criteria of a saved filter of the activity are
// written in the database: a format of the store's own, so that renaming a
// field of core.ActivityCriteria changes nothing stored. Absent fields keep
// all.
type activityRecord struct {
	Search          string   `json:"q,omitempty"`
	EventKinds      []string `json:"kind,omitempty"`
	GrabStatuses    []string `json:"status,omitempty"`
	MediaKind       string   `json:"mediaKind,omitempty"`
	Indexers        []string `json:"indexer,omitempty"`
	DownloadClients []string `json:"downloadClient,omitempty"`
	// Since and Until are Unix seconds, 0 for no bound.
	Since      int64 `json:"since,omitempty"`
	Until      int64 `json:"until,omitempty"`
	WithinDays int   `json:"withinDays,omitempty"`
}

func encodeActivityCriteria(criteria core.ActivityCriteria) (string, error) {
	encoded, err := json.Marshal(activityRecord{
		Search:          criteria.Search,
		EventKinds:      texts(criteria.EventKinds),
		GrabStatuses:    texts(criteria.GrabStatuses),
		MediaKind:       string(criteria.MediaKind),
		Indexers:        criteria.Indexers,
		DownloadClients: criteria.DownloadClients,
		Since:           unixOrZero(criteria.Since),
		Until:           unixOrZero(criteria.Until),
		WithinDays:      criteria.WithinDays,
	})
	if err != nil {
		return "", fmt.Errorf("encode criteria: %w", err)
	}

	return string(encoded), nil
}

func decodeActivityCriteria(encoded string) (core.ActivityCriteria, error) {
	var record activityRecord
	if err := json.Unmarshal([]byte(encoded), &record); err != nil {
		return core.ActivityCriteria{}, fmt.Errorf("decode criteria: %w", err)
	}

	return core.ActivityCriteria{
		Search:          record.Search,
		EventKinds:      typed[core.EventKind](record.EventKinds),
		GrabStatuses:    typed[core.GrabStatus](record.GrabStatuses),
		MediaKind:       core.MediaKind(record.MediaKind),
		Indexers:        record.Indexers,
		DownloadClients: record.DownloadClients,
		Since:           timeOrZero(record.Since),
		Until:           timeOrZero(record.Until),
		WithinDays:      record.WithinDays,
	}, nil
}
