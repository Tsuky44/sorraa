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
			notify.AddressField(),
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
	Elements  []text     `json:"elements,omitempty"`
	Accessory *accessory `json:"accessory,omitempty"`
}

// attachment holds the blocks of a message, its border in the colour of
// its tone (ADR 0053).
type attachment struct {
	Color    string  `json:"color"`
	Fallback string  `json:"fallback"`
	Blocks   []block `json:"blocks"`
}

type payload struct {
	Text        string       `json:"text"`
	Username    string       `json:"username,omitempty"`
	IconURL     string       `json:"icon_url,omitempty"`
	Attachments []attachment `json:"attachments"`
}

// Send posts the message as an attachment in the colour of its tone: the
// event, then the title it is about linking to its page, the episode, the
// release, the body and the progress with the poster beside them, then the
// fields. The title is the text notifications show.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	var lines []string
	blocks := []block{}
	if message.Subject != "" {
		blocks = append(blocks, block{Type: "context", Elements: []text{{Type: "mrkdwn", Text: "*" + escape(message.Headline) + "*"}}})
		lines = append(lines, "*"+linked(message.Subject, message.Link)+"*")
	} else {
		lines = append(lines, "*"+linked(message.Headline, message.Link)+"*")
	}
	if message.Episode != "" {
		lines = append(lines, "_"+escape(message.Episode)+"_")
	}
	if message.Release != "" {
		lines = append(lines, "`"+escape(strings.ReplaceAll(message.Release, "`", "'"))+"`")
	}
	for _, line := range []string{message.Body, message.Progress} {
		if line != "" {
			lines = append(lines, escape(line))
		}
	}
	head := block{Type: "section", Text: &text{Type: "mrkdwn", Text: notify.Truncate(strings.Join(lines, "\n"), maxSection)}}
	if message.PosterURL != "" {
		head.Accessory = &accessory{Type: "image", ImageURL: message.PosterURL, AltText: message.Title()}
	}
	blocks = append(blocks, head)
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
		Text: escape(message.Title()), Username: fields[KeyUsername], IconURL: fields[KeyIconURL],
		Attachments: []attachment{{Color: notify.Hex(notify.StyleOf(message.Tone).Colour), Fallback: escape(message.Text()), Blocks: blocks}},
	})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{address})
	}

	return nil
}

// linked writes a text as a link to an address, or alone without one.
func linked(label, address string) string {
	if address == "" || strings.ContainsAny(address, "|<> ") {
		return escape(label)
	}

	return "<" + address + "|" + escape(label) + ">"
}

// escape keeps a text from being read as markup or a mention.
func escape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(value)
}
