package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// EpisodeJoins is the port to the joins of the seasons of a series: the
// seasons whose releases number one episode for several (ADR 0080).
type EpisodeJoins interface {
	Seasons(ctx context.Context, mediaID int64) ([]app.SeasonJoin, error)
	Set(ctx context.Context, mediaID int64, season, per int, relink bool) (core.Media, error)
}

func (s *server) ListEpisodeJoins(ctx context.Context, request apigen.ListEpisodeJoinsRequestObject) (apigen.ListEpisodeJoinsResponseObject, error) {
	seasons, err := s.EpisodeJoins.Seasons(ctx, request.MediaId)
	if err != nil {
		return nil, err
	}
	items := make([]apigen.EpisodeJoin, 0, len(seasons))
	for _, season := range seasons {
		items = append(items, toEpisodeJoin(season))
	}

	return apigen.ListEpisodeJoins200JSONResponse{Items: items}, nil
}

func (s *server) SetEpisodeJoin(ctx context.Context, request apigen.SetEpisodeJoinRequestObject) (apigen.SetEpisodeJoinResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no join", core.ErrInvalid)
	}
	relink := request.Body.Relink != nil && *request.Body.Relink
	media, err := s.EpisodeJoins.Set(ctx, request.MediaId, request.Season, request.Body.Per, relink)
	if err != nil {
		return nil, err
	}

	return apigen.SetEpisodeJoin200JSONResponse(toMedia(media)), nil
}

func toEpisodeJoin(season app.SeasonJoin) apigen.EpisodeJoin {
	join := apigen.EpisodeJoin{
		SeasonNumber: season.Season, Per: season.Per, State: apigen.EpisodeJoinState(season.State), Episodes: season.Episodes,
		Links: []apigen.EpisodeJoinLink{}, Duplicates: toEpisodeJoinFiles(season.Plan.Duplicates), Kept: toEpisodeJoinFiles(season.Plan.Kept),
	}
	for _, link := range season.Plan.Links {
		join.Links = append(join.Links, apigen.EpisodeJoinLink{Path: link.File.Path, From: link.FromNumbers, To: link.ToNumbers})
	}

	return join
}

func toEpisodeJoinFiles(files []core.MediaFile) []apigen.EpisodeJoinFile {
	out := make([]apigen.EpisodeJoinFile, 0, len(files))
	for _, file := range files {
		out = append(out, apigen.EpisodeJoinFile{
			Id: file.ID, Path: file.Path, Size: file.Size, Quality: string(file.Quality), FormatScore: file.FormatScore,
		})
	}

	return out
}
