package api_test

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestRefreshMediaBringsInWhatTheSourceGained(t *testing.T) {
	t.Parallel()
	srv, source := newAPIWithSource(t)

	if resp, _ := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("add: status %d", resp.StatusCode)
	}

	resp, same := call(t, srv, http.MethodPost, "/api/v1/media/1/refresh", "")
	if changes, ok := same["changes"].([]any); resp.StatusCode != http.StatusOK || !ok || len(changes) != 0 {
		t.Fatalf("refresh without news: status %d, body %v; want 200 and an empty list of changes", resp.StatusCode, same)
	}

	// The source moves the pilot by a day and gains a third episode.
	breakingBad := source[1396]
	breakingBad.Seasons = []core.SeasonMetadata{
		breakingBad.Seasons[0],
		{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "Pilot", ReleaseDate: time.Date(2008, 1, 21, 0, 0, 0, 0, time.UTC)},
			{Number: 2, Title: "Cat's in the Bag..."},
			{Number: 3, Title: "...And the Bag's in the River", ReleaseDate: time.Date(2008, 2, 10, 0, 0, 0, 0, time.UTC)},
		}},
	}
	source[1396] = breakingBad

	resp, refreshed := call(t, srv, http.MethodPost, "/api/v1/media/1/refresh", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh: status %d, body %v", resp.StatusCode, refreshed)
	}
	wantChanges := []any{
		map[string]any{
			"kind": "release_date_changed", "unitKind": "episode", "seasonNumber": float64(1), "episodeNumber": float64(1),
			"title": "Pilot", "oldReleaseDate": "2008-01-20", "newReleaseDate": "2008-01-21",
		},
		map[string]any{
			"kind": "unit_added", "unitKind": "episode", "seasonNumber": float64(1), "episodeNumber": float64(3),
			"title": "...And the Bag's in the River", "newReleaseDate": "2008-02-10",
		},
	}
	if !reflect.DeepEqual(refreshed["changes"], wantChanges) {
		t.Errorf("changes = %v\nwant %v", refreshed["changes"], wantChanges)
	}
	media, _ := refreshed["media"].(map[string]any)
	if units, _ := media["units"].([]any); len(units) != 6 || media["refreshedAt"] != "2026-10-09T10:00:00Z" {
		t.Errorf("media = %v, want 6 units and the time of the refresh", media)
	}

	// What the refresh answered is what the library now holds.
	if _, read := call(t, srv, http.MethodGet, "/api/v1/media/1", ""); !reflect.DeepEqual(read, media) {
		t.Errorf("GET after the refresh = %v\nwant %v", read, media)
	}
}

func TestRefreshMediaProblems(t *testing.T) {
	t.Parallel()
	srv, source := newAPIWithSource(t)

	if resp, _ := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":604}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("add: status %d", resp.StatusCode)
	}

	resp, problem := call(t, srv, http.MethodPost, "/api/v1/media/42/refresh", "")
	if resp.StatusCode != http.StatusNotFound || problem["code"] != "media_not_found" {
		t.Errorf("refresh of an unknown media: status %d, body %v", resp.StatusCode, problem)
	}

	delete(source, 604)
	resp, problem = call(t, srv, http.MethodPost, "/api/v1/media/1/refresh", "")
	if resp.StatusCode != http.StatusNotFound || problem["code"] != "title_not_found" {
		t.Errorf("refresh of a title the source lost: status %d, body %v", resp.StatusCode, problem)
	}
}
