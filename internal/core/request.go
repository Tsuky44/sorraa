package core

import (
	"fmt"
	"slices"
	"time"
)

// RequestState says how far a request is from being served. It is derived
// from the units and the grabs of the media, never stored.
type RequestState string

// The states of a request, or of one of its seasons.
const (
	// RequestPending: nothing is held and no download is under way.
	RequestPending RequestState = "pending"
	// RequestProcessing: a download is under way, or waits to be imported.
	RequestProcessing RequestState = "processing"
	// RequestPartial: part of what was asked is held and the rest is not
	// being downloaded.
	RequestPartial RequestState = "partial"
	// RequestAvailable: everything released of what was asked is held.
	RequestAvailable RequestState = "available"
)

// Request is a film, or some seasons of a series, that someone asked for. It
// holds who asked and what: whether it is served is read from the media.
type Request struct {
	ID      int64
	MediaID int64
	Kind    MediaKind
	TMDBID  int64
	// Seasons are the seasons asked for, ascending; none for a film.
	Seasons []int
	// RequesterName is how the person who asked is shown; RequesterRef is
	// whatever the calling application knows them by, kept as given.
	RequesterName string
	RequesterRef  string
	CreatedAt     time.Time
}

// RequestFilter narrows a listing of requests; a zero field keeps all.
type RequestFilter struct {
	Kind         MediaKind
	TMDBID       int64
	RequesterRef string
}

// SeasonProgress is the state of one season of a request, or of the film
// (season 0).
type SeasonProgress struct {
	Season int
	State  RequestState
}

// Progress is how far a request is served, per season and overall.
type Progress struct {
	State   RequestState
	Seasons []SeasonProgress
}

// RequestProgress returns how far the media serves what the request asked
// for. media must be evaluated at the time of the call (Media.Evaluate) and
// busy lists the units a download is under way for, or waits to be imported
// for.
func RequestProgress(request Request, media Media, busy []int64) (Progress, error) {
	if request.Kind == MediaKindMovie {
		state, err := movieState(media, busy)
		if err != nil {
			return Progress{}, err
		}

		return Progress{State: state, Seasons: []SeasonProgress{{Season: 0, State: state}}}, nil
	}

	progress := Progress{Seasons: make([]SeasonProgress, 0, len(request.Seasons))}
	states := make([]RequestState, 0, len(request.Seasons))
	for _, number := range request.Seasons {
		state, err := seasonState(media, number, busy)
		if err != nil {
			return Progress{}, err
		}
		progress.Seasons = append(progress.Seasons, SeasonProgress{Season: number, State: state})
		states = append(states, state)
	}
	progress.State = overallState(states)

	return progress, nil
}

func movieState(media Media, busy []int64) (RequestState, error) {
	for _, unit := range media.Units {
		if unit.Kind != UnitKindMovie {
			continue
		}
		switch {
		case unit.Status == UnitStatusDownloaded:
			return RequestAvailable, nil
		case slices.Contains(busy, unit.ID):
			return RequestProcessing, nil
		default:
			return RequestPending, nil
		}
	}

	return "", fmt.Errorf("%w: media %d has no film unit", ErrInvalid, media.ID)
}

func seasonState(media Media, number int, busy []int64) (RequestState, error) {
	known := false
	var released, held int
	working := false
	for _, unit := range media.Units {
		if unit.SeasonNumber != number {
			continue
		}
		switch unit.Kind {
		case UnitKindSeason:
			known = true
			working = working || slices.Contains(busy, unit.ID)
		case UnitKindEpisode:
			working = working || slices.Contains(busy, unit.ID)
			switch unit.Status {
			case UnitStatusDownloaded:
				released++
				held++
			case UnitStatusMissing:
				released++
			}
		}
	}
	if !known {
		return "", fmt.Errorf("%w: media %d has no season %d", ErrInvalid, media.ID, number)
	}

	switch {
	case released > 0 && held == released:
		return RequestAvailable, nil
	case working:
		return RequestProcessing, nil
	case held > 0:
		return RequestPartial, nil
	default:
		return RequestPending, nil
	}
}

// overallState is the state of a request made of several seasons: served
// when all are, pending when none has moved, being worked on as soon as one
// is, partial otherwise.
func overallState(states []RequestState) RequestState {
	count := func(wanted RequestState) int {
		return len(slices.DeleteFunc(slices.Clone(states), func(s RequestState) bool { return s != wanted }))
	}
	switch {
	case len(states) > 0 && count(RequestAvailable) == len(states):
		return RequestAvailable
	case count(RequestProcessing) > 0:
		return RequestProcessing
	case count(RequestAvailable)+count(RequestPartial) > 0:
		return RequestPartial
	default:
		return RequestPending
	}
}
