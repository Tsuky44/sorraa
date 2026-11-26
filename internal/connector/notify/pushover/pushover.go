// Package pushover sends messages through Pushover to the devices of a user
// or a group (EF-42, ADR 0043).
package pushover

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "pushover"

// The keys of the fields.
const (
	KeyUserKey  = "userKey"
	KeyAppToken = "appToken"
	KeyDevices  = "devices"
	KeyPriority = "priority"
	KeySound    = "sound"
)

// DefaultAPI is the address of the message API.
const DefaultAPI = "https://api.pushover.net/1/messages.json"

// The bounds Pushover sets on a message.
const (
	service    = "Pushover"
	maxTitle   = 250
	maxMessage = 1024
)

// Client sends through the message API.
type Client struct {
	http *http.Client
	api  string
}

// New returns a client of the message API at api (DefaultAPI when empty). A
// nil httpClient means one with the timeout of a message.
func New(httpClient *http.Client, api string) *Client {
	if api == "" {
		api = DefaultAPI
	}

	return &Client{http: notify.Client(httpClient), api: api}
}

// Schema says what a Pushover connection takes. An emergency priority,
// repeated until acknowledged, is not offered.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationPush,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyUserKey, Kind: core.FieldText, Secret: true, Required: true, MaxLength: 50},
			{Key: KeyAppToken, Kind: core.FieldText, Secret: true, Required: true, MaxLength: 50},
			{Key: KeyDevices, Kind: core.FieldText, MaxLength: 200},
			{Key: KeyPriority, Kind: core.FieldNumber, Min: -2, Max: 1, Default: "0"},
			{Key: KeySound, Kind: core.FieldText, MaxLength: 50},
			notify.LanguageField(),
		},
	}
}

// Send posts the message as a form, in the HTML Pushover reads.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	var body strings.Builder
	body.WriteString(html.EscapeString(message.Body))
	for _, field := range message.Fields {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		body.WriteString("<b>" + html.EscapeString(field.Name) + "</b> " + html.EscapeString(field.Value))
	}
	text := body.String()
	if text == "" {
		// Pushover refuses a message without text.
		text = html.EscapeString(message.Title)
	}

	token, user := fields[KeyAppToken], fields[KeyUserKey]
	form := url.Values{
		"token":   {token},
		"user":    {user},
		"title":   {notify.Truncate(message.Title, maxTitle)},
		"message": {notify.Truncate(text, maxMessage)},
		"html":    {"1"},
	}
	if priority, err := strconv.Atoi(fields[KeyPriority]); err == nil {
		form.Set("priority", strconv.Itoa(priority))
	}
	if devices := notify.Lines(fields[KeyDevices]); len(devices) > 0 {
		form.Set("device", strings.Join(devices, ","))
	}
	if sound := fields[KeySound]; sound != "" {
		form.Set("sound", sound)
	}
	if !message.At.IsZero() {
		form.Set("timestamp", strconv.FormatInt(message.At.Unix(), 10))
	}

	answer, err := notify.Do(ctx, c.http, service, http.MethodPost, c.api,
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, []byte(form.Encode()))
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{token, user}, "errors")
	}

	return nil
}
