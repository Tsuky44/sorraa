package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

const dateLayout = "2006-01-02"

// CreateMedia stores a media with its units and versions in one transaction
// and returns it with its identifiers.
func (s *Store) CreateMedia(ctx context.Context, media core.Media) (core.Media, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		id, err := q.InsertMedia(ctx, sqlcgen.InsertMediaParams{
			Kind:          string(media.Kind),
			Title:         media.Title,
			OriginalTitle: media.OriginalTitle,
			Year:          int64(media.Year),
			Overview:      media.Overview,
			PosterPath:    media.PosterPath,
			TmdbID:        media.TMDBID,
			Monitored:     boolToInt(media.Monitored),
			AddedAt:       media.AddedAt.Unix(),
		})
		if isUniqueViolation(err) {
			return core.ErrMediaExists
		}
		if err != nil {
			return fmt.Errorf("insert media: %w", err)
		}
		media.ID = id

		// A season comes before its episodes, which hang from it.
		seasonIDs := map[int]int64{}
		for i, unit := range media.Units {
			var parentID sql.NullInt64
			if unit.Kind == core.UnitKindEpisode {
				parentID.Int64, parentID.Valid = seasonIDs[unit.SeasonNumber]
				if !parentID.Valid {
					return fmt.Errorf("insert unit %d: %w: episode before its season %d", i, core.ErrInvalid, unit.SeasonNumber)
				}
			}
			unitID, err := q.InsertUnit(ctx, sqlcgen.InsertUnitParams{
				MediaID:       id,
				ParentID:      parentID,
				Kind:          string(unit.Kind),
				SeasonNumber:  int64(unit.SeasonNumber),
				EpisodeNumber: int64(unit.EpisodeNumber),
				Title:         unit.Title,
				ReleaseDate:   formatDate(unit.ReleaseDate),
				Monitored:     boolToInt(unit.Monitored),
			})
			if err != nil {
				return fmt.Errorf("insert unit %d: %w", i, err)
			}
			media.Units[i].ID = unitID
			if unit.Kind == core.UnitKindSeason {
				seasonIDs[unit.SeasonNumber] = unitID
			}
		}

		for i, version := range media.Versions {
			versionID, err := q.InsertVersion(ctx, sqlcgen.InsertVersionParams{
				MediaID:      id,
				Name:         version.Name,
				RootFolderID: sql.NullInt64{Int64: version.RootFolderID, Valid: version.RootFolderID != 0},
			})
			if isForeignKeyViolation(err) {
				return fmt.Errorf("version %q: %w", version.Name, core.ErrRootFolderNotFound)
			}
			if err != nil {
				return fmt.Errorf("insert version %q: %w", version.Name, err)
			}
			media.Versions[i].ID = versionID
		}

		return nil
	})
	if err != nil {
		return core.Media{}, err
	}
	// Stored precision is the second.
	media.AddedAt = time.Unix(media.AddedAt.Unix(), 0).UTC()

	return media, nil
}

// Media returns one media with its units and versions.
func (s *Store) Media(ctx context.Context, id int64) (core.Media, error) {
	q := s.reader()

	row, err := q.GetMedia(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Media{}, core.ErrMediaNotFound
	}
	if err != nil {
		return core.Media{}, fmt.Errorf("select media %d: %w", id, err)
	}

	return withChildren(ctx, q, row)
}

// ListMedia returns up to limit media whose id is above afterID, by id, each
// with its units and versions. An empty kind lists every kind.
func (s *Store) ListMedia(ctx context.Context, kind core.MediaKind, afterID int64, limit int) ([]core.Media, error) {
	q := s.reader()

	var (
		rows []sqlcgen.Media
		err  error
	)
	if kind == "" {
		rows, err = q.ListMedia(ctx, sqlcgen.ListMediaParams{AfterID: afterID, PageSize: int64(limit)})
	} else {
		rows, err = q.ListMediaByKind(ctx, sqlcgen.ListMediaByKindParams{Kind: string(kind), AfterID: afterID, PageSize: int64(limit)})
	}
	if err != nil {
		return nil, fmt.Errorf("select media after %d: %w", afterID, err)
	}

	page := make([]core.Media, 0, len(rows))
	for _, row := range rows {
		media, err := withChildren(ctx, q, row)
		if err != nil {
			return nil, err
		}
		page = append(page, media)
	}

	return page, nil
}

// SetMediaMonitored changes whether a media is monitored, leaving its units
// as they are.
func (s *Store) SetMediaMonitored(ctx context.Context, mediaID int64, monitored bool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).SetMediaMonitored(ctx, sqlcgen.SetMediaMonitoredParams{
			Monitored: boolToInt(monitored),
			ID:        mediaID,
		})
		if err != nil {
			return fmt.Errorf("update media %d: %w", mediaID, err)
		}
		if changed == 0 {
			return core.ErrMediaNotFound
		}

		return nil
	})
}

// SetUnitsMonitored changes whether the given units of one media are
// monitored: all of them, or none when one is not a unit of that media.
func (s *Store) SetUnitsMonitored(ctx context.Context, mediaID int64, unitIDs []int64, monitored bool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		for _, unitID := range unitIDs {
			changed, err := q.SetUnitMonitored(ctx, sqlcgen.SetUnitMonitoredParams{
				Monitored: boolToInt(monitored),
				ID:        unitID,
				MediaID:   mediaID,
			})
			if err != nil {
				return fmt.Errorf("update unit %d: %w", unitID, err)
			}
			if changed == 0 {
				return fmt.Errorf("%w: unit %d of media %d", core.ErrUnitNotFound, unitID, mediaID)
			}
		}

		return nil
	})
}

func withChildren(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.Media) (core.Media, error) {
	media := core.Media{
		ID:            row.ID,
		Kind:          core.MediaKind(row.Kind),
		Title:         row.Title,
		OriginalTitle: row.OriginalTitle,
		Year:          int(row.Year),
		Overview:      row.Overview,
		PosterPath:    row.PosterPath,
		TMDBID:        row.TmdbID,
		Monitored:     row.Monitored != 0,
		AddedAt:       time.Unix(row.AddedAt, 0).UTC(),
	}

	units, err := q.ListUnitsByMedia(ctx, row.ID)
	if err != nil {
		return core.Media{}, fmt.Errorf("select units of media %d: %w", row.ID, err)
	}
	media.Units = make([]core.Unit, 0, len(units))
	for _, unit := range units {
		releaseDate, err := parseDate(unit.ReleaseDate)
		if err != nil {
			return core.Media{}, fmt.Errorf("unit %d: %w", unit.ID, err)
		}
		media.Units = append(media.Units, core.Unit{
			ID:            unit.ID,
			Kind:          core.UnitKind(unit.Kind),
			SeasonNumber:  int(unit.SeasonNumber),
			EpisodeNumber: int(unit.EpisodeNumber),
			Title:         unit.Title,
			ReleaseDate:   releaseDate,
			Monitored:     unit.Monitored != 0,
		})
	}

	versions, err := q.ListVersionsByMedia(ctx, row.ID)
	if err != nil {
		return core.Media{}, fmt.Errorf("select versions of media %d: %w", row.ID, err)
	}
	media.Versions = make([]core.Version, 0, len(versions))
	for _, version := range versions {
		// A NULL root folder reads as 0: no folder.
		media.Versions = append(media.Versions, core.Version{ID: version.ID, Name: version.Name, RootFolderID: version.RootFolderID.Int64})
	}

	return media, nil
}

func formatDate(date time.Time) string {
	if date.IsZero() {
		return ""
	}

	return date.Format(dateLayout)
}

func parseDate(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	date, err := time.Parse(dateLayout, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("stored date %q: %w", text, err)
	}

	return date, nil
}

func boolToInt(b bool) int64 {
	if b {
		return 1
	}

	return 0
}
