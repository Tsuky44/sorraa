package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/secret"
)

// diskConnector is a remote share served by a folder of the disk: the path
// "/seedbox/x" on the share is the file x of the folder. It counts how many
// connections were opened and closed.
type diskConnector struct {
	folder  string
	hostKey string
	fail    error
	dialed  atomic.Int32
	closed  atomic.Int32
	seen    core.RemoteShare
}

func (d *diskConnector) Dial(_ context.Context, share core.RemoteShare) (core.RemoteFS, error) {
	d.dialed.Add(1)
	d.seen = share
	if d.fail != nil {
		return nil, d.fail
	}

	return &diskRemote{owner: d}, nil
}

type diskRemote struct{ owner *diskConnector }

func (r *diskRemote) local(p string) string {
	return filepath.Join(r.owner.folder, filepath.FromSlash(strings.TrimPrefix(p, "/seedbox/")))
}

func (r *diskRemote) HostKey() string { return r.owner.hostKey }

func (r *diskRemote) Close() error {
	r.owner.closed.Add(1)

	return nil
}

func (r *diskRemote) List(_ context.Context, folder string) ([]core.RemoteEntry, error) {
	root := r.local(folder)
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []core.RemoteEntry{{Size: info.Size()}}, nil
	}
	var entries []core.RemoteEntry
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, file)
		entries = append(entries, core.RemoteEntry{Path: filepath.ToSlash(relative), Size: info.Size()})

		return nil
	})

	return entries, err
}

func (r *diskRemote) Open(_ context.Context, file string) (io.ReadCloser, error) {
	return os.Open(r.local(file))
}

func (r *diskRemote) Remove(_ context.Context, file string) error { return os.Remove(r.local(file)) }

// shareOpener adapts the use cases of the shares to the port of fileops.
type shareOpener struct{ shares *app.RemoteShares }

func (o shareOpener) Open(ctx context.Context, id int64) (core.RemoteFS, error) {
	return o.shares.Open(ctx, id)
}

// remoteImporter is an importer whose downloads are on a remote share.
type remoteImporter struct {
	importFixture
	connector *diskConnector
	shares    *app.RemoteShares
	share     core.RemoteShare
	importer  *app.Importer
}

func newRemoteImporter(t *testing.T) remoteImporter {
	t.Helper()
	ctx := context.Background()
	f := newImporter(t)

	box, err := secret.NewBox(bytes.Repeat([]byte{4}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	connector := &diskConnector{folder: f.downloads, hostKey: "SHA256:seen"}
	shares := app.NewRemoteShares(f.db, map[core.RemoteShareProtocol]app.RemoteConnector{core.RemoteShareSFTP: connector}, box)
	password := "secret"
	share, err := shares.Add(ctx, app.RemoteShareSettings{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "box.example.net", Username: "me", Password: &password})
	if err != nil {
		t.Fatal(err)
	}
	mapping, err := core.NewPathMapping(1, "/shared", "/seedbox")
	if err != nil {
		t.Fatal(err)
	}
	if mapping, err = mapping.OnShare(share.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.CreatePathMapping(ctx, mapping); err != nil {
		t.Fatal(err)
	}

	now := func() time.Time { return f.now }
	files := fileops.New(f.db, now).WithShares(shareOpener{shares})
	importer := app.NewImporter(f.db, f.db, storedLibrary{f.db}, f.db, f.db, files, now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return remoteImporter{importFixture: f, connector: connector, shares: shares, share: share, importer: importer}
}

func TestImportADownloadKeptOnARemoteShare(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newRemoteImporter(t)
	series := r.media(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Pilot"}, {Number: 2, Title: "Cat's in the Bag"}}}},
	})

	const release = "Breaking.Bad.S01.1080p.WEB-DL.DD5.1.H.264-GRP"
	r.download(t, release+"/Breaking.Bad.S01E01.1080p.WEB-DL.mkv", 3000)
	r.download(t, release+"/Breaking.Bad.S01E02.1080p.WEB-DL.mkv", 3100)
	grab := r.completed(t, series, series.Units[0].ID, release, "/shared/"+release)

	result, err := r.importer.Import(ctx, grab.ID)
	if err != nil || result.Grab.Status != core.GrabImported || len(result.Imported) != 2 {
		t.Fatalf("Import() = %+v, %v; want both episodes imported from the share", result, err)
	}
	for _, imported := range result.Imported {
		if imported.Kind != core.FileOperationCopy {
			t.Errorf("%s was brought in as %q, want a copy: a hard link cannot cross machines", imported.Path, imported.Kind)
		}
		if !r.inLibrary(imported.Path) {
			t.Errorf("the library does not hold %q", imported.Path)
		}
	}
	if dialed, closed := r.connector.dialed.Load(), r.connector.closed.Load(); dialed != 1 || closed != 1 {
		t.Errorf("the import connected %d times and closed %d; want one connection, closed at the end", dialed, closed)
	}
	if _, err := os.Stat(filepath.Join(r.downloads, release, "Breaking.Bad.S01E01.1080p.WEB-DL.mkv")); err != nil {
		t.Errorf("the share lost its file in the default mode: %v", err)
	}
	if r.connector.seen.Password != "secret" || r.connector.seen.Host != "box.example.net" {
		t.Errorf("the connector was given %+v, want the host and the password in clear", r.connector.seen)
	}
	pinned, err := r.db.RemoteShare(ctx, r.share.ID)
	if err != nil || pinned.HostKey != "SHA256:seen" {
		t.Errorf("RemoteShare() = %+v, %v; want the host key pinned on the first connection", pinned, err)
	}
}

func TestImportInMoveModeRemovesTheFileFromTheShare(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newRemoteImporter(t)
	film := r.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	if _, err := r.importer.SetSettings(ctx, app.ImportSettings{Mode: core.ImportMove, Naming: core.DefaultNaming()}); err != nil {
		t.Fatal(err)
	}

	const release = "The.Matrix.1999.1080p.BluRay.x264-GRP.mkv"
	r.download(t, release, 5000)
	grab := r.completed(t, film, film.Units[0].ID, release, path.Join("/shared", release))

	result, err := r.importer.Import(ctx, grab.ID)
	if err != nil || len(result.Imported) != 1 || !r.inLibrary(result.Imported[0].Path) {
		t.Fatalf("Import() = %+v, %v; want the film imported", result, err)
	}
	if _, err := os.Stat(filepath.Join(r.downloads, release)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still on the share after a move: %v", err)
	}
}

func TestAnImportSaysWhenTheRemoteShareCannotBeOpened(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newRemoteImporter(t)
	film := r.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	r.connector.fail = core.ErrRemoteShareUnreachable

	grab := r.completed(t, film, film.Units[0].ID, "The.Matrix.1999.1080p.BluRay.x264-GRP.mkv", "/shared/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv")
	result, err := r.importer.Import(ctx, grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v, want the failure kept on the grab", err)
	}
	if result.Grab.Status != core.GrabImportFailed || !strings.Contains(result.Grab.Message, "remote share") {
		t.Errorf("Import() left the grab %q with %q; want import_failed saying the share cannot be opened", result.Grab.Status, result.Grab.Message)
	}
}

func TestRemoteSharesKeepTheirPasswordSealed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newRemoteImporter(t)

	stored, err := r.db.RemoteShare(ctx, r.share.ID)
	if err != nil || stored.Password == "" || stored.Password == "secret" {
		t.Fatalf("the stored password is %q (%v); want it sealed", stored.Password, err)
	}

	// Without a password in the settings the share keeps the one it has.
	replaced, err := r.shares.Replace(ctx, r.share.ID, app.RemoteShareSettings{Name: "Seedbox 2", Protocol: core.RemoteShareSFTP, Host: "box.example.net", Username: "me"})
	if err != nil || replaced.Password != stored.Password {
		t.Errorf("Replace() = %+v, %v; want the password kept", replaced, err)
	}

	test, err := r.shares.Test(ctx, r.share.ID)
	if err != nil || test.Failure != "" || test.HostKey != "SHA256:seen" {
		t.Errorf("Test() = %+v, %v; want a success with the host key", test, err)
	}
	if after, _ := r.db.RemoteShare(ctx, r.share.ID); after.HostKey != "SHA256:seen" {
		t.Errorf("the host key of a share on the same host is %q, want it kept", after.HostKey)
	}

	// Another host is not the one that was pinned.
	moved, err := r.shares.Replace(ctx, r.share.ID, app.RemoteShareSettings{Name: "Seedbox 2", Protocol: core.RemoteShareSFTP, Host: "other.example.net", Username: "me"})
	if err != nil || moved.HostKey != "" {
		t.Errorf("Replace(other host) = %+v, %v; want the pinned host key forgotten", moved, err)
	}

	r.connector.fail = core.ErrRemoteShareUnauthorized
	test, err = r.shares.Test(ctx, r.share.ID)
	if err != nil || test.Failure != core.RemoteShareFailureUnauthorized {
		t.Errorf("Test(wrong credentials) = %+v, %v; want the failure named, not an error", test, err)
	}
	if err := r.shares.Remove(ctx, 99); !errors.Is(err, core.ErrRemoteShareNotFound) {
		t.Errorf("Remove(unknown) error = %v, want %v", err, core.ErrRemoteShareNotFound)
	}
}

func TestSettingsOfARemoteShareAreTestedBeforeTheyAreSaved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newRemoteImporter(t)

	// A share not declared yet is dialled with the password typed.
	typed := "typed"
	test, err := r.shares.TestSettings(ctx, 0, app.RemoteShareSettings{Name: "New", Protocol: core.RemoteShareSFTP, Host: "new.example.net", Username: "me", Password: &typed})
	if err != nil || test.Failure != "" || test.HostKey != "SHA256:seen" {
		t.Errorf("TestSettings(new) = %+v, %v; want a success with the host key", test, err)
	}
	if r.connector.seen.Password != "typed" || r.connector.seen.HostKey != "" {
		t.Errorf("the new share was dialled as %+v, want the typed password and no host key to check", r.connector.seen)
	}
	if shares, err := r.shares.List(ctx); err != nil || len(shares) != 1 {
		t.Errorf("List() after a test = %+v, %v; want only the share declared", shares, err)
	}

	// Settings of a share that state no password are tried with the stored
	// one, against the host key pinned for the same host.
	if _, err := r.shares.Test(ctx, r.share.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.shares.TestSettings(ctx, r.share.ID, app.RemoteShareSettings{Name: "Renamed", Protocol: core.RemoteShareSFTP, Host: "box.example.net", Username: "me"}); err != nil {
		t.Fatal(err)
	}
	if r.connector.seen.Password != "secret" || r.connector.seen.HostKey != "SHA256:seen" {
		t.Errorf("the settings were dialled as %+v, want the stored password and the pinned host key", r.connector.seen)
	}

	// Another host has no key to check, and a test pins none.
	if _, err := r.shares.Replace(ctx, r.share.ID, app.RemoteShareSettings{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "other.example.net", Username: "me"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.shares.TestSettings(ctx, r.share.ID, app.RemoteShareSettings{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "other.example.net", Username: "me"}); err != nil {
		t.Fatal(err)
	}
	if after, _ := r.db.RemoteShare(ctx, r.share.ID); after.HostKey != "" || after.Name != "Seedbox" {
		t.Errorf("the share after a test is %+v, want it unchanged, no host key pinned", after)
	}

	r.connector.fail = core.ErrRemoteShareUnauthorized
	if test, err := r.shares.TestSettings(ctx, r.share.ID, app.RemoteShareSettings{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "other.example.net", Username: "me"}); err != nil || test.Failure != core.RemoteShareFailureUnauthorized {
		t.Errorf("TestSettings(wrong credentials) = %+v, %v; want the failure named", test, err)
	}
	if _, err := r.shares.TestSettings(ctx, 0, app.RemoteShareSettings{Name: "Bad", Protocol: "nfs", Host: "x.example.net"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("TestSettings(unknown protocol) error = %v, want %v", err, core.ErrInvalid)
	}
	if _, err := r.shares.TestSettings(ctx, 99, app.RemoteShareSettings{Name: "X", Protocol: core.RemoteShareSFTP, Host: "x.example.net"}); !errors.Is(err, core.ErrRemoteShareNotFound) {
		t.Errorf("TestSettings(unknown share) error = %v, want %v", err, core.ErrRemoteShareNotFound)
	}
}
