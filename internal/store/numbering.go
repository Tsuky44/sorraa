package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// insertNumbering stores the episode groups of a media just created.
func insertNumbering(ctx context.Context, q *sqlcgen.Queries, media core.Media) error {
	return insertEpisodeGroups(ctx, q, media.ID, media.EpisodeGroups)
}

// AddAlias adds a title a media goes by. Adding one it already has changes
// nothing.
func (s *Store) AddAlias(ctx context.Context, mediaID int64, title string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).InsertMediaAlias(ctx, sqlcgen.InsertMediaAliasParams{MediaID: mediaID, Title: title})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert alias of media %d: %w", mediaID, err)
		}

		return nil
	})
}

// RemoveAlias removes an alias added by hand. It reports false for one the
// media does not have by hand.
func (s *Store) RemoveAlias(ctx context.Context, mediaID int64, title string) (bool, error) {
	var removed int64
	err := s.inTx(ctx, func(tx *sql.Tx) (err error) {
		removed, err = sqlcgen.New(tx).DeleteMediaAlias(ctx, sqlcgen.DeleteMediaAliasParams{MediaID: mediaID, Title: title})

		return err
	})
	if err != nil {
		return false, fmt.Errorf("delete alias of media %d: %w", mediaID, err)
	}

	return removed > 0, nil
}

// ReplaceEpisodeGroups keeps the episode groups the metadata source lists
// for a series. The group the series follows is kept only while the source
// still lists it.
func (s *Store) ReplaceEpisodeGroups(ctx context.Context, mediaID int64, groups []core.EpisodeGroup) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		chosen, err := q.GetEpisodeOrder(ctx, mediaID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("select episode order of media %d: %w", mediaID, err)
		}
		if err := q.DeleteEpisodeGroups(ctx, mediaID); err != nil {
			return fmt.Errorf("delete episode groups of media %d: %w", mediaID, err)
		}
		if err := insertEpisodeGroups(ctx, q, mediaID, groups); err != nil {
			return err
		}
		if chosen != "" && !slices.ContainsFunc(groups, func(g core.EpisodeGroup) bool { return g.ID == chosen }) {
			return q.ClearEpisodeOrder(ctx, mediaID)
		}

		return nil
	})
}

func insertEpisodeGroups(ctx context.Context, q *sqlcgen.Queries, mediaID int64, groups []core.EpisodeGroup) error {
	for _, group := range groups {
		err := q.InsertEpisodeGroup(ctx, sqlcgen.InsertEpisodeGroupParams{MediaID: mediaID, GroupID: group.ID, Name: group.Name})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert episode group of media %d: %w", mediaID, err)
		}
		for _, entry := range group.Entries {
			if err := q.InsertEpisodeGroupEntry(ctx, sqlcgen.InsertEpisodeGroupEntryParams{
				MediaID: mediaID, GroupID: group.ID,
				GroupSeason: int64(entry.GroupSeason), GroupEpisode: int64(entry.GroupEpisode),
				Season: int64(entry.Season), Episode: int64(entry.Episode),
			}); err != nil {
				return fmt.Errorf("insert episode group entry of media %d: %w", mediaID, err)
			}
		}
	}

	return nil
}

// SetEpisodeOrder chooses the episode group the releases of a series
// follow, or the aired order with an empty id. A group the media does not
// have is core.ErrInvalid.
func (s *Store) SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if _, err := q.GetMediaTitleKind(ctx, mediaID); errors.Is(err, sql.ErrNoRows) {
			return core.ErrMediaNotFound
		} else if err != nil {
			return fmt.Errorf("select media %d: %w", mediaID, err)
		}
		if groupID == "" {
			return q.ClearEpisodeOrder(ctx, mediaID)
		}
		count, err := q.HasEpisodeGroup(ctx, sqlcgen.HasEpisodeGroupParams{MediaID: mediaID, GroupID: groupID})
		if err != nil {
			return fmt.Errorf("select episode group of media %d: %w", mediaID, err)
		}
		if count == 0 {
			return fmt.Errorf("%w: media %d has no episode group %q", core.ErrInvalid, mediaID, groupID)
		}

		return q.SetEpisodeOrder(ctx, sqlcgen.SetEpisodeOrderParams{MediaID: mediaID, GroupID: groupID})
	})
}

// numberingOf loads the aliases and the episode groups of a media.
func numberingOf(ctx context.Context, q *sqlcgen.Queries, media *core.Media) error {
	aliases, err := q.ListMediaAliases(ctx, media.ID)
	if err != nil {
		return fmt.Errorf("select aliases of media %d: %w", media.ID, err)
	}
	media.Aliases = append(media.Aliases, aliases...)

	groups, err := q.ListEpisodeGroups(ctx, media.ID)
	if err != nil {
		return fmt.Errorf("select episode groups of media %d: %w", media.ID, err)
	}
	if len(groups) > 0 {
		entries, err := q.ListEpisodeGroupEntries(ctx, media.ID)
		if err != nil {
			return fmt.Errorf("select episode group entries of media %d: %w", media.ID, err)
		}
		for _, group := range groups {
			media.EpisodeGroups = append(media.EpisodeGroups, core.EpisodeGroup{ID: group.GroupID, Name: group.Name})
		}
		for _, entry := range entries {
			for i := range media.EpisodeGroups {
				if media.EpisodeGroups[i].ID == entry.GroupID {
					media.EpisodeGroups[i].Entries = append(media.EpisodeGroups[i].Entries, core.EpisodeMapping{
						GroupSeason: int(entry.GroupSeason), GroupEpisode: int(entry.GroupEpisode),
						Season: int(entry.Season), Episode: int(entry.Episode),
					})
				}
			}
		}
	}

	chosen, err := q.GetEpisodeOrder(ctx, media.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("select episode order of media %d: %w", media.ID, err)
	}
	media.EpisodeGroupID = chosen

	joins, err := q.ListEpisodeJoins(ctx, media.ID)
	if err != nil {
		return fmt.Errorf("select episode joins of media %d: %w", media.ID, err)
	}
	for _, join := range joins {
		media.Joins = append(media.Joins, core.JoinedSeason{Season: int(join.SeasonNumber), Per: int(join.Per)})
	}

	return nil
}

// SetEpisodeJoin records how many episodes of the order one release episode
// of a season holds (ADR 0080); 1 keeps the numbering as it is. It returns
// core.ErrMediaNotFound for an unknown media.
func (s *Store) SetEpisodeJoin(ctx context.Context, mediaID int64, join core.JoinedSeason) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).SetEpisodeJoin(ctx, sqlcgen.SetEpisodeJoinParams{
			MediaID: mediaID, SeasonNumber: int64(join.Season), Per: int64(join.Per),
		})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("set episode join of media %d: %w", mediaID, err)
		}

		return nil
	})
}

// AddEpisodeJoins records the joins evidence found for seasons that have
// none recorded: a join or a choice recorded stays.
func (s *Store) AddEpisodeJoins(ctx context.Context, mediaID int64, joins []core.JoinedSeason) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		for _, join := range joins {
			err := q.AddEpisodeJoin(ctx, sqlcgen.AddEpisodeJoinParams{MediaID: mediaID, SeasonNumber: int64(join.Season), Per: int64(join.Per)})
			if isForeignKeyViolation(err) {
				return core.ErrMediaNotFound
			}
			if err != nil {
				return fmt.Errorf("add episode join of media %d: %w", mediaID, err)
			}
		}

		return nil
	})
}
