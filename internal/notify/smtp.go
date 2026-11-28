// Package notify delivers plain-text read receipts over SMTP.
package notify

import (
	"crypto/tls"
	"fmt"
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

// Send delivers one message. The body contains no secret material.
func (s SMTP) Send(subject, body string) error {
	if s.Host == "" || s.To == "" || s.From == "" {
		return fmt.Errorf("notify: smtp not configured")
	}
	if s.Port == 0 {
		s.Port = 587
	}
	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)
	msg := strings.Join([]string{
		"From: " + s.From,
		"To: " + s.To,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"",
		body,
	}, "\r\n")
	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Pass, s.Host)
	}
	if s.TLS {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return err
		}
		client, err := smtp.NewClient(conn, s.Host)
		if err != nil {
			_ = conn.Close()
			return err
		}
		defer client.Close()
		if auth != nil {
			if err := client.Auth(auth); err != nil {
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
	return smtp.SendMail(addr, auth, s.From, []string{s.To}, []byte(msg))
}

// Format builds a metadata-only subject and body for an event.
func Format(event, kind string, readsLeft int, readAt time.Time) (string, string) {
	return "Cache22 " + event, fmt.Sprintf("event=%s kind=%s reads_left=%d read_at=%s", event, kind, readsLeft, readAt.UTC().Format(time.RFC3339))
}
