package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func TestTheHistoryCountsOnItsFirstPageAndReadsTheDaysAtItsClock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	now := time.Date(2026, 11, 26, 22, 0, 0, 0, time.UTC)
	media, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, now)
	if err != nil {
		t.Fatal(err)
	}
	film, err := db.CreateMedia(ctx, media)
	if err != nil {
		t.Fatal(err)
	}
	// Two failures today, a grab ten days ago.
	for _, event := range []core.Event{
		{MediaID: film.ID, Kind: core.EventGrabbed, ReleaseName: "The.Matrix.1999-OLD", At: now.AddDate(0, 0, -10)},
		{MediaID: film.ID, Kind: core.EventDownloadFailed, ReleaseName: "The.Matrix.1999-A", At: now.Add(-2 * time.Hour)},
		{MediaID: film.ID, Kind: core.EventImportFailed, ReleaseName: "The.Matrix.1999-B", At: now.Add(-time.Hour)},
	} {
		if err := db.RecordEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	history := app.NewHistory(db, func() time.Time { return now })

	week := core.ActivityCriteria{WithinDays: 7, EventKinds: []core.EventKind{core.EventImportFailed}}
	first, err := history.List(ctx, app.EventQuery{Criteria: week, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	wantKinds := map[core.EventKind]int{core.EventDownloadFailed: 1, core.EventImportFailed: 1}
	if !first.Counted || first.Total != 1 || !reflect.DeepEqual(first.Kinds, wantKinds) || len(first.Items) != 1 {
		t.Errorf("first page = %+v; want the import failure, a total of 1 and both failures of the week counted", first)
	}
	// The kinds asked for add up to the total; nothing asked counts all.
	if all, err := history.List(ctx, app.EventQuery{}); err != nil || all.Total != 3 {
		t.Errorf("List() total = %d, %v; want every event", all.Total, err)
	}
	if twoKinds, err := history.List(ctx, app.EventQuery{Criteria: core.ActivityCriteria{
		EventKinds: []core.EventKind{core.EventGrabbed, core.EventImportFailed},
	}, Limit: 1}); err != nil || twoKinds.Total != 2 || twoKinds.NextBeforeID == 0 {
		t.Errorf("List(two kinds, 1) = %+v, %v; want a total of 2 and a next page", twoKinds, err)
	}

	// A next page goes on without counting again.
	all, err := history.List(ctx, app.EventQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	next, err := history.List(ctx, app.EventQuery{BeforeID: all.NextBeforeID, Limit: 1})
	if err != nil || next.Counted || next.Kinds != nil || len(next.Items) != 1 {
		t.Errorf("next page = %+v, %v; want one event and no counts", next, err)
	}

	if _, err := history.List(ctx, app.EventQuery{Criteria: core.ActivityCriteria{GrabStatuses: []core.GrabStatus{core.GrabStalled}}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("List(a status) error = %v, want ErrInvalid: the history keeps kinds of event", err)
	}
}

func TestActivityFiltersFitTheirTab(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	filters := app.NewActivityFilters(db)

	stalled := core.ActivityCriteria{GrabStatuses: []core.GrabStatus{core.GrabStalled}}
	saved, err := filters.Add(ctx, core.ActivityQueue, "Bloquées", stalled)
	if err != nil || saved.ID == 0 {
		t.Fatalf("Add() = %+v, %v", saved, err)
	}
	if _, err := filters.Add(ctx, core.ActivityHistory, "Bloquées", stalled); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Add(a status to the history) error = %v, want ErrInvalid", err)
	}
	if _, err := filters.Replace(ctx, saved.ID, core.ActivityBlocklist, "Bloquées", stalled); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Replace(into the blocklist) error = %v, want ErrInvalid", err)
	}
	if _, err := filters.List(ctx, "calendar"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("List(unknown tab) error = %v, want ErrInvalid", err)
	}
	if listed, err := filters.List(ctx, core.ActivityQueue); err != nil || !reflect.DeepEqual(listed, []core.ActivityFilter{saved}) {
		t.Errorf("List(queue) = %+v, %v; want the saved filter", listed, err)
	}
}
