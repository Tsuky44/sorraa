package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// LibraryRevision returns the number the database moves with every change
// of what MediaSummaries reads (ADR 0044): two equal numbers mean equal
// summaries for the same day. MediaSummariesSince says which media moved it
// (ADR 0049).
func (s *Store) LibraryRevision(ctx context.Context) (int64, error) {
	revision, err := s.reader().GetLibraryRevision(ctx)
	if err != nil {
		return 0, fmt.Errorf("select library revision: %w", err)
	}

	return revision, nil
}

// MediaSummaries returns a summary of every media of the library, by id,
// its units counted as out when released on the day of now or before
// (ADR 0040). What depends on the quality profiles is left for
// core.MediaSummary.WithProfiles. The reads share one snapshot.
func (s *Store) MediaSummaries(ctx context.Context, now time.Time) ([]core.MediaSummary, error) {
	tx, err := s.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin summaries: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	return readSummaries(ctx, sqlcgen.New(tx), now, everyMedia)
}

// MediaSummariesSince returns what changed in the library since a revision
// (ADR 0049): the media changed, and the summaries of those of them still
// in the library, read as MediaSummaries reads them. All says a change
// touched every media, a quality profile: the summaries are then to be
// read again whole, and none is returned. The reads share one snapshot.
func (s *Store) MediaSummariesSince(ctx context.Context, now time.Time, revision int64) (core.LibraryChanges, error) {
	tx, err := s.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return core.LibraryChanges{}, fmt.Errorf("begin summaries: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)

	changed, err := q.ListLibraryChanges(ctx, revision)
	if err != nil {
		return core.LibraryChanges{}, fmt.Errorf("select library changes: %w", err)
	}
	if slices.Contains(changed, 0) {
		return core.LibraryChanges{All: true}, nil
	}
	changes := core.LibraryChanges{MediaIDs: changed}
	if len(changed) == 0 {
		return changes, nil
	}
	if changes.Summaries, err = readSummaries(ctx, q, now, revision); err != nil {
		return core.LibraryChanges{}, err
	}

	return changes, nil
}

// everyMedia is the since of the summary reads that reads every media.
const everyMedia = -1

// readSummaries reads the summaries of the media changed since a revision
// of the library, or of every media for everyMedia.
func readSummaries(ctx context.Context, q *sqlcgen.Queries, now time.Time, since int64) ([]core.MediaSummary, error) {
	rows, err := q.ListMediaSummaryRows(ctx, since)
	if err != nil {
		return nil, fmt.Errorf("select media: %w", err)
	}
	summaries := make([]core.MediaSummary, 0, len(rows))
	index := make(map[int64]int, len(rows))
	for _, row := range rows {
		index[row.ID] = len(summaries)
		summaries = append(summaries, core.MediaSummary{
			MediaID:          row.ID,
			Kind:             core.MediaKind(row.Kind),
			Title:            row.Title,
			OriginalTitle:    row.OriginalTitle,
			Year:             int(row.Year),
			OriginalLanguage: row.OriginalLanguage,
			RuntimeMinutes:   int(row.RuntimeMinutes),
			Monitored:        row.Monitored != 0,
			AddedAt:          time.Unix(row.AddedAt, 0).UTC(),
			TMDBID:           row.TmdbID,
			TVDBID:           row.TvdbID,
			IMDBID:           row.ImdbID,
			Overview:         row.Overview,
			PosterPath:       row.PosterPath,
			SeriesStatus:     core.SeriesStatus(row.SeriesStatus),
		})
	}
	// at returns the summary of a media, or nil for one added between two
	// reads of the snapshot, which cannot happen in a transaction but costs
	// nothing to guard.
	at := func(mediaID int64) *core.MediaSummary {
		if i, ok := index[mediaID]; ok {
			return &summaries[i]
		}

		return nil
	}

	if err := summarizeVersions(ctx, q, since, at); err != nil {
		return nil, err
	}
	if err := summarizeUnits(ctx, q, now, since, at); err != nil {
		return nil, err
	}
	if err := summarizeFiles(ctx, q, since, at); err != nil {
		return nil, err
	}
	for i := range summaries {
		slices.Sort(summaries[i].AudioLanguages)
	}

	return summaries, nil
}

func summarizeVersions(ctx context.Context, q *sqlcgen.Queries, since int64, at func(int64) *core.MediaSummary) error {
	versions, err := q.ListVersionSummaryRows(ctx, since)
	if err != nil {
		return fmt.Errorf("select versions: %w", err)
	}
	for _, version := range versions {
		if summary := at(version.MediaID); summary != nil {
			summary.Versions = append(summary.Versions, core.VersionSummary{
				ID:               version.ID,
				Name:             version.Name,
				RootFolderID:     version.RootFolderID.Int64,
				QualityProfileID: version.QualityProfileID.Int64,
			})
		}
	}

	return nil
}

func summarizeUnits(ctx context.Context, q *sqlcgen.Queries, now time.Time, since int64, at func(int64) *core.MediaSummary) error {
	units, err := q.ListUnitSummaryRows(ctx, sqlcgen.ListUnitSummaryRowsParams{Today: now.UTC().Format(dateLayout), Since: since})
	if err != nil {
		return fmt.Errorf("select units: %w", err)
	}
	for _, row := range units {
		summary := at(row.MediaID)
		if summary == nil {
			continue
		}
		next, err := parseDate(row.NextRelease)
		if err != nil {
			return fmt.Errorf("media %d: %w", row.MediaID, err)
		}
		last, err := parseDate(row.LastRelease)
		if err != nil {
			return fmt.Errorf("media %d: %w", row.MediaID, err)
		}
		summary.Seasons, summary.Units = int(row.Seasons), int(row.Units)
		summary.Released, summary.Held = int(row.Released), int(row.Held)
		summary.NextRelease, summary.LastRelease = next, last
	}

	return nil
}

func summarizeFiles(ctx context.Context, q *sqlcgen.Queries, since int64, at func(int64) *core.MediaSummary) error {
	groups, err := q.ListFileSummaryRows(ctx, since)
	if err != nil {
		return fmt.Errorf("select files: %w", err)
	}
	for _, group := range groups {
		if summary := at(group.MediaID); summary != nil {
			summary.FileGroups = append(summary.FileGroups, core.FileGroup{
				VersionID: group.VersionID,
				Quality:   core.Quality(group.Quality),
				Units:     int(group.Units),
				Files:     int(group.Files),
				Size:      group.Size,
			})
		}
	}

	languages, err := q.ListFileLanguageRows(ctx, since)
	if err != nil {
		return fmt.Errorf("select file languages: %w", err)
	}
	for _, row := range languages {
		summary := at(row.MediaID)
		if summary == nil {
			continue
		}
		for _, code := range strings.Split(row.Languages, ",") {
			// "multi" says a release named several languages without
			// saying which: it is no language of its own.
			if code = strings.TrimSpace(code); code != "" && code != "multi" && !slices.Contains(summary.AudioLanguages, code) {
				summary.AudioLanguages = append(summary.AudioLanguages, code)
			}
		}
	}

	return nil
}

// ListLibraryFilters returns the saved filters of the library, by name.
func (s *Store) ListLibraryFilters(ctx context.Context) ([]core.LibraryFilter, error) {
	rows, err := s.reader().ListLibraryFilters(ctx, maxLibraryFilters)
	if err != nil {
		return nil, fmt.Errorf("select library filters: %w", err)
	}
	filters := make([]core.LibraryFilter, 0, len(rows))
	for _, row := range rows {
		filter, err := toLibraryFilter(row)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	return filters, nil
}

// LibraryFilter returns one saved filter, or core.ErrLibraryFilterNotFound.
func (s *Store) LibraryFilter(ctx context.Context, id int64) (core.LibraryFilter, error) {
	row, err := s.reader().GetLibraryFilter(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.LibraryFilter{}, core.ErrLibraryFilterNotFound
	}
	if err != nil {
		return core.LibraryFilter{}, fmt.Errorf("select library filter %d: %w", id, err)
	}

	return toLibraryFilter(row)
}

// AddLibraryFilter saves a filter and returns it with its id; a name
// another filter has, whatever the case, is core.ErrLibraryFilterExists.
func (s *Store) AddLibraryFilter(ctx context.Context, filter core.LibraryFilter) (core.LibraryFilter, error) {
	criteria, err := encodeCriteria(filter.Criteria)
	if err != nil {
		return core.LibraryFilter{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := nameIsFree(ctx, q, filter.Name, 0); err != nil {
			return err
		}
		id, err := q.InsertLibraryFilter(ctx, sqlcgen.InsertLibraryFilterParams{Name: filter.Name, Criteria: criteria})
		if isUniqueViolation(err) {
			return core.ErrLibraryFilterExists
		}
		if err != nil {
			return fmt.Errorf("insert library filter: %w", err)
		}
		filter.ID = id

		return nil
	})

	return filter, err
}

// ReplaceLibraryFilter changes the name and the criteria of a saved filter.
func (s *Store) ReplaceLibraryFilter(ctx context.Context, filter core.LibraryFilter) (core.LibraryFilter, error) {
	criteria, err := encodeCriteria(filter.Criteria)
	if err != nil {
		return core.LibraryFilter{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := nameIsFree(ctx, q, filter.Name, filter.ID); err != nil {
			return err
		}
		changed, err := q.UpdateLibraryFilter(ctx, sqlcgen.UpdateLibraryFilterParams{
			Name: filter.Name, Criteria: criteria, ID: filter.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrLibraryFilterExists
		}
		if err != nil {
			return fmt.Errorf("update library filter %d: %w", filter.ID, err)
		}
		if changed == 0 {
			return core.ErrLibraryFilterNotFound
		}

		return nil
	})

	return filter, err
}

// RemoveLibraryFilter forgets a saved filter.
func (s *Store) RemoveLibraryFilter(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).DeleteLibraryFilter(ctx, id)
		if err != nil {
			return fmt.Errorf("delete library filter %d: %w", id, err)
		}
		if changed == 0 {
			return core.ErrLibraryFilterNotFound
		}

		return nil
	})
}

// nameIsFree returns core.ErrLibraryFilterExists when a filter other than
// the one of id has the name, whatever the case: the NOCASE collation of
// SQLite folds ASCII letters only, "Séries" and "SÉRIES" being two names to
// it.
func nameIsFree(ctx context.Context, q *sqlcgen.Queries, name string, id int64) error {
	rows, err := q.ListLibraryFilters(ctx, maxLibraryFilters)
	if err != nil {
		return fmt.Errorf("select library filters: %w", err)
	}
	for _, row := range rows {
		if row.ID != id && strings.EqualFold(row.Name, name) {
			return core.ErrLibraryFilterExists
		}
	}

	return nil
}

// maxLibraryFilters bounds the listing of the saved filters.
const maxLibraryFilters = 200

func toLibraryFilter(row sqlcgen.LibraryFilter) (core.LibraryFilter, error) {
	criteria, err := decodeCriteria(row.Criteria)
	if err != nil {
		return core.LibraryFilter{}, fmt.Errorf("library filter %d: %w", row.ID, err)
	}

	return core.LibraryFilter{ID: row.ID, Name: row.Name, Criteria: criteria}, nil
}

// criteriaRecord is how the criteria of a saved filter are written in the
// database: a format of the store's own, so that renaming a field of
// core.LibraryCriteria changes nothing stored. Absent fields keep all.
type criteriaRecord struct {
	Kind              string   `json:"kind,omitempty"`
	Search            string   `json:"q,omitempty"`
	Monitored         *bool    `json:"monitored,omitempty"`
	States            []string `json:"state,omitempty"`
	QualityProfileIDs []int64  `json:"qualityProfileId,omitempty"`
	Qualities         []string `json:"quality,omitempty"`
	RootFolderIDs     []int64  `json:"rootFolderId,omitempty"`
	SizeMin           *int64   `json:"sizeMin,omitempty"`
	SizeMax           *int64   `json:"sizeMax,omitempty"`
	YearFrom          int      `json:"yearFrom,omitempty"`
	YearTo            int      `json:"yearTo,omitempty"`
	OriginalLanguages []string `json:"originalLanguage,omitempty"`
	AudioLanguages    []string `json:"audioLanguage,omitempty"`
	// AddedFrom and AddedTo are Unix seconds, 0 for no bound.
	AddedFrom  int64 `json:"addedFrom,omitempty"`
	AddedTo    int64 `json:"addedTo,omitempty"`
	AddedDays  int   `json:"addedWithinDays,omitempty"`
	RuntimeMin *int  `json:"runtimeMin,omitempty"`
	RuntimeMax *int  `json:"runtimeMax,omitempty"`
}

func encodeCriteria(criteria core.LibraryCriteria) (string, error) {
	record := criteriaRecord{
		Kind:              string(criteria.Kind),
		Search:            criteria.Search,
		Monitored:         criteria.Monitored,
		States:            texts(criteria.States),
		QualityProfileIDs: criteria.QualityProfileIDs,
		Qualities:         texts(criteria.Qualities),
		RootFolderIDs:     criteria.RootFolderIDs,
		SizeMin:           criteria.SizeMin,
		SizeMax:           criteria.SizeMax,
		YearFrom:          criteria.YearFrom,
		YearTo:            criteria.YearTo,
		OriginalLanguages: criteria.OriginalLanguages,
		AudioLanguages:    criteria.AudioLanguages,
		AddedFrom:         unixOrZero(criteria.AddedFrom),
		AddedTo:           unixOrZero(criteria.AddedTo),
		AddedDays:         criteria.AddedWithinDays,
		RuntimeMin:        criteria.RuntimeMin,
		RuntimeMax:        criteria.RuntimeMax,
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return "", fmt.Errorf("encode criteria: %w", err)
	}

	return string(encoded), nil
}

func decodeCriteria(encoded string) (core.LibraryCriteria, error) {
	var record criteriaRecord
	if err := json.Unmarshal([]byte(encoded), &record); err != nil {
		return core.LibraryCriteria{}, fmt.Errorf("decode criteria: %w", err)
	}

	return core.LibraryCriteria{
		Kind:              core.MediaKind(record.Kind),
		Search:            record.Search,
		Monitored:         record.Monitored,
		States:            typed[core.LibraryState](record.States),
		QualityProfileIDs: record.QualityProfileIDs,
		Qualities:         typed[core.Quality](record.Qualities),
		RootFolderIDs:     record.RootFolderIDs,
		SizeMin:           record.SizeMin,
		SizeMax:           record.SizeMax,
		YearFrom:          record.YearFrom,
		YearTo:            record.YearTo,
		OriginalLanguages: record.OriginalLanguages,
		AudioLanguages:    record.AudioLanguages,
		AddedFrom:         timeOrZero(record.AddedFrom),
		AddedTo:           timeOrZero(record.AddedTo),
		AddedWithinDays:   record.AddedDays,
		RuntimeMin:        record.RuntimeMin,
		RuntimeMax:        record.RuntimeMax,
	}, nil
}

func texts[T ~string](values []T) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}

	return out
}

func typed[T ~string](values []string) []T {
	if len(values) == 0 {
		return nil
	}
	out := make([]T, 0, len(values))
	for _, value := range values {
		out = append(out, T(value))
	}

	return out
}
