package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The reading of the names of the files the library holds (ADR 0047).
const (
	// JobReadNames reads the names of the files again: all of them on the
	// first run after a better reading of names, then only those that
	// state no language.
	JobReadNames = "library.read_names"
	// NameReadingInterval is how long the job waits after each run.
	NameReadingInterval = 24 * time.Hour
	// NameReadingRevision is how names are read today. Raise it with a
	// change of internal/parser that reads more in the names of files: the
	// next start reads every file again.
	NameReadingRevision = 1

	settingNameReading = "library.name_reading_revision"
)

// NameReadingStore is the port to the files whose names are read again.
type NameReadingStore interface {
	// MediaFilesAfter returns a page of the files whose identifier is
	// above the given one, in identifier order; empty at the end.
	MediaFilesAfter(ctx context.Context, afterID int64) ([]core.MediaFile, error)
	// SaveMediaFileReading records the languages and the format score of
	// a file whose tracks were never probed. It returns
	// core.ErrMediaNotFound when the file is gone or was probed meanwhile.
	SaveMediaFileReading(ctx context.Context, file core.MediaFile) error
}

// NameReader reads again the names of the files the library holds whose
// tracks were never probed, without importing anything again: what a name
// says that was not read when the file came in (the languages of
// [FR+EN]) is added to the file, and its format score worked out again
// against the profile of its version.
type NameReader struct {
	files    NameReadingStore
	settings SettingStore
	media    MediaReader
	profiles ProfileReader
	formats  FormatLister
	logger   *slog.Logger
}

// NewNameReader wires the reading of names to its ports.
func NewNameReader(
	files NameReadingStore, settings SettingStore, media MediaReader, profiles ProfileReader, formats FormatLister, logger *slog.Logger,
) *NameReader {
	return &NameReader{files: files, settings: settings, media: media, profiles: profiles, formats: formats, logger: logger}
}

// NameReading tells what a reading of the names did.
type NameReading struct {
	// Read counts the files whose name was read again.
	Read int
	// Changed counts those whose languages or format score changed.
	Changed int
	// Probed counts the files left as they are because their tracks were
	// read in the file itself, which says more than its name.
	Probed int
}

// ReadNames reads again the name of every file whose tracks were never
// probed.
func (r *NameReader) ReadNames(ctx context.Context) (NameReading, error) {
	return r.read(ctx, false)
}

// ReadJob is the job of JobReadNames. The first run after an upgrade that
// reads names better reads every file again and records it; the others
// only read the files that state no language, and change nothing when
// every file states one.
func (r *NameReader) ReadJob(ctx context.Context, _ string) error {
	applied := 0
	value, found, err := r.settings.Setting(ctx, settingNameReading)
	if err != nil {
		return fmt.Errorf("read names: %w", err)
	}
	if found {
		if applied, err = strconv.Atoi(value); err != nil {
			applied = 0
		}
	}
	every := applied < NameReadingRevision

	reading, err := r.read(ctx, !every)
	if err != nil {
		return err
	}
	if every {
		if err := r.settings.SetSetting(ctx, settingNameReading, strconv.Itoa(NameReadingRevision)); err != nil {
			return fmt.Errorf("read names: %w", err)
		}
	}
	if every || reading.Changed > 0 {
		r.logger.InfoContext(ctx, "names of the library read again", "all", every, "read", reading.Read, "changed", reading.Changed, "probed", reading.Probed)
	}

	return nil
}

// read reads the names of the files again; silentOnly keeps to the files
// that state no language.
func (r *NameReader) read(ctx context.Context, silentOnly bool) (NameReading, error) {
	var reading NameReading
	targets := map[int64]core.Target{}
	gone := map[int64]bool{}
	formats := &onceFormats{lister: r.formats}

	var after int64
	for {
		page, err := r.files.MediaFilesAfter(ctx, after)
		if err != nil {
			return reading, fmt.Errorf("read names: %w", err)
		}
		if len(page) == 0 {
			return reading, nil
		}
		for _, file := range page {
			after = file.ID
			switch {
			case file.TracksProbed:
				reading.Probed++

				continue
			case silentOnly && len(file.Languages) > 0, gone[file.MediaID]:
				continue
			}
			target, found := targets[file.VersionID]
			if !found {
				if found, err = versionTargets(ctx, r.media, r.profiles, formats, file.MediaID, targets); err != nil {
					return reading, fmt.Errorf("read names: %w", err)
				}
				if !found {
					gone[file.MediaID] = true

					continue
				}
				target = targets[file.VersionID]
			}

			reading.Read++
			languages, score := readHeldName(target, file)
			if core.SameLanguages(languages, file.Languages) && score == file.FormatScore {
				continue
			}
			file.Languages, file.FormatScore = languages, score
			if err := r.files.SaveMediaFileReading(ctx, file); err != nil {
				if errors.Is(err, core.ErrMediaNotFound) {
					continue
				}

				return reading, fmt.Errorf("read names: %w", err)
			}
			reading.Changed++
		}
		if err := ctx.Err(); err != nil {
			return reading, err
		}
	}
}

// versionTargets records what the files of each version of a media are
// scored against. It reports false for a media that is gone.
func versionTargets(
	ctx context.Context, library MediaReader, profiles ProfileReader, formats FormatLister, mediaID int64, targets map[int64]core.Target,
) (bool, error) {
	media, err := library.Media(ctx, mediaID)
	if errors.Is(err, core.ErrMediaNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, version := range media.Versions {
		target, err := scoreTarget(ctx, profiles, formats, version, media)
		if err != nil {
			return false, err
		}
		targets[version.ID] = target
	}

	return true, nil
}

// readHeldName reads the name of a held file as an import reads it today:
// what the file's own name says, and what it is silent about from the name
// of its release, or of its first folder for a file that came from no
// release. The languages read are added to those the file holds, never put
// in their place: a MULTi the indexer of the release spelled out (ADR 0032)
// is kept. The quality stays the one recorded, and the size is that of the
// file (ADR 0059).
func readHeldName(target core.Target, file core.MediaFile) ([]string, int) {
	base := path.Base(file.Path)
	info := ReadReleaseName(strings.TrimSuffix(base, path.Ext(base)))
	named := file.ReleaseName
	if named == "" {
		if folder, _, nested := strings.Cut(file.Path, "/"); nested {
			named = folder
		}
	}
	if named != "" {
		other := ReadReleaseName(named)
		if len(info.Languages) == 0 {
			info.Languages = other.Languages
		}
		if info.VideoCodec == "" {
			info.VideoCodec = other.VideoCodec
		}
		if info.AudioCodec == "" {
			info.AudioCodec, info.AudioChannels = other.AudioCodec, other.AudioChannels
		}
		if len(info.HDR) == 0 {
			info.HDR = other.HDR
		}
		if info.Group == "" {
			info.Group = other.Group
		}
		if info.Edition == "" {
			info.Edition = other.Edition
		}
		if file.ReleaseName != "" {
			info.Name = file.ReleaseName
		}
	}
	if file.Quality != core.QualityUnknown {
		info.Source, info.Resolution, info.Remux = file.Quality.SourceAndResolution()
	}
	info.Revision = max(file.Revision, 1)
	info.Size = file.Size
	info.Languages = slices.Compact(slices.Sorted(slices.Values(slices.Concat(file.Languages, info.Languages))))
	info.SubtitleLanguages = file.SubtitleLanguages

	return info.Languages, core.Decide(target, info).FormatScore
}

// onceFormats reads the custom formats once for a whole reading.
type onceFormats struct {
	lister  FormatLister
	formats []core.CustomFormat
	read    bool
}

func (o *onceFormats) CustomFormats(ctx context.Context) ([]core.CustomFormat, error) {
	if !o.read {
		formats, err := o.lister.CustomFormats(ctx)
		if err != nil {
			return nil, err
		}
		o.formats, o.read = formats, true
	}

	return o.formats, nil
}
