package core_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewDownloadClient(t *testing.T) {
	t.Parallel()

	got, err := core.NewDownloadClient(core.DownloadClientDraft{
		Name: " qBittorrent ", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080/", Username: " admin ", Password: " pass word ", Enabled: true,
	})
	want := core.DownloadClient{
		Name: "qBittorrent", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080", Username: "admin", Password: " pass word ", Enabled: true,
		Priority: 1, MovieCategory: "sorraa-movies", SeriesCategory: "sorraa-series",
	}
	if err != nil || got != want {
		t.Fatalf("NewDownloadClient() = %+v, %v\nwant %+v", got, err, want)
	}
	if got.Protocol() != core.DownloadTorrent || got.CategoryFor(core.MediaKindSeries) != "sorraa-series" || got.CategoryFor(core.MediaKindMovie) != "sorraa-movies" {
		t.Errorf("a qBittorrent client = protocol %q, categories %q and %q; want torrent and one category per kind",
			got.Protocol(), got.CategoryFor(core.MediaKindMovie), got.CategoryFor(core.MediaKindSeries))
	}

	valid := core.DownloadClientDraft{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "https://qbit.example", MovieCategory: "films", SeriesCategory: "séries tv", Priority: 3}
	if client, err := core.NewDownloadClient(valid); err != nil || client.MovieCategory != "films" || client.SeriesCategory != "séries tv" || client.Priority != 3 {
		t.Errorf("NewDownloadClient(valid) = %+v, %v; want the stated categories and priority", client, err)
	}

	tests := []struct {
		name   string
		change func(*core.DownloadClientDraft)
	}{
		{"no name", func(d *core.DownloadClientDraft) { d.Name = " " }},
		{"an unknown client", func(d *core.DownloadClientDraft) { d.Kind = "utorrent" }},
		{"no URL", func(d *core.DownloadClientDraft) { d.URL = "" }},
		{"a URL with credentials", func(d *core.DownloadClientDraft) { d.URL = "http://admin:secret-pass@qbit.example" }},
		{"a URL that is not HTTP", func(d *core.DownloadClientDraft) { d.URL = "ftp://qbit.example" }},
		{"a user name too long", func(d *core.DownloadClientDraft) { d.Username = strings.Repeat("u", 201) }},
		{"a password too long", func(d *core.DownloadClientDraft) { d.Password = strings.Repeat("p", 201) }},
		{"a priority out of range", func(d *core.DownloadClientDraft) { d.Priority = 51 }},
		{"a category with a path", func(d *core.DownloadClientDraft) { d.MovieCategory = "../films" }},
		{"a category with a control character", func(d *core.DownloadClientDraft) { d.SeriesCategory = "tv\nseries" }},
		{"a category too long", func(d *core.DownloadClientDraft) { d.SeriesCategory = strings.Repeat("c", 101) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			draft := valid
			tt.change(&draft)
			_, err := core.NewDownloadClient(draft)
			if !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("NewDownloadClient() error = %v, want ErrInvalid", err)
			}
			if strings.Contains(err.Error(), "secret-pass") {
				t.Errorf("NewDownloadClient() error %q quotes the URL, which holds a password", err)
			}
		})
	}
}

func TestReleaseFileInfoHash(t *testing.T) {
	t.Parallel()

	fromFile, err := core.ReleaseFile{Data: []byte(torrentFile)}.InfoHash()
	if err != nil || len(fromFile) != 40 {
		t.Errorf("InfoHash() of a torrent file = %q, %v; want 40 hexadecimal digits", fromFile, err)
	}
	fromMagnet, err := core.ReleaseFile{Magnet: "magnet:?xt=urn:btih:" + strings.ToUpper(fromFile)}.InfoHash()
	if err != nil || fromMagnet != fromFile {
		t.Errorf("InfoHash() of a magnet link = %q, %v; want %q", fromMagnet, err, fromFile)
	}
	if _, err := (core.ReleaseFile{Data: []byte("<html>")}).InfoHash(); !errors.Is(err, core.ErrInvalidTorrent) {
		t.Errorf("InfoHash() of a web page error = %v, want ErrInvalidTorrent", err)
	}
}

func TestDownloadClientFailureOf(t *testing.T) {
	t.Parallel()

	for want, err := range map[core.DownloadClientFailure]error{
		core.DownloadClientFailureUnreachable:        core.ErrDownloadClientUnreachable,
		core.DownloadClientFailureUnauthorized:       core.ErrDownloadClientUnauthorized,
		core.DownloadClientFailureRejected:           core.ErrDownloadClientRejected,
		core.DownloadClientFailureInvalid:            core.ErrDownloadClientInvalidResponse,
		core.DownloadClientFailurePasswordUnreadable: core.ErrDownloadClientPasswordUnreadable,
		"": errors.New("disk full"),
	} {
		if got := core.DownloadClientFailureOf(err); got != want {
			t.Errorf("DownloadClientFailureOf(%v) = %q, want %q", err, got, want)
		}
	}
}
