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

// Where an alias comes from.
const (
	aliasFromSource = "tmdb"
	aliasByHand     = "manual"
)

// ReplaceSourceAliases keeps the alternative titles the metadata source
// lists for a media: those it listed before are replaced, those added by
// hand stay.
func (s *Store) ReplaceSourceAliases(ctx context.Context, mediaID int64, titles []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.DeleteMediaAliasesFrom(ctx, sqlcgen.DeleteMediaAliasesFromParams{MediaID: mediaID, Source: aliasFromSource}); err != nil {
			return fmt.Errorf("delete aliases of media %d: %w", mediaID, err)
		}

		return insertAliases(ctx, q, mediaID, titles)
	})
}

func insertAliases(ctx context.Context, q *sqlcgen.Queries, mediaID int64, titles []string) error {
	for _, title := range titles {
		err := q.InsertMediaAlias(ctx, sqlcgen.InsertMediaAliasParams{MediaID: mediaID, Title: title, Source: aliasFromSource})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert alias of media %d: %w", mediaID, err)
		}
	}

	return nil
}

// insertNumbering stores the aliases and the episode groups of a media just
// created.
func insertNumbering(ctx context.Context, q *sqlcgen.Queries, media core.Media) error {
	if err := insertAliases(ctx, q, media.ID, media.Aliases); err != nil {
		return err
	}

	return insertEpisodeGroups(ctx, q, media.ID, media.EpisodeGroups)
}

// AddAlias adds a title a media goes by. Adding one it already has changes
// nothing.
func (s *Store) AddAlias(ctx context.Context, mediaID int64, title string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).InsertMediaAlias(ctx, sqlcgen.InsertMediaAliasParams{MediaID: mediaID, Title: title, Source: aliasByHand})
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
		removed, err = sqlcgen.New(tx).DeleteManualMediaAlias(ctx, sqlcgen.DeleteManualMediaAliasParams{MediaID: mediaID, Title: title})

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
	for _, alias := range aliases {
		media.Aliases = append(media.Aliases, alias.Title)
	}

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

	return nil
}
