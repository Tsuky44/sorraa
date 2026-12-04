package core_test

import (
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestAGrabStalledForADayIsStuck(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	stalled := core.Grab{Status: core.GrabStalled, StatusSince: noon}

	for name, tt := range map[string]struct {
		grab core.Grab
		at   time.Time
		want bool
	}{
		"stalled for a day":         {stalled, noon.Add(core.StuckAfter), true},
		"stalled for less":          {stalled, noon.Add(core.StuckAfter - time.Minute), false},
		"downloading for a day":     {core.Grab{Status: core.GrabDownloading, StatusSince: noon}, noon.Add(48 * time.Hour), false},
		"stalled since when unsure": {core.Grab{Status: core.GrabStalled}, noon, false},
	} {
		if got := tt.grab.Stuck(tt.at); got != tt.want {
			t.Errorf("%s: Stuck() = %v, want %v", name, got, tt.want)
		}
	}

	// It becomes stuck once: when the day passes between two looks.
	before := stalled
	before.UpdatedAt = noon.Add(23 * time.Hour)
	if !stalled.BecameStuck(before, noon.Add(25*time.Hour)) {
		t.Error("BecameStuck() across the day = false, want true")
	}
	before.UpdatedAt = noon.Add(25 * time.Hour)
	if stalled.BecameStuck(before, noon.Add(26*time.Hour)) {
		t.Error("BecameStuck() a day and more after = true, want false: it was told already")
	}
	moving := before
	moving.Status = core.GrabDownloading
	if stalled.BecameStuck(moving, noon.Add(26*time.Hour)) {
		t.Error("BecameStuck() of a grab that just stalled = true, want false")
	}
}

func TestStuckGrabsHoldTheirUnitOnlyAtTheirLimit(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	now := noon.Add(48 * time.Hour)
	stuck := func(id, unit int64) core.Grab {
		return core.Grab{ID: id, UnitID: unit, VersionID: 1, Status: core.GrabStalled, StatusSince: noon}
	}
	ids := func(grabs []core.Grab) []int64 {
		var out []int64
		for _, grab := range grabs {
			out = append(out, grab.ID)
		}

		return out
	}
	moving := core.Grab{ID: 9, UnitID: 7, VersionID: 1, Status: core.GrabDownloading, StatusSince: noon}
	otherVersion := stuck(8, 5)
	otherVersion.VersionID = 2

	// One or two stuck grabs give their unit away; a moving one keeps its.
	if got := ids(core.Holding([]core.Grab{stuck(1, 5), stuck(2, 5), moving, otherVersion}, now)); len(got) != 1 || got[0] != 9 {
		t.Errorf("Holding(two stuck) = %v, want the moving grab only", got)
	}
	// Three hold it again, the grab of another version left out of their count.
	three := []core.Grab{stuck(1, 5), stuck(2, 5), stuck(3, 5), otherVersion}
	if got := ids(core.Holding(three, now)); len(got) != 3 {
		t.Errorf("Holding(three stuck) = %v, want the three", got)
	}
	if count, relaunched := core.StuckFor(three, 5, 1, now); count != 3 || relaunched {
		t.Errorf("StuckFor() = %d, %v; want 3, not relaunched", count, relaunched)
	}
	// Until their user relaunched one.
	three[2].RelaunchedAt = now
	if got := ids(core.Holding(three, now)); len(got) != 0 {
		t.Errorf("Holding(three stuck, one relaunched) = %v, want none", got)
	}
}
