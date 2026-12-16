package core_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestTheMessageOfARenameOfTheLibrary(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	running := core.LibraryRenameNotification(core.LibraryRenameSummary{
		StartedAt: started, Running: true, Done: 1250, Total: 3772, Renamed: 1249, Failed: 1, Movies: 800, Series: 12, Episodes: 449,
		Left: 25 * time.Minute, Failures: []string{"Alien"},
	}, core.LanguageEnglish)
	if running.Headline != "Renaming the library · 33 %" || running.Tone != core.ToneRename || running.Body != "" ||
		!strings.Contains(running.Progress, "1250 / 3772 files") || !strings.Contains(running.Progress, "25 min left") {
		t.Errorf("running = %+v, want the share, the files and the time left", running)
	}
	if len(running.Fields) != 4 || running.Fields[0] != (core.MessageField{Name: "Movies", Value: "800"}) ||
		running.Fields[3] != (core.MessageField{Name: "Failures", Value: "1 (Alien)"}) {
		t.Errorf("fields = %+v, want movies, series, episodes and failures", running.Fields)
	}

	stopped := core.LibraryRenameNotification(core.LibraryRenameSummary{
		StartedAt: started, Stopped: true, Done: 10, Total: 30, Renamed: 10, Movies: 10, Elapsed: 2 * time.Hour,
	}, core.LanguageEnglish)
	if stopped.Headline != "Rename stopped" || stopped.Body != "10 files renamed" || stopped.Progress != "" ||
		stopped.Fields[len(stopped.Fields)-1] != (core.MessageField{Name: "Time taken", Value: "2 h 00 min"}) {
		t.Errorf("stopped = %+v, want what was renamed before the stop and the time it took", stopped)
	}
	if stopped.LiveKey != running.LiveKey || stopped.LiveKey == "" {
		t.Errorf("live keys = %q and %q, want one rename followed by one message", running.LiveKey, stopped.LiveKey)
	}
}
