package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// IndexerOutcome is how the last search an indexer was asked ended.
type IndexerOutcome struct {
	// Failure is empty when the indexer answered.
	Failure core.IndexerFailure
	Detail  string
	At      time.Time
}

// IndexerWatch stands in front of the indexers the searches go through and
// remembers how each one answered last: asking every indexer on a timer to
// know whether it is up would spend the calls its limits allow.
type IndexerWatch struct {
	ReleaseSearcher
	now func() time.Time

	mu   sync.Mutex
	last map[int64]IndexerOutcome
}

// NewIndexerWatch watches the searches of inner.
func NewIndexerWatch(inner ReleaseSearcher, now func() time.Time) *IndexerWatch {
	return &IndexerWatch{ReleaseSearcher: inner, now: now, last: map[int64]IndexerOutcome{}}
}

// Search asks the indexers and notes how each answered.
func (w *IndexerWatch) Search(ctx context.Context, query core.ReleaseQuery) ([]IndexerResult, error) {
	results, err := w.ReleaseSearcher.Search(ctx, query)
	if err != nil {
		return results, err
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	for _, result := range results {
		w.last[result.Indexer.ID] = IndexerOutcome{Failure: result.Failure, Detail: result.Detail, At: w.now().UTC()}
	}

	return results, nil
}

// Last returns how an indexer answered last, and whether it was asked since
// the service started.
func (w *IndexerWatch) Last(id int64) (IndexerOutcome, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	outcome, asked := w.last[id]

	return outcome, asked
}

// IndexerLister is the port to the indexers declared.
type IndexerLister interface {
	List(ctx context.Context) ([]IndexerStatus, error)
}

// IndexerOutcomes is the port to how the indexers answered last.
type IndexerOutcomes interface {
	Last(id int64) (IndexerOutcome, bool)
}

// IndexerCheck finds the indexers that fail and the lack of any.
type IndexerCheck struct {
	Indexers IndexerLister
	Outcomes IndexerOutcomes
	// Now defaults to the clock of the machine.
	Now func() time.Time
}

func (c IndexerCheck) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}

	return c.Now()
}

// Check implements HealthCheck. An indexer that is limited is not failing;
// one not asked since the service started keeps the verdict it had.
func (c IndexerCheck) Check(ctx context.Context, previous map[string]core.HealthIssue) ([]core.HealthIssue, error) {
	statuses, err := c.Indexers.List(ctx)
	if err != nil {
		return nil, err
	}

	var issues []core.HealthIssue
	enabled := 0
	for _, status := range statuses {
		indexer := status.Indexer
		if !indexer.Enabled {
			continue
		}
		enabled++
		subject := core.HealthSubject{Kind: core.SubjectIndexer, ID: indexer.ID, Name: indexer.Name}
		issue := core.HealthIssue{Code: core.HealthIndexerFailing, Severity: core.HealthError, Subject: subject}

		if status.LimitedUntil.After(c.now()) {
			issues = append(issues, core.HealthIssue{
				Code: core.HealthIndexerPaused, Severity: core.HealthInfo, Subject: subject,
				Detail: "not asked until " + status.LimitedUntil.UTC().Format(time.RFC3339),
			})
		}
		outcome, asked := c.Outcomes.Last(indexer.ID)
		switch {
		case !asked:
			if before, failing := previous[issue.Key()]; failing {
				issues = append(issues, before)
			}
		case outcome.Failure != "" && outcome.Failure != core.IndexerFailureLimited:
			issue.Detail = string(outcome.Failure)
			if outcome.Detail != "" {
				issue.Detail += ": " + outcome.Detail
			}
			issues = append(issues, issue)
		}
	}
	if enabled == 0 {
		issues = append(issues, core.HealthIssue{
			Code: core.HealthNoIndexer, Severity: core.HealthWarning, Detail: "no indexer is enabled: nothing can be searched",
		})
	}

	return issues, nil
}

// DownloadClientProber is the port to the download clients.
type DownloadClientProber interface {
	List(ctx context.Context) ([]core.DownloadClient, error)
	Test(ctx context.Context, id int64) (DownloadClientTest, error)
}

// downloadClientTimeout bounds the login to one download client.
const downloadClientTimeout = 20 * time.Second

// DownloadClientCheck logs into each enabled download client.
type DownloadClientCheck struct {
	Clients DownloadClientProber
}

// Check implements HealthCheck.
func (c DownloadClientCheck) Check(ctx context.Context, _ map[string]core.HealthIssue) ([]core.HealthIssue, error) {
	clients, err := c.Clients.List(ctx)
	if err != nil {
		return nil, err
	}

	var issues []core.HealthIssue
	enabled := 0
	for _, client := range clients {
		if !client.Enabled {
			continue
		}
		enabled++

		probe, cancel := context.WithTimeout(ctx, downloadClientTimeout)
		test, err := c.Clients.Test(probe, client.ID)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		detail := ""
		switch {
		case err != nil:
			detail = "unreachable: " + err.Error()
		case test.Failure != "":
			detail = string(test.Failure)
			if test.Detail != "" {
				detail += ": " + test.Detail
			}
		default:
			continue
		}
		issues = append(issues, core.HealthIssue{
			Code: core.HealthDownloadClientUnreachable, Severity: core.HealthError, Detail: detail,
			Subject: core.HealthSubject{Kind: core.SubjectDownloadClient, ID: client.ID, Name: client.Name},
		})
	}
	if enabled == 0 {
		issues = append(issues, core.HealthIssue{
			Code: core.HealthNoDownloadClient, Severity: core.HealthWarning, Detail: "no download client is enabled: nothing can be taken",
		})
	}

	return issues, nil
}

// ActiveGrabs is the port to the grabs still followed in their download
// client.
type ActiveGrabs interface {
	Grabs(ctx context.Context, mediaID, beforeID int64, activeOnly bool, limit int) ([]core.Grab, error)
}

// StoppedDownloadsCheck finds the downloads a client stopped on an error of
// its own, a full disk most often: one problem per client says how many and
// names a few, where nothing else would (ADR 0058).
type StoppedDownloadsCheck struct {
	Grabs ActiveGrabs
}

// Check implements HealthCheck.
func (c StoppedDownloadsCheck) Check(ctx context.Context, _ map[string]core.HealthIssue) ([]core.HealthIssue, error) {
	grabs, err := c.Grabs.Grabs(ctx, 0, 0, true, maxTracked)
	if err != nil {
		return nil, err
	}

	type stopped struct {
		subject core.HealthSubject
		count   int
		names   []string
	}
	var order []int64
	byClient := map[int64]*stopped{}
	for _, grab := range grabs {
		if grab.ClientDetail != core.ClientError {
			continue
		}
		found, known := byClient[grab.DownloadClientID]
		if !known {
			found = &stopped{subject: core.HealthSubject{Kind: core.SubjectDownloadClient, ID: grab.DownloadClientID, Name: grab.DownloadClient}}
			byClient[grab.DownloadClientID] = found
			order = append(order, grab.DownloadClientID)
		}
		found.count++
		if len(found.names) < examples {
			found.names = append(found.names, grab.ReleaseName)
		}
	}
	slices.Sort(order)

	issues := make([]core.HealthIssue, 0, len(order))
	for _, id := range order {
		found := byClient[id]
		downloads := "downloads"
		if found.count == 1 {
			downloads = "download"
		}
		issues = append(issues, core.HealthIssue{
			Code: core.HealthDownloadsStopped, Severity: core.HealthWarning, Subject: found.subject,
			Detail: fmt.Sprintf("%d %s stopped on an error in the client, such as %s: its disk may be full; make room, then resume them there",
				found.count, downloads, strings.Join(found.names, ", ")),
		})
	}

	return issues, nil
}

// Disks is the port to the disks the root folders are on.
type Disks interface {
	IsDir(path string) (bool, error)
	// Free returns the bytes available on the volume of path.
	Free(path string) (int64, error)
}

// RootFolderCheck looks at the directories the library lives in: that they
// are there, and that their disks are not full.
type RootFolderCheck struct {
	Folders interface {
		List(ctx context.Context) ([]core.RootFolder, error)
	}
	Disks Disks
}

// Check implements HealthCheck.
func (c RootFolderCheck) Check(ctx context.Context, _ map[string]core.HealthIssue) ([]core.HealthIssue, error) {
	folders, err := c.Folders.List(ctx)
	if err != nil {
		return nil, err
	}

	var issues []core.HealthIssue
	for _, folder := range folders {
		subject := core.HealthSubject{Kind: core.SubjectRootFolder, ID: folder.ID, Name: folder.Path}
		isDir, err := c.Disks.IsDir(folder.Path)
		if err != nil || !isDir {
			detail := "not a folder sorraa can reach"
			if err != nil {
				detail = err.Error()
			}
			issues = append(issues, core.HealthIssue{
				Code: core.HealthRootFolderUnreachable, Severity: core.HealthError, Subject: subject, Detail: detail,
			})

			continue
		}

		free, err := c.Disks.Free(folder.Path)
		if err != nil {
			// The disk cannot be measured: that alone is not a problem.
			continue
		}
		if core.LowDiskSpace(free) {
			issues = append(issues, core.HealthIssue{
				Code: core.HealthRootFolderLowSpace, Severity: core.HealthWarning, Subject: subject,
				Detail: fmt.Sprintf("%d MiB free", free>>20),
			})
		}
	}

	return issues, nil
}

// FileIndex is the port to the files the library holds.
type FileIndex interface {
	// MediaFilePaths returns at most limit paths of the files held under a
	// root folder, after the file given, with the last file's identifier.
	MediaFilePaths(ctx context.Context, rootFolderID, afterID int64, limit int) ([]string, int64, error)
}

// FileDisk is the port to the files on disk.
type FileDisk interface {
	Exists(path string) (bool, error)
	// VideoFiles returns the video files under root, from root, at most
	// limit of them, and whether there were more.
	VideoFiles(root string, limit int) ([]string, bool, error)
}

// The bounds of the look at the files.
const (
	filePathsBatch = 1000
	// maxFilesChecked bounds the files of the library looked for on disk
	// per root folder, and maxVideosListed the videos listed under it.
	maxFilesChecked = 200000
	maxVideosListed = 200000
	// filesInterval is how often the files are looked at: walking a large
	// library every few minutes would keep the disks busy for nothing.
	filesInterval = time.Hour
	// examples is how many paths a problem about files quotes.
	examples = 3
)

// FilesCheck compares the files the library holds with those on disk: it
// finds the files gone from disk and the videos that belong to no media.
type FilesCheck struct {
	Folders interface {
		List(ctx context.Context) ([]core.RootFolder, error)
	}
	Index FileIndex
	Disk  FileDisk
	Now   func() time.Time

	mu      sync.Mutex
	lastRun time.Time
}

// Invalidate makes the next check look at the files again, whenever the last
// look was.
func (c *FilesCheck) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastRun = time.Time{}
}

// Check implements HealthCheck. Between two looks it keeps what the last
// one found.
func (c *FilesCheck) Check(ctx context.Context, previous map[string]core.HealthIssue) ([]core.HealthIssue, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.Now()
	if !c.lastRun.IsZero() && now.Sub(c.lastRun) < filesInterval {
		var kept []core.HealthIssue
		for _, issue := range previous {
			if issue.Code == core.HealthFilesMissing || issue.Code == core.HealthFilesOrphaned {
				kept = append(kept, issue)
			}
		}

		return kept, nil
	}

	folders, err := c.Folders.List(ctx)
	if err != nil {
		return nil, err
	}
	var issues []core.HealthIssue
	for _, folder := range folders {
		found, err := c.look(ctx, folder)
		if err != nil {
			return nil, err
		}
		issues = append(issues, found...)
	}
	c.lastRun = now

	return issues, nil
}

// look compares the files of a root folder in the library and on disk. A
// folder that cannot be read is the business of RootFolderCheck.
func (c *FilesCheck) look(ctx context.Context, folder core.RootFolder) ([]core.HealthIssue, error) {
	subject := core.HealthSubject{Kind: core.SubjectRootFolder, ID: folder.ID, Name: folder.Path}

	videos, truncated, err := c.Disk.VideoFiles(folder.Path, maxVideosListed)
	if err != nil {
		return nil, nil //nolint:nilerr // an unreadable folder is reported by the root folder check
	}

	known := map[string]bool{}
	var missing []string
	missingCount := 0
	var after int64
	for checked := 0; checked < maxFilesChecked; {
		paths, last, err := c.Index.MediaFilePaths(ctx, folder.ID, after, filePathsBatch)
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			known[strings.ToLower(path)] = true
			exists, err := c.Disk.Exists(filepath.Join(folder.Path, filepath.FromSlash(path)))
			if err == nil && !exists {
				missingCount++
				if len(missing) < examples {
					missing = append(missing, path)
				}
			}
		}
		checked += len(paths)
		if len(paths) < filePathsBatch {
			break
		}
		after = last
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}

	var orphans []string
	orphanCount := 0
	for _, video := range videos {
		if known[strings.ToLower(video)] {
			continue
		}
		orphanCount++
		if len(orphans) < examples {
			orphans = append(orphans, video)
		}
	}

	var issues []core.HealthIssue
	if missingCount > 0 {
		issues = append(issues, core.HealthIssue{
			Code: core.HealthFilesMissing, Severity: core.HealthWarning, Subject: subject,
			Detail: fmt.Sprintf("%d files of the library are gone from disk, such as %s", missingCount, strings.Join(missing, ", ")),
		})
	}
	// Orphans are only informative: a root folder often holds media that
	// are yet to be imported. When the list was cut, the count is a floor.
	if orphanCount > 0 {
		atLeast := ""
		if truncated {
			atLeast = "at least "
		}
		issues = append(issues, core.HealthIssue{
			Code: core.HealthFilesOrphaned, Severity: core.HealthInfo, Subject: subject,
			Detail: fmt.Sprintf("%s%d videos belong to no media of the library, such as %s", atLeast, orphanCount, strings.Join(orphans, ", ")),
		})
	}

	return issues, nil
}
