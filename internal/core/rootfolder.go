package core

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// RootFolder is a directory under which the library keeps media. A kind of
// media has at most one default root folder; a folder can be the default of
// several kinds, or of none.
type RootFolder struct {
	ID   int64
	Path string
	// DefaultFor lists, sorted, the kinds of media added here when no folder
	// is asked for.
	DefaultFor []MediaKind
}

// NewRootFolder builds a root folder from an absolute path, cleaned, and the
// kinds it is the default for. Whether the directory exists is not a matter
// for the domain: the caller checks it.
func NewRootFolder(path string, defaultFor []MediaKind) (RootFolder, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		return RootFolder{}, fmt.Errorf("%w: root folder path %q is not absolute", ErrInvalid, path)
	}
	kinds, err := NormalizeKinds(defaultFor)
	if err != nil {
		return RootFolder{}, err
	}

	return RootFolder{Path: filepath.Clean(path), DefaultFor: kinds}, nil
}

// NormalizeKinds returns the given kinds sorted and listed once each, never
// nil, or ErrInvalid when one of them is not a kind of media.
func NormalizeKinds(kinds []MediaKind) ([]MediaKind, error) {
	normalized := []MediaKind{}
	for _, kind := range kinds {
		if !kind.Valid() {
			return nil, fmt.Errorf("%w: unknown kind %q", ErrInvalid, kind)
		}
		if !slices.Contains(normalized, kind) {
			normalized = append(normalized, kind)
		}
	}
	slices.Sort(normalized)

	return normalized, nil
}
