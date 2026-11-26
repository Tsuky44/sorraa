// Package gotify sends messages to a Gotify server with the token of one of
// its applications (EF-42, ADR 0043).
package gotify

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "gotify"

// The keys of the fields.
const (
	KeyServer   = "server"
	KeyToken    = "token"
	KeyPriority = "priority"
)

const service = "Gotify"

// Client sends to Gotify servers.
type Client struct {
	http *http.Client
}

// New returns a client. A nil httpClient means one with the timeout of a
// message.
func New(httpClient *http.Client) *Client {
	return &Client{http: notify.Client(httpClient)}
}

// Schema says what a Gotify connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationPush,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyServer, Kind: core.FieldURL, Required: true},
			{Key: KeyToken, Kind: core.FieldText, Secret: true, Required: true, MaxLength: 200},
			{Key: KeyPriority, Kind: core.FieldNumber, Min: 0, Max: 10, Default: "5"},
			notify.LanguageField(),
			notify.PosterField(),
		},
	}
}

type request struct {
	Title    string         `json:"title"`
	Message  string         `json:"message"`
	Priority int            `json:"priority"`
	Extras   map[string]any `json:"extras"`
}

// Send writes the message in Markdown, with the poster as its big image.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	priority, err := strconv.Atoi(fields[KeyPriority])
	if err != nil {
		priority = 5
	}
	var body strings.Builder
	if message.Body != "" {
		body.WriteString(escape(message.Body))
	}
	for _, field := range message.Fields {
		if body.Len() > 0 {
			body.WriteString("  \n")
		}
		body.WriteString("**" + escape(field.Name) + "** " + escape(field.Value))
	}
	extras := map[string]any{"client::display": map[string]string{"contentType": "text/markdown"}}
	if message.PosterURL != "" {
		extras["client::notification"] = map[string]string{"bigImageUrl": message.PosterURL}
	}

	token := fields[KeyToken]
	answer, err := notify.PostJSON(ctx, c.http, service, strings.TrimSuffix(fields[KeyServer], "/")+"/message",
		map[string]string{"X-Gotify-Key": token},
		request{Title: message.Title, Message: body.String(), Priority: priority, Extras: extras})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{token}, "errorDescription", "error")
	}

	return nil
}

// escape keeps a release name from being read as Markdown.
func escape(value string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`).Replace(value)
}
