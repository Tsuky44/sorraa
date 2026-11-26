package email_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify/email"
	"github.com/Tsuky44/sorraa/internal/core"
)

// fakeSMTP is an SMTP server for one session at a time. It refuses the
// credentials when wrongPassword is set.
type fakeSMTP struct {
	listener      net.Listener
	wrongPassword bool

	mu    sync.Mutex
	auth  string
	from  string
	rcpts []string
	data  string
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &fakeSMTP{listener: listener}
	t.Cleanup(func() { _ = listener.Close() })
	go server.serve()

	return server
}

func (s *fakeSMTP) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.session(conn)
	}
}

func (s *fakeSMTP) session(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	reply := func(line string) { _, _ = fmt.Fprintf(conn, "%s\r\n", line) }
	reply("220 fake ready")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		s.mu.Lock()
		switch verb {
		case "EHLO":
			reply("250-fake")
			reply("250 AUTH PLAIN")
		case "AUTH":
			s.auth = line
			if s.wrongPassword {
				reply("535 5.7.8 Authentication credentials invalid")
			} else {
				reply("235 2.7.0 ok")
			}
		case "MAIL":
			s.from = line
			reply("250 ok")
		case "RCPT":
			s.rcpts = append(s.rcpts, line)
			reply("250 ok")
		case "DATA":
			reply("354 go on")
			var data strings.Builder
			for {
				part, err := reader.ReadString('\n')
				if err != nil || part == ".\r\n" {
					break
				}
				data.WriteString(part)
			}
			s.data = data.String()
			reply("250 queued")
		case "QUIT":
			reply("221 bye")
			s.mu.Unlock()

			return
		default:
			reply("502 not here")
		}
		s.mu.Unlock()
	}
}

func fields(server *fakeSMTP) map[string]string {
	host, port, _ := net.SplitHostPort(server.listener.Addr().String())

	return map[string]string{
		email.KeyHost: host, email.KeyPort: port, email.KeyEncryption: email.EncryptionNone,
		email.KeyUsername: "sorraa", email.KeyPassword: "pa55word",
		email.KeyFrom: "sorraa@example.org", email.KeyTo: "a@example.org, B <b@example.org>",
	}
}

func message() core.NotificationMessage {
	return core.NotificationMessage{
		Title: "Importé : Amélie\r\nBcc: someone@evil.example", Body: "Amelie.2001.1080p", Language: core.LanguageFrench,
		Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-1080p"}},
	}
}

func TestSendDeliversThePlainTextToEveryRecipient(t *testing.T) {
	server := newFakeSMTP(t)
	now := func() time.Time { return time.Date(2026, 11, 26, 19, 12, 0, 0, time.UTC) }

	if err := email.New(now).Send(context.Background(), fields(server), message()); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	credentials, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(server.auth, "AUTH PLAIN "))
	if string(credentials) != "\x00sorraa\x00pa55word" {
		t.Errorf("credentials = %q", credentials)
	}
	if server.from != "MAIL FROM:<sorraa@example.org>" || len(server.rcpts) != 2 || server.rcpts[1] != "RCPT TO:<b@example.org>" {
		t.Errorf("envelope = %q, %q", server.from, server.rcpts)
	}
	headers, _, _ := strings.Cut(server.data, "\r\n\r\n")
	if strings.Contains(headers, "\r\nBcc:") {
		t.Errorf("a title added a header:\n%s", server.data)
	}
	for _, want := range []string{"Subject: =?utf-8?q?Import=C3=A9_:_Am=C3=A9lie", "Date: Thu, 26 Nov 2026 19:12:00 +0000", "Qualit=C3=A9 : Bluray-1080p"} {
		if !strings.Contains(server.data, want) {
			t.Errorf("message lacks %q:\n%s", want, server.data)
		}
	}
}

func TestSendSaysWhatTheServerRefused(t *testing.T) {
	server := newFakeSMTP(t)
	server.wrongPassword = true

	err := email.New(time.Now).Send(context.Background(), fields(server), message())
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "refused the credentials: 535") || strings.Contains(err.Error(), "pa55word") {
		t.Fatalf("error = %v", err)
	}
}

func TestCheckWantsEmailAddresses(t *testing.T) {
	client := email.New(time.Now)
	for name, change := range map[string]func(map[string]string){
		"sender":          func(f map[string]string) { f[email.KeyFrom] = "sorraa" },
		"no recipient":    func(f map[string]string) { f[email.KeyTo] = " " },
		"a bad recipient": func(f map[string]string) { f[email.KeyTo] = "a@example.org, nobody" },
	} {
		f := map[string]string{email.KeyFrom: "s@example.org", email.KeyTo: "a@example.org"}
		change(f)
		if err := client.Check(f); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
