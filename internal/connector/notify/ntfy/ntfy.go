// Package ntfy publishes messages to a topic of an ntfy server, ntfy.sh or
// one of its own (EF-42, ADR 0043), and replaces the notification of a grab
// as its download moves (ADR 0053).
package ntfy

import (
	"context"
	"encoding/base64"
	"net/http"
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
	// basePriority is the priority of a connection left as it is, urgent
	// the least priority of a failure or a health problem, and quiet that
	// of a notification replaced as its download moves.
	basePriority = 3
	urgent       = 4
	quiet        = 2
)

// priorities are those of the tones for a connection at basePriority (ADR
// 0053): from 1 (min) to 5 (max).
var priorities = map[core.MessageTone]int{
	core.ToneRequest: 2, core.ToneGrab: 2, core.ToneImport: 3, core.ToneAvailable: 4, core.ToneUpgrade: 2,
	core.ToneFailure: 4, core.ToneHealthProblem: 4, core.ToneHealthRestored: 3, core.ToneRename: 1, core.ToneDelete: 2,
	core.ToneTest: 3, core.ToneOther: 3,
}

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
			notify.AddressField(),
			// Off by default: an ntfy server too old to replace a notification
			// by its sequence id sends a new one for each change.
			notify.LiveField(false),
		},
	}
}

type request struct {
	Topic      string   `json:"topic"`
	Title      string   `json:"title"`
	Message    string   `json:"message"`
	Priority   int      `json:"priority"`
	Tags       []string `json:"tags,omitempty"`
	Click      string   `json:"click,omitempty"`
	Attach     string   `json:"attach,omitempty"`
	SequenceID string   `json:"sequence_id,omitempty"`
}

// Send publishes the message as JSON, the tag of its tone first, which ntfy
// shows as its mark. A failure or a health problem is urgent: its priority
// is at least 4.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	return c.publish(ctx, fields, message, "", false)
}

// SendLive publishes the message under a sequence id, which Edit replaces it
// by, and returns that id.
func (c *Client) SendLive(ctx context.Context, fields map[string]string, message core.NotificationMessage) (string, error) {
	sequence := "sorraa-" + message.LiveKey

	return sequence, c.publish(ctx, fields, message, sequence, false)
}

// Edit replaces the notification of a sequence id, quietly unless it says a
// failure.
func (c *Client) Edit(ctx context.Context, fields map[string]string, ref string, message core.NotificationMessage) error {
	return c.publish(ctx, fields, message, ref, true)
}

func (c *Client) publish(ctx context.Context, fields map[string]string, message core.NotificationMessage, sequence string, change bool) error {
	priority := notify.Priority(priorities, fields[KeyPriority], basePriority, 1, 5, message.Tone)
	if message.Tone == core.ToneFailure || message.Tone == core.ToneHealthProblem {
		priority = max(priority, urgent)
	} else if change {
		priority = min(priority, quiet)
	}
	var tags []string
	if tag := notify.StyleOf(message.Tone).Tag; tag != "" {
		tags = append(tags, tag)
	}
	tags = append(tags, notify.Lines(fields[KeyTags])...)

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
		Topic: fields[KeyTopic], Title: message.Title(), Message: strings.Join(message.Details(), "\n"), Priority: priority,
		Tags: tags, Click: message.Link, Attach: message.PosterURL, SequenceID: sequence,
	})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{token, password}, "error")
	}

	return nil
}
