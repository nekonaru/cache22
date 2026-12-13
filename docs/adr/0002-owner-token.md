# ADR 0002: Owner token as a separate capability

Status: accepted (v2.0.0, rotation added in v3.0.0)

## Decision

Create returns a 256-bit owner token once. The store keeps only its
SHA-256 hash. Status, revoke, extend, and rotate require the token in
an Authorization header, and every failure is the uniform 404.

## Consequences

- The recipient link alone cannot reveal existence or control a drop.
- Rotation replaces the hash atomically; the old token stops working.
- Losing the token loses control; recovery is intentionally impossible.
