# ADR 0001: Zero-knowledge by design

Status: accepted (v1.0.0, kept through v3.1.0)

## Decision

Encryption happens only on the client. The server stores the exact
ciphertext the client sent plus a small opaque meta object. The key
travels in the URL fragment, which browsers never send to a server.

## Consequences

- The operator cannot read drops, even under legal pressure on the server.
- Losing the link or its fragment loses the secret; there is no recovery.
- Passphrase wrap (PBKDF2-HMAC-SHA256) and Shamir splitting are client
  side additions that do not change the server contract.
