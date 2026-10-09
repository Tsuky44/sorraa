package fileops_test

import (
	"os"
	"path/filepath"
	"testing"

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
