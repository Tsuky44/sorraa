package api

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Notifications is the port to the notification use cases (EF-42).
type Notifications interface {
	Providers() []core.NotificationSchema
	List(ctx context.Context) ([]core.Notification, error)
	Add(ctx context.Context, settings app.NotificationSettings) (core.Notification, error)
	Replace(ctx context.Context, id int64, settings app.NotificationSettings) (core.Notification, error)
	Remove(ctx context.Context, id int64) error
	Test(ctx context.Context, id int64) (app.NotificationTest, error)
	TestDraft(ctx context.Context, settings app.NotificationSettings, id int64) (app.NotificationTest, error)
	Samples(language string) []core.NotificationMessage
}

func (s *server) ListNotificationSamples(
	_ context.Context, request apigen.ListNotificationSamplesRequestObject,
) (apigen.ListNotificationSamplesResponseObject, error) {
	language := core.LanguageFrench
	if request.Params.Language != nil {
		language = string(*request.Params.Language)
	}
	messages := s.Notifications.Samples(language)
	response := apigen.ListNotificationSamples200JSONResponse{Items: make([]apigen.NotificationSample, 0, len(messages))}
	for _, message := range messages {
		fields := make([]apigen.NotificationSampleField, 0, len(message.Fields))
		for _, field := range message.Fields {
			fields = append(fields, apigen.NotificationSampleField{Name: field.Name, Value: field.Value})
		}
		response.Items = append(response.Items, apigen.NotificationSample{
			Tone: apigen.NotificationSampleTone(message.Tone), Headline: message.Headline, Subject: optional(message.Subject),
			Episode: optional(message.Episode), Release: optional(message.Release), Body: optional(message.Body),
			Progress: optional(message.Progress), Fields: fields, PosterUrl: optional(message.PosterURL),
			Link: optional(message.Link), At: message.At,
		})
	}

	return response, nil
}

func (s *server) ListNotificationProviders(
	_ context.Context, _ apigen.ListNotificationProvidersRequestObject,
) (apigen.ListNotificationProvidersResponseObject, error) {
	schemas := s.Notifications.Providers()
	response := apigen.ListNotificationProviders200JSONResponse{Items: make([]apigen.NotificationProvider, 0, len(schemas))}
	for _, schema := range schemas {
		response.Items = append(response.Items, toNotificationProvider(schema))
	}

	return response, nil
}

func (s *server) ListNotifications(ctx context.Context, _ apigen.ListNotificationsRequestObject) (apigen.ListNotificationsResponseObject, error) {
	notifications, err := s.Notifications.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListNotifications200JSONResponse{Items: make([]apigen.Notification, 0, len(notifications))}
	for _, notification := range notifications {
		response.Items = append(response.Items, toNotification(notification))
	}

	return response, nil
}

func (s *server) AddNotification(ctx context.Context, request apigen.AddNotificationRequestObject) (apigen.AddNotificationResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	notification, err := s.Notifications.Add(ctx, toNotificationSettings(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/notifications/" + strconv.FormatInt(notification.ID, 10)

	return apigen.AddNotification201JSONResponse{
		Body:    toNotification(notification),
		Headers: apigen.AddNotification201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceNotification(
	ctx context.Context, request apigen.ReplaceNotificationRequestObject,
) (apigen.ReplaceNotificationResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	notification, err := s.Notifications.Replace(ctx, request.NotificationId, toNotificationSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceNotification200JSONResponse(toNotification(notification)), nil
}

func (s *server) RemoveNotification(ctx context.Context, request apigen.RemoveNotificationRequestObject) (apigen.RemoveNotificationResponseObject, error) {
	if err := s.Notifications.Remove(ctx, request.NotificationId); err != nil {
		return nil, err
	}

	return apigen.RemoveNotification204Response{}, nil
}

func (s *server) TestNotification(ctx context.Context, request apigen.TestNotificationRequestObject) (apigen.TestNotificationResponseObject, error) {
	outcome, err := s.Notifications.Test(ctx, request.NotificationId)
	if err != nil {
		return nil, err
	}

	return apigen.TestNotification200JSONResponse(toNotificationTest(outcome)), nil
}

func (s *server) TestNotificationDraft(
	ctx context.Context, request apigen.TestNotificationDraftRequestObject,
) (apigen.TestNotificationDraftResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	var id int64
	if request.Body.NotificationId != nil {
		id = *request.Body.NotificationId
	}

	outcome, err := s.Notifications.TestDraft(ctx, toNotificationSettings(request.Body.Draft), id)
	if err != nil {
		return nil, err
	}

	return apigen.TestNotificationDraft200JSONResponse(toNotificationTest(outcome)), nil
}

func toNotificationSettings(draft apigen.NotificationDraft) app.NotificationSettings {
	settings := app.NotificationSettings{
		Name:     draft.Name,
		Provider: core.NotificationProvider(draft.Provider),
		Enabled:  draft.Enabled == nil || *draft.Enabled,
	}
	if draft.Settings != nil {
		settings.Settings = *draft.Settings
	}
	if draft.Secrets != nil {
		settings.Secrets = *draft.Secrets
	}
	if draft.Events != nil {
		for _, kind := range *draft.Events {
			settings.Events = append(settings.Events, core.EventKind(kind))
		}
	}

	return settings
}

// toNotification never copies a secret, sealed or not: only the keys of
// those there are.
func toNotification(notification core.Notification) apigen.Notification {
	out := apigen.Notification{
		Id:       notification.ID,
		Name:     notification.Name,
		Provider: string(notification.Provider),
		Settings: map[string]string{},
		Secrets:  make([]string, 0, len(notification.Secrets)),
		Events:   make([]apigen.WebhookEventKind, 0, len(notification.Events)),
		Enabled:  notification.Enabled,
	}
	for key, value := range notification.Settings {
		out.Settings[key] = value
	}
	for key := range notification.Secrets {
		out.Secrets = append(out.Secrets, key)
	}
	slices.Sort(out.Secrets)
	for _, kind := range notification.Events {
		out.Events = append(out.Events, apigen.WebhookEventKind(kind))
	}
	if notification.LastError != "" {
		lastError := notification.LastError
		out.LastError = &lastError
	}

	return out
}

func toNotificationTest(outcome app.NotificationTest) apigen.NotificationTest {
	response := apigen.NotificationTest{Ok: outcome.OK}
	if outcome.Detail != "" {
		detail := outcome.Detail
		response.Detail = &detail
	}

	return response
}

func toNotificationProvider(schema core.NotificationSchema) apigen.NotificationProvider {
	out := apigen.NotificationProvider{
		Provider:     string(schema.Provider),
		Name:         schema.Name,
		Category:     apigen.NotificationProviderCategory(schema.Category),
		WholeHistory: schema.WholeHistory,
		Events:       make([]apigen.WebhookEventKind, 0, len(schema.Events)),
		Fields:       make([]apigen.NotificationField, 0, len(schema.Fields)),
	}
	for _, kind := range schema.Events {
		out.Events = append(out.Events, apigen.WebhookEventKind(kind))
	}
	for _, field := range schema.Fields {
		described := apigen.NotificationField{
			Key: field.Key, Kind: apigen.NotificationFieldKind(field.Kind),
			Secret: field.Secret, Required: field.Required, Multiline: field.Multiline,
		}
		if len(field.Choices) > 0 {
			choices := slices.Clone(field.Choices)
			described.Choices = &choices
		}
		if field.Default != "" {
			value := field.Default
			described.Default = &value
		}
		if field.Kind == core.FieldNumber {
			low, high := field.Min, field.Max
			described.Min, described.Max = &low, &high
		}
		if field.MaxLength > 0 {
			length := field.MaxLength
			described.MaxLength = &length
		}
		out.Fields = append(out.Fields, described)
	}

	return out
}
