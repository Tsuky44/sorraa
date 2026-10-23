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

func TestRequestsRememberWhoAskedForWhat(t *testing.T) {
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
	at := time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)

	filmRequest, err := s.CreateRequest(ctx, core.Request{
		MediaID: film.ID, RequesterName: "Ana", RequesterRef: "7", CreatedAt: at,
	})
	if err != nil {
		t.Fatalf("CreateRequest(film) error = %v", err)
	}
	showRequest, err := s.CreateRequest(ctx, core.Request{
		MediaID: show.ID, Seasons: []int{2, 1}, RequesterName: "Bo", RequesterRef: "9", CreatedAt: at.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateRequest(series) error = %v", err)
	}

	if filmRequest.Kind != core.MediaKindMovie || filmRequest.TMDBID != 603 || filmRequest.Seasons != nil {
		t.Errorf("film request = %+v, want a movie of TMDb 603 without seasons", filmRequest)
	}
	if !reflect.DeepEqual(showRequest.Seasons, []int{1, 2}) || showRequest.Kind != core.MediaKindSeries {
		t.Errorf("series request = %+v, want seasons 1 and 2 of a series", showRequest)
	}
	if !showRequest.CreatedAt.Equal(at.Add(time.Hour)) {
		t.Errorf("CreatedAt = %v, want %v", showRequest.CreatedAt, at.Add(time.Hour))
	}

	t.Run("they are listed by id and filtered", func(t *testing.T) {
		all, err := s.ListRequests(ctx, core.RequestFilter{}, 0, 10)
		if err != nil || len(all) != 2 {
			t.Fatalf("ListRequests() = %v, %v, want both requests", all, err)
		}
		if all[0].ID != filmRequest.ID || all[1].ID != showRequest.ID {
			t.Errorf("order = %d, %d, want by id", all[0].ID, all[1].ID)
		}

		for name, tt := range map[string]struct {
			filter core.RequestFilter
			want   int64
		}{
			"by kind":      {core.RequestFilter{Kind: core.MediaKindSeries}, showRequest.ID},
			"by TMDb id":   {core.RequestFilter{TMDBID: 603}, filmRequest.ID},
			"by requester": {core.RequestFilter{RequesterRef: "9"}, showRequest.ID},
		} {
			got, err := s.ListRequests(ctx, tt.filter, 0, 10)
			if err != nil || len(got) != 1 || got[0].ID != tt.want {
				t.Errorf("%s: ListRequests() = %v, %v, want request %d alone", name, got, err, tt.want)
			}
		}

		after, err := s.ListRequests(ctx, core.RequestFilter{}, filmRequest.ID, 10)
		if err != nil || len(after) != 1 || after[0].ID != showRequest.ID {
			t.Errorf("ListRequests(after) = %v, %v, want the series request", after, err)
		}
	})

	t.Run("a request for a media the library lacks is refused", func(t *testing.T) {
		_, err := s.CreateRequest(ctx, core.Request{MediaID: 4242, RequesterName: "Ana", CreatedAt: at})
		if !errors.Is(err, core.ErrMediaNotFound) {
			t.Errorf("CreateRequest() error = %v, want %v", err, core.ErrMediaNotFound)
		}
	})

	t.Run("a request is cancelled alone", func(t *testing.T) {
		if err := s.DeleteRequest(ctx, filmRequest.ID); err != nil {
			t.Fatalf("DeleteRequest() error = %v", err)
		}
		if _, err := s.Request(ctx, filmRequest.ID); !errors.Is(err, core.ErrRequestNotFound) {
			t.Errorf("Request() after delete error = %v, want %v", err, core.ErrRequestNotFound)
		}
		if _, err := s.Media(ctx, film.ID); err != nil {
			t.Errorf("Media() after the request was cancelled error = %v, want the media kept", err)
		}
		if err := s.DeleteRequest(ctx, filmRequest.ID); !errors.Is(err, core.ErrRequestNotFound) {
			t.Errorf("DeleteRequest() twice error = %v, want %v", err, core.ErrRequestNotFound)
		}
	})
}
