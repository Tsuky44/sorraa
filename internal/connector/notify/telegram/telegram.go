// Package telegram sends messages through a Telegram bot to a chat, a group
// or a topic of a group (EF-42, ADR 0043), and changes the message of a grab
// as its download moves (ADR 0053).
package telegram

import (
	"context"
	"encoding/json"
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
	// maxText is the longest text of a message, maxCaption that of the
	// caption of a photo.
	maxText    = 4096
	maxCaption = 1024
	// maxPart bounds a release, a body or a value, so that a message keeps
	// its fields.
	maxPart = 600
)

// The kinds of message a ref names: a text, or a photo with its caption,
// which are changed by two methods.
const (
	refText  = "text:"
	refPhoto = "photo:"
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
			notify.PosterField(),
			notify.AddressField(),
			notify.LiveField(true),
		},
	}
}

type preview struct {
	Disabled bool `json:"is_disabled"`
}

type textRequest struct {
	ChatID      string  `json:"chat_id"`
	ThreadID    int     `json:"message_thread_id,omitempty"`
	Text        string  `json:"text"`
	ParseMode   string  `json:"parse_mode"`
	Silent      bool    `json:"disable_notification"`
	LinkPreview preview `json:"link_preview_options"`
}

type photoRequest struct {
	ChatID    string `json:"chat_id"`
	ThreadID  int    `json:"message_thread_id,omitempty"`
	Photo     string `json:"photo"`
	Caption   string `json:"caption"`
	ParseMode string `json:"parse_mode"`
	Silent    bool   `json:"disable_notification"`
}

type editText struct {
	ChatID      string  `json:"chat_id"`
	MessageID   int64   `json:"message_id"`
	Text        string  `json:"text"`
	ParseMode   string  `json:"parse_mode"`
	LinkPreview preview `json:"link_preview_options"`
}

type editCaption struct {
	ChatID    string `json:"chat_id"`
	MessageID int64  `json:"message_id"`
	Caption   string `json:"caption"`
	ParseMode string `json:"parse_mode"`
}

// answer is what the bot API answers a message sent or changed.
type answer struct {
	Result struct {
		MessageID int64 `json:"message_id"`
	} `json:"result"`
	Description string `json:"description"`
}

// Send writes the message in HTML, under the poster of its title when the
// connection asks for it.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	_, err := c.send(ctx, fields, message)

	return err
}

// SendLive sends the message and returns what Edit changes it by.
func (c *Client) SendLive(ctx context.Context, fields map[string]string, message core.NotificationMessage) (string, error) {
	return c.send(ctx, fields, message)
}

// Edit changes the text of a message, or the caption of a photo.
func (c *Client) Edit(ctx context.Context, fields map[string]string, ref string, message core.NotificationMessage) error {
	kind, number, _ := strings.Cut(ref, ":")
	id, err := strconv.ParseInt(number, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: %w", core.ErrNotificationDelivery, core.ErrNotificationMessageGone)
	}
	chat := fields[KeyChatID]
	var method string
	var body any
	if kind+":" == refPhoto {
		method, body = "editMessageCaption", editCaption{ChatID: chat, MessageID: id, Caption: format(message, maxCaption), ParseMode: "HTML"}
	} else {
		method, body = "editMessageText", editText{
			ChatID: chat, MessageID: id, Text: format(message, maxText), ParseMode: "HTML", LinkPreview: preview{Disabled: true},
		}
	}
	_, err = c.call(ctx, fields[KeyBotToken], method, body)

	return err
}

// send writes a message, as a photo with its caption when there is a poster
// and the message fits a caption, and returns its ref.
func (c *Client) send(ctx context.Context, fields map[string]string, message core.NotificationMessage) (string, error) {
	chat, silent := fields[KeyChatID], fields[KeySilent] == "true"
	topic, _ := strconv.Atoi(fields[KeyTopicID])
	token := fields[KeyBotToken]

	if caption := format(message, maxCaption); message.PosterURL != "" && len(caption) <= maxCaption {
		id, err := c.call(ctx, token, "sendPhoto", photoRequest{
			ChatID: chat, ThreadID: topic, Photo: message.PosterURL, Caption: caption, ParseMode: "HTML", Silent: silent,
		})

		return refPhoto + strconv.FormatInt(id, 10), err
	}
	id, err := c.call(ctx, token, "sendMessage", textRequest{
		ChatID: chat, ThreadID: topic, Text: format(message, maxText), ParseMode: "HTML", Silent: silent, LinkPreview: preview{Disabled: true},
	})

	return refText + strconv.FormatInt(id, 10), err
}

// call calls a method of the bot API and returns the id of the message it
// answers. A change that leaves a message as it was is no failure.
func (c *Client) call(ctx context.Context, token, method string, body any) (int64, error) {
	reply, err := notify.PostJSON(ctx, c.http, service, c.api+"/bot"+token+"/"+method, nil, body)
	if err != nil {
		return 0, err
	}
	var decoded answer
	_ = json.Unmarshal(reply.Body, &decoded)
	description := strings.ToLower(decoded.Description)
	switch {
	case reply.OK():
		return decoded.Result.MessageID, nil
	case strings.Contains(description, "message is not modified"):
		return 0, nil
	case strings.Contains(description, "message to edit not found"):
		return 0, fmt.Errorf("%w: %w", core.ErrNotificationDelivery, core.ErrNotificationMessageGone)
	}

	return 0, notify.Refused(service, reply, []string{token}, "description")
}

// format writes a message in the HTML Telegram reads, in at most limit
// bytes: the mark and the event, the title it is about linking to its page,
// the episode, the release, the body, the progress, then the fields, the
// last ones left out when it is too long.
func format(message core.NotificationMessage, limit int) string {
	head := []string{notify.StyleOf(message.Tone).Mark + " <b>" + html.EscapeString(message.Headline) + "</b>"}
	if message.Subject != "" {
		subject := html.EscapeString(message.Subject)
		if message.Link != "" {
			subject = `<a href="` + html.EscapeString(message.Link) + `">` + subject + "</a>"
		}
		head = append(head, "<b>"+subject+"</b>")
	}
	if message.Episode != "" {
		head = append(head, "<i>"+part(message.Episode)+"</i>")
	}
	if message.Release != "" {
		head = append(head, "<code>"+part(message.Release)+"</code>")
	}
	if message.Body != "" {
		head = append(head, part(message.Body))
	}
	if message.Progress != "" {
		head = append(head, html.EscapeString(message.Progress))
	}
	if message.Subject == "" && message.Link != "" {
		head = append(head, `<a href="`+html.EscapeString(message.Link)+`">sorraa</a>`)
	}
	lines := head
	for _, field := range message.Fields {
		line := "<b>" + html.EscapeString(field.Name) + "</b>" + message.Separator() + part(field.Value)
		if len(strings.Join(append(lines, line), "\n")) > limit {
			break
		}
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// part is a piece of a message, bounded, in HTML.
func part(text string) string {
	return html.EscapeString(notify.Truncate(text, maxPart))
}
