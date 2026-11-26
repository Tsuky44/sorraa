package api_test

import (
	"net/http"
	"reflect"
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
