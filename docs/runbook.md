# Runbook

## Start

```bash
go install github.com/nekonaru/cache22/cmd/cache22@latest
cache22
```

Validate configuration before a production start:

```bash
cache22 check
```

## Back up and restore

```bash
cache22 backup cache22.db cache22-backup.db
cache22 verify cache22-backup.db
cache22 restore cache22-backup.db cache22.db
```

`verify` opens the file as a bbolt database and decodes every record.
`restore` refuses a source that fails verification and re-verifies the
destination after copying.

## Temporary public URL

Install `cloudflared`, start the server locally, then run
`scripts/tunnel.sh` (or `scripts/tunnel.ps1` on Windows). The printed
URL changes on every restart.

## Troubleshoot

| Symptom | Likely cause | Action |
|---------|--------------|--------|
| `404` on read | Drop was read, expired, revoked, or never existed | Check owner status with the owner token |
| `429` | Per-IP rate limit for create, read, or owner endpoints | Wait for `Retry-After`, then check `RATE_*` settings |
| Wrong-key decrypt error | Fragment or passphrase mismatch | Reopen the original link with the full fragment |
| Notifications missing | Event filtered out or endpoint down | Check `CACHE22_NOTIFY_EVENTS` and retry counters in `/metrics` |
| Config rejected at start | Invalid flag or env value | Run `cache22 check` and fix the named setting |

## Shutdown behavior

On SIGINT or SIGTERM the HTTP server stops accepting requests, the
sweeper finishes, and in-flight notifications drain for up to four
seconds before the store closes.
