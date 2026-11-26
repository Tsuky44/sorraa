package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// refreshStore is fakeStore with what a refresh writes, counted.
type refreshStore struct {
	fakeStore
	updates int
	marks   int
	groups  []core.EpisodeGroup
}

func (f *refreshStore) UpdateMedia(_ context.Context, media core.Media) (core.Media, error) {
	for i := range f.media {
		if f.media[i].ID != media.ID {
			continue
		}
		f.updates++
		for j := range media.Units {
			if media.Units[j].ID == 0 {
				media.Units[j].ID = media.ID*100 + int64(j) + 50
			}
		}
		f.media[i] = media

		return media, nil
	}

	return core.Media{}, core.ErrMediaNotFound
}

func (f *refreshStore) ReplaceEpisodeGroups(_ context.Context, _ int64, groups []core.EpisodeGroup) error {
	f.groups = groups

	return nil
}

func (f *refreshStore) MarkMediaRefreshed(_ context.Context, mediaID int64, at time.Time) error {
	for i := range f.media {
		if f.media[i].ID == mediaID {
			f.marks++
			f.media[i].RefreshedAt = at

			return nil
		}
	}

	return core.ErrMediaNotFound
}

func (f *refreshStore) MediaDueForRefresh(_ context.Context, before time.Time, limit int) ([]int64, error) {
	ids := []int64{}
	for _, media := range f.media {
		if media.RefreshedAt.Before(before) && len(ids) < limit {
			ids = append(ids, media.ID)
		}
	}

	return ids, nil
}

type queuedJob struct {
	kind, key string
	runAt     time.Time
}

type fakeQueue struct{ jobs []queuedJob }

func (f *fakeQueue) EnqueueJob(_ context.Context, kind, key string, runAt time.Time) error {
	f.jobs = append(f.jobs, queuedJob{kind, key, runAt})

	return nil
}

// show is a series with one season of one episode, as the source first
// described it.
func show(episodes ...core.EpisodeMetadata) core.TitleMetadata {
	return core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 95396, Title: "Severance",
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: episodes}},
	}
}

var pilot = core.EpisodeMetadata{Number: 1, Title: "Good News About Hell", ReleaseDate: time.Date(2022, 2, 18, 0, 0, 0, 0, time.UTC)}

// newRefresher returns a refresher on a library that holds show(pilot),
// added a day before now, and the source it reads, to be changed by the test.
func newRefresher(t *testing.T) (*app.Refresher, *refreshStore, *fakeQueue, *fakeMetadata) {
	t.Helper()

	added, err := core.NewMedia(show(pilot), now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	store := &refreshStore{}
	if _, err := store.CreateMedia(context.Background(), added); err != nil {
		t.Fatal(err)
	}
	source := &fakeMetadata{titles: map[titleKey]core.TitleMetadata{{core.MediaKindSeries, 95396}: show(pilot)}}
	queue := &fakeQueue{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return app.NewRefresher(source, store, queue, fakeProfiles{}, func() time.Time { return now }, logger), store, queue, source
}

func TestRefreshBringsNewEpisodesIn(t *testing.T) {
	t.Parallel()
	refresher, store, _, source := newRefresher(t)
	second := core.EpisodeMetadata{Number: 2, Title: "Half Loop", ReleaseDate: now.Add(48 * time.Hour)}
	source.titles[titleKey{core.MediaKindSeries, 95396}] = show(pilot, second)

	got, err := refresher.Refresh(context.Background(), 1)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	wantChanges := []core.Change{{
		Kind: core.ChangeUnitAdded, UnitKind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "Half Loop",
		NewReleaseDate: second.ReleaseDate,
	}}
	if !reflect.DeepEqual(got.Changes, wantChanges) {
		t.Errorf("Refresh() changes = %+v, want %+v", got.Changes, wantChanges)
	}
	if len(got.Media.Units) != 3 || got.Media.Units[2].ID == 0 || got.Media.Units[2].Status != core.UnitStatusUpcoming {
		t.Errorf("Refresh() units = %+v, want the new episode stored, upcoming", got.Media.Units)
	}
	if !got.Media.RefreshedAt.Equal(now) || !store.media[0].RefreshedAt.Equal(now) || len(store.media[0].Units) != 3 {
		t.Errorf("stored media = %+v, want the refresh kept, at %v", store.media[0], now)
	}
}

func TestRefreshWithoutChangeOnlyRecordsItsTime(t *testing.T) {
	t.Parallel()
	refresher, store, _, _ := newRefresher(t)

	got, err := refresher.Refresh(context.Background(), 1)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if len(got.Changes) != 0 || !got.Media.RefreshedAt.Equal(now) {
		t.Errorf("Refresh() = %+v, want no change and the refresh time", got)
	}
	if store.updates != 0 || store.marks != 1 {
		t.Errorf("store saw %d updates and %d marks, want the media left alone but for its refresh time", store.updates, store.marks)
	}
}

func TestRefreshErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		mediaID int64
		source  func(*fakeMetadata)
		wantErr error
	}{
		{name: "a media that is not in the library", mediaID: 42, wantErr: core.ErrMediaNotFound},
		{
			name: "a source that cannot answer", mediaID: 1,
			source:  func(source *fakeMetadata) { source.err = core.ErrMetadataUnavailable },
			wantErr: core.ErrMetadataUnavailable,
		},
		{
			name: "a title the source no longer knows", mediaID: 1,
			source:  func(source *fakeMetadata) { delete(source.titles, titleKey{core.MediaKindSeries, 95396}) },
			wantErr: core.ErrTitleNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			refresher, store, _, source := newRefresher(t)
			if tt.source != nil {
				tt.source(source)
			}

			if _, err := refresher.Refresh(context.Background(), tt.mediaID); !errors.Is(err, tt.wantErr) {
				t.Errorf("Refresh() error = %v, want %v", err, tt.wantErr)
			}
			if store.updates != 0 || store.marks != 0 {
				t.Errorf("a failed refresh wrote to the store: %d updates, %d marks", store.updates, store.marks)
			}
		})
	}
}

func TestPlanJobQueuesTheMediaWhoseMetadataAreOld(t *testing.T) {
	t.Parallel()
	refresher, store, queue, _ := newRefresher(t)
	ctx := context.Background()
	// A second media, refreshed an hour ago: not due.
	recent, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateMedia(ctx, recent); err != nil {
		t.Fatal(err)
	}

	if err := refresher.PlanJob(ctx, ""); err != nil {
		t.Fatalf("PlanJob() error = %v", err)
	}
	want := []queuedJob{{kind: app.JobRefreshMedia, key: "1", runAt: now}}
	if !reflect.DeepEqual(queue.jobs, want) {
		t.Errorf("queued jobs = %+v, want %+v", queue.jobs, want)
	}
}

func TestRefreshJob(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		key       string
		source    func(*fakeMetadata)
		wantErr   error
		wantMarks int
	}{
		{name: "refreshes the media its key names", key: "1", wantMarks: 1},
		{name: "has nothing to do for a media removed since", key: "42"},
		{name: "has nothing to do for a key that names no media", key: "one"},
		{
			name: "fails, to be retried, while the source cannot answer", key: "1",
			source:  func(source *fakeMetadata) { source.err = core.ErrMetadataUnavailable },
			wantErr: core.ErrMetadataUnavailable,
		},
		{
			// Otherwise the title would be planned again at every pass.
			name: "leaves a title the source no longer knows until the next round", key: "1",
			source:    func(source *fakeMetadata) { delete(source.titles, titleKey{core.MediaKindSeries, 95396}) },
			wantMarks: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			refresher, store, _, source := newRefresher(t)
			if tt.source != nil {
				tt.source(source)
			}

			if err := refresher.RefreshJob(context.Background(), tt.key); !errors.Is(err, tt.wantErr) {
				t.Errorf("RefreshJob() error = %v, want %v", err, tt.wantErr)
			}
			if store.marks != tt.wantMarks {
				t.Errorf("store saw %d marks, want %d", store.marks, tt.wantMarks)
			}
		})
	}
}

func TestRefreshKeepsTheEpisodeGroupsOfTheSourceWhenItSaidThem(t *testing.T) {
	t.Parallel()
	refresher, store, _, source := newRefresher(t)
	meta := show(pilot)
	meta.EpisodeGroups, meta.EpisodeGroupsRead = []core.EpisodeGroup{{ID: "prod", Name: "Production order"}}, true
	source.titles[titleKey{core.MediaKindSeries, 95396}] = meta

	if _, err := refresher.Refresh(context.Background(), 1); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if len(store.groups) != 1 || store.groups[0].ID != "prod" {
		t.Errorf("groups stored = %v, want the one the source listed", store.groups)
	}
}

func TestRefreshLeavesTheEpisodeGroupsAloneWhenTheSourceCouldNotSayThem(t *testing.T) {
	t.Parallel()
	refresher, store, _, _ := newRefresher(t)

	if _, err := refresher.Refresh(context.Background(), 1); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if store.groups != nil {
		t.Errorf("groups stored = %v, want the stored ones untouched", store.groups)
	}
}

type renameFiles struct{ renamed [][2]string }

func (f *renameFiles) Rename(_ context.Context, _, from, to string) error {
	f.renamed = append(f.renamed, [2]string{from, to})

	return nil
}

type renameStore struct{ moved [][2]string }

func (f *renameStore) RootFolder(_ context.Context, id int64) (core.RootFolder, error) {
	return core.RootFolder{ID: id, Path: "/tv"}, nil
}

func (f *renameStore) MoveMediaFiles(_ context.Context, _ int64, from, to string) error {
	f.moved = append(f.moved, [2]string{from, to})

	return nil
}

func TestRefreshNamesAFilePlacedBeforeItsEpisodeHadATitle(t *testing.T) {
	t.Parallel()
	refresher, store, _, source := newRefresher(t)
	files, recorded := &renameFiles{}, &renameStore{}
	refresher.WithRenaming(recorded, files, nil)

	// The episode came without a name, and its file was placed under
	// "Episode 1".
	untitled := pilot
	untitled.Title = "TBA"
	source.titles[titleKey{core.MediaKindSeries, 95396}] = show(untitled)
	if _, err := refresher.Refresh(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	held := "Severance/Season 01/Severance - S01E01 - Episode 1 WEB-DL-1080p.mkv"
	for _, unit := range store.media[0].Units {
		if unit.Kind == core.UnitKindEpisode {
			store.media[0].Files = append(store.media[0].Files, core.MediaFile{UnitID: unit.ID, RootFolderID: 7, Path: held})
		}
	}

	source.titles[titleKey{core.MediaKindSeries, 95396}] = show(pilot)
	if _, err := refresher.Refresh(context.Background(), 1); err != nil {
		t.Fatal(err)
	}

	want := [][2]string{{held, "Severance/Season 01/Severance - S01E01 - Good News About Hell WEB-DL-1080p.mkv"}}
	if !reflect.DeepEqual(files.renamed, want) || !reflect.DeepEqual(recorded.moved, want) {
		t.Errorf("renamed %v, recorded %v; want %v", files.renamed, recorded.moved, want)
	}
}
