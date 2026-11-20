package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

// The words of a name nothing recognised are given back: a decision made on
// such a name is uncertain.
func TestEvaluateAReleaseNameTellsTheWordsNotRecognised(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, got := call(t, srv, http.MethodPost, "/api/v1/release-evaluations",
		`{"name":"Movie.2010.1080p.BluRay.FOOBAR.x264-GRP","qualityProfileId":1}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %v", resp.StatusCode, got)
	}
	release, _ := got["release"].(map[string]any)
	if want := []any{"FOOBAR"}; !reflect.DeepEqual(release["unknownWords"], want) {
		t.Errorf("release.unknownWords = %v, want %v", release["unknownWords"], want)
	}
}
