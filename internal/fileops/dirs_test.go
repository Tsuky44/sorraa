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
