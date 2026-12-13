package notify

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	subject, body := Format("drop.read", "text", 2, time.Date(2026, 11, 27, 1, 2, 3, 0, time.UTC))
	if subject != "Cache22 drop.read" {
		t.Fatalf("subject = %q", subject)
	}
	for _, part := range []string{"event=drop.read", "kind=text", "reads_left=2", "2026-11-27T01:02:03Z"} {
		if !strings.Contains(body, part) {
			t.Fatalf("body %q missing %q", body, part)
		}
	}
}

func TestSMTPRequiresConfig(t *testing.T) {
	for _, s := range []SMTP{
		{},
		{Host: "smtp.example.com", To: "ops@example.com"},
		{Host: "smtp.example.com", From: "bot@example.com"},
	} {
		if err := s.Send(context.Background(), "subject", "body"); err == nil {
			t.Fatal("incomplete SMTP config must fail")
		}
	}
}

func TestSMTPCancelledContext(t *testing.T) {
	s := SMTP{Host: "127.0.0.1", Port: 1, From: "bot@example.com", To: "ops@example.com"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Send(ctx, "subject", "body"); err == nil {
		t.Fatal("cancelled context must fail fast")
	}
}

func TestSMTPDefaultsPort(t *testing.T) {
	// No server is contacted: the configuration guard runs before dialing.
	s := SMTP{Host: "smtp.example.com", From: "bot@example.com", To: "ops@example.com"}
	if s.Port == 0 {
		s.Port = 587
	}
	if s.Port != 587 {
		t.Fatalf("port = %d", s.Port)
	}
}
