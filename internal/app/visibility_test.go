package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

var visibilityNow = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestConcludeKeepsTheReleaseClosestToBeingTaken(t *testing.T) {
	t.Parallel()
	found := func(name string, decision core.Decision) app.FoundRelease {
		return app.FoundRelease{Release: core.Release{Name: name}, Indexer: "Tracker", Decision: decision}
	}
	wrongTitle := core.Decision{Rejections: []core.Rejection{{Reason: core.RejectWrongTitle}}}
	notBetter := core.Decision{Rejections: []core.Rejection{{Reason: core.RejectNotAnUpgrade}, {Reason: core.RejectFormatScoreTooLow}}}
	cutoff := core.Decision{Rejections: []core.Rejection{{Reason: core.RejectCutoffMet}}}

	nothing := app.Conclude(app.ReleaseSearch{})
	if nothing.Outcome != core.OutcomeNothingFound || nothing.Candidate != nil || nothing.Releases != 0 {
		t.Errorf("Conclude(no release) = %+v; want nothing found", nothing)
	}

	// The first of the search is the one to prefer, which says nothing of
	// how close the others are.
	rejected := app.Conclude(app.ReleaseSearch{Releases: []app.FoundRelease{
		found("Wrong.Title.1080p", wrongTitle), found("Right.Title.720p", notBetter), found("Right.Title.480p", cutoff),
	}})
	if rejected.Outcome != core.OutcomeRejected || rejected.Releases != 3 || rejected.Candidate == nil || rejected.Candidate.ReleaseName != "Right.Title.480p" {
		t.Errorf("Conclude(all refused) = %+v; want the release with the fewest reasons against it", rejected)
	}

	accepted := app.Conclude(app.ReleaseSearch{Releases: []app.FoundRelease{
		found("Right.Title.1080p", core.Decision{Accepted: true}), found("Right.Title.720p", cutoff),
	}})
	if accepted.Outcome != core.OutcomeAccepted || accepted.Candidate == nil || accepted.Candidate.ReleaseName != "Right.Title.1080p" || accepted.Candidate.Indexer != "Tracker" {
		t.Errorf("Conclude(one accepted) = %+v; want it accepted, with the release taken", accepted)
	}
}

type heldStore struct {
	files []core.HeldUnit
}

func (h *heldStore) MissingUnits(context.Context, core.WantedFilter, time.Time, int64, int64, int) ([]core.WantedUnit, error) {
	return nil, nil
}

func (h *heldStore) HeldUnits(_ context.Context, _ core.WantedFilter, after int64, limit int) ([]core.HeldUnit, error) {
	var out []core.HeldUnit
	for _, file := range h.files {
		if file.FileID > after && len(out) < limit {
			out = append(out, file)
		}
	}

	return out, nil
}

type profiles []core.QualityProfile

func (p profiles) List(context.Context) ([]core.QualityProfile, error) { return p, nil }

func TestCutoffUnmetKeepsTheFilesBelowTheCutoffOfTheirProfile(t *testing.T) {
	t.Parallel()
	hd := core.QualityProfile{
		ID: 1, Qualities: []core.Quality{core.QualityBluray1080p, core.QualityWebDL720p, core.QualityDVD}, Cutoff: core.QualityWebDL720p, UpgradesAllowed: true,
	}
	frozen := core.QualityProfile{ID: 2, Qualities: []core.Quality{core.QualityBluray1080p, core.QualityDVD}, Cutoff: core.QualityBluray1080p}

	held := func(file int64, profile int64, quality core.Quality) core.HeldUnit {
		return core.HeldUnit{FileID: file, WantedUnit: core.WantedUnit{MediaID: file, UnitID: file, QualityProfileID: profile, Held: quality}}
	}
	store := &heldStore{files: []core.HeldUnit{
		held(1, 1, core.QualityBluray1080p), // above the cutoff
		held(2, 1, core.QualityDVD),         // below
		held(3, 1, core.QualityWebDL720p),   // at the cutoff
		held(4, 2, core.QualityDVD),         // below, but nothing can replace it
		held(5, 9, core.QualityDVD),         // a profile that is gone
		held(6, 1, core.QualityDVD),         // below
	}}
	wanted := app.NewWanted(store, profiles{hd, frozen}, func() time.Time { return visibilityNow })

	page, err := wanted.CutoffUnmet(context.Background(), app.WantedQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, unit := range page.Items {
		ids = append(ids, unit.UnitID)
	}
	if !slices.Equal(ids, []int64{2, 4, 6}) || page.Next != "" {
		t.Fatalf("CutoffUnmet() = %v, next %q; want the files 2, 4 and 6 and no next page", ids, page.Next)
	}
	if first := page.Items[0]; first.Cutoff != core.QualityWebDL720p || !first.UpgradesAllowed || first.Held != core.QualityDVD {
		t.Errorf("first unit = %+v; want the cutoff and that upgrades are allowed", first)
	}
	if page.Items[1].UpgradesAllowed {
		t.Errorf("unit 4 = %+v; want upgrades not allowed", page.Items[1])
	}

	// A page of two stops after the second and continues after it.
	page, err = wanted.CutoffUnmet(context.Background(), app.WantedQuery{Limit: 2})
	if err != nil || len(page.Items) != 2 || page.Next == "" {
		t.Fatalf("CutoffUnmet(limit 2) = %+v, %v; want two units and a cursor", page, err)
	}
	page, err = wanted.CutoffUnmet(context.Background(), app.WantedQuery{Limit: 2, After: page.Next})
	if err != nil || len(page.Items) != 1 || page.Items[0].UnitID != 6 || page.Next != "" {
		t.Errorf("CutoffUnmet(second page) = %+v, %v; want the file 6, the last", page, err)
	}

	if _, err := wanted.CutoffUnmet(context.Background(), app.WantedQuery{After: "garbage"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("CutoffUnmet(bad cursor) error = %v, want ErrInvalid", err)
	}
	if _, err := wanted.CutoffUnmet(context.Background(), app.WantedQuery{Limit: 1000}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("CutoffUnmet(limit 1000) error = %v, want ErrInvalid", err)
	}
}

// healthStore is a HealthStore in memory.
type healthStore struct {
	issues []core.HealthIssue
	events []core.Event
}

func (h *healthStore) HealthIssues(context.Context) ([]core.HealthIssue, error) {
	return slices.Clone(h.issues), nil
}

func (h *healthStore) ReplaceHealthIssues(_ context.Context, issues []core.HealthIssue) error {
	h.issues = slices.Clone(issues)

	return nil
}

func (h *healthStore) RecordEvent(_ context.Context, event core.Event) error {
	h.events = append(h.events, event)

	return nil
}

// scriptedCheck reports the issues it is given.
type scriptedCheck struct {
	issues []core.HealthIssue
	err    error
}

func (c *scriptedCheck) Check(context.Context, map[string]core.HealthIssue) ([]core.HealthIssue, error) {
	return c.issues, c.err
}

func TestHealthTellsWhenItGetsWorseAndWhenItIsMended(t *testing.T) {
	t.Parallel()
	now := visibilityNow
	clock := func() time.Time { return now }
	store := &healthStore{}
	check := &scriptedCheck{}
	health := app.NewHealth(store, []app.HealthCheck{check}, clock, discard())
	ctx := context.Background()

	indexer := core.HealthIssue{
		Code: core.HealthIndexerFailing, Severity: core.HealthError, Detail: "unreachable",
		Subject: core.HealthSubject{Kind: core.SubjectIndexer, ID: 1, Name: "Tracker"},
	}
	orphans := core.HealthIssue{Code: core.HealthFilesOrphaned, Severity: core.HealthInfo, Subject: core.HealthSubject{Kind: core.SubjectRootFolder, ID: 1, Name: "/media"}}

	// Information alone is not a change of health.
	check.issues = []core.HealthIssue{orphans}
	if got, err := health.Check(ctx); err != nil || got.Status != core.HealthOK || len(store.events) != 0 {
		t.Fatalf("Check(info) = %+v, %v, events %+v; want healthy, nothing told", got, err, store.events)
	}

	// A problem appears: told once.
	check.issues = []core.HealthIssue{orphans, indexer}
	got, err := health.Check(ctx)
	if err != nil || got.Status != core.HealthDegraded || !got.CheckedAt.Equal(now) {
		t.Fatalf("Check(problem) = %+v, %v; want degraded", got, err)
	}
	if len(store.events) != 1 || store.events[0].Kind != core.EventHealthDegraded || store.events[0].MediaID != 0 ||
		store.events[0].Message != "indexer_failing (Tracker)" {
		t.Fatalf("events = %+v; want one health_degraded naming the indexer, about no media", store.events)
	}

	// It lasts: not told again, and it keeps the day it began.
	now = now.Add(time.Hour)
	if got, err = health.Check(ctx); err != nil || len(store.events) != 1 {
		t.Fatalf("Check(same problem) = %+v, %v, events %+v; want nothing new told", got, err, store.events)
	}
	for _, issue := range got.Issues {
		if issue.Code == core.HealthIndexerFailing && !issue.Since.Equal(visibilityNow) {
			t.Errorf("the problem is since %v, want the first sighting %v", issue.Since, visibilityNow)
		}
	}
	if current, err := health.Current(ctx); err != nil || current.Status != core.HealthDegraded || len(current.Issues) != 2 {
		t.Errorf("Current() = %+v, %v; want what the check left", current, err)
	}

	// A second problem is told; a check that cannot run changes nothing.
	otherIndexer := indexer
	otherIndexer.Subject = core.HealthSubject{Kind: core.SubjectIndexer, ID: 2, Name: "Other"}
	check.issues = []core.HealthIssue{indexer, otherIndexer}
	if _, err = health.Check(ctx); err != nil || len(store.events) != 2 || store.events[1].Message != "indexer_failing (Other)" {
		t.Fatalf("Check(second problem) error = %v, events %+v; want it told alone", err, store.events)
	}
	check.err = errors.New("the database is gone")
	if _, err = health.Check(ctx); err == nil || len(store.events) != 2 || len(store.issues) != 2 {
		t.Fatalf("Check(failing check) error = %v, events %+v, issues %+v; want an error and nothing changed", err, store.events, store.issues)
	}
	check.err = nil

	// Mended.
	check.issues = nil
	if got, err = health.Check(ctx); err != nil || got.Status != core.HealthOK {
		t.Fatalf("Check(mended) = %+v, %v; want healthy", got, err)
	}
	if len(store.events) != 3 || store.events[2].Kind != core.EventHealthRestored {
		t.Errorf("events = %+v; want a health_restored last", store.events)
	}
	if err = health.CheckJob(ctx, ""); err != nil || len(store.events) != 3 {
		t.Errorf("CheckJob() error = %v, events %+v; want nothing new while healthy", err, store.events)
	}
}

type indexerList []app.IndexerStatus

func (l indexerList) List(context.Context) ([]app.IndexerStatus, error) { return l, nil }

type outcomes map[int64]app.IndexerOutcome

func (o outcomes) Last(id int64) (app.IndexerOutcome, bool) {
	outcome, asked := o[id]

	return outcome, asked
}

func TestIndexerCheckBlamesTheIndexersThatFailed(t *testing.T) {
	t.Parallel()
	status := func(id int64, name string, enabled bool) app.IndexerStatus {
		return app.IndexerStatus{Indexer: core.Indexer{ID: id, Name: name, Enabled: enabled}}
	}
	codes := func(issues []core.HealthIssue) []string {
		var out []string
		for _, issue := range issues {
			out = append(out, string(issue.Code)+"/"+issue.Subject.Name)
		}

		return out
	}
	ctx := context.Background()

	list := indexerList{
		status(1, "Fine", true), status(2, "Down", true), status(3, "Limited", true), status(4, "Unasked", true),
		status(5, "Unasked and known to fail", true), status(6, "Off", false),
	}
	known := core.HealthIssue{
		Code: core.HealthIndexerFailing, Severity: core.HealthError, Subject: core.HealthSubject{Kind: core.SubjectIndexer, ID: 5, Name: "Unasked and known to fail"},
	}
	check := app.IndexerCheck{Indexers: list, Outcomes: outcomes{
		1: {},
		2: {Failure: core.IndexerFailureUnreachable, Detail: "connection refused"},
		3: {Failure: core.IndexerFailureLimited},
		6: {Failure: core.IndexerFailureUnreachable},
	}}
	issues, err := check.Check(ctx, map[string]core.HealthIssue{known.Key(): known})
	if err != nil {
		t.Fatal(err)
	}
	// A limited indexer is waiting, not failing; one not asked since the
	// service started keeps the verdict it had; a disabled one is its
	// administrator's business.
	if want := []string{"indexer_failing/Down", "indexer_failing/Unasked and known to fail"}; !reflect.DeepEqual(codes(issues), want) {
		t.Errorf("Check() = %v, want %v", codes(issues), want)
	}
	if issues[0].Detail != "unreachable: connection refused" || issues[0].Severity != core.HealthError {
		t.Errorf("the failing indexer = %+v; want the reason and an error", issues[0])
	}

	none, err := app.IndexerCheck{Indexers: indexerList{status(6, "Off", false)}, Outcomes: outcomes{}}.Check(ctx, nil)
	if err != nil || len(none) != 1 || none[0].Code != core.HealthNoIndexer || none[0].Severity != core.HealthWarning {
		t.Errorf("Check(no indexer enabled) = %+v, %v; want the warning that none is", none, err)
	}
}

type clients struct {
	list     []core.DownloadClient
	outcomes map[int64]app.DownloadClientTest
	errs     map[int64]error
}

func (c clients) List(context.Context) ([]core.DownloadClient, error) { return c.list, nil }

func (c clients) Test(_ context.Context, id int64) (app.DownloadClientTest, error) {
	return c.outcomes[id], c.errs[id]
}

func TestDownloadClientCheckBlamesTheClientsThatCannotBeReached(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	check := app.DownloadClientCheck{Clients: clients{
		list: []core.DownloadClient{
			{ID: 1, Name: "Up", Enabled: true},
			{ID: 2, Name: "Refused", Enabled: true},
			{ID: 3, Name: "Gone", Enabled: true},
			{ID: 4, Name: "Off", Enabled: false},
		},
		outcomes: map[int64]app.DownloadClientTest{2: {Failure: core.DownloadClientFailureUnauthorized, Detail: "bad password"}},
		errs:     map[int64]error{3: errors.New("store closed")},
	}}
	issues, err := check.Check(ctx, nil)
	if err != nil || len(issues) != 2 {
		t.Fatalf("Check() = %+v, %v; want the two clients that cannot be used", issues, err)
	}
	if issues[0].Subject.Name != "Refused" || issues[0].Code != core.HealthDownloadClientUnreachable || !strings.Contains(issues[0].Detail, "unauthorized") ||
		issues[1].Subject.Name != "Gone" {
		t.Errorf("issues = %+v; want Refused (unauthorized) then Gone", issues)
	}

	none, err := app.DownloadClientCheck{Clients: clients{list: []core.DownloadClient{{ID: 4, Enabled: false}}}}.Check(ctx, nil)
	if err != nil || len(none) != 1 || none[0].Code != core.HealthNoDownloadClient {
		t.Errorf("Check(no client enabled) = %+v, %v; want the warning that none is", none, err)
	}
}

type folderList []core.RootFolder

func (f folderList) List(context.Context) ([]core.RootFolder, error) { return f, nil }

type disks struct {
	missing map[string]bool
	space   map[string]int64
}

func (d disks) IsDir(path string) (bool, error) { return !d.missing[path], nil }

func (d disks) Free(path string) (int64, error) { return d.space[path], nil }

func TestRootFolderCheckLooksAtTheFolderAndItsDisk(t *testing.T) {
	t.Parallel()
	const gib = 1 << 30

	check := app.RootFolderCheck{
		Folders: folderList{{ID: 1, Path: "/gone"}, {ID: 2, Path: "/full"}, {ID: 3, Path: "/fine"}},
		Disks: disks{
			missing: map[string]bool{"/gone": true},
			space:   map[string]int64{"/full": 2 * gib, "/fine": 300 * gib},
		},
	}
	issues, err := check.Check(context.Background(), nil)
	if err != nil || len(issues) != 2 {
		t.Fatalf("Check() = %+v, %v; want the lost folder and the full one", issues, err)
	}
	if issues[0].Code != core.HealthRootFolderUnreachable || issues[0].Severity != core.HealthError || issues[0].Subject.Name != "/gone" ||
		issues[1].Code != core.HealthRootFolderLowSpace || issues[1].Severity != core.HealthWarning || issues[1].Subject.Name != "/full" {
		t.Errorf("issues = %+v; want /gone as an error then /full as a warning", issues)
	}
}

type fileIndex map[int64][]string

func (f fileIndex) MediaFilePaths(_ context.Context, root, after int64, limit int) ([]string, int64, error) {
	all := f[root]
	if int(after) >= len(all) {
		return nil, after, nil
	}
	page := all[after:min(len(all), int(after)+limit)]

	return page, after + int64(len(page)), nil
}

type fileDisk struct {
	present map[string]bool
	videos  map[string][]string
}

func (d fileDisk) Exists(path string) (bool, error) { return d.present[path], nil }

func (d fileDisk) VideoFiles(root string, _ int) ([]string, bool, error) {
	return d.videos[root], false, nil
}

func TestFilesCheckComparesTheLibraryWithTheDisk(t *testing.T) {
	t.Parallel()
	now := visibilityNow
	root := t.TempDir()

	check := &app.FilesCheck{
		Folders: folderList{{ID: 1, Path: root}},
		Index:   fileIndex{1: {"A/a.mkv", "B/b.mkv", "C/c.mkv"}},
		Disk: fileDisk{
			present: map[string]bool{filepath.Join(root, "A", "a.mkv"): true},
			videos:  map[string][]string{root: {"A/a.mkv", "Strays/loose.mkv", "strays/Other.mkv"}},
		},
		Now: func() time.Time { return now },
	}

	issues, err := check.Check(context.Background(), nil)
	if err != nil || len(issues) != 2 {
		t.Fatalf("Check() = %+v, %v; want files missing and files orphaned", issues, err)
	}
	missing, orphans := issues[0], issues[1]
	if missing.Code != core.HealthFilesMissing || missing.Severity != core.HealthWarning || !strings.Contains(missing.Detail, "2 files") ||
		!strings.Contains(missing.Detail, "B/b.mkv") {
		t.Errorf("missing = %+v; want a warning about the two files gone", missing)
	}
	if orphans.Code != core.HealthFilesOrphaned || orphans.Severity != core.HealthInfo || !strings.Contains(orphans.Detail, "2 videos") {
		t.Errorf("orphans = %+v; want information about the two videos nobody holds", orphans)
	}

	// Between two looks, what the last one found stands.
	now = now.Add(10 * time.Minute)
	previous := map[string]core.HealthIssue{missing.Key(): missing, orphans.Key(): orphans}
	kept, err := check.Check(context.Background(), previous)
	if err != nil || len(kept) != 2 {
		t.Errorf("Check() ten minutes later = %+v, %v; want the same two issues without looking again", kept, err)
	}
}

func TestIndexerCheckSaysWhichIndexersAreLeftAlone(t *testing.T) {
	t.Parallel()

	list := indexerList{{Indexer: core.Indexer{ID: 1, Name: "Busy", Enabled: true}, LimitedUntil: visibilityNow.Add(time.Hour)}}
	check := app.IndexerCheck{Indexers: list, Outcomes: outcomes{1: {Failure: core.IndexerFailureLimited}}, Now: func() time.Time { return visibilityNow }}
	issues, err := check.Check(context.Background(), nil)
	if err != nil || len(issues) != 1 || issues[0].Code != core.HealthIndexerPaused || issues[0].Severity != core.HealthInfo {
		t.Fatalf("Check() = %+v, %v; want information that the indexer is paused, not a problem", issues, err)
	}
	if core.NewHealth(issues, visibilityNow).Status != core.HealthOK {
		t.Error("a paused indexer degrades the installation, want healthy")
	}
}

type whyStore struct {
	searches map[int64]core.UnitSearch
	queued   time.Time
}

func (w whyStore) SaveUnitDecision(context.Context, core.UnitDecision) error { return nil }

func (w whyStore) UnitDecision(context.Context, int64, int64) (core.UnitDecision, error) {
	return core.UnitDecision{}, core.ErrDecisionNotFound
}

func (w whyStore) QueuedJobAt(context.Context, string, string) (time.Time, bool, error) {
	return w.queued, !w.queued.IsZero(), nil
}

func (w whyStore) UnitSearches(context.Context, int64) (map[int64]core.UnitSearch, error) {
	return w.searches, nil
}

type oneMedia core.Media

func (m oneMedia) Media(context.Context, int64) (core.Media, error) { return core.Media(m), nil }

func TestWhyTakesTheEarlierOfTheActiveSearchAndTheQueuedOne(t *testing.T) {
	t.Parallel()
	media := oneMedia{ID: 1, Monitored: true, Units: []core.Unit{{ID: 7, Kind: core.UnitKindMovie, Monitored: true, Status: core.UnitStatusMissing}}}
	later, sooner := visibilityNow.Add(6*time.Hour), visibilityNow.Add(time.Hour)

	for name, tt := range map[string]struct {
		store whyStore
		want  time.Time
		tries int
	}{
		"nothing known":        {whyStore{}, time.Time{}, 0},
		"only the active one":  {whyStore{searches: map[int64]core.UnitSearch{7: {UnitID: 7, Attempts: 3, NextAt: later}}}, later, 3},
		"only the queued one":  {whyStore{queued: sooner}, sooner, 0},
		"the queued is sooner": {whyStore{searches: map[int64]core.UnitSearch{7: {UnitID: 7, Attempts: 2, NextAt: later}}, queued: sooner}, sooner, 2},
		"the active is sooner": {whyStore{searches: map[int64]core.UnitSearch{7: {UnitID: 7, NextAt: sooner}}, queued: later}, sooner, 0},
	} {
		decisions := app.NewDecisions(nil, tt.store, media, func() time.Time { return visibilityNow }, discard())
		why, err := decisions.Why(context.Background(), 1, 7)
		if err != nil || !why.NextAttempt.Equal(tt.want) || why.Attempts != tt.tries || why.Decision != nil {
			t.Errorf("%s: Why() = %+v, %v; want next attempt %v after %d tries", name, why, err, tt.want, tt.tries)
		}
	}
}
