package app_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/store"
)

// seasonsGroup is the episode group streaming platforms split Blue Box by:
// episodes 26 to 34 of the one season TMDb airs are its season 2.
const seasonsGroup = "6ac230bc8528f5c94746ac93"

// addBlueBox adds the series under a root folder, in the aired order, with
// the file of its episode 30 where an import in that order put it.
func addBlueBox(t *testing.T, db *store.Store) (core.Media, core.RootFolder, string) {
	t.Helper()
	ctx := context.Background()
	rootDir := t.TempDir()
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindSeries}})
	if err != nil {
		t.Fatal(err)
	}

	meta := core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 207347, Title: "Blue Box", OriginalTitle: "Ao no Hako",
		ReleaseDate: time.Date(2024, 10, 3, 0, 0, 0, 0, time.UTC),
	}
	season := core.SeasonMetadata{Number: 1}
	group := core.EpisodeGroup{ID: seasonsGroup, Name: "Seasons"}
	for episode := 1; episode <= 34; episode++ {
		season.Episodes = append(season.Episodes, core.EpisodeMetadata{Number: episode, Title: "Chapter"})
		mapping := core.EpisodeMapping{GroupSeason: 1, GroupEpisode: episode, Season: 1, Episode: episode}
		if episode > 25 {
			mapping.GroupSeason, mapping.GroupEpisode = 2, episode-25
		}
		group.Entries = append(group.Entries, mapping)
	}
	meta.Seasons = []core.SeasonMetadata{season}
	meta.EpisodeGroups = []core.EpisodeGroup{group}
	media, err := core.NewMedia(meta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	media.Versions[0].RootFolderID = root.ID
	media, err = db.CreateMedia(ctx, media)
	if err != nil {
		t.Fatal(err)
	}

	var thirtieth core.Unit
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && unit.EpisodeNumber == 30 {
			thirtieth = unit
		}
	}
	path := "Blue Box (2024)/Season 01/Blue Box - S01E30 - Chapter WEB-DL-1080p.mkv"
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: media.ID, UnitID: thirtieth.ID, VersionID: media.Versions[0].ID,
		RootFolderID: root.ID, Path: path, Size: 100, Quality: core.QualityWebDL1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(rootDir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("episode"), 0o600); err != nil {
		t.Fatal(err)
	}

	return media, root, path
}

func TestAChangeOfEpisodeOrderProposesTheRenamingAndIsAnnounced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newWebhooks(t)
	media, root, path := addBlueBox(t, f.db)
	renamer := app.NewLibraryRenamer(f.db, fileops.Dirs{}, fileops.New(f.db, time.Now), nil, discardLogger()).WithEvents(f.db, time.Now)
	preview := func() app.RenameReport {
		t.Helper()
		report, err := renamer.Run(ctx, app.RenameRequest{MediaID: media.ID})
		if err != nil {
			t.Fatalf("Run(preview) error = %v", err)
		}

		return report
	}

	if report := preview(); len(report.Items) != 0 {
		t.Fatalf("preview in the aired order = %+v, want nothing to rename: S01E30 is its name", report.Items)
	}

	if err := f.db.SetEpisodeOrder(ctx, media.ID, seasonsGroup); err != nil {
		t.Fatal(err)
	}
	want := "Blue Box (2024)/Season 02/Blue Box - S02E05 - Chapter WEB-DL-1080p.mkv"
	report := preview()
	if len(report.Items) != 1 || report.Items[0].From != path || report.Items[0].To != want || report.Items[0].Status != app.RenameReady {
		t.Fatalf("preview after the change of order = %+v, want %q ready to become %q", report.Items, path, want)
	}
	if _, err := os.Stat(filepath.Join(root.Path, filepath.FromSlash(path))); err != nil {
		t.Fatalf("the file moved before the renaming was applied: %v", err)
	}

	hook := f.add(t, core.EventRenamed)
	applied, err := renamer.Run(ctx, app.RenameRequest{MediaID: media.ID, Apply: true})
	if err != nil || applied.Renamed != 1 {
		t.Fatalf("Run(apply) = %+v, %v; want one file renamed", applied, err)
	}
	if _, err := os.Stat(filepath.Join(root.Path, filepath.FromSlash(want))); err != nil {
		t.Errorf("renamed file missing: %v", err)
	}

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 1 || f.receiver.deliveries[0].headers["X-Sorraa-Event"] != "renamed" {
		t.Fatalf("deliveries = %+v, want one renamed event", f.receiver.deliveries)
	}
	var payload app.WebhookPayload
	if err := json.Unmarshal(f.receiver.deliveries[0].body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Media == nil || payload.Media.EpisodeGroupID == nil || *payload.Media.EpisodeGroupID != seasonsGroup {
		t.Errorf("media = %+v, want the episode group it follows", payload.Media)
	}
	if payload.Unit == nil || payload.Unit.Season != 2 || payload.Unit.Episode != 5 {
		t.Errorf("unit = %+v, want S02E05 as its file is named", payload.Unit)
	}
	if payload.Path != want || payload.PreviousPath != path {
		t.Errorf("paths = %q from %q, want %q from %q", payload.Path, payload.PreviousPath, want, path)
	}
	if payload.AbsolutePath != core.AbsolutePath(root.Path, want) || payload.PreviousAbsolutePath != core.AbsolutePath(root.Path, path) {
		t.Errorf("absolute paths = %q from %q", payload.AbsolutePath, payload.PreviousAbsolutePath)
	}
	if len(payload.Renames) != 1 || payload.Renames[0].Path != want || payload.Renames[0].PreviousPath != path ||
		payload.Renames[0].Unit == nil || payload.Renames[0].Unit.Season != 2 || payload.Renames[0].Unit.Episode != 5 {
		t.Errorf("renames = %+v, want the one file moved, as S02E05", payload.Renames)
	}
	if got, _ := f.db.Webhook(ctx, hook.ID); got.LastError != "" {
		t.Errorf("webhook error = %q", got.LastError)
	}

	history, err := f.db.Events(ctx, media.ID, 0, 10)
	if err != nil || len(history) == 0 || history[0].Kind != core.EventRenamed || history[0].Message != want ||
		len(history[0].Renames) != 1 || history[0].Renames[0].From != path || history[0].Renames[0].To != want {
		t.Errorf("history = %+v, %v; want the renaming on top, with the file it moved", history, err)
	}
}

func TestEverySeriesEventAnnouncesItsEpisodeOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newWebhooks(t)
	media, _, path := addBlueBox(t, f.db)
	var thirtieth int64
	for _, u := range media.Units {
		if u.Kind == core.UnitKindEpisode && u.EpisodeNumber == 30 {
			thirtieth = u.ID
		}
	}
	f.add(t)
	f.record(t, core.Event{MediaID: media.ID, UnitID: thirtieth, Kind: core.EventImported, Quality: core.QualityWebDL1080p, Message: path})

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	var payload app.WebhookPayload
	if err := json.Unmarshal(f.receiver.deliveries[0].body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Media == nil || payload.Media.EpisodeGroupID == nil || *payload.Media.EpisodeGroupID != "" {
		t.Errorf("media = %+v, want an empty episodeGroupId: the aired order", payload.Media)
	}
	if payload.Unit == nil || payload.Unit.Season != 1 || payload.Unit.Episode != 30 {
		t.Errorf("unit = %+v, want S01E30 in the aired order", payload.Unit)
	}
	var raw struct {
		Media map[string]any `json:"media"`
	}
	if err := json.Unmarshal(f.receiver.deliveries[0].body, &raw); err != nil {
		t.Fatal(err)
	}
	if got, sent := raw.Media["episodeGroupId"]; !sent || got != "" {
		t.Errorf("episodeGroupId = %v (sent %v), want \"\" sent for a series", got, sent)
	}
}
