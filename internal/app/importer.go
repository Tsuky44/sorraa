package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// JobImportGrab brings into the library what the grab whose identifier is
// the key downloaded (EF-30).
const JobImportGrab = "grab.import"

// The settings of the import, as they are stored.
const (
	settingImportMode   = "import.mode"
	settingMovieFolder  = "naming.movie_folder"
	settingMovieFile    = "naming.movie_file"
	settingSeriesFolder = "naming.series_folder"
	settingSeasonFolder = "naming.season_folder"
	settingSpecials     = "naming.specials_folder"
	settingEpisodeFile  = "naming.episode_file"
	// The torrents the "move" mode leaves alone until they have seeded.
	settingSeedRatio = "import.seed_min_ratio"
	settingSeedHours = "import.seed_min_hours"
)

// Bounds of the seed rules, to refuse a value nothing could mean.
const (
	maxSeedRatio = 1000
	maxSeedHours = 24 * 365
	maxFreeGB    = 1 << 20
)

// LibraryFiles is the port to the files themselves: the only way into the
// library (invariant 7).
type LibraryFiles interface {
	// List returns an error wrapping fs.ErrNotExist when nothing is at
	// path.
	List(path string) ([]core.DownloadedFile, error)
	Place(ctx context.Context, mode core.ImportMode, source, root, relative string) (core.FileOperationKind, error)
	Trash(ctx context.Context, root, relative string) (string, error)
	// OpenShare, ListRemote and PlaceFromRemote reach a download kept on a
	// remote share (ADR 0019); the connection is closed by the caller.
	OpenShare(ctx context.Context, id int64) (core.RemoteFS, error)
	ListRemote(ctx context.Context, remote core.RemoteFS, shareID int64, folder string) ([]core.DownloadedFile, error)
	PlaceFromRemote(
		ctx context.Context, remote core.RemoteFS, mode core.ImportMode, source string, size int64, root, relative string,
	) (core.FileOperationKind, error)
	// Restore brings back from the trash a file that was trashed.
	Restore(ctx context.Context, root, trashed, relative string) error
}

// ImportStore is the port to what an import reads and writes.
type ImportStore interface {
	Grab(ctx context.Context, id int64) (core.Grab, error)
	UpdateGrabState(ctx context.Context, grab core.Grab) error
	// SaveImportProgress records how far the import of a grab has come, for
	// whoever looks at the media meanwhile.
	SaveImportProgress(ctx context.Context, grabID int64, progress core.ImportProgress) error
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	PathMappings(ctx context.Context) ([]core.PathMapping, error)
	SaveMediaFile(ctx context.Context, file core.MediaFile) (core.MediaFile, error)
	// MediaFilesAt counts the units whose file is at a path of a root
	// folder.
	MediaFilesAt(ctx context.Context, rootFolderID int64, path string) (int, error)
	// PauseUpgrade makes a unit rest after an upgrade went wrong.
	PauseUpgrade(ctx context.Context, pause core.UpgradePause) error
	// RecordEvent adds an event to the history of its media (EF-41).
	RecordEvent(ctx context.Context, event core.Event) error
}

// SettingStore is the port to the settings there is one value of.
type SettingStore interface {
	Setting(ctx context.Context, key string) (value string, found bool, err error)
	SetSetting(ctx context.Context, key, value string) error
}

// ImportSettings is how downloads are brought into the library and what
// their files are called there.
type ImportSettings struct {
	Mode   core.ImportMode
	Naming core.NamingTemplates
	// Seed says how far a torrent has to seed before "move" may take its
	// files; until then they are linked or copied and the torrent keeps
	// them.
	Seed core.SeedRules
	// MinFreeGB is the room, in GiB, kept free on the volumes sorraa
	// writes to; 0 keeps none.
	MinFreeGB int
}

// NamingExamples shows what templates give on a film and on episodes.
type NamingExamples struct {
	Movie        string
	Episode      string
	MultiEpisode string
	Special      string
}

// ImportedFile is one file an import brought into the library.
type ImportedFile struct {
	// Path is where the file is now, from its root folder.
	Path string
	// RootPath is that root folder, as the service sees it.
	RootPath string
	// Kind is how it was brought in.
	Kind core.FileOperationKind
	// Units are the film or the episodes it holds.
	Units []core.Unit
	// Replaced is where the file it replaced went, in the trash of the
	// root folder; empty when it replaced nothing.
	Replaced string
	// Quality is the quality of the file.
	Quality core.Quality
	// Upgraded tells a file that replaced what the version held; Marginal,
	// one that replaced files of the very same quality: the upgrade gained
	// next to nothing.
	Upgraded bool
	Marginal bool
	// File is what the file is, as the version now holds it; Previous, the
	// file it held for the same unit before, or nil; Gains, what File
	// brings over Previous (ADR 0039).
	File     core.HeldFile
	Previous *core.HeldFile
	Gains    []core.UpgradeGain
}

// ImportResult is the outcome of an import.
type ImportResult struct {
	Grab     core.Grab
	Imported []ImportedFile
	Skipped  []core.SkippedFile
	// Seeding tells that the mode "move" was held back, a torrent having
	// to seed on: the files were linked or copied and the download left
	// whole.
	Seeding bool
}

// Importer is the use cases around bringing completed downloads into the
// library (EF-30, ADR 0016).
type Importer struct {
	store    ImportStore
	settings SettingStore
	media    MediaReader
	profiles ProfileReader
	formats  FormatLister
	files    LibraryFiles
	prober   TrackProber
	tracks   TrackStore
	now      func() time.Time
	logger   *slog.Logger
	space    *SpaceGuard
	seed     SeedSource
	indexers IndexerReader
}

// NewImporter wires the import use cases to their ports.
func NewImporter(
	store ImportStore, settings SettingStore, media MediaReader, profiles ProfileReader, formats FormatLister, files LibraryFiles,
	now func() time.Time, logger *slog.Logger,
) *Importer {
	return &Importer{store: store, settings: settings, media: media, profiles: profiles, formats: formats, files: files, now: now, logger: logger}
}

// IndexerReader is the port to one indexer.
type IndexerReader interface {
	// Indexer returns core.ErrIndexerNotFound for an unknown indexer.
	Indexer(ctx context.Context, id int64) (core.Indexer, error)
}

// WithIndexers makes the import of a grab read its release as its indexer
// does: what MULTi holds there is kept for a file whose tracks cannot be
// probed (ADR 0032).
func (i *Importer) WithIndexers(indexers IndexerReader) *Importer {
	i.indexers = indexers

	return i
}

// releaseOf reads the release of a grab as its indexer does. An indexer
// gone, or one that cannot be read, adds nothing to the name.
func (i *Importer) releaseOf(ctx context.Context, grab core.Grab) core.ReleaseInfo {
	release := ReadReleaseName(grab.ReleaseName)
	if i.indexers == nil || grab.IndexerID == 0 {
		return release
	}
	indexer, err := i.indexers.Indexer(ctx, grab.IndexerID)
	if err != nil {
		if !errors.Is(err, core.ErrIndexerNotFound) {
			i.logger.WarnContext(ctx, "indexer of a grab not read, its MULTi is taken to guarantee nothing", "grab_id", grab.ID, "error", err)
		}

		return release
	}

	return release.FromIndexer(indexer)
}

// WithGuards makes imports refuse what a volume has no room for, and keep
// a torrent whole until it has seeded as the settings ask.
func (i *Importer) WithGuards(space *SpaceGuard, seed SeedSource) *Importer {
	i.space, i.seed = space, seed

	return i
}

// Settings returns the settings of the import: what was chosen or, for
// what never was, the defaults.
func (i *Importer) Settings(ctx context.Context) (ImportSettings, error) {
	naming, err := readNamingTemplates(ctx, i.settings)
	if err != nil {
		return ImportSettings{}, fmt.Errorf("import settings: %w", err)
	}
	settings := ImportSettings{Mode: core.ImportHardlink, Naming: naming}
	mode, found, err := i.settings.Setting(ctx, settingImportMode)
	if err != nil {
		return ImportSettings{}, fmt.Errorf("import settings: %w", err)
	}
	if found && core.ImportMode(mode).Valid() {
		settings.Mode = core.ImportMode(mode)
	}
	if err := i.readNumbers(ctx, &settings); err != nil {
		return ImportSettings{}, fmt.Errorf("import settings: %w", err)
	}

	return settings, nil
}

type namingReader interface {
	Setting(ctx context.Context, key string) (string, bool, error)
}

func readNamingTemplates(ctx context.Context, reader namingReader) (core.NamingTemplates, error) {
	defaults := core.DefaultNaming()
	naming := defaults
	read := []struct {
		key  string
		into *string
	}{
		{settingMovieFolder, &naming.MovieFolder},
		{settingMovieFile, &naming.MovieFile},
		{settingSeriesFolder, &naming.SeriesFolder},
		{settingSeasonFolder, &naming.SeasonFolder},
		{settingSpecials, &naming.SpecialsFolder},
		{settingEpisodeFile, &naming.EpisodeFile},
	}
	for _, setting := range read {
		value, found, err := reader.Setting(ctx, setting.key)
		if err != nil {
			return core.NamingTemplates{}, err
		}
		if found {
			*setting.into = value
		}
	}
	// Templates stored by a version that accepted more than this one does
	// are not used to name files.
	if naming.Validate() != nil {
		return defaults, nil //nolint:nilerr // stored templates that no longer validate fall back to defaults
	}

	return naming, nil
}

// SetSettings changes the settings of the import. Files already in the
// library keep their name.
func (i *Importer) SetSettings(ctx context.Context, settings ImportSettings) (ImportSettings, error) {
	if !settings.Mode.Valid() {
		return ImportSettings{}, fmt.Errorf("%w: unknown import mode %q", core.ErrInvalid, settings.Mode)
	}
	settings.Naming = trimmed(settings.Naming)
	if err := settings.Naming.Validate(); err != nil {
		return ImportSettings{}, fmt.Errorf("import settings: %w", err)
	}
	hours := settings.Seed.MinTime.Hours()
	if settings.Seed.MinRatio < 0 || settings.Seed.MinRatio > maxSeedRatio || hours < 0 || hours > maxSeedHours ||
		settings.MinFreeGB < 0 || settings.MinFreeGB > maxFreeGB {
		return ImportSettings{}, fmt.Errorf("%w: seed ratio 0 to %d, seed time 0 to %d hours, free room 0 to %d GiB",
			core.ErrInvalid, maxSeedRatio, maxSeedHours, maxFreeGB)
	}
	// Whole hours are what is kept.
	settings.Seed.MinTime = time.Duration(int(hours)) * time.Hour

	values := map[string]string{
		settingImportMode:   string(settings.Mode),
		settingMovieFolder:  settings.Naming.MovieFolder,
		settingMovieFile:    settings.Naming.MovieFile,
		settingSeriesFolder: settings.Naming.SeriesFolder,
		settingSeasonFolder: settings.Naming.SeasonFolder,
		settingSpecials:     settings.Naming.SpecialsFolder,
		settingEpisodeFile:  settings.Naming.EpisodeFile,
		settingSeedRatio:    strconv.FormatFloat(settings.Seed.MinRatio, 'f', -1, 64),
		settingSeedHours:    strconv.Itoa(int(settings.Seed.MinTime.Hours())),
		settingMinFreeGB:    strconv.Itoa(settings.MinFreeGB),
	}
	for key, value := range values {
		if err := i.settings.SetSetting(ctx, key, value); err != nil {
			return ImportSettings{}, fmt.Errorf("import settings: %w", err)
		}
	}

	return settings, nil
}

// readNumbers reads the seed rules and the room kept free; a value this
// version cannot read asks for nothing.
func (i *Importer) readNumbers(ctx context.Context, settings *ImportSettings) error {
	if value, found, err := i.settings.Setting(ctx, settingSeedRatio); err != nil {
		return err
	} else if ratio, parseErr := strconv.ParseFloat(value, 64); found && parseErr == nil && ratio >= 0 && ratio <= maxSeedRatio {
		settings.Seed.MinRatio = ratio
	}
	if value, found, err := i.settings.Setting(ctx, settingSeedHours); err != nil {
		return err
	} else if hours, parseErr := strconv.Atoi(value); found && parseErr == nil && hours >= 0 && hours <= maxSeedHours {
		settings.Seed.MinTime = time.Duration(hours) * time.Hour
	}
	if value, found, err := i.settings.Setting(ctx, settingMinFreeGB); err != nil {
		return err
	} else if gib, parseErr := strconv.Atoi(value); found && parseErr == nil && gib >= 0 && gib <= maxFreeGB {
		settings.MinFreeGB = gib
	}

	return nil
}

func trimmed(naming core.NamingTemplates) core.NamingTemplates {
	return core.NamingTemplates{
		MovieFolder:    strings.TrimSpace(naming.MovieFolder),
		MovieFile:      strings.TrimSpace(naming.MovieFile),
		SeriesFolder:   strings.TrimSpace(naming.SeriesFolder),
		SeasonFolder:   strings.TrimSpace(naming.SeasonFolder),
		SpecialsFolder: strings.TrimSpace(naming.SpecialsFolder),
		EpisodeFile:    strings.TrimSpace(naming.EpisodeFile),
	}
}

// PreviewNaming shows what templates give on a film and on episodes
// (EF-31). It returns an error wrapping core.ErrInvalid for templates that
// cannot be used.
func PreviewNaming(naming core.NamingTemplates) (NamingExamples, error) {
	naming = trimmed(naming)
	if err := naming.Validate(); err != nil {
		return NamingExamples{}, err
	}

	film := core.Media{Kind: core.MediaKindMovie, Title: "The Matrix", OriginalTitle: "The Matrix", Year: 1999, TMDBID: 603}
	series := core.Media{Kind: core.MediaKindSeries, Title: "Breaking Bad", OriginalTitle: "Breaking Bad", Year: 2008, TMDBID: 1396}
	episode := func(season, number int, title string, aired time.Time) core.Unit {
		return core.Unit{Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number, Title: title, ReleaseDate: aired}
	}
	phoenix := episode(2, 12, "Phoenix", time.Date(2009, time.May, 24, 0, 0, 0, 0, time.UTC))
	abq := episode(2, 13, "ABQ", time.Date(2009, time.May, 31, 0, 0, 0, 0, time.UTC))
	special := episode(0, 1, "Good Cop / Bad Cop", time.Date(2009, time.February, 17, 0, 0, 0, 0, time.UTC))
	filmFacts := factsOf(ReadReleaseName("The.Matrix.1999.REMASTERED.1080p.BluRay.DTS-HD.5.1.x264-GROUP"), ".mkv")
	episodeFacts := factsOf(ReadReleaseName("Breaking.Bad.S02E12.MULTI.1080p.WEB-DL.DDP5.1.H264-GROUP"), ".mkv")

	return NamingExamples{
		Movie:        naming.MoviePath(film, filmFacts),
		Episode:      naming.EpisodePath(series, []core.Unit{phoenix}, episodeFacts),
		MultiEpisode: naming.EpisodePath(series, []core.Unit{phoenix, abq}, episodeFacts),
		Special:      naming.EpisodePath(series, []core.Unit{special}, episodeFacts),
	}, nil
}

// factsOf returns what a release name says that takes part in the name of
// a file.
func factsOf(info core.ReleaseInfo, extension string) core.FileFacts {
	return core.FileFacts{
		Quality: info.Quality(), Group: info.Group, Edition: info.Edition,
		Source: info.Source, Resolution: info.Resolution, VideoCodec: info.VideoCodec, AudioCodec: info.AudioCodec,
		AudioChannels: info.AudioChannels, HDR: info.HDR, Languages: info.Languages,
		ReleaseName: info.Name, Extension: extension,
	}
}

// ImportJob is the handler of JobImportGrab. An import that fails for a
// reason its user has to act on (a missing path mapping, no root folder)
// is recorded on the grab, not tried again by itself.
func (i *Importer) ImportJob(ctx context.Context, key string) error {
	grabID, ok := mediaIDOf(key)
	if !ok {
		i.logger.WarnContext(ctx, "import job without a grab", "job_key", key)

		return nil
	}

	_, err := i.Import(ctx, grabID)
	if errors.Is(err, core.ErrGrabNotFound) || errors.Is(err, core.ErrGrabNotImportable) {
		// Gone, or dealt with meanwhile.
		return nil
	}

	return err
}

// Import brings into the library what a grab downloaded: each video of the
// download that is a film or an episode of the media is placed under its
// name, in the root folder of the version, in place of the file the
// version held, which goes to the trash.
//
// A download that cannot be imported leaves the grab import_failed with
// the reason: that is an outcome, returned without error. It returns
// core.ErrGrabNotImportable for a grab whose download is not complete or
// was imported already.
func (i *Importer) Import(ctx context.Context, grabID int64) (ImportResult, error) {
	grab, err := i.store.Grab(ctx, grabID)
	if err != nil {
		return ImportResult{}, fmt.Errorf("import grab %d: %w", grabID, err)
	}
	if !grab.Status.Importable() {
		return ImportResult{}, fmt.Errorf("import grab %d: %w: it is %s", grabID, core.ErrGrabNotImportable, grab.Status)
	}

	result, reason, err := i.run(ctx, grab)
	if err != nil {
		if ctx.Err() != nil {
			return ImportResult{}, ctx.Err()
		}
		// Unexpected: said on the grab, and returned for the job to be
		// tried again.
		reason = "the import failed: " + err.Error()
	}

	grab.UpdatedAt = i.now()
	if reason != "" {
		grab.Status, grab.Message = core.GrabImportFailed, reason
		i.logger.WarnContext(ctx, "import failed", "grab_id", grab.ID, "release", grab.ReleaseName, "reason", reason)
		i.record(ctx, grab.Event(core.EventImportFailed, reason, grab.UpdatedAt))
		i.pauseFailedUpgrade(ctx, grab)
	} else {
		grab.Status, grab.Message = core.GrabImported, ""
		i.logger.InfoContext(ctx, "download imported", "grab_id", grab.ID, "release", grab.ReleaseName, "files", len(result.Imported))
	}
	for _, imported := range result.Imported {
		kind := core.EventImported
		if imported.Replaced != "" {
			kind = core.EventUpgraded
		}
		event := grab.Event(kind, imported.Path, grab.UpdatedAt)
		event.Quality = imported.Quality
		event.Replacement = &core.Replacement{File: imported.File, Replaced: imported.Previous, Gains: imported.Gains}
		if len(imported.Units) > 0 {
			event.UnitID = imported.Units[0].ID
		}
		i.record(ctx, event)
	}
	i.pauseMarginalUpgrade(ctx, grab, result)
	if updateErr := i.store.UpdateGrabState(context.WithoutCancel(ctx), grab); updateErr != nil {
		return ImportResult{}, errors.Join(err, fmt.Errorf("import grab %d: %w", grabID, updateErr))
	}
	result.Grab = grab
	if err != nil {
		return result, fmt.Errorf("import grab %d: %w", grabID, err)
	}

	return result, nil
}

// record adds an event to the history; failing to write it never undoes
// what happened.
func (i *Importer) record(ctx context.Context, event core.Event) {
	if err := i.store.RecordEvent(context.WithoutCancel(ctx), event); err != nil {
		i.logger.WarnContext(ctx, "event not recorded", "media_id", event.MediaID, "kind", string(event.Kind), "error", err)
	}
}

// run does the import. reason is why it could not be done, for what its
// user can act on; err is for what went wrong unexpectedly.
func (i *Importer) run(ctx context.Context, grab core.Grab) (result ImportResult, reason string, err error) {
	media, err := i.media.Media(ctx, grab.MediaID)
	if errors.Is(err, core.ErrMediaNotFound) {
		return result, "the media is no longer in the library", nil
	}
	if err != nil {
		return result, "", err
	}
	version, found := versionByID(media, grab.VersionID)
	if !found {
		return result, "the version the release was taken for no longer exists", nil
	}
	if version.RootFolderID == 0 {
		return result, "the version has no root folder: give the media one, then import again", nil
	}
	root, err := i.store.RootFolder(ctx, version.RootFolderID)
	if errors.Is(err, core.ErrRootFolderNotFound) {
		return result, "the root folder of the version no longer exists", nil
	}
	if err != nil {
		return result, "", err
	}

	mappings, err := i.store.PathMappings(ctx)
	if err != nil {
		return result, "", err
	}
	if grab.DownloadPath == "" {
		return result, "the download client did not say where the download is", nil
	}
	local, shareID := core.ResolvePath(mappings, grab.DownloadClientID, grab.DownloadPath)
	var remote core.RemoteFS
	if shareID != 0 {
		remote, err = i.files.OpenShare(ctx, shareID)
		if core.RemoteShareFailureOf(err) != "" {
			return result, fmt.Sprintf("the remote share of the download cannot be opened: %v", err), nil
		}
		if err != nil {
			return result, "", err
		}
		defer func() { _ = remote.Close() }()
	}
	downloaded, err := i.list(ctx, remote, shareID, local)
	if errors.Is(err, fs.ErrNotExist) {
		return result, fmt.Sprintf("nothing at %q, where the download client says the download is (%q): add a path mapping if sorraa sees that folder under another name",
			local, grab.DownloadPath), nil
	}
	if err != nil {
		return result, "", err
	}

	release := i.releaseOf(ctx, grab)
	matches, skipped := core.MatchFiles(media, grab.UnitID, release, candidateFiles(downloaded))
	result.Skipped = skipped
	if len(matches) == 0 {
		return result, "no video of the download is a film or an episode of this media", nil
	}

	settings, err := i.Settings(ctx)
	if err != nil {
		return result, "", err
	}
	target, err := i.target(ctx, version, media)
	if err != nil {
		return result, "", err
	}
	settings.Mode, result.Seeding = i.modeFor(ctx, grab, settings)
	if i.space != nil {
		if err := i.space.check(ctx, root.Path, i.space.needed(settings.Mode, root, matches)); err != nil {
			return result, fmt.Sprintf("not enough room in %q, free some space then import again: %v", root.Path, err), nil
		}
	}

	progress := core.ImportProgress{Files: len(matches)}
	for _, match := range matches {
		progress.Bytes += match.File.Size
	}
	for _, match := range matches {
		progress.Current = path.Base(match.File.Path)
		i.saveProgress(ctx, grab.ID, progress)
		imported, err := i.place(ctx, remote, grab, media, version, root, settings, target, release, match)
		if err != nil {
			progress.Current = ""
			i.saveProgress(ctx, grab.ID, progress)
		}
		if errors.Is(err, errNotVerified) {
			return result, err.Error(), nil
		}
		if err != nil {
			return result, "", err
		}
		result.Imported = append(result.Imported, imported)
		progress.FilesDone++
		progress.BytesDone += match.File.Size
	}
	progress.Current = ""
	i.saveProgress(ctx, grab.ID, progress)

	return result, "", nil
}

// saveProgress records how far the import has come; failing to write it
// never undoes the import.
func (i *Importer) saveProgress(ctx context.Context, grabID int64, progress core.ImportProgress) {
	if err := i.store.SaveImportProgress(context.WithoutCancel(ctx), grabID, progress); err != nil {
		i.logger.WarnContext(ctx, "import progress not recorded", "grab_id", grabID, "error", err)
	}
}

// modeFor returns how the files of a grab are brought in: the mode
// of the settings, except that "move" gives way to a link (a copy across
// volumes) while the torrent has not seeded as asked, or while that cannot
// be known: taking the files from a torrent would end its seeding.
func (i *Importer) modeFor(ctx context.Context, grab core.Grab, settings ImportSettings) (core.ImportMode, bool) {
	if settings.Mode != core.ImportMove || grab.Protocol != core.DownloadTorrent || !settings.Seed.Enabled() || i.seed == nil {
		return settings.Mode, false
	}
	state, known, err := i.seed.SeedState(ctx, grab)
	switch {
	case err != nil:
		i.logger.WarnContext(ctx, "seeding state unknown, the download is left whole", "grab_id", grab.ID, "error", err)
	case !known:
		// The client no longer has the torrent: nothing is seeding.
		return settings.Mode, false
	case settings.Seed.Met(state):
		return settings.Mode, false
	}
	i.logger.InfoContext(ctx, "torrent still seeding, the download is left whole", "grab_id", grab.ID, "ratio", state.Ratio, "seeded", state.Time.String())

	return core.ImportHardlink, true
}

// target returns what the format score of an imported file is worked out
// against: the profile of the version and the custom formats.
func (i *Importer) target(ctx context.Context, version core.Version, media core.Media) (core.Target, error) {
	return scoreTarget(ctx, i.profiles, i.formats, version, media)
}

// scoreTarget returns what the format score of a file of a version is
// worked out against: the profile of the version and the custom formats.
func scoreTarget(ctx context.Context, profiles ProfileReader, lister FormatLister, version core.Version, media core.Media) (core.Target, error) {
	target := core.Target{OriginalLanguage: media.OriginalLanguage}
	if version.EffectiveQualityProfileID == 0 {
		return target, nil
	}

	profile, err := profiles.QualityProfile(ctx, version.EffectiveQualityProfileID)
	if errors.Is(err, core.ErrQualityProfileNotFound) {
		return target, nil
	}
	if err != nil {
		return core.Target{}, err
	}
	formats, err := lister.CustomFormats(ctx)
	if err != nil {
		return core.Target{}, err
	}
	target.Profile, target.Formats = profile, formats

	return target, nil
}

// place brings one matched file into the library and records what the
// version now holds.
func (i *Importer) place(
	ctx context.Context, remote core.RemoteFS, grab core.Grab, media core.Media, version core.Version, root core.RootFolder,
	settings ImportSettings, target core.Target, release core.ReleaseInfo, match core.FileMatch,
) (ImportedFile, error) {
	// What the file says of itself counts; what it is silent about is
	// what its release says.
	info := match.File.Info
	if info.Quality() == core.QualityUnknown {
		info.Source, info.Resolution, info.Remux, info.Light = release.Source, release.Resolution, release.Remux, release.Light
	}
	if info.VideoCodec == "" {
		info.VideoCodec = release.VideoCodec
	}
	if info.AudioCodec == "" {
		info.AudioCodec, info.AudioChannels = release.AudioCodec, release.AudioChannels
	}
	if len(info.HDR) == 0 {
		info.HDR = release.HDR
	}
	switch {
	case len(info.Languages) == 0:
		info.Languages = release.Languages
	case slices.Contains(info.Languages, core.LanguageMulti) && slices.Contains(release.Languages, core.LanguageMulti):
		// The MULTi of the file holds what the MULTi of its release held
		// at its indexer.
		info.Languages = slices.Compact(slices.Sorted(slices.Values(slices.Concat(info.Languages, release.Languages))))
	}
	if len(info.SubtitleLanguages) == 0 {
		info.SubtitleLanguages = release.SubtitleLanguages
	}
	if info.Group == "" {
		info.Group = release.Group
	}
	if info.Edition == "" {
		info.Edition = release.Edition
	}
	info.Revision = max(info.Revision, release.Revision, 1)
	info.Name = grab.ReleaseName

	facts := factsOf(info, path.Ext(match.File.Path))
	facts.Formats = core.FilenameFormats(target.Formats, info)
	destination := settings.Naming.MoviePath(media, facts)
	if media.Kind == core.MediaKindSeries {
		destination = settings.Naming.EpisodePath(media, match.Units, facts)
	}
	destination = inFolderOf(media, root.ID, destination)
	imported := ImportedFile{Path: destination, RootPath: root.Path, Units: match.Units, Quality: info.Quality()}

	// The files this one replaces, by where they are.
	var replaced []string
	for _, unit := range match.Units {
		if held, found := media.FileOf(unit.ID, version.ID); found && held.RootFolderID == root.ID && !slices.Contains(replaced, held.Path) {
			replaced = append(replaced, held.Path)
		}
	}
	// madeRoom is where the file that stood under the name of the new one
	// went, to bring it back should the new one not hold.
	var madeRoom string
	// A lesser file under the very name of the new one makes room first.
	if slices.Contains(replaced, destination) && match.File.Size != heldSize(media, match.Units, version.ID) {
		trashed, err := i.files.Trash(ctx, root.Path, destination)
		if err != nil {
			return ImportedFile{}, err
		}
		imported.Replaced = trashed
		madeRoom = trashed
	}

	var (
		kind core.FileOperationKind
		err  error
	)
	if remote != nil && match.File.RemoteShareID != 0 {
		kind, err = i.files.PlaceFromRemote(ctx, remote, settings.Mode, match.File.Source, match.File.Size, root.Path, destination)
	} else {
		kind, err = i.files.Place(ctx, settings.Mode, match.File.Source, root.Path, destination)
	}
	if err == nil {
		err = i.verify(root.Path, destination, match.File.Size)
	}
	if err != nil {
		i.putBack(ctx, root, destination, madeRoom)

		return ImportedFile{}, err
	}
	imported.Kind = kind

	// The tracks of the file, when they can be read, say more than the name
	// of its release: a MULTi release may hold no French track.
	tracks, probed := i.readTracks(ctx, root.Path, destination)
	if probed {
		info.Languages, info.SubtitleLanguages = tracks.Audio, tracks.Subtitles
	}

	score := core.Decide(target, info).FormatScore
	imported.File = core.HeldFile{
		Quality: info.Quality(), Revision: info.Revision, Languages: info.Languages, SubtitleLanguages: info.SubtitleLanguages, FormatScore: score,
	}
	imported.Marginal = true
	for _, unit := range match.Units {
		if held, found := media.FileOf(unit.ID, version.ID); found {
			if imported.Previous == nil {
				previous := held.Held()
				imported.Previous = &previous
				imported.Gains = target.Profile.Gains(previous, imported.File, target.OriginalLanguage)
			}
			imported.Upgraded = true
			if held.Quality != info.Quality() || !core.SameLanguages(held.Languages, info.Languages) {
				imported.Marginal = false
			}
		}
	}
	imported.Marginal = imported.Marginal && imported.Upgraded
	for _, unit := range match.Units {
		_, err := i.store.SaveMediaFile(ctx, core.MediaFile{
			SubtitleLanguages: info.SubtitleLanguages, TracksProbed: probed,
			MediaID: media.ID, UnitID: unit.ID, VersionID: version.ID, RootFolderID: root.ID, Path: destination, Size: match.File.Size,
			Quality: info.Quality(), Revision: info.Revision, Languages: info.Languages, FormatScore: score,
			ReleaseName: grab.ReleaseName, GrabID: grab.ID, ImportedAt: i.now(),
		})
		if err != nil {
			return ImportedFile{}, err
		}
	}

	// The files that no unit holds any more go to the trash: nothing is
	// deleted (EF-33).
	for _, old := range replaced {
		if old == destination {
			continue
		}
		left, err := i.store.MediaFilesAt(ctx, root.ID, old)
		if err != nil {
			return ImportedFile{}, err
		}
		if left > 0 {
			// Another episode of the same file is still held.
			continue
		}
		trashed, err := i.files.Trash(ctx, root.Path, old)
		if err != nil {
			return ImportedFile{}, err
		}
		imported.Replaced = trashed
	}

	return imported, nil
}

// heldSize returns the size of the file the version holds for the first of
// units, or -1.
func heldSize(media core.Media, units []core.Unit, versionID int64) int64 {
	for _, unit := range units {
		if held, found := media.FileOf(unit.ID, versionID); found {
			return held.Size
		}
	}

	return -1
}

func versionByID(media core.Media, id int64) (core.Version, bool) {
	for _, version := range media.Versions {
		if version.ID == id {
			return version, true
		}
	}

	return core.Version{}, false
}

// list returns the files of a download, on the disk of sorraa or, when
// remote is open, on the remote share.
func (i *Importer) list(ctx context.Context, remote core.RemoteFS, shareID int64, folder string) ([]core.DownloadedFile, error) {
	if remote != nil {
		return i.files.ListRemote(ctx, remote, shareID, folder)
	}

	return i.files.List(folder)
}

// errNotVerified: the file placed in the library is not the one that was
// meant to be. It is an outcome of the import, not a breakage.
var errNotVerified = errors.New("the file placed in the library is not the downloaded one")

// verify checks that the file placed at the relative path of a root folder
// is there and as big as the file it comes from, before anything it
// replaces is let go.
func (i *Importer) verify(root, relative string, size int64) error {
	placed, err := i.files.List(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil || len(placed) != 1 || placed[0].Size != size {
		return fmt.Errorf("%w: %s is missing or not whole", errNotVerified, relative)
	}

	return nil
}

// putBack undoes a placement that did not hold: the file it left at the
// destination goes to the trash and the file it displaced, if any, comes
// back, so that the library is as it was.
func (i *Importer) putBack(ctx context.Context, root core.RootFolder, destination, displaced string) {
	ctx = context.WithoutCancel(ctx)
	if displaced == "" {
		return
	}
	if _, err := i.files.Trash(ctx, root.Path, destination); err != nil {
		i.logger.WarnContext(ctx, "the file that did not hold was not removed", "path", destination, "error", err)
	}
	if err := i.files.Restore(ctx, root.Path, displaced, destination); err != nil {
		i.logger.ErrorContext(ctx, "the replaced file was not brought back", "trashed", displaced, "path", destination, "error", err)
	}
}

// pauseFailedUpgrade makes the unit of an import that failed rest, when it
// was an upgrade: trying again at once would fail the same way.
func (i *Importer) pauseFailedUpgrade(ctx context.Context, grab core.Grab) {
	media, err := i.media.Media(ctx, grab.MediaID)
	if err != nil || !media.HoldsUnit(grab.UnitID, grab.VersionID) {
		return
	}
	i.pause(ctx, core.UpgradePause{
		MediaID: grab.MediaID, UnitID: grab.UnitID, VersionID: grab.VersionID, Reason: core.PauseImportFailed, PausedAt: i.now(),
	})
}

// pauseMarginalUpgrade makes the units that were upgraded for next to
// nothing rest, and the season too when a whole pack was.
func (i *Importer) pauseMarginalUpgrade(ctx context.Context, grab core.Grab, result ImportResult) {
	replaced, marginal := 0, 0
	for _, imported := range result.Imported {
		if !imported.Upgraded {
			continue
		}
		replaced++
		if !imported.Marginal {
			continue
		}
		marginal++
		for _, unit := range imported.Units {
			i.pause(ctx, core.UpgradePause{
				MediaID: grab.MediaID, UnitID: unit.ID, VersionID: grab.VersionID, Reason: core.PauseMarginalGain, PausedAt: i.now(),
			})
		}
	}
	if replaced > 0 && replaced == marginal && grab.UnitID != 0 {
		i.pause(ctx, core.UpgradePause{
			MediaID: grab.MediaID, UnitID: grab.UnitID, VersionID: grab.VersionID, Reason: core.PauseMarginalGain, PausedAt: i.now(),
		})
	}
}

// pause writes a pause; failing to write it never undoes the import.
func (i *Importer) pause(ctx context.Context, pause core.UpgradePause) {
	if err := i.store.PauseUpgrade(context.WithoutCancel(ctx), pause); err != nil {
		i.logger.WarnContext(ctx, "upgrade pause not recorded", "media_id", pause.MediaID, "unit_id", pause.UnitID, "error", err)
	}
}

// inFolderOf puts a destination in the folder the media already lives in
// under the root folder, when it has files there: a folder that was made
// under another name, by another tool or in another language, is kept
// rather than a second one made next to it. Where most of the files are
// decides when they are in several.
func inFolderOf(media core.Media, rootID int64, destination string) string {
	_, rest, nested := strings.Cut(destination, "/")
	if !nested {
		return destination
	}

	counts := map[string]int{}
	var folder string
	for _, file := range media.Files {
		name, _, inFolder := strings.Cut(file.Path, "/")
		if file.RootFolderID != rootID || !inFolder {
			continue
		}
		counts[name]++
		if folder == "" || counts[name] > counts[folder] {
			folder = name
		}
	}
	if folder == "" {
		return destination
	}

	return folder + "/" + rest
}
