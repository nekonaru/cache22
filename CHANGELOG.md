# Changelog

All notable changes to Cache22 are documented here. The English file is the source of truth; `CHANGELOG.id.md` is the Indonesian translation.

## v3.1.0 - 2026-12-13

Perfection release: more notification formats, live expiry countdown, safe file previews, verified backups, and a graceful notification drain.

### New features

- **Webhook formats.** Discord, ntfy, and Gotify join json, form, and slack in `-webhook-format`. ntfy sends a Title header; Gotify sends title, message, and priority.
- **Expiry countdown.** The create result and owner panel show a live countdown to expiry, updated every second and cleared on undo, revoke, or expiry.
- **File preview.** Single small images and text-like files preview in the browser before download, rendered with `textContent` or a local blob URL only.
- **Backup verification.** `cache22 verify <db>` decodes every record; `cache22 restore` refuses a damaged source and re-verifies the destination.
- **Architecture docs.** `docs/architecture.md`, `docs/runbook.md`, and three ADRs record components, trust boundaries, and key decisions.

### Improvements

- **Notification drain.** Graceful shutdown now waits for in-flight notifications up to four seconds via `ShutdownNotify`.
- **Rate headers.** `X-RateLimit-Limit` and `X-RateLimit-Remaining` now describe the bucket that guards each endpoint.
- **CSP worker.** `worker-src 'self'` allows the opt-in service worker without widening `script-src`.
- **CI secret scan.** The workflow fails on tracked `.env`, database, coverage, or private-key files.
- **Project languages.** `AGENTS.md` now lists all ten UI languages shipped since v3.0.0.

### Bug fixes

- **Metrics bucket.** `/metrics` now spends from the owner bucket, matching its documented quota.
- **Backup verification.** Verify opens databases read-only and rejects foreign files missing buckets; restore verifies the temp copy before replacing the destination.
- **Owner countdown.** Owner status countdown renders in the owner panel and stops on failure, revoke, or Escape.
- **SMTP deadline.** Email sends carry dial and connection deadlines so shutdown draining cannot hang.

## v3.0.0 - 2026-11-29

Major feature release: threshold secret sharing, owner token rotation, an offline-capable UI, structured CLI workflows, and deeper operations controls.

### New features

- **Threshold sharing.** The web UI and CLI split the AES key with Shamir secret sharing over GF(256). Any M of N share links rebuild the key; fewer shares reveal nothing.
- **Owner token rotation.** `POST /api/drops/{id}/rotate` replaces the control token atomically in both storage backends. The old token stops working immediately.
- **Signed receipt metadata.** Webhook, form and Slack receipts now include `event_id`, `sequence` and `sent_at` so a receiver can detect duplicates and gaps.
- **SMTP receipts.** `CACHE22_SMTP_*` sends metadata-only email notifications through an operator-provided mail server.
- **Notification controls.** `CACHE22_NOTIFY_EVENTS` filters which events are sent and `-webhook-retries` adds bounded retries with a short backoff.
- **Structured CLI.** `--json` works on create, get and owner commands. `deadrop batch` creates many drops from JSONL, and completion scripts cover bash, zsh, fish and PowerShell.
- **Storage commands.** `cache22 check` validates config before startup; `cache22 backup` and `cache22 restore` handle bbolt copies.
- **Offline-capable shell.** An opt-in service worker and web manifest cache only the UI shell, never drop pages or API responses.
- **QR version 10.** The built-in encoder supports larger links and shows a copyable fallback when a link exceeds capacity.
- **Five more UI languages.** German, Portuguese, Arabic, Korean and Hindi join English, Indonesian, Spanish, French and Japanese. Arabic uses right-to-left layout.
- **Per-endpoint rate limits.** `-rate-create`, `-rate-read` and `-rate-status` set separate quotas; zero keeps the global rate.
- **Deep health and CSP reports.** `GET /healthz?format=json` exposes version, uptime, limits and counters. `POST /csp-report` counts policy violations without storing report bodies.
- **Tunnel scripts.** `scripts/tunnel.sh` and `scripts/tunnel.ps1` expose a local server through a Cloudflare Quick Tunnel without a card.

### Improvements

- **Audit hash.** `-audit-hash` writes a short hash of the drop id to request logs instead of the full capability.
- **Accessibility.** Visible focus outlines, aria-live status regions and an Escape shortcut for clearing results.
- **Cross-language vector.** A fixed-PRNG Shamir test proves the browser and Go implementations produce and consume the same share format.
- **Test coverage.** New server, CLI, storage command and notification tests keep total coverage above the 60 percent gate.

### Bug fixes

- **Webhook retries.** Each retry rebuilds the request body and keeps the HMAC signature valid; backoff respects the request context.
- **Endpoint rate limits.** Create, read and owner handlers now use their configured buckets instead of the global bucket.
- **SMTP-only receipts.** Notifications are sent when SMTP is the only configured channel.
- **Batch shares.** JSONL batch records with `shares` now create drops with matching read limits.

### Known limitations

- **PWA is opt-in.** Run with `-pwa` to serve the manifest and service worker.
- **Tunnel URLs change on restart.** A Quick Tunnel is temporary and needs the local server running.
- **Argon2 is unavailable in Web Crypto.** Passphrase protection stays on PBKDF2-HMAC-SHA256 with 600,000 iterations.

## v2.0.0 - 2026-11-27

Major feature release: owner control tokens, multi-file drops, configurable TTL, notifications with events, and a richer web UI.

### New features

- **Owner control token.** Every create returns a 256-bit `owner_token`, stored only as a SHA-256 hash. It enables `GET /api/drops/{id}/status`, `POST /api/drops/{id}/revoke` and one `POST /api/drops/{id}/extend`. Wrong tokens get the same uniform 404.
- **Multi-file drops.** The web UI and CLI can encrypt several small files into one version-2 envelope. The CLI writes every file on read; the total cap stays 2 MB.
- **Notification events.** Webhook and Telegram now emit `drop.created`, `drop.read`, `drop.expired` and `drop.revoked`. Webhook formats are json, form or slack.
- **Metrics.** `GET /metrics` returns Prometheus counters when `CACHE22_METRICS_TOKEN` is set. `/healthz?format=json` returns a JSON status.
- **Web UI additions.** QR code for the link, native share button, passphrase confirmation and strength hint, configurable PBKDF2 iterations, drag and drop file input, keyboard shortcuts, undo, owner status controls, and Spanish, French and Japanese locales.
- **Backup.** `CACHE22_BACKUP_OUT` writes a consistent copy of the bbolt database at startup.

### Improvements

- **Configurable TTL.** `-ttl-allowlist` / `CACHE22_TTL_ALLOWLIST` controls which durations the API and UI expose.
- **Security options.** `-hsts-max-age` and `-require-origin` are opt-in browser hardening flags. Fuzz and malformed-hash tests were added.
- **Rate headers.** API responses include `X-RateLimit-Limit` and `X-RateLimit-Remaining`.
- **Docker Compose.** A compose file with a named bbolt volume and a healthcheck.

### Known limitations

- **The QR code is a real QR encoder limited to versions 1 to 6.** Very long base URLs may exceed its capacity; shorten the base URL or use the copy button.
- **Control token is a new credential.** Losing it means losing revoke, status and extend. It is shown only at create time.
- **Undo is local only.** After a reveal the server copy is already burned, so undo cannot restore a reloadable link.
## v1.5.0 - 2026-11-26

Feature release: signed webhook receipts plus a stricter verification pipeline.

### New features

- **Signed webhook receipts.** New `-notify-secret` / `CACHE22_NOTIFY_SECRET` flag (off by default) adds `X-Cache22-Signature: sha256=<HMAC of the raw JSON body>` so a receiver can verify each read receipt.

### Improvements

- **Verification pipeline.** Added a pre-commit hook, a local `scripts/verify.sh` and a 60 percent coverage gate in CI; total coverage is now 66 percent.
- **Tests.** Added config parsing tests (100 percent coverage) and CLI flag tests (35 percent coverage).

### Known limitations

- **Telegram receipts stay unsigned.** The Bot API has no receiver verification surface; use the webhook with a secret when authenticity matters.
- **Receipts remain best-effort.** Neither channel blocks the read response or retries after failure.
## v1.4.0 - 2026-11-19

Feature release: Telegram read receipts. Operators who already use the webhook now have a second option that lands in their Telegram.

### New features

- **Telegram read receipts.** New `-telegram-bot-token` / `CACHE22_TELEGRAM_BOT_TOKEN` and `-telegram-chat-id` / `CACHE22_TELEGRAM_CHAT_ID` flags (off by default). After a successful read, the server POSTs a short message to the Telegram Bot API in the configured chat. Message carries only metadata: event, kind, reads left, read time.
- **Both notifiers can run.** Webhook and Telegram both fire on the same read when both are configured; both are best-effort with a 2.2s client timeout and never block the response.

### Known limitations

- **Receipt is unsigned and best-effort.** Both channels report that a read happened; neither can prove identity.
- **Bot token is a credential.** `CACHE22_TELEGRAM_BOT_TOKEN` stays in environment only; never committed, never logged, never echoed by the server.
## v1.3.1 - 2026-11-18

Patch to the Render Blueprint: Render injects PORT=10000 by default, so the free service would have failed to come up behind Render's load balancer.

### Bug fixes

- **Render Blueprint.** `CACHE22_ADDR` is now `:10000` to match the port Render exposes for web services by default; the service listens there instead of `:8080` when deployed via the Blueprint.
## v1.3.0 - 2026-11-18

Deployment release: the repo now ships a Render.com Blueprint so anyone can deploy Cache22 with one click.

### Improvements

- **Render Blueprint.** `render.yaml` builds the existing Dockerfile into a free web service with `/healthz` wired as the health check. README and README.id.md document per-request ephemera note (free filesystem) and how to set `CACHE22_BASE_URL` after first deploy.
- **Docs.** Installation section now documents Option A, B and C with identical content in both languages.

## v1.2.0 - 2026-11-17

Feature release: optional read receipts for operators who want to know when a drop is read.

### New features

- **Webhook read receipts.** New `-webhook` / `CACHE22_WEBHOOK_URL` flag (off by default): after a successful read, the server POSTs a JSON event (`drop.read`, id, kind, reads_left, read_at) to the configured URL. Delivery is best effort with a 3 second timeout; failures are logged without the id.
- **SSRF guard on the webhook.** Endpoint validation rejects non-http(s) schemes and any host that resolves to a private, loopback, link-local, CGNAT, multicast or unspecified address, plus all redirects. Payload contains no ciphertext, key or plaintext.

### Known limitations

- **Receipt is one way and unauthenticated.** The webhook URL is operator-controlled but the payload is not signed; treat the endpoint as untrusted for proof, not proof of identity.
- **Copy protection.** The service cannot stop the recipient from copying or photographing the plaintext after reveal.

## v1.1.0 - 2026-11-15

Persistent storage by default: drops now survive a restart via a bbolt database file (default `cache22.db`, owner-only permissions), completing the roadmap item for persistent storage.

### Improvements

- **Storage.** New `-data` / `CACHE22_DATA` flag selects a persistent bbolt file (default `cache22.db`); `-` forces pure in-memory mode as before. `Consume` now happens inside a single bbolt write transaction. Docker image sets `CACHE22_DATA=/data/cache22.db` and ships a `VOLUME ["/data"]` owned by the non-root user.
- **Dockerfile.** Now copies `go.sum` and creates `/data` owned by the non-root user; `gitignore` covers `cache22.db`.

### Known limitations

- **Restart no longer loses drops** (unless `-data -` is set explicitly).
- **A live link with its `#fragment` is a read capability** until the drop is burned; the passphrase lock exists for this.
- **Cache22 cannot stop the recipient** from copying or photographing the plaintext after reveal.

## v1.0.3 - 2026-11-15

Performance and hardening release: responses now gzip to about a third of the original size and the passphrase reveal flow no longer loses the secret before the passphrase is entered.

### Bug fixes

- **Web UI.** For passphrase protected drops, the first click previously consumed the drop but the user could not retry the passphrase after a typo; the payload is now held across clicks so the passphrase can be retried without a refetch. The misleading error for rate limited reads is now a toast, not a fake "already read" message.

### Improvements

- **Gzip.** HTML and JSON responses are served gzip compressed when the client accepts it (10.3 KB wire for the 31 KB page, Vary: Accept-Encoding).
- **Security headers.** Added Cross-Origin-Opener-Policy, Cross-Origin-Resource-Policy and Permissions-Policy on every response. HSTS is emitted only behind -trust-proxy.

## v1.0.2 - 2026-11-15

Fix and documentation release: the Content Security Policy no longer blocks the page, and the repository documentation follows the project documentation standard.

### Bug fixes

- **Web UI.** Inline style attributes violated the nonce based CSP and were rejected by the browser, so parts of the page rendered unstyled and the console filled with errors. All dynamic styles now come from the stylesheet. Verified in DevTools: zero console errors on load, create, reveal and burn flows.
- **Page footnote.** The inline `style` attribute on the no-JS fallback is now a stylesheet class.
- **Makefile.** `make test` runs `go vet` first so local runs match CI.

### Improvements

- **README.** Both files restructured to the standard section order with synchronized language content and a table of contents.
- **Changelog.** Split into English and Indonesian files with matching content.
- **Repository metadata.** Description is one sentence without tooling names; topics reviewed against the project scope.

## v1.0.1 - 2026-11-15

Robustness patch on top of v1.0.0.

### Bug fixes

- **CLI.** Dangling create flags (for example `-ttl` with no value) exit with a clean error instead of panicking with index out of range.
- **Server.** The CSP nonce response writer now implements `http.Flusher`, so streaming paths cannot be broken by the middleware chain.
- **Web.** The page declares a `<noscript>` fallback explaining that JavaScript is required for all crypto.

## v1.0.0 - 2026-11-15

First public release of Cache22: one-time secrets that burn after reading, with zero-knowledge client-side encryption.

### New features

- **One-time drops.** Create (`POST /api/drops`), read once and burn (`POST /api/drops/{id}/read`), with TTL `10m`, `1h`, `24h` and `7d`.
- **Uniform failures.** Unknown, already read, expired and malformed ids all return the same `404 {"error":"not_found"}`.
- **Atomic burn.** Read and delete happen under one mutex; a 100-goroutine test proves exactly one reader wins.
- **Zero-knowledge encryption.** AES-256-GCM in the browser, key only in the URL fragment, never sent to the server.
- **Passphrase lock.** Optional PBKDF2-HMAC-SHA256 wrapping of the data key (600,000 iterations); the link alone is useless without the passphrase.
- **Encrypted file drops.** Files up to 2 MB, filename included in the encrypted envelope.
- **Embedded web UI.** Bilingual (English, Indonesian), dark and light, strict CSP with per-request nonce, secrets rendered via `textContent`.
- **`deadrop` CLI.** Pipe secrets from the terminal, `deadrop get` burns after reading, wire format byte-compatible with the web UI.
- **Rate limiting and expiry sweeper.** Per-IP token bucket, one minute sweep interval, `/healthz`, graceful shutdown.
- **Distroless non-root Docker image, MIT license, bilingual README, CI.**

### Known limitations

- **In-memory storage.** A restart deletes all drops; persistent storage is tracked on the roadmap.
- **Copy protection.** The service cannot stop the recipient from copying or photographing the secret after reading.

[v2.0.0]: https://github.com/nekonaru/cache22/compare/v1.5.0...v2.0.0
[v1.5.0]: https://github.com/nekonaru/cache22/compare/v1.4.0...v1.5.0
[v1.4.0]: https://github.com/nekonaru/cache22/compare/v1.3.1...v1.4.0
[v1.3.1]: https://github.com/nekonaru/cache22/compare/v1.3.0...v1.3.1
[v1.3.0]: https://github.com/nekonaru/cache22/compare/v1.2.0...v1.3.0
[v1.2.0]: https://github.com/nekonaru/cache22/compare/v1.1.0...v1.2.0
[v1.1.0]: https://github.com/nekonaru/cache22/compare/v1.0.3...v1.1.0
[v1.0.3]: https://github.com/nekonaru/cache22/compare/v1.0.2...v1.0.3
[v1.0.2]: https://github.com/nekonaru/cache22/compare/v1.0.1...v1.0.2
[v1.0.1]: https://github.com/nekonaru/cache22/compare/v1.0.0...v1.0.1
[v1.0.0]: https://github.com/nekonaru/cache22/releases/tag/v1.0.0
