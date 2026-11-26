package webhook

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the generic webhook among the notifications (EF-42, ADR
// 0039). The webhooks MediaHub follows (ADR 0020) are not notifications.
const Provider core.NotificationProvider = "webhook"

// The keys of the fields of a generic webhook.
const (
	KeyURL      = "url"
	KeyMethod   = "method"
	KeyAuth     = "auth"
	KeyUsername = "username"
	KeyPassword = "password"
	KeyToken    = "token"
	KeyHeaders  = "headers"
	KeySecret   = "secret"
)

// The authentications of a generic webhook.
const (
	AuthNone   = "none"
	AuthBasic  = "basic"
	AuthBearer = "bearer"
)

const (
	service = "The receiver"
	// maxHeaders bounds the headers a generic webhook adds.
	maxHeaders = 10
)

// reservedHeaders are the headers a generic webhook cannot set: sorraa sets
// them.
var reservedHeaders = []string{"Host", "Content-Type", "Content-Length", "User-Agent", "Authorization"}

// Notifier sends the body of a delivery (WebhookPayload) to an address, as a
// notification.
type Notifier struct {
	http *http.Client
	now  func() time.Time
}

// NewNotifier returns a notifier that dates its signatures with now. A nil
// httpClient means one with the delivery timeout; redirects are never
// followed.
func NewNotifier(httpClient *http.Client, now func() time.Time) *Notifier {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}

	return &Notifier{http: notify.Client(httpClient), now: now}
}

// Schema says what a generic webhook takes: every event of the history, the
// whole of it, since a machine reads it.
func (n *Notifier) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider:     Provider,
		Name:         "Webhook",
		Category:     core.NotificationMachine,
		WholeHistory: true,
		Events:       core.EventKinds(),
		Fields: []core.NotificationField{
			{Key: KeyURL, Kind: core.FieldURL, Required: true},
			{Key: KeyMethod, Kind: core.FieldChoice, Choices: []string{http.MethodPost, http.MethodPut}, Default: http.MethodPost},
			{Key: KeyAuth, Kind: core.FieldChoice, Choices: []string{AuthNone, AuthBasic, AuthBearer}, Default: AuthNone},
			{Key: KeyUsername, Kind: core.FieldText, MaxLength: 200},
			{Key: KeyPassword, Kind: core.FieldText, Secret: true, MaxLength: 200},
			{Key: KeyToken, Kind: core.FieldText, Secret: true, MaxLength: 1000},
			{Key: KeyHeaders, Kind: core.FieldText, Secret: true, Multiline: true, MaxLength: 4000},
			{Key: KeySecret, Kind: core.FieldText, Secret: true, MaxLength: maxSecret},
		},
	}
}

// maxSecret is the longest signing secret, as for the webhooks of ADR 0020.
const maxSecret = 200

// Check refuses an authentication without its credentials and headers that
// cannot be sent.
func (n *Notifier) Check(fields map[string]string) error {
	switch fields[KeyAuth] {
	case AuthBasic:
		if fields[KeyUsername] == "" {
			return fmt.Errorf("%w: a Basic authentication needs a user name", core.ErrInvalid)
		}
	case AuthBearer:
		if fields[KeyToken] == "" {
			return fmt.Errorf("%w: a Bearer authentication needs a token", core.ErrInvalid)
		}
	}
	_, err := parseHeaders(fields[KeyHeaders])

	return err
}

// Send delivers the body of the event with the headers of a delivery to
// MediaHub, signed when the webhook has a secret. Any 2xx answer is a
// delivery.
func (n *Notifier) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	extra, err := parseHeaders(fields[KeyHeaders])
	if err != nil {
		return err
	}
	at := n.now().Unix()
	headers := map[string]string{
		"Content-Type":       "application/json",
		"X-Sorraa-Event":     string(message.Event),
		"X-Sorraa-Delivery":  strconv.FormatInt(message.EventID, 10),
		"X-Sorraa-Timestamp": strconv.FormatInt(at, 10),
	}
	for name, value := range extra {
		headers[name] = value
	}
	secrets := []string{fields[KeyPassword], fields[KeyToken], fields[KeySecret]}
	for _, value := range extra {
		secrets = append(secrets, value)
	}
	switch fields[KeyAuth] {
	case AuthBasic:
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(fields[KeyUsername]+":"+fields[KeyPassword]))
	case AuthBearer:
		headers["Authorization"] = "Bearer " + fields[KeyToken]
	}
	if secret := fields[KeySecret]; secret != "" {
		headers["X-Sorraa-Signature"] = core.SignWebhook(secret, at, message.Payload)
	}
	method := fields[KeyMethod]
	if method != http.MethodPut {
		method = http.MethodPost
	}

	answer, err := notify.Do(ctx, n.http, service, method, fields[KeyURL], headers, message.Payload)
	if err != nil {
		return err
	}
	if !answer.OK() {
		return notify.Refused(service, answer, secrets, "error", "message", "detail")
	}

	return nil
}

// parseHeaders reads headers written one per line as "Name: value".
func parseHeaders(text string) (map[string]string, error) {
	headers := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, found := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !found || !isToken(name) {
			return nil, fmt.Errorf("%w: a header is written \"Name: value\", one per line", core.ErrInvalid)
		}
		for _, reserved := range reservedHeaders {
			if strings.EqualFold(name, reserved) {
				return nil, fmt.Errorf("%w: the header %s is set by sorraa", core.ErrInvalid, reserved)
			}
		}
		if strings.HasPrefix(strings.ToLower(name), "x-sorraa-") {
			return nil, fmt.Errorf("%w: the headers X-Sorraa-… are set by sorraa", core.ErrInvalid)
		}
		headers[http.CanonicalHeaderKey(name)] = strings.TrimSpace(value)
	}
	if len(headers) > maxHeaders {
		return nil, fmt.Errorf("%w: a webhook adds at most %d headers", core.ErrInvalid, maxHeaders)
	}

	return headers, nil
}

// isToken reports whether name can be the name of a header.
func isToken(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r > 0x7e || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}

	return true
}
