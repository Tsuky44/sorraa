// Package email sends messages by e-mail through an SMTP server, with the
// standard library (EF-42, ADR 0043).
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"mime"
	"mime/multipart"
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
			notify.PosterField(),
			notify.AddressField(),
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

// compose writes the message with its headers: its title as subject, then
// two versions of it, plain text and HTML (ADR 0053). The subject is
// encoded, so a release name cannot add a header.
func (c *Client) compose(from *mail.Address, to []*mail.Address, message core.NotificationMessage) ([]byte, error) {
	recipients := make([]string, 0, len(to))
	for _, address := range to {
		recipients = append(recipients, address.String())
	}
	var parts bytes.Buffer
	alternatives := multipart.NewWriter(&parts)
	if err := writePart(alternatives, "text/plain", lineEnds.Replace(message.Text())+"\n\n-- \nsorraa"); err != nil {
		return nil, err
	}
	if err := writePart(alternatives, "text/html", htmlOf(message)); err != nil {
		return nil, err
	}
	if err := alternatives.Close(); err != nil {
		return nil, fmt.Errorf("write the e-mail: %w", err)
	}

	var content bytes.Buffer
	fmt.Fprintf(&content, "From: %s\r\n", from.String())
	fmt.Fprintf(&content, "To: %s\r\n", strings.Join(recipients, ", "))
	fmt.Fprintf(&content, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", oneLine.Replace(message.Title())))
	fmt.Fprintf(&content, "Date: %s\r\n", c.now().Format(time.RFC1123Z))
	content.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&content, "Content-Type: multipart/alternative; boundary=%q\r\n", alternatives.Boundary())
	content.WriteString("Auto-Submitted: auto-generated\r\n\r\n")
	content.Write(parts.Bytes())

	return content.Bytes(), nil
}

// writePart writes one version of the message, in quoted-printable.
func writePart(alternatives *multipart.Writer, contentType, text string) error {
	part, err := alternatives.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return fmt.Errorf("write the e-mail: %w", err)
	}
	body := quotedprintable.NewWriter(part)
	if _, err := body.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n"))); err != nil {
		return fmt.Errorf("write the e-mail: %w", err)
	}
	if err := body.Close(); err != nil {
		return fmt.Errorf("write the e-mail: %w", err)
	}

	return nil
}

// linkWords name the button to the page of a title, per language.
var linkWords = map[string]string{core.LanguageFrench: "Ouvrir la fiche", core.LanguageEnglish: "Open the page"}

// htmlOf writes a message as an e-mail reads it: a band in the colour of its
// tone that says the event, the poster beside the title it is about, the
// episode, the release, the body, the progress and the fields, then a
// button to the page of the title. Styles are inline: mail clients drop the
// others.
func htmlOf(message core.NotificationMessage) string {
	style := notify.StyleOf(message.Tone)
	esc := html.EscapeString
	var page strings.Builder
	page.WriteString(`<!doctype html><html><body style="margin:0;padding:24px 12px;background:#f6f7f8;` +
		`font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#15171a">`)
	page.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;margin:0 auto;` +
		`background:#ffffff;border:1px solid #e4e6e9;border-radius:8px;border-collapse:separate;overflow:hidden">`)
	fmt.Fprintf(&page, `<tr><td colspan="2" style="background:%s;color:%s;padding:10px 16px;font-size:14px;font-weight:600">%s</td></tr>`,
		notify.Hex(style.Colour), notify.Hex(style.Ink), esc(message.Headline))
	page.WriteString(`<tr>`)
	if message.PosterURL != "" {
		fmt.Fprintf(&page, `<td width="92" valign="top" style="padding:16px 0 16px 16px"><img src="%s" width="92" alt="" `+
			`style="display:block;border-radius:4px;border:1px solid #e4e6e9"></td>`, esc(message.PosterURL))
	}
	page.WriteString(`<td valign="top" style="padding:16px;font-size:14px;line-height:1.5">`)
	if message.Subject != "" {
		subject := esc(message.Subject)
		if message.Link != "" {
			subject = `<a href="` + esc(message.Link) + `" style="color:#15171a;text-decoration:none">` + subject + `</a>`
		}
		fmt.Fprintf(&page, `<div style="font-size:17px;font-weight:600;margin-bottom:2px">%s</div>`, subject)
	}
	if message.Episode != "" {
		fmt.Fprintf(&page, `<div style="font-style:italic;color:#5b5f68">%s</div>`, esc(message.Episode))
	}
	if message.Release != "" {
		fmt.Fprintf(&page, `<div style="margin-top:6px"><code style="font-family:Consolas,Menlo,monospace;font-size:12px;`+
			`background:#f1f2f4;padding:2px 6px;border-radius:4px;word-break:break-all">%s</code></div>`, esc(message.Release))
	}
	for _, text := range []string{message.Body, message.Progress} {
		if text != "" {
			fmt.Fprintf(&page, `<div style="margin-top:6px;color:#3b4047">%s</div>`, strings.ReplaceAll(esc(text), "\n", "<br>"))
		}
	}
	if len(message.Fields) > 0 {
		page.WriteString(`<table role="presentation" cellpadding="0" cellspacing="0" style="margin-top:10px;font-size:13px;width:100%">`)
		for _, field := range message.Fields {
			fmt.Fprintf(&page, `<tr><td valign="top" style="color:#5b5f68;padding:2px 12px 2px 0;white-space:nowrap">%s</td>`+
				`<td style="padding:2px 0;word-break:break-word">%s</td></tr>`, esc(field.Name), esc(field.Value))
		}
		page.WriteString(`</table>`)
	}
	if message.Link != "" {
		fmt.Fprintf(&page, `<div style="margin-top:14px"><a href="%s" style="display:inline-block;padding:6px 14px;border-radius:6px;`+
			`border:1px solid #c4c8ce;color:#15171a;text-decoration:none;font-size:13px">%s</a></div>`, esc(message.Link), esc(linkWords[message.Language]))
	}
	page.WriteString(`</td></tr></table>`)
	page.WriteString(`<p style="max-width:560px;margin:10px auto 0;font-size:12px;color:#9da1aa;text-align:center">sorraa</p>`)
	page.WriteString(`</body></html>`)

	return page.String()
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
