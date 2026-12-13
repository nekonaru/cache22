package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestRetryResendsExactSignedBody(t *testing.T) {
	var mu sync.Mutex
	var bodies [][]byte
	var signatures []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, b)
		signatures = append(signatures, r.Header.Get("X-Cache22-Signature"))
		n := len(bodies)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := testClient(t, srv.URL)
	c.SetRetries(1)
	c.SetSigningSecret("retry-secret")
	ev := Event{Event: "drop.read", ID: "id", Kind: "text", ReadsLeft: 0, ReadAt: "2026-11-29T00:00:00Z"}
	if err := c.Send(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 {
		t.Fatalf("attempts = %d, want 2", len(bodies))
	}
	if !bytes.Equal(bodies[0], bodies[1]) {
		t.Fatalf("retry body changed: %q vs %q", bodies[0], bodies[1])
	}
	if !verifySignature("retry-secret", bodies[1], signatures[1]) {
		t.Fatal("retry signature does not match the resent body")
	}
}

func TestNewWebhookFormats(t *testing.T) {
	cases := []struct {
		format string
		check  func(t *testing.T, body []byte, r *http.Request)
	}{
		{"discord", func(t *testing.T, body []byte, r *http.Request) {
			var out map[string]string
			if err := json.Unmarshal(body, &out); err != nil || !strings.Contains(out["content"], "drop.read") {
				t.Fatalf("discord body = %s err=%v", body, err)
			}
		}},
		{"gotify", func(t *testing.T, body []byte, r *http.Request) {
			var out struct {
				Title    string `json:"title"`
				Message  string `json:"message"`
				Priority int    `json:"priority"`
			}
			if err := json.Unmarshal(body, &out); err != nil || out.Title != "Cache22 drop.read" || out.Priority != 5 {
				t.Fatalf("gotify body = %s err=%v", body, err)
			}
		}},
		{"ntfy", func(t *testing.T, body []byte, r *http.Request) {
			if !strings.Contains(string(body), "Cache22 drop.read") {
				t.Fatalf("ntfy body = %s", body)
			}
			if got := r.Header.Get("Title"); got != "Cache22 drop.read" {
				t.Fatalf("ntfy Title = %q", got)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.format, func(t *testing.T) {
			var gotBody []byte
			var gotReq *http.Request
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				gotReq = r
				w.WriteHeader(http.StatusOK)
			}))
			defer srv.Close()
			c := testClient(t, srv.URL)
			c.SetFormat(tc.format)
			c.SetSigningSecret("format-secret")
			ev := Event{Event: "drop.read", ID: "id", Kind: "text", ReadsLeft: 0, ReadAt: "2026-12-13T00:00:00Z", EventID: "eid", Sequence: 7}
			if err := c.Send(context.Background(), ev); err != nil {
				t.Fatal(err)
			}
			if sig := gotReq.Header.Get("X-Cache22-Signature"); !verifySignature("format-secret", gotBody, sig) {
				t.Fatalf("signature does not cover %s body: %q", tc.format, sig)
			}
			tc.check(t, gotBody, gotReq)
		})
	}
}

func TestRetryRespectsContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := testClient(t, srv.URL)
	c.SetRetries(10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Send(ctx, Event{Event: "drop.read"}); err == nil {
		t.Fatal("cancelled context must stop retries")
	}
}
