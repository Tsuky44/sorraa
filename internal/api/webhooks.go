package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Webhooks is the port to the webhook use cases.
type Webhooks interface {
	List(ctx context.Context) ([]core.Webhook, error)
	Add(ctx context.Context, settings app.WebhookSettings) (core.Webhook, error)
	Replace(ctx context.Context, id int64, settings app.WebhookSettings) (core.Webhook, error)
	Remove(ctx context.Context, id int64) error
	Test(ctx context.Context, id int64) (app.WebhookTest, error)
	// TestSettings tries settings not saved yet: a new webhook's when id is 0.
	TestSettings(ctx context.Context, id int64, settings app.WebhookSettings) (app.WebhookTest, error)
}

func (s *server) ListWebhooks(ctx context.Context, _ apigen.ListWebhooksRequestObject) (apigen.ListWebhooksResponseObject, error) {
	hooks, err := s.Webhooks.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListWebhooks200JSONResponse{Items: make([]apigen.Webhook, 0, len(hooks))}
	for _, hook := range hooks {
		response.Items = append(response.Items, toWebhook(hook))
	}

	return response, nil
}

func (s *server) AddWebhook(ctx context.Context, request apigen.AddWebhookRequestObject) (apigen.AddWebhookResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	hook, err := s.Webhooks.Add(ctx, toWebhookSettings(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/webhooks/" + strconv.FormatInt(hook.ID, 10)

	return apigen.AddWebhook201JSONResponse{
		Body:    toWebhook(hook),
		Headers: apigen.AddWebhook201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceWebhook(ctx context.Context, request apigen.ReplaceWebhookRequestObject) (apigen.ReplaceWebhookResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	hook, err := s.Webhooks.Replace(ctx, request.WebhookId, toWebhookSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceWebhook200JSONResponse(toWebhook(hook)), nil
}

func (s *server) RemoveWebhook(ctx context.Context, request apigen.RemoveWebhookRequestObject) (apigen.RemoveWebhookResponseObject, error) {
	if err := s.Webhooks.Remove(ctx, request.WebhookId); err != nil {
		return nil, err
	}

	return apigen.RemoveWebhook204Response{}, nil
}

func (s *server) TestWebhook(ctx context.Context, request apigen.TestWebhookRequestObject) (apigen.TestWebhookResponseObject, error) {
	var outcome app.WebhookTest
	var err error
	if request.Body == nil {
		outcome, err = s.Webhooks.Test(ctx, request.WebhookId)
	} else {
		outcome, err = s.Webhooks.TestSettings(ctx, request.WebhookId, toWebhookSettings(*request.Body))
	}
	if err != nil {
		return nil, err
	}

	return apigen.TestWebhook200JSONResponse(toWebhookTest(outcome)), nil
}

func (s *server) TestWebhookSettings(ctx context.Context, request apigen.TestWebhookSettingsRequestObject) (apigen.TestWebhookSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	outcome, err := s.Webhooks.TestSettings(ctx, 0, toWebhookSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.TestWebhookSettings200JSONResponse(toWebhookTest(outcome)), nil
}

func toWebhookTest(outcome app.WebhookTest) apigen.WebhookTest {
	response := apigen.WebhookTest{Ok: outcome.OK}
	if outcome.Detail != "" {
		detail := outcome.Detail
		response.Detail = &detail
	}

	return response
}

func toWebhookSettings(draft apigen.WebhookDraft) app.WebhookSettings {
	settings := app.WebhookSettings{
		Name:    draft.Name,
		URL:     draft.Url,
		Secret:  draft.Secret,
		Enabled: draft.Enabled == nil || *draft.Enabled,
	}
	if draft.Events != nil {
		for _, kind := range *draft.Events {
			settings.Events = append(settings.Events, core.EventKind(kind))
		}
	}

	return settings
}

// toWebhook never copies the secret, sealed or not: only that there is one.
func toWebhook(hook core.Webhook) apigen.Webhook {
	out := apigen.Webhook{
		Id:        hook.ID,
		Name:      hook.Name,
		Url:       hook.URL,
		HasSecret: hook.Secret != "",
		Events:    make([]apigen.WebhookEventKind, 0, len(hook.Events)),
		Enabled:   hook.Enabled,
	}
	for _, kind := range hook.Events {
		out.Events = append(out.Events, apigen.WebhookEventKind(kind))
	}
	if hook.LastError != "" {
		lastError := hook.LastError
		out.LastError = &lastError
	}

	return out
}
