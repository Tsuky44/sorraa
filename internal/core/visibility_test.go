package core_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestDecisionDistanceTellsHowCloseAReleaseIsToBeingTaken(t *testing.T) {
	t.Parallel()
	reject := func(reasons ...core.RejectionReason) core.Decision {
		var decision core.Decision
		for _, reason := range reasons {
			decision.Rejections = append(decision.Rejections, core.Rejection{Reason: reason})
		}

		return decision
	}

	for name, tt := range map[string]struct {
		decision core.Decision
		want     int
	}{
		"accepted":                         {core.Decision{Accepted: true}, 0},
		"one reason":                       {reject(core.RejectNotAnUpgrade), 1},
		"two reasons":                      {reject(core.RejectNotAnUpgrade, core.RejectFormatScoreTooLow), 2},
		"another title is far":             {reject(core.RejectWrongTitle), 10},
		"another title and a year are far": {reject(core.RejectWrongTitle, core.RejectWrongYear), 20},
	} {
		if got := tt.decision.Distance(); got != tt.want {
			t.Errorf("%s: Distance() = %d, want %d", name, got, tt.want)
		}
	}
	// A release of the right title with two reasons against it is closer
	// than one of another title.
	if reject(core.RejectCutoffMet, core.RejectFormatScoreTooLow).Distance() >= reject(core.RejectWrongTitle).Distance() {
		t.Error("two ordinary reasons are farther than a wrong title, want closer")
	}
}

func TestHealthIsDegradedByWhatIsMoreThanInformative(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	issue := func(code core.HealthCode, severity core.HealthSeverity, id int64) core.HealthIssue {
		return core.HealthIssue{Code: code, Severity: severity, Subject: core.HealthSubject{Kind: core.SubjectRootFolder, ID: id}}
	}
	orphans := issue(core.HealthFilesOrphaned, core.HealthInfo, 1)
	low := issue(core.HealthRootFolderLowSpace, core.HealthWarning, 1)
	gone := issue(core.HealthRootFolderUnreachable, core.HealthError, 2)

	if health := core.NewHealth(nil, at); health.Status != core.HealthOK || health.Issues == nil || len(health.Issues) != 0 {
		t.Errorf("NewHealth(nothing) = %+v; want healthy with an empty list", health)
	}
	if health := core.NewHealth([]core.HealthIssue{orphans}, at); health.Status != core.HealthOK {
		t.Errorf("NewHealth(info) status = %q; want healthy: information does not degrade", health.Status)
	}
	health := core.NewHealth([]core.HealthIssue{orphans, low, gone}, at)
	if health.Status != core.HealthDegraded || !health.CheckedAt.Equal(at) {
		t.Errorf("NewHealth(all) = %+v; want degraded at the time of the check", health)
	}
	if want := []core.HealthIssue{gone, low, orphans}; !reflect.DeepEqual(health.Issues, want) {
		t.Errorf("NewHealth(all).Issues = %+v\nwant the most severe first: %+v", health.Issues, want)
	}
}

func TestDiffHealthFindsWhatGotWorseAndWhatWasMended(t *testing.T) {
	t.Parallel()
	indexer := core.HealthIssue{Code: core.HealthIndexerFailing, Severity: core.HealthError, Subject: core.HealthSubject{Kind: core.SubjectIndexer, ID: 1}}
	otherIndexer := core.HealthIssue{Code: core.HealthIndexerFailing, Severity: core.HealthError, Subject: core.HealthSubject{Kind: core.SubjectIndexer, ID: 2}}
	orphans := core.HealthIssue{Code: core.HealthFilesOrphaned, Severity: core.HealthInfo, Subject: core.HealthSubject{Kind: core.SubjectRootFolder, ID: 1}}

	for name, tt := range map[string]struct {
		previous, current []core.HealthIssue
		want              core.HealthChange
	}{
		"nothing wrong":                   {nil, nil, core.HealthChange{}},
		"a problem appears":               {nil, []core.HealthIssue{indexer}, core.HealthChange{Opened: []core.HealthIssue{indexer}}},
		"the same problem lasts":          {[]core.HealthIssue{indexer}, []core.HealthIssue{indexer}, core.HealthChange{}},
		"a second problem appears":        {[]core.HealthIssue{indexer}, []core.HealthIssue{indexer, otherIndexer}, core.HealthChange{Opened: []core.HealthIssue{otherIndexer}}},
		"one of two problems goes":        {[]core.HealthIssue{indexer, otherIndexer}, []core.HealthIssue{indexer}, core.HealthChange{}},
		"everything is mended":            {[]core.HealthIssue{indexer}, nil, core.HealthChange{Restored: true}},
		"only information is left":        {[]core.HealthIssue{indexer}, []core.HealthIssue{orphans}, core.HealthChange{Restored: true}},
		"information appears":             {nil, []core.HealthIssue{orphans}, core.HealthChange{}},
		"information goes":                {[]core.HealthIssue{orphans}, nil, core.HealthChange{}},
		"a problem came with information": {[]core.HealthIssue{orphans}, []core.HealthIssue{orphans, indexer}, core.HealthChange{Opened: []core.HealthIssue{indexer}}},
	} {
		if got := core.DiffHealth(tt.previous, tt.current); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: DiffHealth() = %+v, want %+v", name, got, tt.want)
		}
	}
}

func TestLowDiskSpace(t *testing.T) {
	t.Parallel()
	const gib = 1 << 30

	for name, tt := range map[string]struct {
		free, total uint64
		want        bool
	}{
		"plenty of a small disk":     {100 * gib, 200 * gib, false},
		"under 5 GiB of a small one": {4 * gib, 100 * gib, true},
		"5% of a mid-size disk":      {49 * gib, 1000 * gib, true},
		"a large disk with 60 GiB":   {60 * gib, 4000 * gib, false},
		"a large disk with 40 GiB":   {40 * gib, 4000 * gib, true},
		"a tiny disk, mostly free":   {3 * gib, 4 * gib, true},
		"a disk of unknown size":     {10 * gib, 0, false},
	} {
		if got := core.LowDiskSpace(tt.free, tt.total); got != tt.want {
			t.Errorf("%s: LowDiskSpace(%d GiB of %d GiB) = %v, want %v", name, tt.free/gib, tt.total/gib, got, tt.want)
		}
	}
}

func TestHealthEventsAreEventsAWebhookCanBeGiven(t *testing.T) {
	t.Parallel()

	for _, kind := range []core.EventKind{core.EventHealthDegraded, core.EventHealthRestored} {
		if !kind.Valid() {
			t.Errorf("%q is not a valid event kind for a webhook", kind)
		}
	}
}
