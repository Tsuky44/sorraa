package core

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestActivityCriteriaRefuseWhatNarrowsNothing(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	many := make([]string, 51)
	for i := range many {
		many[i] = "Tracker"
	}

	for _, tc := range []struct {
		name     string
		criteria ActivityCriteria
		valid    bool
	}{
		{name: "nothing keeps everything", criteria: ActivityCriteria{}, valid: true},
		{
			name: "every criterion at once",
			criteria: ActivityCriteria{
				Search: "S03E236", EventKinds: []EventKind{EventDownloadFailed, EventImportFailed}, MediaKind: MediaKindSeries,
				Indexers: []string{"ALPHA", "BRAVO"}, DownloadClients: []string{"Qbittorrent"}, Since: noon.Add(-time.Hour), Until: noon,
				WithinDays: 7,
			},
			valid: true,
		},
		{name: "a kind the history does not list", criteria: ActivityCriteria{EventKinds: []EventKind{EventRequestChanged}}},
		{name: "an unknown status", criteria: ActivityCriteria{GrabStatuses: []GrabStatus{"lost"}}},
		{name: "an unknown kind of media", criteria: ActivityCriteria{MediaKind: "book"}},
		{name: "a search too long", criteria: ActivityCriteria{Search: strings.Repeat("a", 201)}},
		{name: "an empty indexer name", criteria: ActivityCriteria{Indexers: []string{""}}},
		{name: "a name with a control character", criteria: ActivityCriteria{DownloadClients: []string{"q\x1fbit"}}},
		{name: "too many indexers", criteria: ActivityCriteria{Indexers: many}},
		{name: "since after until", criteria: ActivityCriteria{Since: noon, Until: noon.Add(-time.Minute)}},
		{name: "negative days", criteria: ActivityCriteria{WithinDays: -1}},
		{name: "a century of days and more", criteria: ActivityCriteria{WithinDays: 36501}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.criteria.Validate()
			if tc.valid && err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
			if !tc.valid && !errors.Is(err, ErrInvalid) {
				t.Errorf("Validate() = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestActivityCriteriaFitTheirTab(t *testing.T) {
	t.Parallel()
	kinds := ActivityCriteria{EventKinds: []EventKind{EventGrabbed}}
	statuses := ActivityCriteria{GrabStatuses: []GrabStatus{GrabStalled}}
	clients := ActivityCriteria{DownloadClients: []string{"Qbittorrent"}}

	for _, tc := range []struct {
		name     string
		tab      ActivityTab
		criteria ActivityCriteria
		valid    bool
	}{
		{name: "the history keeps kinds", tab: ActivityHistory, criteria: kinds, valid: true},
		{name: "the history has no status", tab: ActivityHistory, criteria: statuses},
		{name: "the queue keeps statuses", tab: ActivityQueue, criteria: statuses, valid: true},
		{name: "the queue has no kind of event", tab: ActivityQueue, criteria: kinds},
		{name: "the ended grabs keep clients", tab: ActivityEnded, criteria: clients, valid: true},
		{name: "the blocklist has no client", tab: ActivityBlocklist, criteria: clients},
		{name: "the blocklist has no status", tab: ActivityBlocklist, criteria: statuses},
		{name: "an unknown tab", tab: "calendar", criteria: ActivityCriteria{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.criteria.ValidateFor(tc.tab)
			if tc.valid && err != nil {
				t.Errorf("ValidateFor(%q) = %v, want nil", tc.tab, err)
			}
			if !tc.valid && !errors.Is(err, ErrInvalid) {
				t.Errorf("ValidateFor(%q) = %v, want ErrInvalid", tc.tab, err)
			}
		})
	}
}

func TestActivityCriteriaReadTheLastDaysAtATime(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 22, 0, 0, 0, time.UTC)
	week := now.AddDate(0, 0, -7)

	for _, tc := range []struct {
		name     string
		criteria ActivityCriteria
		since    time.Time
	}{
		{name: "no days, no bound", criteria: ActivityCriteria{}},
		{name: "the last days start a week ago", criteria: ActivityCriteria{WithinDays: 7}, since: week},
		{name: "a later since wins", criteria: ActivityCriteria{WithinDays: 7, Since: now.Add(-time.Hour)}, since: now.Add(-time.Hour)},
		{name: "an earlier since gives way", criteria: ActivityCriteria{WithinDays: 7, Since: week.Add(-time.Hour)}, since: week},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			at := tc.criteria.At(now)
			if !at.Since.Equal(tc.since) || at.WithinDays != 0 {
				t.Errorf("At() = since %v, days %d; want since %v, days 0", at.Since, at.WithinDays, tc.since)
			}
		})
	}
}

func TestActivityFilterIsNamedAndFitsItsTab(t *testing.T) {
	t.Parallel()
	failures := ActivityCriteria{EventKinds: []EventKind{EventDownloadFailed}, Indexers: []string{"ALPHA"}}

	filter, err := NewActivityFilter(ActivityHistory, "  Échecs sur ALPHA ", failures)
	if err != nil || filter.Name != "Échecs sur ALPHA" || filter.Tab != ActivityHistory {
		t.Errorf("NewActivityFilter() = %+v, %v; want the name trimmed", filter, err)
	}
	for _, tc := range []struct {
		name string
		tab  ActivityTab
		text string
	}{
		{name: "no name", tab: ActivityHistory, text: "  "},
		{name: "a name too long", tab: ActivityHistory, text: strings.Repeat("é", 101)},
		{name: "criteria of another tab", tab: ActivityQueue, text: "Échecs"},
	} {
		if _, err := NewActivityFilter(tc.tab, tc.text, failures); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: NewActivityFilter() = %v, want ErrInvalid", tc.name, err)
		}
	}
}
