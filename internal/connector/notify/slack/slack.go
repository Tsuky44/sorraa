// Package slack posts messages to a Slack channel through an incoming
// webhook (EF-42, ADR 0043).
package slack

import (
	"context"
	"net/http"
	"strings"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "slack"

// The keys of the fields.
const (
	KeyWebhookURL = "webhookUrl"
	KeyUsername   = "username"
	KeyIconURL    = "iconUrl"
)

const (
	service = "Slack"
	// maxSection is the longest text of a section, and maxFields the most
	// fields it shows.
	maxSection = 3000
	maxFields  = 10
)

// Client posts to incoming webhooks.
type Client struct {
	http *http.Client
}

// New returns a client. A nil httpClient means one with the timeout of a
// message.
func New(httpClient *http.Client) *Client {
	return &Client{http: notify.Client(httpClient)}
}

// Schema says what a Slack connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationChat,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyWebhookURL, Kind: core.FieldURL, Secret: true, Required: true},
			{Key: KeyUsername, Kind: core.FieldText, MaxLength: 80},
			{Key: KeyIconURL, Kind: core.FieldURL},
			notify.LanguageField(),
			notify.PosterField(),
		},
	}
}

type text struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type accessory struct {
	Type     string `json:"type"`
	ImageURL string `json:"image_url"`
	AltText  string `json:"alt_text"`
}

type block struct {
	Type      string     `json:"type"`
	Text      *text      `json:"text,omitempty"`
	Fields    []text     `json:"fields,omitempty"`
	Accessory *accessory `json:"accessory,omitempty"`
}

type payload struct {
	Text     string  `json:"text"`
	Username string  `json:"username,omitempty"`
	IconURL  string  `json:"icon_url,omitempty"`
	Blocks   []block `json:"blocks"`
}

// Send posts a section with the title in bold and the body, the poster
// beside it, and the fields below.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	section := "*" + escape(message.Title) + "*"
	if message.Body != "" {
		section += "\n" + escape(message.Body)
	}
	head := block{Type: "section", Text: &text{Type: "mrkdwn", Text: notify.Truncate(section, maxSection)}}
	if message.PosterURL != "" {
		head.Accessory = &accessory{Type: "image", ImageURL: message.PosterURL, AltText: message.Title}
	}
	blocks := []block{head}
	if len(message.Fields) > 0 {
		details := block{Type: "section"}
		for _, field := range message.Fields {
			if len(details.Fields) == maxFields {
				break
			}
			details.Fields = append(details.Fields, text{Type: "mrkdwn", Text: "*" + escape(field.Name) + "*\n" + escape(field.Value)})
		}
		blocks = append(blocks, details)
	}

	address := fields[KeyWebhookURL]
	answer, err := notify.PostJSON(ctx, c.http, service, address, nil, payload{
		Text: escape(message.Text()), Username: fields[KeyUsername], IconURL: fields[KeyIconURL], Blocks: blocks,
	})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{address})
	}

	return nil
}

// escape keeps a text from being read as markup or a mention.
func escape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(value)
}
