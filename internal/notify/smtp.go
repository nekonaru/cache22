// Package notify delivers plain-text read receipts over SMTP.
package notify

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// SMTP sends short metadata-only notifications.
type SMTP struct {
	Host string
	Port int
	From string
	To   string
	User string
	Pass string
	TLS  bool
}

// Send delivers one message within ctx. The body contains no secret
// material. Dial and connection deadlines come from ctx (four seconds
// when ctx has no deadline), so a stalling mail server cannot hang
// shutdown draining.
func (s SMTP) Send(ctx context.Context, subject, body string) error {
	if s.Host == "" || s.To == "" || s.From == "" {
		return fmt.Errorf("notify: smtp not configured")
	}
	if s.Port == 0 {
		s.Port = 587
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(4 * time.Second)
	}
	timeout := time.Until(deadline)
	if timeout <= 0 {
		return ctx.Err()
	}
	addr := net.JoinHostPort(s.Host, fmt.Sprintf("%d", s.Port))
	dialer := &net.Dialer{Timeout: timeout}
	var conn net.Conn
	var err error
	if s.TLS {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	msg := strings.Join([]string{
		"From: " + s.From,
		"To: " + s.To,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"",
		body,
	}, "\r\n")
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if !s.TLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}
	if s.User != "" {
		if err := client.Auth(smtp.PlainAuth("", s.User, s.Pass, s.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(s.From); err != nil {
		return err
	}
	if err := client.Rcpt(s.To); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	return w.Close()
}

// Format builds a metadata-only subject and body for an event.
func Format(event, kind string, readsLeft int, readAt time.Time) (string, string) {
	return "Cache22 " + event, fmt.Sprintf("event=%s kind=%s reads_left=%d read_at=%s", event, kind, readsLeft, readAt.UTC().Format(time.RFC3339))
}
