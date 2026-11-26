package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// fakeMappings is a fixed list of path mappings.
type fakeMappings []core.PathMapping

func (f fakeMappings) PathMappings(context.Context) ([]core.PathMapping, error) { return f, nil }

// makeFiles creates empty files, and their folders, at the slash-separated
// paths under dir; a path ending with a slash is a folder.
func makeFiles(t *testing.T, dir string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		full := filepath.Join(dir, filepath.FromSlash(path))
		folder := filepath.Dir(full)
		if path[len(path)-1] == '/' {
			folder = full
		}
		if err := os.MkdirAll(folder, 0o750); err != nil {
			t.Fatal(err)
		}
		if folder != full {
			if err := os.WriteFile(full, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestBrowseTheServerFolders(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	makeFiles(t, dir, "Films/", "Series/", ".hidden/", "film.mkv")
	store := &fakeFolderStore{folders: []core.RootFolder{{ID: 1, Path: filepath.Join(dir, "Films")}}}
	place := core.ServerPlace{Path: dir, Kind: core.PlaceMount}
	folders := app.NewServerFolders(store, fakeMappings{}, fileops.NewServerFolders().WithPlaces(place))
	ctx := context.Background()

	places, err := folders.Browse(ctx, "", "", 0)
	if err != nil || places.Total != 1 || places.Items[0] != (app.ServerFolder{Name: dir, Path: dir, Place: core.PlaceMount}) {
		t.Errorf("places = %+v, %v, want the one place", places, err)
	}

	page, err := folders.Browse(ctx, dir, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []app.ServerFolder{
		{Name: "Films", Path: filepath.Join(dir, "Films"), RootFolderID: 1},
		{Name: "Series", Path: filepath.Join(dir, "Series")},
	}
	if !reflect.DeepEqual(page.Items, want) || page.Total != 2 || page.Next != "" {
		t.Errorf("folders = %+v, want %+v and no next page", page, want)
	}
	if page.Path != dir || page.Parent != filepath.Dir(dir) || !page.FreeKnown {
		t.Errorf("page = %s above %s, free known %v; want %s above %s, its room", page.Path, page.Parent, page.FreeKnown, dir, filepath.Dir(dir))
	}

	first, err := folders.Browse(ctx, dir, "", 1)
	if err != nil || len(first.Items) != 1 || first.Items[0].Name != "Films" || first.Next != "Films" {
		t.Errorf("first page = %+v, %v, want Films and a next page", first, err)
	}
	second, err := folders.Browse(ctx, dir, first.Next, 1)
	if err != nil || len(second.Items) != 1 || second.Items[0].Name != "Series" || second.Next != "" {
		t.Errorf("second page = %+v, %v, want Series alone", second, err)
	}

	for _, refused := range []struct {
		path    string
		limit   int
		wantErr error
	}{
		{path: filepath.Join("media", "films"), wantErr: core.ErrInvalid},
		{path: filepath.Join(dir, ".hidden"), wantErr: core.ErrFolderNotBrowsable},
		{path: filepath.Join(dir, "gone"), wantErr: core.ErrFolderNotFound},
		{path: filepath.Join(dir, "film.mkv"), wantErr: core.ErrFolderNotFound},
		{path: dir, limit: -1, wantErr: core.ErrInvalid},
	} {
		if _, err := folders.Browse(ctx, refused.path, "", refused.limit); !errors.Is(err, refused.wantErr) {
			t.Errorf("Browse(%s, limit %d) error = %v, want %v", refused.path, refused.limit, err, refused.wantErr)
		}
	}
}

func TestSuggestRootFoldersOfTheServer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	media, downloads := filepath.Join(dir, "media"), filepath.Join(dir, "downloads")
	files := []string{
		"media/Films/The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264.mkv",
		"media/Films/Alien (1979)/Alien.1979.REMASTERED.1080p.mkv",
		"media/Films/Heat.1995.720p.mkv",
		"downloads/complete/Some.Film.2020.1080p.WEB.mkv",
	}
	for _, concert := range []string{"Live at Pompeii", "Stop Making Sense", "Woodstock"} {
		for part := 1; part <= 4; part++ {
			files = append(files, fmt.Sprintf("media/Concerts/%s/%s.Part.%d.mkv", concert, concert, part))
		}
	}
	for episode := 1; episode <= 10; episode++ {
		files = append(files, fmt.Sprintf("media/Series/Dark/Season 1/Dark.S01E%02d.1080p.WEB.mkv", episode))
	}
	makeFiles(t, dir, files...)
	disk := fileops.NewServerFolders().WithPlaces(
		core.ServerPlace{Path: downloads, Kind: core.PlaceMount},
		core.ServerPlace{Path: media, Kind: core.PlaceMount},
	)
	mappings := fakeMappings{{ID: 1, DownloadClientID: 1, Remote: "/data", Local: downloads}}
	ctx := context.Background()

	brief := func(suggestions app.RootFolderSuggestions) []string {
		out := []string{}
		for _, item := range suggestions.Items {
			if !item.FreeKnown {
				t.Errorf("%s: room unknown", item.Path)
			}
			out = append(out, fmt.Sprintf("%s %q %d/%d/%d %v",
				filepath.Base(item.Path), item.Kind, item.Videos, item.Episodes, item.Titles, item.Reasons))
		}

		return out
	}

	got, err := app.NewServerFolders(&fakeFolderStore{}, mappings, disk).Suggest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`Series "series" 10/10/1 [library_name episodes]`,
		`Films "movie" 3/0/3 [library_name]`,
		`Concerts "movie" 12/0/3 [several_titles films]`,
	}
	if !reflect.DeepEqual(brief(got), want) {
		t.Errorf("suggestions\n got %q\nwant %q", brief(got), want)
	}
	if wantSkipped := []core.SkippedFolder{{Path: downloads, Reason: core.SkippedDownloadFolder}}; !reflect.DeepEqual(got.Skipped, wantSkipped) {
		t.Errorf("skipped = %v, want %v", got.Skipped, wantSkipped)
	}

	declared := &fakeFolderStore{folders: []core.RootFolder{{ID: 1, Path: filepath.Join(media, "Films")}}}
	got, err = app.NewServerFolders(declared, mappings, disk).Suggest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || len(got.Skipped) != 2 || got.Skipped[1] != (core.SkippedFolder{Path: filepath.Join(media, "Films"), Reason: core.SkippedRootFolder}) {
		t.Errorf("with Films declared: %q, skipped %v; want Series and Concerts, Films skipped", brief(got), got.Skipped)
	}
}
