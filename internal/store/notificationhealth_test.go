package store_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestHealthMessagesAreKeptWithTheirConnection(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	connection, err := s.CreateNotification(ctx, core.Notification{Name: "Salon", Provider: "discord", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	first := core.HealthMessage{NotificationID: connection.ID, EventID: 3, Ref: "a"}
	second := core.HealthMessage{NotificationID: connection.ID, EventID: 5, Ref: "b"}
	for _, message := range []core.HealthMessage{second, first, {NotificationID: connection.ID + 1, EventID: 3, Ref: "gone"}} {
		if err := s.SaveHealthMessage(ctx, message); err != nil {
			t.Fatalf("SaveHealthMessage(%+v) error = %v", message, err)
		}
	}
	if got, err := s.HealthMessages(ctx, connection.ID); err != nil || !slices.Equal(got, []core.HealthMessage{first, second}) {
		t.Fatalf("HealthMessages() = %+v, %v, want the oldest first", got, err)
	}
	if err := s.DeleteHealthMessage(ctx, connection.ID, first.EventID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.HealthMessages(ctx, connection.ID); err != nil || !slices.Equal(got, []core.HealthMessage{second}) {
		t.Fatalf("HealthMessages() = %+v, %v, want the second alone", got, err)
	}
	if err := s.DeleteNotification(ctx, connection.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.HealthMessages(ctx, connection.ID); err != nil || len(got) != 0 {
		t.Fatalf("HealthMessages() = %+v, %v, want none once the connection is gone", got, err)
	}
}

func TestAnOutageBeginsWithItsFirstProblem(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	at := time.Date(2026, 12, 13, 17, 0, 0, 0, time.UTC)
	for i, kind := range []core.EventKind{
		core.EventHealthRestored, // 1: its problem is not in the history
		core.EventHealthDegraded, core.EventHealthDegraded, core.EventHealthRestored,
		core.EventHealthDegraded, core.EventHealthRestored,
	} {
		if err := s.RecordEvent(ctx, core.Event{Kind: kind, At: at.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	for restored, want := range map[int64]core.HealthOutage{
		1: {},
		4: {EventID: 2, Began: at.Add(time.Minute)},
		6: {EventID: 5, Began: at.Add(4 * time.Minute)},
	} {
		if got, err := s.HealthOutageBefore(ctx, restored); err != nil || got != want {
			t.Errorf("HealthOutageBefore(%d) = %+v, %v, want %+v", restored, got, err, want)
		}
	}
}
