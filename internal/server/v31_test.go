package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/nekonaru/cache22/internal/store"
	"github.com/nekonaru/cache22/internal/webhook"
)

type blockingNotifier struct {
	release chan struct{}
	started chan struct{}
}

func (n *blockingNotifier) Send(ctx context.Context, ev webhook.Event) error {
	select {
	case n.started <- struct{}{}:
	default:
	}
	select {
	case <-n.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestShutdownNotifyDrains(t *testing.T) {
	s := testServer(t)
	n := &blockingNotifier{release: make(chan struct{}), started: make(chan struct{}, 1)}
	s.Webhook = n
	s.notifySet = map[string]bool{"drop.read": true}
	s.notify(webhookEvent("drop.read"))
	<-n.started
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if s.ShutdownNotify(ctx) {
		t.Fatal("drain must time out while a send is blocked")
	}
	close(n.release)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	if !s.ShutdownNotify(ctx2) {
		t.Fatal("drain must finish after the send completes")
	}
}

func TestRateLimitHeadersPerEndpoint(t *testing.T) {
	cfg := testConfig()
	cfg.RateCreate = 60
	cfg.RateRead = 120
	cfg.RateStatus = 30
	cfg.Burst = 5
	s := New(cfg, store.NewMemory(0), slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return testNow })
	body := `{"payload":"` + validPayload + `","ttl":"1h","kind":"text"}`
	created := do(t, s, "POST", "/api/drops", strings.NewReader(body), nil)
	if got := created.Header().Get("X-RateLimit-Limit"); got != "60" {
		t.Fatalf("create limit header = %q, want 60", got)
	}
	if got := created.Header().Get("X-RateLimit-Remaining"); got != "4" {
		t.Fatalf("create remaining header = %q, want 4 (burst 5 minus this request)", got)
	}
	var cr struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &cr); err != nil || cr.ID == "" {
		t.Fatalf("create response = %s err=%v", created.Body.String(), err)
	}
	read := do(t, s, "POST", "/api/drops/"+cr.ID+"/read", nil, nil)
	if got := read.Header().Get("X-RateLimit-Limit"); got != "120" {
		t.Fatalf("read limit header = %q, want 120", got)
	}
}

func TestMetricsAuthBeforeRateLimit(t *testing.T) {
	cfg := testConfig()
	cfg.MetricsToken = "secret"
	cfg.RateStatus = 1
	cfg.Burst = 1
	s := New(cfg, store.NewMemory(0), slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return testNow })
	for i := 0; i < 5; i++ {
		rr := do(t, s, "GET", "/metrics", nil, nil)
		if rr.Code != 404 {
			t.Fatalf("unauth metrics = %d, want 404", rr.Code)
		}
	}
	cr := createWithToken(t, s, `{"payload":"`+validPayload+`","ttl":"1h","kind":"text"}`)
	st := do(t, s, "GET", "/api/drops/"+cr.ID+"/status", nil, auth(cr.OwnerToken))
	if st.Code != 200 {
		t.Fatalf("owner status after unauth metrics hits = %d, want 200", st.Code)
	}
}

func TestCSPWorkerSrc(t *testing.T) {
	s := testServer(t)
	rr := do(t, s, "GET", "/", nil, nil)
	csp := rr.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "worker-src 'self'") {
		t.Fatalf("CSP missing worker-src: %s", csp)
	}
	if !strings.Contains(csp, "script-src 'nonce-") {
		t.Fatalf("CSP lost nonce script-src: %s", csp)
	}
}
