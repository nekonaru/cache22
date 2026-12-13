// Package webhook delivers read receipts to an operator-configured URL.
//
// It exists so a sender can learn a drop was opened (P2 in the PRD). The
// payload carries only metadata: no payload, ciphertext, or key fragment.
// The URL is validated against SSRF: only http/https on public addresses
// is permitted, and redirects are refused.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Event is the notification sent on each consumed read.
type Event struct {
	Event     string `json:"event"`
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	ReadsLeft int    `json:"reads_left"`
	ReadAt    string `json:"read_at"` // RFC3339
	// EventID, Sequence and SentAt let receivers detect duplicates and gaps.
	EventID  string `json:"event_id,omitempty"`
	Sequence int64  `json:"sequence,omitempty"`
	SentAt   string `json:"sent_at,omitempty"`
}

// Notifier sends read receipts. The webhook client satisfies it; the server
// keeps an interface so it can be faked in tests.
type Notifier interface {
	Send(ctx context.Context, ev Event) error
}

// Client sends events. Zero dependencies, safe to reuse.
type Client struct {
	url     *url.URL
	hc      *http.Client
	mu      sync.RWMutex
	secret  string // optional HMAC signing key for receiver verification
	format  string // json, form, slack, discord, ntfy or gotify
	retries int    // bounded retries after a failed send
	resolve func(ctx context.Context, host string) ([]net.IP, error)
}

// New parses and validates the endpoint. Hosts whose DNS resolves to a
// private, loopback, link-local, or otherwise non-public address are
// rejected, as are non-http(s) schemes.
func New(raw string) (*Client, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("webhook: parse url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("webhook: scheme %q must be http or https", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("webhook: url has no host")
	}
	// Strip credentials if any: never send them over a webhook.
	u.User = nil
	return &Client{
		url:     u,
		format:  "json",
		retries: 0,
		hc: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		resolve: func(ctx context.Context, host string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", host)
		},
	}, nil
}

// SetRetries sets how many extra attempts a failed send gets.
func (c *Client) SetRetries(n int) {
	if n < 0 {
		n = 0
	}
	if n > 10 {
		n = 10
	}
	c.retries = n
}

// SetFormat selects the request body format. Unknown values fall back to json.
func (c *Client) SetFormat(format string) {
	switch format {
	case "form", "slack", "discord", "ntfy", "gotify":
		c.format = format
		return
	}
	c.format = "json"
}

// SetSigningSecret enables an HMAC-SHA256 signature header on each POST.
// It must be called before Send; the key is never transmitted except as
// the signature itself. An empty secret leaves signing off.
func (c *Client) SetSigningSecret(secret string) {
	c.mu.Lock()
	c.secret = secret
	c.mu.Unlock()
}

// SignatureEnabled reports whether receipts are signed.
func (c *Client) SignatureEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.secret != ""
}

// signBody returns a stable HMAC-SHA256 signature over exact raw JSON bytes.
func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// IsPrivate reports whether ip is private, loopback, link-local, or otherwise
// not a public global address.
func IsPrivate(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if ip.IsMulticast() {
		return true
	}
	// IPv4 CGNAT range 100.64.0.0/10 (RFC 6598).
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] < 128 {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 10 || v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31 || v4[0] == 192 && v4[1] == 168
	}
	// IPv6 ULA fc00::/7
	if len(ip) == net.IPv6len && (ip[0]&0xfe) == 0xfc {
		return true
	}
	return false
}

// validateEndpoint fails closed if the host is not public right now.
func (c *Client) validateEndpoint(ctx context.Context) error {
	host := c.url.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if IsPrivate(ip) {
			return fmt.Errorf("webhook: host %s is not a public address", host)
		}
		return nil
	}
	ips, err := c.resolve(ctx, host)
	if err != nil {
		return fmt.Errorf("webhook: resolve %s: %w", host, err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("webhook: resolve %s: no addresses", host)
	}
	for _, ip := range ips {
		if IsPrivate(ip) {
			return fmt.Errorf("webhook: host %s resolves to non-public address %s", host, ip)
		}
	}
	return nil
}

// Send posts the event. Redirects are refused. Failures are returned for
// logging; callers should treat this as best-effort, never as a gate.
func (c *Client) Send(ctx context.Context, ev Event) error {
	if err := c.validateEndpoint(ctx); err != nil {
		return err
	}
	var body []byte
	var contentType string
	var titleHeader string
	var err error
	text := fmt.Sprintf("Cache22 %s: kind %s, %d reads left, %s (seq %d, id %s)", ev.Event, ev.Kind, ev.ReadsLeft, ev.ReadAt, ev.Sequence, ev.EventID)
	switch c.format {
	case "form":
		form := url.Values{}
		form.Set("event", ev.Event)
		form.Set("id", ev.ID)
		form.Set("kind", ev.Kind)
		form.Set("reads_left", fmt.Sprintf("%d", ev.ReadsLeft))
		form.Set("read_at", ev.ReadAt)
		form.Set("event_id", ev.EventID)
		form.Set("sequence", fmt.Sprintf("%d", ev.Sequence))
		body = []byte(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	case "slack":
		body, err = json.Marshal(map[string]string{"text": text})
		contentType = "application/json"
	case "discord":
		body, err = json.Marshal(map[string]string{"content": text})
		contentType = "application/json"
	case "gotify":
		body, err = json.Marshal(map[string]any{"title": "Cache22 " + ev.Event, "message": text, "priority": 5})
		contentType = "application/json"
	case "ntfy":
		body = []byte(text)
		contentType = "text/plain; charset=utf-8"
		titleHeader = "Cache22 " + ev.Event
	default:
		body, err = json.Marshal(ev)
		contentType = "application/json"
	}
	if err != nil {
		return err
	}
	c.mu.RLock()
	secret := c.secret
	c.mu.RUnlock()
	var resp *http.Response
	for attempt := 0; attempt <= c.retries; attempt++ {
		// A fresh request per attempt is required: http.Client consumes and
		// closes the body, and the signature is bound to the exact bytes.
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, c.url.String(), bytes.NewReader(body))
		if reqErr != nil {
			return reqErr
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("User-Agent", "cache22-webhook/1.0")
		if titleHeader != "" {
			req.Header.Set("Title", titleHeader)
		}
		if secret != "" {
			req.Header.Set("X-Cache22-Signature", signBody(secret, body))
		}
		resp, err = c.hc.Do(req)
		if err == nil && resp.StatusCode >= 200 && resp.StatusCode <= 299 {
			break
		}
		if resp != nil {
			_ = resp.Body.Close()
			resp = nil
		}
		if attempt < c.retries {
			timer := time.NewTimer(time.Duration(50*(attempt+1)) * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	if err != nil {
		return fmt.Errorf("webhook: post: %w", err)
	}
	if resp == nil {
		return errors.New("webhook: no successful response")
	}
	defer resp.Body.Close()
	return nil
}
