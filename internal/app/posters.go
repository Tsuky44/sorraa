package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"

	"github.com/Tsuky44/sorraa/internal/core"
)

// PosterSource is the port to where poster images come from.
type PosterSource interface {
	// Poster returns the image the source keeps under file. It returns
	// core.ErrPosterNotFound for a file the source does not have.
	Poster(ctx context.Context, file string) ([]byte, error)
}

// FileCache is the port to a store of files that can be fetched again.
type FileCache interface {
	// Read returns an entry; its error wraps fs.ErrNotExist when absent.
	Read(name string) ([]byte, error)
	Write(name string, data []byte) error
}

// Poster is the image of a poster.
type Poster struct {
	Data        []byte
	ContentType string
}

// posterFile is the name of a poster at the metadata source: a plain file
// name with the extension of an image.
var posterFile = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}\.(jpg|jpeg|png|webp)$`)

var posterTypes = map[string]string{
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"png":  "image/png",
	"webp": "image/webp",
}

// Posters serves the posters of titles, keeping a copy of each (ADR 0012).
type Posters struct {
	source PosterSource
	cache  FileCache
	logger *slog.Logger
}

// NewPosters wires the poster use case to its ports.
func NewPosters(source PosterSource, cache FileCache, logger *slog.Logger) *Posters {
	return &Posters{source: source, cache: cache, logger: logger}
}

// Poster returns the poster the metadata source calls file: the copy kept
// from an earlier request, or the source's, which is then kept.
func (p *Posters) Poster(ctx context.Context, file string) (Poster, error) {
	match := posterFile.FindStringSubmatch(file)
	if match == nil {
		return Poster{}, fmt.Errorf("%w: poster name %q", core.ErrInvalid, file)
	}
	contentType := posterTypes[match[1]]

	data, err := p.cache.Read(file)
	if err == nil {
		return Poster{Data: data, ContentType: contentType}, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return Poster{}, fmt.Errorf("poster %s: %w", file, err)
	}

	data, err = p.source.Poster(ctx, file)
	if err != nil {
		return Poster{}, fmt.Errorf("poster %s: %w", file, err)
	}
	// A poster that cannot be kept is still a poster: it is served, and
	// fetched again next time.
	if err := p.cache.Write(file, data); err != nil {
		p.logger.WarnContext(ctx, "poster not cached", "poster", file, "error", err)
	}

	return Poster{Data: data, ContentType: contentType}, nil
}
