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
	"strconv"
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
	KeyAddress  = core.FieldKeyAddress
	KeyLive     = core.FieldKeyLive
)

// Style is how a service shows a tone (ADR 0053): the colour of the
// service that has one, the mark put before the title of one that has not,
// and the short code of that mark for ntfy.
type Style struct {
	// Colour is the colour of the tone, in RGB; Ink a dark shade of its hue,
	// for words written on it.
	Colour int
	Ink    int
	Mark   string
	Tag    string
}

// styles are those of the tones: the colours of sorraa's dark theme where
// it has them (--success, --info, --danger, --accent, --muted), four more at
// the same lightness.
var styles = map[core.MessageTone]Style{
	core.ToneRequest:        {Colour: 0xA78BFA, Ink: 0x2E1A6B, Mark: "🟣", Tag: "purple_circle"},
	core.ToneGrab:           {Colour: 0xF2C94C, Ink: 0x4A3A00, Mark: "🟡", Tag: "yellow_circle"},
	core.ToneImport:         {Colour: 0xF2994A, Ink: 0x4A2500, Mark: "🟠", Tag: "orange_circle"},
	core.ToneAvailable:      {Colour: 0x4CC38A, Ink: 0x0B3B24, Mark: "🟢", Tag: "green_circle"},
	core.ToneUpgrade:        {Colour: 0x7EA7F6, Ink: 0x0F2A5C, Mark: "🔵", Tag: "large_blue_circle"},
	core.ToneFailure:        {Colour: 0xF4796D, Ink: 0x4F120C, Mark: "🔴", Tag: "red_circle"},
	core.ToneHealthProblem:  {Colour: 0xF06BA8, Ink: 0x4F0F2E, Mark: "🚨", Tag: "rotating_light"},
	core.ToneHealthRestored: {Colour: 0x4CC38A, Ink: 0x0B3B24, Mark: "✅", Tag: "white_check_mark"},
	core.ToneRename:         {Colour: 0x3FC6B1, Ink: 0x073D35, Mark: "✏️", Tag: "pencil2"},
	core.ToneDelete:         {Colour: 0x9DA1AA, Ink: 0x24272C, Mark: "🗑️", Tag: "wastebasket"},
	core.ToneTest:           {Colour: 0xE9EAEC, Ink: 0x15171A, Mark: "🔔", Tag: "bell"},
	core.ToneOther:          {Colour: 0x9DA1AA, Ink: 0x24272C, Mark: "▪️"},
}

// StyleOf returns the style of a tone; that of ToneOther for an unknown one.
func StyleOf(tone core.MessageTone) Style {
	if style, ok := styles[tone]; ok {
		return style
	}

	return styles[core.ToneOther]
}

// Hex writes a colour as CSS and Slack read it: #F2994A.
func Hex(colour int) string {
	return fmt.Sprintf("#%06X", colour)
}

// MarkedTitle is the title of a message after the mark of its tone, for a
// service that has no colour.
func MarkedTitle(message core.NotificationMessage) string {
	return StyleOf(message.Tone).Mark + " " + message.Title()
}

// Priority is the priority of a tone on a service: its place in table, for
// a connection left at base, shifted by as much as the priority of the
// connection (setting) is from base, within low and high.
func Priority(table map[core.MessageTone]int, setting string, base, low, high int, tone core.MessageTone) int {
	shift := 0
	if value, err := strconv.Atoi(setting); err == nil {
		shift = value - base
	}
	priority, ok := table[tone]
	if !ok {
		priority = base
	}

	return min(high, max(low, priority+shift))
}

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

// AddressField is the address sorraa is opened at, which the titles of the
// messages link to; the title links to TMDb without it.
func AddressField() core.NotificationField {
	return core.NotificationField{Key: KeyAddress, Kind: core.FieldURL, MaxLength: 300}
}

// LiveField asks that a grab be one message that follows its download, for
// a service that can change a message (ADR 0053).
func LiveField(on bool) core.NotificationField {
	return core.NotificationField{Key: KeyLive, Kind: core.FieldBoolean, Default: strconv.FormatBool(on)}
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
	return SendJSON(ctx, client, service, http.MethodPost, address, headers, value)
}

// SendJSON sends value as JSON with a method.
func SendJSON(ctx context.Context, client *http.Client, service, method, address string, headers map[string]string, value any) (Answer, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return Answer{}, fmt.Errorf("encode the message for %s: %w", service, err)
	}
	all := map[string]string{"Content-Type": "application/json"}
	for name, header := range headers {
		all[name] = header
	}

	return Do(ctx, client, service, method, address, all, body)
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
