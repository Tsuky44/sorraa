package core_test

import (
	"slices"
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

func TestTheMessageOfARemovalOfTidyFindings(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 16, 23, 0, 0, 0, time.UTC)
	running := core.LibraryTidyNotification(core.LibraryTidySummary{
		StartedAt: started, Running: true, Done: 2, Total: 21, Deleted: 2, Replaced: 2, BytesFreed: 3 << 30,
		Left: 11 * time.Minute, Titles: []string{"Game of Thrones"},
	}, core.LanguageFrench)
	if running.Headline != "Ménage de la bibliothèque · 9 %" || running.Tone != core.ToneDelete || running.Body != "" ||
		!strings.Contains(running.Progress, "2 / 21 éléments") || !strings.Contains(running.Progress, "11 min") {
		t.Errorf("running = %+v, want the share, the items and the time left", running)
	}
	want := []core.MessageField{
		{Name: "Supprimés", Value: "2"},
		{Name: "Remplacés", Value: "2 (Game of Thrones)"},
		{Name: "Espace libéré", Value: "3,0 Go"},
		{Name: "Destination", Value: "Corbeille"},
	}
	if !slices.Equal(running.Fields, want) {
		t.Errorf("fields = %+v, want %+v", running.Fields, want)
	}

	done := core.LibraryTidyNotification(core.LibraryTidySummary{
		StartedAt: started, Permanent: true, Done: 21, Total: 21, Deleted: 20, Failed: 1, BytesFreed: 512 << 20,
		Elapsed: 90 * time.Second, Failures: []string{"film.sample.mkv"},
	}, core.LanguageEnglish)
	if done.Headline != "Library tidied" || done.Body != "20 items removed, 1 failed, 512 MB freed" || done.Progress != "" ||
		!slices.Contains(done.Fields, core.MessageField{Name: "Failures", Value: "1 (film.sample.mkv)"}) ||
		!slices.Contains(done.Fields, core.MessageField{Name: "Destination", Value: "Deleted for good"}) ||
		done.Fields[len(done.Fields)-1] != (core.MessageField{Name: "Time taken", Value: "1 min 30 s"}) {
		t.Errorf("done = %+v, want what the removal came to", done)
	}
	if done.LiveKey != running.LiveKey || done.LiveKey == "" {
		t.Errorf("live keys = %q and %q, want one removal followed by one message", running.LiveKey, done.LiveKey)
	}
	stopped := core.LibraryTidyNotification(core.LibraryTidySummary{StartedAt: started, Stopped: true, Done: 3, Total: 9, Deleted: 3}, core.LanguageEnglish)
	if stopped.Headline != "Tidying stopped" || slices.ContainsFunc(stopped.Fields, func(f core.MessageField) bool { return f.Name == "Replaced" }) {
		t.Errorf("stopped = %+v, want stopped and no replacement named", stopped)
	}
}

func TestTheMessageOfAnImportOfExistingFolders(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 16, 22, 30, 0, 0, time.UTC)
	summary := core.ExistingImportSummary{StartedAt: started, Running: true}
	summary.AddTitle("L'Attaque des Titans", 60)
	summary.AddTitle("Black Mirror", 12)
	summary.AddTitle("L'Attaque des Titans", 28)
	for range 80 {
		summary.AddQuality("Bluray-1080p")
	}
	for range 12 {
		summary.AddQuality("WEBDL-1080p")
	}
	summary.Titles, summary.Created, summary.Files, summary.Skipped, summary.Bytes = 2, 1, 100, 3, 150<<30

	running := core.ExistingImportNotification(summary, core.LanguageFrench)
	if running.Headline != "Import de l’existant en cours" || running.Tone != core.ToneImport || running.Body != "" ||
		running.Progress != "2 titres · 100 fichiers jusqu’ici" {
		t.Errorf("running = %+v, want the titles and files so far", running)
	}
	want := []core.MessageField{
		{Name: "Titres", Value: "2 (L'Attaque des Titans : 88, Black Mirror : 12)"},
		{Name: "Nouveaux dans la bibliothèque", Value: "1"},
		{Name: "Fichiers", Value: "100"},
		{Name: "Taille", Value: "150 Go"},
		{Name: "Qualités", Value: "Bluray-1080p ×80, WEBDL-1080p ×12"},
		{Name: "Fichiers ignorés", Value: "3"},
	}
	if !slices.Equal(running.Fields, want) {
		t.Errorf("fields = %+v, want %+v", running.Fields, want)
	}

	summary.Running, summary.Elapsed, summary.Titles = false, 3*time.Minute, 7
	done := core.ExistingImportNotification(summary, core.LanguageEnglish)
	if done.Headline != "Existing folders imported" || done.Body != "100 files added to 7 titles" || done.Progress != "" ||
		done.Fields[0] != (core.MessageField{Name: "Titles", Value: "7 (L'Attaque des Titans: 88, Black Mirror: 12, +5)"}) ||
		done.Fields[len(done.Fields)-1] != (core.MessageField{Name: "Time taken", Value: "3 min 00 s"}) {
		t.Errorf("done = %+v, want what the import came to", done)
	}
	if done.LiveKey != running.LiveKey || done.LiveKey == "" {
		t.Errorf("live keys = %q and %q, want one import followed by one message", running.LiveKey, done.LiveKey)
	}
}
