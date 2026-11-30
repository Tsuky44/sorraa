package core_test

import (
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestCopyMeter(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	const mb = int64(1 << 20)
	at := func(seconds float64) time.Time { return start.Add(time.Duration(seconds * float64(time.Second))) }

	tests := []struct {
		name  string
		marks func(*core.CopyMeter)
		now   float64
		speed int64
		pace  int64
	}{
		{"nothing told", func(*core.CopyMeter) {}, 5, 0, 0},
		{"a single mark says no speed", func(m *core.CopyMeter) { m.Mark(at(0), 0) }, 5, 0, 0},
		{"a steady copy", func(m *core.CopyMeter) {
			for s := range 121 {
				m.Mark(at(float64(s)), int64(s)*20*mb)
			}
		}, 120, 20 * mb, 20 * mb},
		{"a copy that slows down is fast over the minute, slow over ten seconds", func(m *core.CopyMeter) {
			written := int64(0)
			for s := range 61 {
				m.Mark(at(float64(s)), written)
				if s < 50 {
					written += 60 * mb
				} else {
					written += 6 * mb
				}
			}
		}, 60, 6 * mb, 51 * mb},
		{"a copy that stopped has no speed ten seconds on", func(m *core.CopyMeter) {
			for s := range 11 {
				m.Mark(at(float64(s)), int64(s)*20*mb)
			}
		}, 25, 0, 8 * mb},
		{"marks close together are one", func(m *core.CopyMeter) {
			for i := range 1001 {
				m.Mark(at(float64(i)/100), int64(i)*mb)
			}
		}, 10, 100 * mb, 100 * mb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var meter core.CopyMeter
			tt.marks(&meter)
			if got := int64(meter.Rate(at(tt.now), core.SpeedWindow)); !within(got, tt.speed) {
				t.Errorf("speed = %d, want %d", got, tt.speed)
			}
			if got := int64(meter.Rate(at(tt.now), core.PaceWindow)); !within(got, tt.pace) {
				t.Errorf("pace = %d, want %d", got, tt.pace)
			}
		})
	}
}

// within tells two speeds no more than 2 % apart.
func within(got, want int64) bool {
	return max(got-want, want-got) <= want/50
}
