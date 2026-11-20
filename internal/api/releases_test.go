package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

func TestEvaluateAReleaseName(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	// Profile 1, HD 1080p: Bluray 1080p first of 8, the cutoff too.
	resp, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Breaking.Bad.S05E15E16.MULTi.1080p.WEB-DL.DD5.1.H.264-GRP","qualityProfileId":1}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %v", resp.StatusCode, got)
	}
	wantRelease := map[string]any{
		"title": "Breaking Bad", "seasons": []any{5.0}, "episodes": []any{15.0, 16.0},
		"quality": "webdl-1080p", "source": "webdl", "resolution": 1080.0, "remux": false, "light": false,
		"videoCodec": "h264", "audioCodec": "ac3", "audioChannels": "5.1", "hdr": []any{}, "languages": []any{"multi"}, "subtitleLanguages": []any{},
		"group": "GRP", "proper": false, "repack": false, "revision": 1.0,
	}
	if !reflect.DeepEqual(got["release"], wantRelease) {
		t.Errorf("release = %v\nwant %v", got["release"], wantRelease)
	}
	wantDecision := map[string]any{
		"accepted": true, "upgrade": false, "quality": "webdl-1080p", "qualityRank": 2.0, "qualityCount": 8.0,
		"revision": 1.0, "formats": []any{}, "formatScore": 0.0, "rejections": []any{},
	}
	if !reflect.DeepEqual(got["decision"], wantDecision) {
		t.Errorf("decision = %v\nwant %v", got["decision"], wantDecision)
	}

	// The same release when the version already holds the cutoff quality.
	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Breaking.Bad.S05E15.720p.HDTV.x264-GRP","qualityProfileId":1,"heldQuality":"bluray-1080p"}`)
	decision, _ := got["decision"].(map[string]any)
	wantRejections := []any{map[string]any{"reason": "cutoff_met", "quality": "bluray-1080p", "cutoff": "bluray-1080p"}}
	if decision["accepted"] != false || !reflect.DeepEqual(decision["rejections"], wantRejections) {
		t.Errorf("decision = %v\nwant rejected for %v", decision, wantRejections)
	}

	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations", `{"name":"Old.Movie.1954.DVDRip.XviD-GRP","qualityProfileId":1}`)
	decision, _ = got["decision"].(map[string]any)
	wantRejections = []any{map[string]any{"reason": "quality_not_accepted", "quality": "dvd"}}
	if _, ranked := decision["qualityRank"]; ranked || !reflect.DeepEqual(decision["rejections"], wantRejections) {
		t.Errorf("decision = %v\nwant rejected for %v, without a rank", decision, wantRejections)
	}
}

func TestEvaluateAReleaseNameProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"no name", `{"name":"  ","qualityProfileId":1}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown profile", `{"name":"A.2020.1080p.WEB-DL","qualityProfileId":42}`, http.StatusNotFound, "quality_profile_not_found"},
		{"an unknown held quality", `{"name":"A.2020.1080p.WEB-DL","qualityProfileId":1,"heldQuality":"vhs"}`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, http.MethodPost, "/api/v1/release-evaluations", tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestEvaluateAReleaseNameAgainstAWantedLanguage(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	// HD 1080p now wants French.
	if resp, body := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/1",
		`{"name":"HD 1080p","qualities":["bluray-1080p","webdl-1080p","hdtv-720p"],"languages":["fr"]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT profile: status %d, body %v", resp.StatusCode, body)
	}

	// The French release replaces the English Blu-ray, though the cutoff is met.
	_, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Show.S01E01.FRENCH.720p.HDTV.x264-GRP","qualityProfileId":1,"heldQuality":"bluray-1080p","heldLanguages":["en"]}`)
	decision, _ := got["decision"].(map[string]any)
	if decision["accepted"] != true || decision["upgrade"] != true || decision["language"] != "wanted" {
		t.Errorf("a French release over an English file: %v, want an accepted upgrade", decision)
	}

	// The other way round, the better quality is refused.
	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Show.S01E01.1080p.BluRay.x264-GRP","qualityProfileId":1,"heldQuality":"hdtv-720p","heldLanguages":["fr"]}`)
	decision, _ = got["decision"].(map[string]any)
	wantRejections := []any{map[string]any{"reason": "language_not_wanted", "quality": "hdtv-720p"}}
	if decision["language"] != "other" || !reflect.DeepEqual(decision["rejections"], wantRejections) {
		t.Errorf("a release without the wanted language over a French file: %v\nwant rejected for %v", decision, wantRejections)
	}
}

func TestEvaluateAReleaseNameWhenTheLanguageIsRequired(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, body := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/1",
		`{"name":"HD 1080p","qualities":["bluray-1080p","webdl-1080p"],"languages":["fr"],"languageRequired":true}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT profile: status %d, body %v", resp.StatusCode, body)
	}

	_, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations", `{"name":"Show.S01E01.1080p.WEB-DL.H.264-GRP","qualityProfileId":1}`)
	decision, _ := got["decision"].(map[string]any)
	wantRejections := []any{map[string]any{"reason": "language_required"}}
	if decision["accepted"] != false || !reflect.DeepEqual(decision["rejections"], wantRejections) {
		t.Errorf("a release without the required language: %v\nwant rejected for %v", decision, wantRejections)
	}

	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations", `{"name":"Show.S01E01.MULTi.VFF.1080p.WEB-DL.H.264-GRP","qualityProfileId":1}`)
	if decision, _ := got["decision"].(map[string]any); decision["accepted"] != true {
		t.Errorf("a release with several audio tracks, French among them: %v, want it accepted", decision)
	}

	// Without an indexer to say what it holds, MULTi alone guarantees no
	// language (ADR 0032).
	_, got = call(t, srv, http.MethodPost, "/api/v1/release-evaluations", `{"name":"Show.S01E01.MULTi.1080p.WEB-DL.H.264-GRP","qualityProfileId":1}`)
	if decision, _ := got["decision"].(map[string]any); !reflect.DeepEqual(decision["rejections"], wantRejections) {
		t.Errorf("a MULTi release from no indexer: %v, want rejected for %v", decision, wantRejections)
	}
}

func TestEvaluateAReleaseNameOfATitleMadeInTheWantedLanguage(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, body := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/1",
		`{"name":"HD 1080p","qualities":["webdl-1080p"],"languages":["fr"],"languageRequired":true}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT profile: status %d, body %v", resp.StatusCode, body)
	}

	// The name states no language: the original one of the title counts.
	for original, want := range map[string]bool{"fr": true, "en": false} {
		_, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
			`{"name":"Lupin.S01E01.1080p.WEB-DL.H.264-GRP","qualityProfileId":1,"originalLanguage":"`+original+`"}`)
		if decision, _ := got["decision"].(map[string]any); decision["accepted"] != want {
			t.Errorf("a silent release of a title made in %q: %v, want accepted = %v", original, decision, want)
		}
	}
}
