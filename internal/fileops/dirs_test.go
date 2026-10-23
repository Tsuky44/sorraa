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

func TestFreeSpaceMeasuresTheDisk(t *testing.T) {
	t.Parallel()

	free, total, err := (fileops.Dirs{}).FreeSpace(t.TempDir())
	if err != nil || total == 0 || free > total {
		t.Errorf("FreeSpace() = %d of %d, %v; want some room out of a real disk", free, total, err)
	}
	if _, _, err := (fileops.Dirs{}).FreeSpace(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("FreeSpace() of a folder that is not there error = nil, want an error")
	}
}
