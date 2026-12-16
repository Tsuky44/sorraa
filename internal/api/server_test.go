package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/api"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/arrimport"
	"github.com/Tsuky44/sorraa/internal/connector/downloader/qbittorrent"
	"github.com/Tsuky44/sorraa/internal/connector/indexer/newznab"
	"github.com/Tsuky44/sorraa/internal/connector/notify/discord"
	"github.com/Tsuky44/sorraa/internal/connector/notify/webhook"
	"github.com/Tsuky44/sorraa/internal/connector/remotefs/sftp"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/secret"
	"github.com/Tsuky44/sorraa/internal/store"
)

// testSecrets seals secrets under a key made for the test.
func testSecrets(t *testing.T) *secret.Box {
	t.Helper()

	box, err := secret.NewBox(bytes.Repeat([]byte{5}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}

	return box
}

type metadata map[int64]core.TitleMetadata

func (m metadata) Title(_ context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error) {
	if tmdbID == 503 {
		return core.TitleMetadata{}, core.ErrMetadataUnavailable
	}
	meta, ok := m[tmdbID]
	if !ok || meta.Kind != kind {
		return core.TitleMetadata{}, core.ErrTitleNotFound
	}

	return meta, nil
}

func (m metadata) Resolve(_ context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	if ref.TMDBID != 0 {
		return ref.TMDBID, nil
	}
	for id, meta := range m {
		if meta.Kind == kind && (ref.TVDBID != 0 && meta.TVDBID == ref.TVDBID || ref.IMDBID != "" && meta.IMDBID == ref.IMDBID) {
			return id, nil
		}
	}

	return 0, core.ErrTitleNotFound
}

func (m metadata) Lookup(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error) {
	id, err := m.Resolve(ctx, kind, ref)
	if err != nil {
		return core.TitleMetadata{}, err
	}
	meta, err := m.Title(ctx, kind, id)
	meta.Seasons = nil

	return meta, err
}

func (m metadata) Search(_ context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error) {
	if query == "unavailable" {
		return nil, core.ErrMetadataUnavailable
	}
	found := []core.TitleMetadata{}
	for _, id := range []int64{603, 604, 1396} {
		if meta := m[id]; meta.Kind == kind && strings.Contains(strings.ToLower(meta.Title), strings.ToLower(query)) {
			// A search result carries the number of the source only.
			meta.Seasons, meta.TVDBID, meta.IMDBID = nil, 0, ""
			found = append(found, meta)
		}
	}

	return found, nil
}

// posters serves one poster from memory, without any cache.
type posters struct{}

func (posters) Poster(_ context.Context, file string) (app.Poster, error) {
	if file != "poster603.jpg" {
		return app.Poster{}, core.ErrPosterNotFound
	}

	return app.Poster{Data: []byte("jpeg bytes"), ContentType: "image/jpeg"}, nil
}

// newAPI serves the real handler over the real store, with a fixed clock and
// an in-memory metadata source.
func newAPI(t *testing.T) *httptest.Server {
	t.Helper()

	srv, _ := newAPIWithSource(t)

	return srv
}

// newAPIWithSource is newAPI, with the metadata source for the test to
// change what it says.
func newAPIWithSource(t *testing.T) (*httptest.Server, metadata) {
	t.Helper()

	srv, source, _ := newAPIWithServices(t)

	return srv, source
}

// newAPIWithServices is newAPIWithSource, with the use cases behind the
// API: for what the service does by itself, in the background.
func newAPIWithServices(t *testing.T) (*httptest.Server, metadata, api.Services) {
	t.Helper()

	return newAPIOn(t)
}

// newAPIOn is newAPIWithServices, on a server whose folders start from
// these places.
func newAPIOn(t *testing.T, places ...core.ServerPlace) (*httptest.Server, metadata, api.Services) {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	source := metadata{
		603: {Kind: core.MediaKindMovie, TMDBID: 603, IMDBID: "tt0133093", Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)},
		604: {Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded"},
		1396: {
			Kind: core.MediaKindSeries, TMDBID: 1396, TVDBID: 81189, IMDBID: "tt0903747", Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
			SeriesStatus: core.SeriesStatusEnded,
			Seasons: []core.SeasonMetadata{
				{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Good Cop / Bad Cop"}}},
				{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
					{Number: 1, Title: "Pilot", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)},
					{Number: 2, Title: "Cat's in the Bag..."},
				}},
			},
		},
		// Blue Box airs as one season that its "Seasons" episode group
		// splits in two.
		207347: {
			Kind: core.MediaKindSeries, TMDBID: 207347, Title: "Blue Box", ReleaseDate: time.Date(2024, 10, 3, 0, 0, 0, 0, time.UTC),
			Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Chinatsu"}, {Number: 2, Title: "Nationals"}, {Number: 3, Title: "Winter"},
			}}},
			EpisodeGroups: []core.EpisodeGroup{{ID: "seasons", Name: "Seasons", Entries: []core.EpisodeMapping{
				{GroupSeason: 1, GroupEpisode: 1, Season: 1, Episode: 1},
				{GroupSeason: 1, GroupEpisode: 2, Season: 1, Episode: 2},
				{GroupSeason: 2, GroupEpisode: 1, Season: 1, Episode: 3},
			}}},
			EpisodeGroupsRead: true,
		},
	}
	clock := func() time.Time { return time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC) }
	folders := app.NewRootFolders(db, fileops.Dirs{})
	library := app.NewLibrary(source, db, folders, db, clock)
	indexers := app.NewIndexers(db, newznab.New(nil), testSecrets(t), clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	releases := app.NewReleases(db, db, library, indexers, db, db, clock)
	downloadClients := app.NewDownloadClients(db, qbittorrent.New(nil), testSecrets(t))
	decisions := app.NewDecisions(releases, db, library, clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	grabs := app.NewGrabs(decisions, newznab.New(nil), downloadClients, db, db, library, clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	requests := app.NewRequests(db, library, grabs, clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	accounts, err := app.NewAccounts(db, clock)
	if err != nil {
		t.Fatal(err)
	}
	webhooks := app.NewWebhooks(db, webhook.New(nil), requests, testSecrets(t), clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	presets, err := app.LoadPresets()
	if err != nil {
		t.Fatal(err)
	}
	services := api.Services{
		Library:     library,
		Refresher:   app.NewRefresher(source, db, db, db, clock, slog.New(slog.NewTextHandler(io.Discard, nil))),
		RootFolders: folders,
		Posters:     posters{},

		QualityProfiles: app.NewQualityProfiles(db),
		Releases:        releases,
		CustomFormats:   app.NewCustomFormats(db),
		FormatLadders:   app.NewFormatLadders(db),
		FormatImporter:  arrimport.FormatImporter{},
		Presets:         app.NewPresets(db, presets),
		Indexers:        indexers,
		DownloadClients: downloadClients,
		Grabs:           grabs,
		Blocklist:       app.NewBlocklist(db, clock),
		Importer:        app.NewImporter(db, db, library, db, db, fileops.New(db, clock), clock, slog.New(slog.NewTextHandler(io.Discard, nil))),
		Metadata:        app.NewMetadataConfig(db, db, db, clock),
		FolderImporter: app.NewFolderImporter(
			db, fileops.Dirs{}, fileops.New(db, clock), source, library, db, db, clock, slog.New(slog.NewTextHandler(io.Discard, nil)),
		),
		PathMappings:  app.NewPathMappings(db),
		ServerFolders: app.NewServerFolders(db, db, fileops.NewServerFolders().WithPlaces(places...)),
		RemoteShares:  app.NewRemoteShares(db, map[core.RemoteShareProtocol]app.RemoteConnector{core.RemoteShareSFTP: sftp.New()}, testSecrets(t)),
		History:       app.NewHistory(db, clock),
		Calendar:      app.NewCalendar(db, clock),
		Requests:      requests,
		Webhooks:      webhooks,
		Notifications: app.NewNotifications(db, webhooks, testSecrets(t), "", clock, slog.New(slog.NewTextHandler(io.Discard, nil)),
			discord.New(nil), webhook.NewNotifier(nil, clock)),
		APIKeys:         app.NewAPIKeys(db, clock),
		LibraryFilters:  app.NewLibraryFilters(db),
		ActivityFilters: app.NewActivityFilters(db),
		Cleanups:        app.NewCleanups(db, downloadClients, db, clock, slog.New(slog.NewTextHandler(io.Discard, nil))),
		Decisions:       decisions,
		Wanted:          app.NewWanted(db, app.NewQualityProfiles(db), clock),
		Health: app.NewHealth(db, []app.HealthCheck{
			app.IndexerCheck{Indexers: indexers, Outcomes: app.NewIndexerWatch(indexers, clock)},
			app.DownloadClientCheck{Clients: downloadClients},
			app.RootFolderCheck{Folders: folders, Disks: roomyDisks{}},
		}, clock, slog.New(slog.NewTextHandler(io.Discard, nil))),
		Accounts: accounts,
		Rescan:   app.NewLibraryRescan(db, folders, fileops.Dirs{}, nil, nil, nil),
		Removal:  app.NewLibraryRemoval(db, fileops.New(db, clock)).WithEvents(db, clock),
		Tidy:     app.NewLibraryTidy(db, db, fileops.Dirs{}, fileops.New(db, clock), clock, nil).WithScoring(db).WithIgnores(db),
		Renamer: app.NewLibraryRenamer(db, fileops.Dirs{}, fileops.New(db, clock), nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithLifetime(t.Context(), clock),
		Trash: app.NewTrash(db, fileops.New(db, clock), clock, slog.New(slog.NewTextHandler(io.Discard, nil))).WithRestore(db, fileops.New(db, clock), app.NewFolderImporter(
			db, fileops.Dirs{}, fileops.New(db, clock), source, library, db, db, clock, slog.New(slog.NewTextHandler(io.Discard, nil)),
		)),

		Files: app.NewFileDetails(library, db, db, db),
		Names: app.NewNameReader(db, db, library, db, db, slog.New(slog.NewTextHandler(io.Discard, nil))),
	}

	srv := httptest.NewServer(api.NewHandler(services, "test", slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(func() {
		srv.Close()
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	return srv, source, services
}

// answer is what a test looks at in a response.
type answer struct {
	StatusCode int
	Header     http.Header
}

// call sends a request and decodes the JSON answer into a generic document.
func call(t *testing.T, srv *httptest.Server, method, path, body string) (answer, map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	var doc map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("%s %s: answer is not JSON: %v", method, path, err)
	}

	return answer{StatusCode: resp.StatusCode, Header: resp.Header}, doc
}

func TestAddThenReadAMovie(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, created)
	}
	if got := resp.Header.Get("Location"); got != "/api/v1/media/1" {
		t.Errorf("Location = %q, want /api/v1/media/1", got)
	}

	resp, got := call(t, srv, http.MethodGet, resp.Header.Get("Location"), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /media/1 status = %d, body %v", resp.StatusCode, got)
	}

	want := map[string]any{
		"id": 1.0, "kind": "movie", "title": "The Matrix", "originalTitle": "", "year": 1999.0,
		"overview": "", "posterPath": "", "tmdbId": 603.0, "monitored": true, "addedAt": "2026-10-09T10:00:00Z",
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("media.%s = %v, want %v", key, got[key], value)
		}
	}
	units, _ := got["units"].([]any)
	if len(units) != 1 {
		t.Fatalf("media.units = %v, want one unit", got["units"])
	}
	unit, _ := units[0].(map[string]any)
	if unit["kind"] != "movie" || unit["releaseDate"] != "1999-03-31" || unit["monitored"] != true {
		t.Errorf("media.units[0] = %v", unit)
	}
	if _, hasSeason := unit["seasonNumber"]; hasSeason {
		t.Errorf("a movie unit carries a season number: %v", unit)
	}
	versions, _ := got["versions"].([]any)
	if len(versions) != 1 {
		t.Errorf("media.versions = %v, want the default version", got["versions"])
	}
}

func TestAddThenReadASeries(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, created)
	}
	resp, got := call(t, srv, http.MethodGet, resp.Header.Get("Location"), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, body %v", resp.StatusCode, got)
	}
	if got["kind"] != "series" || got["title"] != "Breaking Bad" || got["year"] != 2008.0 {
		t.Errorf("media = %v", got)
	}

	// Each season, then its episodes; the specials are not monitored.
	want := []map[string]any{
		{"kind": "season", "seasonNumber": 0.0, "title": "Specials", "monitored": false},
		{"kind": "episode", "seasonNumber": 0.0, "episodeNumber": 1.0, "title": "Good Cop / Bad Cop", "monitored": false, "status": "upcoming"},
		{"kind": "season", "seasonNumber": 1.0, "title": "Season 1", "monitored": true},
		{"kind": "episode", "seasonNumber": 1.0, "episodeNumber": 1.0, "title": "Pilot", "monitored": true, "releaseDate": "2008-01-20", "status": "missing"},
		{"kind": "episode", "seasonNumber": 1.0, "episodeNumber": 2.0, "title": "Cat's in the Bag...", "monitored": true, "status": "upcoming"},
	}
	units, _ := got["units"].([]any)
	if len(units) != len(want) {
		t.Fatalf("media.units = %v, want %d units", got["units"], len(want))
	}
	for i, wantUnit := range want {
		unit, _ := units[i].(map[string]any)
		delete(unit, "id")
		if !reflect.DeepEqual(unit, wantUnit) {
			t.Errorf("media.units[%d] = %v, want %v", i, unit, wantUnit)
		}
	}
}

func TestSearchTitles(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, found := call(t, srv, http.MethodGet, "/api/v1/titles?kind=movie&query=the%20matrix", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /titles status = %d, body %v", resp.StatusCode, found)
	}
	want := []any{
		map[string]any{
			"kind": "movie", "tmdbId": 603.0, "title": "The Matrix", "originalTitle": "", "overview": "", "posterPath": "",
			"year": 1999.0, "releaseDate": "1999-03-31",
		},
		map[string]any{
			"kind": "movie", "tmdbId": 604.0, "title": "The Matrix Reloaded", "originalTitle": "", "overview": "", "posterPath": "",
		},
	}
	if !reflect.DeepEqual(found["items"], want) {
		t.Errorf("GET /titles items =\n%v\nwant\n%v", found["items"], want)
	}

	resp, found = call(t, srv, http.MethodGet, "/api/v1/titles?kind=series&query=the%20matrix", "")
	if items, _ := found["items"].([]any); resp.StatusCode != http.StatusOK || items == nil || len(items) != 0 {
		t.Errorf("GET /titles without a match = %d %v, want 200 and an empty list", resp.StatusCode, found)
	}

	// A title the library has says which media it is, found by words or by number.
	resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":604}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, added)
	}
	for _, path := range []string{"/api/v1/titles?kind=movie&query=the%20matrix", "/api/v1/titles?kind=movie&tmdbId=604"} {
		_, found = call(t, srv, http.MethodGet, path, "")
		held := map[any]any{}
		for _, item := range found["items"].([]any) {
			title := item.(map[string]any)
			held[title["tmdbId"]] = title["mediaId"]
		}
		if held[604.0] != added["id"] || held[603.0] != nil {
			t.Errorf("GET %s media of the titles = %v, want %v for 604 only", path, held, added["id"])
		}
	}
}

func TestListFollowsTheCursor(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"movie","tmdbId":604}`} {
		if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
		}
	}

	_, first := call(t, srv, http.MethodGet, "/api/v1/media?limit=1", "")
	items, _ := first["items"].([]any)
	cursor, _ := first["nextCursor"].(string)
	if len(items) != 1 || cursor == "" {
		t.Fatalf("first page = %v, want one item and a cursor", first)
	}

	_, last := call(t, srv, http.MethodGet, "/api/v1/media?limit=1&cursor="+cursor, "")
	items, _ = last["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "The Matrix Reloaded" {
		t.Errorf("second page = %v, want the second film", last)
	}
	if _, more := last["nextCursor"]; more {
		t.Errorf("last page carries a cursor: %v", last)
	}
}

func TestListKeepsOneKind(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"series","tmdbId":1396}`} {
		if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
		}
	}

	resp, page := call(t, srv, http.MethodGet, "/api/v1/media?kind=series", "")
	items, _ := page["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 1 || items[0].(map[string]any)["title"] != "Breaking Bad" {
		t.Errorf("GET /media?kind=series = %d %v, want the series only", resp.StatusCode, page)
	}
}

func TestGetPoster(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/v1/posters/poster603.jpg", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusOK || string(body) != "jpeg bytes" {
		t.Fatalf("GET /posters/poster603.jpg = %d %q", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", got)
	}
	if got := resp.Header.Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("Cache-Control = %q, want a poster cached for good", got)
	}
}

func TestMonitoringASeasonCarriesItsEpisodes(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
	}
	// Units, in order: specials (ids 1, 2), season 1 (3) and its episodes (4, 5).

	resp, got := call(t, srv, http.MethodPatch, "/api/v1/media/1/units/3", `{"monitored":false}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH unit status = %d, body %v", resp.StatusCode, got)
	}
	units, _ := got["units"].([]any)
	for i, want := range []any{false, false, false, false, false} {
		if unit, _ := units[i].(map[string]any); unit["monitored"] != want {
			t.Errorf("units[%d].monitored = %v, want %v", i, unit["monitored"], want)
		}
	}

	resp, got = call(t, srv, http.MethodPatch, "/api/v1/media/1/units/5", `{"monitored":true}`)
	units, _ = got["units"].([]any)
	if unit, _ := units[4].(map[string]any); resp.StatusCode != http.StatusOK || unit["monitored"] != true {
		t.Errorf("PATCH episode = %d, units[4] = %v", resp.StatusCode, units[4])
	}

	resp, got = call(t, srv, http.MethodPatch, "/api/v1/media/1", `{"monitored":false}`)
	if resp.StatusCode != http.StatusOK || got["monitored"] != false {
		t.Errorf("PATCH media = %d %v", resp.StatusCode, got["monitored"])
	}
	_, got = call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	if got["monitored"] != false {
		t.Errorf("the change did not last: %v", got["monitored"])
	}
}

func TestUnitsCarryAStatus(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	_, film := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)
	units, _ := film["units"].([]any)
	if unit, _ := units[0].(map[string]any); unit["status"] != "missing" {
		t.Errorf("a released film not in the library has status %v, want missing", unit["status"])
	}

	_, show := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`)
	units, _ = show["units"].([]any)
	want := []any{nil, "upcoming", nil, "missing", "upcoming"}
	for i, status := range want {
		if unit, _ := units[i].(map[string]any); unit["status"] != status {
			t.Errorf("units[%d].status = %v, want %v", i, unit["status"], status)
		}
	}
}

func TestProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
	}

	tests := []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"a film already in the library", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`, 409, "media_exists"},
		{"a film TMDb does not know", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":999}`, 404, "title_not_found"},
		{"an unavailable metadata source", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":503}`, 503, "metadata_unavailable"},
		{"a kind the library does not know", http.MethodPost, "/api/v1/media", `{"kind":"book","tmdbId":603}`, 400, "invalid_request"},
		{"a film id given as a series", http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":604}`, 404, "title_not_found"},
		{"a non-positive TMDb id", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":0}`, 400, "invalid_request"},
		{"a body that is not JSON", http.MethodPost, "/api/v1/media", `{`, 400, "invalid_request"},
		{"a search without a query", http.MethodGet, "/api/v1/titles?kind=movie", "", 400, "invalid_request"},
		{"a search with a blank query", http.MethodGet, "/api/v1/titles?kind=movie&query=%20", "", 400, "invalid_request"},
		{"a search without a kind", http.MethodGet, "/api/v1/titles?query=matrix", "", 400, "invalid_request"},
		{"a search for an unknown kind", http.MethodGet, "/api/v1/titles?kind=book&query=dune", "", 400, "invalid_request"},
		{"a search while the source is unavailable", http.MethodGet, "/api/v1/titles?kind=movie&query=unavailable", "", 503, "metadata_unavailable"},
		{"a poster that does not exist", http.MethodGet, "/api/v1/posters/absent.jpg", "", 404, "poster_not_found"},
		{"monitoring a media that does not exist", http.MethodPatch, "/api/v1/media/42", `{"monitored":true}`, 404, "media_not_found"},
		{"monitoring a unit that does not exist", http.MethodPatch, "/api/v1/media/1/units/42", `{"monitored":true}`, 404, "unit_not_found"},
		{"an update that changes nothing", http.MethodPatch, "/api/v1/media/1", `{}`, 400, "invalid_request"},
		{"a unit update that changes nothing", http.MethodPatch, "/api/v1/media/1/units/1", `{}`, 400, "invalid_request"},
		{"a media that does not exist", http.MethodGet, "/api/v1/media/42", "", 404, "media_not_found"},
		{"a media id that is not a number", http.MethodGet, "/api/v1/media/abc", "", 400, "invalid_request"},
		{"a list of an unknown kind", http.MethodGet, "/api/v1/media?kind=book", "", 400, "invalid_request"},
		{"a list of an empty kind", http.MethodGet, "/api/v1/media?kind=", "", 400, "invalid_request"},
		{"a page larger than allowed", http.MethodGet, "/api/v1/media?limit=201", "", 400, "invalid_request"},
		{"an empty page", http.MethodGet, "/api/v1/media?limit=0", "", 400, "invalid_request"},
		{"a cursor that was not issued", http.MethodGet, "/api/v1/media?cursor=%21%21", "", 400, "invalid_request"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, tt.path, tt.body)

			if resp.StatusCode != tt.status || problem["code"] != tt.code {
				t.Errorf("status %d code %v, want status %d code %s (body %v)", resp.StatusCode, problem["code"], tt.status, tt.code, problem)
			}
			if got := resp.Header.Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}
			if problem["status"] != float64(tt.status) {
				t.Errorf("problem.status = %v, want %d", problem["status"], tt.status)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, health := call(t, srv, http.MethodGet, "/api/v1/health", "")
	if resp.StatusCode != http.StatusOK || health["status"] != "ok" || health["version"] != "test" {
		t.Errorf("GET /health = %d %v", resp.StatusCode, health)
	}
}
