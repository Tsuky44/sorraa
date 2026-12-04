package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	maxCleanupNameLength = 100
	maxCleanupFilters    = 20
	maxCleanupTagLength  = 100
	// MinCleanupInterval is the shortest time between two runs of a rule.
	MinCleanupInterval = 5
	maxCleanupInterval = 60 * 24 * 7
	maxCleanupGB       = 1 << 20
	maxCleanupHours    = 24 * 365 * 10

	bytesPerGB = int64(1) << 30
)

// CleanupRule is an automation that frees the room of a download client
// (EA-05, ADR 0030): when the client has less than FreeBelowGB free, it
// removes the torrents that are complete and idle for long enough, the idlest
// first, until FreeTargetGB are free. A torrent leaves with every torrent
// that seeds the same files, so that none is left without them.
type CleanupRule struct {
	ID   int64
	Name string
	// Enabled rules run by themselves; a disabled one only runs when asked.
	Enabled bool
	// DryRun makes a run record what it would remove and remove nothing.
	DryRun           bool
	DownloadClientID int64
	// IntervalMinutes is the time between two runs.
	IntervalMinutes int
	// FreeBelowGB triggers a run; FreeTargetGB is how much room it makes.
	FreeBelowGB  int
	FreeTargetGB int
	// MinAgeHours is how long a torrent has been complete; MinInactiveHours,
	// how long since it last transferred anything.
	MinAgeHours      int
	MinInactiveHours int
	// CrossSeedTag marks the torrents added to seed files that another
	// torrent holds: they are never candidates by themselves. Empty means no
	// torrent is marked, and the oldest of torrents on the same files is the
	// one that counts.
	CrossSeedTag string
	// Categories restricts the rule to these categories; none means all.
	Categories []string
	// KeepTags protect: a group with a torrent carrying one is kept.
	KeepTags  []string
	LastRunAt time.Time
}

// CleanupRuleDraft is the settings of a rule as its administrator states
// them.
type CleanupRuleDraft struct {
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

// NewCleanupRule validates a draft. It returns an error wrapping ErrInvalid.
func NewCleanupRule(draft CleanupRuleDraft) (CleanupRule, error) {
	name := strings.TrimSpace(draft.Name)
	switch {
	case name == "" || len(name) > maxCleanupNameLength:
		return CleanupRule{}, fmt.Errorf("%w: a cleanup rule needs a name of at most %d characters", ErrInvalid, maxCleanupNameLength)
	case draft.DownloadClientID <= 0:
		return CleanupRule{}, fmt.Errorf("%w: a cleanup rule needs a download client", ErrInvalid)
	case draft.IntervalMinutes < MinCleanupInterval || draft.IntervalMinutes > maxCleanupInterval:
		return CleanupRule{}, fmt.Errorf("%w: a cleanup rule runs every %d minutes to a week", ErrInvalid, MinCleanupInterval)
	case draft.FreeBelowGB < 1 || draft.FreeBelowGB > maxCleanupGB:
		return CleanupRule{}, fmt.Errorf("%w: the room that triggers a cleanup is at least 1 GiB", ErrInvalid)
	case draft.FreeTargetGB < draft.FreeBelowGB || draft.FreeTargetGB > maxCleanupGB:
		return CleanupRule{}, fmt.Errorf("%w: the room a cleanup makes is not below the room that triggers it", ErrInvalid)
	case draft.MinAgeHours < 0 || draft.MinAgeHours > maxCleanupHours || draft.MinInactiveHours < 0 || draft.MinInactiveHours > maxCleanupHours:
		return CleanupRule{}, fmt.Errorf("%w: the age and the inactivity of a torrent are a number of hours of at most %d", ErrInvalid, maxCleanupHours)
	}

	crossSeedTag := strings.TrimSpace(draft.CrossSeedTag)
	if err := validTags(crossSeedTag); err != nil {
		return CleanupRule{}, err
	}
	categories, err := cleanFilters(draft.Categories)
	if err != nil {
		return CleanupRule{}, err
	}
	keepTags, err := cleanFilters(draft.KeepTags)
	if err != nil {
		return CleanupRule{}, err
	}

	return CleanupRule{
		Name:             name,
		DownloadClientID: draft.DownloadClientID,
		Enabled:          draft.Enabled,
		DryRun:           draft.DryRun,
		IntervalMinutes:  draft.IntervalMinutes,
		FreeBelowGB:      draft.FreeBelowGB,
		FreeTargetGB:     draft.FreeTargetGB,
		MinAgeHours:      draft.MinAgeHours,
		MinInactiveHours: draft.MinInactiveHours,
		CrossSeedTag:     crossSeedTag,
		Categories:       categories,
		KeepTags:         keepTags,
	}, nil
}

// validTags refuses what a client could not take as one tag: they are
// separated by commas.
func validTags(tags ...string) error {
	for _, tag := range tags {
		if len(tag) > maxCleanupTagLength || strings.ContainsAny(tag, ",\n\r") {
			return fmt.Errorf("%w: a tag or a category is at most %d characters, without comma", ErrInvalid, maxCleanupTagLength)
		}
	}

	return nil
}

// cleanFilters trims the entries of a list of tags or categories, and drops
// the empty ones and the repeated ones.
func cleanFilters(values []string) ([]string, error) {
	var kept []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || slices.ContainsFunc(kept, func(other string) bool { return strings.EqualFold(other, value) }) {
			continue
		}
		if err := validTags(value); err != nil {
			return nil, err
		}
		kept = append(kept, value)
	}
	if len(kept) > maxCleanupFilters {
		return nil, fmt.Errorf("%w: at most %d tags or categories in a list", ErrInvalid, maxCleanupFilters)
	}

	return kept, nil
}

// Due reports whether an enabled rule has to run at now.
func (r CleanupRule) Due(now time.Time) bool {
	return r.Enabled && !now.Before(r.LastRunAt.Add(time.Duration(r.IntervalMinutes)*time.Minute))
}

// ClientTorrent is what a download client says of one torrent it holds, for
// the cleanup.
type ClientTorrent struct {
	Hash     string
	Name     string
	Category string
	Tags     []string
	// Size is the bytes the torrent holds on disk.
	Size int64
	// Complete tells that all of it is downloaded.
	Complete bool
	// ContentPath is where its files are, as the client sees it: torrents
	// with the same one seed the same files.
	ContentPath  string
	AddedAt      time.Time
	CompletedAt  time.Time
	LastActivity time.Time
	// Files are the files it holds; nil when they were not read.
	Files []TorrentFile
}

// TorrentFile is a file of a torrent: its path in the torrent and its size.
type TorrentFile struct {
	Path string
	Size int64
}

// SharedFileMinBytes is the size from which a file of a cross-seed of the
// same size as a file of another torrent is taken for that file: a video, not
// a text or an image that many releases have alike (ADR 0065).
const SharedFileMinBytes = int64(64) << 20

// HasTag reports whether the torrent carries a tag, case apart.
func (t ClientTorrent) HasTag(tag string) bool {
	return tag != "" && slices.ContainsFunc(t.Tags, func(other string) bool { return strings.EqualFold(other, tag) })
}

// ClientSpace is what a download client says it holds: its torrents and the
// room left on its disk.
type ClientSpace struct {
	// FreeBytes is the room left where the client saves; negative when the
	// client did not say.
	FreeBytes int64
	Torrents  []ClientTorrent
}

// CleanupSkip says why a group of torrents stays.
type CleanupSkip string

// The reasons a group stays, in the order they are looked at.
const (
	// CleanupSkipCrossSeedOnly: every torrent of the group is marked as a
	// cross-seed; its base is gone or elsewhere.
	CleanupSkipCrossSeedOnly CleanupSkip = "cross_seed_only"
	// CleanupSkipIncomplete: the base is not fully downloaded.
	CleanupSkipIncomplete CleanupSkip = "incomplete"
	// CleanupSkipPendingImport: a torrent of the group is a grab of sorraa
	// that is not in the library yet.
	CleanupSkipPendingImport CleanupSkip = "pending_import"
	// CleanupSkipKept: a torrent of the group carries a protecting tag.
	CleanupSkipKept CleanupSkip = "kept"
	// CleanupSkipCategory: the base is in a category the rule leaves alone.
	CleanupSkipCategory CleanupSkip = "category"
	// CleanupSkipRecent: the base completed less than MinAge ago.
	CleanupSkipRecent CleanupSkip = "recent"
	// CleanupSkipActive: the base transferred something less than
	// MinInactive ago.
	CleanupSkipActive CleanupSkip = "active"
	// CleanupSkipNotNeeded: the target was reached before this group.
	CleanupSkipNotNeeded CleanupSkip = "not_needed"
)

// CleanupItem is a group of torrents that go together.
type CleanupItem struct {
	Base       ClientTorrent
	CrossSeeds []ClientTorrent
	// Freed is the room the group gives back: its files are shared, so the
	// size of the base.
	Freed int64
}

// Hashes returns the info hashes of the group, the base first.
func (i CleanupItem) Hashes() []string {
	hashes := make([]string, 0, 1+len(i.CrossSeeds))
	hashes = append(hashes, i.Base.Hash)
	for _, seed := range i.CrossSeeds {
		hashes = append(hashes, seed.Hash)
	}

	return hashes
}

// CleanupPlan is what a rule decides.
type CleanupPlan struct {
	// FreeBytes, BelowBytes and TargetBytes are the room left, the room that
	// triggers and the room to make.
	FreeBytes   int64
	BelowBytes  int64
	TargetBytes int64
	// Triggered tells that the room left is below the threshold.
	Triggered bool
	// Items are the groups to remove, the first one first.
	Items []CleanupItem
	// Freed is the room the items give back.
	Freed int64
	// Reached tells that the target is reached once they are removed.
	Reached bool
	// Skipped counts the groups that stay, by reason.
	Skipped map[CleanupSkip]int
}

// group is torrents that seed the same files.
type group struct {
	base    ClientTorrent
	hasBase bool
	seeds   []ClientTorrent
	all     []ClientTorrent
}

// Triggers reports whether the room left on the client is short enough for
// the rule to make room.
func (r CleanupRule) Triggers(free int64) bool {
	return free < int64(r.FreeBelowGB)*bytesPerGB
}

// PlanCleanup decides which torrents a rule removes. free is the room left
// on the client; protected holds the info hashes (lower case) of grabs not
// in the library yet. It is a pure function of its arguments.
func PlanCleanup(rule CleanupRule, free int64, torrents []ClientTorrent, protected map[string]bool, now time.Time) CleanupPlan {
	plan := CleanupPlan{
		FreeBytes:   free,
		BelowBytes:  int64(rule.FreeBelowGB) * bytesPerGB,
		TargetBytes: int64(rule.FreeTargetGB) * bytesPerGB,
		Skipped:     map[CleanupSkip]int{},
	}
	if !rule.Triggers(free) {
		return plan
	}
	plan.Triggered = true

	var candidates []group
	for _, g := range groupTorrents(rule, torrents) {
		if reason := skipReason(rule, g, protected, now); reason != "" {
			plan.Skipped[reason]++

			continue
		}
		candidates = append(candidates, g)
	}
	slices.SortFunc(candidates, func(a, b group) int {
		return cmp.Or(
			a.base.LastActivity.Compare(b.base.LastActivity),
			a.base.CompletedAt.Compare(b.base.CompletedAt),
			cmp.Compare(a.base.Hash, b.base.Hash),
		)
	})

	need := plan.TargetBytes - free
	for _, g := range candidates {
		if plan.Freed >= need {
			plan.Skipped[CleanupSkipNotNeeded]++

			continue
		}
		plan.Items = append(plan.Items, CleanupItem{Base: g.base, CrossSeeds: g.seeds, Freed: g.base.Size})
		plan.Freed += g.base.Size
	}
	plan.Reached = plan.Freed >= need

	return plan
}

// groupTorrents puts together the torrents on the same files: those with the
// same content path, and a cross-seed with any torrent that holds a file of
// the exact size of one of its own, from SharedFileMinBytes: a cross-seed
// linked from another folder, or under other names, is on the files of its
// base (ADR 0065). Torrents not marked as cross-seeds are put together by
// their path only. The base of a group is its oldest torrent without the
// cross-seed tag; the others follow it, the oldest first.
func groupTorrents(rule CleanupRule, torrents []ClientTorrent) []group {
	parent := make([]int, len(torrents))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}

		return parent[i]
	}
	union := func(a, b int) {
		if ra, rb := find(a), find(b); ra != rb {
			parent[max(ra, rb)] = min(ra, rb)
		}
	}

	byPath := map[string]int{}
	bySize := map[int64][]int{}
	for i, torrent := range torrents {
		if key := torrent.ContentPath; key != "" {
			if first, seen := byPath[key]; seen {
				union(first, i)
			} else {
				byPath[key] = i
			}
		}
		for _, file := range torrent.Files {
			if file.Size >= SharedFileMinBytes && !slices.Contains(bySize[file.Size], i) {
				bySize[file.Size] = append(bySize[file.Size], i)
			}
		}
	}
	for _, holders := range bySize {
		seed := slices.IndexFunc(holders, func(i int) bool { return torrents[i].HasTag(rule.CrossSeedTag) })
		if seed < 0 {
			continue
		}
		for _, i := range holders {
			union(holders[seed], i)
		}
	}

	byRoot := map[int]*group{}
	var groups []*group
	for i, torrent := range torrents {
		g := byRoot[find(i)]
		if g == nil {
			g = &group{}
			byRoot[find(i)] = g
			groups = append(groups, g)
		}
		g.all = append(g.all, torrent)
	}

	out := make([]group, 0, len(groups))
	for _, g := range groups {
		slices.SortFunc(g.all, func(a, b ClientTorrent) int {
			return cmp.Or(a.AddedAt.Compare(b.AddedAt), cmp.Compare(a.Hash, b.Hash))
		})
		for _, torrent := range g.all {
			if !g.hasBase && !torrent.HasTag(rule.CrossSeedTag) {
				g.base, g.hasBase = torrent, true

				continue
			}
			g.seeds = append(g.seeds, torrent)
		}
		out = append(out, *g)
	}

	return out
}

// skipReason says why a group stays; empty when it is a candidate.
func skipReason(rule CleanupRule, g group, protected map[string]bool, now time.Time) CleanupSkip {
	switch {
	case !g.hasBase:
		return CleanupSkipCrossSeedOnly
	case !g.base.Complete:
		return CleanupSkipIncomplete
	}
	for _, torrent := range g.all {
		if protected[strings.ToLower(torrent.Hash)] {
			return CleanupSkipPendingImport
		}
	}
	for _, torrent := range g.all {
		for _, tag := range rule.KeepTags {
			if torrent.HasTag(tag) {
				return CleanupSkipKept
			}
		}
	}

	switch {
	case len(rule.Categories) > 0 && !slices.ContainsFunc(rule.Categories, func(category string) bool {
		return strings.EqualFold(category, g.base.Category)
	}):
		return CleanupSkipCategory
	case now.Sub(g.base.CompletedAt) < time.Duration(rule.MinAgeHours)*time.Hour:
		return CleanupSkipRecent
	case now.Sub(g.base.LastActivity) < time.Duration(rule.MinInactiveHours)*time.Hour:
		return CleanupSkipActive
	}

	return ""
}

// CleanupRunItem is one group a run removed, or would have removed.
type CleanupRunItem struct {
	Name       string
	Size       int64
	Hashes     []string
	CrossSeeds int
}

// CleanupRun is the record of one run of a rule.
type CleanupRun struct {
	ID     int64
	RuleID int64
	RanAt  time.Time
	// DryRun tells that nothing was removed.
	DryRun    bool
	Triggered bool
	FreeBytes int64
	// TargetBytes is the room the run was to make; FreedBytes, the room the
	// removed torrents gave back.
	TargetBytes int64
	FreedBytes  int64
	Reached     bool
	Items       []CleanupRunItem
	// Error says why a run could not remove what it chose; empty when it
	// could.
	Error string
}
