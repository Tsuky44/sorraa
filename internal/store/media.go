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

			OriginalLanguage:  media.OriginalLanguage,
			RuntimeMinutes:    int64(media.RuntimeMinutes),
			AlternativeTitles: encodeTitles(media.AlternativeTitles),
			Year:              int64(media.Year),
			Overview:          media.Overview,
			PosterPath:        media.PosterPath,
			TmdbID:            media.TMDBID,
			TvdbID:            media.TVDBID,
			ImdbID:            media.IMDBID,
			SeriesStatus:      string(media.SeriesStatus),
			Monitored:         boolToInt(media.Monitored),
			AddedAt:           media.AddedAt.Unix(),
			RefreshedAt:       media.RefreshedAt.Unix(),
		})
		if isUniqueViolation(err) {
			return core.ErrMediaExists
		}
		if err != nil {
			return fmt.Errorf("insert media: %w", err)
		}
		media.ID = id

		if err := insertUnits(ctx, q, &media); err != nil {
			return err
		}
		if err := insertNumbering(ctx, q, media); err != nil {
			return err
		}

		for i, version := range media.Versions {
			versionID, err := q.InsertVersion(ctx, sqlcgen.InsertVersionParams{
				MediaID:          id,
				Name:             version.Name,
				RootFolderID:     sql.NullInt64{Int64: version.RootFolderID, Valid: version.RootFolderID != 0},
				QualityProfileID: sql.NullInt64{Int64: version.QualityProfileID, Valid: version.QualityProfileID != 0},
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
	media.RefreshedAt = time.Unix(media.RefreshedAt.Unix(), 0).UTC()

	return media, nil
}

// insertUnits stores the units of media that have no identifier yet and
// gives them one. A season comes before its episodes, which hang from it.
func insertUnits(ctx context.Context, q *sqlcgen.Queries, media *core.Media) error {
	seasonIDs := map[int]int64{}
	for i, unit := range media.Units {
		if unit.ID != 0 {
			if unit.Kind == core.UnitKindSeason {
				seasonIDs[unit.SeasonNumber] = unit.ID
			}

			continue
		}

		var parentID sql.NullInt64
		if unit.Kind == core.UnitKindEpisode {
			parentID.Int64, parentID.Valid = seasonIDs[unit.SeasonNumber]
			if !parentID.Valid {
				return fmt.Errorf("insert unit %d: %w: episode before its season %d", i, core.ErrInvalid, unit.SeasonNumber)
			}
		}
		unitID, err := q.InsertUnit(ctx, sqlcgen.InsertUnitParams{
			MediaID:       media.ID,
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

	return nil
}

// UpdateMedia stores a refreshed media in one transaction: its details, the
// title and release date of the units it already had, and its new units. The
// monitoring of existing units is left as stored. It returns the media with
// the identifiers of the new units.
func (s *Store) UpdateMedia(ctx context.Context, media core.Media) (core.Media, error) {
	media.Units = slices.Clone(media.Units)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		changed, err := q.UpdateMediaDetails(ctx, sqlcgen.UpdateMediaDetailsParams{
			Title:         media.Title,
			OriginalTitle: media.OriginalTitle,

			OriginalLanguage:  media.OriginalLanguage,
			RuntimeMinutes:    int64(media.RuntimeMinutes),
			AlternativeTitles: encodeTitles(media.AlternativeTitles),
			Year:              int64(media.Year),
			Overview:          media.Overview,
			PosterPath:        media.PosterPath,
			TvdbID:            media.TVDBID,
			ImdbID:            media.IMDBID,
			SeriesStatus:      string(media.SeriesStatus),
			RefreshedAt:       media.RefreshedAt.Unix(),
			ID:                media.ID,
		})
		if err != nil {
			return fmt.Errorf("update media %d: %w", media.ID, err)
		}
		if changed == 0 {
			return core.ErrMediaNotFound
		}

		for _, unit := range media.Units {
			if unit.ID == 0 {
				continue
			}
			changed, err := q.UpdateUnitDetails(ctx, sqlcgen.UpdateUnitDetailsParams{
				Title:       unit.Title,
				ReleaseDate: formatDate(unit.ReleaseDate),
				ID:          unit.ID,
				MediaID:     media.ID,
			})
			if err != nil {
				return fmt.Errorf("update unit %d: %w", unit.ID, err)
			}
			if changed == 0 {
				return fmt.Errorf("%w: unit %d of media %d", core.ErrUnitNotFound, unit.ID, media.ID)
			}
		}

		return insertUnits(ctx, q, &media)
	})
	if err != nil {
		return core.Media{}, err
	}
	media.RefreshedAt = time.Unix(media.RefreshedAt.Unix(), 0).UTC()

	return media, nil
}

// MarkMediaRefreshed records that the metadata of a media were read at the
// given time and found unchanged.
func (s *Store) MarkMediaRefreshed(ctx context.Context, mediaID int64, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).SetMediaRefreshedAt(ctx, sqlcgen.SetMediaRefreshedAtParams{RefreshedAt: at.Unix(), ID: mediaID})
		if err != nil {
			return fmt.Errorf("update media %d: %w", mediaID, err)
		}
		if changed == 0 {
			return core.ErrMediaNotFound
		}

		return nil
	})
}

// MediaDueForRefresh returns the identifiers of up to limit media last
// refreshed before the given time, the longest waiting first.
func (s *Store) MediaDueForRefresh(ctx context.Context, before time.Time, limit int) ([]int64, error) {
	ids, err := s.reader().ListMediaDueForRefresh(ctx, sqlcgen.ListMediaDueForRefreshParams{Before: before.Unix(), BatchSize: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("select media refreshed before %s: %w", before.Format(time.RFC3339), err)
	}

	return ids, nil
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
// with its units and versions. An empty kind lists every kind; a non-empty
// search keeps the media whose title or original title contains it, whatever
// the case.
func (s *Store) ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error) {
	return s.ListMediaFiltered(ctx, core.MediaFilter{Kind: kind, Search: search}, afterID, limit)
}

// ListMediaFiltered is ListMedia with every way of narrowing the listing.
func (s *Store) ListMediaFiltered(ctx context.Context, filter core.MediaFilter, afterID int64, limit int) ([]core.Media, error) {
	q := s.reader()

	rows, err := q.ListMedia(ctx, sqlcgen.ListMediaParams{
		Kind:     string(filter.Kind),
		Search:   strings.ToLower(strings.TrimSpace(filter.Search)),
		TmdbID:   filter.TMDBID,
		TvdbID:   filter.TVDBID,
		ImdbID:   strings.ToLower(filter.IMDBID),
		AfterID:  afterID,
		PageSize: int64(limit),
	})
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

// SetVersionQualityProfile gives a version of a media a quality profile of
// its own, or none, with profileID 0: the version then follows the default
// of its kind.
func (s *Store) SetVersionQualityProfile(ctx context.Context, mediaID, versionID, profileID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).SetVersionQualityProfile(ctx, sqlcgen.SetVersionQualityProfileParams{
			QualityProfileID: sql.NullInt64{Int64: profileID, Valid: profileID != 0},
			ID:               versionID,
			MediaID:          mediaID,
		})
		if isForeignKeyViolation(err) {
			return core.ErrQualityProfileNotFound
		}
		if err != nil {
			return fmt.Errorf("update version %d: %w", versionID, err)
		}
		if changed == 0 {
			return fmt.Errorf("%w: version %d of media %d", core.ErrVersionNotFound, versionID, mediaID)
		}

		return nil
	})
}

// Calendar returns the films and episodes that come out from one day to
// another, both included, by day. Their status is "downloaded" when a
// version holds a file of them, empty otherwise.
func (s *Store) Calendar(ctx context.Context, from, to time.Time, limit int) ([]core.CalendarEntry, error) {
	rows, err := s.reader().ListCalendar(ctx, sqlcgen.ListCalendarParams{
		FromDate: formatDate(from), ToDate: formatDate(to), PageSize: int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select calendar: %w", err)
	}

	entries := make([]core.CalendarEntry, 0, len(rows))
	for _, row := range rows {
		date, err := parseDate(row.ReleaseDate)
		if err != nil {
			return nil, fmt.Errorf("unit %d: %w", row.ID, err)
		}
		entry := core.CalendarEntry{
			MediaID:       row.MediaID,
			MediaTitle:    row.MediaTitle,
			MediaKind:     core.MediaKind(row.MediaKind),
			UnitID:        row.ID,
			UnitKind:      core.UnitKind(row.Kind),
			SeasonNumber:  int(row.SeasonNumber),
			EpisodeNumber: int(row.EpisodeNumber),
			Date:          date,
			Monitored:     row.Monitored != 0 && row.MediaMonitored != 0,
			TMDBID:        row.MediaTmdbID,
			TVDBID:        row.MediaTvdbID,
			IMDBID:        row.MediaImdbID,
		}
		// The title of a film is the title of its media.
		if entry.UnitKind == core.UnitKindEpisode {
			entry.Title = row.Title
		}
		if row.Held > 0 {
			entry.Status = core.UnitStatusDownloaded
		}
		entries = append(entries, entry)
	}

	return entries, nil
}

// maxMediaTitles bounds the titles releases are recognised against.
const maxMediaTitles = 100000

// MediaTitles returns what is needed of every media to recognise the
// releases that are for it.
func (s *Store) MediaTitles(ctx context.Context) ([]core.MediaTitle, error) {
	rows, err := s.reader().ListMediaTitles(ctx, maxMediaTitles)
	if err != nil {
		return nil, fmt.Errorf("select media titles: %w", err)
	}

	aliases, err := s.reader().ListAllMediaAliases(ctx)
	if err != nil {
		return nil, fmt.Errorf("select media aliases: %w", err)
	}
	aliasesOf := map[int64][]string{}
	for _, alias := range aliases {
		aliasesOf[alias.MediaID] = append(aliasesOf[alias.MediaID], alias.Title)
	}

	titles := make([]core.MediaTitle, 0, len(rows))
	for _, row := range rows {
		titles = append(titles, core.MediaTitle{
			ID: row.ID, Kind: core.MediaKind(row.Kind), Title: row.Title, OriginalTitle: row.OriginalTitle,
			AlternativeTitles: append(decodeTitles(row.AlternativeTitles), aliasesOf[row.ID]...), Year: int(row.Year),
			TMDBID: row.TmdbID, TVDBID: row.TvdbID, IMDBID: row.ImdbID,
		})
	}

	return titles, nil
}

// MediaIDByTMDB returns the media of the library a title of the metadata
// source is, or 0 when the library does not have it.
func (s *Store) MediaIDByTMDB(ctx context.Context, kind core.MediaKind, tmdbID int64) (int64, error) {
	id, err := s.reader().GetMediaIDByTMDB(ctx, sqlcgen.GetMediaIDByTMDBParams{Kind: string(kind), TmdbID: tmdbID})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("select %s %d: %w", kind, tmdbID, err)
	}

	return id, nil
}

// MediaIDByRef returns the media of the library a title is, named by one of
// its numbers, or 0 when the library does not have it.
func (s *Store) MediaIDByRef(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	var (
		id  int64
		err error
	)
	q := s.reader()
	switch {
	case ref.TMDBID != 0:
		id, err = q.GetMediaIDByTMDB(ctx, sqlcgen.GetMediaIDByTMDBParams{Kind: string(kind), TmdbID: ref.TMDBID})
	case ref.TVDBID != 0:
		id, err = q.GetMediaIDByTVDB(ctx, sqlcgen.GetMediaIDByTVDBParams{Kind: string(kind), TvdbID: ref.TVDBID})
	case ref.IMDBID != "":
		id, err = q.GetMediaIDByIMDB(ctx, sqlcgen.GetMediaIDByIMDBParams{Kind: string(kind), ImdbID: strings.ToLower(ref.IMDBID)})
	default:
		return 0, fmt.Errorf("%w: a title reference names a title by one number", core.ErrInvalid)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("select %s %v: %w", kind, ref, err)
	}

	return id, nil
}

// SetVersionRootFolder keeps a version of a media in a root folder. It
// returns core.ErrRootFolderNotFound for a root folder that does not exist.
func (s *Store) SetVersionRootFolder(ctx context.Context, mediaID, versionID, rootFolderID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).SetVersionRootFolder(ctx, sqlcgen.SetVersionRootFolderParams{
			RootFolderID: sql.NullInt64{Int64: rootFolderID, Valid: true},
			ID:           versionID,
			MediaID:      mediaID,
		})
		if isForeignKeyViolation(err) {
			return core.ErrRootFolderNotFound
		}
		if err != nil {
			return fmt.Errorf("update version %d: %w", versionID, err)
		}
		if changed == 0 {
			return fmt.Errorf("%w: version %d of media %d", core.ErrVersionNotFound, versionID, mediaID)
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

		OriginalLanguage:  row.OriginalLanguage,
		RuntimeMinutes:    int(row.RuntimeMinutes),
		AlternativeTitles: decodeTitles(row.AlternativeTitles),
		Year:              int(row.Year),
		Overview:          row.Overview,
		PosterPath:        row.PosterPath,
		TMDBID:            row.TmdbID,
		TVDBID:            row.TvdbID,
		IMDBID:            row.ImdbID,
		SeriesStatus:      core.SeriesStatus(row.SeriesStatus),
		Monitored:         row.Monitored != 0,
		AddedAt:           time.Unix(row.AddedAt, 0).UTC(),
		RefreshedAt:       time.Unix(row.RefreshedAt, 0).UTC(),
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

	if err := numberingOf(ctx, q, &media); err != nil {
		return core.Media{}, err
	}

	versions, err := q.ListVersionsByMedia(ctx, row.ID)
	if err != nil {
		return core.Media{}, fmt.Errorf("select versions of media %d: %w", row.ID, err)
	}
	media.Versions = make([]core.Version, 0, len(versions))
	for _, version := range versions {
		// A NULL root folder or profile reads as 0: none of its own.
		media.Versions = append(media.Versions, core.Version{
			ID:               version.ID,
			Name:             version.Name,
			RootFolderID:     version.RootFolderID.Int64,
			QualityProfileID: version.QualityProfileID.Int64,
		})
	}

	files, err := q.ListMediaFilesByMedia(ctx, row.ID)
	if err != nil {
		return core.Media{}, fmt.Errorf("select files of media %d: %w", row.ID, err)
	}
	// Nothing held stays nil: a media just created has no list either.
	if len(files) > 0 {
		folders, err := q.ListRootFolders(ctx, maxRootFolders)
		if err != nil {
			return core.Media{}, fmt.Errorf("select root folders of media %d: %w", row.ID, err)
		}
		paths := make(map[int64]string, len(folders))
		for _, folder := range folders {
			paths[folder.ID] = folder.Path
		}
		for _, file := range files {
			held := toMediaFile(file)
			held.RootPath = paths[held.RootFolderID]
			media.Files = append(media.Files, held)
		}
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

// encodeTitles writes the alternative titles of a media as a JSON array.
func encodeTitles(titles []string) string {
	if len(titles) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(titles)
	if err != nil {
		return "[]"
	}

	return string(encoded)
}

// decodeTitles reads what encodeTitles wrote; a column that does not read
// holds no titles, which the next refresh writes again.
func decodeTitles(encoded string) []string {
	var titles []string
	if err := json.Unmarshal([]byte(encoded), &titles); err != nil {
		return nil
	}
	if len(titles) == 0 {
		return nil
	}

	return titles
}
