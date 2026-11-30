package api_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"testing"
)

// id returns the identifier of a resource as a path segment.
func id(resource map[string]any) string {
	number, _ := resource["id"].(float64)

	return strconv.Itoa(int(number))
}

func containsOutcome(outcomes []any, want map[string]any) bool {
	for _, outcome := range outcomes {
		if reflect.DeepEqual(outcome, want) {
			return true
		}
	}

	return false
}

// draftOf writes a stored profile back as the draft that says the same.
func draftOf(t *testing.T, profile map[string]any) string {
	t.Helper()

	draft := map[string]any{}
	for _, key := range []string{
		"name", "qualities", "cutoff", "languages", "languageRequired", "formatScores", "minFormatScore", "formatScoreCutoff", "minFormatScoreGain",
	} {
		draft[key] = profile[key]
	}
	written, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}

	return string(written)
}

func TestFormatLaddersLifeCycle(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/format-ladders",
		`{"name":"Size","perEpisode":true,"tiers":[
			{"name":"Light","conditions":[{"kind":"size","value":"0-5"}]},
			{"name":"Heavy","conditions":[{"kind":"size","value":"5-"}]}]}`)
	tier := func(id float64, name, bounds string, position float64) map[string]any {
		return map[string]any{
			"id": id, "name": name, "inFilename": false, "ladderId": 1.0, "ladderName": "Size", "position": position,
			"conditions": []any{map[string]any{"kind": "size", "value": bounds, "negate": false}},
		}
	}
	want := map[string]any{"id": 1.0, "name": "Size", "perEpisode": true, "tiers": []any{tier(1, "Light", "0-5", 0), tier(2, "Heavy", "5-", 1)}}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(created, want) || resp.Header.Get("Location") != "/api/v1/format-ladders/1" {
		t.Fatalf("POST: status %d, body %v\nwant %v", resp.StatusCode, created, want)
	}

	// A profile scores a tier and forbids another; the decision names the
	// ladder and refuses the forbidden tier.
	resp, profile := call(t, srv, http.MethodPost, "/api/v1/quality-profiles",
		`{"name":"Scored","qualities":["webdl-1080p"],"formatScores":[{"formatId":1,"score":800},{"formatId":2,"score":0,"forbidden":true}],
		  "formatScoreCutoff":2800,"minFormatScoreGain":50}`)
	wantScores := []any{map[string]any{"formatId": 1.0, "score": 800.0}, map[string]any{"formatId": 2.0, "score": 0.0, "forbidden": true}}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(profile["formatScores"], wantScores) ||
		profile["formatScoreCutoff"] != 2800.0 || profile["minFormatScoreGain"] != 50.0 {
		t.Fatalf("POST profile: status %d, body %v", resp.StatusCode, profile)
	}

	_, simulated := call(t, srv, http.MethodPost, "/api/v1/quality-profile-simulations",
		`{"profiles":[{"name":"Draft","qualities":["webdl-1080p"],"formatScores":[{"formatId":1,"score":800},{"formatId":2,"score":0,"forbidden":true}]}],
		  "releases":[{"name":"Show.S01E01.1080p.WEB-DL.x264-GRP","size":1073741824},
		              {"name":"Show.S01.1080p.WEB-DL.x264-GRP","size":64424509440,"packEpisodes":20},
		              {"name":"Show.S01E02.1080p.WEB-DL.x264-GRP","size":9663676416}]}`)
	items, _ := simulated["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("simulation = %v, want three releases", simulated)
	}
	decision := func(i int) map[string]any {
		entry, _ := items[i].(map[string]any)
		decisions, _ := entry["decisions"].([]any)
		first, _ := decisions[0].(map[string]any)

		return first
	}
	light := []any{map[string]any{"id": 1.0, "name": "Light", "score": 800.0, "ladder": "Size"}}
	if got := decision(0); got["accepted"] != true || !reflect.DeepEqual(got["formats"], light) {
		t.Errorf("a light episode: %v, want it accepted on the tier Light", got)
	}
	if got := decision(1); got["accepted"] != true || !reflect.DeepEqual(got["formats"], light) {
		t.Errorf("a pack of 20 episodes and 60 GB: %v, want it weighed per episode, on the tier Light", got)
	}
	heavy := decision(2)
	rejections, _ := heavy["rejections"].([]any)
	if heavy["accepted"] != false || len(rejections) != 1 ||
		!reflect.DeepEqual(rejections[0], map[string]any{"reason": "format_forbidden", "format": "Heavy"}) {
		t.Errorf("a heavy episode: %v, want it refused for the forbidden tier", heavy)
	}

	// Replacing keeps the tier that is named and its score.
	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/format-ladders/1",
		`{"name":"Size","tiers":[{"id":1,"name":"Light","conditions":[{"kind":"size","value":"0-4"}]},{"name":"Medium","conditions":[{"kind":"size","value":"4-"}]}]}`)
	if resp.StatusCode != http.StatusOK || replaced["perEpisode"] != false {
		t.Fatalf("PUT: status %d, body %v", resp.StatusCode, replaced)
	}
	_, profile = call(t, srv, http.MethodGet, "/api/v1/quality-profiles/"+id(profile), "")
	if !reflect.DeepEqual(profile["formatScores"], []any{map[string]any{"formatId": 1.0, "score": 800.0}}) {
		t.Errorf("after the ladder changed, formatScores = %v; want the kept tier alone", profile["formatScores"])
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			"a gap between two sizes", http.MethodPost, "/format-ladders",
			`{"name":"Gap","tiers":[{"name":"A","conditions":[{"kind":"size","value":"0-2"}]},{"name":"B","conditions":[{"kind":"size","value":"3-"}]}]}`,
			http.StatusBadRequest, "invalid_request",
		},
		{
			"a name another ladder has", http.MethodPost, "/format-ladders",
			`{"name":"size","tiers":[{"name":"C","conditions":[{"kind":"group","value":"a"}]}]}`, http.StatusConflict, "format_ladder_exists",
		},
		{
			"a tier is not changed as a format", http.MethodPut, "/custom-formats/1",
			`{"name":"X","conditions":[{"kind":"group","value":"a"}]}`, http.StatusNotFound, "custom_format_not_found",
		},
		{"an unknown ladder", http.MethodDelete, "/format-ladders/42", "", http.StatusNotFound, "format_ladder_not_found"},
		{
			"an unknown flag", http.MethodPost, "/custom-formats", `{"name":"Flag","conditions":[{"kind":"indexer_flag","value":"golden"}]}`,
			http.StatusBadRequest, "invalid_request",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/format-ladders/1"); code != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", code)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/custom-formats", ""); !reflect.DeepEqual(list["items"], []any{}) {
		t.Errorf("after the ladder is removed, custom formats = %v; want none", list["items"])
	}
}

func TestQualityProfilePresets(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	_, list := call(t, srv, http.MethodGet, "/api/v1/quality-profile-presets", "")
	presets, _ := list["items"].([]any)
	var names []string
	for _, preset := range presets {
		entry, _ := preset.(map[string]any)
		names = append(names, entry["id"].(string))
	}
	if !reflect.DeepEqual(names, []string{"4k-hd-films", "4k-hd-series", "plain"}) {
		t.Fatalf("presets = %v", names)
	}

	// A format of the preset already exists under another definition: the
	// preset makes its own next to it.
	call(t, srv, http.MethodPost, "/api/v1/custom-formats", `{"name":"HDR","conditions":[{"kind":"hdr","value":"hdr10"}]}`)

	resp, applied := call(t, srv, http.MethodPost, "/api/v1/quality-profile-presets/4k-hd-series/apply", `{}`)
	profile, _ := applied["profile"].(map[string]any)
	if resp.StatusCode != http.StatusCreated || profile["name"] != "4K & HD Series" || profile["languageRequired"] != true ||
		profile["formatScoreCutoff"] != 2800.0 || !reflect.DeepEqual(profile["defaultFor"], []any{"series"}) {
		t.Fatalf("apply: status %d, body %v", resp.StatusCode, applied)
	}
	outcomes, _ := applied["outcomes"].([]any)
	renamed := map[string]any{"name": "HDR", "outcome": "renamed", "as": "HDR (2)"}
	if !containsOutcome(outcomes, renamed) || !containsOutcome(outcomes, map[string]any{"name": "Episode size", "outcome": "created"}) {
		t.Errorf("outcomes = %v; want the size ladder created and HDR renamed", outcomes)
	}

	// The film preset shares the resolution and the audio ladders and the
	// formats: they are reused, its own size ladder is created.
	resp, applied = call(t, srv, http.MethodPost, "/api/v1/quality-profile-presets/4k-hd-films/apply", `{"name":"Films","defaultFor":[]}`)
	outcomes, _ = applied["outcomes"].([]any)
	if resp.StatusCode != http.StatusCreated ||
		!containsOutcome(outcomes, map[string]any{"name": "Resolution", "outcome": "reused"}) ||
		!containsOutcome(outcomes, map[string]any{"name": "French audio", "outcome": "reused"}) ||
		!containsOutcome(outcomes, map[string]any{"name": "x265 / HEVC", "outcome": "reused"}) ||
		!containsOutcome(outcomes, map[string]any{"name": "Film size", "outcome": "created"}) {
		t.Errorf("second apply: status %d, outcomes %v", resp.StatusCode, outcomes)
	}

	// The profile made from the preset decides as the preset says.
	_, evaluation := call(t, srv, http.MethodPost, "/api/v1/quality-profile-simulations",
		`{"multiLanguages":["fr"],"profiles":[`+draftOf(t, profile)+`],"releases":[
			{"name":"Show.S01E01.MULTi.2160p.WEB-DL.HDR.H265-GRP","size":6871947674},
			{"name":"Show.S01E01.VOSTFR.2160p.WEB-DL.H265-GRP","size":6871947674},
			{"name":"Show.S01E01.MULTi.2160p.BluRay.REMUX.HEVC-GRP","size":36507222016}]}`)
	items, _ := evaluation["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("simulation = %v", evaluation)
	}
	first := items[0].(map[string]any)["decisions"].([]any)[0].(map[string]any)
	if first["accepted"] != true || first["formatScore"] != 2820.0 {
		t.Errorf("a 2160p MULTi episode of 6.4 GB: %v; want it accepted at 2820", first)
	}
	if second := items[1].(map[string]any)["decisions"].([]any)[0].(map[string]any); second["accepted"] != false {
		t.Errorf("an episode without French audio: %v; want it refused", second)
	}
	if third := items[2].(map[string]any)["decisions"].([]any)[0].(map[string]any); third["accepted"] != false {
		t.Errorf("an episode of 34 GB: %v; want it refused", third)
	}

	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/quality-profile-presets/none/apply", `{}`); resp.StatusCode != http.StatusNotFound ||
		problem["code"] != "quality_profile_preset_not_found" {
		t.Errorf("an unknown preset: status %d, body %v", resp.StatusCode, problem)
	}
}

// The simulation is told the languages of the held file, as the evaluation
// of a release is: a file with several audio tracks is not given up for one
// language alone.
func TestSimulationWeighsTheLanguagesOfTheHeldFile(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	simulate := func(held string) map[string]any {
		t.Helper()
		resp, simulated := call(t, srv, http.MethodPost, "/api/v1/quality-profile-simulations",
			`{"multiLanguages":["fr"],"heldQuality":"webdl-1080p","heldFormatScore":0`+held+`,
			  "profiles":[{"name":"French","qualities":["webdl-1080p"],"languages":["fr"]}],
			  "releases":[{"name":"Show.S01E01.FRENCH.1080p.WEB-DL.x264-GRP"}]}`)
		items, _ := simulated["items"].([]any)
		if resp.StatusCode != http.StatusOK || len(items) != 1 {
			t.Fatalf("simulation: status %d, body %v", resp.StatusCode, simulated)
		}

		return items[0].(map[string]any)["decisions"].([]any)[0].(map[string]any)
	}

	if got := simulate(`,"heldLanguages":["fr","multi"]`); got["accepted"] != false ||
		!reflect.DeepEqual(got["rejections"], []any{map[string]any{"reason": "multilingual_lost", "quality": "webdl-1080p"}}) {
		t.Errorf("a French release against a held MULTi file: %v; want it refused, the tracks lost", got)
	}
	if got := simulate(``); got["accepted"] != true || got["upgrade"] != true {
		t.Errorf("a French release against a held file of no known language: %v; want it to replace the file", got)
	}
}

func TestPreviewCustomFormatImport(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, preview := call(t, srv, http.MethodPost, "/api/v1/custom-formats/import-preview",
		`{"text":"{\"name\":\"FreeLeech\",\"specifications\":[{\"name\":\"FreeLeech\",\"implementation\":\"IndexerFlagSpecification\",\"negate\":false,\"required\":false,\"fields\":{\"value\":1}}]}"}`)
	want := []any{map[string]any{
		"name": "FreeLeech", "inFilename": false,
		"conditions": []any{map[string]any{"kind": "indexer_flag", "value": "freeleech", "negate": false}},
	}}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(preview["formats"], want) ||
		!reflect.DeepEqual(preview["ladders"], []any{}) || !reflect.DeepEqual(preview["warnings"], []any{}) {
		t.Errorf("preview: status %d, body %v", resp.StatusCode, preview)
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/custom-formats/import-preview", `{"text":"nothing"}`); resp.StatusCode != http.StatusBadRequest ||
		problem["code"] != "invalid_request" {
		t.Errorf("a text that is not JSON: status %d, body %v", resp.StatusCode, problem)
	}
}

// A decision says what a release scores as a file when its indexer adds to
// it, and it is that score a held file is compared with (ADR 0060).
func TestADecisionTellsTheScoreOfAReleaseAsAFile(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/custom-formats",
		`{"name":"FreeLeech","conditions":[{"kind":"indexer_flag","value":"freeleech"}]}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST format: status %d, body %v", resp.StatusCode, created)
	}
	resp, simulated := call(t, srv, http.MethodPost, "/api/v1/quality-profile-simulations",
		`{"heldQuality":"webdl-1080p","heldFormatScore":0,
		  "profiles":[{"name":"Draft","qualities":["webdl-1080p"],"formatScores":[{"formatId":1,"score":40}]}],
		  "releases":[{"name":"Show.S01E01.1080p.WEB-DL.x264-GRP","flags":["freeleech"]},
		              {"name":"Show.S01E01.1080p.WEB-DL.x264-GRP"}]}`)
	items, _ := simulated["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 2 {
		t.Fatalf("simulation: status %d, body %v", resp.StatusCode, simulated)
	}
	decision := func(i int) map[string]any {
		return items[i].(map[string]any)["decisions"].([]any)[0].(map[string]any)
	}

	// The flag alone no longer passes the file held: its quality, the
	// cutoff of the draft, settles it as for the release with no flag.
	settled := []any{map[string]any{"reason": "cutoff_met", "quality": "webdl-1080p", "cutoff": "webdl-1080p"}}
	if got := decision(0); got["formatScore"] != 40.0 || got["fileFormatScore"] != 0.0 || got["accepted"] != false ||
		!reflect.DeepEqual(got["rejections"], settled) {
		t.Errorf("the release held, free of ratio: %v; want 40, 0 as a file, and not taken", got)
	}
	if got := decision(1); got["formatScore"] != 0.0 || got["accepted"] != false || !reflect.DeepEqual(got["rejections"], settled) {
		t.Errorf("the release held: %v; want it not taken", got)
	} else if _, told := got["fileFormatScore"]; told {
		t.Errorf("the release held: %v; want no score as a file, it is its score", got)
	}
}
