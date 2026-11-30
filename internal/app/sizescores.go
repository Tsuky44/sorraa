package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The score kept with a file counts its size (ADR 0059).
const (
	// JobScoreSizes gives the files recorded before their score counted
	// their size what it is worth. It finds none once each is marked.
	JobScoreSizes = "library.score_sizes"
	// SizeScoringInterval is how long the job waits after each run.
	SizeScoringInterval = 24 * time.Hour
)

// SizeScoreStore is the port to the files whose score does not count their
// size yet.
type SizeScoreStore interface {
	// MediaFilesSizeNotScored returns a page of those files whose
	// identifier is above the given one, in identifier order; empty at the
	// end.
	MediaFilesSizeNotScored(ctx context.Context, afterID int64) ([]core.MediaFile, error)
	// ScoreMediaFileSize adds to the score of a file what its size is
	// worth, and records that the score counts it. It changes nothing for
	// a file whose score already does, or that is gone.
	ScoreMediaFileSize(ctx context.Context, fileID int64, points int) error
}

// SizeScores completes the scores kept before a score counted the size of
// its file: each is given what its size is worth by the profile of its
// version, once, and the rest of what it holds is left as it is.
type SizeScores struct {
	files    SizeScoreStore
	media    MediaReader
	profiles ProfileReader
	formats  FormatLister
	logger   *slog.Logger
}

// NewSizeScores wires the use case to its ports.
func NewSizeScores(files SizeScoreStore, media MediaReader, profiles ProfileReader, formats FormatLister, logger *slog.Logger) *SizeScores {
	return &SizeScores{files: files, media: media, profiles: profiles, formats: formats, logger: logger}
}

// SizeScoring tells what a pass over the scores did.
type SizeScoring struct {
	// Files counts the files whose score now counts their size.
	Files int
	// Changed counts those whose size is worth something.
	Changed int
}

// ScoreJob is the job of JobScoreSizes.
func (s *SizeScores) ScoreJob(ctx context.Context, _ string) error {
	scoring, err := s.ScoreSizes(ctx)
	if scoring.Files > 0 {
		s.logger.InfoContext(ctx, "format scores completed with the size of their files", "files", scoring.Files, "changed", scoring.Changed)
	}

	return err
}

// ScoreSizes gives every file whose score does not count its size what the
// size is worth.
func (s *SizeScores) ScoreSizes(ctx context.Context) (SizeScoring, error) {
	var scoring SizeScoring
	targets := map[int64]core.Target{}
	known, gone := map[int64]bool{}, map[int64]bool{}
	formats := &onceFormats{lister: s.formats}

	var after int64
	for {
		page, err := s.files.MediaFilesSizeNotScored(ctx, after)
		if err != nil {
			return scoring, fmt.Errorf("score sizes: %w", err)
		}
		if len(page) == 0 {
			return scoring, nil
		}
		for _, file := range page {
			after = file.ID
			if !known[file.MediaID] && !gone[file.MediaID] {
				found, err := versionTargets(ctx, s.media, s.profiles, formats, file.MediaID, targets)
				if err != nil {
					return scoring, fmt.Errorf("score sizes: %w", err)
				}
				known[file.MediaID], gone[file.MediaID] = found, !found
			}
			if gone[file.MediaID] {
				continue
			}
			points := sizePoints(targets[file.VersionID], file)
			if err := s.files.ScoreMediaFileSize(ctx, file.ID, points); err != nil {
				return scoring, fmt.Errorf("score sizes: %w", err)
			}
			scoring.Files++
			if points != 0 {
				scoring.Changed++
			}
		}
		if err := ctx.Err(); err != nil {
			return scoring, err
		}
	}
}

// sizePoints is what the size of a held file is worth by the profile of
// its version: the score of the file read as it is now, less the same
// without its size.
func sizePoints(target core.Target, file core.MediaFile) int {
	_, sized := readHeldName(target, file)
	file.Size = 0
	_, bare := readHeldName(target, file)

	return sized - bare
}
