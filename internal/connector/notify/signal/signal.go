// Package signal sends Signal messages through signal-cli-rest-api, which
// its administrator runs beside sorraa: Signal has no public API (EF-42,
// ADR 0043).
package signal

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "signal"

// The keys of the fields.
const (
	KeyAPIURL     = "apiUrl"
	KeyNumber     = "number"
	KeyRecipients = "recipients"
	KeyUsername   = "username"
	KeyPassword   = "password"
)

const (
	service = "Signal"
	// maxRecipients bounds who a connection writes to.
	maxRecipients = 10
)

// Client calls a signal-cli-rest-api.
type Client struct {
	http *http.Client
}

// New returns a client. A nil httpClient means one with the timeout of a
// message.
func New(httpClient *http.Client) *Client {
	return &Client{http: notify.Client(httpClient)}
}

// Schema says what a Signal connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     service,
		Category: core.NotificationChat,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyAPIURL, Kind: core.FieldURL, Required: true},
			{Key: KeyNumber, Kind: core.FieldText, Required: true, MaxLength: 40},
			{Key: KeyRecipients, Kind: core.FieldText, Required: true, Multiline: true, MaxLength: 2000},
			{Key: KeyUsername, Kind: core.FieldText, MaxLength: 200},
			{Key: KeyPassword, Kind: core.FieldText, Secret: true, MaxLength: 200},
			notify.LanguageField(),
			notify.AddressField(),
		},
	}
}

// Check refuses a connection without recipients or with too many.
func (c *Client) Check(fields map[string]string) error {
	if count := len(notify.Lines(fields[KeyRecipients])); count == 0 || count > maxRecipients {
		return fmt.Errorf("%w: Signal writes to 1 to %d numbers or groups", core.ErrInvalid, maxRecipients)
	}

	return nil
}

type request struct {
	Message    string   `json:"message"`
	Number     string   `json:"number"`
	Recipients []string `json:"recipients"`
}

// Send writes the message as plain text to every recipient: the mark of its
// tone and its title, its details, then the page of its title.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	headers := map[string]string{}
	password := fields[KeyPassword]
	if user := fields[KeyUsername]; user != "" || password != "" {
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
	}
	address := strings.TrimSuffix(fields[KeyAPIURL], "/") + "/v2/send"

	answer, err := notify.PostJSON(ctx, c.http, service, address, headers, request{
		Message: text(message), Number: fields[KeyNumber], Recipients: notify.Lines(fields[KeyRecipients]),
	})
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, []string{password}, "error")
	}

	return nil
}

// text is a message as Signal shows it.
func text(message core.NotificationMessage) string {
	lines := append([]string{notify.MarkedTitle(message)}, message.Details()...)
	if message.Link != "" {
		lines = append(lines, message.Link)
	}

	return strings.Join(lines, "\n")
}
