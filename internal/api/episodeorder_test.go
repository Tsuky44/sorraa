package api_test

import (
	"net/http"
	"testing"
)

func TestUnitsCarryTheNumbersOfTheEpisodeOrder(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":207347}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, created)
	}
	path := resp.Header.Get("Location")
	if groups := groupNumbers(created); len(groups) != 0 {
		t.Errorf("group numbers in the aired order = %v, want none", groups)
	}

	resp, changed := call(t, srv, http.MethodPut, path+"/episode-order", `{"groupId":"seasons"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT episode-order status = %d, body %v", resp.StatusCode, changed)
	}
	if changed["episodeGroupId"] != "seasons" {
		t.Errorf("episodeGroupId = %v, want seasons", changed["episodeGroupId"])
	}
	want := map[float64][2]float64{1: {1, 1}, 2: {1, 2}, 3: {2, 1}}
	got := groupNumbers(changed)
	for episode, numbers := range want {
		if got[episode] != numbers {
			t.Errorf("episode %v in the group = S%vE%v, want S%vE%v", episode, got[episode][0], got[episode][1], numbers[0], numbers[1])
		}
	}
}

// groupNumbers maps the aired number of each episode to its season and
// number in the episode group the series follows.
func groupNumbers(media map[string]any) map[float64][2]float64 {
	out := map[float64][2]float64{}
	units, _ := media["units"].([]any)
	for _, raw := range units {
		unit, _ := raw.(map[string]any)
		season, listed := unit["groupSeasonNumber"].(float64)
		if !listed {
			continue
		}
		episode, _ := unit["groupEpisodeNumber"].(float64)
		aired, _ := unit["episodeNumber"].(float64)
		out[aired] = [2]float64{season, episode}
	}

	return out
}
