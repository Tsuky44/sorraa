// Package tmdb reads film and series metadata from The Movie Database (TMDb) API.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// DefaultBaseURL is the public TMDb API.
const DefaultBaseURL = "https://api.themoviedb.org/3"

const (
	requestTimeout = 15 * time.Second
	maxBodyBytes   = 4 << 20
	dateLayout     = "2006-01-02"
)

// Client is a TMDb API client authenticated by the user's own API read
// access token.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New returns a client for the API at baseURL. The token travels in the
// Authorization header, never in the URL, so that it stays out of logs.
func New(baseURL, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: requestTimeout}
	}

	return &Client{baseURL: baseURL, token: token, http: httpClient}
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

	return meta, nil
}

type movieResponse struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	Overview      string `json:"overview"`
	PosterPath    string `json:"poster_path"`
	ReleaseDate   string `json:"release_date"`
}

func (c *Client) movie(ctx context.Context, tmdbID int64) (core.TitleMetadata, error) {
	var body movieResponse
	if err := c.get(ctx, &body, "movie", strconv.FormatInt(tmdbID, 10)); err != nil {
		return core.TitleMetadata{}, err
	}

	return core.TitleMetadata{
		Kind:          core.MediaKindMovie,
		TMDBID:        body.ID,
		Title:         body.Title,
		OriginalTitle: body.OriginalTitle,
		Overview:      body.Overview,
		PosterPath:    body.PosterPath,
		ReleaseDate:   parseDate(body.ReleaseDate),
	}, nil
}

type seriesResponse struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	OriginalName string `json:"original_name"`
	Overview     string `json:"overview"`
	PosterPath   string `json:"poster_path"`
	FirstAirDate string `json:"first_air_date"`
	Seasons      []struct {
		SeasonNumber int `json:"season_number"`
	} `json:"seasons"`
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
func (c *Client) series(ctx context.Context, tmdbID int64) (core.TitleMetadata, error) {
	id := strconv.FormatInt(tmdbID, 10)

	var body seriesResponse
	if err := c.get(ctx, &body, "tv", id); err != nil {
		return core.TitleMetadata{}, err
	}
	meta := core.TitleMetadata{
		Kind:          core.MediaKindSeries,
		TMDBID:        body.ID,
		Title:         body.Name,
		OriginalTitle: body.OriginalName,
		Overview:      body.Overview,
		PosterPath:    body.PosterPath,
		ReleaseDate:   parseDate(body.FirstAirDate),
		Seasons:       make([]core.SeasonMetadata, 0, len(body.Seasons)),
	}

	for _, listed := range body.Seasons {
		var season seasonResponse
		err := c.get(ctx, &season, "tv", id, "season", strconv.Itoa(listed.SeasonNumber))
		if errors.Is(err, core.ErrTitleNotFound) {
			// The series exists: a season it lists and cannot show is a
			// failure of the source, not an unknown title.
			err = fmt.Errorf("%w: TMDb lists a season it does not have", core.ErrMetadataUnavailable)
		}
		if err != nil {
			return core.TitleMetadata{}, fmt.Errorf("season %d: %w", listed.SeasonNumber, err)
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
			Number:      listed.SeasonNumber,
			Title:       season.Name,
			ReleaseDate: parseDate(season.AirDate),
			Episodes:    episodes,
		})
	}

	return meta, nil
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

// get decodes into the JSON document at the given path of the API.
func (c *Client) get(ctx context.Context, into any, path ...string) error {
	if c.token == "" {
		return fmt.Errorf("%w: no TMDb token configured", core.ErrMetadataUnavailable)
	}
	endpoint, err := url.JoinPath(c.baseURL, path...)
	if err != nil {
		return fmt.Errorf("build URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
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
