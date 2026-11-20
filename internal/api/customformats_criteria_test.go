package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

func TestCustomFormatsLookAtTheServiceTheBitsAndTheFrenchDub(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	for _, body := range []string{
		`{"name":"Amazon","conditions":[{"kind":"streaming_service","value":"AMZN"}]}`,
		`{"name":"Ten bits","conditions":[{"kind":"bit_depth","value":"10"}]}`,
		`{"name":"Quebec dub","conditions":[{"kind":"french_variant","value":"vfq"}]}`,
		`{"name":"Light episode","conditions":[{"kind":"release_type","value":"episode"},{"kind":"size","value":"-4"}]}`,
	} {
		if resp, created := call(t, srv, http.MethodPost, "/api/v1/custom-formats", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST format %s: status %d, body %v", body, resp.StatusCode, created)
		}
	}
	resp, profile := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/1",
		`{"name":"HD 1080p","qualities":["webdl-1080p"],"formatScores":[{"formatId":1,"score":10},{"formatId":2,"score":5},{"formatId":3,"score":-100},{"formatId":4,"score":1}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT profile: status %d, body %v", resp.StatusCode, profile)
	}

	// The name says the service, the bits and the dub; the size is not
	// known in an evaluation, so the light episode format does not hold.
	_, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Show.S01E01.MULTi.VFQ.1080p.AMZN.WEB-DL.H.265.10bit-GRP","qualityProfileId":1}`)
	release, _ := got["release"].(map[string]any)
	if release["streamingService"] != "amzn" || release["bitDepth"] != 10.0 || release["frenchVariant"] != "vfq" ||
		!reflect.DeepEqual(release["languages"], []any{"fr", "multi"}) {
		t.Errorf("release = %v, want amzn, 10 bits, the Quebec dub, and French among the languages", release)
	}
	decision, _ := got["decision"].(map[string]any)
	// In the order of the formats, by name.
	wantFormats := []any{
		map[string]any{"id": 1.0, "name": "Amazon", "score": 10.0},
		map[string]any{"id": 3.0, "name": "Quebec dub", "score": -100.0},
		map[string]any{"id": 2.0, "name": "Ten bits", "score": 5.0},
	}
	if !reflect.DeepEqual(decision["formats"], wantFormats) || decision["formatScore"] != -85.0 {
		t.Errorf("decision = %v, want the formats %v", decision, wantFormats)
	}

	for _, body := range []string{
		`{"name":"Bad size","conditions":[{"kind":"size","value":"5-1"}]}`,
		`{"name":"Bad type","conditions":[{"kind":"release_type","value":"movie"}]}`,
		`{"name":"Bad dub","conditions":[{"kind":"french_variant","value":"vfb"}]}`,
	} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1/custom-formats", body); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
			t.Errorf("POST %s: status %d, body %v; want 400 invalid_request", body, resp.StatusCode, problem)
		}
	}
}
