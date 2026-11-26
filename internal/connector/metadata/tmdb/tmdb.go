// Package tmdb reads film and series metadata and posters from The Movie Database (TMDb) API.
package tmdb

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The public TMDb services.
const (
	DefaultBaseURL      = "https://api.themoviedb.org/3"
	DefaultImageBaseURL = "https://image.tmdb.org/t/p"
)

const (
	requestTimeout = 15 * time.Second
	maxBodyBytes   = 4 << 20
	maxImageBytes  = 8 << 20
	dateLayout     = "2006-01-02"
	// posterSize is the one width posters are fetched in: enough for a
	// library grid and a media page, small enough to cache by the thousand.
	posterSize = "w342"
)

// Config is where TMDb is and how to authenticate to it.
type Config struct {
	// BaseURL is the API; DefaultBaseURL when empty.
	BaseURL string
	// ImageBaseURL is the image host; DefaultImageBaseURL when empty.
	ImageBaseURL string
	// Token is the user's credential: an API read access token, or an API
	// key (32 hexadecimal digits).
	Token string
	// Language, when set, says in which language TMDb is asked to write
	// titles, episode names and overviews, as a code such as "fr-FR". It is
	// read at each request, so a change applies at once. TMDb falls back on
	// its default language for what has no translation.
	Language func(ctx context.Context) string
}

// apiKey recognises the older of the two credentials TMDb issues. It is not
// accepted in the Authorization header: it goes in the query string.
var apiKey = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// Client is a TMDb API client authenticated by the user's own credential.
type Client struct {
	baseURL      string
	imageBaseURL string
	token        string
	language     func(ctx context.Context) string
	http         *http.Client
}

// New returns a client for TMDb. A read access token travels in the
// Authorization header. An API key has to travel in the URL: no error this
// package returns carries a request URL, so that the key stays out of logs.
func New(cfg Config, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: requestTimeout}
	}

	return &Client{
		baseURL:      cmp.Or(cfg.BaseURL, DefaultBaseURL),
		imageBaseURL: cmp.Or(cfg.ImageBaseURL, DefaultImageBaseURL),
		token:        cfg.Token,
		language:     cfg.Language,
		http:         httpClient,
	}
}

// Title returns the metadata of the film or series with the given TMDb id;
// a series comes with all its seasons and episodes.
//
// It returns core.ErrTitleNotFound when TMDb does not know the id, and an
// error wrapping core.ErrMetadataUnavailable when TMDb cannot answer.
func (c *Client) Title(ctx context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error) {
	var (
		meta core.TitleMetadata
		err  error
	)
	switch kind {
	case core.MediaKindMovie:
		meta, err = c.movie(ctx, tmdbID)
	case core.MediaKindSeries:
		meta, err = c.series(ctx, tmdbID)
	default:
		err = fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	if err != nil {
		return core.TitleMetadata{}, fmt.Errorf("tmdb %s %d: %w", kind, tmdbID, err)
	}
	if err := c.readEpisodeGroups(ctx, tmdbID, &meta); err != nil {
		return core.TitleMetadata{}, fmt.Errorf("tmdb %s %d: %w", kind, tmdbID, err)
	}

	return meta, nil
}

// Search returns the films or the series whose title matches query, best
// match first: the first page of what TMDb finds, without seasons.
//
// It returns an error wrapping core.ErrMetadataUnavailable when TMDb cannot
// answer.
func (c *Client) Search(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error) {
	var segment string
	switch kind {
	case core.MediaKindMovie:
		segment = "movie"
	case core.MediaKindSeries:
		segment = "tv"
	default:
		return nil, fmt.Errorf("tmdb search: %w: unknown kind %q", core.ErrInvalid, kind)
	}

	var body searchResponse
	if err := c.get(ctx, &body, url.Values{"query": {query}}, "search", segment); err != nil {
		return nil, fmt.Errorf("tmdb search %s: %w", kind, err)
	}

	titles := make([]core.TitleMetadata, 0, len(body.Results))
	for _, result := range body.Results {
		// Films carry title and release_date, series name and first_air_date.
		titles = append(titles, core.TitleMetadata{
			Kind:          kind,
			TMDBID:        result.ID,
			Title:         cmp.Or(result.Title, result.Name),
			OriginalTitle: cmp.Or(result.OriginalTitle, result.OriginalName),

			OriginalLanguage: result.Language,
			Overview:         result.Overview,
			PosterPath:       result.PosterPath,
			ReleaseDate:      parseDate(cmp.Or(result.ReleaseDate, result.FirstAirDate)),
		})
	}

	return titles, nil
}

// Resolve returns the TMDb number of the title a TVDB or an IMDb number names,
// or the number itself for a reference by TMDb number.
//
// It returns core.ErrTitleNotFound when TMDb knows no title of the kind by
// that number, and an error wrapping core.ErrMetadataUnavailable when TMDb
// cannot answer.
func (c *Client) Resolve(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	ref, err := ref.Normalize(kind)
	if err != nil {
		return 0, fmt.Errorf("tmdb resolve: %w", err)
	}
	if ref.TMDBID != 0 {
		return ref.TMDBID, nil
	}

	source, external := "imdb_id", ref.IMDBID
	if ref.TVDBID != 0 {
		source, external = "tvdb_id", strconv.FormatInt(ref.TVDBID, 10)
	}
	var body findResponse
	if err := c.get(ctx, &body, url.Values{"external_source": {source}}, "find", external); err != nil {
		return 0, fmt.Errorf("tmdb find %s %s: %w", kind, external, err)
	}
	results := body.TVResults
	if kind == core.MediaKindMovie {
		results = body.MovieResults
	}
	if len(results) == 0 {
		return 0, fmt.Errorf("tmdb find %s %s: %w", kind, external, core.ErrTitleNotFound)
	}

	return results[0].ID, nil
}

type findResponse struct {
	MovieResults []struct {
		ID int64 `json:"id"`
	} `json:"movie_results"`
	TVResults []struct {
		ID int64 `json:"id"`
	} `json:"tv_results"`
}

type searchResponse struct {
	Results []struct {
		ID            int64  `json:"id"`
		Title         string `json:"title"`
		Name          string `json:"name"`
		OriginalTitle string `json:"original_title"`
		OriginalName  string `json:"original_name"`
		Language      string `json:"original_language"`
		Overview      string `json:"overview"`
		PosterPath    string `json:"poster_path"`
		ReleaseDate   string `json:"release_date"`
		FirstAirDate  string `json:"first_air_date"`
	} `json:"results"`
}

type movieResponse struct {
	Runtime       int    `json:"runtime"`
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	Language      string `json:"original_language"`
	Overview      string `json:"overview"`
	PosterPath    string `json:"poster_path"`
	ReleaseDate   string `json:"release_date"`

	AlternativeTitles struct {
		Titles []struct {
			Title string `json:"title"`
		} `json:"titles"`
	} `json:"alternative_titles"`
	Translations translations `json:"translations"`
	ExternalIDs  struct {
		IMDBID string `json:"imdb_id"`
	} `json:"external_ids"`
}

// translations is how TMDb lists the names a title has in other languages;
// a film carries them as title, a series as name.
type translations struct {
	Translations []struct {
		Data struct {
			Title string `json:"title"`
			Name  string `json:"name"`
		} `json:"data"`
	} `json:"translations"`
}

// names lists the translated names, whichever of the two fields holds them.
func (t translations) names() []string {
	var names []string
	for _, translation := range t.Translations {
		if name := cmp.Or(translation.Data.Title, translation.Data.Name); name != "" {
			names = append(names, name)
		}
	}

	return names
}

// withOtherTitles asks TMDb for the other names of a title along with it.
var withOtherTitles = url.Values{"append_to_response": {"alternative_titles,translations,external_ids"}}

func (body movieResponse) otherTitles() []string {
	var names []string
	for _, alternative := range body.AlternativeTitles.Titles {
		names = append(names, alternative.Title)
	}

	return append(names, body.Translations.names()...)
}

func (c *Client) movie(ctx context.Context, tmdbID int64) (core.TitleMetadata, error) {
	var body movieResponse
	if err := c.get(ctx, &body, withOtherTitles, "movie", strconv.FormatInt(tmdbID, 10)); err != nil {
		return core.TitleMetadata{}, err
	}

	return core.TitleMetadata{
		Kind:          core.MediaKindMovie,
		TMDBID:        body.ID,
		Title:         body.Title,
		OriginalTitle: body.OriginalTitle,

		OriginalLanguage:  body.Language,
		RuntimeMinutes:    body.Runtime,
		AlternativeTitles: body.otherTitles(),
		Overview:          body.Overview,
		PosterPath:        body.PosterPath,
		IMDBID:            body.ExternalIDs.IMDBID,
		ReleaseDate:       parseDate(body.ReleaseDate),
	}, nil
}

type seriesResponse struct {
	EpisodeRunTime []int `json:"episode_run_time"`
	LastEpisode    *struct {
		Runtime int `json:"runtime"`
	} `json:"last_episode_to_air"`
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	OriginalName string `json:"original_name"`
	Language     string `json:"original_language"`
	Overview     string `json:"overview"`
	PosterPath   string `json:"poster_path"`
	FirstAirDate string `json:"first_air_date"`
	Status       string `json:"status"`
	Seasons      []struct {
		SeasonNumber int `json:"season_number"`
	} `json:"seasons"`

	AlternativeTitles struct {
		Results []struct {
			Title string `json:"title"`
		} `json:"results"`
	} `json:"alternative_titles"`
	Translations translations `json:"translations"`
	ExternalIDs  struct {
		IMDBID string `json:"imdb_id"`
		TVDBID int64  `json:"tvdb_id"`
	} `json:"external_ids"`
}

func (body seriesResponse) otherTitles() []string {
	var names []string
	for _, alternative := range body.AlternativeTitles.Results {
		names = append(names, alternative.Title)
	}

	return append(names, body.Translations.names()...)
}

// seriesStatus reads what TMDb says of the run of a series (ADR 0044):
// "Ended" ends it, "Canceled" stops it, whichever way it is spelt; any
// other status ("Returning Series", "In Production"…) means it goes on.
// A series TMDb says nothing of has no status.
func seriesStatus(status string) core.SeriesStatus {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return ""
	case "ended":
		return core.SeriesStatusEnded
	case "canceled", "cancelled":
		return core.SeriesStatusCanceled
	default:
		return core.SeriesStatusContinuing
	}
}

type seasonResponse struct {
	SeasonNumber int    `json:"season_number"`
	Name         string `json:"name"`
	AirDate      string `json:"air_date"`
	Episodes     []struct {
		EpisodeNumber int    `json:"episode_number"`
		Name          string `json:"name"`
		AirDate       string `json:"air_date"`
	} `json:"episodes"`
}

// series reads a series, then each of its seasons: TMDb lists episodes per
// season only.
// seriesDetails reads a series without its episodes, and lists the numbers
// of the seasons it has.
func (c *Client) seriesDetails(ctx context.Context, tmdbID int64) (core.TitleMetadata, []int, error) {
	var body seriesResponse
	if err := c.get(ctx, &body, withOtherTitles, "tv", strconv.FormatInt(tmdbID, 10)); err != nil {
		return core.TitleMetadata{}, nil, err
	}
	meta := core.TitleMetadata{
		Kind:          core.MediaKindSeries,
		TMDBID:        body.ID,
		Title:         body.Name,
		OriginalTitle: body.OriginalName,

		OriginalLanguage:  body.Language,
		RuntimeMinutes:    seriesRuntime(body),
		AlternativeTitles: body.otherTitles(),
		Overview:          body.Overview,
		PosterPath:        body.PosterPath,
		TVDBID:            body.ExternalIDs.TVDBID,
		IMDBID:            body.ExternalIDs.IMDBID,
		SeriesStatus:      seriesStatus(body.Status),
		ReleaseDate:       parseDate(body.FirstAirDate),
	}
	numbers := make([]int, 0, len(body.Seasons))
	for _, listed := range body.Seasons {
		numbers = append(numbers, listed.SeasonNumber)
	}

	return meta, numbers, nil
}

// Lookup returns the title a reference names, without the seasons of a
// series: one call to the source for the title, and one to find it when the
// reference is not a TMDb number.
func (c *Client) Lookup(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error) {
	tmdbID, err := c.Resolve(ctx, kind, ref)
	if err != nil {
		return core.TitleMetadata{}, err
	}
	var meta core.TitleMetadata
	if kind == core.MediaKindMovie {
		meta, err = c.movie(ctx, tmdbID)
	} else {
		meta, _, err = c.seriesDetails(ctx, tmdbID)
	}
	if err != nil {
		return core.TitleMetadata{}, fmt.Errorf("tmdb %s %d: %w", kind, tmdbID, err)
	}

	return meta, nil
}

func (c *Client) series(ctx context.Context, tmdbID int64) (core.TitleMetadata, error) {
	id := strconv.FormatInt(tmdbID, 10)

	meta, listedSeasons, err := c.seriesDetails(ctx, tmdbID)
	if err != nil {
		return core.TitleMetadata{}, err
	}
	meta.Seasons = make([]core.SeasonMetadata, 0, len(listedSeasons))

	for _, number := range listedSeasons {
		var season seasonResponse
		err := c.get(ctx, &season, nil, "tv", id, "season", strconv.Itoa(number))
		if errors.Is(err, core.ErrTitleNotFound) {
			// The series exists: a season it lists and cannot show is a
			// failure of the source, not an unknown title.
			err = fmt.Errorf("%w: TMDb lists a season it does not have", core.ErrMetadataUnavailable)
		}
		if err != nil {
			return core.TitleMetadata{}, fmt.Errorf("season %d: %w", number, err)
		}

		episodes := make([]core.EpisodeMetadata, 0, len(season.Episodes))
		for _, episode := range season.Episodes {
			episodes = append(episodes, core.EpisodeMetadata{
				Number:      episode.EpisodeNumber,
				Title:       episode.Name,
				ReleaseDate: parseDate(episode.AirDate),
			})
		}
		meta.Seasons = append(meta.Seasons, core.SeasonMetadata{
			Number:      number,
			Title:       season.Name,
			ReleaseDate: parseDate(season.AirDate),
			Episodes:    episodes,
		})
	}

	return meta, nil
}

func cloneValues(values url.Values) url.Values {
	clone := make(url.Values, len(values)+1)
	for key, value := range values {
		clone[key] = slices.Clone(value)
	}

	return clone
}

// parseDate reads a TMDb date. A missing date, or one formatted in an
// unexpected way, is unknown rather than a failure of the whole lookup.
func parseDate(text string) time.Time {
	date, err := time.Parse(dateLayout, text)
	if err != nil {
		return time.Time{}
	}

	return date
}

// Poster returns the image TMDb keeps under file, the poster path of a
// title without its leading slash. The image host is public: the token is
// not sent to it.
//
// It returns core.ErrPosterNotFound when TMDb has no such image, and an
// error wrapping core.ErrMetadataUnavailable when it cannot answer with one.
func (c *Client) Poster(ctx context.Context, file string) ([]byte, error) {
	endpoint, err := url.JoinPath(c.imageBaseURL, posterSize, file)
	if err != nil {
		return nil, fmt.Errorf("tmdb poster %s: build URL: %w", file, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("tmdb poster %s: build request: %w", file, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}

		return nil, fmt.Errorf("tmdb poster %s: %w: the image host is unreachable", file, core.ErrMetadataUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("tmdb poster %s: %w", file, core.ErrPosterNotFound)
	default:
		return nil, fmt.Errorf("tmdb poster %s: %w: the image host answered HTTP %d", file, core.ErrMetadataUnavailable, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("tmdb poster %s: %w: reading the image failed", file, core.ErrMetadataUnavailable)
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("tmdb poster %s: %w: image larger than %d bytes", file, core.ErrMetadataUnavailable, maxImageBytes)
	}
	// Whatever the host claims, only an image is kept and served.
	if kind := http.DetectContentType(data); !strings.HasPrefix(kind, "image/") {
		return nil, fmt.Errorf("tmdb poster %s: %w: the image host answered %s", file, core.ErrMetadataUnavailable, kind)
	}

	return data, nil
}

// get decodes into the JSON document at the given path of the API.
func (c *Client) get(ctx context.Context, into any, query url.Values, path ...string) error {
	if c.token == "" {
		return fmt.Errorf("%w: no TMDb token configured", core.ErrMetadataUnavailable)
	}
	endpoint, err := url.JoinPath(c.baseURL, path...)
	if err != nil {
		return fmt.Errorf("build URL: %w", err)
	}
	byKey := apiKey.MatchString(c.token)
	// A copy: the caller's values must not gain the key or the language.
	query = cloneValues(query)
	if byKey {
		query.Set("api_key", c.token)
	}
	if c.language != nil {
		if language := c.language(ctx); language != "" {
			query.Set("language", language)
		}
	}
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		// Not wrapped: the error quotes the URL, which may hold the key.
		return errors.New("build request: invalid TMDb URL")
	}
	if !byKey {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		// The transport error is dropped on purpose: it embeds the request
		// URL, and nothing an administrator could act on beyond "unreachable".
		return fmt.Errorf("%w: TMDb is unreachable", core.ErrMetadataUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return core.ErrTitleNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: TMDb rejected the configured token", core.ErrMetadataUnavailable)
	default:
		return fmt.Errorf("%w: TMDb answered HTTP %d", core.ErrMetadataUnavailable, resp.StatusCode)
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(into); err != nil {
		return errors.Join(core.ErrMetadataUnavailable, fmt.Errorf("decode TMDb response: %w", err))
	}

	return nil
}

// seriesRuntime returns the length of an episode of a series: the one the
// series states, else the one of its latest episode, else 0.
func seriesRuntime(body seriesResponse) int {
	for _, minutes := range body.EpisodeRunTime {
		if minutes > 0 {
			return minutes
		}
	}
	if body.LastEpisode != nil {
		return max(body.LastEpisode.Runtime, 0)
	}

	return 0
}
