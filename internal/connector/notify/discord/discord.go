// Package discord posts messages to a Discord channel through the address of
// one of its webhooks (EF-42, ADR 0043), and changes the message of a grab
// as its download moves (ADR 0053).
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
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
	maxAuthor      = 256
	maxDescription = 4096
	maxFieldName   = 256
	maxFieldValue  = 1024
	maxFields      = 25
	// inlineUpTo is the longest value shown beside others.
	inlineUpTo = 40
)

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
			notify.AddressField(),
			notify.LiveField(true),
		},
	}
}

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type embedImage struct {
	URL string `json:"url"`
}

// A thin transparent image, wider than Discord draws an embed, ends every
// embed: Discord sizes an embed to its image, so that every message has the
// same width whatever its text (ADR 0053). It goes with each message, which
// needs no address Discord could reach.
const (
	spacerName   = "sorraa-width.png"
	spacerWidth  = 1200
	spacerHeight = 2
)

// spacer is that image, as PNG.
var spacer = sync.OnceValue(func() []byte {
	var encoded bytes.Buffer
	_ = png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, spacerWidth, spacerHeight)))

	return encoded.Bytes()
})

// attachment names a file sent with a message: its index among the files of
// the request.
type attachment struct {
	ID       int    `json:"id"`
	Filename string `json:"filename"`
}

// attachments are those of every message: the spacer alone. On a change, the
// files a message keeps are those listed: the spacer sent again.
var attachments = []attachment{{ID: 0, Filename: spacerName}}

type author struct {
	Name string `json:"name"`
}

type footer struct {
	Text string `json:"text"`
}

type embed struct {
	Author      *author      `json:"author,omitempty"`
	Title       string       `json:"title"`
	URL         string       `json:"url,omitempty"`
	Description string       `json:"description,omitempty"`
	Color       int          `json:"color"`
	Fields      []embedField `json:"fields,omitempty"`
	Thumbnail   *embedImage  `json:"thumbnail,omitempty"`
	Image       *embedImage  `json:"image,omitempty"`
	Timestamp   string       `json:"timestamp,omitempty"`
	Footer      footer       `json:"footer"`
}

type mentions struct {
	Parse []string `json:"parse"`
}

type payload struct {
	Username    string       `json:"username,omitempty"`
	AvatarURL   string       `json:"avatar_url,omitempty"`
	Embeds      []embed      `json:"embeds"`
	Mentions    mentions     `json:"allowed_mentions"`
	Attachments []attachment `json:"attachments"`
}

// edit is what a change of a message sends: the embed, the mentions and the
// spacer, never the name or the avatar, which Discord keeps.
type edit struct {
	Embeds      []embed      `json:"embeds"`
	Mentions    mentions     `json:"allowed_mentions"`
	Attachments []attachment `json:"attachments"`
}

// posted is what Discord answers a message sent with wait.
type posted struct {
	ID string `json:"id"`
}

// Send posts a message as one embed, its colour saying its tone. Nobody is
// mentioned, whatever a release name holds.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	_, err := c.post(ctx, fields, message, false)

	return err
}

// SendLive posts a message and returns its id, which Edit changes it by.
func (c *Client) SendLive(ctx context.Context, fields map[string]string, message core.NotificationMessage) (string, error) {
	return c.post(ctx, fields, message, true)
}

// Edit changes a message the webhook posted.
func (c *Client) Edit(ctx context.Context, fields map[string]string, ref string, message core.NotificationMessage) error {
	address := fields[KeyWebhookURL]
	target, err := withPath(address, "/messages/"+ref, nil)
	if err != nil {
		return err
	}
	answer, err := c.call(ctx, http.MethodPatch, target, edit{
		Embeds: []embed{embedOf(message)}, Mentions: mentions{Parse: []string{}}, Attachments: attachments,
	})
	if err != nil {
		return err
	}
	if answer.Status == http.StatusNotFound {
		return fmt.Errorf("%w: %w", core.ErrNotificationDelivery, core.ErrNotificationMessageGone)
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{address}, "message")
	}

	return nil
}

// post sends a message; with wait, Discord answers the message, whose id it
// returns.
func (c *Client) post(ctx context.Context, fields map[string]string, message core.NotificationMessage, wait bool) (string, error) {
	address := fields[KeyWebhookURL]
	target := address
	if wait {
		var err error
		if target, err = withPath(address, "", map[string]string{"wait": "true"}); err != nil {
			return "", err
		}
	}
	answer, err := c.call(ctx, http.MethodPost, target, payload{
		Username:    fields[KeyUsername],
		AvatarURL:   fields[KeyAvatarURL],
		Embeds:      []embed{embedOf(message)},
		Mentions:    mentions{Parse: []string{}},
		Attachments: attachments,
	})
	if err != nil {
		return "", err
	}
	if !answer.OK() {
		return "", notify.Refused(service, answer, []string{address}, "message")
	}
	if !wait {
		return "", nil
	}
	var sent posted
	if json.Unmarshal(answer.Body, &sent) != nil || sent.ID == "" {
		return "", fmt.Errorf("%w: Discord did not say which message it posted", core.ErrNotificationDelivery)
	}

	return sent.ID, nil
}

// call sends value with the spacer, as the multipart form Discord reads
// files from: the JSON in payload_json, the spacer in files[0].
func (c *Client) call(ctx context.Context, method, target string, value any) (notify.Answer, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return notify.Answer{}, fmt.Errorf("encode the message for %s: %w", service, err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	parts := []struct {
		header  textproto.MIMEHeader
		content []byte
	}{
		{textproto.MIMEHeader{"Content-Disposition": {`form-data; name="payload_json"`}, "Content-Type": {"application/json"}}, encoded},
		{textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="files[0]"; filename="` + spacerName + `"`}, "Content-Type": {"image/png"},
		}, spacer()},
	}
	for _, part := range parts {
		writer, err := form.CreatePart(part.header)
		if err != nil {
			return notify.Answer{}, fmt.Errorf("write the message for %s: %w", service, err)
		}
		if _, err := writer.Write(part.content); err != nil {
			return notify.Answer{}, fmt.Errorf("write the message for %s: %w", service, err)
		}
	}
	if err := form.Close(); err != nil {
		return notify.Answer{}, fmt.Errorf("write the message for %s: %w", service, err)
	}

	return notify.Do(ctx, c.http, service, method, target, map[string]string{"Content-Type": form.FormDataContentType()}, body.Bytes())
}

// embedOf puts a message in an embed: the event as its author, the title it
// is about linking to its page, the episode, the release, the body and the
// progress as its description, then the fields, the poster, the spacer that
// gives it its width, and the time.
func embedOf(message core.NotificationMessage) embed {
	card := embed{
		Title:  notify.Truncate(message.Headline, maxTitle),
		URL:    message.Link,
		Color:  notify.StyleOf(message.Tone).Colour,
		Footer: footer{Text: "sorraa"},
	}
	if message.Subject != "" {
		card.Author = &author{Name: notify.Truncate(message.Headline, maxAuthor)}
		card.Title = notify.Truncate(message.Subject, maxTitle)
	}
	var description []string
	if message.Episode != "" {
		description = append(description, "*"+escape(message.Episode)+"*")
	}
	if message.Release != "" {
		description = append(description, "`"+strings.ReplaceAll(message.Release, "`", "'")+"`")
	}
	if message.Body != "" {
		description = append(description, escape(message.Body))
	}
	if message.Progress != "" {
		description = append(description, message.Progress)
	}
	card.Description = notify.Truncate(strings.Join(description, "\n"), maxDescription)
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
		card.Thumbnail = &embedImage{URL: message.PosterURL}
	}
	card.Image = &embedImage{URL: "attachment://" + spacerName}

	return card
}

// withPath adds to the path of the address of a webhook and sets values of
// its query, keeping those it has (a thread). The error never quotes the
// address, which is a secret.
func withPath(address, suffix string, query map[string]string) (string, error) {
	target, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("%w: Discord cannot be called at this address", core.ErrNotificationDelivery)
	}
	target.Path = strings.TrimSuffix(target.Path, "/") + suffix
	target.RawPath = ""
	values := target.Query()
	for key, value := range query {
		values.Set(key, value)
	}
	target.RawQuery = values.Encode()

	return target.String(), nil
}

// escape keeps a text from being read as Markdown.
func escape(value string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, ">", `\>`).Replace(value)
}
