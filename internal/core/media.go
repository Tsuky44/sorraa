package core

import (
	"fmt"
	"strings"
	"time"
)

// MediaKind tells a film from a series. Both share one model: a media made
// of units, held in one or more versions.
type MediaKind string

// The kinds of media.
const (
	MediaKindMovie  MediaKind = "movie"
	MediaKindSeries MediaKind = "series"
)

// UnitKind is the kind of one unit of a media.
type UnitKind string

// The kinds of unit. A movie has exactly one unit of kind movie; a series
// has seasons, each holding episodes.
const (
	UnitKindMovie   UnitKind = "movie"
	UnitKindSeason  UnitKind = "season"
	UnitKindEpisode UnitKind = "episode"
)

// DefaultVersionName names the version every media is created with.
const DefaultVersionName = "Default"

// Media is a film or a series in the library.
type Media struct {
	ID            int64
	Kind          MediaKind
	Title         string
	OriginalTitle string
	// Year is the release year, or 0 when unknown.
	Year       int
	Overview   string
	PosterPath string
	TMDBID     int64
	Monitored  bool
	AddedAt    time.Time
	Units      []Unit
	Versions   []Version
}

// Unit is the smallest thing that is acquired and tracked: a film, a season
// or an episode.
type Unit struct {
	ID   int64
	Kind UnitKind
	// SeasonNumber and EpisodeNumber are meaningful for seasons and
	// episodes only.
	SeasonNumber  int
	EpisodeNumber int
	Title         string
	// ReleaseDate is the zero time when unknown.
	ReleaseDate time.Time
	Monitored   bool
}

// Version is one copy of a media the library keeps, each with its own quality
// target and location (for instance 1080p and 4K side by side).
type Version struct {
	ID   int64
	Name string
}

// MovieMetadata is what a metadata source knows about a film.
type MovieMetadata struct {
	TMDBID        int64
	Title         string
	OriginalTitle string
	Overview      string
	PosterPath    string
	// ReleaseDate is the zero time when the source has none.
	ReleaseDate time.Time
}

// NewMovie builds the media for a film from its metadata: one movie unit and
// the default version, monitored, added at now.
func NewMovie(meta MovieMetadata, now time.Time) (Media, error) {
	title := strings.TrimSpace(meta.Title)
	if meta.TMDBID <= 0 {
		return Media{}, fmt.Errorf("%w: TMDb id %d", ErrInvalid, meta.TMDBID)
	}
	if title == "" {
		return Media{}, fmt.Errorf("%w: movie %d has no title", ErrInvalid, meta.TMDBID)
	}

	year := 0
	if !meta.ReleaseDate.IsZero() {
		year = meta.ReleaseDate.Year()
	}

	return Media{
		Kind:          MediaKindMovie,
		Title:         title,
		OriginalTitle: strings.TrimSpace(meta.OriginalTitle),
		Year:          year,
		Overview:      meta.Overview,
		PosterPath:    meta.PosterPath,
		TMDBID:        meta.TMDBID,
		Monitored:     true,
		AddedAt:       now.UTC(),
		Units: []Unit{{
			Kind:        UnitKindMovie,
			Title:       title,
			ReleaseDate: meta.ReleaseDate,
			Monitored:   true,
		}},
		Versions: []Version{{Name: DefaultVersionName}},
	}, nil
}
