package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

// searchableIndexer answers the recorded searches of the Newznab
// connector: two releases of The Matrix to a film search, two of the first
// episode of Breaking Bad to a series search.
func searchableIndexer(t *testing.T) *httptest.Server {
	t.Helper()

	files := map[string]string{"caps": "caps.xml", "movie": "search_movie_torznab.xml", "tvsearch": "search_tv.xml"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := files[r.URL.Query().Get("t")]
		if r.URL.Query().Get("apikey") != indexerKey {
			file = "error_credentials.xml"
		}
		data, err := os.ReadFile("../connector/indexer/newznab/testdata/" + file)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)

	return srv
}

// reasons lists the rejection reasons of a found release.
func reasons(found map[string]any) []string {
	decision, _ := found["decision"].(map[string]any)
	rejections, _ := decision["rejections"].([]any)

	out := []string{}
	for _, rejection := range rejections {
		reason, _ := rejection.(map[string]any)["reason"].(string)
		out = append(out, reason)
	}

	return out
}

func TestSearchReleases(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	remote := searchableIndexer(t)

	for _, body := range []string{
		`{"name":"Tracker","protocol":"torznab","url":"` + remote.URL + `","apiKey":"` + indexerKey + `"}`,
		`{"name":"Refused","protocol":"newznab","url":"` + remote.URL + `","apiKey":"wrong","priority":40}`,
		`{"name":"Off","protocol":"newznab","url":"` + remote.URL + `","enabled":false}`,
	} {
		if resp, created := call(t, srv, http.MethodPost, "/api/v1/indexers", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST indexer: status %d, body %v", resp.StatusCode, created)
		}
	}
	if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST media: status %d, body %v", resp.StatusCode, added)
	}

	resp, search := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search: status %d, body %v", resp.StatusCode, search)
	}
	// The title and the year, and the numbers of the film it is asked by
	// first where the indexer accepts them; no season for a film.
	wantQuery := map[string]any{"text": "The Matrix 1999", "imdbId": "tt0133093", "tmdbId": 603.0}
	if query, _ := search["query"].(map[string]any); !reflect.DeepEqual(query, wantQuery) {
		t.Errorf("query = %v, want %v", search["query"], wantQuery)
	}

	// The enabled indexers, by priority: one answered, one refused the key.
	indexers, _ := search["indexers"].([]any)
	if len(indexers) != 2 {
		t.Fatalf("indexers = %v, want the two enabled ones", indexers)
	}
	answered, _ := indexers[0].(map[string]any)
	refused, _ := indexers[1].(map[string]any)
	if answered["name"] != "Tracker" || answered["releases"] != 2.0 || answered["failure"] != nil {
		t.Errorf("first indexer = %v, want Tracker with 2 releases", answered)
	}
	if refused["name"] != "Refused" || refused["releases"] != 0.0 || refused["failure"] != "unauthorized" {
		t.Errorf("second indexer = %v, want Refused with the unauthorized failure", refused)
	}

	releases, _ := search["releases"].([]any)
	if len(releases) != 2 {
		t.Fatalf("releases = %v, want the two the tracker offers", releases)
	}
	// The default profile stops at 1080p: the 2160p remux is rejected, and
	// comes after the release that is accepted.
	first, _ := releases[0].(map[string]any)
	last, _ := releases[1].(map[string]any)
	if first["name"] != "The.Matrix.1999.FRENCH.1080p.WEB.H264-OTHER" || len(reasons(first)) != 0 ||
		first["indexer"] != "Tracker" || first["protocol"] != "torrent" || first["seeders"] != 3.0 || first["leechers"] != 1.0 || first["size"] != 8589934592.0 {
		t.Errorf("first release = %v, want the accepted 1080p one with what the tracker says of it", first)
	}
	if got := reasons(last); len(got) != 1 || got[0] != "quality_not_accepted" || last["infoUrl"] != "http://tracker.example/torrent/101" {
		t.Errorf("last release = %v, want the 2160p remux rejected for its quality", last)
	}
	// What ranks it within its quality is told (ADR 0034): three seeders
	// make a weak torrent, offered by an indexer at the default priority.
	if decision, _ := first["decision"].(map[string]any); decision["health"] != "weak" || decision["protocol"] != "torrent" ||
		decision["protocolPreferred"] != false || decision["indexerPriority"] != 25.0 {
		t.Errorf("first decision = %v, want a weak torrent from an indexer at priority 25", first["decision"])
	}
	if read, _ := first["release"].(map[string]any); read["title"] != "The Matrix" || read["resolution"] != 1080.0 {
		t.Errorf("first release was read as %v, want its title and resolution", first["release"])
	}

	// Where a release is downloaded from holds the key of the indexer: it
	// is not given away.
	raw, err := json.Marshal(search)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"RECORDED-KEY", "passkey", "magnet:", indexerKey} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the answer holds %q: %s", secret, raw)
		}
	}

	// The search was counted against the limits of the indexers asked.
	_, list := call(t, srv, http.MethodGet, "/api/v1/indexers", "")
	for _, item := range list["items"].([]any) {
		indexer, _ := item.(map[string]any)
		if want := map[string]float64{"Tracker": 1, "Refused": 1, "Off": 0}[indexer["name"].(string)]; indexer["calls"] != want {
			t.Errorf("indexer %v counts %v calls, want %v", indexer["name"], indexer["calls"], want)
		}
	}
}

func TestSearchReleasesOfAnEpisode(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	remote := searchableIndexer(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/indexers",
		`{"name":"Usenet","protocol":"newznab","url":"`+remote.URL+`","apiKey":"`+indexerKey+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST indexer: status %d, body %v", resp.StatusCode, created)
	}
	resp, series := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST media: status %d, body %v", resp.StatusCode, series)
	}
	unitID := func(season, episode float64) float64 {
		for _, item := range series["units"].([]any) {
			unit, _ := item.(map[string]any)
			if unit["kind"] == "episode" && unit["seasonNumber"] == season && unit["episodeNumber"] == episode {
				return unit["id"].(float64)
			}
		}
		t.Fatalf("no episode %vx%v in %v", season, episode, series["units"])

		return 0
	}

	resp, search := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", fmt.Sprintf(`{"unitId":%.0f}`, unitID(1, 1)))
	query, _ := search["query"].(map[string]any)
	releases, _ := search["releases"].([]any)
	if resp.StatusCode != http.StatusOK || query["text"] != "Breaking Bad" || query["season"] != 1.0 || query["episode"] != 1.0 || len(releases) != 2 {
		t.Fatalf("search: status %d, body %v; want season 1 episode 1 asked and two releases", resp.StatusCode, search)
	}
	for _, item := range releases {
		if found, _ := item.(map[string]any); len(reasons(found)) != 0 || found["protocol"] != "usenet" || found["seeders"] != nil {
			t.Errorf("release %v, want it accepted, from Usenet, without seeders", found)
		}
	}

	// The same releases, asked for the next episode, are the wrong unit.
	_, other := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", fmt.Sprintf(`{"unitId":%.0f}`, unitID(1, 2)))
	for _, item := range other["releases"].([]any) {
		if got := reasons(item.(map[string]any)); len(got) != 1 || got[0] != "wrong_unit" {
			t.Errorf("release of episode 1 asked for episode 2 rejected for %v, want wrong_unit", got)
		}
	}

	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"an unknown media", "/media/42/release-searches", "", http.StatusNotFound, "media_not_found"},
		{"an unknown unit", "/media/1/release-searches", `{"unitId":4242}`, http.StatusNotFound, "unit_not_found"},
		{"an unknown version", "/media/1/release-searches", `{"versionId":4242}`, http.StatusNotFound, "version_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, http.MethodPost, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestSearchReleasesWithoutIndexer(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST media: status %d, body %v", resp.StatusCode, added)
	}
	resp, search := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", `{}`)
	indexers, isList := search["indexers"].([]any)
	releases, alsoList := search["releases"].([]any)
	if resp.StatusCode != http.StatusOK || !isList || !alsoList || len(indexers)+len(releases) != 0 {
		t.Errorf("search: status %d, body %v; want two empty lists", resp.StatusCode, search)
	}
}

func TestAnAutomaticSearchIsQueued(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	// Asked for when the title is added, or afterwards.
	if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603,"search":true}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST media with a search: status %d, body %v", resp.StatusCode, added)
	}
	if code := status(t, srv, http.MethodPost, "/api/v1/media/1/searches"); code != http.StatusAccepted {
		t.Errorf("POST searches: status %d, want 202", code)
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/media/42/searches", ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "media_not_found" {
		t.Errorf("POST searches of an unknown media: status %d, body %v; want 404 media_not_found", resp.StatusCode, problem)
	}
}
