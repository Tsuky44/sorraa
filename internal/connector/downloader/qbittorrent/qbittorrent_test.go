package qbittorrent_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/downloader/qbittorrent"
	"github.com/Tsuky44/sorraa/internal/core"
)

const (
	username = "admin"
	password = "test-password"
	session  = "session-1"
)

// added is one torrent a fake qBittorrent was handed.
type added struct {
	category string
	urls     string
	file     string
}

// fake behaves like the Web API of qBittorrent, as its documentation
// describes it: a login that answers "Ok." with a SID cookie or "Fails.",
// 403 to anything without the session, and a check of where requests come
// from.
type fake struct {
	*httptest.Server

	mu     sync.Mutex
	added  []added
	refuse bool
}

func newFake(t *testing.T) *fake {
	t.Helper()

	f := &fake{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != f.URL {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}
		if r.FormValue("username") != username || r.FormValue("password") != password {
			_, _ = w.Write([]byte("Fails."))

			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: session})
		_, _ = w.Write([]byte("Ok."))
	})
	authorized := func(handler http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if cookie, err := r.Cookie("SID"); err != nil || cookie.Value != session {
				w.WriteHeader(http.StatusForbidden)

				return
			}
			handler(w, r)
		}
	}
	mux.HandleFunc("GET /api/v2/app/version", authorized(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("v4.6.5"))
	}))
	mux.HandleFunc("GET /api/v2/torrents/info", authorized(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("hashes"); got != "aaaa|bbbb|cccc|dddd|eeee|ffff|9999" {
			// The look Add takes at a torrent it was just handed.
			_, _ = w.Write([]byte(`[{"hash":"` + got + `","state":"downloading"}]`))

			return
		}
		_, _ = w.Write([]byte(`[
			{"hash":"AAAA","state":"downloading","progress":0.25,"amount_left":750,"dlspeed":100,"eta":8,"content_path":"/downloads/a/file.mkv","save_path":"/downloads/a"},
			{"hash":"bbbb","state":"stalledUP","progress":1,"amount_left":0,"dlspeed":0,"eta":8640000,"content_path":"/downloads/b","save_path":"/downloads"},
			{"hash":"cccc","state":"stoppedDL","progress":0.5,"amount_left":10,"dlspeed":0,"eta":8640000,"save_path":"/downloads"},
			{"hash":"dddd","state":"missingFiles","progress":1},
			{"hash":"eeee","state":"stalledDL","progress":0.1},
			{"hash":"ffff","state":"aStateOfTheFuture","progress":1}
		]`))
	}))
	mux.HandleFunc("POST /api/v2/torrents/add", authorized(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("torrents/add: %v", err)
		}
		entry := added{category: r.FormValue("category"), urls: r.FormValue("urls")}
		if file, _, err := r.FormFile("torrents"); err == nil {
			data, _ := io.ReadAll(file)
			entry.file = string(data)
		}

		f.mu.Lock()
		defer f.mu.Unlock()
		if f.refuse {
			w.WriteHeader(http.StatusUnsupportedMediaType)

			return
		}
		f.added = append(f.added, entry)
		_, _ = w.Write([]byte("Ok."))
	}))
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	return f
}

func (f *fake) client() core.DownloadClient {
	return core.DownloadClient{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: f.URL, Username: username, Password: password}
}

func TestTest(t *testing.T) {
	t.Parallel()
	f := newFake(t)

	if version, err := qbittorrent.New(nil).Test(context.Background(), f.client()); err != nil || version != "v4.6.5" {
		t.Errorf("Test() = %q, %v; want the version", version, err)
	}
}

func TestAdd(t *testing.T) {
	t.Parallel()
	f := newFake(t)
	client := qbittorrent.New(nil)
	ctx := context.Background()

	if err := client.Add(ctx, f.client(), core.Download{Name: "A", File: core.ReleaseFile{Data: []byte("d4:infodee")}, Category: "sorraa-movies"}); err != nil {
		t.Fatalf("Add(file) error = %v", err)
	}
	if err := client.Add(ctx, f.client(), core.Download{Name: "B", File: core.ReleaseFile{Magnet: "magnet:?xt=urn:btih:abc"}, Category: "sorraa-series"}); err != nil {
		t.Fatalf("Add(magnet) error = %v", err)
	}
	want := []added{
		{category: "sorraa-movies", file: "d4:infodee"},
		{category: "sorraa-series", urls: "magnet:?xt=urn:btih:abc"},
	}
	if len(f.added) != 2 || f.added[0] != want[0] || f.added[1] != want[1] {
		t.Errorf("qBittorrent was handed %+v, want %+v", f.added, want)
	}

	f.mu.Lock()
	f.refuse = true
	f.mu.Unlock()
	if err := client.Add(ctx, f.client(), core.Download{File: core.ReleaseFile{Data: []byte("not a torrent")}}); !errors.Is(err, core.ErrDownloadClientRejected) {
		t.Errorf("Add(refused) error = %v, want %v", err, core.ErrDownloadClientRejected)
	}
}

func TestFailuresAreNamedAndKeepThePasswordOut(t *testing.T) {
	t.Parallel()
	f := newFake(t)

	answering := func(status int, body string) core.DownloadClient {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		client := f.client()
		client.URL = srv.URL

		return client
	}
	wrongPassword := f.client()
	wrongPassword.Password = "wrong-password"
	gone := f.client()
	gone.URL = "http://127.0.0.1:1"
	// A client that lets everyone in is not logged into; this one does not.
	anonymous := f.client()
	anonymous.Username, anonymous.Password = "", ""

	tests := []struct {
		name   string
		client core.DownloadClient
		want   error
	}{
		{"a wrong password", wrongPassword, core.ErrDownloadClientUnauthorized},
		{"an address banned after failed logins", answering(http.StatusForbidden, ""), core.ErrDownloadClientUnauthorized},
		{"no credentials where some are needed", anonymous, core.ErrDownloadClientUnauthorized},
		{"nothing listening", gone, core.ErrDownloadClientUnreachable},
		{"HTTP 500", answering(http.StatusInternalServerError, ""), core.ErrDownloadClientUnreachable},
		{"another program answering", answering(http.StatusOK, "<html>Hello</html>"), core.ErrDownloadClientInvalidResponse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := qbittorrent.New(nil).Test(context.Background(), tt.client)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Test() error = %v, want %v", err, tt.want)
			}
			if tt.client.Password != "" && strings.Contains(err.Error(), tt.client.Password) {
				t.Errorf("Test() error %q carries the password", err)
			}
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := qbittorrent.New(nil).Test(ctx, f.client()); !errors.Is(err, context.Canceled) {
		t.Errorf("Test() cancelled error = %v, want %v", err, context.Canceled)
	}
}

func TestALoginAnsweredWithoutContentIsASuccess(t *testing.T) {
	t.Parallel()

	// A qBittorrent that already trusts the caller, or a proxy in front of
	// it, answers 204 to the login; the session cookie is optional then.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/login") {
			w.WriteHeader(http.StatusNoContent)

			return
		}
		_, _ = w.Write([]byte("v5.1.0"))
	}))
	t.Cleanup(srv.Close)

	client := core.DownloadClient{
		Name: "Qbit", Kind: core.DownloadClientQBittorrent, URL: srv.URL, Username: "admin", Password: "secret",
	}
	if version, err := qbittorrent.New(nil).Test(context.Background(), client); err != nil || version != "v5.1.0" {
		t.Errorf("Test() = %q, %v; want the version", version, err)
	}
}

func TestTheSessionCookieIsKeptWhateverItsName(t *testing.T) {
	t.Parallel()

	// qBittorrent 5 answers 204 and names its cookie after the port; the
	// calls that follow are refused without it.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/login") {
			http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8080", Value: "abc123", Path: "/", HttpOnly: true})
			w.WriteHeader(http.StatusNoContent)

			return
		}
		if cookie, err := r.Cookie("QBT_SID_8080"); err != nil || cookie.Value != "abc123" {
			w.WriteHeader(http.StatusForbidden)

			return
		}
		_, _ = w.Write([]byte("v5.1.0"))
	}))
	t.Cleanup(srv.Close)

	client := core.DownloadClient{
		Name: "Qbit", Kind: core.DownloadClientQBittorrent, URL: srv.URL, Username: "admin", Password: "secret",
	}
	if version, err := qbittorrent.New(nil).Test(context.Background(), client); err != nil || version != "v5.1.0" {
		t.Errorf("Test() = %q, %v; want the version", version, err)
	}
}

func TestAddReadsTheAnswerOfEveryVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		answer string
		want   error
	}{
		{"Ok. of version 4", "Ok.", nil},
		{"an empty answer", "", nil},
		{"a JSON count of version 5.1", `{"success_count":1,"failure_count":0,"pending_count":0,"added_torrent_ids":["abc"]}`, nil},
		{"a JSON count of a torrent pending", `{"success_count":0,"failure_count":0,"pending_count":1}`, nil},
		{"Fails.", "Fails.", core.ErrDownloadClientRejected},
		{"a JSON count of a failure", `{"success_count":0,"failure_count":1,"pending_count":0}`, core.ErrDownloadClientRejected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/torrents/add") {
					_, _ = w.Write([]byte(tt.answer))
				}
			}))
			t.Cleanup(srv.Close)

			client := core.DownloadClient{Name: "Qbit", Kind: core.DownloadClientQBittorrent, URL: srv.URL}
			download := core.Download{File: core.ReleaseFile{Magnet: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}, Category: "films"}
			if err := qbittorrent.New(nil).Add(context.Background(), client, download); !errors.Is(err, tt.want) {
				t.Errorf("Add() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAddFailsWhenTheTorrentDoesNotAppear(t *testing.T) {
	t.Parallel()

	// An answer that says "Ok." about a torrent qBittorrent never listed.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/torrents/info") {
			_, _ = w.Write([]byte("[]"))

			return
		}
		_, _ = w.Write([]byte("Ok."))
	}))
	t.Cleanup(srv.Close)

	client := core.DownloadClient{Name: "Qbit", Kind: core.DownloadClientQBittorrent, URL: srv.URL}
	download := core.Download{File: core.ReleaseFile{Magnet: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}, Category: "series"}
	err := qbittorrent.New(nil).WithSettleTime(time.Millisecond).Add(context.Background(), client, download)
	if !errors.Is(err, core.ErrDownloadClientRejected) {
		t.Errorf("Add() error = %v, want %v", err, core.ErrDownloadClientRejected)
	}
}

func TestAnAddAnsweredWithAConflictIsARefusalOfTheTorrent(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success_count":0,"failure_count":1,"pending_count":0}`))
	}))
	t.Cleanup(srv.Close)

	client := core.DownloadClient{Name: "Qbit", Kind: core.DownloadClientQBittorrent, URL: srv.URL}
	err := qbittorrent.New(nil).Add(context.Background(), client, core.Download{File: core.ReleaseFile{Data: []byte("d4:infodee")}})
	if !errors.Is(err, core.ErrDownloadClientRejected) || !strings.Contains(err.Error(), "failure_count") {
		t.Errorf("Add() error = %v, want a refusal that says what qBittorrent answered", err)
	}
}

func TestATorrentTheClientAlreadyHasIsNotRefused(t *testing.T) {
	t.Parallel()

	// qBittorrent 5 answers 409 to a duplicate, and lists it.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/torrents/info") {
			_, _ = w.Write([]byte(`[{"hash":"0123456789abcdef0123456789abcdef01234567","state":"stalledUP","progress":1}]`))

			return
		}
		w.WriteHeader(http.StatusConflict)
	}))
	t.Cleanup(srv.Close)

	client := core.DownloadClient{Name: "Qbit", Kind: core.DownloadClientQBittorrent, URL: srv.URL}
	download := core.Download{File: core.ReleaseFile{Magnet: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}}
	if err := qbittorrent.New(nil).Add(context.Background(), client, download); err != nil {
		t.Errorf("Add() error = %v, want none: the client has the torrent", err)
	}
}

func TestAClientWithoutCredentialsIsNotLoggedInto(t *testing.T) {
	t.Parallel()

	// Like a qBittorrent set to let local addresses in without a login.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/login") {
			t.Error("the client was logged into although it has no credentials")
		}
		_, _ = w.Write([]byte("v5.0.1"))
	}))
	t.Cleanup(srv.Close)

	open := core.DownloadClient{Name: "Open", Kind: core.DownloadClientQBittorrent, URL: srv.URL}
	if version, err := qbittorrent.New(nil).Test(context.Background(), open); err != nil || version != "v5.0.1" {
		t.Errorf("Test() = %q, %v; want the version", version, err)
	}
}

func TestStates(t *testing.T) {
	t.Parallel()
	f := newFake(t)

	got, err := qbittorrent.New(nil).States(context.Background(), f.client(), []string{"aaaa", "bbbb", "cccc", "dddd", "eeee", "ffff", "9999"})
	if err != nil {
		t.Fatalf("States() error = %v", err)
	}
	// The torrent qBittorrent does not have is simply not there.
	want := map[string]core.DownloadState{
		"aaaa": {ID: "aaaa", Status: core.GrabDownloading, Progress: 0.25, Left: 750, Speed: 100, ETA: 8 * time.Second, Path: "/downloads/a/file.mkv"},
		"bbbb": {ID: "bbbb", Status: core.GrabCompleted, Progress: 1, Path: "/downloads/b"},
		"cccc": {ID: "cccc", Status: core.GrabPaused, Progress: 0.5, Left: 10, Path: "/downloads"},
		"dddd": {ID: "dddd", Status: core.GrabFailed, Progress: 1, Message: `qBittorrent reports the state "missingFiles"`},
		"eeee": {ID: "eeee", Status: core.GrabStalled, Progress: 0.1},
		"ffff": {ID: "ffff", Status: core.GrabCompleted, Progress: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("States() = %+v\nwant %+v", got, want)
	}

	// Nothing to ask about: the client is not called.
	gone := f.client()
	gone.URL = "http://127.0.0.1:1"
	if none, err := qbittorrent.New(nil).States(context.Background(), gone, nil); err != nil || len(none) != 0 {
		t.Errorf("States(no id) = %v, %v; want nothing, without a call", none, err)
	}
	if _, err := qbittorrent.New(nil).States(context.Background(), gone, []string{"aaaa"}); !errors.Is(err, core.ErrDownloadClientUnreachable) {
		t.Errorf("States() of a client that is not there error = %v, want %v", err, core.ErrDownloadClientUnreachable)
	}
}
