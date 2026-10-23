package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// MissingUnits returns at most limit monitored films and episodes already
// out at today that a version holds no file of, ordered by unit then
// version, after the version of the unit given (0, 0 for the first page).
func (s *Store) MissingUnits(
	ctx context.Context, filter core.WantedFilter, today time.Time, afterUnitID, afterVersionID int64, limit int,
) ([]core.WantedUnit, error) {
	rows, err := s.reader().ListMissingUnits(ctx, sqlcgen.ListMissingUnitsParams{
		Today:          formatDate(today),
		AfterUnitID:    afterUnitID,
		AfterVersionID: afterVersionID,
		Kind:           string(filter.Kind),
		MediaID:        filter.MediaID,
		ProfileID:      filter.ProfileID,
		FromDate:       formatDate(filter.From),
		ToDate:         formatDate(filter.To),
		PageSize:       int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select missing units: %w", err)
	}

	units := make([]core.WantedUnit, 0, len(rows))
	for _, row := range rows {
		unit, err := toWantedUnit(wantedRow{
			UnitID: row.UnitID, MediaID: row.MediaID, UnitKind: row.UnitKind, SeasonNumber: row.SeasonNumber,
			EpisodeNumber: row.EpisodeNumber, UnitTitle: row.UnitTitle, ReleaseDate: row.ReleaseDate,
			MediaTitle: row.MediaTitle, MediaKind: row.MediaKind, VersionID: row.VersionID, VersionName: row.VersionName,
			ProfileID: row.ProfileID, DecisionAt: row.DecisionAt, DecisionOutcome: row.DecisionOutcome,
		})
		if err != nil {
			return nil, err
		}
		units = append(units, unit)
	}

	return units, nil
}

// HeldUnits returns at most limit files of monitored films and episodes,
// by file, after the file given (0 for the first page).
func (s *Store) HeldUnits(ctx context.Context, filter core.WantedFilter, afterFileID int64, limit int) ([]core.HeldUnit, error) {
	rows, err := s.reader().ListHeldUnits(ctx, sqlcgen.ListHeldUnitsParams{
		AfterFileID: afterFileID,
		Kind:        string(filter.Kind),
		MediaID:     filter.MediaID,
		ProfileID:   filter.ProfileID,
		FromDate:    formatDate(filter.From),
		ToDate:      formatDate(filter.To),
		PageSize:    int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select held units: %w", err)
	}

	units := make([]core.HeldUnit, 0, len(rows))
	for _, row := range rows {
		unit, err := toWantedUnit(wantedRow{
			UnitID: row.UnitID, MediaID: row.MediaID, UnitKind: row.UnitKind, SeasonNumber: row.SeasonNumber,
			EpisodeNumber: row.EpisodeNumber, UnitTitle: row.UnitTitle, ReleaseDate: row.ReleaseDate,
			MediaTitle: row.MediaTitle, MediaKind: row.MediaKind, VersionID: row.VersionID, VersionName: row.VersionName,
			ProfileID: row.ProfileID, DecisionAt: row.DecisionAt, DecisionOutcome: row.DecisionOutcome,
		})
		if err != nil {
			return nil, err
		}
		unit.Held = core.Quality(row.FileQuality)
		units = append(units, core.HeldUnit{WantedUnit: unit, FileID: row.FileID})
	}

	return units, nil
}

// wantedRow is what the two lists of wanted units have in common.
type wantedRow struct {
	UnitID, MediaID, SeasonNumber, EpisodeNumber, VersionID, ProfileID   int64
	UnitKind, UnitTitle, ReleaseDate, MediaTitle, MediaKind, VersionName string
	DecisionAt                                                           sql.NullInt64
	DecisionOutcome                                                      sql.NullString
}

func toWantedUnit(row wantedRow) (core.WantedUnit, error) {
	date, err := parseDate(row.ReleaseDate)
	if err != nil {
		return core.WantedUnit{}, fmt.Errorf("unit %d: %w", row.UnitID, err)
	}
	unit := core.WantedUnit{
		MediaID:          row.MediaID,
		MediaTitle:       row.MediaTitle,
		MediaKind:        core.MediaKind(row.MediaKind),
		UnitID:           row.UnitID,
		UnitKind:         core.UnitKind(row.UnitKind),
		SeasonNumber:     int(row.SeasonNumber),
		EpisodeNumber:    int(row.EpisodeNumber),
		ReleaseDate:      date,
		VersionID:        row.VersionID,
		VersionName:      row.VersionName,
		QualityProfileID: row.ProfileID,
	}
	// The title of a film is the title of its media.
	if unit.UnitKind == core.UnitKindEpisode {
		unit.Title = row.UnitTitle
	}
	if row.DecisionAt.Valid {
		unit.LastSearchAt = time.Unix(row.DecisionAt.Int64, 0).UTC()
		unit.LastOutcome = core.DecisionOutcome(row.DecisionOutcome.String)
	}

	return unit, nil
}
