// Package telegram sends messages through a Telegram bot to a chat, a group
// or a topic of a group (EF-42, ADR 0043).
package telegram

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "telegram"

// The keys of the fields.
const (
	KeyBotToken = "botToken"
	KeyChatID   = "chatId"
	KeyTopicID  = "topicId"
	KeySilent   = "silent"
)

// DefaultAPI is the address of the bot API.
const DefaultAPI = "https://api.telegram.org"

const (
	service = "Telegram"
	// maxText is the longest text of a message.
	maxText = 4096
)

// Client sends messages through the bot API.
type Client struct {
	http *http.Client
	api  string
}

// New returns a client of the bot API at api (DefaultAPI when empty). A nil
// httpClient means one with the timeout of a message.
func New(httpClient *http.Client, api string) *Client {
	if api == "" {
		api = DefaultAPI
	}

	return &Client{http: notify.Client(httpClient), api: strings.TrimSuffix(api, "/")}
}

// Schema says what a Telegram connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationChat,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyBotToken, Kind: core.FieldText, Secret: true, Required: true, MaxLength: 100},
			{Key: KeyChatID, Kind: core.FieldText, Required: true, MaxLength: 100},
			{Key: KeyTopicID, Kind: core.FieldNumber, Min: 1, Max: 1<<31 - 1},
			{Key: KeySilent, Kind: core.FieldBoolean, Default: "false"},
			notify.LanguageField(),
		},
	}
}

type request struct {
	ChatID      string  `json:"chat_id"`
	ThreadID    int     `json:"message_thread_id,omitempty"`
	Text        string  `json:"text"`
	ParseMode   string  `json:"parse_mode"`
	Silent      bool    `json:"disable_notification"`
	LinkPreview preview `json:"link_preview_options"`
}

type preview struct {
	Disabled bool `json:"is_disabled"`
}

// Send writes the message in HTML: its title in bold, its body, then its
// fields.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	token := fields[KeyBotToken]
	body := request{
		ChatID:      fields[KeyChatID],
		Text:        notify.Truncate(format(message), maxText),
		ParseMode:   "HTML",
		Silent:      fields[KeySilent] == "true",
		LinkPreview: preview{Disabled: true},
	}
	if topic, err := strconv.Atoi(fields[KeyTopicID]); err == nil {
		body.ThreadID = topic
	}

	answer, err := notify.PostJSON(ctx, c.http, service, c.api+"/bot"+token+"/sendMessage", nil, body)
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{token}, "description")
	}

	return nil
}

// format writes a message in the HTML Telegram reads.
func format(message core.NotificationMessage) string {
	var text strings.Builder
	fmt.Fprintf(&text, "<b>%s</b>", html.EscapeString(message.Title))
	if message.Body != "" {
		text.WriteString("\n" + html.EscapeString(message.Body))
	}
	separator := " : "
	if message.Language == core.LanguageEnglish {
		separator = ": "
	}
	for _, field := range message.Fields {
		fmt.Fprintf(&text, "\n<b>%s</b>%s%s", html.EscapeString(field.Name), separator, html.EscapeString(field.Value))
	}

	return text.String()
}
