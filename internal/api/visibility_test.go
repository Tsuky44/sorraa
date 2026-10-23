package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

func TestMissingListsWhatTheLibraryIsShortOf(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	// The film came out in 1999, the pilot in 2008; the second episode has
	// no date and the clock of the test is 2026-10-09.
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"series","tmdbId":1396}`} {
		if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST media: status %d, body %v", resp.StatusCode, added)
		}
	}

	ids := func(path string) (items []map[string]any, next any) {
		t.Helper()
		resp, page := call(t, srv, http.MethodGet, path, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status %d, body %v", path, resp.StatusCode, page)
		}
		list, _ := page["items"].([]any)
		for _, item := range list {
			items = append(items, item.(map[string]any))
		}

		return items, page["nextCursor"]
	}

	items, next := ids("/api/v1/wanted/missing")
	if len(items) != 2 || next != nil {
		t.Fatalf("GET /wanted/missing = %v, next %v; want the film and the pilot", items, next)
	}
	film, pilot := items[0], items[1]
	if film["mediaTitle"] != "The Matrix" || film["mediaKind"] != "movie" || film["releaseDate"] != "1999-03-31" ||
		film["versionName"] == "" || film["qualityProfileId"] == nil {
		t.Errorf("the film = %v; want The Matrix, 1999-03-31, a version and its profile", film)
	}
	if pilot["title"] != "Pilot" || pilot["seasonNumber"] != 1.0 || pilot["episodeNumber"] != 1.0 || pilot["lastOutcome"] != nil {
		t.Errorf("the pilot = %v; want S01E01 never searched", pilot)
	}

	for name, tt := range map[string]struct {
		query string
		want  int
	}{
		"films only":                 {"?kind=movie", 1},
		"series only":                {"?kind=series", 1},
		"one media":                  {"?mediaId=2", 1},
		"released from 2000":         {"?from=2000-01-01", 1},
		"released until 2000":        {"?to=2000-01-01", 1},
		"a profile no version has":   {"?qualityProfileId=999", 0},
		"the profile of every kind":  {"?qualityProfileId=" + profileOf(film), 2},
		"a media that is not there":  {"?mediaId=999", 0},
		"released in a quiet decade": {"?from=2001-01-01&to=2007-12-31", 0},
		"the first of the two, by 1": {"?limit=1", 1},
	} {
		if got, _ := ids("/api/v1/wanted/missing" + tt.query); len(got) != tt.want {
			t.Errorf("GET /wanted/missing%s (%s) holds %d units, want %d", tt.query, name, len(got), tt.want)
		}
	}

	// A page at a time.
	first, cursor := ids("/api/v1/wanted/missing?limit=1")
	if cursor == nil || first[0]["mediaTitle"] != "The Matrix" {
		t.Fatalf("first page = %v, next %v; want the film and a cursor", first, cursor)
	}
	second, last := ids("/api/v1/wanted/missing?limit=1&cursor=" + cursor.(string))
	if len(second) != 1 || second[0]["title"] != "Pilot" || last != nil {
		t.Errorf("second page = %v, next %v; want the pilot and no cursor", second, last)
	}

	for name, query := range map[string]string{
		"the days the wrong way round": "?from=2008-12-31&to=1999-01-01",
		"a cursor that is nothing":     "?cursor=nonsense",
		"no unit in a page":            "?limit=0",
		"too many units in a page":     "?limit=201",
		"a kind that does not exist":   "?kind=music",
	} {
		if resp, problem := call(t, srv, http.MethodGet, "/api/v1/wanted/missing"+query, ""); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
			t.Errorf("GET /wanted/missing, %s: status %d, body %v; want 400 invalid_request", name, resp.StatusCode, problem)
		}
	}

	// Nothing is held, so nothing is below a cutoff.
	if got, _ := ids("/api/v1/wanted/cutoff-unmet"); len(got) != 0 {
		t.Errorf("GET /wanted/cutoff-unmet = %v; want nothing while no file is held", got)
	}
}

// roomyDisks are the disks of the machine, whatever room they have: a test
// does not depend on the disk it runs on.
type roomyDisks struct{ fileops.Dirs }

func (roomyDisks) FreeSpace(string) (free, total uint64, err error) {
	return 500 << 30, 1000 << 30, nil
}

func profileOf(unit map[string]any) string {
	id, _ := unit["qualityProfileId"].(float64)

	return strconv.FormatInt(int64(id), 10)
}

func TestUnitDecisionSaysWhyAUnitIsAsItIs(t *testing.T) {
	t.Parallel()
	srv, _, services := newAPIWithServices(t)

	if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST media: status %d, body %v", resp.StatusCode, added)
	}
	// Units of the series: 1 the specials, 2 their episode, 3 season 1, 4 the
	// pilot, 5 the second episode.
	_, media := call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	pilot := unitID(t, media, 1, 1)

	path := "/api/v1/media/1/units/" + fmtInt(pilot) + "/decision"
	resp, why := call(t, srv, http.MethodGet, path, "")
	if resp.StatusCode != http.StatusOK || why["status"] != "missing" || why["monitored"] != true ||
		why["decision"] != nil || why["nextAttempt"] != nil || why["decisionFromSeason"] != false {
		t.Fatalf("GET %s = status %d, %v; want a missing, monitored unit never searched", path, resp.StatusCode, why)
	}

	// The search the service makes by itself is remembered, whatever it
	// finds; the season it was made with answers for its episodes.
	searcher, ok := services.Decisions.(*app.Decisions)
	if !ok {
		t.Fatalf("Decisions is a %T, want *app.Decisions", services.Decisions)
	}
	if _, err := searcher.Search(context.Background(), app.ReleaseSearchRequest{MediaID: 1, UnitID: pilot}); err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	resp, why = call(t, srv, http.MethodGet, path, "")
	decision, _ := why["decision"].(map[string]any)
	if resp.StatusCode != http.StatusOK || decision["outcome"] != "nothing_found" || decision["releases"] != 0.0 ||
		decision["searchedAt"] != "2026-10-09T10:00:00Z" || decision["candidate"] != nil {
		t.Errorf("GET %s after a search = status %d, %v; want nothing_found at the time of the search", path, resp.StatusCode, why)
	}

	season := unitID(t, media, 1, 0)
	if _, err := searcher.Search(context.Background(), app.ReleaseSearchRequest{MediaID: 1, UnitID: season}); err != nil {
		t.Fatalf("Search(season) error = %v", err)
	}
	second := unitID(t, media, 1, 2)
	_, why = call(t, srv, http.MethodGet, "/api/v1/media/1/units/"+fmtInt(second)+"/decision", "")
	if why["decisionFromSeason"] != true || why["decision"] == nil {
		t.Errorf("decision of the second episode = %v; want the one of its season", why)
	}

	// A search that is queued is the next attempt.
	if code := status(t, srv, http.MethodPost, "/api/v1/media/1/searches"); code != http.StatusAccepted {
		t.Fatalf("POST searches: status %d, want 202", code)
	}
	if _, why = call(t, srv, http.MethodGet, path, ""); why["nextAttempt"] != "2026-10-09T10:00:00Z" {
		t.Errorf("nextAttempt = %v; want the time the queued search runs", why["nextAttempt"])
	}

	for name, path := range map[string]string{
		"an unknown media": "/api/v1/media/9/units/1/decision",
		"an unknown unit":  "/api/v1/media/1/units/99/decision",
	} {
		if resp, problem := call(t, srv, http.MethodGet, path, ""); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: status %d, body %v; want 404", name, resp.StatusCode, problem)
		}
	}
}

// unitID returns the unit of a media that is the season (episode 0) or the
// episode of a season.
func unitID(t *testing.T, media map[string]any, season, episode int) int64 {
	t.Helper()

	units, _ := media["units"].([]any)
	for _, raw := range units {
		unit := raw.(map[string]any)
		if int(unit["seasonNumber"].(float64)) != season {
			continue
		}
		if episode == 0 && unit["kind"] == "season" || episode != 0 && unit["kind"] == "episode" && int(unit["episodeNumber"].(float64)) == episode {
			return int64(unit["id"].(float64))
		}
	}
	t.Fatalf("no unit for season %d episode %d in %v", season, episode, units)

	return 0
}

func TestSystemHealthSumsUpWhatIsWrongAndTellsTheWebhooks(t *testing.T) {
	t.Parallel()
	srv, _, services := newAPIWithServices(t)

	// Before any check the installation is not blamed for anything.
	resp, health := call(t, srv, http.MethodGet, "/api/v1/system-health", "")
	if resp.StatusCode != http.StatusOK || health["status"] != "healthy" || health["checkedAt"] != nil || len(health["issues"].([]any)) != 0 {
		t.Fatalf("GET /system-health before a check = status %d, %v; want healthy, never checked", resp.StatusCode, health)
	}

	var (
		mu       sync.Mutex
		received []string
	)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		received = append(received, r.Header.Get("X-Sorraa-Event")+" "+string(raw))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(receiver.Close)
	if resp, created := call(t, srv, http.MethodPost, "/api/v1/webhooks",
		`{"name":"watch","url":"`+receiver.URL+`","secret":"s3cret","events":["health_degraded","health_restored"]}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /webhooks: status %d, body %v", resp.StatusCode, created)
	}
	deliver := func() []string {
		t.Helper()
		if err := services.Webhooks.(*app.Webhooks).DeliverJob(context.Background(), ""); err != nil {
			t.Fatalf("DeliverJob() error = %v", err)
		}
		mu.Lock()
		defer mu.Unlock()

		return append([]string(nil), received...)
	}

	// Nothing is set up: nothing can be searched, nothing can be taken, and
	// a root folder that is gone is an error.
	folder := filepath.Join(t.TempDir(), "media")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	if resp, created := call(t, srv, http.MethodPost, "/api/v1/root-folders", `{"path":`+quote(t, folder)+`}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /root-folders: status %d, body %v", resp.StatusCode, created)
	}
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}

	resp, health = call(t, srv, http.MethodPost, "/api/v1/system-health/checks", "")
	if resp.StatusCode != http.StatusOK || health["status"] != "degraded" || health["checkedAt"] != "2026-10-09T10:00:00Z" {
		t.Fatalf("POST /system-health/checks = status %d, %v; want degraded", resp.StatusCode, health)
	}
	codes := map[string]map[string]any{}
	for _, raw := range health["issues"].([]any) {
		issue := raw.(map[string]any)
		codes[issue["code"].(string)] = issue
	}
	if len(codes) != 3 || codes["no_indexer_enabled"]["severity"] != "warning" || codes["no_download_client_enabled"]["severity"] != "warning" {
		t.Fatalf("issues = %v; want no indexer, no download client and a lost root folder", codes)
	}
	lost := codes["root_folder_unreachable"]
	if lost["severity"] != "error" || lost["subjectKind"] != "root_folder" || lost["subjectName"] != folder || lost["since"] != "2026-10-09T10:00:00Z" {
		t.Errorf("the lost root folder = %v; want an error about the folder", lost)
	}
	// The most severe problem comes first.
	if first := health["issues"].([]any)[0].(map[string]any); first["code"] != "root_folder_unreachable" {
		t.Errorf("first issue = %v; want the error before the warnings", first)
	}
	// What a check found is what the next reading says, without checking.
	if _, again := call(t, srv, http.MethodGet, "/api/v1/system-health", ""); again["status"] != "degraded" || len(again["issues"].([]any)) != 3 {
		t.Errorf("GET /system-health = %v; want what the check left", again)
	}

	// The webhook is told once, with no media in the delivery.
	got := deliver()
	if len(got) != 1 || !strings.HasPrefix(got[0], "health_degraded ") || strings.Contains(got[0], `"media"`) ||
		!strings.Contains(got[0], "root_folder_unreachable") {
		t.Fatalf("deliveries = %q; want one health_degraded naming the lost folder", got)
	}
	if _, check := call(t, srv, http.MethodPost, "/api/v1/system-health/checks", ""); check["status"] != "degraded" {
		t.Fatalf("second check = %v", check)
	}
	if got := deliver(); len(got) != 1 {
		t.Errorf("deliveries after a second check = %q; want no new one while nothing changed", got)
	}

	// The folder is back: only the missing setup is left, which still counts.
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	_, health = call(t, srv, http.MethodPost, "/api/v1/system-health/checks", "")
	if issues := health["issues"].([]any); len(issues) != 2 || health["status"] != "degraded" {
		t.Errorf("after the folder came back: %v; want the two warnings", health)
	}
	if got := deliver(); len(got) != 1 {
		t.Errorf("deliveries after one problem went = %q; want none new while still degraded", got)
	}
}

func fmtInt(n int64) string {
	return strconv.FormatInt(n, 10)
}
