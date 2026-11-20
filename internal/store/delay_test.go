package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestReleaseSightingsLastUntilAGrab(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	version := show.Versions[0].ID
	unit := func(kind core.UnitKind, season, episode int) int64 {
		t.Helper()

		for _, u := range show.Units {
			if u.Kind == kind && u.SeasonNumber == season && (kind == core.UnitKindSeason || u.EpisodeNumber == episode) {
				return u.ID
			}
		}
		t.Fatalf("no %s %d/%d", kind, season, episode)

		return 0
	}
	season1, pilot, second := unit(core.UnitKindSeason, 1, 0), unit(core.UnitKindEpisode, 1, 1), unit(core.UnitKindEpisode, 1, 2)
	other := unit(core.UnitKindEpisode, 2, 1)

	sight := func(unitID int64, at time.Time) time.Time {
		t.Helper()

		got, err := s.SightReleases(ctx, []core.ReleaseSighting{{MediaID: show.ID, UnitID: unitID, VersionID: version, SeenAt: at}})
		if err != nil || len(got) != 1 {
			t.Fatalf("SightReleases() = %+v, %v", got, err)
		}

		return got[0].SeenAt
	}

	// The first sighting is kept; an earlier one replaces it.
	if got := sight(pilot, noon); !got.Equal(noon) {
		t.Errorf("first sighting = %v, want %v", got, noon)
	}
	if got := sight(pilot, noon.Add(5*time.Hour)); !got.Equal(noon) {
		t.Errorf("a later sighting = %v, want the first one kept: %v", got, noon)
	}
	if got := sight(pilot, noon.Add(-time.Hour)); !got.Equal(noon.Add(-time.Hour)) {
		t.Errorf("an earlier sighting = %v, want it kept: %v", got, noon.Add(-time.Hour))
	}

	// A grab of the season forgets its episodes, not those of another
	// season.
	sight(second, noon)
	sight(other, noon)
	grab := func(unitID int64) {
		t.Helper()

		_, err := s.CreateGrab(ctx, core.Grab{
			MediaID: show.ID, UnitID: unitID, VersionID: version, Indexer: "Tracker", DownloadClient: "qBit", ReleaseName: "x",
			Protocol: core.DownloadTorrent, DownloadID: "ffff", Status: core.GrabSent, GrabbedAt: noon,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	grab(season1)
	later := noon.Add(48 * time.Hour)
	if got := sight(pilot, later); !got.Equal(later) {
		t.Errorf("sighting of an episode after its season was grabbed = %v, want a new start %v", got, later)
	}
	if got := sight(other, later); !got.Equal(noon) {
		t.Errorf("sighting of an episode of another season = %v, want it kept: %v", got, noon)
	}

	// A grab of the episode itself, then of the whole media.
	grab(pilot)
	if got := sight(pilot, later.Add(time.Hour)); !got.Equal(later.Add(time.Hour)) {
		t.Errorf("sighting after the episode was grabbed = %v, want a new start", got)
	}
	grab(0)
	if got := sight(other, later); !got.Equal(later) {
		t.Errorf("sighting after the whole media was grabbed = %v, want a new start", got)
	}

	if _, err := s.SightReleases(ctx, []core.ReleaseSighting{{MediaID: 4242, UnitID: 4242, VersionID: 4242, SeenAt: noon}}); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("SightReleases(unknown media) error = %v, want %v", err, core.ErrMediaNotFound)
	}
}
