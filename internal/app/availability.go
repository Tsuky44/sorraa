package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
)

// MaxAvailabilityBatch bounds the titles one batch asks about.
const MaxAvailabilityBatch = 100

// AvailabilityAbsent is the state of a title the library does not have.
const AvailabilityAbsent = "absent"

// AvailabilityAsk names a title whose state is asked: the kind, and one of
// its numbers.
type AvailabilityAsk struct {
	Kind core.MediaKind
	Ref  core.TitleRef
}

// Availability is where a title stands in the library, whoever asked for it
// (API-04, ADR 0029): the state a companion shows next to a search result.
type Availability struct {
	Ask AvailabilityAsk
	// State is AvailabilityAbsent for a title the library does not have,
	// else how far it is served: pending, processing, partial or available.
	// For a series it is read from the seasons that are monitored or that
	// hold something, specials left out.
	State string
	// Media is the title in the library; nil when absent.
	Media *core.Media
	// Seasons are the seasons of a series, specials included, or the film
	// as season 0.
	Seasons []core.SeasonProgress
	// Download sums up the downloads under way; nil when none is.
	Download *core.DownloadSummary
	// Waiting says why nothing is being downloaded, when searches found no
	// release; nil otherwise.
	Waiting *RequestWaiting
}

// Availability returns the state of one title. A title is found in the
// library by the number it is asked by: the library knows the TVDB and IMDb
// numbers of the titles it holds, so a title it lacks is absent without the
// metadata source being asked.
func (r *Requests) Availability(ctx context.Context, ask AvailabilityAsk) (Availability, error) {
	ref, err := ask.Ref.Normalize(ask.Kind)
	if err != nil {
		return Availability{}, err
	}
	ask.Ref = ref
	out := Availability{Ask: ask, State: AvailabilityAbsent}

	id, err := r.store.MediaIDByRef(ctx, ask.Kind, ref)
	if err != nil {
		return Availability{}, fmt.Errorf("availability of %s: %w", ask.Kind, err)
	}
	if id == 0 {
		return out, nil
	}
	media, err := r.library.Media(ctx, id)
	if err != nil {
		return Availability{}, fmt.Errorf("availability of media %d: %w", id, err)
	}
	grabs, err := r.store.Grabs(ctx, id, 0, false, maxTracked)
	if err != nil {
		return Availability{}, fmt.Errorf("availability of media %d: %w", id, err)
	}
	var busy []int64
	for _, grab := range grabs {
		if grab.Status.Active() || grab.Status.Importable() {
			busy = append(busy, grab.UnitID)
		}
	}

	out.Media = &media
	if media.Kind == core.MediaKindMovie {
		progress, err := core.RequestProgress(core.Request{MediaID: id, Kind: media.Kind}, media, busy)
		if err != nil {
			return Availability{}, fmt.Errorf("availability of media %d: %w", id, err)
		}
		out.State, out.Seasons = string(progress.State), progress.Seasons
	} else {
		var counted []core.RequestState
		var followed []int
		for _, unit := range media.Units {
			if unit.Kind != core.UnitKindSeason {
				continue
			}
			season, err := core.SeasonStatus(media, unit.SeasonNumber, busy)
			if err != nil {
				return Availability{}, fmt.Errorf("availability of media %d: %w", id, err)
			}
			out.Seasons = append(out.Seasons, season)
			if season.Season != 0 && (season.Monitored || season.Held > 0) {
				counted = append(counted, season.State)
				followed = append(followed, season.Season)
			}
		}
		out.State = string(core.OverallState(counted))
		if len(followed) > 0 {
			out.Download = summary(media, followed, grabs)
		}
	}
	if media.Kind == core.MediaKindMovie {
		out.Download = summary(media, nil, grabs)
	}

	if out.State == string(core.RequestPending) || out.State == string(core.RequestPartial) {
		seasons := followedSeasons(out.Seasons)
		out.Waiting, err = r.waiting(ctx, core.Request{MediaID: id, Kind: media.Kind, Seasons: seasons}, media)
		if err != nil {
			return Availability{}, fmt.Errorf("availability of media %d: %w", id, err)
		}
	}

	return out, nil
}

// AvailabilityOf returns the state of several titles, in the order asked. It
// fails as a whole for a title that cannot be asked about, such as a
// reference that names none: the caller sent something wrong.
func (r *Requests) AvailabilityOf(ctx context.Context, asks []AvailabilityAsk) ([]Availability, error) {
	if len(asks) == 0 || len(asks) > MaxAvailabilityBatch {
		return nil, fmt.Errorf("%w: ask about 1 to %d titles at a time, got %d", core.ErrInvalid, MaxAvailabilityBatch, len(asks))
	}
	out := make([]Availability, 0, len(asks))
	for _, ask := range asks {
		item, err := r.Availability(ctx, ask)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}

	return out, nil
}

func summary(media core.Media, seasons []int, grabs []core.Grab) *core.DownloadSummary {
	download, ok := core.SummariseDownloads(media, seasons, grabs)
	if !ok {
		return nil
	}

	return &download
}

// followedSeasons are the seasons a title is looked after for: the ones
// monitored or holding something, specials left out.
func followedSeasons(seasons []core.SeasonProgress) []int {
	var numbers []int
	for _, season := range seasons {
		if season.Season != 0 && (season.Monitored || season.Held > 0) {
			numbers = append(numbers, season.Season)
		}
	}
	slices.Sort(numbers)

	return numbers
}
