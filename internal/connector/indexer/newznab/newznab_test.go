package newznab_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/indexer/newznab"
	"github.com/Tsuky44/sorraa/internal/core"
)

// apiKey is the credential the recorded indexer accepts.
const apiKey = "test-api-key"

// recorded maps what the indexer is asked, without the key, to the file
// holding its answer. The answers were written from the protocol
// documentation.
var recorded = map[string]string{
	"t=caps": "testdata/caps.xml",
	"cat=5000&ep=1&extended=1&limit=100&q=breaking+bad&season=1&t=tvsearch":            "testdata/search_tv.xml",
	"cat=5000&extended=1&limit=100&q=breaking+bad&season=0&t=tvsearch":                 "testdata/search_empty.xml",
	"cat=2000&extended=1&limit=100&q=the+matrix+1999&t=movie":                          "testdata/search_movie_torznab.xml",
	"cat=2000%2C5000&extended=1&limit=100&t=search":                                    "testdata/search_tv.xml",
	"cat=5000&extended=1&limit=100&q=limited&t=tvsearch":                               "testdata/error_limit.xml",
	"cat=5000&extended=1&limit=100&q=refused&t=tvsearch":                               "testdata/error_function.xml",
	"cat=2000&extended=1&imdbid=0133093&limit=100&t=movie&tmdbid=603":                  "testdata/search_movie_ids.xml",
	"cat=5000&extended=1&imdbid=tt0944947&limit=100&season=1&t=tvsearch&tvdbid=121361": "testdata/search_tv_ids.xml",
}

// serve answers the recorded requests under /api, and the Newznab error
// for wrong credentials to a request without the key.
func serve(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		key := query.Get("apikey")
		query.Del("apikey")

		file, known := recorded[query.Encode()]
		switch {
		case !strings.HasSuffix(r.URL.Path, "/api"):
			http.NotFound(w, r)

			return
		case key != apiKey:
			file = "testdata/error_credentials.xml"
		case !known:
			t.Errorf("unexpected request %q", query.Encode())
			http.NotFound(w, r)

			return
		}

		data, err := os.ReadFile(file)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func usenet(srv *httptest.Server) core.Indexer {
	return core.Indexer{ID: 7, Name: "NZB Example", Protocol: core.IndexerNewznab, URL: srv.URL, APIKey: apiKey}
}

func TestCaps(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := newznab.New(nil)

	got, err := client.Caps(context.Background(), usenet(srv))
	want := core.IndexerCaps{
		Server: "NZB Example", MovieSearch: true, TVSearch: true,
		MovieParams: []string{"q", "imdbid"}, TVParams: []string{"q", "season", "ep", "tvdbid", "imdbid"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Caps() = %+v, %v; want %+v", got, err, want)
	}

	// An address that already ends with /api is asked as it is.
	withPath := usenet(srv)
	withPath.URL += "/api"
	if got, err := client.Caps(context.Background(), withPath); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Caps() of an address ending with /api = %+v, %v; want %+v", got, err, want)
	}
}

func TestSearchASeries(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	season, episode := 1, 1

	got, err := newznab.New(nil).Search(context.Background(), usenet(srv),
		core.ReleaseQuery{Kind: core.MediaKindSeries, Text: "breaking bad", Season: &season, Episode: &episode})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	// The item without a name and the one without a link are left out.
	want := []core.Release{
		{
			IndexerID:   7,
			Protocol:    core.DownloadUsenet,
			Name:        "Breaking.Bad.S01E01.1080p.BluRay.x264-GRP",
			GUID:        "https://nzb.example/details/8a1f",
			DownloadURL: "https://nzb.example/getnzb/8a1f.nzb&i=1&r=RECORDED-KEY",
			InfoURL:     "https://nzb.example/details/8a1f#comments",
			Size:        4294967296,
			PublishedAt: time.Date(2026, 10, 9, 8, 30, 0, 0, time.UTC),
		},
		{
			IndexerID:   7,
			Protocol:    core.DownloadUsenet,
			Name:        "Breaking.Bad.S01E01.720p.WEB-DL.DD5.1.H.264-OTHER",
			GUID:        "b77c",
			DownloadURL: "https://nzb.example/getnzb/b77c.nzb",
			Size:        1610612736,
			PublishedAt: time.Date(2026, 10, 8, 21, 5, 10, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Search() = %+v\nwant %+v", got, want)
	}

	specials := 0
	none, err := newznab.New(nil).Search(context.Background(), usenet(srv),
		core.ReleaseQuery{Kind: core.MediaKindSeries, Text: "breaking bad", Season: &specials})
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("Search() with no result = %v, %v; want an empty list", none, err)
	}
}

func TestSearchAFilmOnATorrentIndexer(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	tracker := core.Indexer{ID: 9, Name: "Tracker", Protocol: core.IndexerTorznab, URL: srv.URL + "/torznab/", APIKey: apiKey}

	got, err := newznab.New(nil).Search(context.Background(), tracker, core.ReleaseQuery{Kind: core.MediaKindMovie, Text: "the matrix 1999"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	want := []core.Release{
		{
			IndexerID:   9,
			Protocol:    core.DownloadTorrent,
			Name:        "The.Matrix.1999.MULTi.2160p.UHD.BluRay.REMUX.HDR.HEVC.TrueHD.7.1.Atmos-GRP",
			GUID:        "http://tracker.example/torrent/101",
			DownloadURL: "http://tracker.example/dl/101.torrent?passkey=RECORDED-KEY",
			InfoURL:     "http://tracker.example/torrent/101",
			Size:        64424509440,
			PublishedAt: time.Date(2026, 10, 7, 16, 0, 0, 0, time.UTC),
			Seeders:     42,
			Leechers:    8,
			InfoHash:    "0123456789abcdef0123456789abcdef01234567",
		},
		{
			// No file to fetch: the magnet link; its date cannot be read.
			IndexerID:   9,
			Protocol:    core.DownloadTorrent,
			Name:        "The.Matrix.1999.FRENCH.1080p.WEB.H264-OTHER",
			GUID:        "magnet-only",
			DownloadURL: "magnet:?xt=urn:btih:89abcdef0123456789abcdef0123456789abcdef&dn=The.Matrix",
			Size:        8589934592,
			Seeders:     3,
			Leechers:    1,
			// It counts nothing against the ratio: a freeleech torrent.
			Flags: []string{core.FlagFreeleech},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Search() = %+v\nwant %+v", got, want)
	}
}

func TestFailuresAreNamedAndKeepTheKeyOut(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	answering := func(status int, header, body string) core.Indexer {
		failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if header != "" {
				w.Header().Set("Retry-After", header)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(failing.Close)

		return core.Indexer{Name: "Failing", Protocol: core.IndexerNewznab, URL: failing.URL, APIKey: apiKey}
	}
	wrongKey := usenet(srv)
	wrongKey.APIKey = "wrong-api-key"
	gone := usenet(srv)
	gone.URL = "http://127.0.0.1:1"

	tests := []struct {
		name    string
		indexer core.Indexer
		text    string
		want    error
		// wantRetry is how long a limited indexer asked for.
		wantRetry time.Duration
	}{
		{"a key the indexer refuses", wrongKey, "breaking bad", core.ErrIndexerUnauthorized, 0},
		{"HTTP 401", answering(http.StatusUnauthorized, "", ""), "x", core.ErrIndexerUnauthorized, 0},
		{"a request limit reached, said in the answer", usenet(srv), "limited", core.ErrIndexerLimited, 0},
		{"HTTP 429 with a delay", answering(http.StatusTooManyRequests, "120", ""), "x", core.ErrIndexerLimited, 2 * time.Minute},
		{"a function the indexer does not have", usenet(srv), "refused", core.ErrIndexerInvalidResponse, 0},
		{"HTTP 500", answering(http.StatusInternalServerError, "", ""), "x", core.ErrIndexerUnreachable, 0},
		{"nothing listening", gone, "x", core.ErrIndexerUnreachable, 0},
		{"a web page", answering(http.StatusOK, "", "<html><body>Welcome</body></html>"), "x", core.ErrIndexerInvalidResponse, 0},
		{"not XML", answering(http.StatusOK, "", `{"error":"nope"}`), "x", core.ErrIndexerInvalidResponse, 0},
		{"a feed of something else", answering(http.StatusOK, "", `<caps><server title="x"/></caps>`), "x", core.ErrIndexerInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newznab.New(nil).Search(context.Background(), tt.indexer, core.ReleaseQuery{Kind: core.MediaKindSeries, Text: tt.text})
			if !errors.Is(err, tt.want) {
				t.Fatalf("Search() error = %v, want %v", err, tt.want)
			}
			if strings.Contains(err.Error(), tt.indexer.APIKey) || strings.Contains(err.Error(), "://") {
				t.Errorf("Search() error %q carries the key or a URL", err)
			}
			var limited *core.IndexerLimitedError
			if errors.As(err, &limited) && limited.RetryAfter != tt.wantRetry {
				t.Errorf("Search() asked to wait %s, want %s", limited.RetryAfter, tt.wantRetry)
			}
		})
	}

	if _, err := newznab.New(nil).Caps(context.Background(), wrongKey); !errors.Is(err, core.ErrIndexerUnauthorized) {
		t.Errorf("Caps() with a refused key error = %v, want %v", err, core.ErrIndexerUnauthorized)
	}
}

func TestAFeedInLatin1IsRead(t *testing.T) {
	t.Parallel()

	// "Amélie" with its é as the single byte ISO 8859-1 gives it.
	feed := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><item>" +
		"<title>Am\xe9lie.2001.FRENCH.1080p.BluRay.x264-GRP</title><link>https://nzb.example/1.nzb</link>" +
		"</item></channel></rss>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(feed))
	}))
	t.Cleanup(srv.Close)

	got, err := newznab.New(nil).Search(context.Background(), usenet(srv), core.ReleaseQuery{Kind: core.MediaKindMovie, Text: "amelie"})
	if err != nil || len(got) != 1 || got[0].Name != "Amélie.2001.FRENCH.1080p.BluRay.x264-GRP" {
		t.Errorf("Search() = %+v, %v; want the one release with its accent", got, err)
	}
}

func TestACancelledSearchReportsTheCancellation(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := newznab.New(nil).Caps(ctx, usenet(srv)); !errors.Is(err, context.Canceled) {
		t.Errorf("Caps() error = %v, want %v", err, context.Canceled)
	}
}

func TestFetchTorrent(t *testing.T) {
	t.Parallel()

	const (
		torrent = "d8:announce22:http://tracker.example4:infod6:lengthi1e4:name1:aee"
		magnet  = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=x"
	)
	mux := http.NewServeMux()
	mux.HandleFunc("/file", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(torrent)) })
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/file", http.StatusFound) })
	mux.HandleFunc("/magnet", func(w http.ResponseWriter, _ *http.Request) {
		// What Prowlarr answers for a release that only has a magnet link.
		w.Header().Set("Location", magnet)
		w.WriteHeader(http.StatusMovedPermanently)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/elsewhere", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "file:///etc/passwd")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>Please log in</html>")) })
	mux.HandleFunc("/denied", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client := newznab.New(nil)
	ctx := context.Background()

	for name, address := range map[string]string{"a torrent file": "/file", "a redirect to the file": "/moved"} {
		got, err := client.FetchTorrent(ctx, srv.URL+address+"?passkey=secret-key")
		if err != nil || string(got.Data) != torrent || got.Magnet != "" {
			t.Errorf("FetchTorrent(%s) = %+v, %v; want the file", name, got, err)
		}
	}
	for name, address := range map[string]string{"a magnet link": magnet, "a redirect to a magnet link": srv.URL + "/magnet"} {
		got, err := client.FetchTorrent(ctx, address)
		if err != nil || got.Magnet != magnet || got.Data != nil {
			t.Errorf("FetchTorrent(%s) = %+v, %v; want the magnet link", name, got, err)
		}
	}

	for name, tt := range map[string]struct {
		address string
		want    error
	}{
		"a page instead of a file":       {srv.URL + "/login", core.ErrIndexerInvalidResponse},
		"a redirect without end":         {srv.URL + "/loop", core.ErrIndexerInvalidResponse},
		"a redirect out of the web":      {srv.URL + "/elsewhere", core.ErrIndexerInvalidResponse},
		"an address that is not the web": {"file:///etc/passwd", core.ErrIndexerInvalidResponse},
		"a refusal":                      {srv.URL + "/denied", core.ErrIndexerUnauthorized},
		"nothing listening":              {"http://127.0.0.1:1/file", core.ErrIndexerUnreachable},
	} {
		_, err := client.FetchTorrent(ctx, tt.address+"?passkey=secret-key")
		if !errors.Is(err, tt.want) {
			t.Errorf("FetchTorrent(%s) error = %v, want %v", name, err, tt.want)

			continue
		}
		if strings.Contains(err.Error(), "secret-key") || strings.Contains(err.Error(), "://") {
			t.Errorf("FetchTorrent(%s) error %q carries the address", name, err)
		}
	}
}

func TestTheFeedIsTheSearchWithoutAText(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	// Whatever else the query says, the feed asks for the latest releases
	// of films and series.
	got, err := newznab.New(nil).Search(context.Background(), usenet(srv), core.ReleaseQuery{Recent: true, Text: "ignored"})
	if err != nil || len(got) != 2 || got[0].Name != "Breaking.Bad.S01E01.1080p.BluRay.x264-GRP" {
		t.Errorf("Search(recent) = %+v, %v; want the two releases of the feed", got, err)
	}
}

// The numbers of a title are sent as each protocol writes them, and those
// an indexer states on its releases are read.
func TestSearchByTheNumbersOfATitle(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := newznab.New(nil)

	films, err := client.Search(context.Background(), usenet(srv), core.ReleaseQuery{Kind: core.MediaKindMovie, IMDBID: "tt0133093", TMDBID: 603})
	if err != nil {
		t.Fatalf("Search() by numbers error = %v", err)
	}
	if len(films) != 2 || films[0].IMDBID != "tt0133093" || films[0].TMDBID != 603 || films[1].IMDBID != "" || films[1].TMDBID != 0 {
		t.Errorf("Search() by numbers = %+v; want the numbers of the first release read, none for the second", films)
	}

	season := 1
	tracker := core.Indexer{ID: 9, Name: "Tracker", Protocol: core.IndexerTorznab, URL: srv.URL + "/torznab/", APIKey: apiKey}
	shows, err := client.Search(context.Background(), tracker, core.ReleaseQuery{Kind: core.MediaKindSeries, Season: &season, IMDBID: "tt0944947", TVDBID: 121361})
	if err != nil {
		t.Fatalf("Search() of a torrent indexer by numbers error = %v", err)
	}
	if len(shows) != 1 || shows[0].IMDBID != "tt0944947" || shows[0].TVDBID != 121361 {
		t.Errorf("Search() of a torrent indexer by numbers = %+v; want its numbers read", shows)
	}
}
