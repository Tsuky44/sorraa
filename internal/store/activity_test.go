package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestTheHistoryIsNarrowedByTheCriteriaOfTheActivity(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 26, 14, 45, 0, 0, time.UTC)
	record := func(event core.Event) int64 {
		t.Helper()
		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatalf("RecordEvent() error = %v", err)
		}
		events, err := s.Events(ctx, 0, 0, 1)
		if err != nil || len(events) != 1 {
			t.Fatalf("Events() = %v, %v", events, err)
		}

		return events[0].ID
	}
	taken := record(core.Event{
		MediaID: show.ID, Kind: core.EventGrabbed, ReleaseName: "Breaking.Bad.S03E236.VOF.1080p-BYOR", Indexer: "ALPHA", DownloadClient: "Qbittorrent", At: at,
	})
	given := record(core.Event{
		MediaID: show.ID, Kind: core.EventDownloadFailed, ReleaseName: "Breaking.Bad.S03E236.VOF.1080p-BYOR", Indexer: "ALPHA",
		DownloadClient: "Qbittorrent", Message: "marked as failed by the user", At: at.Add(3 * time.Hour),
	})
	again := record(core.Event{
		MediaID: show.ID, Kind: core.EventGrabbed, ReleaseName: "Breaking.Bad.S03E236.FRENCH.1080p-BYOR", Indexer: "BRAVO", DownloadClient: "Qbittorrent",
		At: at.Add(4 * time.Hour),
	})
	missed := record(core.Event{
		MediaID: film.ID, Kind: core.EventImportFailed, ReleaseName: "The.Matrix.1999.1080p-GRP", Indexer: "ALPHA",
		Message: `nothing at "/data/Matrix.mkv": add a path mapping`, At: at.Add(5 * time.Hour),
	})
	ids := func(events []core.Event) []int64 {
		out := make([]int64, 0, len(events))
		for _, event := range events {
			out = append(out, event.ID)
		}

		return out
	}

	for _, tc := range []struct {
		name     string
		mediaID  int64
		criteria core.ActivityCriteria
		want     []int64
		kinds    map[core.EventKind]int
	}{
		{
			name: "nothing keeps all", want: []int64{missed, again, given, taken},
			kinds: map[core.EventKind]int{core.EventGrabbed: 2, core.EventDownloadFailed: 1, core.EventImportFailed: 1},
		},
		{
			name: "the failures", criteria: core.ActivityCriteria{EventKinds: []core.EventKind{core.EventDownloadFailed, core.EventImportFailed}},
			want:  []int64{missed, given},
			kinds: map[core.EventKind]int{core.EventGrabbed: 2, core.EventDownloadFailed: 1, core.EventImportFailed: 1},
		},
		{
			name: "one indexer, its counts", criteria: core.ActivityCriteria{Indexers: []string{"ALPHA"}}, want: []int64{missed, given, taken},
			kinds: map[core.EventKind]int{core.EventGrabbed: 1, core.EventDownloadFailed: 1, core.EventImportFailed: 1},
		},
		{
			name: "the search reads the release whatever the case", criteria: core.ActivityCriteria{Search: " s03e236 "},
			want: []int64{again, given, taken}, kinds: map[core.EventKind]int{core.EventGrabbed: 2, core.EventDownloadFailed: 1},
		},
		{
			name: "the search reads the message", criteria: core.ActivityCriteria{Search: "path mapping"}, want: []int64{missed},
			kinds: map[core.EventKind]int{core.EventImportFailed: 1},
		},
		{
			name: "the search reads the title", criteria: core.ActivityCriteria{Search: "matrix"}, want: []int64{missed},
			kinds: map[core.EventKind]int{core.EventImportFailed: 1},
		},
		{
			name: "series only", criteria: core.ActivityCriteria{MediaKind: core.MediaKindSeries}, want: []int64{again, given, taken},
			kinds: map[core.EventKind]int{core.EventGrabbed: 2, core.EventDownloadFailed: 1},
		},
		{
			name: "a client the film's event has not", criteria: core.ActivityCriteria{DownloadClients: []string{"Qbittorrent"}},
			want: []int64{again, given, taken}, kinds: map[core.EventKind]int{core.EventGrabbed: 2, core.EventDownloadFailed: 1},
		},
		{
			name: "a window of time", criteria: core.ActivityCriteria{Since: at.Add(3 * time.Hour), Until: at.Add(5 * time.Hour)},
			want: []int64{again, given}, kinds: map[core.EventKind]int{core.EventGrabbed: 1, core.EventDownloadFailed: 1},
		},
		{
			name: "one media", mediaID: film.ID, want: []int64{missed}, kinds: map[core.EventKind]int{core.EventImportFailed: 1},
		},
		{
			name: "nothing meets them all", criteria: core.ActivityCriteria{Indexers: []string{"BRAVO"}, EventKinds: []core.EventKind{core.EventDownloadFailed}},
			want: []int64{}, kinds: map[core.EventKind]int{core.EventGrabbed: 1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			selection := core.ActivitySelection{MediaID: tc.mediaID, Criteria: tc.criteria}
			events, err := s.FindEvents(ctx, selection, 0, 10)
			if err != nil || !reflect.DeepEqual(ids(events), tc.want) {
				t.Errorf("FindEvents() = %v, %v; want %v", ids(events), err, tc.want)
			}
			kinds, err := s.CountEventKinds(ctx, selection)
			if err != nil || !reflect.DeepEqual(kinds, tc.kinds) {
				t.Errorf("CountEventKinds() = %v, %v; want %v", kinds, err, tc.kinds)
			}
		})
	}

	// The criteria hold through the pages.
	failures := core.ActivitySelection{Criteria: core.ActivityCriteria{Indexers: []string{"ALPHA"}}}
	if page, err := s.FindEvents(ctx, failures, missed, 1); err != nil || !reflect.DeepEqual(ids(page), []int64{given}) {
		t.Errorf("FindEvents(after the first, 1) = %v, %v; want the give-up", ids(page), err)
	}
}

func TestGrabsAreNarrowedToTheQueueOrTheEnded(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "Twisters"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 26, 21, 39, 0, 0, time.UTC)
	grab := func(name, indexer string, status core.GrabStatus, message string) int64 {
		t.Helper()
		made, err := s.CreateGrab(ctx, core.Grab{
			MediaID: film.ID, VersionID: film.Versions[0].ID, IndexerID: 1, Indexer: indexer, DownloadClientID: 2, DownloadClient: "Qbittorrent",
			ReleaseName: name, GUID: "guid-" + name, Protocol: core.DownloadTorrent, Size: 1 << 30, DownloadID: "id-" + name,
			Status: core.GrabSent, GrabbedAt: at,
		})
		if err != nil {
			t.Fatalf("CreateGrab(%s) error = %v", name, err)
		}
		made.Status, made.Message = status, message
		if err := s.UpdateGrabState(ctx, made); err != nil {
			t.Fatalf("UpdateGrabState(%s) error = %v", name, err)
		}

		return made.ID
	}
	stalled := grab("Twisters.2024.2160p-Neostark", "ALPHA", core.GrabStalled, "")
	downloading := grab("Twisters.2024.1080p-QTZ", "BRAVO", core.GrabDownloading, "")
	unplaced := grab("Twisters.2024.720p-GRP", "ALPHA", core.GrabImportFailed, "add a path mapping")
	failed := grab("Twisters.2024.480p-GRP", "ALPHA", core.GrabFailed, "marked as failed by the user")
	ids := func(grabs []core.Grab) []int64 {
		out := make([]int64, 0, len(grabs))
		for _, grab := range grabs {
			out = append(out, grab.ID)
		}

		return out
	}

	for _, tc := range []struct {
		name      string
		selection core.ActivitySelection
		want      []int64
		statuses  map[core.GrabStatus]int
	}{
		{
			name: "the queue", selection: core.ActivitySelection{Active: true}, want: []int64{downloading, stalled},
			statuses: map[core.GrabStatus]int{core.GrabStalled: 1, core.GrabDownloading: 1},
		},
		{
			name: "the stalled of the queue", selection: core.ActivitySelection{Active: true, Criteria: core.ActivityCriteria{GrabStatuses: []core.GrabStatus{core.GrabStalled}}},
			want: []int64{stalled}, statuses: map[core.GrabStatus]int{core.GrabStalled: 1, core.GrabDownloading: 1},
		},
		{
			name: "the ended", selection: core.ActivitySelection{Ended: true}, want: []int64{failed, unplaced},
			statuses: map[core.GrabStatus]int{core.GrabFailed: 1, core.GrabImportFailed: 1},
		},
		{
			name: "the ended by their message", selection: core.ActivitySelection{Ended: true, Criteria: core.ActivityCriteria{Search: "PATH MAPPING"}},
			want: []int64{unplaced}, statuses: map[core.GrabStatus]int{core.GrabImportFailed: 1},
		},
		{
			name: "one indexer anywhere", selection: core.ActivitySelection{Criteria: core.ActivityCriteria{Indexers: []string{"BRAVO"}}},
			want: []int64{downloading}, statuses: map[core.GrabStatus]int{core.GrabDownloading: 1},
		},
		{
			name: "nothing grabbed later", selection: core.ActivitySelection{Criteria: core.ActivityCriteria{Since: at.Add(time.Minute)}},
			want: []int64{}, statuses: map[core.GrabStatus]int{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			grabs, err := s.FindGrabs(ctx, tc.selection, 0, 10)
			if err != nil || !reflect.DeepEqual(ids(grabs), tc.want) {
				t.Errorf("FindGrabs() = %v, %v; want %v", ids(grabs), err, tc.want)
			}
			statuses, err := s.CountGrabStatuses(ctx, tc.selection)
			if err != nil || !reflect.DeepEqual(statuses, tc.statuses) {
				t.Errorf("CountGrabStatuses() = %v, %v; want %v", statuses, err, tc.statuses)
			}
		})
	}
}

func TestTheBlocklistIsNarrowedAndCounted(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "Ant-Man"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 26, 17, 52, 0, 0, time.UTC)
	for _, blocked := range []core.BlockedRelease{
		{MediaID: film.ID, ReleaseName: "Ant.Man.2015.1080p-QTZ", Indexer: "ALPHA", Reason: "marked as failed by the user", BlockedAt: at},
		{MediaID: show.ID, ReleaseName: "Breaking.Bad.S01-GRP", Indexer: "BRAVO", Reason: "stalled", BlockedAt: at.Add(time.Hour)},
	} {
		if err := s.BlockRelease(ctx, blocked); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name     string
		criteria core.ActivityCriteria
		want     []string
	}{
		{name: "all", want: []string{"Breaking.Bad.S01-GRP", "Ant.Man.2015.1080p-QTZ"}},
		{name: "by the reason", criteria: core.ActivityCriteria{Search: "Failed"}, want: []string{"Ant.Man.2015.1080p-QTZ"}},
		{name: "by indexer", criteria: core.ActivityCriteria{Indexers: []string{"BRAVO"}}, want: []string{"Breaking.Bad.S01-GRP"}},
		{name: "films", criteria: core.ActivityCriteria{MediaKind: core.MediaKindMovie}, want: []string{"Ant.Man.2015.1080p-QTZ"}},
		{name: "blocked before", criteria: core.ActivityCriteria{Until: at.Add(time.Minute)}, want: []string{"Ant.Man.2015.1080p-QTZ"}},
	} {
		selection := core.ActivitySelection{Criteria: tc.criteria}
		blocked, err := s.FindBlockedReleases(ctx, selection, 0, 10)
		names := make([]string, 0, len(blocked))
		for _, release := range blocked {
			names = append(names, release.ReleaseName)
		}
		if err != nil || !reflect.DeepEqual(names, tc.want) {
			t.Errorf("%s: FindBlockedReleases() = %v, %v; want %v", tc.name, names, err, tc.want)
		}
		if count, err := s.CountBlockedReleases(ctx, selection); err != nil || count != len(tc.want) {
			t.Errorf("%s: CountBlockedReleases() = %d, %v; want %d", tc.name, count, err, len(tc.want))
		}
	}
}

func TestActivityFiltersAreNamedOncePerTab(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	failures := core.ActivityFilter{
		Tab: core.ActivityHistory, Name: "Échecs sur ALPHA",
		Criteria: core.ActivityCriteria{
			Search: "VOF", EventKinds: []core.EventKind{core.EventDownloadFailed, core.EventImportFailed}, MediaKind: core.MediaKindMovie,
			Indexers: []string{"ALPHA"}, DownloadClients: []string{"Qbittorrent"}, Since: since, WithinDays: 7,
		},
	}
	saved, err := s.AddActivityFilter(ctx, failures)
	if err != nil || saved.ID == 0 {
		t.Fatalf("AddActivityFilter() = %+v, %v; want an id", saved, err)
	}
	// The same name, whatever the case, is taken within its tab only.
	if _, err := s.AddActivityFilter(ctx, core.ActivityFilter{Tab: core.ActivityHistory, Name: "ÉCHECS SUR alpha"}); !errors.Is(err, core.ErrActivityFilterExists) {
		t.Errorf("AddActivityFilter(same name, same tab) error = %v, want %v", err, core.ErrActivityFilterExists)
	}
	stalled := core.ActivityFilter{
		Tab: core.ActivityQueue, Name: "échecs sur alpha", Criteria: core.ActivityCriteria{GrabStatuses: []core.GrabStatus{core.GrabStalled}},
	}
	stalled, err = s.AddActivityFilter(ctx, stalled)
	if err != nil {
		t.Fatalf("AddActivityFilter(same name, other tab) error = %v", err)
	}

	if history, err := s.ListActivityFilters(ctx, core.ActivityHistory); err != nil || !reflect.DeepEqual(history, []core.ActivityFilter{saved}) {
		t.Errorf("ListActivityFilters(history) = %+v, %v\nwant %+v", history, err, saved)
	}
	if all, err := s.ListActivityFilters(ctx, ""); err != nil || !reflect.DeepEqual(all, []core.ActivityFilter{saved, stalled}) {
		t.Errorf("ListActivityFilters() = %+v, %v; want both, by tab", all, err)
	}

	stalled.Name = "Bloquées"
	if _, err := s.ReplaceActivityFilter(ctx, stalled); err != nil {
		t.Errorf("ReplaceActivityFilter() error = %v", err)
	}
	if _, err := s.ReplaceActivityFilter(ctx, core.ActivityFilter{ID: 4242, Tab: core.ActivityQueue, Name: "x"}); !errors.Is(err, core.ErrActivityFilterNotFound) {
		t.Errorf("ReplaceActivityFilter(unknown) error = %v, want %v", err, core.ErrActivityFilterNotFound)
	}
	if err := s.RemoveActivityFilter(ctx, saved.ID); err != nil {
		t.Errorf("RemoveActivityFilter() error = %v", err)
	}
	if err := s.RemoveActivityFilter(ctx, saved.ID); !errors.Is(err, core.ErrActivityFilterNotFound) {
		t.Errorf("RemoveActivityFilter(again) error = %v, want %v", err, core.ErrActivityFilterNotFound)
	}
	if all, err := s.ListActivityFilters(ctx, ""); err != nil || !reflect.DeepEqual(all, []core.ActivityFilter{stalled}) {
		t.Errorf("ListActivityFilters() after the changes = %+v, %v; want the renamed one", all, err)
	}
}
