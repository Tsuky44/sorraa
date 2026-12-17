package app

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
)

// EpisodeJoinStore is the port to where the joins of the seasons of a series
// and the files they relink are kept.
type EpisodeJoinStore interface {
	SetEpisodeJoin(ctx context.Context, mediaID int64, join core.JoinedSeason) error
	// RelinkMediaFiles forgets rows of files and records files for the units
	// they come to hold, in one transaction.
	RelinkMediaFiles(ctx context.Context, mediaID int64, forget []int64, files []core.MediaFile) error
}

// LibraryFileRemover takes one file out of the library, to the trash of its root
// folder.
type LibraryFileRemover interface {
	RemoveFile(ctx context.Context, mediaID, fileID int64) (core.Media, error)
}

// JoinState says where the join of a season stands.
type JoinState string

// The states of the join of a season.
const (
	// JoinJoined: the join is recorded.
	JoinJoined JoinState = "joined"
	// JoinProposed: the files held show it; nothing is recorded yet.
	JoinProposed JoinState = "proposed"
	// JoinKept: the user keeps the numbering of the season as it is.
	JoinKept JoinState = "kept"
)

// SeasonJoin is the join of a season of a series and what applying it does
// to the files its versions hold.
type SeasonJoin struct {
	Season int
	Per    int
	State  JoinState
	// Episodes counts the episodes of the season in the order the series
	// follows.
	Episodes int
	// Plan gathers what applying the join does to the files of every
	// version; empty for a season kept as numbered.
	Plan core.JoinPlan
}

// EpisodeJoins reads and applies the joins of the seasons of a series: the
// seasons whose releases number one episode for several (ADR 0080).
type EpisodeJoins struct {
	store    EpisodeJoinStore
	media    MediaReader
	profiles ProfileReader
	remover  LibraryFileRemover
	logger   *slog.Logger
}

// NewEpisodeJoins returns the service.
func NewEpisodeJoins(store EpisodeJoinStore, media MediaReader, profiles ProfileReader, remover LibraryFileRemover, logger *slog.Logger) *EpisodeJoins {
	return &EpisodeJoins{store: store, media: media, profiles: profiles, remover: remover, logger: logger}
}

// Seasons lists the seasons of a series with a join recorded, proposed by
// the files its versions hold, or taken back, with what applying each does.
func (j *EpisodeJoins) Seasons(ctx context.Context, mediaID int64) ([]SeasonJoin, error) {
	media, err := j.media.Media(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("episode joins of media %d: %w", mediaID, err)
	}
	if media.Kind != core.MediaKindSeries {
		return []SeasonJoin{}, nil
	}

	seasons := []SeasonJoin{}
	for _, season := range orderSeasons(media) {
		join := SeasonJoin{Season: season, Episodes: media.EpisodesIn(season)}
		switch recorded := recordedJoin(media, season); {
		case recorded == 1:
			join.Per, join.State = 1, JoinKept
		case recorded > 1:
			join.Per, join.State = recorded, JoinJoined
		default:
			for _, version := range media.Versions {
				if per, proposed := media.JoinHeld(season, version.ID, fromSeasonPack(season)); proposed {
					join.Per, join.State = per, JoinProposed

					break
				}
			}
		}
		if join.State == "" {
			continue
		}
		if join.Per > 1 {
			if join.Plan, err = j.plan(ctx, media, season, join.Per); err != nil {
				return nil, fmt.Errorf("episode joins of media %d: %w", mediaID, err)
			}
		}
		seasons = append(seasons, join)
	}

	return seasons, nil
}

// Set records how many episodes of the order one release episode of a
// season holds (1 keeps the numbering as it is) and, with relink, applies it
// to the files held: the duplicates go to the trash, the other files come to
// hold their runs. A file not understood stops the relinking: it is
// core.ErrInvalid, and nothing moves. Taking a join back moves no file back.
func (j *EpisodeJoins) Set(ctx context.Context, mediaID int64, season, per int, relink bool) (core.Media, error) {
	media, err := j.media.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("join season %d of media %d: %w", season, mediaID, err)
	}
	switch {
	case media.Kind != core.MediaKindSeries:
		return core.Media{}, fmt.Errorf("%w: media %d is no series", core.ErrInvalid, mediaID)
	case season < 1 || media.EpisodesIn(season) == 0:
		return core.Media{}, fmt.Errorf("%w: media %d has no season %d", core.ErrInvalid, mediaID, season)
	case per < 1 || per > core.MaxJoin:
		return core.Media{}, fmt.Errorf("%w: a release episode holds 1 to %d episodes", core.ErrInvalid, core.MaxJoin)
	case per > 1 && media.EpisodesIn(season)%per != 0:
		return core.Media{}, fmt.Errorf("%w: the %d episodes of season %d do not divide by %d", core.ErrInvalid, media.EpisodesIn(season), season, per)
	}

	var plan core.JoinPlan
	if relink && per > 1 {
		if plan, err = j.plan(ctx, media, season, per); err != nil {
			return core.Media{}, fmt.Errorf("join season %d of media %d: %w", season, mediaID, err)
		}
		if len(plan.Kept) > 0 {
			return core.Media{}, fmt.Errorf("%w: %d files of season %d are not understood, remove or rename them first",
				core.ErrInvalid, len(plan.Kept), season)
		}
	}
	if err := j.store.SetEpisodeJoin(ctx, mediaID, core.JoinedSeason{Season: season, Per: per}); err != nil {
		return core.Media{}, fmt.Errorf("join season %d of media %d: %w", season, mediaID, err)
	}
	if err := j.relink(ctx, media, plan); err != nil {
		return core.Media{}, fmt.Errorf("join season %d of media %d: %w", season, mediaID, err)
	}
	if !plan.Empty() {
		j.logger.InfoContext(ctx, "season joined", "media_id", mediaID, "season", season, "per", per,
			"relinked", len(plan.Links), "trashed", len(plan.Duplicates))
	}

	updated, err := j.media.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("join season %d of media %d: %w", season, mediaID, err)
	}

	return updated, nil
}

// relink sends the duplicates of a plan to the trash, then moves the rows of
// the files it relinks, all at once.
func (j *EpisodeJoins) relink(ctx context.Context, media core.Media, plan core.JoinPlan) error {
	// The duplicates go first: their rows stand on units the files
	// relinked come to hold.
	for _, duplicate := range plan.Duplicates {
		if _, err := j.remover.RemoveFile(ctx, media.ID, duplicate.ID); err != nil {
			return err
		}
	}
	if len(plan.Links) == 0 {
		return nil
	}
	var (
		forget []int64
		files  []core.MediaFile
	)
	for _, link := range plan.Links {
		for _, row := range media.Files {
			if row.VersionID == link.File.VersionID && row.RootFolderID == link.File.RootFolderID && row.Path == link.File.Path {
				forget = append(forget, row.ID)
			}
		}
		for _, unit := range link.To {
			file := link.File
			file.ID, file.UnitID = 0, unit.ID
			files = append(files, file)
		}
	}

	return j.store.RelinkMediaFiles(ctx, media.ID, forget, files)
}

// plan gathers what joining a season by per does to the files of every
// version of a media.
func (j *EpisodeJoins) plan(ctx context.Context, media core.Media, season, per int) (core.JoinPlan, error) {
	whole := core.JoinPlan{Season: season, Per: per}
	for _, version := range media.Versions {
		profile := core.QualityProfile{}
		if version.EffectiveQualityProfileID != 0 {
			var err error
			if profile, err = j.profiles.QualityProfile(ctx, version.EffectiveQualityProfileID); err != nil {
				return core.JoinPlan{}, err
			}
		}
		plan := media.JoinPlan(season, per, version.ID, profile, fromSeasonPack(season))
		whole.Links = append(whole.Links, plan.Links...)
		whole.Duplicates = append(whole.Duplicates, plan.Duplicates...)
		whole.Kept = append(whole.Kept, plan.Kept...)
	}

	return whole, nil
}

// recordedJoin returns the per recorded for a season, 0 when none is.
func recordedJoin(media core.Media, season int) int {
	i := slices.IndexFunc(media.Joins, func(join core.JoinedSeason) bool { return join.Season == season })
	if i < 0 {
		return 0
	}

	return media.Joins[i].Per
}

// orderSeasons lists the seasons of a series in the order it follows, the
// specials left out.
func orderSeasons(media core.Media) []int {
	var seasons []int
	for _, unit := range media.Units {
		if unit.Kind != core.UnitKindEpisode {
			continue
		}
		if season, _ := media.ReleaseNumbers(unit); season > 0 && !slices.Contains(seasons, season) {
			seasons = append(seasons, season)
		}
	}
	slices.Sort(seasons)

	return seasons
}

// fromSeasonPack tells a file that came from a pack of the season given: its
// release names the season and no episode.
func fromSeasonPack(season int) func(core.MediaFile) bool {
	read := map[string]bool{}

	return func(file core.MediaFile) bool {
		if file.ReleaseName == "" {
			return false
		}
		pack, known := read[file.ReleaseName]
		if !known {
			info := ReadReleaseName(file.ReleaseName)
			pack = slices.Equal(info.Seasons, []int{season}) && len(info.Episodes) == 0 && len(info.Absolute) == 0
			read[file.ReleaseName] = pack
		}

		return pack
	}
}
