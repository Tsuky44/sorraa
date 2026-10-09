package store_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestEventsAreTheHistoryOfAMedia(t *testing.T) {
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
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	record := func(event core.Event) {
		t.Helper()

		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatalf("RecordEvent() error = %v", err)
		}
	}
	grabbed := core.Event{
		MediaID: film.ID, UnitID: film.Units[0].ID, Kind: core.EventGrabbed, ReleaseName: "The.Matrix.1999.1080p-GRP",
		Indexer: "Tracker", DownloadClient: "qBit", At: at,
	}
	imported := core.Event{
		MediaID: film.ID, UnitID: film.Units[0].ID, Kind: core.EventImported, ReleaseName: "The.Matrix.1999.1080p-GRP",
		Quality: core.QualityBluray1080p, Message: "The Matrix (1999)/The Matrix (1999).mkv", At: at.Add(time.Hour),
	}
	searched := core.Event{MediaID: show.ID, Kind: core.EventSearched, Message: "nothing accepted", At: at.Add(2 * time.Hour)}
	record(grabbed)
	record(imported)
	record(searched)
	// An event about a media that is gone is dropped without failing.
	record(core.Event{MediaID: 4242, Kind: core.EventGrabbed, At: at})

	all, err := s.Events(ctx, 0, 0, 10)
	if err != nil || len(all) != 3 {
		t.Fatalf("Events() = %+v, %v; want the three, latest first", all, err)
	}
	searched.ID, searched.MediaTitle = all[0].ID, "Breaking Bad"
	imported.ID, imported.MediaTitle = all[1].ID, "The Matrix"
	grabbed.ID, grabbed.MediaTitle = all[2].ID, "The Matrix"
	if !reflect.DeepEqual(all, []core.Event{searched, imported, grabbed}) {
		t.Errorf("Events() = %+v\nwant %+v", all, []core.Event{searched, imported, grabbed})
	}
	if ofFilm, err := s.Events(ctx, film.ID, 0, 10); err != nil || !reflect.DeepEqual(ofFilm, []core.Event{imported, grabbed}) {
		t.Errorf("Events(film) = %+v, %v; want its two events", ofFilm, err)
	}
	if page, err := s.Events(ctx, 0, imported.ID, 1); err != nil || !reflect.DeepEqual(page, []core.Event{grabbed}) {
		t.Errorf("Events(before the import, 1) = %+v, %v; want the grab", page, err)
	}
}
