// Package ntfy publishes messages to a topic of an ntfy server, ntfy.sh or
// one of its own (EF-42, ADR 0043).
package ntfy

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "ntfy"

// The keys of the fields.
const (
	KeyServer   = "server"
	KeyTopic    = "topic"
	KeyToken    = "token"
	KeyUsername = "username"
	KeyPassword = "password"
	KeyPriority = "priority"
	KeyTags     = "tags"
)

const (
	service = "ntfy"
	// DefaultServer is the public server.
	DefaultServer = "https://ntfy.sh"
	// urgent is the least priority of a failure or a health problem.
	urgent = 4
)

// Client publishes to ntfy servers.
type Client struct {
	http *http.Client
}

// New returns a client. A nil httpClient means one with the timeout of a
// message.
func New(httpClient *http.Client) *Client {
	return &Client{http: notify.Client(httpClient)}
}

// Schema says what an ntfy connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationPush,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyServer, Kind: core.FieldURL, Default: DefaultServer},
			{Key: KeyTopic, Kind: core.FieldText, Required: true, MaxLength: 64},
			{Key: KeyToken, Kind: core.FieldText, Secret: true, MaxLength: 200},
			{Key: KeyUsername, Kind: core.FieldText, MaxLength: 200},
			{Key: KeyPassword, Kind: core.FieldText, Secret: true, MaxLength: 200},
			{Key: KeyPriority, Kind: core.FieldNumber, Min: 1, Max: 5, Default: "3"},
			{Key: KeyTags, Kind: core.FieldText, MaxLength: 200},
			notify.LanguageField(),
			notify.PosterField(),
		},
	}
}

type request struct {
	Topic    string   `json:"topic"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	Priority int      `json:"priority"`
	Tags     []string `json:"tags,omitempty"`
	Attach   string   `json:"attach,omitempty"`
}

// Send publishes the message as JSON. A failure or a health problem is
// urgent: its priority is at least 4.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	priority, err := strconv.Atoi(fields[KeyPriority])
	if err != nil {
		priority = 3
	}
	if (message.Tone == core.ToneFailure || message.Event == core.EventHealthDegraded) && priority < urgent {
		priority = urgent
	}
	body := message.Text()
	if _, rest, found := strings.Cut(body, "\n"); found {
		// The title has its own field.
		body = rest
	}

	headers := map[string]string{}
	token, password := fields[KeyToken], fields[KeyPassword]
	switch {
	case token != "":
		headers["Authorization"] = "Bearer " + token
	case fields[KeyUsername] != "" || password != "":
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(fields[KeyUsername]+":"+password))
	}
	server := fields[KeyServer]
	if server == "" {
		server = DefaultServer
	}

	answer, err := notify.PostJSON(ctx, c.http, service, strings.TrimSuffix(server, "/")+"/", headers, request{
		Topic: fields[KeyTopic], Title: message.Title, Message: body, Priority: priority,
		Tags: notify.Lines(fields[KeyTags]), Attach: message.PosterURL,
	})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{token, password}, "error")
	}

	return nil
}
