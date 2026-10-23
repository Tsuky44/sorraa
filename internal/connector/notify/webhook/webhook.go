// Package webhook delivers a message to an address over HTTP: the connector
// of the notification family that speaks to any receiver (API-03).
package webhook

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// timeout bounds one delivery. A failed one wraps core.ErrWebhookDelivery and
// never carries the address, which can hold a secret.
const timeout = 10 * time.Second

// Client posts messages to receivers.
type Client struct {
	http *http.Client
}

// New returns a client. A nil httpClient means one with the delivery
// timeout; redirects are never followed: a receiver that moved is a receiver
// that has to be declared again.
func New(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	redirectless := *httpClient
	redirectless.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &Client{http: &redirectless}
}

// Send posts body, a JSON document, to address with the headers given. Any
// 2xx answer is a delivery.
func (c *Client) Send(ctx context.Context, address string, headers map[string]string, body []byte) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: the address cannot be called", core.ErrWebhookDelivery)
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}

	response, err := c.http.Do(request)
	if err != nil {
		// The cause quotes the address; it is dropped.
		return fmt.Errorf("%w: the receiver did not answer", core.ErrWebhookDelivery)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<16))

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("%w: the receiver answered HTTP %d", core.ErrWebhookDelivery, response.StatusCode)
	}

	return nil
}
