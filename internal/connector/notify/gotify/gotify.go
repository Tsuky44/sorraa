// Package gotify sends messages to a Gotify server with the token of one of
// its applications (EF-42, ADR 0043).
package gotify

import (
	"context"
	"net/http"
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

// basePriority is the priority of a connection left as it is.
const basePriority = 5

// priorities are those of the tones for a connection at basePriority (ADR
// 0053): 1 to 3 shows an icon, 4 to 7 adds a sound, 8 to 10 a vibration.
var priorities = map[core.MessageTone]int{
	core.ToneRequest: 3, core.ToneGrab: 3, core.ToneImport: 5, core.ToneAvailable: 7, core.ToneUpgrade: 3,
	core.ToneFailure: 8, core.ToneHealthProblem: 8, core.ToneHealthRestored: 5, core.ToneRename: 1, core.ToneDelete: 3,
	core.ToneTest: 5, core.ToneOther: 5,
}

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
			notify.AddressField(),
		},
	}
}

type request struct {
	Title    string         `json:"title"`
	Message  string         `json:"message"`
	Priority int            `json:"priority"`
	Extras   map[string]any `json:"extras"`
}

// Send writes the message in Markdown under the mark of its tone, with the
// poster as its big image and the page of its title opened by a tap.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	priority := notify.Priority(priorities, fields[KeyPriority], basePriority, 0, 10, message.Tone)
	var lines []string
	if message.Episode != "" {
		lines = append(lines, "*"+escape(message.Episode)+"*")
	}
	if message.Release != "" {
		lines = append(lines, "`"+strings.ReplaceAll(message.Release, "`", "'")+"`")
	}
	for _, text := range []string{message.Body, message.Progress} {
		if text != "" {
			lines = append(lines, strings.ReplaceAll(escape(text), "\n", "  \n"))
		}
	}
	for _, field := range message.Fields {
		lines = append(lines, "**"+escape(field.Name)+"**"+message.Separator()+escape(field.Value))
	}
	extras := map[string]any{"client::display": map[string]string{"contentType": "text/markdown"}}
	notification := map[string]any{}
	if message.PosterURL != "" {
		notification["bigImageUrl"] = message.PosterURL
	}
	if message.Link != "" {
		notification["click"] = map[string]string{"url": message.Link}
	}
	if len(notification) > 0 {
		extras["client::notification"] = notification
	}

	token := fields[KeyToken]
	answer, err := notify.PostJSON(ctx, c.http, service, strings.TrimSuffix(fields[KeyServer], "/")+"/message",
		map[string]string{"X-Gotify-Key": token},
		request{Title: notify.MarkedTitle(message), Message: strings.Join(lines, "  \n"), Priority: priority, Extras: extras})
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
