package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

func TestCustomFormatsLifeCycle(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/custom-formats",
		`{"name":"x265","conditions":[{"kind":"video_codec","value":"H265"},{"kind":"group","value":"EVO","negate":true}]}`)
	want := map[string]any{
		"id": 1.0, "name": "x265", "inFilename": false,
		"conditions": []any{
			map[string]any{"kind": "video_codec", "value": "h265", "negate": false},
			map[string]any{"kind": "group", "value": "evo", "negate": true},
		},
	}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(created, want) || resp.Header.Get("Location") != "/api/v1/custom-formats/1" {
		t.Fatalf("POST: status %d, location %q, body %v\nwant %v", resp.StatusCode, resp.Header.Get("Location"), created, want)
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/custom-formats/1", `{"name":"HEVC","conditions":[{"kind":"name","value":"\\bhevc\\b"}]}`)
	want = map[string]any{"id": 1.0, "name": "HEVC", "inFilename": false, "conditions": []any{map[string]any{"kind": "name", "value": `\bhevc\b`, "negate": false}}}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(replaced, want) {
		t.Errorf("PUT: status %d, body %v\nwant %v", resp.StatusCode, replaced, want)
	}
	_, list := call(t, srv, http.MethodGet, "/api/v1/custom-formats", "")
	if !reflect.DeepEqual(list["items"], []any{want}) {
		t.Errorf("GET = %v, want the one format", list)
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/custom-formats/1"); code != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", code)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"no condition", http.MethodPost, "/custom-formats", `{"name":"Empty","conditions":[]}`, http.StatusBadRequest, "invalid_request"},
		{"a pattern that does not compile", http.MethodPost, "/custom-formats", `{"name":"Bad","conditions":[{"kind":"name","value":"("}]}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown format to replace", http.MethodPut, "/custom-formats/42", `{"name":"X","conditions":[{"kind":"group","value":"a"}]}`, http.StatusNotFound, "custom_format_not_found"},
		{"an unknown format to remove", http.MethodDelete, "/custom-formats/42", "", http.StatusNotFound, "custom_format_not_found"},
		{"a score for an unknown format", http.MethodPost, "/quality-profiles", `{"name":"Scored","qualities":["dvd"],"formatScores":[{"formatId":42,"score":5}]}`, http.StatusNotFound, "custom_format_not_found"},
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

func TestAProfileScoresCustomFormatsInTheDecision(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	for _, body := range []string{
		`{"name":"x265","conditions":[{"kind":"video_codec","value":"h265"}]}`,
		`{"name":"Forbidden words","conditions":[{"kind":"name","value":"\\b(hdcam|korsub)\\b"}]}`,
	} {
		if resp, created := call(t, srv, http.MethodPost, "/api/v1/custom-formats", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST format: status %d, body %v", resp.StatusCode, created)
		}
	}
	resp, profile := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/1",
		`{"name":"HD 1080p","qualities":["webdl-1080p"],"formatScores":[{"formatId":1,"score":50},{"formatId":2,"score":-1000}],"minFormatScore":0}`)
	wantScores := []any{map[string]any{"formatId": 1.0, "score": 50.0}, map[string]any{"formatId": 2.0, "score": -1000.0}}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(profile["formatScores"], wantScores) || profile["minFormatScore"] != 0.0 {
		t.Fatalf("PUT profile: status %d, body %v", resp.StatusCode, profile)
	}

	_, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations", `{"name":"Show.S01E01.1080p.WEB-DL.H.265-GRP","qualityProfileId":1}`)
	decision, _ := got["decision"].(map[string]any)
	wantFormats := []any{map[string]any{"id": 1.0, "name": "x265", "score": 50.0}}
	if decision["accepted"] != true || decision["formatScore"] != 50.0 || !reflect.DeepEqual(decision["formats"], wantFormats) {
		t.Errorf("decision = %v, want accepted with %v", decision, wantFormats)
	}

	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations", `{"name":"Show.S01E01.KORSUB.1080p.WEB-DL.H.265-GRP","qualityProfileId":1}`)
	decision, _ = got["decision"].(map[string]any)
	wantRejections := []any{map[string]any{"reason": "format_score_too_low", "score": -950.0, "minimum": 0.0}}
	if decision["accepted"] != false || !reflect.DeepEqual(decision["rejections"], wantRejections) {
		t.Errorf("decision = %v, want rejected for %v", decision, wantRejections)
	}

	// The same quality is held with a lower score: the release replaces it.
	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Show.S01E01.1080p.WEB-DL.H.265-GRP","qualityProfileId":1,"heldQuality":"webdl-1080p","heldFormatScore":0}`)
	if decision, _ := got["decision"].(map[string]any); decision["accepted"] != true || decision["upgrade"] != true {
		t.Errorf("a better score over the same quality: %v, want an accepted upgrade", decision)
	}
}
