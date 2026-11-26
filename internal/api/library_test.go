package api_test

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// titles lists the titles of a page of the library.
func titles(page map[string]any) []string {
	items, _ := page["items"].([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		media, _ := item.(map[string]any)
		title, _ := media["title"].(string)
		out = append(out, title)
	}

	return out
}

func TestListMediaFiltersAndSortsOnTheServer(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	// The Matrix came out in 1999; Reloaded has no date; Breaking Bad has
	// its pilot out and an episode without a date.
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"movie","tmdbId":604}`, `{"kind":"series","tmdbId":1396}`} {
		if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
		}
	}

	tests := []struct {
		query string
		want  []string
	}{
		{"kind=movie&sort=title&order=desc", []string{"The Matrix Reloaded", "The Matrix"}},
		{"state=upcoming&sort=title", []string{"Breaking Bad", "The Matrix Reloaded"}},
		{"state=incomplete&state=complete&sort=title", []string{"Breaking Bad", "The Matrix"}},
		{"state=no_file&kind=series", []string{"Breaking Bad"}},
		{"yearFrom=1999&yearTo=2000", []string{"The Matrix"}},
		{"monitored=false", []string{}},
		{"q=matrix&sort=year&order=desc", []string{"The Matrix", "The Matrix Reloaded"}},
		{"sizeMax=0&tmdbId=1396&kind=series", []string{"Breaking Bad"}},
		{"addedWithinDays=1&kind=movie&sort=title", []string{"The Matrix", "The Matrix Reloaded"}},
	}
	for _, tt := range tests {
		resp, page := call(t, srv, http.MethodGet, "/api/v1/media?"+tt.query, "")
		if got := titles(page); resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, tt.want) || page["total"] != float64(len(tt.want)) {
			t.Errorf("GET /media?%s = %d %v (total %v), want %v", tt.query, resp.StatusCode, got, page["total"], tt.want)
		}
	}

	_, page := call(t, srv, http.MethodGet, "/api/v1/media?kind=series", "")
	items, _ := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("GET /media?kind=series = %v", page)
	}
	summary, _ := items[0].(map[string]any)["summary"].(map[string]any)
	want := map[string]any{
		"seasons": 1.0, "units": 2.0, "released": 1.0, "held": 0.0, "files": 0.0, "sizeOnDisk": 0.0,
		"qualities": []any{}, "audioLanguages": []any{}, "belowCutoff": 0.0, "lastRelease": "2008-01-20",
	}
	if !reflect.DeepEqual(summary, want) {
		t.Errorf("summary of the series =\n%v\nwant\n%v", summary, want)
	}

	// A sorted page goes on from the cursor of the previous one.
	_, first := call(t, srv, http.MethodGet, "/api/v1/media?sort=title&limit=2", "")
	cursor, _ := first["nextCursor"].(string)
	_, next := call(t, srv, http.MethodGet, "/api/v1/media?sort=title&limit=2&cursor="+cursor, "")
	if got := append(titles(first), titles(next)...); !reflect.DeepEqual(got, []string{"Breaking Bad", "The Matrix", "The Matrix Reloaded"}) {
		t.Errorf("sorted pages = %v", got)
	}
}

func TestListMediaRefusesCriteriaThatMakeNoSense(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	for _, query := range []string{
		"sort=rating", "order=up", "state=lost", "quality=vhs", "yearFrom=2010&yearTo=2000",
		"audioLanguage=fra", "sizeMin=10&sizeMax=5", "runtimeMin=-1", "qualityProfileId=0",
	} {
		resp, problem := call(t, srv, http.MethodGet, "/api/v1/media?"+query, "")
		if resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
			t.Errorf("GET /media?%s = %d %v, want 400 invalid_request", query, resp.StatusCode, problem)
		}
	}
}

func TestLibraryFiltersAreKeptOnTheServer(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	body := `{"name":"Séries incomplètes","criteria":{"kind":"series","state":["incomplete"],"sizeMin":53687091200,"audioLanguage":["fr"],"addedFrom":"2026-11-01T00:00:00Z"}}`

	resp, saved := call(t, srv, http.MethodPost, "/api/v1/library-filters", body)
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("Location") != "/api/v1/library-filters/1" {
		t.Fatalf("POST /library-filters = %d %v (Location %q)", resp.StatusCode, saved, resp.Header.Get("Location"))
	}
	want := map[string]any{
		"id": 1.0, "name": "Séries incomplètes",
		"criteria": map[string]any{
			"kind": "series", "state": []any{"incomplete"}, "sizeMin": 53687091200.0, "audioLanguage": []any{"fr"},
			"addedFrom": "2026-11-01T00:00:00Z",
		},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Errorf("saved filter =\n%v\nwant\n%v", saved, want)
	}

	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/library-filters", `{"name":"SÉRIES INCOMPLÈTES","criteria":{}}`); resp.StatusCode != http.StatusConflict || problem["code"] != "library_filter_exists" {
		t.Errorf("a second filter of that name = %d %v, want 409 library_filter_exists", resp.StatusCode, problem)
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/library-filters", `{"name":"Bad","criteria":{"state":["lost"]}}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("criteria that make no sense = %d %v, want 400", resp.StatusCode, problem)
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/library-filters/1", `{"name":"Films","criteria":{"kind":"movie"}}`)
	if resp.StatusCode != http.StatusOK || replaced["name"] != "Films" {
		t.Errorf("PUT /library-filters/1 = %d %v", resp.StatusCode, replaced)
	}
	_, listed := call(t, srv, http.MethodGet, "/api/v1/library-filters", "")
	if items, _ := listed["items"].([]any); len(items) != 1 || !reflect.DeepEqual(items[0], replaced) {
		t.Errorf("GET /library-filters = %v, want the replaced filter", listed)
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/library-filters/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /library-filters/1 = %d, want 204", code)
	}
	if resp, problem := call(t, srv, http.MethodDelete, "/api/v1/library-filters/1", ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "library_filter_not_found" {
		t.Errorf("second DELETE = %d %v, want 404 library_filter_not_found", resp.StatusCode, problem)
	}
}

func TestLibraryItemsListTheLibraryWithoutUnitsAndFiles(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"movie","tmdbId":604}`, `{"kind":"series","tmdbId":1396}`} {
		if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
		}
	}

	// The same criteria keep the same media, in the same order, as GET /media.
	for _, query := range []string{
		"sort=title", "kind=movie&sort=title&order=desc", "state=upcoming&sort=title", "q=matrix&sort=year&order=desc",
		"tmdbId=1396&kind=series", "monitored=false", "sort=title&limit=2",
	} {
		_, media := call(t, srv, http.MethodGet, "/api/v1/media?"+query, "")
		resp, items := call(t, srv, http.MethodGet, "/api/v1/library/items?"+query, "")
		if got, want := titles(items), titles(media); resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, want) ||
			items["total"] != media["total"] || (items["nextCursor"] == nil) != (media["nextCursor"] == nil) {
			t.Errorf("GET /library/items?%s = %d %v (total %v), want %v (total %v) as GET /media", query, resp.StatusCode, got, items["total"], want, media["total"])
		}
	}

	resp, page := call(t, srv, http.MethodGet, "/api/v1/library/items?kind=series", "")
	items, _ := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("GET /library/items?kind=series = %v", page)
	}
	item, _ := items[0].(map[string]any)
	if _, has := item["units"]; has {
		t.Errorf("an item carries its units: %v", item)
	}
	summary, _ := item["summary"].(map[string]any)
	versions, _ := item["versions"].([]any)
	if summary["released"] != 1.0 || len(versions) != 1 || item["title"] != "Breaking Bad" || item["tmdbId"] != 1396.0 {
		t.Errorf("item = %v, want Breaking Bad with its summary and its version", item)
	}
	if item["seriesStatus"] != "ended" {
		t.Errorf("item seriesStatus = %v, want ended (ADR 0048)", item["seriesStatus"])
	}
	if tag := resp.Header.Get("ETag"); !strings.HasPrefix(tag, `W/"`) || resp.Header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("ETag %q, Cache-Control %q; want a weak tag, asked again every time", tag, resp.Header.Get("Cache-Control"))
	}

	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/library/items?limit=501", ""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("limit=501 = %d %v, want 400", resp.StatusCode, problem)
	}
}

func TestLibraryItemsAreNotSentAgainWhileTheyAreTheSame(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
	}
	get := func(ifNoneMatch string) (answer, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/v1/library/items?sort=title", nil)
		if err != nil {
			t.Fatal(err)
		}
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}

		return answer{StatusCode: resp.StatusCode, Header: resp.Header}, body
	}

	first, _ := get("")
	tag := first.Header.Get("ETag")
	for _, header := range []string{tag, strings.TrimPrefix(tag, "W/"), `W/"other", ` + tag} {
		if resp, body := get(header); resp.StatusCode != http.StatusNotModified || len(body) != 0 || resp.Header.Get("ETag") != tag {
			t.Errorf("If-None-Match %s = %d with %d bytes (ETag %q), want 304, no body, the same tag", header, resp.StatusCode, len(body), resp.Header.Get("ETag"))
		}
	}
	if resp, _ := get(`W/"other"`); resp.StatusCode != http.StatusOK {
		t.Errorf("If-None-Match of another page = %d, want 200", resp.StatusCode)
	}

	if resp, doc := call(t, srv, http.MethodPatch, "/api/v1/media/1", `{"monitored":false}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /media/1 = %d %v", resp.StatusCode, doc)
	}
	if resp, body := get(tag); resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == tag || !strings.Contains(string(body), `"monitored":false`) {
		t.Errorf("after a change: %d, ETag %q (was %q), body %s; want 200 with the change and a new tag", resp.StatusCode, resp.Header.Get("ETag"), tag, body)
	}
}
