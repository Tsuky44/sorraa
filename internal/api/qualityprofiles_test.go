package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

func TestQualitiesAreListedBestFirst(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, body := call(t, srv, http.MethodGet, "/api/v1/qualities", "")
	items, _ := body["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) < 20 {
		t.Fatalf("GET /qualities: status %d, %d qualities", resp.StatusCode, len(items))
	}
	want := map[string]any{"id": "remux-2160p", "name": "Remux 2160p", "resolution": float64(2160)}
	if !reflect.DeepEqual(items[0], want) {
		t.Errorf("first quality = %v, want %v", items[0], want)
	}
	if last, _ := items[len(items)-1].(map[string]any); last["id"] != "unknown" || last["resolution"] != nil {
		t.Errorf("last quality = %v, want unknown, without a resolution", last)
	}
}

func TestQualityProfilesLifeCycle(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, seeded := call(t, srv, http.MethodGet, "/api/v1/quality-profiles", "")
	if items, _ := seeded["items"].([]any); resp.StatusCode != http.StatusOK || len(items) != 3 {
		t.Fatalf("GET /quality-profiles: status %d, body %v; want the three profiles a library starts with", resp.StatusCode, seeded)
	}

	resp, created := call(t, srv, http.MethodPost, "/api/v1/quality-profiles",
		`{"name":"Mine","qualities":["webdl-1080p","hdtv-720p"],"defaultFor":["movie"]}`)
	want := map[string]any{
		"id": float64(4), "name": "Mine", "qualities": []any{"webdl-1080p", "hdtv-720p"},
		"cutoff": "webdl-1080p", "upgradesAllowed": true, "languages": []any{}, "subtitleLanguages": []any{}, "languageRequired": false, "formatScores": []any{}, "minFormatScore": 0.0, "formatScoreCutoff": 0.0, "minFormatScoreGain": 1.0, "delayHours": 0.0, "defaultFor": []any{"movie"},
		"rules": map[string]any{"sizeLimits": []any{}, "minSeeders": 0.0, "rejectUndersized": false, "packUpgradeMinEpisodes": 2.0, "upgradePauseHours": 24.0, "packForEpisode": "after_episodes"},
	}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(created, want) {
		t.Fatalf("POST: status %d, body %v\nwant %v", resp.StatusCode, created, want)
	}
	if location := resp.Header.Get("Location"); location != "/api/v1/quality-profiles/4" {
		t.Errorf("Location = %q", location)
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/4",
		`{"name":"Mine","qualities":["bluray-1080p","webdl-1080p","dvd"],"cutoff":"webdl-1080p","upgradesAllowed":false,"languages":["fr"],"languageRequired":true,"delayHours":36,"defaultFor":[],
		"rules":{"sizeLimits":[{"quality":"webdl-1080p","minPerMinute":4.5,"maxPerMinute":40,"preferredPerMinute":30}],"minSeeders":3,"rejectUndersized":true,"packUpgradeMinEpisodes":4,"upgradePauseHours":6,"preferredProtocol":"usenet","packForEpisode":"reject"}}`)
	want = map[string]any{
		"id": float64(4), "name": "Mine", "qualities": []any{"bluray-1080p", "webdl-1080p", "dvd"},
		"cutoff": "webdl-1080p", "upgradesAllowed": false, "languages": []any{"fr"}, "subtitleLanguages": []any{}, "languageRequired": true, "formatScores": []any{}, "minFormatScore": 0.0, "formatScoreCutoff": 0.0, "minFormatScoreGain": 1.0, "delayHours": 36.0, "defaultFor": []any{},
		"rules": map[string]any{
			"sizeLimits": []any{map[string]any{"quality": "webdl-1080p", "minPerMinute": 4.5, "maxPerMinute": 40.0, "preferredPerMinute": 30.0}},
			"minSeeders": 3.0, "rejectUndersized": true, "packUpgradeMinEpisodes": 4.0, "upgradePauseHours": 6.0,
			"preferredProtocol": "usenet", "packForEpisode": "reject",
		},
	}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(replaced, want) {
		t.Errorf("PUT: status %d, body %v\nwant %v", resp.StatusCode, replaced, want)
	}
	if _, read := call(t, srv, http.MethodGet, "/api/v1/quality-profiles/4", ""); !reflect.DeepEqual(read, want) {
		t.Errorf("GET after PUT = %v\nwant %v", read, want)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, srv.URL+"/api/v1/quality-profiles/4", nil)
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = deleted.Body.Close()
	if deleted.StatusCode != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", deleted.StatusCode)
	}
	if resp, _ := call(t, srv, http.MethodGet, "/api/v1/quality-profiles/4", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET after DELETE: status %d, want 404", resp.StatusCode)
	}
}

func TestQualityProfileProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"a name already used", http.MethodPost, "/quality-profiles", `{"name":"any","qualities":["dvd"]}`, http.StatusConflict, "quality_profile_exists"},
		{"no quality", http.MethodPost, "/quality-profiles", `{"name":"Empty","qualities":[]}`, http.StatusBadRequest, "invalid_request"},
		{"a language that is not a code", http.MethodPost, "/quality-profiles", `{"name":"Lang","qualities":["dvd"],"languages":["french"]}`, http.StatusBadRequest, "invalid_request"},
		{"a required language without a wanted one", http.MethodPost, "/quality-profiles", `{"name":"Req","qualities":["dvd"],"languageRequired":true}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown quality", http.MethodPost, "/quality-profiles", `{"name":"VHS","qualities":["vhs"]}`, http.StatusBadRequest, "invalid_request"},
		{"a cutoff that is not accepted", http.MethodPost, "/quality-profiles", `{"name":"Cut","qualities":["dvd"],"cutoff":"sdtv"}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown profile to read", http.MethodGet, "/quality-profiles/42", "", http.StatusNotFound, "quality_profile_not_found"},
		{"an unknown profile to replace", http.MethodPut, "/quality-profiles/42", `{"name":"X","qualities":["dvd"]}`, http.StatusNotFound, "quality_profile_not_found"},
		{"an unknown profile to remove", http.MethodDelete, "/quality-profiles/42", "", http.StatusNotFound, "quality_profile_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}
