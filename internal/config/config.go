// Package config resolves runtime configuration from flags and environment
// variables. Environment variables are the fallback for every flag so the
// binary can run twelve-factor style in containers.
package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all knobs for the server.
type Config struct {
	Addr           string // listen address, e.g. ":8080"
	BaseURL        string // public base URL used in created links, e.g. "https://cache22.example.com"
	MaxTextBytes   int    // max decoded payload size for kind=text
	MaxFileBytes   int    // max decoded payload size for kind=file
	MaxTotalBytes  int64  // global storage budget in bytes (applies to both backends)
	RatePerMin     float64
	Burst          float64
	TrustProxy     bool    // trust X-Forwarded-For for client IP (enable only behind a trusted proxy)
	Data           string  // bbolt file path; empty means pure in-memory storage
	WebhookURL     string  // read receipt endpoint; empty means disabled (env CACHE22_WEBHOOK_URL)
	TelegramToken  string  // Telegram bot token; empty disables Telegram read receipts (env CACHE22_TELEGRAM_BOT_TOKEN)
	TelegramChatID string  // Telegram chat id for read receipts (env CACHE22_TELEGRAM_CHAT_ID)
	NotifySecret   string  // optional HMAC key for signed webhook receipts (env CACHE22_NOTIFY_SECRET)
	TTLAllowlist   string  // comma separated TTL values exposed by the UI (env CACHE22_TTL_ALLOWLIST)
	HSTSMaxAge     int     // HSTS max-age in seconds, 0 disables (env CACHE22_HSTS_MAX_AGE)
	RequireOrigin  bool    // require matching Origin header on browser POSTs (env CACHE22_REQUIRE_ORIGIN)
	MetricsToken   string  // bearer token for /metrics (env CACHE22_METRICS_TOKEN)
	WebhookFormat  string  // json, form, slack, discord, ntfy or gotify (env CACHE22_WEBHOOK_FORMAT)
	NotifyEvents   string  // comma separated read receipts to emit (env CACHE22_NOTIFY_EVENTS)
	WebhookRetries int     // bounded retries per failed webhook send (env CACHE22_WEBHOOK_RETRIES)
	RateCreate     float64 // per-IP create rate per minute (env CACHE22_RATE_CREATE)
	RateRead       float64 // per-IP read rate per minute (env CACHE22_RATE_READ)
	RateStatus     float64 // per-IP owner endpoint rate per minute (env CACHE22_RATE_STATUS)
	PWA            bool    // serve service worker and manifest (env CACHE22_PWA)
	AuditHash      bool    // log a short hash of the drop id (env CACHE22_AUDIT_HASH)
	SMTPHost       string  // SMTP host for email receipts (env CACHE22_SMTP_HOST)
	SMTPPort       int     // SMTP port (env CACHE22_SMTP_PORT)
	SMTPFrom       string  // sender address (env CACHE22_SMTP_FROM)
	SMTPTo         string  // recipient address (env CACHE22_SMTP_TO)
	SMTPUser       string  // SMTP user (env CACHE22_SMTP_USER)
	SMTPPass       string  // SMTP password, read after parse (env CACHE22_SMTP_PASS)
	SMTPTLS        bool    // use implicit TLS (env CACHE22_SMTP_TLS)
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envInt64(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

// ParseTTL accepts Go duration strings plus the additional day suffix "d"
// used by Cache22, for example "7d".
func ParseTTL(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("invalid duration")
	}
	if strings.HasSuffix(raw, "d") {
		days := strings.TrimSuffix(raw, "d")
		n, err := strconv.Atoi(days)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid duration %q", raw)
		}
		if n > 3650 {
			return 0, fmt.Errorf("duration too large %q", raw)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid duration %q", raw)
	}
	return d, nil
}

// Parse wires flags to defaults pulled from the environment. It reads from
// the passed FlagSet so tests can build isolated parsers.
func Parse(fs *flag.FlagSet, args []string) (Config, error) {
	var c Config
	fs.StringVar(&c.Addr, "addr", envStr("CACHE22_ADDR", ":8080"), "listen address (env CACHE22_ADDR)")
	fs.StringVar(&c.BaseURL, "base-url", envStr("CACHE22_BASE_URL", "http://localhost:8080"), "public base URL for created links (env CACHE22_BASE_URL)")
	fs.IntVar(&c.MaxTextBytes, "max-text-bytes", envInt("CACHE22_MAX_TEXT_BYTES", 64*1024), "max decoded payload bytes for kind=text (env CACHE22_MAX_TEXT_BYTES)")
	fs.IntVar(&c.MaxFileBytes, "max-file-bytes", envInt("CACHE22_MAX_FILE_BYTES", 2*1024*1024), "max decoded payload bytes for kind=file (env CACHE22_MAX_FILE_BYTES)")
	fs.Int64Var(&c.MaxTotalBytes, "max-total-bytes", envInt64("CACHE22_MAX_TOTAL_BYTES", 64<<20), "global memory budget in bytes for in-memory storage (env CACHE22_MAX_TOTAL_BYTES)")
	fs.Float64Var(&c.RatePerMin, "rate-per-min", envFloat("CACHE22_RATE_PER_MIN", 30), "per-IP sustained request rate per minute (env CACHE22_RATE_PER_MIN)")
	fs.Float64Var(&c.Burst, "burst", envFloat("CACHE22_BURST", 10), "per-IP burst allowance (env CACHE22_BURST)")
	fs.BoolVar(&c.TrustProxy, "trust-proxy", envBool("CACHE22_TRUST_PROXY", false), "trust X-Forwarded-For for client IP; enable only behind a trusted proxy (env CACHE22_TRUST_PROXY)")
	fs.StringVar(&c.Data, "data", envStr("CACHE22_DATA", "cache22.db"), "bbolt data file path (e.g. /var/lib/cache22/cache22.db); set to \"-\" for in-memory storage (env CACHE22_DATA)")
	fs.StringVar(&c.WebhookURL, "webhook", envStr("CACHE22_WEBHOOK_URL", ""), "read receipt webhook URL (e.g. https://hooks.example.com/cache22); empty disables notifications (env CACHE22_WEBHOOK_URL)")
	// Secrets are read after parsing (not used as flag defaults) so the
	// flag package never prints their values in usage or error output.
	fs.StringVar(&c.TelegramToken, "telegram-bot-token", "", "Telegram bot token for read receipts (env CACHE22_TELEGRAM_BOT_TOKEN)")
	fs.StringVar(&c.TelegramChatID, "telegram-chat-id", envStr("CACHE22_TELEGRAM_CHAT_ID", ""), "Telegram chat id for read receipts (env CACHE22_TELEGRAM_CHAT_ID)")
	fs.StringVar(&c.NotifySecret, "notify-secret", "", "HMAC secret for signed webhook receipts (env CACHE22_NOTIFY_SECRET)")
	fs.StringVar(&c.TTLAllowlist, "ttl-allowlist", envStr("CACHE22_TTL_ALLOWLIST", "10m,1h,24h,7d"), "comma separated TTL values allowed by the server (env CACHE22_TTL_ALLOWLIST)")
	fs.IntVar(&c.HSTSMaxAge, "hsts-max-age", envInt("CACHE22_HSTS_MAX_AGE", 0), "HSTS max-age in seconds; 0 disables (env CACHE22_HSTS_MAX_AGE)")
	fs.BoolVar(&c.RequireOrigin, "require-origin", envBool("CACHE22_REQUIRE_ORIGIN", false), "require matching Origin header on browser POSTs (env CACHE22_REQUIRE_ORIGIN)")
	fs.StringVar(&c.MetricsToken, "metrics-token", "", "bearer token for /metrics (env CACHE22_METRICS_TOKEN)")
	fs.StringVar(&c.WebhookFormat, "webhook-format", envStr("CACHE22_WEBHOOK_FORMAT", "json"), "webhook body format: json, form, slack, discord, ntfy or gotify (env CACHE22_WEBHOOK_FORMAT)")
	fs.StringVar(&c.NotifyEvents, "notify-events", envStr("CACHE22_NOTIFY_EVENTS", "drop.created,drop.read,drop.revoked,drop.expired"), "comma separated receipt events to emit (env CACHE22_NOTIFY_EVENTS)")
	fs.IntVar(&c.WebhookRetries, "webhook-retries", envInt("CACHE22_WEBHOOK_RETRIES", 2), "retries per failed webhook send (env CACHE22_WEBHOOK_RETRIES)")
	fs.Float64Var(&c.RateCreate, "rate-create", envFloat("CACHE22_RATE_CREATE", 0), "create rate per IP per minute; 0 uses rate-per-min (env CACHE22_RATE_CREATE)")
	fs.Float64Var(&c.RateRead, "rate-read", envFloat("CACHE22_RATE_READ", 0), "read rate per IP per minute; 0 uses rate-per-min (env CACHE22_RATE_READ)")
	fs.Float64Var(&c.RateStatus, "rate-status", envFloat("CACHE22_RATE_STATUS", 0), "owner endpoint rate per IP per minute; 0 uses rate-per-min (env CACHE22_RATE_STATUS)")
	fs.BoolVar(&c.PWA, "pwa", envBool("CACHE22_PWA", false), "serve service worker and manifest (env CACHE22_PWA)")
	fs.BoolVar(&c.AuditHash, "audit-hash", envBool("CACHE22_AUDIT_HASH", false), "log a short hash of the drop id (env CACHE22_AUDIT_HASH)")
	fs.StringVar(&c.SMTPHost, "smtp-host", envStr("CACHE22_SMTP_HOST", ""), "SMTP host for email receipts (env CACHE22_SMTP_HOST)")
	fs.IntVar(&c.SMTPPort, "smtp-port", envInt("CACHE22_SMTP_PORT", 587), "SMTP port (env CACHE22_SMTP_PORT)")
	fs.StringVar(&c.SMTPFrom, "smtp-from", envStr("CACHE22_SMTP_FROM", ""), "sender address (env CACHE22_SMTP_FROM)")
	fs.StringVar(&c.SMTPTo, "smtp-to", envStr("CACHE22_SMTP_TO", ""), "recipient address (env CACHE22_SMTP_TO)")
	fs.StringVar(&c.SMTPUser, "smtp-user", envStr("CACHE22_SMTP_USER", ""), "SMTP user (env CACHE22_SMTP_USER)")
	fs.StringVar(&c.SMTPPass, "smtp-pass", "", "SMTP password (env CACHE22_SMTP_PASS)")
	fs.BoolVar(&c.SMTPTLS, "smtp-tls", envBool("CACHE22_SMTP_TLS", false), "use implicit TLS for SMTP (env CACHE22_SMTP_TLS)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["telegram-bot-token"] {
		c.TelegramToken = os.Getenv("CACHE22_TELEGRAM_BOT_TOKEN")
	}
	if !set["notify-secret"] {
		c.NotifySecret = os.Getenv("CACHE22_NOTIFY_SECRET")
	}
	if !set["metrics-token"] {
		c.MetricsToken = os.Getenv("CACHE22_METRICS_TOKEN")
	}
	if !set["smtp-pass"] {
		c.SMTPPass = os.Getenv("CACHE22_SMTP_PASS")
	}
	if !strings.HasPrefix(c.BaseURL, "http://") && !strings.HasPrefix(c.BaseURL, "https://") {
		return Config{}, fmt.Errorf("base-url must start with http:// or https://, got %q", c.BaseURL)
	}
	c.BaseURL = strings.TrimSuffix(c.BaseURL, "/")
	if c.MaxTextBytes <= 0 || c.MaxFileBytes <= 0 {
		return Config{}, fmt.Errorf("max-text-bytes and max-file-bytes must be positive")
	}
	for _, ttl := range strings.Split(c.TTLAllowlist, ",") {
		if strings.TrimSpace(ttl) == "" {
			return Config{}, fmt.Errorf("ttl-allowlist contains an empty value")
		}
		if _, err := ParseTTL(ttl); err != nil {
			return Config{}, fmt.Errorf("ttl-allowlist has invalid duration %q", strings.TrimSpace(ttl))
		}
	}
	switch c.WebhookFormat {
	case "json", "form", "slack", "discord", "ntfy", "gotify":
	default:
		return Config{}, fmt.Errorf("webhook-format must be json, form, slack, discord, ntfy or gotify")
	}
	if c.WebhookRetries < 0 || c.WebhookRetries > 10 {
		return Config{}, fmt.Errorf("webhook-retries must be 0-10")
	}
	return c, nil
}
