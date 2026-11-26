package core_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestBrowsablePath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	type browseCase struct {
		name    string
		path    string
		want    string
		wantErr error
	}
	tests := []browseCase{
		{name: "a folder is cleaned", path: " " + filepath.Join(dir, "films", "..", "series") + " ", want: filepath.Join(dir, "series")},
		{name: "a relative path is refused", path: filepath.Join("media", "films"), wantErr: core.ErrInvalid},
		{name: "a hidden folder is refused", path: filepath.Join(dir, ".secrets"), wantErr: core.ErrFolderNotBrowsable},
		{name: "a folder under a hidden one is refused", path: filepath.Join(dir, ".secrets", "keys"), wantErr: core.ErrFolderNotBrowsable},
	}
	// The pseudo file systems exist where a path starting at / is absolute.
	if filepath.IsAbs("/proc") {
		tests = append(tests,
			browseCase{name: "the processes are refused", path: "/proc/1", wantErr: core.ErrFolderNotBrowsable},
			browseCase{name: "the devices are refused", path: "/dev", wantErr: core.ErrFolderNotBrowsable},
			browseCase{name: "a folder whose name starts like one is not", path: "/devices", want: "/devices"},
		)
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := core.BrowsablePath(test.path)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("BrowsablePath(%q) error = %v, want %v", test.path, err, test.wantErr)
			}
			if got != test.want {
				t.Errorf("BrowsablePath(%q) = %q, want %q", test.path, got, test.want)
			}
		})
	}
}

// at builds the survey of a folder: its videos, how many are episodes, how
// many titles they are of.
func at(place core.ServerPlace, path string, videos, episodes, titles int) core.FolderSurvey {
	rel := strings.TrimPrefix(strings.TrimPrefix(path, place.Path), "/")
	depth := 0
	if rel != "" {
		depth = strings.Count(rel, "/") + 1
	}

	return core.FolderSurvey{
		Path: path, Name: filepath.Base(path), Place: place, Depth: depth,
		Videos: videos, Episodes: episodes, Titles: titles,
	}
}

// brief writes a suggestion as "path kind reason,reason".
func brief(suggestions []core.RootFolderSuggestion) []string {
	out := []string{}
	for _, suggestion := range suggestions {
		reasons := make([]string, 0, len(suggestion.Reasons))
		for _, reason := range suggestion.Reasons {
			reasons = append(reasons, string(reason))
		}
		kind := string(suggestion.Kind)
		if kind == "" {
			kind = "mixed"
		}
		out = append(out, fmt.Sprintf("%s %s %s", suggestion.Path, kind, strings.Join(reasons, ",")))
	}

	return out
}

func TestSuggestRootFolders(t *testing.T) {
	t.Parallel()
	media := core.ServerPlace{Path: "/media", Kind: core.PlaceMount}
	downloads := core.ServerPlace{Path: "/downloads", Kind: core.PlaceMount}
	config := core.ServerPlace{Path: "/config", Kind: core.PlaceMount}
	container := []core.FolderSurvey{
		at(media, "/media", 11866, 10450, 4),
		at(media, "/media/Films", 1284, 20, 1270),
		at(media, "/media/Series", 9412, 9300, 214),
		at(media, "/media/Series/Arcane (2021)", 18, 18, 1),
		at(media, "/media/Animes", 1106, 1100, 38),
		at(media, "/media/Concerts", 64, 30, 64),
		at(downloads, "/downloads", 300, 120, 250),
		at(downloads, "/downloads/complete", 280, 110, 240),
		at(config, "/config", 0, 0, 0),
	}
	movies := core.ServerPlace{Path: "/movies", Kind: core.PlaceMount}
	tv := core.ServerPlace{Path: "/tv", Kind: core.PlaceMount}
	data := core.ServerPlace{Path: "/data", Kind: core.PlaceMount}
	home := core.ServerPlace{Path: "/home/me", Kind: core.PlaceHome}
	drive := core.ServerPlace{Path: "/d", Kind: core.PlaceDrive}

	many := []core.FolderSurvey{}
	for i := range 15 {
		many = append(many, at(media, fmt.Sprintf("/media/Films %02d", i), i, 0, i))
	}

	tests := []struct {
		name        string
		surveys     []core.FolderSurvey
		declared    []string
		downloads   []string
		want        []string
		wantSkipped []core.SkippedFolder
	}{
		{
			name:      "the volumes of a container: the libraries in them, not the downloads",
			surveys:   container,
			downloads: []string{"/downloads"},
			want: []string{
				"/media/Series series library_name,several_titles,episodes",
				"/media/Films movie library_name,several_titles,films",
				"/media/Animes series library_name,several_titles,episodes",
				"/media/Concerts mixed several_titles",
			},
			wantSkipped: []core.SkippedFolder{{Path: "/downloads", Reason: core.SkippedDownloadFolder}},
		},
		{
			name:      "the root folders already declared are not proposed again",
			surveys:   container,
			declared:  []string{"/media/Films", "/media/Series"},
			downloads: []string{"/downloads"},
			want: []string{
				"/media/Animes series library_name,several_titles,episodes",
				"/media/Concerts mixed several_titles",
			},
			wantSkipped: []core.SkippedFolder{
				{Path: "/downloads", Reason: core.SkippedDownloadFolder},
				{Path: "/media/Films", Reason: core.SkippedRootFolder},
				{Path: "/media/Series", Reason: core.SkippedRootFolder},
			},
		},
		{
			name: "one volume for each kind",
			surveys: []core.FolderSurvey{
				at(movies, "/movies", 500, 0, 480),
				at(movies, "/movies/Alien (1979)", 1, 0, 1),
				at(tv, "/tv", 3000, 3000, 60),
				at(tv, "/tv/Dark (2017)", 26, 26, 1),
			},
			want: []string{
				"/tv series mount_point,library_name,several_titles,episodes",
				"/movies movie mount_point,library_name,several_titles,films",
			},
			wantSkipped: []core.SkippedFolder{},
		},
		{
			name: "a volume shared by the downloads and the library",
			surveys: []core.FolderSurvey{
				at(data, "/data", 900, 500, 2),
				at(data, "/data/media", 800, 450, 2),
				at(data, "/data/media/movies", 350, 0, 340),
				at(data, "/data/media/tv", 450, 450, 30),
				at(data, "/data/torrents", 100, 50, 90),
				at(data, "/data/torrents/movies", 50, 0, 50),
			},
			want: []string{
				"/data/media/tv series library_name,episodes",
				"/data/media/movies movie library_name,films",
			},
			wantSkipped: []core.SkippedFolder{{Path: "/data/torrents", Reason: core.SkippedDownloadFolder}},
		},
		{
			name: "a library holds the libraries under it, and a show alone is not one",
			surveys: []core.FolderSurvey{
				at(media, "/media", 300, 200, 2),
				at(media, "/media/Breaking Bad", 62, 62, 1),
				at(media, "/media/Series", 240, 240, 12),
				at(media, "/media/Series/Anime", 40, 40, 4),
			},
			want:        []string{"/media/Series series library_name,several_titles,episodes"},
			wantSkipped: []core.SkippedFolder{},
		},
		{
			name: "the content says the kind over the name, the name when there is little content",
			surveys: []core.FolderSurvey{
				at(media, "/media/Films", 40, 38, 5),
				at(media, "/media/Séries TV", 0, 0, 0),
				at(media, "/media/Films et séries", 2, 1, 2),
				at(media, "/media/Friends The Complete Series", 236, 236, 1),
			},
			want: []string{
				"/media/Friends The Complete Series series library_name,episodes",
				"/media/Films series library_name,several_titles,episodes",
				"/media/Séries TV series library_name",
			},
			wantSkipped: []core.SkippedFolder{},
		},
		{
			name: "a home and the top of a drive are libraries by their name only",
			surveys: []core.FolderSurvey{
				at(home, "/home/me", 30, 0, 25),
				at(home, "/home/me/Vidéos", 12, 0, 12),
				at(home, "/home/me/Downloads", 8, 0, 8),
				at(drive, "/d", 120, 0, 118),
				at(drive, "/d/Clips", 4, 0, 4),
				at(drive, "/d/Films", 100, 0, 98),
			},
			want: []string{
				"/d/Films movie library_name,several_titles,films",
				"/home/me/Vidéos movie several_titles,films",
			},
			wantSkipped: []core.SkippedFolder{{Path: "/home/me/Downloads", Reason: core.SkippedDownloadFolder}},
		},
		{
			name:        "the suggestions are bounded",
			surveys:     many,
			want:        brief(nil),
			wantSkipped: []core.SkippedFolder{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, skipped := core.SuggestRootFolders(test.surveys, test.declared, test.downloads)
			if test.name == "the suggestions are bounded" {
				if len(got) != core.MaxRootFolderSuggestions || got[0].Path != "/media/Films 14" {
					t.Errorf("got %d suggestions starting with %v, want %d starting with the fullest", len(got), brief(got), core.MaxRootFolderSuggestions)
				}

				return
			}
			if !reflect.DeepEqual(brief(got), test.want) {
				t.Errorf("suggestions\n got %q\nwant %q", brief(got), test.want)
			}
			if !reflect.DeepEqual(skipped, test.wantSkipped) {
				t.Errorf("skipped = %v, want %v", skipped, test.wantSkipped)
			}
		})
	}
}
