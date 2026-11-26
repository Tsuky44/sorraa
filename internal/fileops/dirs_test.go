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

func TestScanRootIncludesSamplesExtrasAndDirs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, rel := range []string{
		"Dune (2021)/Dune.2021.mkv",
		"Dune (2021)/Extras/trailer.mkv",
		"Dune (2021)/sample.mkv",
		"Dune (2021)/poster.jpg",
		".hidden/secret.mkv",
		"@eaDir/thumb.mkv",
		fileops.TrashFolder + "/2026-10/old.mkv",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "EmptyDir"), 0o750); err != nil {
		t.Fatal(err)
	}

	entries, err := (fileops.Dirs{}).ScanRoot(root)
	if err != nil {
		t.Fatalf("ScanRoot() error = %v", err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Path] = e.Dir
	}
	for _, want := range []string{
		"Dune (2021)",
		"Dune (2021)/Dune.2021.mkv",
		"Dune (2021)/Extras",
		"Dune (2021)/Extras/trailer.mkv",
		"Dune (2021)/sample.mkv",
		"Dune (2021)/poster.jpg",
		"EmptyDir",
	} {
		if _, ok := got[want]; !ok {
			t.Errorf("ScanRoot() missing %q in %v", want, got)
		}
	}
	for _, skip := range []string{".hidden", "@eaDir", fileops.TrashFolder} {
		if _, ok := got[skip]; ok {
			t.Errorf("ScanRoot() should skip %q", skip)
		}
	}
}
