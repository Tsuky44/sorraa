// Package notify holds what the connectors of the notification family share
// (EF-42, ADR 0043): the HTTP call that never quotes an address, the reading
// of a refusal, and the fields every service of a person has.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// timeout bounds one message.
const timeout = 10 * time.Second

// maxDetail bounds what a refusal quotes of the answer of a service.
const maxDetail = 200

// The keys of the fields every service of a person has.
const (
	KeyLanguage = core.FieldKeyLanguage
	KeyPoster   = core.FieldKeyPoster
)

// LanguageField is the language messages are written in.
func LanguageField() core.NotificationField {
	return core.NotificationField{
		Key: KeyLanguage, Kind: core.FieldChoice, Choices: []string{core.LanguageFrench, core.LanguageEnglish}, Default: core.LanguageFrench,
	}
}

// PosterField asks for the poster of the title in the messages.
func PosterField() core.NotificationField {
	return core.NotificationField{Key: KeyPoster, Kind: core.FieldBoolean, Default: "false"}
}

// Client returns an HTTP client for a service: with the timeout of a message
// when httpClient is nil, and never following a redirect.
func Client(httpClient *http.Client) *http.Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	redirectless := *httpClient
	redirectless.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &redirectless
}

// Answer is what a service answered.
type Answer struct {
	Status int
	Body   []byte
}

// OK reports a 2xx answer.
func (a Answer) OK() bool {
	return a.Status >= 200 && a.Status <= 299
}

// Do sends body to address and reads at most 64 KiB of the answer. A call
// that does not reach the service wraps core.ErrNotificationDelivery and
// never carries the address, which can hold a secret.
func Do(ctx context.Context, client *http.Client, service, method, address string, headers map[string]string, body []byte) (Answer, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return Answer{}, fmt.Errorf("%w: %s cannot be called at this address", core.ErrNotificationDelivery, service)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if request.Header.Get("User-Agent") == "" {
		request.Header.Set("User-Agent", "sorraa")
	}

	response, err := client.Do(request)
	if err != nil {
		// The cause quotes the address; it is dropped.
		return Answer{}, fmt.Errorf("%w: %s did not answer", core.ErrNotificationDelivery, service)
	}
	defer func() { _ = response.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))

	return Answer{Status: response.StatusCode, Body: answer}, nil
}

// PostJSON sends value as JSON.
func PostJSON(ctx context.Context, client *http.Client, service, address string, headers map[string]string, value any) (Answer, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return Answer{}, fmt.Errorf("encode the message for %s: %w", service, err)
	}
	all := map[string]string{"Content-Type": "application/json"}
	for name, header := range headers {
		all[name] = header
	}

	return Do(ctx, client, service, http.MethodPost, address, all, body)
}

// Refused is the error of a service that did not take a message: its status
// and what it said, read from the first of keys found in a JSON answer, or
// the answer itself when it is short text. Any of secrets found in what it
// said is masked.
func Refused(service string, answer Answer, secrets []string, keys ...string) error {
	detail := detailOf(answer.Body, keys)
	for _, secret := range secrets {
		for _, part := range secretParts(secret) {
			detail = strings.ReplaceAll(detail, part, "…")
		}
	}
	reason := fmt.Sprintf("%s answered HTTP %d", service, answer.Status)
	if answer.Status == http.StatusTooManyRequests {
		reason = fmt.Sprintf("%s is limiting the messages (HTTP 429): tried again at the next pass", service)
	}
	if detail != "" {
		reason += ": " + detail
	}

	return fmt.Errorf("%w: %s", core.ErrNotificationDelivery, reason)
}

// minSecretPart is the shortest secret, or piece of a secret address, that is
// masked: a shorter one would mask letters of the words around it.
const minSecretPart = 8

// secretParts are the pieces of a secret a service may quote: the secret,
// and for an address the long pieces of its path and its query, which hold
// its token.
func secretParts(secret string) []string {
	if len(secret) < minSecretPart {
		return nil
	}
	parts := []string{secret}
	address, err := url.Parse(secret)
	if err != nil || address.Host == "" {
		return parts
	}
	pieces := strings.Split(address.Path, "/")
	for _, values := range address.Query() {
		pieces = append(pieces, values...)
	}
	for _, piece := range pieces {
		if len(piece) >= minSecretPart {
			parts = append(parts, piece)
		}
	}

	return parts
}

// detailOf reads what a service said of a refusal.
func detailOf(body []byte, keys []string) string {
	var fields map[string]any
	if json.Unmarshal(body, &fields) == nil {
		for _, key := range keys {
			switch value := fields[key].(type) {
			case string:
				return clip(value)
			case []any:
				parts := make([]string, 0, len(value))
				for _, part := range value {
					if text, ok := part.(string); ok {
						parts = append(parts, text)
					}
				}
				if len(parts) > 0 {
					return clip(strings.Join(parts, "; "))
				}
			}
		}

		return ""
	}
	text := strings.TrimSpace(string(body))
	if text == "" || strings.ContainsAny(text, "<{") {
		// HTML or something unreadable says nothing worth quoting.
		return ""
	}

	return clip(text)
}

func clip(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > maxDetail {
		return text[:maxDetail] + "…"
	}

	return text
}

// Truncate cuts text to at most limit bytes on a rune boundary, marking the
// cut.
func Truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit - len("…")
	for cut > 0 && !utf8RuneStart(text[cut]) {
		cut--
	}

	return text[:cut] + "…"
}

func utf8RuneStart(b byte) bool {
	return b&0xC0 != 0x80
}

// Lines splits a list written one item per line or separated by commas,
// leaving out empty items.
func Lines(list string) []string {
	var items []string
	for _, item := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ';' }) {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}

	return items
}
