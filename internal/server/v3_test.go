package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nekonaru/cache22/internal/notify"
	"github.com/nekonaru/cache22/internal/ratelimit"
	"github.com/nekonaru/cache22/internal/store"
	"github.com/nekonaru/cache22/internal/webhook"
)

func TestOwnerRotate(t *testing.T) {
	s := testServer(t)
	cr := createWithToken(t, s, `{"payload":"`+validPayload+`","ttl":"1h","kind":"text"}`)
	rr := do(t, s, "POST", "/api/drops/"+cr.ID+"/rotate", nil, auth(cr.OwnerToken))
	if rr.Code != 200 {
		t.Fatalf("rotate = %d %s", rr.Code, rr.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out["owner_token"] == "" {
		t.Fatalf("bad rotate response: %v %v", out, err)
	}
	newToken := out["owner_token"]
	old := do(t, s, "GET", "/api/drops/"+cr.ID+"/status", nil, auth(cr.OwnerToken))
	if old.Code != 404 {
		t.Fatalf("old token still valid: %d", old.Code)
	}
	ok := do(t, s, "GET", "/api/drops/"+cr.ID+"/status", nil, auth(newToken))
	if ok.Code != 200 {
		t.Fatalf("new token invalid: %d", ok.Code)
	}
}

func TestNotifyEventsFilter(t *testing.T) {
	s := testServer(t)
	n := &eventNotifier{}
	s.Webhook = n
	s.notifySet = map[string]bool{"drop.read": true}
	s.notify(webhookEvent("drop.created"))
	if len(n.snapshot()) != 0 {
		t.Fatal("filtered event must not be sent")
	}
	s.notify(webhookEvent("drop.read"))
	for i := 0; i < 50 && len(n.snapshot()) == 0; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if len(n.snapshot()) != 1 {
		t.Fatal("allowed event must be sent")
	}
	got := n.snapshot()[0]
	if got.EventID == "" || got.Sequence == 0 || got.SentAt == "" {
		t.Fatalf("receipt metadata missing: %+v", got)
	}
}

func TestPwaRoutes(t *testing.T) {
	cfg := testConfig()
	cfg.PWA = true
	s := New(cfg, store.NewMemory(0), slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return testNow })
	for _, path := range []string{"/sw.js", "/manifest.webmanifest", "/icon-192.svg"} {
		rr := do(t, s, "GET", path, nil, nil)
		if rr.Code != 200 || rr.Body.Len() == 0 {
			t.Fatalf("%s = %d len=%d", path, rr.Code, rr.Body.Len())
		}
	}
	page := do(t, s, "GET", "/", nil, nil)
	if !strings.Contains(page.Body.String(), `data-pwa="true"`) {
		t.Fatal("page must enable PWA when configured")
	}
}

func TestRateForEndpoints(t *testing.T) {
	s := testServer(t)
	s.cfg.RateCreate = 1
	s.cfg.RateRead = 100
	s.cfg.Burst = 1
	s.createLimits = rateFor(s.cfg.RateCreate, s.cfg)
	s.readLimits = ratelimit.New(s.cfg.RateRead/60, 2)
	if !s.createLimits.Allow("ip") || s.createLimits.Allow("ip") {
		t.Fatal("create limiter did not apply configured rate")
	}
	if !s.readLimits.Allow("ip") || !s.readLimits.Allow("ip") {
		t.Fatal("read limiter must keep the higher rate")
	}
}

func TestAuditHashShape(t *testing.T) {
	s := testServer(t)
	s.cfg.AuditHash = true
	var buf bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&buf, nil))
	cr := createWithToken(t, s, `{"payload":"`+validPayload+`","ttl":"1h","kind":"text"}`)
	do(t, s, "POST", "/api/drops/"+cr.ID+"/read", nil, nil)
	out := buf.String()
	m := regexp.MustCompile(`id_hash=([^\s]+)`).FindStringSubmatch(out)
	if len(m) < 2 || m[1] == "" {
		t.Fatalf("missing id hash: %s", out)
	}
	if strings.Contains(out, "route=unmatched") {
		t.Fatalf("route not recorded: %s", out)
	}
	if strings.Contains(out, cr.ID) {
		t.Fatal("full id leaked into audit log")
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestSMTPOnlyNotifications(t *testing.T) {
	s := testServer(t)
	var buf syncBuffer
	s.log = slog.New(slog.NewTextHandler(&buf, nil))
	s.SMTP = &notify.SMTP{Host: "127.0.0.1", Port: 1, From: "bot@example.com", To: "ops@example.com"}
	s.notifySet = map[string]bool{"drop.read": true}
	s.notify(webhookEvent("drop.read"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !s.ShutdownNotify(ctx) {
		t.Fatal("notification did not finish")
	}
	if !strings.Contains(buf.String(), "smtp: send failed") {
		t.Fatalf("SMTP-only notification was skipped: %s", buf.String())
	}
}

func TestEndpointRateLimitWiring(t *testing.T) {
	cfg := testConfig()
	cfg.RateCreate = 1
	cfg.Burst = 1
	st := store.NewMemory(0)
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return testNow })
	body := `{"payload":"` + validPayload + `","ttl":"1h","kind":"text"}`
	first := do(t, s, "POST", "/api/drops", strings.NewReader(body), nil)
	if first.Code != 201 {
		t.Fatalf("first create = %d", first.Code)
	}
	second := do(t, s, "POST", "/api/drops", strings.NewReader(body), nil)
	if second.Code != 429 {
		t.Fatalf("second create = %d, want 429 from create limiter", second.Code)
	}
}

func TestCSPReportURIHeader(t *testing.T) {
	s := testServer(t)
	rr := do(t, s, "GET", "/", nil, nil)
	if !strings.Contains(rr.Header().Get("Content-Security-Policy"), "report-uri /csp-report") {
		t.Fatalf("CSP missing report endpoint: %s", rr.Header().Get("Content-Security-Policy"))
	}
}

func TestCSPReportAndMetricCounters(t *testing.T) {
	s := testServer(t)
	s.cfg.MetricsToken = "secret"
	rr := do(t, s, "POST", "/csp-report", strings.NewReader(`{"csp-report":{}}`), nil)
	if rr.Code != 204 {
		t.Fatalf("csp report = %d", rr.Code)
	}
	cr := createWithToken(t, s, `{"payload":"`+validPayload+`","ttl":"1h","kind":"text"}`)
	do(t, s, "POST", "/api/drops/"+cr.ID+"/read", nil, nil)
	m := do(t, s, "GET", "/metrics", nil, auth("secret"))
	for _, line := range []string{
		"cache22_drops_read_total 1",
		"cache22_csp_reports_total 1",
		"cache22_drops_expired_total 0",
	} {
		if !strings.Contains(m.Body.String(), line) {
			t.Fatalf("metrics missing %q: %s", line, m.Body.String())
		}
	}
}

func webhookEvent(name string) webhook.Event {
	return webhook.Event{Event: name, Kind: "text", ReadsLeft: 0, ReadAt: "2026-11-27T00:00:00Z"}
}
