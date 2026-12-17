// Command sorraa is the single service: API, web interface and background
// work in one process.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Tsuky44/sorraa/internal/api"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/arrimport"
	"github.com/Tsuky44/sorraa/internal/compress"
	"github.com/Tsuky44/sorraa/internal/connector/downloader/qbittorrent"
	"github.com/Tsuky44/sorraa/internal/connector/indexer/newznab"
	"github.com/Tsuky44/sorraa/internal/connector/metadata/tmdb"
	"github.com/Tsuky44/sorraa/internal/connector/notify/discord"
	"github.com/Tsuky44/sorraa/internal/connector/notify/email"
	"github.com/Tsuky44/sorraa/internal/connector/notify/gotify"
	"github.com/Tsuky44/sorraa/internal/connector/notify/ntfy"
	"github.com/Tsuky44/sorraa/internal/connector/notify/pushover"
	signalcli "github.com/Tsuky44/sorraa/internal/connector/notify/signal"
	"github.com/Tsuky44/sorraa/internal/connector/notify/slack"
	"github.com/Tsuky44/sorraa/internal/connector/notify/telegram"
	"github.com/Tsuky44/sorraa/internal/connector/notify/webhook"
	"github.com/Tsuky44/sorraa/internal/connector/probe/ffprobe"
	"github.com/Tsuky44/sorraa/internal/connector/remotefs/ftp"
	"github.com/Tsuky44/sorraa/internal/connector/remotefs/sftp"
	"github.com/Tsuky44/sorraa/internal/connector/remotefs/smb"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/jobs"
	"github.com/Tsuky44/sorraa/internal/secret"
	"github.com/Tsuky44/sorraa/internal/store"
	"github.com/Tsuky44/sorraa/internal/webui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const shutdownTimeout = 10 * time.Second

// config is the process settings, read from the environment (ADR 0010).
type config struct {
	listen    string
	dataDir   string
	tmdbToken string
	// secretKey seals the secrets kept in the database (ADR 0014); when
	// empty, the key is the one of secret.key in the data directory.
	secretKey string
	// allowRemote lets sorraa listen beyond the local machine although it has
	// no authentication yet (NF-04): meant for a container whose published
	// port is restricted by its operator.
	allowRemote bool
}

func loadConfig(getenv func(string) string) config {
	cfg := config{
		listen:    getenv("SORRAA_LISTEN"),
		dataDir:   getenv("SORRAA_DATA_DIR"),
		tmdbToken: getenv("SORRAA_TMDB_TOKEN"),
		secretKey: getenv("SORRAA_SECRET_KEY"),

		allowRemote: getenv("SORRAA_ALLOW_REMOTE") == "true",
	}
	if cfg.listen == "" {
		cfg.listen = "127.0.0.1:8787"
	}
	if cfg.dataDir == "" {
		cfg.dataDir = "data"
	}

	return cfg
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, loadConfig(os.Getenv), logger)
	stop()
	if err != nil {
		logger.Error("sorraa stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config, logger *slog.Logger) error {
	if cfg.allowRemote {
		logger.Warn("SORRAA_ALLOW_REMOTE is set: sorraa has no authentication yet, restrict who can reach it", "listen", cfg.listen)
	} else if err := requireLoopback(cfg.listen); err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.dataDir, 0o750); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}

	secrets, err := openSecrets(cfg, logger)
	if err != nil {
		return err
	}

	db, err := store.Open(ctx, filepath.Join(cfg.dataDir, "sorraa.db"))
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
	}()

	if cfg.tmdbToken == "" {
		logger.Warn("SORRAA_TMDB_TOKEN is not set: titles cannot be added until it is")
	}
	metadataConfig := app.NewMetadataConfig(db, db, db, time.Now)
	metadata := tmdb.New(tmdb.Config{
		Token: cfg.tmdbToken,
		Language: func(ctx context.Context) string {
			language, err := metadataConfig.Language(ctx)
			if err != nil {
				logger.WarnContext(ctx, "read the metadata language", "error", err)

				return ""
			}

			return language
		},
	}, nil)
	rootFolders := app.NewRootFolders(db, fileops.Dirs{})
	library := app.NewLibrary(metadata, db, rootFolders, db, time.Now)

	posterCache, err := fileops.NewCache(filepath.Join(cfg.dataDir, "cache", "posters"))
	if err != nil {
		return err
	}
	refresher := app.NewRefresher(metadata, db, db, db, time.Now, logger)
	runner := jobs.New(db, time.Now, logger)
	runner.Handle(app.JobRefreshMedia, refresher.RefreshJob)
	if cfg.tmdbToken != "" {
		// Without a metadata source every refresh would fail: nothing is planned.
		runner.Every(app.JobPlanRefreshes, app.RefreshPlanInterval, refresher.PlanJob)
	}

	indexerClient := newznab.New(nil)
	indexers := app.NewIndexers(db, indexerClient, secrets, time.Now, logger)
	indexerWatch := app.NewIndexerWatch(indexers, time.Now)
	releases := app.NewReleases(db, db, library, indexerWatch, db, db, time.Now).WithFeedWatch(db, db, logger)
	if cfg.tmdbToken != "" {
		releases.WithHomonymSearch(metadata)
	}
	downloadClients := app.NewDownloadClients(db, qbittorrent.New(nil), secrets)
	decisions := app.NewDecisions(releases, db, library, time.Now, logger)
	grabs := app.NewGrabs(decisions, indexerClient, downloadClients, db, db, library, time.Now, logger)
	runner.Every(app.JobTrackDownloads, app.TrackInterval, grabs.TrackJob)
	runner.Handle(app.JobRetryGrab, grabs.RetryJob)
	runner.Handle(app.JobStuckGrab, grabs.StuckJob)
	runner.Handle(app.JobSearchMedia, grabs.SearchJob)
	runner.Every(app.JobSyncFeeds, app.FeedInterval, grabs.SyncFeedsJob)
	sweeper := app.NewSweeper(grabs, db, db, time.Now, logger)
	runner.Every(app.JobSweepSearches, app.SweepInterval, sweeper.SweepJob)
	runner.Handle(app.JobSearchUnit, sweeper.SearchUnitJob)

	remoteShares := app.NewRemoteShares(db, map[core.RemoteShareProtocol]app.RemoteConnector{
		core.RemoteShareSFTP: sftp.New(),
		core.RemoteShareFTP:  ftp.New(),
		core.RemoteShareFTPS: ftp.New(),
		core.RemoteShareSMB:  smb.New(),
	}, secrets)
	files := fileops.New(db, time.Now).WithShares(remoteShares)
	// What a stop of the service interrupted is settled before anything
	// touches the library again (ADR 0016).
	if err := files.Recover(ctx); err != nil {
		return err
	}
	// A release is taken, and a download imported, only where the volume
	// has the room; a torrent that has to seed is not emptied by a move.
	refresher.WithRenaming(db, files, db)
	space := app.NewSpaceGuard(files, db, db, logger)
	grabs.WithSpaceGuard(space)
	importer := app.NewImporter(db, db, library, db, db, files, time.Now, logger).
		WithTrackProber(ffprobe.New(""), db).
		WithGuards(space, app.ClientSeed{Clients: downloadClients}).
		WithIndexers(db)
	// The activity says which imports run (ADR 0054).
	grabs.WithImports(importer)
	runner.Handle(app.JobImportGrab, importer.ImportJob)
	// What the names of the files held say is read again after an upgrade
	// that reads names better, then each day for those that state no
	// language (ADR 0047).
	names := app.NewNameReader(db, db, library, db, db, logger)
	runner.Every(app.JobReadNames, app.NameReadingInterval, names.ReadJob)
	// The scores kept before a score counted the size of its file are given
	// what the size is worth, once (ADR 0059).
	runner.Every(app.JobScoreSizes, app.SizeScoringInterval, app.NewSizeScores(db, library, db, db, logger).ScoreJob)
	// Imports are long and do not touch what the others decide: two at once.
	runner.Lane("imports", app.ImportsAtOnce, app.JobImportGrab)
	// The files are probed in a lane of their own (ADR 0046): a first pass
	// over a large library is long.
	runner.Every(app.JobProbeLibrary, app.ProbeInterval, importer.ProbeJob)
	requests := app.NewRequests(db, library, grabs, time.Now, logger)
	webhooks := app.NewWebhooks(db, webhook.New(nil), requests, secrets, time.Now, logger)
	runner.Every(app.JobDeliverWebhooks, app.WebhookInterval, webhooks.DeliverJob)
	// The services a notification can speak to (EF-42, ADR 0043), in the
	// order they are offered.
	notifications := app.NewNotifications(db, webhooks, secrets, tmdb.DefaultImageBaseURL, time.Now, logger,
		discord.New(nil), telegram.New(nil, ""), slack.New(nil), signalcli.New(nil),
		ntfy.New(nil), gotify.New(nil), pushover.New(nil, ""),
		email.New(time.Now), webhook.NewNotifier(nil, time.Now),
	).WithImports(importer)
	runner.Every(app.JobDeliverNotifications, app.NotificationInterval, notifications.DeliverJob)
	cleanups := app.NewCleanups(db, downloadClients, db, time.Now, logger)
	runner.Every(app.JobPlanCleanups, app.CleanupPlanInterval, cleanups.PlanJob)
	runner.Handle(app.JobRunCleanup, cleanups.RunJob)
	// The folders imported one after the other from the screen that lists
	// them are one import, told a person in one message once no folder
	// follows; it is told before the database closes (ADR 0078).
	folderImporter := app.NewFolderImporter(db, fileops.Dirs{}, files, metadata, library, db, db, time.Now, logger).WithLifetime(ctx)
	defer folderImporter.Wait()
	notifications.WithExistingImports(folderImporter)
	filesCheck := &app.FilesCheck{Folders: rootFolders, Index: db, Disk: fileops.Dirs{}, Now: time.Now}
	health := app.NewHealth(db, []app.HealthCheck{
		app.IndexerCheck{Indexers: indexers, Outcomes: indexerWatch},
		app.DownloadClientCheck{Clients: downloadClients},
		app.StoppedDownloadsCheck{Grabs: db},
		app.RootFolderCheck{Folders: rootFolders, Disks: struct {
			fileops.Dirs
			*fileops.Files
		}{fileops.Dirs{}, files}},
		filesCheck,
	}, time.Now, logger)
	runner.Every(app.JobCheckHealth, app.HealthInterval, health.CheckJob)
	// A rename run, like a tidy scan, runs in the background and is waited
	// for before the database closes (ADR 0073).
	renamer := app.NewLibraryRenamer(db, fileops.Dirs{}, files, filesCheck.Invalidate, logger).WithFormats(db).WithEvents(db, time.Now).
		WithLifetime(ctx, time.Now)
	defer renamer.Wait()
	// A rename of the library is told a person in one message that follows
	// it to its end (ADR 0075).
	notifications.WithRenames(renamer)
	// A tidy scan runs in the background and is waited for before the
	// database closes; the schedule is looked at every hour (ADR 0051).
	// Findings explain themselves, can be ignored, and a library file can be
	// replaced by its duplicate (ADR 0052).
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, files, time.Now, filesCheck.Invalidate).WithLifetime(ctx).
		WithScoring(db).WithIgnores(db).WithReplacement(db, renamer).WithEvents(db)
	defer tidy.Wait()
	// So is a removal of tidy findings run in the background (ADR 0076).
	notifications.WithTidyRemovals(tidy)
	runner.Every(app.JobTidySchedule, app.TidyScheduleInterval, tidy.ScheduleJob)
	trash := app.NewTrash(db, files, time.Now, logger).WithRestore(db, files, folderImporter)
	runner.Daily(app.JobEmptyTrash, trash.EmptyJob)
	// What decides which release is taken runs one job at a time, or two
	// jobs could take the same release for the same unit.
	runner.Lane("grabbing", 1, app.JobSearchMedia, app.JobRetryGrab, app.JobStuckGrab, app.JobSweepSearches, app.JobSearchUnit, app.JobSyncFeeds)
	accounts, err := app.NewAccounts(db, time.Now)
	if err != nil {
		return err
	}
	presets, err := app.LoadPresets()
	if err != nil {
		return err
	}
	removal := app.NewLibraryRemoval(db, files).WithEvents(db, time.Now)
	services := api.Services{
		Library:     library,
		Refresher:   refresher,
		RootFolders: rootFolders,
		Posters:     app.NewPosters(metadata, posterCache, logger),

		QualityProfiles: app.NewQualityProfiles(db),
		Releases:        releases,
		CustomFormats:   app.NewCustomFormats(db),
		FormatLadders:   app.NewFormatLadders(db),
		FormatImporter:  arrimport.FormatImporter{},
		Presets:         app.NewPresets(db, presets),
		Indexers:        indexers,
		DownloadClients: downloadClients,
		Grabs:           grabs,
		Blocklist:       app.NewBlocklist(db, time.Now),
		Importer:        importer,
		Metadata:        metadataConfig,
		FolderImporter:  folderImporter,
		ServerFolders:   app.NewServerFolders(db, db, fileops.NewServerFolders()),
		PathMappings:    app.NewPathMappings(db),
		RemoteShares:    remoteShares,
		History:         app.NewHistory(db, time.Now),
		Calendar:        app.NewCalendar(db, time.Now),
		Requests:        requests,
		Webhooks:        webhooks,
		LibraryFilters:  app.NewLibraryFilters(db),
		ActivityFilters: app.NewActivityFilters(db),
		Notifications:   notifications,
		Cleanups:        cleanups,
		Removal:         removal,
		Trash:           trash,
		Rescan:          app.NewLibraryRescan(db, rootFolders, fileops.Dirs{}, folderImporter, library, filesCheck.Invalidate),
		Tidy:            tidy,
		Renamer:         renamer,
		Names:           names,
		APIKeys:         app.NewAPIKeys(db, time.Now),
		Decisions:       decisions,
		Wanted:          app.NewWanted(db, app.NewQualityProfiles(db), time.Now),
		Health:          health,
		Accounts:        accounts,

		Files:        app.NewFileDetails(library, db, db, db),
		EpisodeJoins: app.NewEpisodeJoins(db, library, db, removal, logger),
	}

	mux := http.NewServeMux()
	mux.Handle(api.BasePath+"/", api.NewHandler(services, version, logger))
	mux.Handle("/", webui.Handler())

	srv := &http.Server{
		Addr:              cfg.listen,
		Handler:           compress.Handler(mux),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	// Background work stops with ctx and is waited for before the database
	// closes.
	jobsDone := make(chan error, 1)
	go func() { jobsDone <- runner.Run(ctx) }()
	defer func() {
		if err := <-jobsDone; err != nil {
			logger.Error("background jobs", "error", err)
		}
	}()

	// The summaries of the library are read once ahead of the first listing
	// (ADR 0049), and waited for before the database closes.
	warmed := make(chan struct{})
	go func() {
		defer close(warmed)
		if err := library.Warm(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("library summaries not read ahead", "error", err)
		}
	}()
	defer func() { <-warmed }()

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	logger.Info("sorraa started", "version", version, "listen", cfg.listen, "data_dir", cfg.dataDir)

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("sorraa stopping")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}

// openSecrets returns what seals the secrets kept in the database, under
// the configured key or the one of the data directory.
func openSecrets(cfg config, logger *slog.Logger) (*secret.Box, error) {
	keyFile := filepath.Join(cfg.dataDir, "secret.key")
	key, created, err := secret.LoadKey(cfg.secretKey, keyFile)
	if err != nil {
		return nil, err
	}
	if created {
		logger.Info("secret key created: keep it with your backups, the stored API keys cannot be read without it", "file", keyFile)
	}

	return secret.NewBox(key)
}

// requireLoopback refuses any address reachable from another machine.
//
// Authentication (NF-04) is not implemented yet, and the service must be safe
// by default: until it is, sorraa only listens on the local machine.
func requireLoopback(listen string) error {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return fmt.Errorf("SORRAA_LISTEN %q: %w", listen, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}

	return fmt.Errorf("SORRAA_LISTEN %q is not a loopback address: authentication is not implemented yet, "+
		"so sorraa refuses to be reachable from the network", listen)
}
