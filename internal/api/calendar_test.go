package api_test

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestCalendar(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	// The film came out on 1999-03-31, the pilot of the series on
	// 2008-01-20; the clock of the test is 2026-10-09.
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"series","tmdbId":1396}`} {
		if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST media: status %d, body %v", resp.StatusCode, added)
		}
	}

	film := map[string]any{
		"mediaId": 1.0, "mediaTitle": "The Matrix", "mediaKind": "movie", "tmdbId": 603.0, "imdbId": "tt0133093", "unitId": 1.0, "unitKind": "movie",
		"date": "1999-03-31", "monitored": true, "status": "missing",
	}
	pilot := map[string]any{
		"mediaId": 2.0, "mediaTitle": "Breaking Bad", "mediaKind": "series", "tmdbId": 1396.0, "tvdbId": 81189.0, "imdbId": "tt0903747", "unitId": 5.0, "unitKind": "episode",
		"seasonNumber": 1.0, "episodeNumber": 1.0, "title": "Pilot", "date": "2008-01-20", "monitored": true, "status": "missing",
	}
	resp, calendar := call(t, srv, http.MethodGet, "/api/v1/calendar?from=1999-01-01&to=1999-12-31", "")
	if resp.StatusCode != http.StatusOK || calendar["from"] != "1999-01-01" || calendar["to"] != "1999-12-31" || !reflect.DeepEqual(calendar["items"], []any{film}) {
		t.Errorf("GET calendar of 1999: status %d, body %v; want %v", resp.StatusCode, calendar, film)
	}
	// Films and series are on the same calendar; both ends are included.
	if _, day := call(t, srv, http.MethodGet, "/api/v1/calendar?from=2008-01-20&to=2008-01-20", ""); !reflect.DeepEqual(day["items"], []any{pilot}) {
		t.Errorf("GET calendar of the day of the pilot = %v; want %v", day["items"], pilot)
	}

	// Without days: from a week ago to four weeks later.
	_, current := call(t, srv, http.MethodGet, "/api/v1/calendar", "")
	if items, _ := current["items"].([]any); current["from"] != "2026-10-02" || current["to"] != "2026-10-30" || len(items) != 0 {
		t.Errorf("GET calendar without days = %v; want 2026-10-02 to 2026-10-30, empty", current)
	}

	for name, query := range map[string]string{
		"the days the wrong way round": "?from=2008-12-31&to=1999-01-01",
		"more than a year":             "?from=1999-01-01&to=2000-06-01",
		"a day that is not one":        "?from=yesterday",
	} {
		if resp, problem := call(t, srv, http.MethodGet, "/api/v1/calendar"+query, ""); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
			t.Errorf("GET calendar, %s: status %d, body %v; want 400 invalid_request", name, resp.StatusCode, problem)
		}
	}

	// The file calendar applications subscribe to.
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/v1/calendar.ics", nil)
	if err != nil {
		t.Fatal(err)
	}
	feed, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = feed.Body.Close() }()
	body, err := io.ReadAll(feed.Body)
	if err != nil {
		t.Fatal(err)
	}
	if feed.StatusCode != http.StatusOK || !strings.HasPrefix(feed.Header.Get("Content-Type"), "text/calendar") ||
		!strings.HasPrefix(string(body), "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(string(body), "END:VCALENDAR\r\n") {
		t.Errorf("GET calendar.ics: status %d, type %q, body %q; want an iCalendar file", feed.StatusCode, feed.Header.Get("Content-Type"), body)
	}
}
