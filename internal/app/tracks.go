package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// TrackProber is the port to what reads the tracks of a media file. An
// error means the tracks are unknown, never that an import fails.
type TrackProber interface {
	// Probe reads the file at relative, from the folder root.
	Probe(ctx context.Context, root, relative string) (core.Tracks, error)
}

// TrackStore is the port to the files whose tracks are probed again.
type TrackStore interface {
	// MediaFilesAfter returns a page of the files whose identifier is
	// above the given one, in identifier order; empty at the end.
	MediaFilesAfter(ctx context.Context, afterID int64) ([]core.MediaFile, error)
	SaveMediaFileTracks(ctx context.Context, file core.MediaFile) error
}

// ErrNoTrackProber reports that no prober is set up.
var ErrNoTrackProber = errors.New("no track prober is set up")

// WithTrackProber makes the importer read the tracks of the files it
// places, so that what the library holds is judged on what the files say
// and not on the names of their releases (EF-11). The store is only
// needed to probe the files already in the library again.
func (i *Importer) WithTrackProber(prober TrackProber, store TrackStore) *Importer {
	i.prober, i.tracks = prober, store

	return i
}

// readTracks reads the tracks of a placed file. It reports false when they
// cannot be told, the caller then going by the name of the release.
func (i *Importer) readTracks(ctx context.Context, root, relative string) (core.Tracks, bool) {
	if i.prober == nil {
		return core.Tracks{}, false
	}
	tracks, err := i.prober.Probe(ctx, root, relative)
	if err != nil {
		i.logger.DebugContext(ctx, "tracks not read, the release name is used", "path", relative, "error", err)

		return core.Tracks{}, false
	}

	return tracks, tracks.Known()
}

// JobProbeLibrary probes the files of the library that were never probed
// (ADR 0046); ProbeInterval is how long it waits between two passes.
const (
	JobProbeLibrary = "library.probe"
	ProbeInterval   = 6 * time.Hour
)

// ProbeReport tells what ProbeLibrary did.
type ProbeReport struct {
	// Probed counts the files the probe read. Those whose tracks tell a
	// language take them; the others keep what their name says.
	Probed int
	// Unknown counts the files that could not be read; they stay as they
	// are and are tried again on the next pass.
	Unknown int
	// Skipped counts the files already probed.
	Skipped int
}

// ProbeLibrary reads the files the library holds that were never probed
// with the current MediaInfoVersion, without importing anything again: their
// streams, and their tracks where these tell a language. A file that cannot
// be read is left as it is. It stops at once, with core.ErrProbeUnavailable,
// when the probe cannot run at all.
func (i *Importer) ProbeLibrary(ctx context.Context) (ProbeReport, error) {
	var report ProbeReport
	if i.prober == nil || i.tracks == nil {
		return report, ErrNoTrackProber
	}

	roots := map[int64]core.RootFolder{}
	// A file that holds several episodes is read once.
	read := map[string]core.Tracks{}
	unread := map[string]bool{}

	var after int64
	for {
		page, err := i.tracks.MediaFilesAfter(ctx, after)
		if err != nil {
			return report, fmt.Errorf("probe library: %w", err)
		}
		if len(page) == 0 {
			return report, nil
		}
		for _, file := range page {
			after = file.ID
			if file.MediaInfo.Probed() {
				report.Skipped++

				continue
			}
			root, found := roots[file.RootFolderID]
			if !found {
				if root, err = i.store.RootFolder(ctx, file.RootFolderID); err != nil {
					if errors.Is(err, core.ErrRootFolderNotFound) {
						report.Unknown++

						continue
					}

					return report, fmt.Errorf("probe library: %w", err)
				}
				roots[file.RootFolderID] = root
			}
			key := fmt.Sprintf("%d/%s", file.RootFolderID, file.Path)
			tracks, done := read[key]
			if !done && !unread[key] {
				probed, err := i.prober.Probe(ctx, root.Path, file.Path)
				switch {
				case errors.Is(err, core.ErrProbeUnavailable):
					return report, fmt.Errorf("probe library: %w", err)
				case err != nil:
					i.logger.DebugContext(ctx, "file not probed", "path", file.Path, "error", err)
					unread[key] = true
				default:
					tracks, read[key] = probed, probed
				}
			}
			if unread[key] {
				report.Unknown++

				continue
			}
			file.MediaInfo = tracks.Media
			if tracks.Known() {
				file.Languages, file.SubtitleLanguages, file.TracksProbed = tracks.Audio, tracks.Subtitles, true
			}
			if err := i.tracks.SaveMediaFileTracks(ctx, file); err != nil {
				if errors.Is(err, core.ErrMediaNotFound) {
					continue
				}

				return report, fmt.Errorf("probe library: %w", err)
			}
			report.Probed++
		}
		if err := ctx.Err(); err != nil {
			return report, err
		}
	}
}

// ProbeJob runs ProbeLibrary as a task of the queue. Without a probe there
// is nothing to do: the pass says so and waits for the next one.
func (i *Importer) ProbeJob(ctx context.Context, _ string) error {
	report, err := i.ProbeLibrary(ctx)
	if errors.Is(err, ErrNoTrackProber) || errors.Is(err, core.ErrProbeUnavailable) {
		i.logger.InfoContext(ctx, "files not probed: the probe cannot run", "error", err)

		return nil
	}
	if report.Probed > 0 || report.Unknown > 0 {
		i.logger.InfoContext(ctx, "library probed", "probed", report.Probed, "unknown", report.Unknown, "skipped", report.Skipped)
	}

	return err
}
