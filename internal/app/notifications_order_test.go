package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// A series that follows an episode group is told in that order, as its
// releases and its files are numbered: the grab of Blue Box S02E05 is not
// told as S01E30, the aired number of the episode (ADR 0069).
func TestAMessageNumbersAnEpisodeInTheOrderItsSeriesFollows(t *testing.T) {
	t.Parallel()
	recorder, service := &recorderNotifier{}, &liveRecorder{}
	f := newNotifications(t, recorder, service)
	ctx := context.Background()
	for _, settings := range []app.NotificationSettings{
		{Name: "phone", Provider: "recorder", Enabled: true, Secrets: map[string]string{"token": "t0ken"}},
		{Name: "salon", Provider: "live", Enabled: true},
	} {
		if _, err := f.notifications.Add(ctx, settings); err != nil {
			t.Fatal(err)
		}
	}

	media, _, _ := addBlueBox(t, f.db)
	if err := f.db.SetEpisodeOrder(ctx, media.ID, seasonsGroup); err != nil {
		t.Fatal(err)
	}
	var thirtieth core.Unit
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && unit.EpisodeNumber == 30 {
			thirtieth = unit
		}
	}
	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: thirtieth.ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA", DownloadClientID: 1,
		DownloadClient: "qBittorrent", ReleaseName: "Blue.Box.S02E05.MULTI.1080p.WEB.x264", Protocol: core.DownloadTorrent, DownloadID: "bbbb",
		Status: core.GrabSent, Size: 1 << 30, GrabbedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.note(ctx, t, grab.Event(core.EventGrabbed, "", now))
	f.deliver(ctx, t)

	if len(recorder.messages) != 1 || !strings.HasSuffix(recorder.messages[0].Subject, " S02E05") {
		t.Fatalf("messages = %+v, want the grab told as S02E05", recorder.messages)
	}
	if len(service.sent) != 1 || !strings.HasSuffix(service.sent[0].Subject, " S02E05") {
		t.Fatalf("sent = %+v, want the followed grab told as S02E05", service.sent)
	}
}
