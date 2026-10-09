// Package tmdb reads film metadata from The Movie Database (TMDb) API.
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

type movieResponse struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	Overview      string `json:"overview"`
	PosterPath    string `json:"poster_path"`
	ReleaseDate   string `json:"release_date"`
}

// Movie returns the metadata of the film with the given TMDb id.
//
// It returns core.ErrTitleNotFound when TMDb does not know the id, and an
// error wrapping core.ErrMetadataUnavailable when TMDb cannot answer.
func (c *Client) Movie(ctx context.Context, tmdbID int64) (core.MovieMetadata, error) {
	endpoint, err := url.JoinPath(c.baseURL, "movie", strconv.FormatInt(tmdbID, 10))
	if err != nil {
		return core.MovieMetadata{}, fmt.Errorf("tmdb movie %d: build URL: %w", tmdbID, err)
	}

	var body movieResponse
	if err := c.get(ctx, endpoint, &body); err != nil {
		return core.MovieMetadata{}, fmt.Errorf("tmdb movie %d: %w", tmdbID, err)
	}

	meta := core.MovieMetadata{
		TMDBID:        body.ID,
		Title:         body.Title,
		OriginalTitle: body.OriginalTitle,
		Overview:      body.Overview,
		PosterPath:    body.PosterPath,
	}
	if body.ReleaseDate != "" {
		// A date TMDb formats in an unexpected way is treated as unknown
		// rather than failing the whole lookup.
		if date, err := time.Parse(dateLayout, body.ReleaseDate); err == nil {
			meta.ReleaseDate = date
		}
	}

	return meta, nil
}

func (c *Client) get(ctx context.Context, endpoint string, into any) error {
	if c.token == "" {
		return fmt.Errorf("%w: no TMDb token configured", core.ErrMetadataUnavailable)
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
