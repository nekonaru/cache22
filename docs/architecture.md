# Architecture

Cache22 is a single Go binary. The HTTP server, the web UI, and both
storage backends ship together, with no database server and no accounts.

## Components

```mermaid
flowchart LR
    sender[Sender browser or deadrop CLI] -->|"ciphertext only"| api[Cache22 server]
    api --> store[(Memory or bbolt store)]
    api -->|"metadata only"| notify[Webhook, Telegram or SMTP]
    recip[Recipient browser or deadrop CLI] -->|"fragment stays local"| api
    recip -->|"decrypt locally"| recip
```

| Component | File | Role |
|-----------|------|------|
| Server | `cmd/cache22`, `internal/server` | Routes, headers, rate limits, metrics, notifications |
| CLI | `cmd/deadrop` | Create and read drops from a terminal, owner commands |
| Crypto | `internal/crypt` | AES-256-GCM envelopes, PBKDF2 wrap, Shamir sharing |
| Store | `internal/store` | Memory and bbolt backends behind one interface |
| Config | `internal/config` | Flags and environment variables, validated at startup |

## Trust boundaries

- The server stores ciphertext only. Keys live in the URL fragment or
  under a passphrase, and share tokens are assembled in the browser.
- Notifications carry metadata only (event, kind, reads left, time,
  event id, sequence). They never carry payload or key material.
- Outbound webhook calls are SSRF-guarded: public addresses only,
  redirects refused.
- Recipient pages never touch the store, so link previews cannot burn
  a drop.

## Data flow, create and read

1. The client encrypts locally and posts `{payload, ttl, max_reads, kind, meta}`.
2. The server stores the payload as sent and returns an id, a URL, an
   expiry, and a one-time owner token (stored as a hash only).
3. The recipient opens the link, the fragment key is captured and
   stripped from the address bar, and a read burns the drop atomically.
4. Receipts fire asynchronously and drain on graceful shutdown.
