// Package discord posts messages to a Discord channel through the address of
// one of its webhooks (EF-42, ADR 0041).
package discord

import (
	"context"
	"net/http"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "discord"

// The keys of the fields.
const (
	KeyWebhookURL = "webhookUrl"
	KeyUsername   = "username"
	KeyAvatarURL  = "avatarUrl"
)

const service = "Discord"

// The bounds Discord sets on an embed.
const (
	maxTitle       = 256
	maxDescription = 4096
	maxFieldName   = 256
	maxFieldValue  = 1024
	maxFields      = 25
	// inlineUpTo is the longest value shown beside others.
	inlineUpTo = 40
)

// colours of the tones, as Discord takes them: an RGB number.
var colours = map[core.MessageTone]int{
	core.ToneGrab:    0x7EA7F6,
	core.ToneImport:  0x4CC38A,
	core.ToneUpgrade: 0x3FC6B1,
	core.ToneFailure: 0xF4796D,
	core.ToneHealth:  0xE6A23C,
	core.ToneOther:   0x9DA1AA,
}

// Client posts to Discord webhooks.
type Client struct {
	http *http.Client
}

// New returns a client. A nil httpClient means one with the timeout of a
// message.
func New(httpClient *http.Client) *Client {
	return &Client{http: notify.Client(httpClient)}
}

// Schema says what a Discord connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationChat,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			// The address of a webhook is the right to write in the channel.
			{Key: KeyWebhookURL, Kind: core.FieldURL, Secret: true, Required: true},
			{Key: KeyUsername, Kind: core.FieldText, MaxLength: 80},
			{Key: KeyAvatarURL, Kind: core.FieldURL},
			notify.LanguageField(),
			notify.PosterField(),
		},
	}
}

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type image struct {
	URL string `json:"url"`
}

type footer struct {
	Text string `json:"text"`
}

type embed struct {
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Color       int          `json:"color"`
	Fields      []embedField `json:"fields,omitempty"`
	Thumbnail   *image       `json:"thumbnail,omitempty"`
	Timestamp   string       `json:"timestamp,omitempty"`
	Footer      footer       `json:"footer"`
}

type mentions struct {
	Parse []string `json:"parse"`
}

type payload struct {
	Username  string   `json:"username,omitempty"`
	AvatarURL string   `json:"avatar_url,omitempty"`
	Embeds    []embed  `json:"embeds"`
	Mentions  mentions `json:"allowed_mentions"`
}

// Send posts a message as one embed, its colour saying its tone. Nobody is
// mentioned, whatever a release name holds.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	card := embed{
		Title:       notify.Truncate(message.Title, maxTitle),
		Description: notify.Truncate(message.Body, maxDescription),
		Color:       colours[message.Tone],
		Footer:      footer{Text: "sorraa"},
	}
	if !message.At.IsZero() {
		card.Timestamp = message.At.UTC().Format(time.RFC3339)
	}
	for _, field := range message.Fields {
		if len(card.Fields) == maxFields {
			break
		}
		card.Fields = append(card.Fields, embedField{
			Name:   notify.Truncate(field.Name, maxFieldName),
			Value:  notify.Truncate(field.Value, maxFieldValue),
			Inline: len(field.Value) <= inlineUpTo,
		})
	}
	if message.PosterURL != "" {
		card.Thumbnail = &image{URL: message.PosterURL}
	}

	address := fields[KeyWebhookURL]
	answer, err := notify.PostJSON(ctx, c.http, service, address, nil, payload{
		Username:  fields[KeyUsername],
		AvatarURL: fields[KeyAvatarURL],
		Embeds:    []embed{card},
		Mentions:  mentions{Parse: []string{}},
	})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{address}, "message")
	}

	return nil
}
