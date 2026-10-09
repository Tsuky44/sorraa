package qbittorrent_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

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
