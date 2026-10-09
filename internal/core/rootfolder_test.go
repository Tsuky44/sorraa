package core_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewRootFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	tests := []struct {
		name       string
		path       string
		defaultFor []core.MediaKind
		want       core.RootFolder
		wantErr    error
	}{
		{
			name: "a folder that is nobody's default",
			path: dir,
			want: core.RootFolder{Path: dir, DefaultFor: []core.MediaKind{}},
		},
		{
			name:       "the path is cleaned, the kinds sorted and listed once",
			path:       "  " + filepath.Join(dir, "films", "..", "media") + string(filepath.Separator) + " ",
			defaultFor: []core.MediaKind{core.MediaKindSeries, core.MediaKindMovie, core.MediaKindSeries},
			want: core.RootFolder{
				Path:       filepath.Join(dir, "media"),
				DefaultFor: []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries},
			},
		},
		{name: "a relative path is refused", path: filepath.Join("media", "films"), wantErr: core.ErrInvalid},
		{name: "an empty path is refused", path: "   ", wantErr: core.ErrInvalid},
		{name: "an unknown kind is refused", path: dir, defaultFor: []core.MediaKind{"book"}, wantErr: core.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := core.NewRootFolder(tt.path, tt.defaultFor)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewRootFolder() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.Path != tt.want.Path || !slices.Equal(got.DefaultFor, tt.want.DefaultFor) || got.DefaultFor == nil {
				t.Errorf("NewRootFolder() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
