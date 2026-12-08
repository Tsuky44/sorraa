package core

import (
	"fmt"
	"slices"
	"strings"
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
	// StateDigest is the Progress.Digest the request was last told in; empty
	// until it has been.
	StateDigest string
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
	// Held counts the episodes (or the film) a version holds a file of,
	// Released those that are out, Total all the episodes the season lists.
	Held, Released, Total int
	// Monitored is whether the season (or the film) is monitored.
	Monitored bool
}

// Progress is how far a request is served, per season and overall.
type Progress struct {
	State   RequestState
	Seasons []SeasonProgress
}

// DownloadSummary is how far the downloads under way for a request or a media have
// come.
type DownloadSummary struct {
	// Fraction is how much of the bytes of the releases under way is here,
	// between 0 and 1. A release waiting to be imported counts as whole.
	Fraction float64
	// ETA is the longest time the clients think is left; 0 when none can
	// say.
	ETA time.Duration
}

// SummariseDownloads sums up the grabs under way (downloading or waiting to be
// imported) that serve the given seasons of the media. A grab of the whole
// media, or of a unit that is no season of the media, counts for any. It
// returns false when no grab is under way.
func SummariseDownloads(media Media, seasons []int, grabs []Grab) (DownloadSummary, bool) {
	// A grab counts for the season of the order its unit is in; a grab of a
	// season the order spreads over several counts for any (ADR 0070).
	season := make(map[int64]int, len(media.Units))
	for _, unit := range media.Units {
		if !media.SpreadSeason(unit) {
			season[unit.ID] = media.SeasonOf(unit)
		}
	}

	var total, left float64
	var eta time.Duration
	for _, grab := range grabs {
		if !grab.Status.Active() && !grab.Status.Importable() {
			continue
		}
		if number, ok := season[grab.UnitID]; ok && seasons != nil && !slices.Contains(seasons, number) {
			continue
		}
		size := float64(max(grab.Size, 1))
		total += size
		if grab.Status.Active() {
			left += size * (1 - min(max(grab.Progress, 0), 1))
			eta = max(eta, grab.ETA)
		}
	}
	if total <= 0 {
		return DownloadSummary{}, false
	}

	return DownloadSummary{Fraction: 1 - left/total, ETA: eta}, true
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

		return Progress{State: state, Seasons: []SeasonProgress{movieProgress(media, state)}}, nil
	}

	progress := Progress{Seasons: make([]SeasonProgress, 0, len(request.Seasons))}
	states := make([]RequestState, 0, len(request.Seasons))
	for _, number := range request.Seasons {
		if len(media.SeasonScope(number)) == 0 {
			// A season asked for in an order the series has left since:
			// nothing serves it, which is no reason to fail the request.
			progress.Seasons = append(progress.Seasons, SeasonProgress{Season: number, State: RequestPending})
			states = append(states, RequestPending)

			continue
		}
		season, err := SeasonStatus(media, number, busy)
		if err != nil {
			return Progress{}, err
		}
		progress.Seasons = append(progress.Seasons, season)
		states = append(states, season.State)
	}
	progress.State = OverallState(states)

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

// movieProgress is the film as a season 0 of one episode.
func movieProgress(media Media, state RequestState) SeasonProgress {
	progress := SeasonProgress{Season: 0, State: state, Total: 1}
	for _, unit := range media.Units {
		if unit.Kind != UnitKindMovie {
			continue
		}
		progress.Monitored = unit.Monitored
		progress.Held = boolToCount(unit.Status == UnitStatusDownloaded)
		progress.Released = boolToCount(unit.Status == UnitStatusDownloaded || unit.Status == UnitStatusMissing)
	}

	return progress
}

func boolToCount(b bool) int {
	if b {
		return 1
	}

	return 0
}

// SeasonStatus returns how far a season of a series is served and how many
// of its episodes are held. The season is one of the order the series
// follows (ADR 0070). media must be evaluated at the time of the call and
// busy lists the units a download is under way for.
func SeasonStatus(media Media, number int, busy []int64) (SeasonProgress, error) {
	scope := media.SeasonScope(number)
	if len(scope) == 0 {
		return SeasonProgress{}, fmt.Errorf("%w: media %d has no season %d", ErrInvalid, media.ID, number)
	}

	progress := SeasonProgress{Season: number}
	working, seasonUnit, episodeMonitored := false, false, false
	for _, unit := range media.Units {
		if !slices.Contains(scope, unit.ID) {
			continue
		}
		switch unit.Kind {
		case UnitKindSeason:
			seasonUnit = true
			progress.Monitored = progress.Monitored || unit.Monitored
			working = working || slices.Contains(busy, unit.ID)
		case UnitKindEpisode:
			// busyUnit: a pack of the aired season under way holds it too.
			working = working || media.busyUnit(unit, busy)
			episodeMonitored = episodeMonitored || unit.Monitored
			progress.Total++
			switch unit.Status {
			case UnitStatusDownloaded:
				progress.Released++
				progress.Held++
			case UnitStatusMissing:
				progress.Released++
			}
		case UnitKindMovie:
		}
	}
	// A season of the group that no aired season lies wholly in has no unit
	// of its own: it is monitored when its episodes are.
	if !seasonUnit {
		progress.Monitored = episodeMonitored
	}

	switch {
	case progress.Released > 0 && progress.Held == progress.Released:
		progress.State = RequestAvailable
	case working:
		progress.State = RequestProcessing
	case progress.Held > 0:
		progress.State = RequestPartial
	default:
		progress.State = RequestPending
	}

	return progress, nil
}

// OverallState is the state of a request made of several seasons: served
// when all are, pending when none has moved, being worked on as soon as one
// is, partial otherwise.
func OverallState(states []RequestState) RequestState {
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

// Digest stands for the states of a request: the overall one and that of
// each season, nothing else. Two progress values with the same digest tell a
// companion the same thing, so a change of digest is worth reporting and a
// download that merely advanced is not.
func (p Progress) Digest() string {
	var digest strings.Builder
	digest.WriteString(string(p.State))
	for _, season := range p.Seasons {
		fmt.Fprintf(&digest, ";%d=%s", season.Season, season.State)
	}

	return digest.String()
}

// RequestChangeMessage is the message of an EventRequestChanged: which
// request, and the state it is now in.
func RequestChangeMessage(id int64, state RequestState) string {
	return fmt.Sprintf("request %d is now %s", id, state)
}

// RequestMadeMessage is the message of an EventRequested.
func RequestMadeMessage(id int64) string {
	return fmt.Sprintf("request %d was made", id)
}

// RequestStateOf reads the state the message of an EventRequestChanged
// says; empty for a message that says none.
func RequestStateOf(message string) RequestState {
	_, state, found := strings.Cut(message, " is now ")
	if !found {
		return ""
	}

	return RequestState(state)
}
