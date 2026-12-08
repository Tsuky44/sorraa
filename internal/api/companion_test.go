package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/api"
)

// The tests of what a companion such as MediaHub needs of the API (API-04,
// ADR 0029).

func TestSystemProvesTheKeyEvenWhereNoneIsNeeded(t *testing.T) {
	t.Parallel()
	srv, _, services := newAPIWithServices(t)
	handler := api.NewHandler(services, "9.9.9", slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, created := call(t, srv, http.MethodPost, "/api/v1/api-keys", `{"name":"MediaHub"}`)
	key := created["key"].(string)

	send := func(remote, authorization string) (int, map[string]any) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/system", nil)
		request.RemoteAddr = remote
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		var doc map[string]any
		_ = json.Unmarshal(recorder.Body.Bytes(), &doc)

		return recorder.Code, doc
	}
	access := func(doc map[string]any) map[string]any { return doc["access"].(map[string]any) }

	t.Run("keys are optional", func(t *testing.T) {
		code, doc := send("192.168.1.20:5000", "")
		if code != http.StatusOK || doc["version"] != "9.9.9" || access(doc)["via"] != "none" || access(doc)["authenticated"] != false || access(doc)["required"] != false {
			t.Errorf("without a key: status %d, body %v; want 200, version, and nothing proven", code, doc)
		}
		if code, doc := send("192.168.1.20:5000", "Bearer srr_nope"); code != http.StatusUnauthorized {
			t.Errorf("with a wrong key: status %d, body %v; want 401 even though none is needed", code, doc)
		}
		code, doc = send("192.168.1.20:5000", "Bearer "+key)
		if code != http.StatusOK || access(doc)["via"] != "key" || access(doc)["keyName"] != "MediaHub" || access(doc)["authenticated"] != true {
			t.Errorf("with the key: status %d, body %v; want it recognised as MediaHub's", code, doc)
		}
		caps, _ := doc["capabilities"].([]any)
		if doc["apiVersion"] != 1.0 || len(caps) == 0 {
			t.Errorf("body = %v, want the api version and the capabilities", doc)
		}
	})

	if resp, problem := call(t, srv, http.MethodPut, "/api/v1/api-access", `{"required":true}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api-access: %d %v", resp.StatusCode, problem)
	}
	t.Run("keys are required", func(t *testing.T) {
		if code, _ := send("192.168.1.20:5000", ""); code != http.StatusUnauthorized {
			t.Errorf("without a key: status %d, want 401", code)
		}
		if code, _ := send("192.168.1.20:5000", "Bearer srr_nope"); code != http.StatusUnauthorized {
			t.Errorf("with a wrong key: status %d, want 401", code)
		}
		code, doc := send("192.168.1.20:5000", "Bearer "+key)
		if code != http.StatusOK || access(doc)["required"] != true || access(doc)["via"] != "key" {
			t.Errorf("with the key: status %d, body %v; want 200 and required", code, doc)
		}
	})
	t.Run("this machine", func(t *testing.T) {
		code, doc := send("127.0.0.1:5000", "")
		if code != http.StatusOK || access(doc)["via"] != "local" || access(doc)["required"] != false {
			t.Errorf("from this machine: status %d, body %v; want 200 via local", code, doc)
		}
	})
}

func TestTitlesAreFoundByTheirNumbers(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	for path, want := range map[string]struct {
		tmdb, tvdb float64
		imdb       string
	}{
		"/api/v1/titles?kind=series&tvdbId=81189":     {1396, 81189, "tt0903747"},
		"/api/v1/titles?kind=series&imdbId=tt0903747": {1396, 81189, "tt0903747"},
		"/api/v1/titles?kind=movie&imdbId=tt0133093":  {603, 0, "tt0133093"},
		"/api/v1/titles?kind=movie&tmdbId=603":        {603, 0, "tt0133093"},
		"/api/v1/titles?kind=series&tmdbId=1396":      {1396, 81189, "tt0903747"},
	} {
		resp, doc := call(t, srv, http.MethodGet, path, "")
		items, _ := doc["items"].([]any)
		if resp.StatusCode != http.StatusOK || len(items) != 1 {
			t.Errorf("GET %s: status %d, body %v; want the one title", path, resp.StatusCode, doc)

			continue
		}
		title := items[0].(map[string]any)
		if title["tmdbId"] != want.tmdb || title["imdbId"] != want.imdb || (want.tvdb != 0 && title["tvdbId"] != want.tvdb) {
			t.Errorf("GET %s = %v, want TMDb %v, TVDB %v, IMDb %s", path, title, want.tmdb, want.tvdb, want.imdb)
		}
		if _, seasons := title["seasons"]; seasons {
			t.Errorf("GET %s lists seasons: a lookup is one call to the source", path)
		}
	}

	if resp, doc := call(t, srv, http.MethodGet, "/api/v1/titles?kind=series&tvdbId=1", ""); resp.StatusCode != http.StatusOK || len(doc["items"].([]any)) != 0 {
		t.Errorf("GET unknown number: status %d, body %v; want an empty list", resp.StatusCode, doc)
	}
	for _, path := range []string{
		"/api/v1/titles?kind=series",
		"/api/v1/titles?kind=series&query=bad&tvdbId=81189",
		"/api/v1/titles?kind=movie&tvdbId=81189",
		"/api/v1/titles?kind=series&tvdbId=1&imdbId=tt0903747",
		"/api/v1/titles?kind=movie&imdbId=603",
	} {
		if resp, problem := call(t, srv, http.MethodGet, path, ""); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s: status %d, body %v; want 400", path, resp.StatusCode, problem)
		}
	}
}

func TestATitleIsAddedAndFoundByAnyOfItsNumbers(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tvdbId":81189}`)
	if resp.StatusCode != http.StatusCreated || added["tmdbId"] != 1396.0 || added["tvdbId"] != 81189.0 || added["imdbId"] != "tt0903747" {
		t.Fatalf("POST /media by TVDB number: status %d, body %v; want the series with its three numbers", resp.StatusCode, added)
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","imdbId":"tt0903747"}`); resp.StatusCode != http.StatusConflict {
		t.Errorf("POST /media again by IMDb number: status %d, body %v; want 409", resp.StatusCode, problem)
	}
	call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)

	for path, want := range map[string]int{
		"/api/v1/media?tvdbId=81189":                1,
		"/api/v1/media?imdbId=tt0903747":            1,
		"/api/v1/media?tmdbId=603&kind=movie":       1,
		"/api/v1/media?tmdbId=603&kind=series":      0,
		"/api/v1/media?tvdbId=1":                    0,
		"/api/v1/media?kind=movie&imdbId=tt0903747": 0,
		"/api/v1/media":                             2,
	} {
		_, page := call(t, srv, http.MethodGet, path, "")
		if items, _ := page["items"].([]any); len(items) != want {
			t.Errorf("GET %s lists %d media, want %d (%v)", path, len(items), want, page)
		}
	}
}

func TestAnUnknownQualityProfileRefusesTheRequestAndAddsNothing(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, problem := call(t, srv, http.MethodPost, "/api/v1/requests",
		`{"kind":"movie","tmdbId":603,"qualityProfileId":99,"requester":{"name":"Ana"}}`)
	if resp.StatusCode != http.StatusNotFound || problem["code"] != "quality_profile_not_found" {
		t.Fatalf("POST /requests with profile 99: status %d, body %v; want 404 quality_profile_not_found", resp.StatusCode, problem)
	}
	if _, page := call(t, srv, http.MethodGet, "/api/v1/media", ""); len(page["items"].([]any)) != 0 {
		t.Errorf("GET /media = %v after a refused request, want an empty library", page)
	}

	resp, created := call(t, srv, http.MethodPost, "/api/v1/requests",
		`{"kind":"movie","imdbId":"tt0133093","qualityProfileId":2,"requester":{"name":"Ana","ref":"u-1"}}`)
	if resp.StatusCode != http.StatusCreated || created["tmdbId"] != 603.0 {
		t.Fatalf("POST /requests by IMDb number: status %d, body %v; want the film", resp.StatusCode, created)
	}
	_, media := call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	version := versionOf(t, media)
	if version["qualityProfileId"] != 2.0 {
		t.Errorf("version = %v, want the profile 2 the request asked for", version)
	}
}

func TestAvailabilityOfTitlesByNumber(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, absent := call(t, srv, http.MethodGet, "/api/v1/availability?kind=series&tvdbId=81189", "")
	if resp.StatusCode != http.StatusOK || absent["inLibrary"] != false || absent["state"] != "absent" || absent["mediaId"] != nil {
		t.Fatalf("GET /availability of a title not added: status %d, body %v; want absent", resp.StatusCode, absent)
	}
	if want := map[string]any{"kind": "series", "tvdbId": 81189.0}; !reflect.DeepEqual(absent["ref"], want) {
		t.Errorf("ref = %v, want the title as asked %v", absent["ref"], want)
	}

	call(t, srv, http.MethodPost, "/api/v1/requests", `{"kind":"series","tvdbId":81189,"seasons":[1],"requester":{"name":"Ana","ref":"u-1"}}`)

	resp, series := call(t, srv, http.MethodGet, "/api/v1/availability?kind=series&imdbId=tt0903747", "")
	if resp.StatusCode != http.StatusOK || series["inLibrary"] != true || series["state"] != "pending" || series["mediaId"] != 1.0 ||
		series["tmdbId"] != 1396.0 || series["tvdbId"] != 81189.0 || series["title"] != "Breaking Bad" || series["monitored"] != true {
		t.Fatalf("GET /availability of the requested series: status %d, body %v", resp.StatusCode, series)
	}
	// The order the seasons are numbered in: the aired one (ADR 0070).
	if series["episodeGroupId"] != "" {
		t.Errorf("episodeGroupId = %v, want the aired order", series["episodeGroupId"])
	}
	seasons := series["seasons"].([]any)
	first := seasons[1].(map[string]any)
	if len(seasons) != 2 || first["number"] != 1.0 || first["monitored"] != true || first["episodesTotal"] != 2.0 || first["episodesReleased"] != 1.0 {
		t.Errorf("seasons = %v, want the specials and the monitored season 1 with its episodes counted", seasons)
	}

	resp, batch := call(t, srv, http.MethodPost, "/api/v1/availability-queries",
		`{"items":[{"kind":"movie","tmdbId":603},{"kind":"series","tvdbId":81189},{"kind":"movie","imdbId":"tt0133093"}]}`)
	items, _ := batch["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 3 {
		t.Fatalf("POST /availability-queries: status %d, body %v; want three answers", resp.StatusCode, batch)
	}
	states := []any{items[0].(map[string]any)["state"], items[1].(map[string]any)["state"], items[2].(map[string]any)["state"]}
	if !reflect.DeepEqual(states, []any{"absent", "pending", "absent"}) {
		t.Errorf("states = %v, want them in the order asked", states)
	}

	for _, body := range []string{
		`{"items":[]}`,
		`{"items":[{"kind":"movie"}]}`,
		`{"items":[{"kind":"movie","tmdbId":603,"imdbId":"tt0133093"}]}`,
		`{"items":[{"kind":"movie","tvdbId":81189}]}`,
	} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1/availability-queries", body); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /availability-queries %s: status %d, body %v; want 400", body, resp.StatusCode, problem)
		}
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/availability?kind=movie", ""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET /availability without a number: status %d, body %v; want 400", resp.StatusCode, problem)
	}
}

func TestASeriesSaysWhetherItEnded(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	_, series := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`)
	if series["seriesStatus"] != "ended" {
		t.Errorf("POST /media of an ended series: seriesStatus = %v, want ended", series["seriesStatus"])
	}
	_, film := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)
	if status, ok := film["seriesStatus"]; ok {
		t.Errorf("POST /media of a film: seriesStatus = %v, want none", status)
	}

	_, page := call(t, srv, http.MethodGet, "/api/v1/media?kind=series", "")
	items, _ := page["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["seriesStatus"] != "ended" {
		t.Errorf("GET /media?kind=series = %v, want the series with its status", items)
	}
}
