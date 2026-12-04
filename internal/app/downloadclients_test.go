package app_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/secret"
	"github.com/Tsuky44/sorraa/internal/store"
)

// loginDownloader is a download client that only lets sorraa log in: it
// remembers the client it was given and answers with fail when it is set.
type loginDownloader struct {
	seen []core.DownloadClient
	fail error
}

func (l *loginDownloader) Test(_ context.Context, client core.DownloadClient) (string, error) {
	l.seen = append(l.seen, client)
	if l.fail != nil {
		return "", l.fail
	}

	return "v5.0.0", nil
}

func (l *loginDownloader) Add(context.Context, core.DownloadClient, core.Download) error {
	return errors.New("not handed downloads")
}

func (l *loginDownloader) States(context.Context, core.DownloadClient, []string) (map[string]core.DownloadState, error) {
	return nil, errors.New("not asked for states")
}

func (l *loginDownloader) Space(context.Context, core.DownloadClient) (core.ClientSpace, error) {
	return core.ClientSpace{}, errors.New("not asked for space")
}

func (l *loginDownloader) Remove(context.Context, core.DownloadClient, []string) error {
	return errors.New("not asked to remove")
}

func (l *loginDownloader) TorrentFiles(context.Context, core.DownloadClient, string) ([]core.TorrentFile, error) {
	return nil, errors.New("not asked for files")
}

func newDownloadClients(t *testing.T) (*app.DownloadClients, *loginDownloader) {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	box, err := secret.NewBox(bytes.Repeat([]byte{5}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	downloader := &loginDownloader{}

	return app.NewDownloadClients(db, downloader, box), downloader
}

func TestSettingsOfADownloadClientAreTestedBeforeTheyAreSaved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clients, downloader := newDownloadClients(t)

	// A client not declared yet is logged into with the password typed,
	// and nothing is stored.
	typed := "typed"
	test, err := clients.TestSettings(ctx, 0, app.DownloadClientSettings{Name: "New", Kind: core.DownloadClientQBittorrent, URL: "http://new.example:8080", Username: "admin", Password: &typed})
	if err != nil || test.Failure != "" || test.Version != "v5.0.0" {
		t.Errorf("TestSettings(new) = %+v, %v; want a success with the version", test, err)
	}
	if len(downloader.seen) != 1 || downloader.seen[0].Password != "typed" {
		t.Errorf("the new client was logged into as %+v, want the typed password once", downloader.seen)
	}
	if list, err := clients.List(ctx); err != nil || len(list) != 0 {
		t.Errorf("List() after a test = %+v, %v; want nothing stored", list, err)
	}

	// Settings of a client that state no password are tried with the stored
	// one, and are not saved.
	stored := "stored"
	added, err := clients.Add(ctx, app.DownloadClientSettings{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://qbit.example:8080", Username: "admin", Password: &stored, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clients.TestSettings(ctx, added.ID, app.DownloadClientSettings{Name: "Renamed", Kind: core.DownloadClientQBittorrent, URL: "http://other.example:8080", Username: "admin"}); err != nil {
		t.Fatal(err)
	}
	if last := downloader.seen[len(downloader.seen)-1]; last.Password != "stored" || last.URL != "http://other.example:8080" {
		t.Errorf("the settings were tried as %+v, want the stored password at the address typed", last)
	}
	if list, err := clients.List(ctx); err != nil || len(list) != 1 || list[0].Name != "qBit" || list[0].URL != "http://qbit.example:8080" {
		t.Errorf("List() = %+v, %v; want the client as it was", list, err)
	}

	downloader.fail = core.ErrDownloadClientUnauthorized
	if test, err := clients.TestSettings(ctx, added.ID, app.DownloadClientSettings{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://qbit.example:8080"}); err != nil || test.Failure != core.DownloadClientFailureUnauthorized {
		t.Errorf("TestSettings(refused password) = %+v, %v; want the unauthorized failure", test, err)
	}
	if _, err := clients.TestSettings(ctx, 0, app.DownloadClientSettings{Name: "Bad", Kind: "aria2", URL: "http://x.example"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("TestSettings(unknown kind) error = %v, want %v", err, core.ErrInvalid)
	}
	if _, err := clients.TestSettings(ctx, 42, app.DownloadClientSettings{Name: "X", Kind: core.DownloadClientQBittorrent, URL: "http://x.example"}); !errors.Is(err, core.ErrDownloadClientNotFound) {
		t.Errorf("TestSettings(unknown client) error = %v, want %v", err, core.ErrDownloadClientNotFound)
	}
}
