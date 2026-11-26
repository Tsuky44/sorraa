// Package email sends messages by e-mail through an SMTP server, with the
// standard library (EF-42, ADR 0043).
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Provider names the service.
const Provider core.NotificationProvider = "email"

// The keys of the fields.
const (
	KeyHost       = "host"
	KeyPort       = "port"
	KeyEncryption = "encryption"
	KeyUsername   = "username"
	KeyPassword   = "password"
	KeyFrom       = "from"
	KeyTo         = "to"
)

// The ways to the server.
const (
	EncryptionStartTLS = "starttls"
	EncryptionTLS      = "tls"
	EncryptionNone     = "none"
)

const (
	service = "The SMTP server"
	// timeout bounds a whole exchange with the server.
	timeout = 20 * time.Second
	// maxRecipients bounds who a connection writes to.
	maxRecipients = 10
)

// Client speaks SMTP.
type Client struct {
	now func() time.Time
}

// New returns a client that dates its messages with now.
func New(now func() time.Time) *Client {
	return &Client{now: now}
}

// Schema says what an e-mail connection takes.
func (c *Client) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: Provider,
		Name:     "E-mail",
		Category: core.NotificationEmail,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: KeyHost, Kind: core.FieldText, Required: true, MaxLength: 253},
			{Key: KeyPort, Kind: core.FieldNumber, Min: 1, Max: 65535, Default: "587"},
			{
				Key: KeyEncryption, Kind: core.FieldChoice, Choices: []string{EncryptionStartTLS, EncryptionTLS, EncryptionNone},
				Default: EncryptionStartTLS,
			},
			{Key: KeyUsername, Kind: core.FieldText, MaxLength: 200},
			{Key: KeyPassword, Kind: core.FieldText, Secret: true, MaxLength: 200},
			{Key: KeyFrom, Kind: core.FieldText, Required: true, MaxLength: 254},
			{Key: KeyTo, Kind: core.FieldText, Required: true, Multiline: true, MaxLength: 2600},
			notify.LanguageField(),
		},
	}
}

// Check refuses addresses that are not e-mail addresses.
func (c *Client) Check(fields map[string]string) error {
	if _, err := mail.ParseAddress(fields[KeyFrom]); err != nil {
		return fmt.Errorf("%w: the sender is not an e-mail address", core.ErrInvalid)
	}
	recipients := notify.Lines(fields[KeyTo])
	if len(recipients) == 0 || len(recipients) > maxRecipients {
		return fmt.Errorf("%w: an e-mail goes to 1 to %d addresses", core.ErrInvalid, maxRecipients)
	}
	for _, recipient := range recipients {
		if _, err := mail.ParseAddress(recipient); err != nil {
			return fmt.Errorf("%w: %q is not an e-mail address", core.ErrInvalid, recipient)
		}
	}

	return nil
}

// Send writes the message as plain text, its title as subject. Credentials
// are only sent over an encrypted connection, or to the machine itself.
func (c *Client) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	if err := c.Check(fields); err != nil {
		return err
	}
	from, _ := mail.ParseAddress(fields[KeyFrom])
	var to []*mail.Address
	for _, recipient := range notify.Lines(fields[KeyTo]) {
		address, _ := mail.ParseAddress(recipient)
		to = append(to, address)
	}
	content, err := c.compose(from, to, message)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := c.dial(ctx, fields)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	if fields[KeyEncryption] == EncryptionStartTLS || fields[KeyEncryption] == "" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("%w: the SMTP server offers no STARTTLS", core.ErrNotificationDelivery)
		}
		if err := client.StartTLS(&tls.Config{ServerName: fields[KeyHost], MinVersion: tls.VersionTLS12}); err != nil {
			return refused("STARTTLS", err)
		}
	}
	if user := fields[KeyUsername]; user != "" {
		if err := client.Auth(smtp.PlainAuth("", user, fields[KeyPassword], fields[KeyHost])); err != nil {
			return refused("the credentials", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return refused("the sender", err)
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient.Address); err != nil {
			return refused(recipient.Address, err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return refused("the message", err)
	}
	if _, err := writer.Write(content); err != nil {
		return refused("the message", err)
	}
	if err := writer.Close(); err != nil {
		return refused("the message", err)
	}

	// The message is taken once DATA is closed: a failed goodbye loses nothing.
	_ = client.Quit()

	return nil
}

// dial reaches the server, over TLS from the start for EncryptionTLS, and
// bounds the exchange by the deadline of ctx.
func (c *Client) dial(ctx context.Context, fields map[string]string) (*smtp.Client, error) {
	port := fields[KeyPort]
	if port == "" {
		port = "587"
	}
	address := net.JoinHostPort(fields[KeyHost], port)
	dialer := &net.Dialer{}
	var conn net.Conn
	var err error
	if fields[KeyEncryption] == EncryptionTLS {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: fields[KeyHost], MinVersion: tls.VersionTLS12}}
		conn, err = tlsDialer.DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: the SMTP server did not answer", core.ErrNotificationDelivery)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(conn, fields[KeyHost])
	if err != nil {
		_ = conn.Close()

		return nil, refused("the connection", err)
	}

	return client, nil
}

// compose writes the message with its headers. The subject is encoded, so a
// release name cannot add a header.
func (c *Client) compose(from *mail.Address, to []*mail.Address, message core.NotificationMessage) ([]byte, error) {
	recipients := make([]string, 0, len(to))
	for _, address := range to {
		recipients = append(recipients, address.String())
	}
	var content bytes.Buffer
	fmt.Fprintf(&content, "From: %s\r\n", from.String())
	fmt.Fprintf(&content, "To: %s\r\n", strings.Join(recipients, ", "))
	fmt.Fprintf(&content, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", oneLine.Replace(message.Title)))
	fmt.Fprintf(&content, "Date: %s\r\n", c.now().Format(time.RFC1123Z))
	content.WriteString("MIME-Version: 1.0\r\n")
	content.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	content.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
	content.WriteString("Auto-Submitted: auto-generated\r\n\r\n")

	body := quotedprintable.NewWriter(&content)
	text := lineEnds.Replace(message.Text()) + "\n\n-- \nsorraa"
	if _, err := body.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n"))); err != nil {
		return nil, fmt.Errorf("write the e-mail: %w", err)
	}
	if err := body.Close(); err != nil {
		return nil, fmt.Errorf("write the e-mail: %w", err)
	}

	return content.Bytes(), nil
}

// oneLine puts a text on one line, lineEnds writes every end of line as
// a newline.
var (
	oneLine  = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")
	lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

// refused says what the server did not take, with its answer. An answer of
// the server never holds the password, which goes encoded.
func refused(what string, err error) error {
	var answer *textproto.Error
	if errors.As(err, &answer) {
		return fmt.Errorf("%w: %s refused %s: %d %s", core.ErrNotificationDelivery, service, what, answer.Code, answer.Msg)
	}

	return fmt.Errorf("%w: %s refused %s: %w", core.ErrNotificationDelivery, service, what, err)
}
