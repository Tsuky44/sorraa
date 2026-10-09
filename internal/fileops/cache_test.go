package fileops_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

func newCache(t *testing.T) (*fileops.Cache, string) {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "cache", "posters")
	cache, err := fileops.NewCache(dir)
	if err != nil {
		t.Fatalf("NewCache() error = %v", err)
	}

	return cache, dir
}

func TestCacheReadsBackWhatWasWritten(t *testing.T) {
	t.Parallel()
	cache, dir := newCache(t)

	if err := cache.Write("poster603.jpg", []byte("first")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := cache.Write("poster603.jpg", []byte("second")); err != nil {
		t.Fatalf("Write() over an entry error = %v", err)
	}

	got, err := cache.Read("poster603.jpg")
	if err != nil || string(got) != "second" {
		t.Errorf("Read() = %q, %v; want the last write", got, err)
	}

	// A finished write leaves nothing but the entry behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "poster603.jpg" {
		t.Errorf("cache directory holds %v, want the entry only", entries)
	}
}

func TestCacheReadOfAMissingEntry(t *testing.T) {
	t.Parallel()
	cache, _ := newCache(t)

	if _, err := cache.Read("absent.jpg"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read() error = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestCacheRefusesNamesThatAreNotPlainFiles(t *testing.T) {
	t.Parallel()
	cache, dir := newCache(t)
	outside := filepath.Join(filepath.Dir(dir), "outside.jpg")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"", ".", "..", "../outside.jpg", `..\outside.jpg`, "a/b.jpg", ".hidden", "/etc/passwd", "C:outside.jpg"} {
		if _, err := cache.Read(name); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("Read(%q) error = %v, want %v", name, err, core.ErrInvalid)
		}
		if err := cache.Write(name, []byte("x")); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("Write(%q) error = %v, want %v", name, err, core.ErrInvalid)
		}
	}

	if got, _ := os.ReadFile(outside); string(got) != "secret" {
		t.Errorf("a file outside the cache was changed to %q", got)
	}
}
