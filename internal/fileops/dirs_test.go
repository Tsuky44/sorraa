package fileops_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

func TestIsDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "film.mkv")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "a directory", path: dir, want: true},
		{name: "a file", path: file, want: false},
		{name: "a path that does not exist", path: filepath.Join(dir, "absent"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := fileops.Dirs{}.IsDir(tt.path)
			if err != nil || got != tt.want {
				t.Errorf("IsDir() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestEntries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "The Matrix (1999)"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Alien.mkv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := fileops.Dirs{}.Entries(dir)
	want := []core.FolderEntry{{Name: "Alien.mkv"}, {Name: "The Matrix (1999)", Dir: true}}
	if err != nil || !reflect.DeepEqual(entries, want) {
		t.Errorf("Entries() = %+v, %v; want %+v", entries, err, want)
	}
	if _, err := (fileops.Dirs{}).Entries(filepath.Join(dir, "absent")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Entries(a folder that is not there) error = %v", err)
	}
}

func TestExists(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "film.mkv")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for name, tt := range map[string]struct {
		path string
		want bool
	}{"a file": {file, true}, "a folder": {dir, true}, "nothing": {filepath.Join(dir, "absent.mkv"), false}} {
		if got, err := (fileops.Dirs{}).Exists(tt.path); err != nil || got != tt.want {
			t.Errorf("Exists(%s) = %v, %v; want %v", name, got, err, tt.want)
		}
	}
}

func TestVideoFilesSkipsWhatIsNotTheLibrary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, path := range []string{
		"The Matrix (1999)/The Matrix.mkv", "The Matrix (1999)/poster.jpg", "The Matrix (1999)/info.nfo",
		"Show/Season 01/Show - S01E01.mp4", ".hidden/secret.mkv", fileops.TrashFolder + "/old.mkv", "loose.avi",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	files, truncated, err := (fileops.Dirs{}).VideoFiles(root, 100)
	want := []string{"Show/Season 01/Show - S01E01.mp4", "The Matrix (1999)/The Matrix.mkv", "loose.avi"}
	if err != nil || truncated || !reflect.DeepEqual(files, want) {
		t.Errorf("VideoFiles() = %v, %v, %v; want %v: no picture, no trash, no hidden folder", files, truncated, err, want)
	}

	if files, truncated, err = (fileops.Dirs{}).VideoFiles(root, 2); err != nil || !truncated || len(files) != 2 {
		t.Errorf("VideoFiles(limit 2) = %v, %v, %v; want two files and that there are more", files, truncated, err)
	}
	if _, _, err = (fileops.Dirs{}).VideoFiles(filepath.Join(root, "absent"), 10); err == nil {
		t.Error("VideoFiles() of a folder that is not there error = nil, want an error")
	}
}

func TestVideosSkipsHiddenSystemExtrasAndSamples(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]int{
		"The.Matrix.1999.mkv":                    1000,
		"Action/Blade.Runner.2049.mp4":           1000,
		"Dune (2021)/Dune.2021.mkv":              1000,
		"Dune (2021)/Dune.2021.nfo":              100,
		"Dune (2021)/Extras/Making of.mkv":       1000,
		"Dune (2021)/sample.mkv":                 100,
		"JustNfo/movie.nfo":                      100,
		".hidden/secret.mkv":                     1000,
		"@eaDir/thumb.mkv":                       1000,
		"#recycle/old.mkv":                       1000,
		fileops.TrashFolder + "/2026-10/old.mkv": 1000,
	}
	for rel, size := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := (fileops.Dirs{}).Videos(root)
	if err != nil {
		t.Fatalf("Videos() error = %v", err)
	}
	var paths []string
	for _, f := range got {
		paths = append(paths, f.Path)
	}
	want := []string{"Action/Blade.Runner.2049.mp4", "Dune (2021)/Dune.2021.mkv", "The.Matrix.1999.mkv"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("Videos() = %v; want %v", paths, want)
	}
	if _, err := (fileops.Dirs{}).Videos(filepath.Join(root, "absent")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Videos(absent) error = %v, want fs.ErrNotExist", err)
	}
}

func TestScanTopAndFolderIncludeSamplesExtrasAndDirs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, rel := range []string{
		"Dune (2021)/Dune.2021.mkv",
		"Dune (2021)/Extras/trailer.mkv",
		"Dune (2021)/sample.mkv",
		"Dune (2021)/poster.jpg",
		"Dune (2021)/.hidden.mkv",
		"Dune (2021)/@eaDir/thumb.mkv",
		"Loose.2020.mkv",
		".hidden/secret.mkv",
		"@eaDir/thumb.mkv",
		fileops.TrashFolder + "/2026-10/old.mkv",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("xyz"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "EmptyDir"), 0o750); err != nil {
		t.Fatal(err)
	}

	top, err := (fileops.Dirs{}).ScanTop(root)
	if err != nil {
		t.Fatalf("ScanTop() error = %v", err)
	}
	gotTop := map[string]bool{}
	for _, e := range top {
		gotTop[e.Path] = e.Dir
	}
	want := map[string]bool{"Dune (2021)": true, "EmptyDir": true, "Loose.2020.mkv": false}
	if len(gotTop) != len(want) {
		t.Errorf("ScanTop() = %v, want %v", gotTop, want)
	}
	for name, dir := range want {
		if got, ok := gotTop[name]; !ok || got != dir {
			t.Errorf("ScanTop()[%q] = %v, %v; want dir %v", name, got, ok, dir)
		}
	}

	entries, err := (fileops.Dirs{}).ScanFolder(root, "Dune (2021)", func(rel string) bool { return rel == "Dune (2021)/sample.mkv" })
	if err != nil {
		t.Fatalf("ScanFolder() error = %v", err)
	}
	sizes := map[string]int64{}
	for _, e := range entries {
		sizes[e.Path] = e.Size
	}
	for _, path := range []string{"Dune (2021)", "Dune (2021)/Dune.2021.mkv", "Dune (2021)/Extras", "Dune (2021)/Extras/trailer.mkv", "Dune (2021)/poster.jpg"} {
		if size, ok := sizes[path]; !ok || size != 0 {
			t.Errorf("ScanFolder()[%q] = %d, %v; want listed without its size", path, size, ok)
		}
	}
	if sizes["Dune (2021)/sample.mkv"] != 3 {
		t.Errorf("ScanFolder() size of the asked file = %d, want 3", sizes["Dune (2021)/sample.mkv"])
	}
	for _, skip := range []string{"Dune (2021)/.hidden.mkv", "Dune (2021)/@eaDir", "Dune (2021)/@eaDir/thumb.mkv"} {
		if _, ok := sizes[skip]; ok {
			t.Errorf("ScanFolder() should skip %q", skip)
		}
	}
	if size, err := (fileops.Dirs{}).FileSize(filepath.Join(root, "Loose.2020.mkv")); err != nil || size != 3 {
		t.Errorf("FileSize() = %d, %v; want 3", size, err)
	}
	if _, err := (fileops.Dirs{}).ScanFolder(root, "Absent", func(string) bool { return false }); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ScanFolder(absent) error = %v, want fs.ErrNotExist", err)
	}
}
