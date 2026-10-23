package tmdb

import (
	"context"
	"errors"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/core"
)

// maxEpisodeGroups bounds how many episode groups of a series are read: one
// request each.
const maxEpisodeGroups = 12

type episodeGroupsResponse struct {
	Results []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"results"`
}

type episodeGroupResponse struct {
	Groups []struct {
		Order    int `json:"order"`
		Episodes []struct {
			Order         int `json:"order"`
			SeasonNumber  int `json:"season_number"`
			EpisodeNumber int `json:"episode_number"`
		} `json:"episodes"`
	} `json:"groups"`
}

// readEpisodeGroups adds to meta the episode groups of a series. What TMDb
// cannot say now is left unread, not empty: the library keeps what it knows.
// Only a stop of the context is an error.
func (c *Client) readEpisodeGroups(ctx context.Context, tmdbID int64, meta *core.TitleMetadata) error {
	if meta.Kind != core.MediaKindSeries {
		return nil
	}
	groups, err := c.episodeGroups(ctx, strconv.FormatInt(tmdbID, 10))
	if err != nil {
		return numberingFailure(ctx, err)
	}
	meta.EpisodeGroups = groups
	meta.EpisodeGroupsRead = true

	return nil
}

// numberingFailure drops what only means the numbering is not known now.
func numberingFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, core.ErrTitleNotFound) || errors.Is(err, core.ErrMetadataUnavailable) {
		return nil
	}

	return err
}

// episodeGroups reads the episode groups of a series.
func (c *Client) episodeGroups(ctx context.Context, id string) ([]core.EpisodeGroup, error) {
	var listed episodeGroupsResponse
	if err := c.get(ctx, &listed, nil, "tv", id, "episode_groups"); err != nil {
		return nil, err
	}

	var groups []core.EpisodeGroup
	for _, entry := range listed.Results[:min(len(listed.Results), maxEpisodeGroups)] {
		var detail episodeGroupResponse
		if err := c.get(ctx, &detail, nil, "tv", "episode_group", entry.ID); err != nil {
			return nil, err
		}
		group := core.EpisodeGroup{ID: entry.ID, Name: entry.Name}
		for _, season := range detail.Groups {
			for _, episode := range season.Episodes {
				group.Entries = append(group.Entries, core.EpisodeMapping{
					GroupSeason: season.Order, GroupEpisode: episode.Order + 1,
					Season: episode.SeasonNumber, Episode: episode.EpisodeNumber,
				})
			}
		}
		groups = append(groups, group)
	}

	return groups, nil
}
