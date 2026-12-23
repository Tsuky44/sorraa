package app_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// channel is a person's service that shows its messages as they stand, each
// under its ref; down, it takes nothing.
type channel struct {
	liveRecorder
	shown map[string]core.NotificationMessage
	down  bool
}

func (c *channel) SendLive(_ context.Context, _ map[string]string, message core.NotificationMessage) (string, error) {
	if c.down {
		return "", core.ErrNotificationDelivery
	}
	ref := strconv.Itoa(len(c.shown) + 1)
	c.shown[ref] = message

	return ref, nil
}

func (c *channel) Edit(_ context.Context, _ map[string]string, ref string, message core.NotificationMessage) error {
	if c.down {
		return core.ErrNotificationDelivery
	}
	if _, ok := c.shown[ref]; !ok {
		return fmt.Errorf("%w: %w", core.ErrNotificationDelivery, core.ErrNotificationMessageGone)
	}
	c.shown[ref] = message

	return nil
}

func withChannel(t *testing.T, settings app.NotificationSettings) (notificationFixture, *channel) {
	t.Helper()
	service := &channel{shown: map[string]core.NotificationMessage{}}
	f := newNotifications(t, service)
	settings.Name, settings.Provider, settings.Enabled = "salon", "live", true
	if _, err := f.notifications.Add(context.Background(), settings); err != nil {
		t.Fatal(err)
	}

	return f, service
}

// later notes an event of the health some time after the last one.
func (f notificationFixture) later(ctx context.Context, t *testing.T, after time.Duration, kind core.EventKind, message string) {
	t.Helper()
	*f.clock = f.clock.Add(after)
	f.note(ctx, t, core.Event{Kind: kind, Message: message})
}

func restoredWith(t *testing.T, message core.NotificationMessage, fields ...core.MessageField) {
	t.Helper()
	if message.Headline != "Santé rétablie" || message.Tone != core.ToneHealthRestored ||
		message.Body != "Tout fonctionne de nouveau." || !slices.Equal(message.Fields, fields) {
		t.Errorf("message = %+v, want the health restored with %+v", message, fields)
	}
}

func TestTheReturnToHealthChangesTheMessageOfTheProblem(t *testing.T) {
	t.Parallel()
	f, service := withChannel(t, app.NotificationSettings{})
	ctx := context.Background()

	f.later(ctx, t, 0, core.EventHealthDegraded, "indexer_failing (The Old School)")
	f.deliver(ctx, t)
	if len(service.shown) != 1 || service.shown["1"].Headline != "Problème de santé" {
		t.Fatalf("shown = %+v, want the problem", service.shown)
	}
	f.later(ctx, t, 5*time.Minute, core.EventHealthDegraded, "indexer_failing (ALPHA)")
	f.deliver(ctx, t)
	f.later(ctx, t, 10*time.Minute, core.EventHealthRestored, "no problem is left")

	// The service is down for a pass: the return to health waits.
	service.down = true
	f.deliver(ctx, t)
	if service.shown["1"].Headline != "Problème de santé" {
		t.Fatalf("shown = %+v, want no change while the service is down", service.shown)
	}
	service.down = false
	f.deliver(ctx, t)

	if len(service.shown) != 2 || len(service.sent) != 0 {
		t.Fatalf("shown = %+v, sent = %+v, want both messages changed and none added", service.shown, service.sent)
	}
	restoredWith(t, service.shown["1"],
		core.MessageField{Name: "Problème", Value: "Un indexeur est en échec : The Old School"}, core.MessageField{Name: "Durée", Value: "15 min 00 s"})
	restoredWith(t, service.shown["2"],
		core.MessageField{Name: "Problème", Value: "Un indexeur est en échec : ALPHA"}, core.MessageField{Name: "Durée", Value: "10 min 00 s"})

	// The next outage has its own message: the first two stay as they are.
	before := service.shown["1"]
	f.later(ctx, t, time.Hour, core.EventHealthDegraded, "indexer_failing (ALPHA)")
	f.later(ctx, t, time.Minute, core.EventHealthRestored, "no problem is left")
	f.deliver(ctx, t)
	if len(service.shown) != 3 || !service.shown["1"].At.Equal(before.At) {
		t.Fatalf("shown = %+v, want one more message, the others as they were", service.shown)
	}
	restoredWith(t, service.shown["3"],
		core.MessageField{Name: "Problème", Value: "Un indexeur est en échec : ALPHA"}, core.MessageField{Name: "Durée", Value: "1 min 00 s"})
}

func TestManyProblemsAreChangedOverSeveralPasses(t *testing.T) {
	t.Parallel()
	f, service := withChannel(t, app.NotificationSettings{})
	ctx := context.Background()
	for range 6 {
		f.later(ctx, t, time.Minute, core.EventHealthDegraded, "indexer_failing (ALPHA)")
	}
	f.later(ctx, t, time.Minute, core.EventHealthRestored, "no problem is left")

	restored := func() int {
		count := 0
		for _, message := range service.shown {
			if message.Tone == core.ToneHealthRestored {
				count++
			}
		}

		return count
	}
	f.deliver(ctx, t)
	if got := restored(); got != 4 {
		t.Fatalf("%d messages changed in a pass, want 4", got)
	}
	f.deliver(ctx, t)
	if got := restored(); got != 6 || len(service.shown) != 6 || len(service.sent) != 0 {
		t.Fatalf("%d of %d messages changed, %d sent, want the 6 changed and none added", got, len(service.shown), len(service.sent))
	}
}

func TestTheReturnToHealthIsSentWhenNoMessageCanBeChanged(t *testing.T) {
	t.Parallel()
	lasted := core.MessageField{Name: "Durée", Value: "15 min 00 s"}

	for name, tc := range map[string]struct {
		settings app.NotificationSettings
		gone     bool
	}{
		"the message was deleted":        {gone: true},
		"the connection does not follow": {settings: app.NotificationSettings{Settings: map[string]string{core.FieldKeyLive: "false"}}},
		"the problem is not told":        {settings: app.NotificationSettings{Events: []core.EventKind{core.EventHealthRestored}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, service := withChannel(t, tc.settings)
			ctx := context.Background()
			f.later(ctx, t, 0, core.EventHealthDegraded, "indexer_failing (ALPHA)")
			f.deliver(ctx, t)
			if tc.gone {
				clear(service.shown)
			}
			f.later(ctx, t, 15*time.Minute, core.EventHealthRestored, "no problem is left")
			f.deliver(ctx, t)
			f.deliver(ctx, t)

			if len(service.sent) == 0 {
				t.Fatal("the return to health was not told")
			}
			restoredWith(t, service.sent[len(service.sent)-1], lasted)
			if len(service.shown) != 0 {
				t.Errorf("shown = %+v, want nothing followed", service.shown)
			}
		})
	}

	t.Run("a connection that does not want it is told nothing", func(t *testing.T) {
		t.Parallel()
		f, service := withChannel(t, app.NotificationSettings{Events: []core.EventKind{core.EventHealthDegraded}})
		ctx := context.Background()
		f.later(ctx, t, 0, core.EventHealthDegraded, "indexer_failing (ALPHA)")
		f.later(ctx, t, time.Minute, core.EventHealthRestored, "no problem is left")
		f.deliver(ctx, t)
		if len(service.shown)+len(service.sent) != 1 {
			t.Errorf("shown = %+v, sent = %+v, want the problem alone", service.shown, service.sent)
		}
	})
}
