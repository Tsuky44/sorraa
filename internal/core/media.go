package core

import (
	"cmp"
	"fmt"
	"slices"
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

// Valid reports whether k is a kind of media the library knows.
func (k MediaKind) Valid() bool {
	return k == MediaKindMovie || k == MediaKindSeries
}

// UnitKind is the kind of one unit of a media.
type UnitKind string

// The kinds of unit. A movie has exactly one unit of kind movie; a series
// has seasons, each holding episodes.
const (
	UnitKindMovie   UnitKind = "movie"
	UnitKindSeason  UnitKind = "season"
	UnitKindEpisode UnitKind = "episode"
)

// UnitStatus says where a film or an episode stands in the library.
type UnitStatus string

// The statuses of a unit. Seasons have none of their own.
const (
	// UnitStatusUpcoming is a unit not released yet, or without a known
	// release date.
	UnitStatusUpcoming UnitStatus = "upcoming"
	// UnitStatusMissing is a released unit the library does not hold.
	UnitStatusMissing UnitStatus = "missing"
	// UnitStatusDownloaded is a unit a version of the media holds a file
	// of.
	UnitStatusDownloaded UnitStatus = "downloaded"
)

// SeriesStatus says whether a series goes on, as its metadata source
// tells. The zero value is not known: a film, or a series the source says
// nothing of.
type SeriesStatus string

// The statuses of a series.
const (
	// SeriesStatusContinuing is a series that goes on: new episodes may
	// come, announced or not.
	SeriesStatusContinuing SeriesStatus = "continuing"
	// SeriesStatusEnded is a series that came to its end: no new episode
	// is expected.
	SeriesStatusEnded SeriesStatus = "ended"
	// SeriesStatusCanceled is a series stopped before its end: no new
	// episode is expected either.
	SeriesStatusCanceled SeriesStatus = "canceled"
)

// Valid reports whether s is a status the library knows; the zero value is
// not one.
func (s SeriesStatus) Valid() bool {
	return s == SeriesStatusContinuing || s == SeriesStatusEnded || s == SeriesStatusCanceled
}

// Over reports whether no new episode of the series is expected.
func (s SeriesStatus) Over() bool {
	return s == SeriesStatusEnded || s == SeriesStatusCanceled
}

// DefaultVersionName names the version every media is created with.
const DefaultVersionName = "Default"

// Media is a film or a series in the library.
type Media struct {
	ID            int64
	Kind          MediaKind
	Title         string
	OriginalTitle string
	// OriginalLanguage is the ISO 639-1 code of the language the title was
	// made in, or empty when unknown.
	OriginalLanguage string
	// RuntimeMinutes is the length of the film, or of an episode of the
	// series, in minutes; 0 when the metadata do not say.
	RuntimeMinutes int
	// AlternativeTitles are the other names the title goes by, in other
	// languages or countries: what a release may be named after.
	AlternativeTitles []string
	// Year is the release year, or 0 when unknown.
	Year       int
	Overview   string
	PosterPath string
	TMDBID     int64
	// TVDBID and IMDBID are the numbers of the title at TVDB and IMDb, when
	// the metadata source knows them: 0 and empty otherwise.
	TVDBID int64
	IMDBID string
	// SeriesStatus says whether a series goes on; empty for a film and
	// while the source has not said.
	SeriesStatus SeriesStatus
	Monitored    bool
	AddedAt      time.Time
	// RefreshedAt is when the metadata were last read from the source.
	RefreshedAt time.Time
	Units       []Unit
	// Aliases lists the other titles the media goes by that were added by
	// hand; releases are recognised by them as by AlternativeTitles, which
	// come from the metadata source.
	Aliases []string
	// EpisodeGroups lists the other orders the metadata source numbers the
	// series in; EpisodeGroupID is the one releases follow, or empty for
	// the aired order.
	EpisodeGroups  []EpisodeGroup
	EpisodeGroupID string
	// Joins lists the seasons whose releases number one episode for
	// several of the order (ADR 0080), and those kept as numbered.
	Joins    []JoinedSeason
	Versions []Version
	// Files lists what the versions hold: at most one file per unit and
	// version. Nil when nothing is held.
	Files []MediaFile
}

// MediaFilter narrows a listing of the library; a zero field keeps all.
type MediaFilter struct {
	Kind MediaKind
	// Search keeps the media whose title or original title contains it,
	// whatever the case.
	Search string
	// TMDBID, TVDBID and IMDBID keep the media with that number.
	TMDBID int64
	TVDBID int64
	IMDBID string
}

// MediaFile is the file a version of a media holds for one unit. A file
// that holds several episodes is one MediaFile per episode, at the same
// path.
type MediaFile struct {
	ID        int64
	MediaID   int64
	UnitID    int64
	VersionID int64
	// RootFolderID is the root folder Path starts from; Path uses slashes.
	RootFolderID int64
	Path         string
	// RootPath is the path of that root folder as the service sees it; empty
	// when the folder is gone or the file was not read with it.
	RootPath string
	Size     int64
	// Quality, Revision, Languages and FormatScore are what the decision
	// engine judges an upgrade on.
	Quality   Quality
	Revision  int
	Languages []string
	// SubtitleLanguages lists the languages of the subtitles of the file.
	SubtitleLanguages []string
	// TracksProbed tells that Languages and SubtitleLanguages are the
	// tracks read in the file itself, not what its release name states.
	TracksProbed bool
	FormatScore  int
	// ReleaseName is the name of the release the file came from.
	ReleaseName string
	// GrabID is the grab the file came from; 0 when it came another way.
	GrabID     int64
	ImportedAt time.Time
	// MediaInfo is what a probe read in the file; its zero value for a
	// file never probed (ADR 0046).
	MediaInfo MediaInfo
}

// AbsolutePath is Path put under the root folder, written as the root folder
// is (slashes, or backslashes for a Windows path); empty when the root folder
// is not known.
func (f MediaFile) AbsolutePath() string {
	return AbsolutePath(f.RootPath, f.Path)
}

// AbsolutePath puts a path with slashes, from a root folder, under that root
// folder.
func AbsolutePath(rootPath, relative string) string {
	if rootPath == "" || relative == "" {
		return ""
	}
	if strings.Contains(rootPath, `\`) && !strings.Contains(rootPath, "/") {
		return strings.TrimRight(rootPath, `\`) + `\` + strings.ReplaceAll(strings.TrimLeft(relative, "/"), "/", `\`)
	}

	return strings.TrimRight(rootPath, "/") + "/" + strings.TrimLeft(relative, "/")
}

// Held returns the file as the decision engine weighs a release against
// it.
func (f MediaFile) Held() HeldFile {
	return HeldFile{
		Quality: f.Quality, Revision: max(f.Revision, 1), Languages: f.Languages, SubtitleLanguages: f.SubtitleLanguages, FormatScore: f.FormatScore,
		ReleaseName: f.ReleaseName,
	}
}

// FileOf returns the file a version holds for a unit, and whether it holds
// one.
func (m Media) FileOf(unitID, versionID int64) (MediaFile, bool) {
	for _, file := range m.Files {
		if file.UnitID == unitID && file.VersionID == versionID {
			return file, true
		}
	}

	return MediaFile{}, false
}

// Unit is the smallest thing that is acquired and tracked: a film, a season
// or an episode. The units of a media are ordered: a season comes right
// before its episodes.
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
	// Status is derived, never stored: Media.Evaluate sets it.
	Status UnitStatus
}

// Evaluate returns the media with the status of each film and episode at
// now. A unit counts as released from the start of its release day.
func (m Media) Evaluate(now time.Time) Media {
	held := make(map[int64]bool, len(m.Files))
	for _, file := range m.Files {
		held[file.UnitID] = true
	}

	units := slices.Clone(m.Units)
	for i, unit := range units {
		switch {
		case unit.Kind == UnitKindSeason:
			units[i].Status = ""
		case held[unit.ID]:
			units[i].Status = UnitStatusDownloaded
		case unit.ReleaseDate.IsZero() || unit.ReleaseDate.After(now):
			units[i].Status = UnitStatusUpcoming
		default:
			units[i].Status = UnitStatusMissing
		}
	}
	m.Units = units

	return m
}

// MonitoringScope returns the units a change of monitoring of the unit
// unitID applies to: the unit itself and, for a season, its episodes.
func (m Media) MonitoringScope(unitID int64) ([]int64, error) {
	i := slices.IndexFunc(m.Units, func(unit Unit) bool { return unit.ID == unitID })
	if i < 0 {
		return nil, fmt.Errorf("%w: unit %d of media %d", ErrUnitNotFound, unitID, m.ID)
	}
	target := m.Units[i]

	scope := []int64{target.ID}
	if target.Kind == UnitKindSeason {
		for _, unit := range m.Units {
			if unit.Kind == UnitKindEpisode && unit.SeasonNumber == target.SeasonNumber {
				scope = append(scope, unit.ID)
			}
		}
	}

	return scope, nil
}

// Version is one copy of a media the library keeps, each with its own quality
// target and location (for instance 1080p and 4K side by side).
type Version struct {
	ID   int64
	Name string
	// RootFolderID is the root folder the version is kept under, or 0 while
	// it has none.
	RootFolderID int64
	// QualityProfileID is the quality profile the version was given, or 0
	// when it follows the default one of the kind of its media (EA-01).
	QualityProfileID int64
	// EffectiveQualityProfileID is the profile that applies, or 0 when none
	// does. It is derived, never stored: Media.WithProfiles sets it.
	EffectiveQualityProfileID int64
}

// WithProfiles returns the media with, for each version, the quality profile
// that applies to it among profiles: its own or, when it has none, the
// default of the kind of the media. This is the one place where the shared
// configuration and its override per media are resolved (EA-01).
func (m Media) WithProfiles(profiles []QualityProfile) Media {
	var fallback int64
	for _, profile := range profiles {
		if slices.Contains(profile.DefaultFor, m.Kind) {
			fallback = profile.ID
		}
	}

	versions := slices.Clone(m.Versions)
	for i, version := range versions {
		versions[i].EffectiveQualityProfileID = fallback
		if version.QualityProfileID != 0 {
			versions[i].EffectiveQualityProfileID = version.QualityProfileID
		}
	}
	m.Versions = versions

	return m
}

// HasVersion reports whether versionID is a version of the media.
func (m Media) HasVersion(versionID int64) bool {
	return slices.ContainsFunc(m.Versions, func(version Version) bool { return version.ID == versionID })
}

// TitleMetadata is what a metadata source knows about a film or a series.
type TitleMetadata struct {
	Kind          MediaKind
	TMDBID        int64
	Title         string
	OriginalTitle string
	// OriginalLanguage is an ISO 639-1 code, or empty when unknown.
	OriginalLanguage string
	// RuntimeMinutes is the length of a film, or of an episode of a series,
	// or 0 when the source does not say.
	RuntimeMinutes int
	// AlternativeTitles are the translations and the other titles the
	// source lists.
	AlternativeTitles []string
	Overview          string
	PosterPath        string
	// TVDBID and IMDBID are the other numbers the source gives the title; 0
	// and empty when it has none.
	TVDBID int64
	IMDBID string
	// SeriesStatus says whether a series goes on; empty for a film and when
	// the source does not say.
	SeriesStatus SeriesStatus
	// ReleaseDate is the release of a film or the first airing of a series;
	// the zero time when the source has none.
	ReleaseDate time.Time
	// Seasons is empty for a film.
	Seasons []SeasonMetadata
	// EpisodeGroups lists the other orders a series is numbered in.
	EpisodeGroups []EpisodeGroup
	// EpisodeGroupsRead tells that EpisodeGroups was read: when the source
	// could not say, they are not "none".
	EpisodeGroupsRead bool
}

// SeasonMetadata is one season of a series at a metadata source. Season 0
// holds the specials.
type SeasonMetadata struct {
	Number      int
	Title       string
	ReleaseDate time.Time
	Episodes    []EpisodeMetadata
}

// EpisodeMetadata is one episode of a season at a metadata source.
type EpisodeMetadata struct {
	Number      int
	Title       string
	ReleaseDate time.Time
}

// NewMedia builds the media for a title from its metadata, in the default
// version, monitored, added at now. A film gets one movie unit; a series gets
// its seasons, each followed by its episodes, in number order.
func NewMedia(meta TitleMetadata, now time.Time) (Media, error) {
	title := strings.TrimSpace(meta.Title)
	if !meta.Kind.Valid() {
		return Media{}, fmt.Errorf("%w: unknown kind %q", ErrInvalid, meta.Kind)
	}
	if meta.TMDBID <= 0 {
		return Media{}, fmt.Errorf("%w: TMDb id %d", ErrInvalid, meta.TMDBID)
	}
	if title == "" {
		return Media{}, fmt.Errorf("%w: %s %d has no title", ErrInvalid, meta.Kind, meta.TMDBID)
	}

	var units []Unit
	if meta.Kind == MediaKindMovie {
		if len(meta.Seasons) > 0 {
			return Media{}, fmt.Errorf("%w: movie %d has seasons", ErrInvalid, meta.TMDBID)
		}
		units = []Unit{{Kind: UnitKindMovie, Title: title, ReleaseDate: meta.ReleaseDate, Monitored: true}}
	} else {
		var err error
		if units, err = seriesUnits(meta.Seasons); err != nil {
			return Media{}, fmt.Errorf("series %d: %w", meta.TMDBID, err)
		}
	}

	year := 0
	if !meta.ReleaseDate.IsZero() {
		year = meta.ReleaseDate.Year()
	}
	status := meta.SeriesStatus
	if meta.Kind != MediaKindSeries || !status.Valid() {
		status = ""
	}

	return Media{
		Kind:          meta.Kind,
		Title:         title,
		OriginalTitle: strings.TrimSpace(meta.OriginalTitle),

		OriginalLanguage:  strings.ToLower(strings.TrimSpace(meta.OriginalLanguage)),
		RuntimeMinutes:    max(meta.RuntimeMinutes, 0),
		AlternativeTitles: otherTitles(meta.AlternativeTitles, title, meta.OriginalTitle),
		Year:              year,
		Overview:          meta.Overview,
		PosterPath:        meta.PosterPath,
		TMDBID:            meta.TMDBID,
		TVDBID:            max(meta.TVDBID, 0),
		IMDBID:            strings.TrimSpace(meta.IMDBID),
		SeriesStatus:      status,
		Monitored:         true,
		AddedAt:           now.UTC(),
		RefreshedAt:       now.UTC(),
		Units:             units,
		EpisodeGroups:     meta.EpisodeGroups,
		Versions:          []Version{{Name: DefaultVersionName}},
	}, nil
}

// seriesUnits flattens seasons into units: each season, then its episodes.
// Specials (season 0) are kept but start unmonitored.
func seriesUnits(seasons []SeasonMetadata) ([]Unit, error) {
	seasons = slices.Clone(seasons)
	slices.SortStableFunc(seasons, func(a, b SeasonMetadata) int { return cmp.Compare(a.Number, b.Number) })

	units := []Unit{}
	for i, season := range seasons {
		if season.Number < 0 {
			return nil, fmt.Errorf("%w: season number %d", ErrInvalid, season.Number)
		}
		if i > 0 && seasons[i-1].Number == season.Number {
			return nil, fmt.Errorf("%w: season %d is listed twice", ErrInvalid, season.Number)
		}
		monitored := season.Number != 0
		units = append(units, Unit{
			Kind:         UnitKindSeason,
			SeasonNumber: season.Number,
			Title:        strings.TrimSpace(season.Title),
			ReleaseDate:  season.ReleaseDate,
			Monitored:    monitored,
		})

		episodes := slices.Clone(season.Episodes)
		slices.SortStableFunc(episodes, func(a, b EpisodeMetadata) int { return cmp.Compare(a.Number, b.Number) })
		for j, episode := range episodes {
			if episode.Number < 0 {
				return nil, fmt.Errorf("%w: season %d has episode number %d", ErrInvalid, season.Number, episode.Number)
			}
			if j > 0 && episodes[j-1].Number == episode.Number {
				return nil, fmt.Errorf("%w: season %d lists episode %d twice", ErrInvalid, season.Number, episode.Number)
			}
			units = append(units, Unit{
				Kind:          UnitKindEpisode,
				SeasonNumber:  season.Number,
				EpisodeNumber: episode.Number,
				Title:         strings.TrimSpace(episode.Title),
				ReleaseDate:   episode.ReleaseDate,
				Monitored:     monitored,
			})
		}
	}

	return units, nil
}

// maxAlternativeTitles bounds the other titles kept for a media: some films
// are translated in a hundred languages.
const maxAlternativeTitles = 100

// otherTitles keeps the alternative titles that read differently from the
// title and the original title and from each other, once each.
func otherTitles(alternatives []string, known ...string) []string {
	seen := map[string]bool{"": true}
	for _, title := range known {
		seen[titleKey(title)] = true
	}

	var kept []string
	for _, title := range alternatives {
		title = strings.TrimSpace(title)
		if key := titleKey(title); !seen[key] && len(kept) < maxAlternativeTitles {
			seen[key] = true
			kept = append(kept, title)
		}
	}

	return kept
}
