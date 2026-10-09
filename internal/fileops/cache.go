package fileops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Tsuky44/sorraa/internal/core"
)

// cacheName is what an entry may be called: a plain file name, which can
// neither leave the directory nor collide with a write in progress.
var cacheName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

// Cache is a directory of files that can all be fetched again (ADR 0012).
//
// Unlike library files, its entries are not journaled: losing one costs a
// download, and the whole directory may be deleted at any time.
type Cache struct {
	dir string
}

// NewCache returns the cache kept in dir, creating the directory if needed.
func NewCache(dir string) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create cache directory: %w", err)
	}

	return &Cache{dir: dir}, nil
}

// Read returns the entry called name. Its error wraps fs.ErrNotExist when
// the cache has no such entry.
func (c *Cache) Read(name string) ([]byte, error) {
	path, err := c.path(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path) //nolint:gosec // path is the cache directory and a validated plain name
	if err != nil {
		return nil, fmt.Errorf("read cache entry %s: %w", name, err)
	}

	return data, nil
}

// Write stores data as the entry called name, replacing any previous one.
// A reader sees the old entry or the new one, never a partial file, and an
// interrupted write leaves the entry as it was.
func (c *Cache) Write(name string, data []byte) (err error) {
	path, err := c.path(name)
	if err != nil {
		return err
	}

	// The dot keeps the temporary file out of the names an entry can have.
	tmp, err := os.CreateTemp(c.dir, ".write-*")
	if err != nil {
		return fmt.Errorf("write cache entry %s: %w", name, err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tmp.Close(), os.Remove(tmp.Name()))
		}
	}()

	if _, err = tmp.Write(data); err != nil {
		return fmt.Errorf("write cache entry %s: %w", name, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("write cache entry %s: %w", name, err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write cache entry %s: %w", name, err)
	}

	return nil
}

func (c *Cache) path(name string) (string, error) {
	if !cacheName.MatchString(name) {
		return "", fmt.Errorf("%w: cache entry name %q", core.ErrInvalid, name)
	}

	return filepath.Join(c.dir, name), nil
}
