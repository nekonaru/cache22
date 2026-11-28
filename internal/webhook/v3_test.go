package webhook

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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
