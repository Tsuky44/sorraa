package fileops_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// touch creates the files at the slash-separated paths under dir, and
// their folders.
func touch(t *testing.T, dir string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if strings.HasSuffix(path, "/") {
			if err := os.MkdirAll(full, 0o750); err != nil {
				t.Fatal(err)
			}

			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSubfolders(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	touch(t, dir, "b/", "Alpha/", ".hidden/", "@eaDir/", "$RECYCLE.BIN/", "film.mkv")
	want := []string{"Alpha", "b"}
	// A link to a folder is a folder; making one may need rights Windows
	// does not give.
	if err := os.Symlink(filepath.Join(dir, "b"), filepath.Join(dir, "c-link")); err == nil {
		want = append(want, "c-link")
	}
	folders := fileops.NewServerFolders()

	got, err := folders.Subfolders(dir)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Subfolders = %q, %v, want %q", got, err, want)
	}
	if _, err := folders.Subfolders(filepath.Join(dir, "gone")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Subfolders of a missing folder: error = %v, want fs.ErrNotExist", err)
	}
	if _, err := folders.Subfolders(filepath.Join(dir, "film.mkv")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Subfolders of a file: error = %v, want fs.ErrNotExist", err)
	}
	if free, err := folders.Free(dir); err != nil || free <= 0 {
		t.Errorf("Free = %d, %v, want some room", free, err)
	}
}

// readNames is how the tests read names: the title is the name up to its
// first dot or dash, an episode says S01E.
var readNames = core.SurveyRules{
	Depth: 5, Entries: 1000, Videos: 1000,
	Video: func(name string) (string, bool) {
		title, _, _ := strings.Cut(strings.ToLower(name), ".")
		title, _, _ = strings.Cut(title, " - ")

		return title, strings.Contains(name, "S01E")
	},
	SeasonFolder: func(name string) bool { return strings.HasPrefix(name, "Season") },
}

// counts writes a survey as path: videos/episodes/titles, from the place.
func counts(t *testing.T, place string, surveys []core.FolderSurvey) map[string][3]int {
	t.Helper()
	out := map[string][3]int{}
	for _, survey := range surveys {
		rel, err := filepath.Rel(place, survey.Path)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.ToSlash(rel)] = [3]int{survey.Videos, survey.Episodes, survey.Titles}
	}

	return out
}

func TestSurvey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	touch(t, dir,
		"Films/The Matrix (1999)/The.Matrix.1999.1080p.mkv",
		"Films/Alien (1979)/movie.mkv",
		"Films/Heat.1995.mkv",
		"Films/Heat.1995.sample.mkv",
		"Series/Dark/Season 1/Dark.S01E01.mkv",
		"Series/Dark/Season 1/Dark.S01E02.mkv",
		"Series/Dark/Season 1/notes.txt",
		"Series/Kaamelott/Kaamelott - S01E01.mkv",
		".hidden/x.mkv",
		"Other/y.mkv",
		"Deep/a/b/c/d/e/f.mkv",
	)
	place := core.ServerPlace{Path: dir, Kind: core.PlaceMount}
	folders := fileops.NewServerFolders()

	surveys, err := folders.Survey(context.Background(), place, []string{filepath.Join(dir, "Other")}, readNames)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][3]int{
		".":                       {6, 3, 2},
		"Films":                   {3, 0, 3},
		"Films/The Matrix (1999)": {1, 0, 1},
		"Films/Alien (1979)":      {1, 0, 1},
		"Series":                  {3, 3, 2},
		"Series/Dark":             {2, 2, 1},
		"Series/Kaamelott":        {1, 1, 1},
		"Deep":                    {0, 0, 0},
		"Deep/a":                  {0, 0, 0},
	}
	if got := counts(t, dir, surveys); !reflect.DeepEqual(got, want) {
		t.Errorf("survey\n got %v\nwant %v", got, want)
	}
	for _, survey := range surveys {
		if survey.AtLeast || survey.Place != place {
			t.Errorf("%s: at least %v, place %v, want exact counts in %v", survey.Path, survey.AtLeast, survey.Place, place)
		}
	}

	t.Run("a walk stops at its limits", func(t *testing.T) {
		t.Parallel()
		rules := readNames
		rules.Videos = 2
		surveys, err := folders.Survey(context.Background(), place, nil, rules)
		if err != nil {
			t.Fatal(err)
		}
		if surveys[0].Path != dir || surveys[0].Videos != 2 || !surveys[0].AtLeast {
			t.Errorf("place = %+v, want 2 videos at least", surveys[0])
		}
	})
	t.Run("a walk past its time says its counts are lower bounds", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		surveys, err := folders.Survey(ctx, place, nil, readNames)
		if err != nil || len(surveys) == 0 || !surveys[0].AtLeast {
			t.Errorf("survey = %+v, %v, want lower bounds", surveys, err)
		}
	})
	t.Run("a place that is not a folder", func(t *testing.T) {
		t.Parallel()
		_, err := folders.Survey(context.Background(), core.ServerPlace{Path: filepath.Join(dir, "gone")}, nil, readNames)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error = %v, want fs.ErrNotExist", err)
		}
	})
}

func TestParseMountInfo(t *testing.T) {
	t.Parallel()
	table := strings.Join([]string{
		`1001 900 0:123 / / rw,relatime master:1 - overlay overlay rw,lowerdir=/x`,
		`1002 1001 0:124 / /proc rw,nosuid - proc proc rw`,
		`1003 1001 0:125 / /dev rw - tmpfs tmpfs rw`,
		`1004 1003 0:126 / /dev/shm rw - tmpfs shm rw`,
		`1010 1001 0:49 /user/Films /media rw,noatime - fuse.shfs shfs rw`,
		`1011 1001 8:1 /cache/downloads /downloads rw master:2 - xfs /dev/sdb1 rw`,
		`1012 1001 8:1 /appdata/sorraa /config rw - btrfs /dev/loop2 rw`,
		`1013 1001 8:1 /etc/hosts /etc/hosts rw - btrfs /dev/loop2 rw`,
		`1014 1001 0:50 / /mnt/My\040Disk rw - ext4 /dev/sdc1 rw`,
		`1015 1001 0:51 / /media rw - ext4 /dev/sdd1 rw`,
		`a line that is not one`,
	}, "\n")

	got, err := fileops.ParseMountInfo(strings.NewReader(table))
	want := []string{"/media", "/downloads", "/config", "/mnt/My Disk"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ParseMountInfo = %q, %v, want %q", got, err, want)
	}
}

func TestPlaces(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	place := core.ServerPlace{Path: dir, Kind: core.PlaceMount}

	got, err := fileops.NewServerFolders().WithPlaces(place).Places()
	if err != nil || !reflect.DeepEqual(got, []core.ServerPlace{place}) {
		t.Errorf("Places = %v, %v, want the place given", got, err)
	}
	// The places of the system all exist, the top first.
	system, err := fileops.NewServerFolders().Places()
	if err != nil {
		t.Fatal(err)
	}
	for _, place := range system {
		if info, err := os.Stat(place.Path); err != nil || !info.IsDir() {
			t.Errorf("place %v is not a folder: %v", place, err)
		}
	}
}
