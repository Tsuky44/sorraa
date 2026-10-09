package tmdb_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/metadata/tmdb"
	"github.com/Tsuky44/sorraa/internal/core"
)

// TestLive runs the connector against the real TMDb. The recorded answers
// the other tests use were written from its documentation: this is what
// tells whether they still look like the real thing.
//
// It needs the network and a credential, so it only runs when
// SORRAA_TMDB_TOKEN is set:
//
//	SORRAA_TMDB_TOKEN=... go test ./internal/connector/metadata/tmdb -run TestLive -v
func TestLive(t *testing.T) {
	credential := os.Getenv("SORRAA_TMDB_TOKEN")
	if credential == "" {
		t.Skip("SORRAA_TMDB_TOKEN is not set")
	}
	client := tmdb.New(tmdb.Config{Token: credential}, &http.Client{Timeout: 30 * time.Second})
	ctx := context.Background()

	var posterPath string
	t.Run("a film", func(t *testing.T) {
		film, err := client.Title(ctx, core.MediaKindMovie, 603)
		if err != nil {
			t.Fatalf("Title() error = %v", err)
		}
		if film.TMDBID != 603 || film.Title == "" || film.Overview == "" || film.PosterPath == "" || film.ReleaseDate.Year() != 1999 {
			t.Errorf("Title() = %+v, want a complete film released in 1999", film)
		}
		posterPath = film.PosterPath
	})

	t.Run("a series with its seasons and episodes", func(t *testing.T) {
		series, err := client.Title(ctx, core.MediaKindSeries, 1396)
		if err != nil {
			t.Fatalf("Title() error = %v", err)
		}
		if series.Title == "" || series.ReleaseDate.Year() != 2008 || len(series.Seasons) < 5 {
			t.Fatalf("Title() = %q, first aired %v, %d seasons; want an ended series of five seasons",
				series.Title, series.ReleaseDate, len(series.Seasons))
		}
		for _, season := range series.Seasons {
			if season.Title == "" || len(season.Episodes) == 0 {
				t.Errorf("season %d = %q with %d episodes", season.Number, season.Title, len(season.Episodes))
			}
			for _, episode := range season.Episodes {
				// Specials are known to lack an air date at times; an
				// episode of an ended season is not.
				undated := episode.ReleaseDate.IsZero() && season.Number != 0
				if episode.Number <= 0 || episode.Title == "" || undated {
					t.Errorf("season %d episode = %+v, want a number, a title and an air date", season.Number, episode)
				}
			}
		}
		// What the source gives must be something the library accepts.
		if _, err := core.NewMedia(series, time.Now()); err != nil {
			t.Errorf("NewMedia() of the real series: %v", err)
		}
	})

	t.Run("a search of each kind", func(t *testing.T) {
		for kind, query := range map[core.MediaKind]string{core.MediaKindMovie: "the matrix", core.MediaKindSeries: "breaking bad"} {
			found, err := client.Search(ctx, kind, query)
			if err != nil {
				t.Fatalf("Search(%s) error = %v", kind, err)
			}
			if len(found) == 0 || len(found) > 20 || found[0].Title == "" || found[0].TMDBID <= 0 || found[0].ReleaseDate.IsZero() {
				t.Errorf("Search(%s) = %d titles, first %+v", kind, len(found), found)
			}
		}
	})

	t.Run("an unknown title", func(t *testing.T) {
		if _, err := client.Title(ctx, core.MediaKindMovie, 999999999); !errors.Is(err, core.ErrTitleNotFound) {
			t.Errorf("Title() error = %v, want %v", err, core.ErrTitleNotFound)
		}
	})

	t.Run("a poster", func(t *testing.T) {
		if posterPath == "" {
			t.Skip("no poster path to ask for")
		}
		image, err := client.Poster(ctx, posterPath[1:])
		if err != nil {
			t.Fatalf("Poster() error = %v", err)
		}
		if kind := http.DetectContentType(image); kind != "image/jpeg" {
			t.Errorf("Poster() is %s (%d bytes), want a JPEG", kind, len(image))
		}
	})
}
