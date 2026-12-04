package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The cleanup of a download client (EA-05, ADR 0030).
const (
	// JobPlanCleanups queues a JobRunCleanup for each rule that is due.
	JobPlanCleanups = "cleanup.plan"
	// CleanupPlanInterval is how often it looks.
	CleanupPlanInterval = time.Minute
	// JobRunCleanup runs one rule; its key is the identifier of the rule.
	JobRunCleanup = "cleanup.run"

	// CleanupRunsPageSize is how many runs a page lists.
	CleanupRunsPageSize = 30
)

// CleanupStore is the port to the persisted cleanup rules and their runs.
type CleanupStore interface {
	// CreateCleanupRule returns core.ErrCleanupRuleExists for a name another
	// rule has and core.ErrDownloadClientNotFound for a download client that
	// does not exist.
	CreateCleanupRule(ctx context.Context, rule core.CleanupRule) (core.CleanupRule, error)
	CleanupRule(ctx context.Context, id int64) (core.CleanupRule, error)
	CleanupRules(ctx context.Context) ([]core.CleanupRule, error)
	UpdateCleanupRule(ctx context.Context, rule core.CleanupRule) error
	DeleteCleanupRule(ctx context.Context, id int64) error
	TouchCleanupRule(ctx context.Context, id int64, at time.Time) error
	SaveCleanupRun(ctx context.Context, run core.CleanupRun) (core.CleanupRun, error)
	// CleanupRuns lists the runs of a rule, the latest first, below beforeID.
	CleanupRuns(ctx context.Context, ruleID, beforeID int64, limit int) ([]core.CleanupRun, error)
	// UnimportedDownloadIDs returns the ids (lower case) of the downloads of
	// a client that are grabs not in the library yet.
	UnimportedDownloadIDs(ctx context.Context, downloadClientID int64) ([]string, error)
}

// CleanupClients is the port to the download clients a rule cleans.
type CleanupClients interface {
	Client(ctx context.Context, id int64) (core.DownloadClient, error)
	Space(ctx context.Context, client core.DownloadClient) (core.ClientSpace, error)
	// TorrentFiles returns the files of a torrent the client holds.
	TorrentFiles(ctx context.Context, client core.DownloadClient, hash string) ([]core.TorrentFile, error)
	RemoveTorrents(ctx context.Context, client core.DownloadClient, hashes []string) error
}

// CleanupQueue is the port to the queue of jobs.
type CleanupQueue interface {
	EnqueueJob(ctx context.Context, kind, key string, runAt time.Time) error
}

// CleanupRuleSettings is what an administrator states of a rule.
type CleanupRuleSettings struct {
	Name             string
	DownloadClientID int64
	Enabled          bool
	DryRun           bool
	IntervalMinutes  int
	FreeBelowGB      int
	FreeTargetGB     int
	MinAgeHours      int
	MinInactiveHours int
	CrossSeedTag     string
	Categories       []string
	KeepTags         []string
}

// Cleanups is the use cases around cleanup rules: automations that free the
// room of a download client by removing the torrents that are old and idle,
// with those that seed the same files (EA-05).
type Cleanups struct {
	store   CleanupStore
	clients CleanupClients
	queue   CleanupQueue
	now     func() time.Time
	logger  *slog.Logger

	// files are the files of the torrents read so far, by client and hash:
	// those of a torrent never change (ADR 0065).
	mu    sync.Mutex
	files map[torrentKey][]core.TorrentFile
}

// torrentKey is a torrent of a client.
type torrentKey struct {
	client int64
	hash   string
}

// filesPace is the least time between two readings of the files of a
// torrent: a first run reads them all, and the client goes on serving.
const filesPace = 20 * time.Millisecond

// NewCleanups wires the cleanup use cases to their ports.
func NewCleanups(store CleanupStore, clients CleanupClients, queue CleanupQueue, now func() time.Time, logger *slog.Logger) *Cleanups {
	return &Cleanups{store: store, clients: clients, queue: queue, now: now, logger: logger, files: map[torrentKey][]core.TorrentFile{}}
}

// List returns the rules by name.
func (c *Cleanups) List(ctx context.Context) ([]core.CleanupRule, error) {
	rules, err := c.store.CleanupRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("list cleanup rules: %w", err)
	}

	return rules, nil
}

// Add declares a rule.
func (c *Cleanups) Add(ctx context.Context, settings CleanupRuleSettings) (core.CleanupRule, error) {
	rule, err := core.NewCleanupRule(settings.draft())
	if err != nil {
		return core.CleanupRule{}, fmt.Errorf("add cleanup rule: %w", err)
	}
	created, err := c.store.CreateCleanupRule(ctx, rule)
	if err != nil {
		return core.CleanupRule{}, fmt.Errorf("add cleanup rule %q: %w", rule.Name, err)
	}

	return created, nil
}

// Replace changes the settings of a rule, which keeps the time of its last
// run.
func (c *Cleanups) Replace(ctx context.Context, id int64, settings CleanupRuleSettings) (core.CleanupRule, error) {
	current, err := c.store.CleanupRule(ctx, id)
	if err != nil {
		return core.CleanupRule{}, fmt.Errorf("replace cleanup rule %d: %w", id, err)
	}
	rule, err := core.NewCleanupRule(settings.draft())
	if err != nil {
		return core.CleanupRule{}, fmt.Errorf("replace cleanup rule %d: %w", id, err)
	}
	rule.ID, rule.LastRunAt = id, current.LastRunAt
	if err := c.store.UpdateCleanupRule(ctx, rule); err != nil {
		return core.CleanupRule{}, fmt.Errorf("replace cleanup rule %d: %w", id, err)
	}

	return rule, nil
}

// Remove forgets a rule and its runs.
func (c *Cleanups) Remove(ctx context.Context, id int64) error {
	if err := c.store.DeleteCleanupRule(ctx, id); err != nil {
		return fmt.Errorf("remove cleanup rule %d: %w", id, err)
	}

	return nil
}

// Runs returns a page of the runs of a rule, the latest first, below beforeID
// (0 for the latest), and the identifier to pass as beforeID for the next
// page; 0 on the last one.
func (c *Cleanups) Runs(ctx context.Context, ruleID, beforeID int64) ([]core.CleanupRun, int64, error) {
	if _, err := c.store.CleanupRule(ctx, ruleID); err != nil {
		return nil, 0, fmt.Errorf("runs of cleanup rule %d: %w", ruleID, err)
	}
	runs, err := c.store.CleanupRuns(ctx, ruleID, beforeID, CleanupRunsPageSize+1)
	if err != nil {
		return nil, 0, fmt.Errorf("runs of cleanup rule %d: %w", ruleID, err)
	}
	if len(runs) <= CleanupRunsPageSize {
		return runs, 0, nil
	}

	return runs[:CleanupRunsPageSize], runs[CleanupRunsPageSize-1].ID, nil
}

// Preview shows what a rule would remove now, whatever its mode: nothing is
// removed and nothing is recorded.
func (c *Cleanups) Preview(ctx context.Context, id int64) (core.CleanupPlan, error) {
	rule, err := c.store.CleanupRule(ctx, id)
	if err != nil {
		return core.CleanupPlan{}, fmt.Errorf("preview cleanup rule %d: %w", id, err)
	}
	plan, err := c.plan(ctx, rule)
	if err != nil {
		return core.CleanupPlan{}, fmt.Errorf("preview cleanup rule %q: %w", rule.Name, err)
	}

	return plan, nil
}

// RunNow runs a rule now, enabled or not, in its own mode: a rule in dry run
// removes nothing. The run is recorded, and returned.
func (c *Cleanups) RunNow(ctx context.Context, id int64) (core.CleanupRun, error) {
	rule, err := c.store.CleanupRule(ctx, id)
	if err != nil {
		return core.CleanupRun{}, fmt.Errorf("run cleanup rule %d: %w", id, err)
	}

	return c.run(ctx, rule)
}

// PlanJob is the handler of JobPlanCleanups: it queues the rules that are
// due.
func (c *Cleanups) PlanJob(ctx context.Context, _ string) error {
	rules, err := c.store.CleanupRules(ctx)
	if err != nil {
		return fmt.Errorf("plan cleanups: %w", err)
	}
	now := c.now()
	for _, rule := range rules {
		if !rule.Due(now) {
			continue
		}
		if err := c.queue.EnqueueJob(ctx, JobRunCleanup, strconv.FormatInt(rule.ID, 10), now); err != nil {
			return fmt.Errorf("plan cleanup %q: %w", rule.Name, err)
		}
	}

	return nil
}

// RunJob is the handler of JobRunCleanup. A rule that is gone or turned off
// meanwhile is done with; a run that fails is recorded as such and not
// retried before the next interval.
func (c *Cleanups) RunJob(ctx context.Context, key string) error {
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		return nil //nolint:nilerr // a key this version cannot read names no rule
	}
	rule, err := c.store.CleanupRule(ctx, id)
	if errors.Is(err, core.ErrCleanupRuleNotFound) || (err == nil && !rule.Enabled) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("run cleanup rule %d: %w", id, err)
	}
	_, err = c.run(ctx, rule)

	return err
}

// plan reads the download client and decides what the rule removes.
func (c *Cleanups) plan(ctx context.Context, rule core.CleanupRule) (core.CleanupPlan, error) {
	client, err := c.clients.Client(ctx, rule.DownloadClientID)
	if err != nil {
		return core.CleanupPlan{}, err
	}
	space, err := c.clients.Space(ctx, client)
	if err != nil {
		return core.CleanupPlan{}, err
	}
	if space.FreeBytes < 0 {
		return core.CleanupPlan{}, fmt.Errorf("%w: the download client does not say how much room it has", core.ErrDownloadClientInvalidResponse)
	}
	ids, err := c.store.UnimportedDownloadIDs(ctx, rule.DownloadClientID)
	if err != nil {
		return core.CleanupPlan{}, err
	}
	protected := make(map[string]bool, len(ids))
	for _, id := range ids {
		protected[strings.ToLower(id)] = true
	}
	if rule.Triggers(space.FreeBytes) && hasCrossSeed(rule, space.Torrents) {
		if err := c.readFiles(ctx, client, space.Torrents); err != nil {
			return core.CleanupPlan{}, err
		}
	}

	return core.PlanCleanup(rule, space.FreeBytes, space.Torrents, protected, c.now()), nil
}

// hasCrossSeed reports whether a torrent carries the cross-seed tag of the
// rule: only then are the files of the torrents worth reading.
func hasCrossSeed(rule core.CleanupRule, torrents []core.ClientTorrent) bool {
	return slices.ContainsFunc(torrents, func(t core.ClientTorrent) bool { return t.HasTag(rule.CrossSeedTag) })
}

// readFiles gives each torrent its files, read from the client the first
// time only, one torrent at a time. A torrent whose files cannot be read
// fails the plan: a cross-seed it would not know might lose its files.
func (c *Cleanups) readFiles(ctx context.Context, client core.DownloadClient, torrents []core.ClientTorrent) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	held := make(map[torrentKey]bool, len(torrents))
	read := 0
	for i := range torrents {
		key := torrentKey{client: client.ID, hash: torrents[i].Hash}
		held[key] = true
		files, known := c.files[key]
		if !known {
			if read > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(filesPace):
				}
			}
			var err error
			if files, err = c.clients.TorrentFiles(ctx, client, torrents[i].Hash); err != nil {
				return fmt.Errorf("read the files of torrent %s: %w", torrents[i].Hash, err)
			}
			c.files[key], read = files, read+1
		}
		torrents[i].Files = files
	}
	// The torrents gone from the client are forgotten.
	for key := range c.files {
		if key.client == client.ID && !held[key] {
			delete(c.files, key)
		}
	}

	return nil
}

// run plans, removes (unless the rule is a dry run) and records. A run that
// fails to read the client or to remove is a recorded run with its reason;
// only a failure to record is an error.
func (c *Cleanups) run(ctx context.Context, rule core.CleanupRule) (core.CleanupRun, error) {
	now := c.now()
	if err := c.store.TouchCleanupRule(ctx, rule.ID, now); err != nil {
		return core.CleanupRun{}, err
	}

	run := core.CleanupRun{RuleID: rule.ID, RanAt: now, DryRun: rule.DryRun, TargetBytes: int64(rule.FreeTargetGB) << 30}
	plan, err := c.plan(ctx, rule)
	if err != nil {
		run.Error = err.Error()
		c.logger.WarnContext(ctx, "cleanup could not read the download client", "rule", rule.Name, "error", err)

		return c.store.SaveCleanupRun(ctx, run)
	}
	run.Triggered, run.FreeBytes, run.TargetBytes, run.Reached = plan.Triggered, plan.FreeBytes, plan.TargetBytes, plan.Reached

	if rule.DryRun {
		run.Items, run.FreedBytes = runItems(plan.Items), plan.Freed
	} else if plan.Triggered && len(plan.Items) > 0 {
		client, err := c.clients.Client(ctx, rule.DownloadClientID)
		if err == nil {
			run.Items, run.FreedBytes, err = c.remove(ctx, client, plan.Items)
		}
		if err != nil {
			run.Error = err.Error()
			c.logger.WarnContext(ctx, "cleanup could not remove all it chose", "rule", rule.Name, "error", err)
		}
		run.Reached = run.Error == "" && plan.Reached
	}
	c.logger.InfoContext(ctx, "cleanup ran", "rule", rule.Name, "dry_run", run.DryRun, "triggered", run.Triggered,
		"groups", len(run.Items), "freed_bytes", run.FreedBytes)

	return c.store.SaveCleanupRun(ctx, run)
}

// remove deletes the groups one after the other, and stops at the first that
// the client refuses. It returns what went.
func (c *Cleanups) remove(ctx context.Context, client core.DownloadClient, items []core.CleanupItem) ([]core.CleanupRunItem, int64, error) {
	var done []core.CleanupItem
	var freed int64
	for _, item := range items {
		if err := c.clients.RemoveTorrents(ctx, client, item.Hashes()); err != nil {
			return runItems(done), freed, err
		}
		done = append(done, item)
		freed += item.Freed
	}

	return runItems(done), freed, nil
}

func runItems(items []core.CleanupItem) []core.CleanupRunItem {
	out := make([]core.CleanupRunItem, 0, len(items))
	for _, item := range items {
		out = append(out, core.CleanupRunItem{Name: item.Base.Name, Size: item.Freed, Hashes: item.Hashes(), CrossSeeds: len(item.CrossSeeds)})
	}

	return out
}

func (s CleanupRuleSettings) draft() core.CleanupRuleDraft {
	return core.CleanupRuleDraft(s)
}
